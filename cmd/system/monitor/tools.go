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

package monitor

import (
	"fmt"
	"maps"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/cmd/system/internal/monitorapi"
	"github.com/TencentBlueKing/bk-cli/internal/output"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

func newToolsSpec(byName map[string]tool) systemcmd.SystemSpec {
	return systemcmd.SystemSpec{
		Name:        "tools",
		Description: "Search tools or read one server contract",
		RegisterGoActions: func(parent *cobra.Command, deps systemcmd.BuildDeps) error {
			parent.AddCommand(newSearchToolsCmd(deps), newSchemaCmd(deps, byName))
			return nil
		},
	}
}

func newSearchToolsCmd(deps systemcmd.BuildDeps) *cobra.Command {
	var biz, category, capability string
	var availableOnly bool
	var page int
	cmd := &cobra.Command{
		Use:   "search",
		Short: "Search Monitor API tools for one business",
		Long: `Search tools for one business.

permission_state=requires_resource means a concrete resource is still needed.
It is neither denial nor grant. Use monitor permission check after choosing the resource.`,
		Example: "  bk-cli monitor tools search --bk_biz_id <bk_biz_id> --category log\n" +
			"  bk-cli monitor tools search --bk_biz_id <bk_biz_id> --capability query",
		Args: cobra.NoArgs,
		RunE: runMonitor(deps, func(cmd *cobra.Command, rt *monitorapi.Runtime) error {
			if err := monitorapi.RequireBiz(biz); err != nil {
				return err
			}
			body := map[string]any{
				"bk_biz_id":      biz,
				"available_only": availableOnly,
				"page_size":      100,
				"page":           page,
				"for_cli":        true,
			}
			if page < 1 {
				return monitorapi.InputError("invalid_page", "--page 必须大于 0。")
			}
			if category != "" {
				body["category"] = categoryFor(category)
			}
			if capability != "" {
				body["capability"] = capability
			}
			reply, err := monitorapi.Call(rt, "lookup_tool", body)
			if err != nil || reply.IsDryRun() {
				return printReply(cmd, reply, err)
			}
			data := monitorapi.Map(reply.Data)
			if data == nil || monitorapi.List(data["tools"]) == nil {
				return monitorapi.InputError("invalid_catalog", "服务端未返回有效工具目录。")
			}
			reviewed := []any{}
			for _, item := range monitorapi.List(data["tools"]) {
				card := monitorapi.Map(item)
				if command := commandForTool(card); command != "" {
					card["command"] = command
					reviewed = append(reviewed, card)
				}
			}
			data["tools"] = reviewed
			return writeMonitorEnvelope(cmd, reply.Envelope(data))
		}),
	}
	addProfileFlags(cmd)
	cmd.Flags().StringVar(&biz, "bk_biz_id", "", "Business ID")
	cmd.Flags().IntVar(&page, "page", 1, "Catalog page, starting at 1 (100 entries per page)")
	cmd.Flags().StringVar(&category, "category", "", "CLI module or API category, such as log or alert")
	cmd.Flags().StringVar(
		&capability,
		"capability",
		"",
		"Capability: discovery, query, analysis, detail, relation, mutation, export",
	)
	cmd.Flags().BoolVar(
		&availableOnly,
		"available_only",
		false,
		"Hide tools explicitly denied; keep requires_resource",
	)
	return cmd
}

func newSchemaCmd(deps systemcmd.BuildDeps, byName map[string]tool) *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:     "schema",
		Short:   "Show the current server contract for one tool",
		Example: "  bk-cli monitor tools schema --tool search_logs",
		Args:    cobra.NoArgs,
		RunE: runMonitor(deps, func(cmd *cobra.Command, rt *monitorapi.Runtime) error {
			change, write := catalogData.ByChange[name]
			if _, ok := byName[name]; !ok && !write {
				return monitorapi.InputError(
					"invalid_tool",
					"未知的监控工具；先运行 bk-cli monitor tools search --bk_biz_id <bk_biz_id>。",
				)
			}
			request := map[string]any{"tool_name": name}
			if write {
				request["for_config"] = true
			}
			reply, err := monitorapi.Call(rt, "lookup_tool_schema", request)
			if err == nil && !reply.IsDryRun() && write {
				contract := monitorapi.Map(reply.Data)
				permission := monitorapi.Map(contract["permission"])
				if contract["tool_name"] != name || permission["mode"] != "management" ||
					permission["action_id"] != change.ConfigAction ||
					monitorapi.Map(contract["execution"])["requires_confirmation"] != true {
					return monitorapi.InputError("config_contract_changed", "服务端未返回匹配的配置契约。")
				}
				contract["command"] = commandName(name)
				contract["confirmation_flag"] = "--confirm"
				contract["gateway_resource"] = name
			}
			return printReply(cmd, reply, err)
		}),
	}
	addProfileFlags(cmd)
	cmd.Flags().StringVar(&name, "tool", "", "Monitor API tool name")
	return cmd
}

