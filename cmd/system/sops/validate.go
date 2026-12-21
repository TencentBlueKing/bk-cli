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
	"strconv"
	"strings"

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
// Keep the original JSON text so nested user data is never re-encoded.
func validateInputs(cmd *cobra.Command, _ []string) error {
	flags := cmd.Flags()
	for _, key := range []string{"bk_biz_id", "task_id", "template_id", "limit", "page", "page_size"} {
		if flags.Changed(key) {
			n, _ := flags.GetInt(key)
			if err := systemcmd.ValidatePositiveIntFlag(key, n); err != nil {
				return err
			}
		}
	}
	if scope, _ := flags.GetString("scope"); scope != "" && scope != "cmdb_biz" && scope != "project" {
		return invalid("scope must be cmdb_biz or project")
	}
	if flags.Changed("template_source") && !(cmd.Name() == "create_task" && flags.Changed("body")) {
		source, _ := flags.GetString("template_source")
		if err := validateSource(source); err != nil {
			return err
		}
	}
	schemaHelp, _ := flags.GetBool("body-schema")
	if !flags.Changed("body") || schemaHelp {
		return nil
	}
	raw, _ := flags.GetString("body")
	body, err := requestexec.ResolveBodyJSON(raw)
	if err != nil {
		return output.UserError("request_error", err.Error(), "Check --body input")
	}
	fields, err := systemcmd.ParseJSONObjectFlag("body", body)
	if err != nil {
		return err
	}
	if err = validateBody(cmd.Name(), fields); err != nil {
		return err
	}
	return flags.Set("body", body)
}

func validateSource(source string) error {
	if source != "business" && source != "common" {
		return invalid("template_source must be business or common")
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
			return invalid("data must be a list of node IDs or a JSON-encoded list")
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
	if !ok {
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
	for _, id := range ids {
		if !positiveInteger(id) {
			return invalid("task_id_list must contain positive integers")
		}
	}
	if value, ok := fields["include_children_status"]; ok {
		if _, valid := value.(bool); !valid {
			return invalid("include_children_status must be a boolean")
		}
	}
	return nil
}

func positiveInteger(value any) bool {
	number, ok := value.(float64)
	return ok && number > 0 && number == float64(int64(number))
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

func validateSchemeIDs(value any) error {
	ids, ok := value.([]any)
	if !ok {
		ids = []any{value}
	}
	if len(ids) == 0 {
		return invalid("template_schemes_id cannot be empty")
	}
	for _, id := range ids {
		if positiveInteger(id) {
			continue
		}
		s, _ := id.(string)
		if strings.TrimSpace(s) == "" {
			return invalid("expected a non-empty scheme ID or positive integer")
		}
		if n, err := strconv.Atoi(s); err == nil && n <= 0 {
			return invalid("scheme IDs must be positive")
		}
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
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			return nil, invalid("invalid template_schemes_id JSON")
		}
		if err := validateSchemeIDs(ids); err != nil {
			return nil, err
		}
		return json.RawMessage(raw), nil
	}
	return raw, validateSchemeIDs(raw)
}
