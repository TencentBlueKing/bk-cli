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

// Package apigateway implements shortcuts mounted under bk-cli apigateway.
package apigateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/output"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
	"github.com/TencentBlueKing/bk-cli/internal/validate"
)

const (
	listGateways  = "apigateway.list_gateways"
	listAPIs      = "apigateway.list_gateway_apis"
	getAPIDetails = "apigateway.retrieve_gateway_api_details"
	maxGateways   = 20
	maxCandidates = 100
)

type findAPIOptions struct {
	actions   *syslib.ActionCatalog
	gateway   string
	keyword   string
	stageName string
	stage     string
	headers   []string
	emitCall  bool
}

type apiCandidate struct {
	GatewayName string `json:"gateway_name"`
	APIName     string `json:"api_name"`
	Description string `json:"description,omitempty"`
	Method      string `json:"method,omitempty"`
	Path        string `json:"path,omitempty"`
}

type findAPIResult struct {
	Gateway           string         `json:"gateway,omitempty"`
	Keyword           string         `json:"keyword"`
	StageName         string         `json:"stage_name"`
	Complete          bool           `json:"complete"`
	IncompleteCause   string         `json:"incomplete_cause,omitempty"`
	Candidates        []apiCandidate `json:"candidates"`
	DetailUnavailable string         `json:"detail_unavailable,omitempty"`
	Detail            map[string]any `json:"detail,omitempty"`
	Call              string         `json:"call,omitempty"`
	CallUnavailable   string         `json:"call_unavailable,omitempty"`
}

// RequiredActions lists the YAML actions used by the API discovery workflow.
func RequiredActions() []string {
	return []string{listGateways, listAPIs, getAPIDetails}
}

// NewFindAPICmd builds the API discovery workflow.
func NewFindAPICmd(deps systemcmd.BuildDeps, actions *syslib.ActionCatalog) *cobra.Command {
	opts := findAPIOptions{actions: actions}
	cmd := &cobra.Command{
		Use:   "+find-api",
		Short: "Find public APIs and show details for a unique match",
		Long: "Search API names, descriptions and labels. Without --gateway, search up to 20 visible gateways. " +
			"For a unique result from a complete search, retrieve the details of the released API.",
		Example: "  bk-cli apigateway +find-api --gateway bk-iam --keyword system --emit-call\n" +
			"  bk-cli apigateway +find-api --gateway bk-iam --keyword system --stage_name testing --dry-run",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := opts.validate(cmd.Flags().Changed("gateway")); err != nil {
				return err
			}
			runtime, err := systemcmd.ResolveRuntime(deps)
			if err != nil {
				return err
			}
			env, err := opts.run(runtime)
			if err != nil {
				return err
			}
			return output.WriteCommandEnvelope(cmd, env)
		},
	}
	cmd.Flags().StringVar(
		&opts.keyword,
		"keyword",
		"",
		"Required search keyword in the API name, description or labels",
	)
	cmd.Flags().StringVar(&opts.gateway, "gateway", "", "Restrict the search to this gateway")
	cmd.Flags().StringVar(&opts.stageName, "stage_name", "prod", "Released stage of the target API")
	cmd.Flags().BoolVar(&opts.emitCall, "emit-call", false, "Include a dry-run command template for a unique match")
	systemcmd.AddCommonRequestFlagsWithoutBody(cmd, &opts.stage, &opts.headers)
	return cmd
}

func (o *findAPIOptions) validate(gatewayFlagSet bool) error {
	o.keyword = strings.TrimSpace(o.keyword)
	if o.keyword == "" {
		return output.UserError(
			"invalid_argument",
			"--keyword is required",
			"Provide a non-blank API search keyword",
		)
	}
	if gatewayFlagSet {
		if err := validate.ValidateGatewayName(o.gateway); err != nil {
			return output.UserError(
				"invalid_gateway_name",
				err.Error(),
				"Pass a gateway name such as bk-iam",
			)
		}
	}
	if !stageNamePattern.MatchString(o.stageName) {
		return output.UserError(
			"invalid_argument",
			"--stage_name is invalid",
			"Pass a released stage such as prod",
		)
	}
	return nil
}