// check runs the Unified Tool Search decision chain without executing the data tool.
func check(rt *monitorapi.Runtime, biz, name string, values map[string]any) (map[string]any, error) {
	if item, ok := catalogData.ByChange[name]; ok {
		if rt.DryRun {
			return nil, monitorapi.InputError("dry_run_not_supported", "权限检查需要服务端判定。")
		}
		params := map[string]any{
			"tool_name":           name,
			"bk_biz_id":           biz,
			"for_config":          true,
			"include_apply_guide": true,
		}
		decision, step, err := permissionDecision(rt, name, params, nil, nil)
		if err != nil {
			return nil, err
		}
		if decision != nil {
			return nil, preservePermissionTarget(decision, rt.ContextName, name, biz, nil)
		}
		return map[string]any{
			"decision":      "ready",
			"tool":          name,
			"bk_biz_id":     biz,
			"config_action": item.ConfigAction,
			"steps":         []any{step},
			"next":          commandName(name) + " --help",
			"meaning":       "管理权限预检通过。写入时仍需确认并校验资源归属。",
		}, nil
	}
	var steps []map[string]any
	catalog, err := monitorapi.Call(
		rt,
		"lookup_tool",
		map[string]any{"tool_name": name, "bk_biz_id": biz, "available_only": false},
	)
	if err != nil {
		return nil, err
	}
	if catalog.IsDryRun() {
		return nil, monitorapi.InputError(
			"dry_run_not_supported",
			"permission check/apply 需要真实服务端判定，不支持 --dry-run。",
		)
	}
	cards := monitorapi.List(monitorapi.Map(catalog.Data)["tools"])
	var card map[string]any
	if len(cards) > 0 {
		card = monitorapi.Map(cards[0])
	}
	if card["name"] != name {
		return nil, &monitorapi.Decision{
			Code:      "catalog_mismatch",
			Message:   "工具目录没有返回该精确工具。",
			ExitCode:  output.ExitCodeSystemError,
			RequestID: catalog.RequestID,
		}
	}
	if card["risk"] != "query" || card["requires_confirmation"] != false {
		return nil, &monitorapi.Decision{
			Code:      "readonly_contract_changed",
			Message:   "服务端工具不再是只读契约，已停止。",
			ExitCode:  output.ExitCodeSystemError,
			RequestID: catalog.RequestID,
		}
	}
	steps = append(steps, map[string]any{
		"step": "tool_search", "request_id": catalog.RequestID, "permission_state": card["permission_state"],
		"required_context": card["required_context"], "prerequisites": card["prerequisites"],
	})
	schema, err := monitorapi.Call(rt, "lookup_tool_schema", map[string]any{"tool_name": name})
	if err != nil {
		return nil, err
	}
	contract := monitorapi.Map(schema.Data)
	context, unused := monitorapi.ResourceContext(contract, values)
	permission := monitorapi.Map(contract["permission"])
	steps = append(steps, map[string]any{
		"step":            "contract",
		"request_id":      schema.RequestID,
		"catalog_version": contract["catalog_version"],
		"permission_mode": permission["mode"],
		"fallback_on":     permission["fallback_on"],
		"ignored_fields":  unused,
	})
	body := map[string]any{"tool_name": name, "bk_biz_id": biz, "include_apply_guide": true}
	if len(context) > 0 {
		body["resource_context"] = context
	}
	decision, step, err := permissionDecision(rt, name, body, context, permission)
	if err != nil {
		return nil, err
	}
	steps = append(steps, step)
	if decision != nil {
		if monitorapi.IsResourceDecision(decision.Code) {
			decision.Next = nextCommands(name, biz)
		}
		decision.Steps = steps
		return nil, preservePermissionTarget(decision, rt.ContextName, name, biz, context)
	}
	return map[string]any{
		"decision": "ready", "tool": name, "bk_biz_id": biz, "steps": steps,
		"next":    commandName(name) + " --help",
		"meaning": "服务端预检通过。真正执行时仍会重新鉴权；结果不缓存、不当凭据。",
	}, nil
}

