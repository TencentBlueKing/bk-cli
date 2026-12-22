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

package sops

import (
	"math/big"
	"strconv"
	"strings"
	"unicode"

	json "github.com/goccy/go-json"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/output"
	"github.com/TencentBlueKing/bk-cli/internal/requestexec"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

func invalid(message string) error {
	return output.UserError("invalid_argument", message, "See the command's --help for examples")
}

// Validate explicit bodies before dispatch, including file and stdin overrides.
// Keep write payloads intact, including nested user data.
func validateInputs(cmd *cobra.Command, _ []string) error {
	flags := cmd.Flags()
	if err := validateFlags(cmd); err != nil {
		return err
	}
	// Only inspect object bodies whose fields are validated here. Legacy raw
	// overrides (e.g. start_task) go straight to the shared JSON reader.
	switch cmd.Name() {
	case "get_tasks_status", "operate_node", "preview_task_tree", "create_template", "create_template_scheme",
		"create_periodic_task", "modify_cron_for_periodic_task", "modify_constants_for_task",
		"modify_constants_for_periodic_task", "set_periodic_task_enabled":
	default:
		return nil
	}
	schemaHelp, _ := flags.GetBool("body-schema")
	raw, _ := flags.GetString("body")
	// An empty literal means omitted. Required bodies are checked by the runner.
	if raw == "" || schemaHelp {
		return nil
	}
	// Cobra normally checks required flags after PreRunE. Do it before any
	// file or stdin read so an incomplete command cannot wait for its writer.
	if err := cmd.ValidateRequiredFlags(); err != nil {
		return err
	}
	body, err := validatedBody(cmd.Name(), raw)
	if err != nil {
		return err
	}
	return flags.Set("body", body)
}

func validatedBody(action, raw string) (string, error) {
	body, err := requestexec.ResolveBodyJSON(raw)
	if err != nil {
		return "", output.UserError("request_error", err.Error(), "Check --body input")
	}
	var fields map[string]any
	if !decodeInput(body, &fields) || fields == nil {
		return "", invalid("body must be a JSON object")
	}
	if err = validateBody(action, fields); err != nil {
		return "", err
	}
	if action == "get_tasks_status" {
		// Send normalized integer IDs, never floating-point task identifiers.
		body, err = systemcmd.MarshalJSON(fields)
		if err != nil {
			return "", err
		}
	}
	return body, nil
}

// Preserve numeric IDs and constants without a float64 round trip.
func decodeInput(raw string, dest any) bool {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	return json.Valid([]byte(raw)) && decoder.Decode(dest) == nil
}

func validateFlags(cmd *cobra.Command) error {
	flags := cmd.Flags()
	for _, key := range []string{"bk_biz_id", "task_id", "template_id", "page", "page_size"} {
		if !flags.Changed(key) || (key == "template_id" && cmd.Name() == "get_task_list") {
			continue
		}
		n, _ := flags.GetInt(key)
		if err := systemcmd.ValidatePositiveIntFlag(key, n); err != nil {
			return err
		}
	}
	for _, key := range []string{"limit", "offset"} {
		if flags.Changed(key) {
			n, _ := flags.GetInt(key)
			if err := systemcmd.ValidateNonNegativeIntFlag(key, n); err != nil {
				return err
			}
		}
	}
	if scope, _ := flags.GetString("scope"); scope != "" && scope != "cmdb_biz" && scope != "project" {
		return invalid("scope must be cmdb_biz or project")
	}
	switch cmd.Name() {
	case "get_task_status":
		// The view tests raw query strings for truthiness, including "false".
		for _, key := range []string{"with_ex_data", "with_failed_node_info", "with_auto_retry_status"} {
			if flags.Changed(key) {
				if enabled, _ := flags.GetBool(key); !enabled {
					flags.Lookup(key).Changed = false
				}
			}
		}
	case "get_task_list":
		if flags.Changed("template_source") {
			source, _ := flags.GetString("template_source")
			switch source {
			case "business":
				// Task filters match the stored source verbatim.
				return flags.Set("template_source", "project")
			case "project", "common", "onetime":
				return nil
			default:
				return invalid("template_source must be project, business, common or onetime")
			}
		}
	case "get_template_info", "get_template_list":
		if flags.Changed("template_format") {
			format, _ := flags.GetString("template_format")
			if format != "json" && format != "yaml" {
				return invalid("template_format must be json or yaml")
			}
		}
		if flags.Changed("template_source") {
			source, _ := flags.GetString("template_source")
			return validateSource(source)
		}
	}
	return nil
}

func validateSource(source string) error {
	if source != "business" && source != "project" && source != "common" {
		return invalid("template_source must be business, project or common")
	}
	return nil
}

func validateBody(action string, fields map[string]any) error {
	if scope, ok := fields["scope"]; ok && scope != "cmdb_biz" && scope != "project" {
		return invalid("scope must be cmdb_biz or project")
	}
	if source, ok := fields["template_source"]; ok {
		value, _ := source.(string)
		if err := validateSource(value); err != nil {
			return err
		}
	}
	if value, ok := fields["constants"]; ok {
		if _, valid := value.(map[string]any); !valid {
			return invalid("constants must be an object")
		}
	}
	return validateAction(action, fields)
}

func validateAction(action string, fields map[string]any) error {
	switch action {
	case "create_task":
		return validateSelection(fields)
	case "get_tasks_status":
		return validateBatch(fields)
	case "operate_node":
		return validateNode(fields)
	case "preview_task_tree":
		if nodes, ok := fields["exclude_task_nodes_id"]; ok {
			if _, valid := nodes.([]any); !valid {
				return invalid("exclude_task_nodes_id must be a list")
			}
		}
	case "create_template":
		if !objectOrString(fields["pipeline_tree"]) {
			return invalid("pipeline_tree is required")
		}
	case "create_template_scheme":
		if !validSchemeData(fields["data"]) {
			return invalid("data must be a non-empty list of node IDs or a JSON-encoded list")
		}
		return requireName(fields)
	case "create_periodic_task", "modify_cron_for_periodic_task":
		if cron, ok := fields["cron"].(map[string]any); !ok || len(cron) == 0 {
			return invalid("cron must be a non-empty object")
		}
		if action == "create_periodic_task" {
			return requireName(fields)
		}
	case "modify_constants_for_task", "modify_constants_for_periodic_task":
		if fields["constants"] == nil {
			return invalid("constants is required")
		}
	case "set_periodic_task_enabled":
		if _, ok := fields["enabled"].(bool); !ok {
			return invalid("enabled must be explicitly set to true or false")
		}
	}
	return nil
}

func objectOrString(value any) bool {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v) != ""
	case map[string]any:
		return len(v) > 0
	}
	return false
}

