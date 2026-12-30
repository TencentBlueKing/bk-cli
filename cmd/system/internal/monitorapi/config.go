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

package monitorapi

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/TencentBlueKing/bk-cli/internal/output"
)

var configTools = map[string]Endpoint{}

// RegisterConfig installs a reviewed operation separately from the read catalog.
func RegisterConfig(name string, endpoint Endpoint) {
	endpoint.configuration = true
	configTools[name] = endpoint
}

// ConfigScope identifies a single management permission. Never retain a raw denial in a Decision.
type ConfigScope struct {
	Tool, Action, Business string
}

// ManagementScope extracts the same identity from a lookup scope or a structured denial.
func ManagementScope(state map[string]any) ConfigScope {
	if state["mode"] != "management" {
		return ConfigScope{}
	}
	name, _ := state["tool_name"].(string)
	action, _ := state["action_id"].(string)
	biz, _ := Map(state["resource"])["bk_biz_id"].(string)
	return ConfigScope{Tool: name, Action: action, Business: biz}
}

// Configure never calls the generic dispatcher or infers approval from a payload.
func Configure(rt *Runtime, name string, args map[string]any, confirmed bool) (*Reply, error) {
	endpoint, ok := configTools[name]
	if !ok {
		return nil, InputError("tool_not_allowed", "未开放该配置操作。")
	}
	if !confirmed && !rt.DryRun {
		return nil, InputError("confirmation_required", "需要显式 --confirm。")
	}
	body := maps.Clone(args)
	body["confirm"] = true
	reply, err := request(rt, endpoint, body)
	if err != nil {
		return nil, err
	}
	if reply.IsDryRun() {
		// Configuration can contain scripts, connection settings or opaque dashboard JSON.
		// Preview the destination and field names only, never the raw configuration.
		summary := map[string]any{
			"bk_biz_id": args["bk_biz_id"],
			"confirm":   false,
			"fields":    slices.Sorted(maps.Keys(args)),
		}
		for _, k := range []string{"id", "task_id", "collector_config_id", "index_set_id", "group_ids", "config_version"} {
			if v, ok := args[k]; ok {
				summary[k] = v
			}
		}
		if configs := Map(args["configs"]); configs != nil {
			summary["dashboard_count"] = len(configs)
			summary["dashboard_paths"] = slices.Sorted(maps.Keys(configs))
		}
		reply.dryRun.Request.Body = summary
	}
	return reply, nil
}

func unknownChange(rid string) *Decision {
	return &Decision{
		Code:      "configuration_result_unknown",
		Message:   "无法确认变更是否已生效。请先回查配置和下发状态，避免重复提交。",
		ExitCode:  output.ExitCodeSystemError,
		RequestID: rid,
	}
}

// A backend may report partial application or an import failure inside a successful HTTP envelope.
func checkChangeResult(env *output.Envelope, wrapped map[string]any, rid string) *Decision {
	if env.Status >= 500 || env.Status == http.StatusRequestTimeout || (env.Status >= 300 && env.Status < 400) {
		return unknownChange(rid)
	}
	if env.Status == http.StatusConflict && normalizedCode(Map(wrapped["data"])["error_code"]) == "3311014" {
		return &Decision{
			Code:      "configuration_conflict",
			Message:   "采集配置已变更。请重新读取最新配置，核对变更后再确认提交。",
			ExitCode:  output.ExitCodeUserError,
			RequestID: rid,
		}
	}
	if !env.OK || wrapped["result"] == false {
		payload := Map(wrapped["data"])
		if payload["error_type"] == "CollectConfigDeployError" && payload["status"] == "FAILED" {
			// Creation can persist a configuration before deployment fails. Return only validated IDs.
			id, err := strconv.ParseUint(fmt.Sprint(payload["id"]), 10, 64)
			if err == nil && id > 0 {
				return &Decision{
					Code: "configuration_deploy_failed",
					Message: fmt.Sprintf(
						"采集配置 %d 已保存，下发失败。请用 get_metric_collector_status 回查，避免重复创建。",
						id,
					),
					RequestID: rid,
					ExitCode:  output.ExitCodeSystemError,
					Steps: []map[string]any{
						{"step": "deployment", "status": "failed", "id": id},
					},
				}
			}
		}
		d := classify(env.Status, wrapped, rid)
		if d.Code != "permission_denied" && d.Code != "permission_missing" && d.Code != "auth_failed" {
			d.Message = "配置请求未成功。请核对参数和请求 ID，回查目标状态后再决定是否重试。"
		}
		return d
	}
	if wrapped["result"] != true || Map(wrapped["meta"])["truncated"] == true {
		return unknownChange(rid)
	}
	payload := Map(wrapped["data"])
	if slices.ContainsFunc([]map[string]any{wrapped, payload, Map(payload["execution"])}, changeFailed) {
		return &Decision{
			Code:      "configuration_failed",
			Message:   "配置未全部成功。请先回查变更结果，再处理失败项。",
			ExitCode:  output.ExitCodeSystemError,
			RequestID: rid,
		}
	}
	if code := wrapped["code"]; code != nil && fmt.Sprint(code) != "0" && fmt.Sprint(code) != "200" {
		return unknownChange(rid)
	}
	return nil
}

func changeFailed(data map[string]any) bool {
	status, _ := data["status"].(string)
	return data["saved"] == false || data["succeeded"] == false ||
		data["result"] == false || data["success"] == false || data["is_partial"] == true ||
		Map(data["meta"])["truncated"] == true || len(Map(data["errors"])) > 0 || len(List(data["errors"])) > 0 ||
		slices.Contains([]string{"error", "failed", "failure"}, strings.ToLower(status))
}