func permissionDecision(
	rt *monitorapi.Runtime,
	name string,
	body, context, permission map[string]any,
) (*monitorapi.Decision, map[string]any, error) {
	config := body["for_config"] == true
	var target monitorapi.ConfigScope
	if config {
		biz, _ := body["bk_biz_id"].(string)
		target = monitorapi.ConfigScope{
			Tool:     name,
			Action:   catalogData.ByChange[name].ConfigAction,
			Business: biz,
		}
		if target.Action == "" || biz == "" {
			return nil, nil, invalidPermissionResponse("")
		}
	}
	reply, err := monitorapi.Call(rt, "lookup_permissions", body)
	if err != nil {
		judgment, ok := monitorapi.IsJudgment(err)
		if !ok {
			return nil, nil, err
		}
		// Only a denial for this exact write can produce an IAM application.
		if config && judgment.Code == "permission_missing" && judgment.DeniedScope != target {
			return nil, nil, invalidPermissionResponse(judgment.RequestID)
		}
		return judgment, map[string]any{
			"step":             "permission",
			"request_id":       judgment.RequestID,
			"resource_context": context,
			"decision":         judgment.Code,
		}, nil
	}
	data := monitorapi.Map(reply.Data)
	scopes := monitorapi.List(data["scopes"])
	if len(scopes) != 1 || monitorapi.Map(scopes[0])["tool_name"] != name {
		return nil, nil, invalidPermissionResponse(reply.RequestID)
	}
	state := monitorapi.Map(scopes[0])
	if config && (data["config_action"] != target.Action || monitorapi.ManagementScope(state) != target ||
		(state["state"] != "granted" && state["state"] != "missing")) {
		return nil, nil, invalidPermissionResponse(reply.RequestID)
	}
	_, hasState := state["state"]
	state = normalizeLegacyPermissionState(state, permission, body["bk_biz_id"])
	missing := monitorapi.List(data["missing_permissions"])
	authorized, hasAuthorization := data["authorized"].(bool)
	granted := state["state"] == "granted" || state["state"] == "exempt"
	if state["state"] == nil ||
		!hasAuthorization || authorized != granted ||
		(authorized && len(missing) > 0) ||
		(state["authorized"] != nil && state["authorized"] != authorized) {
		return nil, nil, invalidPermissionResponse(reply.RequestID)
	}
	step := map[string]any{
		"step": "permission", "request_id": reply.RequestID, "resource_context": context,
		"state": state["state"], "authorization_source": state["authorization_source"],
	}
	if authorized {
		return nil, step, nil
	}
	if !hasState && state["authorization_source"] == "legacy_mcp" {
		targets := legacyPermissionTargets(name, body["bk_biz_id"], legacyActions(permission), missing)
		if len(targets) == 0 {
			return nil, nil, invalidPermissionResponse(reply.RequestID)
		}
		return &monitorapi.Decision{
			Code: "permission_missing", Message: "服务端明确判定无权。下列权限均需满足。",
			ExitCode: output.ExitCodeUserError, RequestID: reply.RequestID, AllOf: targets,
		}, step, nil
	}
	decision := monitorapi.StateDecision(state)
	if decision == nil {
		decision = monitorapi.StateDecision(map[string]any{})
	}
	decision.RequestID = reply.RequestID
	return decision, step, nil
}

