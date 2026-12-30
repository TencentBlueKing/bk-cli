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
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	json "github.com/goccy/go-json"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/cmd/system/internal/monitorapi"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

const maxConfigBytes = 5 << 20

func newConfigCmd(item tool, deps systemcmd.BuildDeps) *cobra.Command {
	var body, stage string
	var headers []string
	var confirm bool
	help := []string{
		item.Short + "。写入当前环境的业务配置。",
		"先使用 --dry-run 在本地预览目标和字段。确认变更范围后单独加 --confirm。",
		"需要业务权限 " + item.ConfigAction + " 和网关资源 " + item.Name + "（POST " + item.Endpoint.Path + "）。",
		"使用完整 --body 时，配置参数以 JSON 为准。不能从 Profile 或请求体取得命令行确认。",
		"查询参数结构：bk-cli monitor tools schema --tool " + item.Name,
		"根据上述结构准备 change.json，内容为包含 bk_biz_id 和必填配置字段的 JSON 对象。",
		"检查管理权限：bk-cli monitor permission check --bk_biz_id 2 --tool " + item.Name,
	}
	var prerequisites []string
	for _, name := range item.Prerequisites {
		if _, ok := toolsByName[name]; ok {
			prerequisites = append(prerequisites, name)
		}
	}
	if len(prerequisites) > 0 {
		help = append(help, "相关查询："+strings.Join(prerequisites, ", "))
	}
	if item.Name == "create_alarm_strategy" {
		help = append(help, "除业务、名称和场景外，需提供 metric、detect、notice_group_ids 或完整的 items、detects、notice。")
	}
	if item.Name == "update_alarm_strategy" {
		help = append(help, "先读取最新策略，按完整结构提交，保留 update_time 和 config_version。")
	}
	if item.Name == "update_dashboard" {
		help = append(help, "会覆盖同名仪表盘，请先读取并核对当前配置。")
	}
	cmd := &cobra.Command{
		Use: item.Name, Short: item.Short + " (requires --confirm)",
		Long:    strings.Join(help, "\n"),
		Example: "  bk-cli monitor " + item.Module + " " + item.Name + " --body @change.json --dry-run",
		Args:    cobra.NoArgs,
		RunE: monitorapi.Run(deps, func(cmd *cobra.Command, rt *monitorapi.Runtime) error {
			if !rt.DryRun && !confirm {
				return monitorapi.InputError(
					"confirmation_required",
					"配置变更需要显式 --confirm。请先加 --dry-run 核对目标业务和变更字段。",
				)
			}
			args, err := configArgs(cmd, item, body)
			if err != nil {
				return err
			}
			reply, err := monitorapi.Configure(rt, item.Name, args, confirm)
			if err != nil {
				return preservePermissionTarget(
					err,
					rt.ContextName,
					item.Name,
					jsonText(args["bk_biz_id"]),
					nil,
				)
			}
			return printReply(cmd, reply, nil)
		}),
	}
	systemcmd.AddCommonRequestFlagsWithoutBody(cmd, &stage, &headers)
	for _, p := range item.Params {
		addParamFlag(cmd, p)
	}
	cmd.Flags().StringVar(&body, "body", "", "Complete configuration JSON, @file or - for stdin (up to 5 MiB)")
	cmd.Flags().BoolVar(
		&confirm,
		"confirm",
		false,
		"Authorize this configuration change after reviewing the target",
	)
	return cmd
}

func configBody(cmd *cobra.Command, body string) (map[string]any, error) {
	var reader io.Reader = strings.NewReader(body)
	switch {
	case body == "-":
		reader = cmd.InOrStdin()
	case strings.HasPrefix(body, "@"):
		file, err := os.Open(strings.TrimPrefix(body, "@"))
		if err != nil {
			return nil, monitorapi.InputError("invalid_body", "无法打开配置文件。")
		}
		defer func() { _ = file.Close() }()
		reader = file
	}
	raw, err := io.ReadAll(io.LimitReader(reader, maxConfigBytes+1))
	if err != nil || len(raw) > maxConfigBytes {
		return nil, monitorapi.InputError("invalid_body", "配置读取失败或超过 5 MiB。")
	}
	var args map[string]any
	if err := jsonObject(raw, &args); err != nil {
		return nil, err
	}
	return args, nil
}

