/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - bk-cli (BlueKing - Cli) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *     http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

// Package job implements shortcuts that submit or inspect JOB tasks.
package job

import (
	"fmt"
	"strings"

	json "github.com/goccy/go-json"
	"github.com/spf13/cobra"

	cmdbsystem "github.com/TencentBlueKing/bk-cli/cmd/system/cmdb"
	jobsystem "github.com/TencentBlueKing/bk-cli/cmd/system/job"
	"github.com/TencentBlueKing/bk-cli/internal/api"
	"github.com/TencentBlueKing/bk-cli/internal/output"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

// NewRunScriptCmd constructs the cross-system JOB script submission shortcut.
func NewRunScriptCmd(deps systemcmd.BuildDeps) *cobra.Command {
	var input jobsystem.FastExecuteScriptInput
	var hosts string
	var yes bool

	cmd := &cobra.Command{
		Use:   "+run-script",
		Short: "Resolve hosts through CMDB and submit a JOB script",
		Long: "Resolve IPv4 targets in a CMDB business, then submit a JOB script. " +
			"Returns a job_instance_id on acceptance. Use the JOB status command to check execution.",
		Example: strings.Join([]string{
			"  bk-cli job +run-script --biz 2 --hosts 10.0.0.1 --account_alias ops --script_file ./script.sh --dry-run",
			"  bk-cli job +run-script --biz 2 --hosts 10.0.0.1 --account_alias ops --script_file ./script.sh --yes",
		}, "\n"),
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			runtime, err := systemcmd.ResolveRuntime(deps)
			if err != nil {
				return err
			}
			if !runtime.DryRun && !yes {
				return output.UserError(
					"confirmation_required",
					"script submission requires explicit confirmation",
					"Preview with --dry-run, then use --yes to submit",
				)
			}
			env, err := runScript(runtime, input, hosts)
			if err != nil {
				return err
			}
			return output.WriteCommandEnvelope(cmd, env)
		},
	}
	flags := cmd.Flags()
	flags.IntVar(&input.BizID, "biz", 0, "CMDB and JOB business ID")
	flags.StringVar(&hosts, "hosts", "", "Comma-separated IPv4 addresses; use cloud:ip for non-zero cloud IDs")
	flags.StringVar(&input.ScriptContent, "script_content", "", "Script content (Base64-encoded before sending)")
	flags.StringVar(&input.ScriptFile, "script_file", "", "Readable local script file")
	flags.StringVar(&input.ScriptLanguage, "script_language", jobsystem.DefaultScriptLanguage,
		"Script language: shell, bat, perl, python, powershell")
	flags.StringVar(&input.AccountAlias, "account_alias", "", "Required JOB execution account alias")
	flags.StringVar(&input.ScriptParam, "script_param", "", "Script arguments (Base64-encoded before sending)")
	flags.IntVar(&input.Timeout, "timeout", jobsystem.DefaultScriptTimeout, "Script execution timeout in seconds")
	flags.StringVar(&input.TaskName, "task_name", "", "JOB task name")
	flags.BoolVar(&yes, "yes", false, "Confirm script submission")
	systemcmd.AddCommonRequestFlagsWithoutBody(cmd, &input.Stage, &input.Headers)
	flags.Lookup("header").Usage = "Additional JOB request header (key:value, repeatable; " +
		"identity, tenant, and idempotency headers are unsupported)"
	cmd.MarkFlagsMutuallyExclusive("script_content", "script_file")
	return cmd
}

func runScript(
	runtime *syslib.Runtime, input jobsystem.FastExecuteScriptInput, rawHosts string,
) (*output.Envelope, error) {
	hosts, err := cmdbsystem.ParseHostIPs(rawHosts)
	if err != nil {
		return nil, err
	}
	if err := systemcmd.ValidatePositiveIntFlag("biz", input.BizID); err != nil {
		return nil, err
	}
	if err := systemcmd.ValidatePositiveIntFlag("timeout", input.Timeout); err != nil {
		return nil, err
	}
	if err := systemcmd.ValidateNonEmptyStringFlag("account_alias", input.AccountAlias); err != nil {
		return nil, err
	}
	input.Headers = append([]string{"Accept:application/json"}, input.Headers...)
	script, err := jobsystem.PrepareFastExecuteScript(input)
	if err != nil {
		return nil, err
	}
	if err := validateJobHeaders(input.Headers); err != nil {
		return nil, err
	}
	if err := runtime.EnsureCredential(); err != nil {
		return nil, err
	}

	pendingTargets := map[string]any{"host_id_list": "<derived from resolve_hosts>"}
	jobRequest, err := previewJobRequest(runtime, script, pendingTargets)
	if err != nil {
		return nil, err
	}
	lookup, err := cmdbsystem.LookupBizHosts(runtime, input.BizID, hosts, input.Stage)
	if err != nil {
		return nil, err
	}
	if runtime.DryRun {
		lookup.Preview.Data = map[string]any{
			"shortcut": "job.+run-script",
			"steps": []map[string]any{
				{"name": "resolve_hosts", "action": "cmdb.list_biz_hosts"},
				{
					"name":          "fast_execute_script",
					"action":        "job.fast_execute_script",
					"depends_on":    "resolve_hosts",
					"target_server": pendingTargets,
					"request":       jobRequest,
				},
			},
		}
		return lookup.Preview, nil
	}

	hostIDs, err := resolveTargetIDs(hosts, lookup.Hosts)
	if err != nil {
		return nil, err
	}
	return submitScript(runtime, script, hostIDs)
}

