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
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/cmd/system/internal/monitorapi"
	"github.com/TencentBlueKing/bk-cli/internal/output"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

// findSources lists each resource type and the reviewed tool that searches it. Every type is a separate
// request with that tool's own server-side permission, so one denied type never hides the others.
var findSources = []struct{ Type, Tool string }{
	{"space", "search_spaces"},
	{"metric", "find_metrics"},
	{"index_set", "find_index_sets"},
	{"apm_application", "find_apm_applications"},
	{"log_collector", "find_log_collectors"},
}

type findOptions struct {
	keyword, biz, tableID, alertID string
	kinds, sources                 []string
	page, pageSize                 int
	mode, entityRef                string
	candidateLimit, windowPage     int
	includeAllTemplates            bool
}

func newFindCmd(deps systemcmd.BuildDeps) *cobra.Command {
	var opts findOptions
	cmd := &cobra.Command{
		Use:   "find",
		Short: "Find metrics, log index sets, APM applications, log collectors and spaces",
		Long: `Find observability resources by keyword in one command.

--type all (default) searches metrics, index sets and APM applications in --bk_biz_id. With --keyword it also
searches spaces and readable log collectors. Repeat --type or separate types with commas to search a subset.
Use --page and --page_size to request another page, selecting a single type to advance only that type.
Each type calls its own Monitor API and permission; a denied type is reported in its result
instead of failing the others. Metric results include PromQL names and ready-to-run templates for
bk-cli monitor metric execute_range_query.

--table_id and --alert_id apply to metrics only: --table_id lists one result table; --alert_id returns the
alert's metrics, related_tables, label_filters and a suggested time_range (30 minutes before the alert
begins until it ends). With --alert_id plus --keyword or --table_id, those decide the metrics and the alert
only adds label filters and the time range.

Set --mode diagnostic to return metric candidate groups for an alert, keyword or result table. Use
--candidate_limit to cap each group, --entity_ref to select a returned alert entity, and --window_page
to request another page of fault windows. Use --include_all_templates to return every template for each
candidate. Diagnostic options only apply to metrics. Hyphenated forms such as --alert-id are accepted.`,
		Example: "  bk-cli monitor find --bk_biz_id 2 --keyword kafka\n" +
			"  bk-cli monitor find --type space --keyword 蓝鲸\n" +
			"  bk-cli monitor find --type index_set,log_collector --bk_biz_id 2 --keyword kafka\n" +
			"  bk-cli monitor find --type log_collector --bk_biz_id 2 --keyword kafka --page 2\n" +
			"  bk-cli monitor find --type metric --bk_biz_id 2 --alert-id demo-alert-1\n" +
			"  bk-cli monitor find --type metric --bk_biz_id 2 --alert-id demo-alert-1 --table-id example.table",
		Args: cobra.NoArgs,
		RunE: runMonitor(deps, func(cmd *cobra.Command, rt *monitorapi.Runtime) error {
			if p := currentProfile(cmd); p != nil && opts.biz == "" {
				opts.biz = p.Profile.BizID
			}
			types, err := opts.validate()
			if err != nil {
				return err
			}
			if err := opts.validateDiagnostic(cmd, types); err != nil {
				return err
			}
			return runFind(cmd, rt, opts, types)
		}),
	}
	addProfileFlags(cmd)
	flags := cmd.Flags()
	flags.StringArrayVar(
		&opts.kinds,
		"type",
		nil,
		"Resource types: all (default), metric, index_set, apm_application, log_collector, space; repeat or comma-separate",
	)
	flags.StringVar(&opts.keyword, "keyword", "", "Keyword, e.g. kafka, cpu, a service name or custom:table:metric")
	flags.IntVar(&opts.page, "page", 1, "Page number for each selected type, starting from 1")
	flags.IntVar(&opts.pageSize, "page_size", 20, "Items per type, at most 50 for metrics and 100 for others")
	flags.StringVar(&opts.mode, "mode", "legacy", "Metric search mode: legacy or diagnostic")
	flags.IntVar(&opts.candidateLimit, "candidate_limit", 5, "Diagnostic candidates per group, from 1 to 20")
	flags.IntVar(&opts.windowPage, "window_page", 1, "Diagnostic alert window page, starting from 1")
	flags.BoolVar(&opts.includeAllTemplates, "include_all_templates", false, "Return all templates per candidate")
	flags.StringArrayVar(&opts.sources, "data_source_label", nil,
		"Metric data sources: bk_monitor, custom, bk_data, bk_log_search; repeat or comma-separate")
	for _, item := range []struct {
		name  string
		value *string
		usage string
	}{
		{"bk_biz_id", &opts.biz, "Business ID; not needed for --type space"},
		{"table_id", &opts.tableID, "Metric result table ID, e.g. system.cpu_summary or one of alert.related_tables"},
		{"alert_id", &opts.alertID, "Alert ID in this business; also needs alert query permission"},
		{"entity_ref", &opts.entityRef, "Select an alert entity by its diagnostic reference"},
	} {
		flags.StringVar(item.value, item.name, "", item.usage)
		alias := strings.ReplaceAll(item.name, "_", "-")
		flags.StringVar(item.value, alias, "", item.usage)
		_ = flags.MarkHidden(alias)
	}
	return cmd
}

