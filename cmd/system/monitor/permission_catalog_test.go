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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

var _ = Describe("Monitor permission catalog pagination", func() {
	BeforeEach(func() {
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
	})

	DescribeTable("uses missing permissions from the second page", func(apply bool) {
		var moduleCalls atomic.Int32
		var checkCalls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var query struct {
				Page     int
				ToolName string `json:"tool_name"`
			}
			_ = json.NewDecoder(r.Body).Decode(&query)
			var data any
			switch facade(r.URL.Path) {
			case "lookup_tool":
				if query.ToolName != "" {
					data = map[string]any{
						"tools": []any{permissionCatalogCard("list_alerts", "missing")},
					}
				} else {
					moduleCalls.Add(1)
					if query.Page < 2 {
						data = permissionCatalogPage(1, 101, firstPermissionPage())
					} else {
						data = permissionCatalogPage(
							2,
							101,
							[]map[string]any{
								permissionCatalogCard("list_alerts", "missing"),
							},
						)
					}
				}
			case "lookup_tool_schema":
				data = map[string]any{"permission": map[string]any{}}
			case "lookup_permissions":
				checkCalls.Add(1)
				data = map[string]any{"authorized": false, "scopes": []any{map[string]any{
					"tool_name": "list_alerts", "state": "missing", "authorized": false,
					"legacy_permission": map[string]any{
						"action_id": "using_alarm_mcp",
						"apply_url": "https://iam.example.com/apply",
					},
				}}}
			default:
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"result": true, "data": data})
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())

		deps := systemtest.BuildDeps(false)
		cmd := newPermissionListCmd(deps)
		if apply {
			cmd = newPermissionApplyCmd(deps)
		}
		setFlags(cmd, "bk_biz_id", "100100", "module", "alert")
		envelope, err := runProfileCommand(cmd)
		Expect(err).NotTo(HaveOccurred())
		Expect(envelope["ok"]).To(BeTrue())
		Expect(moduleCalls.Load()).To(BeNumerically("==", 2))
		data := envelope["data"].(map[string]any)
		if apply {
			Expect(data["decision"]).To(Equal("apply_required"))
			Expect(data["applications"]).To(ConsistOf(HaveKeyWithValue("tool", "list_alerts")))
			Expect(checkCalls.Load()).To(BeNumerically("==", 1))
		} else {
			Expect(data["tools"]).To(ConsistOf(HaveKeyWithValue("tool", "list_alerts")))
			Expect(data["summary"]).To(HaveKeyWithValue("missing", float64(1)))
			Expect(checkCalls.Load()).To(BeZero())
		}
	}, Entry("list", false), Entry("apply", true))

	DescribeTable(
		"checks unpaginated responses before drawing a permission conclusion",
		func(data any, expectSuccess bool) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{"result": true, "data": data})
			}))
			DeferCleanup(server.Close)
			Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
			cmd := newPermissionApplyCmd(systemtest.BuildDeps(false))
			setFlags(cmd, "bk_biz_id", "100100", "module", "alert")
			envelope, err := runProfileCommand(cmd)
			if expectSuccess {
				Expect(err).NotTo(HaveOccurred())
				Expect(
					envelope["data"],
				).To(
					HaveKeyWithValue("decision", "no_business_level_application"),
				)
			} else {
				Expect(err).To(BeAssignableToTypeOf(&output.CLIError{}))
				Expect(err.(*output.CLIError).Code).To(Equal("permission_catalog_incomplete"))
				Expect(envelope).To(BeEmpty())
			}
		},
		Entry(
			"legacy short page",
			map[string]any{"tools": []map[string]any{permissionCatalogCard("list_alerts", "exempt")}},
			true,
		),
		Entry("legacy full page", map[string]any{"tools": firstPermissionPage()}, false),
		Entry(
			"more flagged without pagination",
			map[string]any{"tools": []map[string]any{}, "has_more": true},
			false,
		),
		Entry("limit exceeded", permissionCatalogPage(1, 2001, firstPermissionPage()), false),
	)

	DescribeTable(
		"rejects incomplete module catalogs before checking individual permissions",
		func(second any, status int, code string) {
			var checkCalls atomic.Int32
			var moduleCalls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var query struct {
					Page     int
					ToolName string `json:"tool_name"`
				}
				_ = json.NewDecoder(r.Body).Decode(&query)
				if facade(r.URL.Path) != "lookup_tool" || query.ToolName != "" {
					checkCalls.Add(1)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				moduleCalls.Add(1)
				first := firstPermissionPage()
				first[len(first)-1] = permissionCatalogCard("get_alert_info", "missing")
				data := any(permissionCatalogPage(1, 101, first))
				if query.Page == 2 {
					data = second
					w.WriteHeader(status)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"result": true, "data": data})
			}))
			DeferCleanup(server.Close)
			Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())

			cmd := newPermissionApplyCmd(systemtest.BuildDeps(false))
			setFlags(cmd, "bk_biz_id", "100100", "module", "alert")
			envelope, err := runProfileCommand(cmd)
			Expect(err).To(BeAssignableToTypeOf(&output.CLIError{}))
			Expect(err.(*output.CLIError).Code).To(Equal(code))
			Expect(envelope).To(BeEmpty())
			Expect(moduleCalls.Load()).To(BeNumerically("==", 2))
			Expect(checkCalls.Load()).To(BeZero())
		},
		Entry(
			"empty second page",
			permissionCatalogPage(2, 101, []map[string]any{}),
			http.StatusOK,
			"permission_catalog_incomplete",
		),
		Entry(
			"repeated tool",
			permissionCatalogPage(2, 101, firstPermissionPage()[:1]),
			http.StatusOK,
			"permission_catalog_incomplete",
		),
		Entry(
			"drifted total",
			permissionCatalogPage(2, 100, []map[string]any{}),
			http.StatusOK,
			"permission_catalog_incomplete",
		),
		Entry(
			"missing later metadata",
			map[string]any{"tools": []map[string]any{}},
			http.StatusOK,
			"permission_catalog_incomplete",
		),
		Entry(
			"missing state",
			permissionCatalogPage(2, 101, []map[string]any{{"name": "list_alerts"}}),
			http.StatusOK,
			"permission_catalog_incomplete",
		),
		Entry(
			"unknown state",
			permissionCatalogPage(
				2,
				101,
				[]map[string]any{permissionCatalogCard("list_alerts", "unknown")},
			),
			http.StatusOK,
			"permission_catalog_incomplete",
		),
		Entry("upstream failure", nil, http.StatusServiceUnavailable, "retry_later"),
	)
})

func permissionCatalogCard(name, state string) map[string]any {
	return map[string]any{"name": name, "permission_state": state, "risk": "query", "requires_confirmation": false}
}

func firstPermissionPage() []map[string]any {
	tools := make([]map[string]any, 100)
	for i := range tools {
		tools[i] = permissionCatalogCard(fmt.Sprintf("unreviewed_%d", i), "granted")
	}
	return tools
}

func permissionCatalogPage(page, total int, tools []map[string]any) map[string]any {
	return map[string]any{
		"tools":      tools,
		"pagination": map[string]int{"page": page, "page_size": 100, "total": total},
	}
}