func validateJobHeaders(rawHeaders []string) error {
	headers, err := api.ParseHeaderFlags(rawHeaders)
	if err != nil {
		return output.UserError("request_error", err.Error(), "Use repeatable --header key:value entries")
	}
	for key := range headers {
		if api.IsAuthHeader(key) || strings.EqualFold(key, "X-Bk-Tenant-Id") {
			return output.UserError(
				"invalid_argument",
				"the shortcut uses one identity and tenant across CMDB and JOB",
				"Select both steps' identity and tenant with --context",
			)
		}
		// These headers make a POST eligible for retries in net/http.
		if strings.EqualFold(key, "Idempotency-Key") || strings.EqualFold(key, "X-Idempotency-Key") {
			return output.UserError(
				"invalid_argument",
				"the shortcut does not accept idempotency headers",
				"Remove the idempotency header to avoid automatic retries",
			)
		}
	}
	return nil
}

func previewJobRequest(
	runtime *syslib.Runtime, script *jobsystem.PreparedFastExecuteScript, targets map[string]any,
) (*output.DryRunRequest, error) {
	req, err := script.Request(targets)
	if err != nil {
		return nil, err
	}
	previewRuntime := *runtime
	previewRuntime.DryRun = true
	result, err := syslib.ExecuteRequest(&previewRuntime, req)
	if err != nil {
		return nil, err
	}
	if body, ok := result.DryRunRequest.Body.(map[string]any); ok {
		delete(body, "script_content")
		delete(body, "script_param")
	} else {
		result.DryRunRequest.Body = nil
	}
	return result.DryRunRequest, nil
}

func resolveTargetIDs(requested []cmdbsystem.HostIP, hosts []cmdbsystem.BizHost) ([]int64, error) {
	byIP := make(map[cmdbsystem.HostIP]int64, len(requested))
	for _, host := range requested {
		byIP[host] = 0
	}

	seen := make(map[int64]bool, len(hosts))
	for _, host := range hosts {
		id, expected := byIP[host.HostIP]
		if !expected {
			return nil, hostResolutionError(
				fmt.Sprintf("CMDB returned an unexpected host %d:%s", host.CloudID, host.IP),
			)
		}
		if id != 0 || seen[host.ID] {
			return nil, hostResolutionError(
				fmt.Sprintf("CMDB returned an ambiguous host mapping for %d:%s", host.CloudID, host.IP),
			)
		}
		byIP[host.HostIP] = host.ID
		seen[host.ID] = true
	}

	hostIDs := make([]int64, 0, len(requested))
	for _, host := range requested {
		id := byIP[host]
		if id == 0 {
			return nil, hostResolutionError(
				fmt.Sprintf("CMDB did not find host %d:%s in the business", host.CloudID, host.IP),
			)
		}
		hostIDs = append(hostIDs, id)
	}
	return hostIDs, nil
}

func hostResolutionError(message string) error {
	return output.UserError("host_resolution_failed", message, "Check --biz and --hosts before submitting")
}

func submitScript(
	runtime *syslib.Runtime,
	script *jobsystem.PreparedFastExecuteScript,
	hostIDs []int64,
) (*output.Envelope, error) {
	req, err := script.Request(map[string]any{"host_id_list": hostIDs})
	if err != nil {
		return nil, err
	}
	req.NoRedirect = true
	req.HandleTransportError = func(headers map[string]string, _ error) error {
		return unknownSubmission("JOB submission response could not be received", headers)
	}
	result, err := syslib.ExecuteRequest(runtime, req)
	if err != nil {
		return nil, err
	}
	env := result.Envelope
	if !env.OK {
		return nil, unknownSubmission(fmt.Sprintf("JOB submission returned HTTP %d", env.Status), env.Headers)
	}

	var response struct {
		Result *bool `json:"result"`
		Code   *int  `json:"code"`
		Data   struct {
			ID int64 `json:"job_instance_id"`
		} `json:"data"`
	}
	raw, err := json.Marshal(env.Data)
	if err != nil || json.Unmarshal(raw, &response) != nil || response.Result == nil || response.Code == nil {
		return nil, unknownSubmission("JOB returned an invalid submission result", env.Headers)
	}
	if !*response.Result || *response.Code != 0 {
		if response.Data.ID > 0 {
			return nil, unknownSubmission(
				fmt.Sprintf("JOB reported a failure with job_instance_id %d", response.Data.ID),
				env.Headers,
			)
		}
		return nil, output.SystemError(
			"job_submit_failed",
			fmt.Sprintf("JOB rejected script submission (code %d)", *response.Code),
			"",
		)
	}
	if response.Data.ID <= 0 {
		return nil, unknownSubmission(
			"JOB returned a submission result without a valid job_instance_id",
			env.Headers,
		)
	}
	return env, nil
}

func unknownSubmission(message string, headers map[string]string) error {
	var requestID string
	for key, value := range headers {
		if strings.EqualFold(key, "X-Bkapi-Request-Id") && value != "" {
			requestID = value
			break
		}
	}
	if requestID != "" {
		message += " (request ID " + requestID + ")"
	}
	return output.SystemError("job_submit_unknown", message, "Check JOB history before retrying")
}