func (o *findOptions) validate() ([]string, error) {
	o.keyword = strings.TrimSpace(o.keyword)
	types, err := o.selectedTypes()
	if err != nil {
		return nil, err
	}
	businessRequired := slices.ContainsFunc(types, func(kind string) bool { return kind != "space" })
	switch {
	case o.page < 1:
		return nil, monitorapi.InputError("invalid_page", "--page 必须是正整数。")
	case o.pageSize < 1:
		return nil, monitorapi.InputError("invalid_page_size", "--page_size 必须是正整数。")
	case (o.tableID != "" || o.alertID != "" || len(o.sources) > 0) && !slices.Contains(types, "metric"):
		return nil, monitorapi.InputError(
			"invalid_arguments",
			"--table_id、--alert_id、--data_source_label 需要选中 metric 类型。",
		)
	case slices.Contains(types, "space") && o.keyword == "":
		return nil, monitorapi.InputError("missing_arguments", "查找空间需要 --keyword（业务或空间名称）。")
	case slices.Contains(types, "log_collector") && o.keyword == "":
		return nil, monitorapi.InputError("missing_arguments", "查找日志采集项需要 --keyword。")
	case businessRequired && o.biz == "":
		return nil, monitorapi.InputError(
			"missing_arguments",
			"缺少 --bk_biz_id。不知道业务 ID 时先查空间。",
			"bk-cli monitor find --type space --keyword <业务名称>",
		)
	}
	return types, nil
}

func (o findOptions) validateDiagnostic(cmd *cobra.Command, types []string) error {
	flags := cmd.Flags()
	windowSelected := flags.Changed("window_page")
	entitySelected := flags.Changed("entity_ref") || flags.Changed("entity-ref")
	extra := windowSelected || entitySelected || flags.Changed("candidate_limit") ||
		flags.Changed("include_all_templates")
	switch {
	case o.mode != "legacy" && o.mode != "diagnostic":
		return monitorapi.InputError("invalid_mode", "--mode 可选 legacy 或 diagnostic。")
	case o.mode == "legacy" && extra:
		return monitorapi.InputError("invalid_arguments", "指标诊断参数需要 --mode diagnostic。")
	case o.mode == "legacy":
		return nil
	case !slices.Contains(types, "metric"):
		return monitorapi.InputError("invalid_arguments", "--mode diagnostic 需要选中 metric 类型。")
	case strings.TrimSpace(o.alertID) == "" && (windowSelected || entitySelected):
		return monitorapi.InputError("missing_arguments", "--entity_ref 和 --window_page 需要 --alert_id。")
	case strings.TrimSpace(o.alertID) == "" && strings.TrimSpace(o.tableID) == "" && o.keyword == "":
		return monitorapi.InputError("missing_arguments", "指标诊断需要 --alert_id、--keyword 或 --table_id。")
	case o.candidateLimit < 1 || o.candidateLimit > 20:
		return monitorapi.InputError("invalid_candidate_limit", "--candidate_limit 必须在 1 到 20 之间。")
	case o.windowPage < 1:
		return monitorapi.InputError("invalid_window_page", "--window_page 必须是正整数。")
	case len(types) == 1 && (flags.Changed("page") || flags.Changed("page_size")):
		return monitorapi.InputError("invalid_arguments", "指标诊断使用 --window_page 和 --candidate_limit。")
	default:
		return nil
	}
}

