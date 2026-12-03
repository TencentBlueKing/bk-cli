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
}

type findOptions struct {
	kind, keyword, biz, tableID, alertID string
	sources                              []string
	pageSize                             int
}

func newFindCmd(deps systemcmd.BuildDeps) *cobra.Command {
	var opts findOptions
	cmd := &cobra.Command{
		Use:   "find",
		Short: "Find metrics, log index sets, APM applications and spaces by keyword",
		Long: `Find observability resources by keyword in one command.

--type all (default) searches spaces (only with --keyword) plus metrics, index sets and APM applications in
--bk_biz_id. Each type calls its own Monitor API and permission; a denied type is reported in its result
instead of failing the others. Metric results include PromQL names and ready-to-run templates for
bk-cli monitor metric execute_range_query.

--table_id and --alert_id apply to metrics only: --table_id lists one result table; --alert_id returns the
alert's metrics, related_tables, label_filters and a suggested time_range (30 minutes before the alert
begins until it ends). With --alert_id plus --keyword or --table_id, those decide the metrics and the alert
only adds label filters and the time range. Hyphenated forms such as --alert-id are accepted.`,
		Example: "  bk-cli monitor find --bk_biz_id 2 --keyword kafka\n" +
			"  bk-cli monitor find --type space --keyword 蓝鲸\n" +
			"  bk-cli monitor find --type metric --bk_biz_id 2 --alert-id <alert_id>\n" +
			"  bk-cli monitor find --type metric --bk_biz_id 2 --alert-id <alert_id> --table-id <table_id>",
		Args: cobra.NoArgs,
		RunE: runMonitor(deps, func(cmd *cobra.Command, rt *monitorapi.Runtime) error {
			if p := currentProfile(cmd); p != nil && opts.biz == "" {
				opts.biz = p.Profile.BizID
			}
			types, err := opts.validate()
			if err != nil {
				return err
			}
			return runFind(cmd, rt, opts, types)
		}),
	}
	addProfileFlags(cmd)
	flags := cmd.Flags()
	flags.StringVar(&opts.kind, "type", "all", "Resource type: all, metric, index_set, apm_application or space")
	flags.StringVar(&opts.keyword, "keyword", "", "Keyword, e.g. kafka, cpu, a service name or custom:table:metric")
	flags.IntVar(&opts.pageSize, "page_size", 20, "Items per type, at most 50 for metrics and 100 for others")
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
	} {
		flags.StringVar(item.value, item.name, "", item.usage)
		alias := strings.ReplaceAll(item.name, "_", "-")
		flags.StringVar(item.value, alias, "", item.usage)
		_ = flags.MarkHidden(alias)
	}
	return cmd
}

func (o *findOptions) validate() ([]string, error) {
	var types []string
	for _, source := range findSources {
		if o.kind == "all" || o.kind == source.Type {
			types = append(types, source.Type)
		}
	}
	switch {
	case len(types) == 0:
		return nil, monitorapi.InputError(
			"invalid_type",
			"--type 只能是 all、metric、index_set、apm_application 或 space。",
		)
	case o.pageSize < 1:
		return nil, monitorapi.InputError("invalid_page_size", "--page_size 必须是正整数。")
	case (o.tableID != "" || o.alertID != "" || len(o.sources) > 0) && o.kind != "all" && o.kind != "metric":
		return nil, monitorapi.InputError(
			"invalid_arguments",
			"--table_id、--alert_id、--data_source_label 只用于指标，请配合 --type metric 或 all。",
		)
	case o.kind == "space" && o.keyword == "":
		return nil, monitorapi.InputError("missing_arguments", "查找空间需要 --keyword（业务或空间名称）。")
	case o.kind != "space" && o.biz == "":
		return nil, monitorapi.InputError(
			"missing_arguments",
			"缺少 --bk_biz_id。不知道业务 ID 时先查空间。",
			"bk-cli monitor find --type space --keyword <业务名称>",
		)
	}
	if o.kind == "all" && o.keyword == "" {
		// 空间检索按名称匹配，没有关键字时只会列出无关的空间。
		types = slices.DeleteFunc(types, func(t string) bool { return t == "space" })
	}
	return types, nil
}

func (o findOptions) args(kind string) map[string]any {
	args := map[string]any{"bk_biz_id": o.biz, "page": 1, "page_size": o.pageSize}
	if o.keyword != "" {
		args["keyword"] = o.keyword
	}
	switch kind {
	case "space":
		return map[string]any{"space_name": o.keyword, "page": "1", "page_size": strconv.Itoa(o.pageSize)}
	case "metric":
		args["page_size"] = min(o.pageSize, 50)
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
		result := map[string]any{"total": payload["total"], "items": payload["metrics"]}
		if alert := payload["alert"]; alert != nil {
			result["alert"] = alert
		}
		return result
	default:
		return map[string]any{"total": payload["total"], "items": payload["items"]}
	}
}