func validSchemeData(value any) bool {
	if text, ok := value.(string); ok {
		if err := json.Unmarshal([]byte(text), &value); err != nil {
			return false
		}
	}
	items, ok := value.([]any)
	if !ok || len(items) == 0 {
		return false
	}
	for _, item := range items {
		if id, _ := item.(string); strings.TrimSpace(id) == "" {
			return false
		}
	}
	return true
}

func requireName(fields map[string]any) error {
	name, _ := fields["name"].(string)
	return systemcmd.ValidateNonEmptyStringFlag("name", name)
}

func validateNode(fields map[string]any) error {
	node, _ := fields["node_id"].(string)
	if strings.TrimSpace(node) == "" {
		return invalid("node_id is required")
	}
	for _, key := range []string{"inputs", "data"} {
		if value, exists := fields[key]; exists {
			if _, ok := value.(map[string]any); !ok {
				return invalid(key + " must be an object")
			}
		}
	}
	switch fields["action"] {
	case "skip_exg":
		if id, _ := fields["flow_id"].(string); strings.TrimSpace(id) == "" {
			return invalid("skip_exg requires flow_id")
		}
	case "retry", "skip", "callback", "pause_subproc", "resume_subproc":
	default:
		return invalid("missing or unsupported node action")
	}
	return nil
}