func (o findOptions) selectedTypes() ([]string, error) {
	types, err := parseExplicitFindTypes(o.kinds)
	if err != nil {
		return nil, err
	}
	if len(types) == 0 || types[0] == "all" {
		types = types[:0]
		for _, source := range findSources {
			if o.keyword != "" || (source.Type != "space" && source.Type != "log_collector") {
				types = append(types, source.Type)
			}
		}
	}
	return types, nil
}

func parseExplicitFindTypes(rawKinds []string) ([]string, error) {
	var types []string
	for _, value := range rawKinds {
		for raw := range strings.SplitSeq(value, ",") {
			kind := strings.TrimSpace(raw)
			if kind != "all" && findTool(kind) == "" {
				return nil, monitorapi.InputError(
					"invalid_type",
					"--type 可选 all、metric、index_set、apm_application、log_collector 或 space。",
				)
			}
			if !slices.Contains(types, kind) {
				types = append(types, kind)
			}
		}
	}
	if len(types) > 1 && slices.Contains(types, "all") {
		return nil, monitorapi.InputError("invalid_type", "--type all 需要单独使用。")
	}
	return types, nil
}

func findTypeModule(kind string) string {
	if tool := findTool(kind); tool != "" {
		if item, ok := toolsByName[tool]; ok {
			return item.Module
		}
	}
	return ""
}

func findTypeForModule(module string) string {
	for _, source := range findSources {
		if item, ok := toolsByName[source.Tool]; ok && item.Module == module {
			return source.Type
		}
	}
	return ""
}

func requestedFindProfileModule(cmd *cobra.Command) (string, string, error) {
	if cmd.Name() != "find" {
		return "", "", nil
	}
	rawKinds, _ := cmd.Flags().GetStringArray("type")
	types, err := parseExplicitFindTypes(rawKinds)
	if err != nil {
		return "", "", err
	}
	if len(types) == 0 {
		return "", "", nil
	}
	if len(types) > 1 || types[0] == "all" {
		return "", "", monitorapi.InputError(
			"profile_binding_mismatch",
			"V2 Profile 每次只能绑定单个能力来源，不能使用 --type all 或跨模块的多类型；请指定单个 --type，或省略 --type 并用 --binding 选择。",
		)
	}
	kind := types[0]
	return findTypeModule(kind), findTool(kind), nil
}

func (o findOptions) args(kind string) map[string]any {
	args := map[string]any{"bk_biz_id": o.biz, "page": o.page, "page_size": o.pageSize}
	if o.keyword != "" {
		args["keyword"] = o.keyword
	}
	switch kind {
	case "space":
		return map[string]any{
			"space_name": o.keyword,
			"page":       strconv.Itoa(o.page),
			"page_size":  strconv.Itoa(o.pageSize),
		}
	case "metric":
		if o.mode == "diagnostic" {
			delete(args, "page")
			delete(args, "page_size")
			args["mode"] = o.mode
			args["candidate_limit"] = o.candidateLimit
			args["window_page"] = o.windowPage
			args["include_all_templates"] = o.includeAllTemplates
			if o.entityRef != "" {
				args["entity_ref"] = o.entityRef
			}
		} else {
			args["page_size"] = min(o.pageSize, 50)
		}
		if o.tableID != "" {
			args["table_id"] = o.tableID
		}
		if o.alertID != "" {
			args["alert_id"] = o.alertID
		}
		var sources []any
		for _, raw := range o.sources {
			for part := range strings.SplitSeq(raw, ",") {
				if part = strings.TrimSpace(part); part != "" {
					sources = append(sources, part)
				}
			}
		}
		if len(sources) > 0 {
			args["data_source_label"] = sources
		}
	default:
		args["page_size"] = min(o.pageSize, 100)
	}
	return args
}

