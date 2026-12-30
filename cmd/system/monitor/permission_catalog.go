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
	"github.com/TencentBlueKing/bk-cli/cmd/system/internal/monitorapi"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

const (
	permissionCatalogPageSize = 100
	maxPermissionCatalogPages = 20
)

// readPermissionCatalog reads every page before exposing any cards to the caller.
func readPermissionCatalog(rt *monitorapi.Runtime, biz, category string) ([]map[string]any, *monitorapi.Reply, error) {
	var (
		cards   []map[string]any
		total   int64
		version string
	)
	seen := make(map[string]struct{})
	for page := 1; page <= maxPermissionCatalogPages; page++ {
		reply, err := monitorapi.Call(rt, "lookup_tool", map[string]any{
			"category": category, "bk_biz_id": biz, "available_only": false, "for_cli": true,
			"page": page, "page_size": permissionCatalogPageSize,
		})
		if err != nil || reply.IsDryRun() {
			return nil, reply, err
		}
		data := monitorapi.Map(reply.Data)
		tools := monitorapi.List(data["tools"])
		if tools == nil || data["is_partial"] == true || monitorapi.Map(data["meta"])["truncated"] == true {
			return nil, nil, incompletePermissionCatalog(reply.RequestID)
		}
		pagination, present := data["pagination"]
		if !present {
			// Older catalogs omit pagination. A full page does not establish completeness.
			if page != 1 || len(tools) >= permissionCatalogPageSize || data["has_more"] == true {
				return nil, nil, incompletePermissionCatalog(reply.RequestID)
			}
			total = int64(len(tools))
		} else {
			meta := monitorapi.Map(pagination)
			currentPage, pageOK := exactInteger(meta["page"])
			pageSize, sizeOK := exactInteger(meta["page_size"])
			reportedTotal, totalOK := exactInteger(meta["total"])
			reportedVersion, _ := data["catalog_version"].(string)
			if !pageOK || currentPage != int64(page) || !sizeOK || pageSize != permissionCatalogPageSize ||
				!totalOK || reportedTotal < 0 || reportedTotal > maxPermissionCatalogPages*permissionCatalogPageSize {
				return nil, nil, incompletePermissionCatalog(reply.RequestID)
			}
			if page == 1 {
				total, version = reportedTotal, reportedVersion
			}
			if total != reportedTotal || version != reportedVersion ||
				int64(len(tools)) != min(pageSize, total-int64(len(cards))) {
				return nil, nil, incompletePermissionCatalog(reply.RequestID)
			}
		}
		for _, tool := range tools {
			card := monitorapi.Map(tool)
			name, _ := card["name"].(string)
			if _, duplicate := seen[name]; name == "" || duplicate {
				return nil, nil, incompletePermissionCatalog(reply.RequestID)
			}
			if permissionCardSupported(name, card) {
				switch card["permission_state"] {
				case "granted", "exempt", "missing", "requires_resource":
				default:
					return nil, nil, incompletePermissionCatalog(reply.RequestID)
				}
			}
			seen[name] = struct{}{}
			cards = append(cards, card)
		}
		if int64(len(cards)) == total {
			return cards, nil, nil
		}
	}
	return nil, nil, incompletePermissionCatalog("")
}

func incompletePermissionCatalog(requestID string) *monitorapi.Decision {
	return &monitorapi.Decision{
		Code:      "permission_catalog_incomplete",
		Message:   "无法确认权限目录完整；请重试或按单个工具检查权限。",
		ExitCode:  output.ExitCodeSystemError,
		RequestID: requestID,
	}
}