func (o *findAPIOptions) run(runtime *syslib.Runtime) (*output.Envelope, error) {
	if runtime.DryRun {
		return o.preview(runtime)
	}
	result, err := o.search(runtime)
	if err != nil {
		return nil, err
	}
	if result.Complete && len(result.Candidates) == 1 {
		if err := o.readDetail(runtime, result); err != nil {
			return nil, err
		}
	}
	return output.SuccessData(result), nil
}

func (o *findAPIOptions) search(runtime *syslib.Runtime) (*findAPIResult, error) {
	gateways, err := o.gatewayNames(runtime)
	if err != nil {
		return nil, err
	}
	result := &findAPIResult{
		Gateway:    o.gateway,
		Keyword:    o.keyword,
		StageName:  o.stageName,
		Complete:   true,
		Candidates: make([]apiCandidate, 0),
	}
	if len(gateways) > maxGateways {
		result.Complete = false
		result.IncompleteCause = "gateway_limit"
		gateways = gateways[:maxGateways]
	}

	for _, gateway := range gateways {
		data, err := o.read(runtime, listAPIs, o.apiSearchParams(gateway))
		if err != nil {
			return nil, err
		}
		records, err := listRecords(listAPIs, data)
		if err != nil {
			return nil, err
		}
		available := maxCandidates - len(result.Candidates)
		for _, item := range records[:min(len(records), available)] {
			description, _ := item.fields["description"].(string)
			method, _ := item.fields["method"].(string)
			path, _ := item.fields["path"].(string)
			result.Candidates = append(result.Candidates, apiCandidate{
				GatewayName: gateway,
				APIName:     item.name,
				Description: description,
				Method:      method,
				Path:        path,
			})
		}
		if len(records) > available {
			result.Complete = false
			result.IncompleteCause = "candidate_limit"
			break
		}
	}
	return result, nil
}