func runFind(cmd *cobra.Command, rt *monitorapi.Runtime, opts findOptions, types []string) error {
	results := make([]map[string]any, 0, len(types))
	var firstErr error
	dryRun, failed := false, 0
	for _, kind := range types {
		tool := findTool(kind)
		row := map[string]any{"type": kind, "tool": tool}
		reply, err := monitorapi.Execute(rt, tool, opts.args(kind))
		if err == nil && !reply.IsDryRun() && kind == "metric" && opts.mode == "diagnostic" &&
			monitorapi.Map(reply.Data)["mode"] != "diagnostic" {
			err = &monitorapi.Decision{
				Code:      "diagnostic_unavailable",
				Message:   "服务端未返回指标诊断结果，请确认当前监控服务支持 diagnostic 模式。",
				ExitCode:  output.ExitCodeSystemError,
				RequestID: reply.RequestID,
			}
		}
		switch {
		case err != nil:
			if firstErr == nil {
				firstErr = err
			}
			failed++
			row["error"] = findError(err)
		case reply.IsDryRun():
			dryRun = true
			row["request"] = reply.Envelope(nil).Request
		default:
			maps.Copy(row, findItems(kind, reply.Data))
			row["type"], row["tool"] = kind, tool
			if reply.RequestID != "" {
				row["request_id"] = reply.RequestID
			}
		}
		results = append(results, row)
	}
	if failed == len(results) {
		// 没有任何一类成功时按原错误退出，保持与单个工具命令一致的退出码和下一步提示。
		return firstErr
	}
	data := map[string]any{"bk_biz_id": opts.biz, "keyword": opts.keyword, "results": results}
	return writeMonitorEnvelope(cmd, &output.Envelope{OK: true, DryRun: dryRun, Data: data})
}

func findTool(kind string) string {
	for _, source := range findSources {
		if source.Type == kind {
			return source.Tool
		}
	}
	return ""
}

func findError(err error) map[string]any {
	var decision *monitorapi.Decision
	if !errors.As(err, &decision) {
		return map[string]any{"code": "request_failed", "message": err.Error()}
	}
	row := map[string]any{"code": decision.Code, "message": decision.Message}
	if len(decision.Next) > 0 {
		row["next"] = decision.Next
	}
	if decision.RequestID != "" {
		row["request_id"] = decision.RequestID
	}
	return row
}

// findItems normalizes each API into total + items. Spaces also get the bk_biz_id other commands expect.
func findItems(kind string, data any) map[string]any {
	payload := monitorapi.Map(data)
	switch kind {
	case "space":
		items := []any{}
		for _, raw := range monitorapi.List(payload["list"]) {
			space := monitorapi.Map(raw)
			biz := fmt.Sprint(space["space_id"])
			if space["space_type_id"] != "bkcc" {
				biz = "-" + jsonText(space["id"])
			}
			items = append(items, map[string]any{
				"bk_biz_id":     biz,
				"space_uid":     space["space_uid"],
				"space_name":    space["space_name"],
				"space_type_id": space["space_type_id"],
				"display_name":  space["display_name"],
			})
		}
		return map[string]any{"total": payload["count"], "items": items}
	case "metric":
		if payload["mode"] == "diagnostic" {
			return payload
		}
		result := map[string]any{"total": payload["total"], "items": payload["metrics"]}
		if alert := payload["alert"]; alert != nil {
			result["alert"] = alert
		}
		return result
	case "log_collector":
		return map[string]any{
			"total":        payload["total"],
			"items":        payload["items"],
			"status":       payload["status"],
			"page":         payload["page"],
			"page_size":    payload["page_size"],
			"has_more":     payload["has_more"],
			"continuation": payload["continuation"],
		}
	default:
		return map[string]any{"total": payload["total"], "items": payload["items"]}
	}
}