func invalidPermissionResponse(requestID string) *monitorapi.Decision {
	return &monitorapi.Decision{
		Code: "permission_response_invalid", Message: "权限响应无法确认当前工具的授权结论或缺失项。",
		ExitCode: output.ExitCodeSystemError, RequestID: requestID,
	}
}

func legacyActions(contract map[string]any) map[string]bool {
	action, _ := contract["action_id"].(string)
	if action == "" {
		return nil
	}
	actions := map[string]bool{action: true}
	if raw, exists := contract["additional_action_ids"]; exists {
		ids, ok := raw.([]any)
		if !ok {
			return nil
		}
		for _, item := range ids {
			id, ok := item.(string)
			if !ok || id == "" || actions[id] {
				return nil
			}
			actions[id] = true
		}
	}
	return actions
}

// Missing entries in the single-action response can omit the tool name. The caller
// has already matched the only scope to the requested tool, action, and business.
func legacyPermissionTargets(name string, biz any, actions map[string]bool, missing []any) []map[string]string {
	targets := make([]map[string]string, 0, len(missing))
	seen := make(map[string]bool, len(missing))
	for _, raw := range missing {
		entry := monitorapi.Map(raw)
		action, _ := entry["action_id"].(string)
		tool, hasTool := entry["tool_name"]
		authorized, hasAuthorization := entry["authorized"]
		resource := monitorapi.Map(entry["resource"])
		if !actions[action] || seen[action] || (hasTool && tool != name) ||
			(!hasTool && len(actions) != 1) || (hasAuthorization && authorized != false) ||
			fmt.Sprint(resource["bk_biz_id"]) != fmt.Sprint(biz) {
			return nil
		}
		seen[action] = true
		target := map[string]string{"action_id": action, "resource_type": "space"}
		if actionName, ok := entry["action_name"].(string); ok && actionName != "" {
			target["action_name"] = actionName
		}
		if applyURL := monitorapi.ApplyURL(entry["apply_url"]); applyURL != "" {
			target["apply_url"] = applyURL
		}
		targets = append(targets, target)
	}
	return targets
}

// Older space-scoped APIs return an explicit authorization boolean without a state.
// Accept that contract only when the server schema, action and business all match.
// This normalizes a server decision; it never derives permission from the catalog.
func normalizeLegacyPermissionState(scope, permission map[string]any, biz any) map[string]any {
	if _, exists := scope["state"]; exists {
		return scope
	}
	action, hasAction := permission["action_id"].(string)
	authorized, hasAuthorization := scope["authorized"].(bool)
	_, hasMode := permission["mode"]
	resource := monitorapi.Map(scope["resource"])
	actions := legacyActions(permission)
	if hasMode || !hasAction || action == "" || !hasAuthorization ||
		permission["resource_type"] != "space" || permission["resource_arg"] != "bk_biz_id" ||
		scope["action_id"] != action || biz == nil || resource["bk_biz_id"] == nil ||
		fmt.Sprint(resource["bk_biz_id"]) != fmt.Sprint(biz) ||
		actions == nil || !maps.Equal(legacyActions(scope), actions) {
		return scope
	}
	state := maps.Clone(scope)
	state["state"] = "missing"
	if authorized {
		state["state"] = "granted"
	}
	state["authorization_source"] = "legacy_mcp"
	return state
}

func categoryFor(value string) string {
	for _, item := range modules {
		if item.Name == value || item.Category == value {
			return item.Category
		}
	}
	return value
}

func commandForTool(card map[string]any) string {
	name, _ := card["name"].(string)
	if change, ok := catalogData.ByChange[name]; ok {
		if card["risk"] != "mutation" || card["requires_confirmation"] != true ||
			card["config_action"] != change.ConfigAction {
			return ""
		}
	} else if card["risk"] != "query" || card["requires_confirmation"] != false {
		return ""
	}
	return commandName(name)
}