func (o *findAPIOptions) gatewayNames(runtime *syslib.Runtime) ([]string, error) {
	if o.gateway != "" {
		return []string{o.gateway}, nil
	}
	data, err := o.read(runtime, listGateways, nil)
	if err != nil {
		return nil, err
	}
	records, err := listRecords(listGateways, data)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(records))
	for _, item := range records {
		if validate.ValidateGatewayName(item.name) != nil {
			return nil, invalidResponse(listGateways, "expected a valid gateway name")
		}
		names = append(names, item.name)
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func (o *findAPIOptions) apiSearchParams(gateway string) map[string]any {
	return map[string]any{
		"gateway_name": gateway,
		"keyword":      o.keyword,
		"fields":       "name,description,method,path",
	}
}

func (o *findAPIOptions) readDetail(runtime *syslib.Runtime, result *findAPIResult) error {
	candidate := result.Candidates[0]
	env, err := o.request(runtime, getAPIDetails, map[string]any{
		"gateway_name": candidate.GatewayName,
		"api_name":     candidate.APIName,
		"stage_name":   o.stageName,
	})
	if err != nil {
		return err
	}
	// The list represents current resources. Published stage snapshots can differ.
	if env.Status == http.StatusNotFound {
		result.DetailUnavailable = "not_found_in_stage"
		return nil
	}
	data, err := responseData(getAPIDetails, env)
	if err != nil {
		return err
	}
	detail, ok := data.(map[string]any)
	name, _ := detail["name"].(string)
	if !ok || name != candidate.APIName {
		return invalidResponse(getAPIDetails, "expected details for the selected API")
	}
	result.Detail = detail
	if o.emitCall {
		result.Call, result.CallUnavailable = apiCallTemplate(
			runtime.ContextName,
			candidate.GatewayName,
			o.stageName,
			detail,
		)
	}
	return nil
}

func (o *findAPIOptions) request(
	runtime *syslib.Runtime, action string, params map[string]any,
) (*output.Envelope, error) {
	result, err := o.actions.Call(runtime, action, syslib.ActionInput{
		Params:  params,
		Stage:   o.stage,
		Headers: o.headers,
	})
	if err != nil {
		return nil, err
	}
	if result == nil || result.Envelope == nil {
		return nil, invalidResponse(action, "missing result envelope")
	}
	return result.Envelope, nil
}

func (o *findAPIOptions) read(runtime *syslib.Runtime, action string, params map[string]any) (any, error) {
	env, err := o.request(runtime, action, params)
	if err != nil {
		return nil, err
	}
	return responseData(action, env)
}

func responseData(action string, env *output.Envelope) (any, error) {
	if !env.OK {
		return nil, output.SystemError(
			"upstream_request_failed",
			fmt.Sprintf(
				"%s returned HTTP %d",
				action,
				env.Status,
			),
			"Check the discovery stage and credentials",
		)
	}
	body, ok := env.Data.(map[string]any)
	if !ok {
		return nil, invalidResponse(action, "expected a JSON object")
	}
	if hasBusinessError(body) {
		return nil, output.SystemError("upstream_business_error", action+" returned a business error",
			"Call the action directly to inspect the upstream response")
	}
	return body["data"], nil
}

func hasBusinessError(body map[string]any) bool {
	if body["error"] != nil || body["result"] == false {
		return true
	}
	code, ok := body["code"]
	return ok && code != json.Number("0") && code != "0"
}

func invalidResponse(action, reason string) error {
	return output.SystemError("invalid_upstream_response", action+": "+reason, "Inspect the upstream API response")
}

func (o *findAPIOptions) preview(runtime *syslib.Runtime) (*output.Envelope, error) {
	firstAction := listAPIs
	params := o.apiSearchParams(o.gateway)
	steps := make([]map[string]any, 0, 3)
	if o.gateway == "" {
		firstAction = listGateways
		params = nil
		steps = append(steps, map[string]any{"action": listGateways})
	}
	search := map[string]any{"action": listAPIs, "keyword": o.keyword}
	if o.gateway == "" {
		search["depends_on"] = listGateways
		search["max_gateways"] = maxGateways
	} else {
		search["gateway_name"] = o.gateway
	}
	steps = append(steps, search, map[string]any{
		"action":     getAPIDetails,
		"depends_on": listAPIs,
		"when":       "one match in a complete search",
		"stage_name": o.stageName,
	})
	env, err := o.request(runtime, firstAction, params)
	if err != nil {
		return nil, err
	}
	env.Data = map[string]any{"shortcut": "apigateway.+find-api", "steps": steps, "emit_call": o.emitCall}
	return env, nil
}

type namedRecord struct {
	name   string
	fields map[string]any
}

func listRecords(action string, data any) ([]namedRecord, error) {
	items, ok := data.([]any)
	if !ok {
		return nil, invalidResponse(action, "expected a data array")
	}
	records := make([]namedRecord, 0, len(items))
	for _, item := range items {
		record, ok := item.(map[string]any)
		name, _ := record["name"].(string)
		if !ok || strings.TrimSpace(name) == "" {
			return nil, invalidResponse(action, "expected a named list entry")
		}
		records = append(records, namedRecord{name: name, fields: record})
	}
	return records, nil
}

var (
	stageNamePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,19}$`)
	pathVariable     = regexp.MustCompile(`\{([a-zA-Z0-9_]+)\}`)
)

func apiCallTemplate(contextName, gateway, stage string, detail map[string]any) (string, string) {
	method, _ := detail["method"].(string)
	method = strings.ToUpper(method)
	if !supportedMethod(method) {
		return "", "Select a concrete HTTP method using the API details"
	}
	path, _ := detail["path"].(string)
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") ||
		strings.ContainsAny(path, "?#\\*") || strings.ContainsFunc(path, unicode.IsControl) {
		return "", "The API details do not contain a concrete request path"
	}

	args := []string{
		"bk-cli", "api", shellQuote(gateway), method, shellQuote(path),
		"--context=" + shellQuote(contextName), "--stage=" + shellQuote(stage),
	}
	pathValues := map[string]string{}
	for _, match := range pathVariable.FindAllStringSubmatch(path, -1) {
		pathValues[match[1]] = "<" + match[1] + ">"
	}
	if strings.ContainsAny(pathVariable.ReplaceAllString(path, ""), "{}") {
		return "", "Fill in the path variables using the API details"
	}
	if len(pathValues) > 0 {
		pathJSON, err := json.Marshal(pathValues)
		if err != nil {
			return "", "Fill in the path variables using the API details"
		}
		args = append(args, "--path", shellQuote(string(pathJSON)))
	}
	return strings.Join(append(args, "--dry-run"), " "), ""
}

func supportedMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch,
		http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}