func validateBatch(fields map[string]any) error {
	ids, _ := fields["task_id_list"].([]any)
	if len(ids) == 0 || len(ids) > 50 {
		return invalid("task_id_list must contain 1 to 50 task IDs")
	}
	for i, id := range ids {
		if positiveInteger(id) {
			continue
		}
		// Older clients also accepted integral JSON numbers such as 1.0 and 1e1.
		// Check the exact value before conversion to avoid silently changing an ID.
		number, ok := id.(json.Number)
		if !ok || !strings.ContainsAny(number.String(), ".eE") {
			return invalid("task_id_list must contain positive integers")
		}
		value, ok := new(big.Rat).SetString(number.String())
		if !ok || !value.IsInt() || value.Sign() <= 0 || !value.Num().IsInt64() {
			return invalid("task_id_list must contain positive integers")
		}
		ids[i] = json.Number(value.Num().String())
	}
	if value, ok := fields["include_children_status"]; ok {
		if _, valid := value.(bool); !valid {
			return invalid("include_children_status must be a boolean")
		}
	}
	return nil
}

func positiveInteger(value any) bool {
	number, ok := value.(json.Number)
	if !ok {
		return false
	}
	n, err := number.Int64()
	return err == nil && n > 0
}

func validateSelection(fields map[string]any) error {
	if err := requireName(fields); err != nil {
		return err
	}
	value, exists := fields["template_schemes_id"]
	if !exists {
		return nil
	}
	if ids, ok := value.([]any); ok && len(ids) == 0 {
		return nil
	}
	if err := validateSchemeIDs(value); err != nil {
		return err
	}
	if _, exists := fields["pipeline_tree"]; exists {
		return invalid("template_schemes_id conflicts with pipeline_tree")
	}
	for _, key := range []string{"exclude_task_nodes_id", "execute_task_nodes_id"} {
		if value, ok := fields[key]; ok {
			if nodes, valid := value.([]any); !valid || len(nodes) > 0 {
				return invalid("template_schemes_id conflicts with " + key)
			}
		}
	}
	return nil
}

// SOPS converts all-decimal strings to numeric IDs. Preserve named keys verbatim.
func schemeKey(key string) string {
	for _, r := range key {
		if !unicode.IsDigit(r) {
			return key
		}
	}
	digits := strings.Map(func(r rune) rune {
		if r <= '9' {
			return r
		}
		// Unicode decimal digits occur in consecutive sets of ten, starting at zero.
		start := r
		for unicode.IsDigit(start - 1) {
			start--
		}
		return '0' + (r-start)%10
	}, key)
	return strings.TrimLeft(digits, "0")
}

func validateSchemeIDs(value any) error {
	ids, ok := value.([]any)
	if !ok {
		ids = []any{value}
	}
	if len(ids) == 0 {
		return invalid("template_schemes_id cannot be empty")
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		key, ok := id.(string)
		if !ok {
			number, numeric := id.(json.Number)
			if !numeric || !positiveInteger(number) {
				return invalid("expected a non-empty scheme ID or positive integer")
			}
			key = number.String()
		}
		if strings.TrimSpace(key) == "" {
			return invalid("expected a non-empty scheme ID or positive integer")
		}
		key = schemeKey(key)
		if key == "" {
			return invalid("scheme IDs must be positive")
		}
		if n, err := strconv.Atoi(key); err == nil && n <= 0 {
			return invalid("scheme IDs must be positive")
		}
		if seen[key] {
			return invalid("duplicate template_schemes_id: " + key)
		}
		seen[key] = true
	}
	return nil
}

func parseSchemeFlag(raw string) (any, error) {
	raw = strings.TrimSpace(raw)
	if n, err := strconv.Atoi(raw); err == nil {
		if n <= 0 {
			return nil, invalid("scheme IDs must be positive")
		}
		return n, nil
	}
	if strings.HasPrefix(raw, "[") || strings.HasPrefix(raw, "{") || strings.HasPrefix(raw, "\"") {
		var ids any
		if !decodeInput(raw, &ids) {
			return nil, invalid("invalid template_schemes_id JSON")
		}
		if err := validateSchemeIDs(ids); err != nil {
			return nil, err
		}
		return json.RawMessage(raw), nil
	}
	return raw, validateSchemeIDs(raw)
}