func configArgs(cmd *cobra.Command, item tool, body string) (map[string]any, error) {
	args := map[string]any{}
	if cmd.Flags().Changed("body") {
		values, err := configBody(cmd, body)
		if err != nil {
			return nil, err
		}
		args = values
		biz, _ := cmd.Flags().GetString("bk_biz_id")
		if cmd.Flags().Changed("bk_biz_id") && biz != jsonText(args["bk_biz_id"]) {
			return nil, monitorapi.InputError("conflicting_business", "--body 与 --bk_biz_id 的目标业务不一致。")
		}
		if value, ok := args["confirm"]; ok && value != true {
			return nil, monitorapi.InputError("invalid_confirmation", "请从配置中去掉 confirm 并在核对后使用 --confirm。")
		}
		delete(args, "confirm")
	} else {
		for _, p := range item.Params {
			if !cmd.Flags().Changed(p.Name) {
				continue
			}
			value, err := convertFlag(cmd, p)
			if err != nil {
				return nil, err
			}
			args[p.Name] = value
		}
	}
	if item.Name == "update_alarm_strategy" {
		if allowed, ok := args["edit_allowed"]; ok && allowed != true {
			return nil, monitorapi.InputError("strategy_not_editable", "当前策略不允许编辑。")
		}
		if managed, ok := args["is_bcs_managed"]; ok && managed != false {
			return nil, monitorapi.InputError("strategy_not_editable", "仅允许更新非 BCS 托管的策略。")
		}
		// get_alarm_strategy also returns display fields and may encode the strategy ID as a number.
		readonly := []string{
			"version",
			"edit_allowed",
			"is_bcs_managed",
			"create_time",
			"create_user",
			"update_user",
		}
		for _, key := range readonly {
			delete(args, key)
		}
		if id, ok := args["id"].(json.Number); ok {
			if value, err := id.Int64(); err != nil || value <= 0 {
				return nil, monitorapi.InputError("invalid_config_field", "策略 ID 必须是正整数。")
			}
			args["id"] = id.String()
		}
	}
	if err := validateConfigArgs(item, args); err != nil {
		return nil, err
	}
	return args, nil
}

func validateConfigArgs(item tool, args map[string]any) error {
	for key := range args {
		if !hasParam(item, key) {
			return monitorapi.InputError("invalid_config_field", "配置包含未知字段，请用 tools schema 核对当前命令。")
		}
	}
	for _, p := range item.Params {
		value, present := args[p.Name]
		if !present {
			if p.Required {
				return monitorapi.InputError("missing_arguments", "配置缺少必填字段 "+p.Name+"。")
			}
			continue
		}
		if value == nil && p.Nullable {
			continue
		}
		if p.Name == "bk_biz_id" {
			id, err := strconv.ParseInt(jsonText(value), 10, 64)
			if err != nil || id == 0 || jsonText(value) != strconv.FormatInt(id, 10) {
				return monitorapi.InputError("invalid_business", "配置操作必须指定一个有效业务或空间 ID。")
			}
			if p.Type == "integer" {
				args[p.Name] = id
			} else {
				args[p.Name] = strconv.FormatInt(id, 10)
			}
			continue
		}
		if !validConfigValue(p, value) {
			return monitorapi.InputError("invalid_config_field", "配置字段 "+p.Name+" 的类型或取值不正确。")
		}
	}
	if item.Name == "create_alarm_strategy" {
		complete := len(monitorapi.List(args["items"])) > 0 && len(monitorapi.List(args["detects"])) > 0 &&
			args["notice"] != nil
		simple := len(monitorapi.Map(args["metric"])) > 0 && len(monitorapi.Map(args["detect"])) > 0 &&
			len(monitorapi.List(args["notice_group_ids"])) > 0
		if !complete && !simple {
			return monitorapi.InputError(
				"missing_arguments",
				"请提供 metric、detect 和非空 notice_group_ids，或完整的 items、detects、notice。",
			)
		}
	}
	if item.Module == "dashboard" {
		return validateDashboards(monitorapi.Map(args["configs"]))
	}
	return nil
}

func validConfigValue(p param, value any) bool {
	if len(p.Enum) > 0 && !slices.Contains(p.Enum, fmt.Sprint(value)) {
		return false
	}
	switch p.Type {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		items, ok := value.([]any)
		for _, v := range items {
			if p.Items != "" && !validConfigValue(param{Type: p.Items}, v) {
				return false
			}
		}
		return ok && items != nil
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "object_or_string":
		if _, ok := value.(map[string]any); ok {
			return true
		}
		fallthrough
	case "string":
		_, ok := value.(string)
		return ok
	case "integer", "number":
		switch n := value.(type) {
		case json.Number:
			_, err := n.Int64()
			return p.Type == "number" || err == nil
		case int64:
			return true
		case float64:
			return p.Type == "number"
		}
	}
	return false
}

func validateDashboards(configs map[string]any) error {
	invalid := monitorapi.InputError(
		"invalid_dashboard",
		"configs 必须是非空对象，键为 grafana/ 根目录或一级目录下的 .json 路径，值为单张仪表盘的 JSON 对象字符串。",
	)
	if len(configs) == 0 {
		return invalid
	}
	for key, value := range configs {
		raw, ok := value.(string)
		var dashboard map[string]any
		if !ok || !strings.HasPrefix(key, "grafana/") || !strings.HasSuffix(key, ".json") ||
			strings.Count(key, "/") > 2 || path.Clean(key) != key || strings.Contains(key, "\\") ||
			jsonObject([]byte(raw), &dashboard) != nil {
			return invalid
		}
	}
	return nil
}
