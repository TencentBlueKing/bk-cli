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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"time"

	json "github.com/goccy/go-json"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/cmd/system/internal/monitorapi"
	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

var _ = Describe("monitor configuration commands", func() {
	const body = `{"bk_biz_id":"2","configs":{"grafana/demo.json":"{\"title\":\"private-content\"}"}}`
	var calls atomic.Int32
	var server *httptest.Server
	dashboard := func(dry bool, flags ...string) (map[string]any, error) {
		cmd := newConfigCmd(catalogData.ByChange["create_dashboard"], systemtest.BuildDeps(dry))
		setFlags(cmd, flags...)
		return runProfileCommand(cmd)
	}
	start := func(handler http.HandlerFunc) {
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer GinkgoRecover()
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			handler(w, r)
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
	}
	BeforeEach(func() {
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
		calls.Store(0)
	})

	It("keeps flow-style YAML intact but parses complete JSON objects for recording rules", func() {
		for _, name := range []string{"create_recording_rule", "update_recording_rule"} {
			item := catalogData.ByChange[name]
			cmd := newConfigCmd(item, systemtest.BuildDeps(true))
			setFlags(cmd, "bk_biz_id", "2")
			if name == "update_recording_rule" {
				setFlags(cmd, "id", "1")
			}
			for _, raw := range []string{"{name: demo}", "name: demo", `{"name":"demo"}`} {
				setFlags(cmd, "config", raw)
				args, err := configArgs(cmd, item, "")
				Expect(err).NotTo(HaveOccurred())
				if raw == `{"name":"demo"}` {
					Expect(args["config"]).To(Equal(map[string]any{"name": "demo"}))
				} else {
					Expect(args["config"]).To(Equal(raw))
				}
			}
		}
	})

	It("keeps every reviewed write out of the query executor, profiles and probes", func() {
		Expect(catalogData.Changes).To(HaveLen(42))
		for _, change := range catalogData.Changes {
			Expect(monitorapi.Supported(change.Name)).To(BeFalse())
			Expect(toolsByName).NotTo(HaveKey(change.Name))
			cmd := newConfigCmd(change, systemtest.BuildDeps(false))
			Expect(cmd.Flags().Lookup("profile")).To(BeNil())
			Expect(cmd.Flags().Lookup("confirm")).NotTo(BeNil())
			Expect(
				commandName(change.Name),
			).To(
				Equal("bk-cli monitor " + change.Module + " " + change.Name),
			)
		}
		for _, name := range []string{"whale_private_test", "execute_tool", "start_active_profiling", "run_uptime_check_test"} {
			Expect(commandName(name)).To(BeEmpty())
		}
	})

	It("rejects generic, mismatched and unscoped gateway resources", func() {
		for _, mutate := range []func(*tool){
			func(t *tool) { t.Name, t.Endpoint.Path = "execute_tool", "/mcp/execute_tool/" },
			func(t *tool) { t.Endpoint.Path = "/mcp/update_dashboard/" },
			func(t *tool) { t.Endpoint.Method = http.MethodGet },
			func(t *tool) { t.Endpoint.QueryParams = []string{"confirm"} },
			func(t *tool) { t.Endpoint.Auth.ResourcePermissionRequired = false },
			func(t *tool) { t.Endpoint.Auth.UserVerifiedRequired = false },
			func(t *tool) { t.Endpoint.Auth.AppVerifiedRequired = true },
		} {
			item := catalogData.ByChange["create_dashboard"]
			mutate(&item)
			Expect(validConfigEndpoint(item)).To(BeFalse())
		}
	})

	It("previews the dashboard path without the content even with an explicit confirmation", func() {
		start(func(http.ResponseWriter, *http.Request) { Fail("preview must be offline") })
		file := GinkgoT().TempDir() + "/input.json"
		Expect(os.WriteFile(file, []byte(body), 0o600)).To(Succeed())
		env, err := dashboard(true, "body", "@"+file, "confirm", "true")
		Expect(err).NotTo(HaveOccurred())
		args := previewArgs(env)
		Expect(args["confirm"]).To(BeFalse())
		Expect(args["dashboard_count"]).To(BeNumerically("==", 1))
		Expect(args["dashboard_paths"]).To(Equal([]any{"grafana/demo.json"}))
		Expect(args["fields"]).To(ConsistOf("configs", "bk_biz_id"))
		raw, err := json.Marshal(env)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(raw)).NotTo(ContainSubstring("private-content"))
		Expect(calls.Load()).To(BeZero())
	})

	It("distinguishes equal-size dashboard overwrites and sorts validated paths", func() {
		start(func(http.ResponseWriter, *http.Request) { Fail("preview must be offline") })
		for _, file := range []string{"a.json", "b.json"} {
			cmd := newConfigCmd(catalogData.ByChange["update_dashboard"], systemtest.BuildDeps(true))
			setFlags(
				cmd,
				"bk_biz_id",
				"2",
				"configs",
				`{"grafana/z.json":"{}","grafana/folder/`+file+`":"{\"title\":\"hidden\"}"}`,
			)
			args := dryRunArgs(cmd)
			Expect(args["dashboard_paths"]).To(Equal([]any{"grafana/folder/" + file, "grafana/z.json"}))
			Expect(args).NotTo(HaveKey("configs"))
		}
	})

	It("requires explicit confirmation before any request for every registered change", func() {
		start(func(http.ResponseWriter, *http.Request) { Fail("unconfirmed change sent") })
		for _, change := range catalogData.Changes {
			cmd := newConfigCmd(change, systemtest.BuildDeps(false))
			setFlags(cmd, "body", `{"bk_biz_id":"2","confirm":true}`)
			_, err := runProfileCommand(cmd)
			Expect(err).To(MatchError(ContainSubstring("confirmation_required")), change.Name)
		}
		Expect(calls.Load()).To(BeZero())
	})

	It("refuses implicit authorization, malformed JSON and mismatched targets before sending", func() {
		start(func(http.ResponseWriter, *http.Request) { Fail("invalid change sent") })
		for _, bad := range []struct {
			code  string
			flags []string
		}{
			{"confirmation_required", []string{"body", `{"confirm":true}`}},
			{"confirmation_required", []string{"confirm", "false", "body", body}},
			{"invalid_body", []string{"confirm", "true", "body", "null"}},
			{"invalid_body", []string{"confirm", "true", "body", "@/no/such/file.json"}},
			{"invalid_body", []string{"confirm", "true", "body", strings.Repeat("a", maxConfigBytes+1)}},
			{"invalid_confirmation", []string{"confirm", "true", "body", `{"confirm":"true"}`}},
			{"conflicting_business", []string{"confirm", "true", "body", body, "bk_biz_id", "3"}},
			{"invalid_business", []string{"confirm", "true", "body", `{"bk_biz_id":"0","configs":{}}`}},
			{"missing_arguments", []string{"confirm", "true", "body", `{"bk_biz_id":"2"}`}},
			{"invalid_config_field", []string{"confirm", "true", "body", `{"bk_biz_id":"2","configs":[]}`}},
			{"invalid_config_field", []string{"confirm", "true", "body", `{"skip_check":true}`}},
			{"invalid_dashboard", []string{"confirm", "true", "bk_biz_id", "2", "configs", `{"grafana/../a.json":"{}"}`}},
			{"invalid_dashboard", []string{"confirm", "true", "bk_biz_id", "2", "configs", `{"grafana/a/b/c.json":"{}"}`}},
			{"invalid_dashboard", []string{"confirm", "true", "bk_biz_id", "2", "configs", `{"grafana/a.json":"[]"}`}},
		} {
			_, err := dashboard(false, bad.flags...)
			Expect(err).To(HaveOccurred(), bad.code)
			Expect(err.(*output.CLIError).Code).To(Equal(bad.code))
		}
		Expect(calls.Load()).To(BeZero())
	})

	It("accepts editable strategy details and preserves both concurrency fields", func() {
		const detail = `{"bk_biz_id":2,"id":7,"name":"sample","type":"monitor","source":"bk_monitor",
			"scenario":"os","is_enabled":true,"is_invalid":false,"invalid_type":"","items":[{}],
			"detects":[{}],"notice":{},"actions":[],"labels":[],"app":"","path":"","priority":null,
			"priority_group_key":"","metric_type":"","issue_config":null,"update_time":"current",
			"config_version":"revision","edit_allowed":true,"is_bcs_managed":false,"version":"v2","create_time":"earlier",
			"create_user":"creator","update_user":"editor"}`
		start(func(w http.ResponseWriter, r *http.Request) {
			Expect(r.URL.Path).To(Equal("/bk-monitor/prod/mcp/update_alarm_strategy/"))
			args := readMonitorRequest(r)
			Expect(args["id"]).To(Equal("7"))
			Expect(args["update_time"]).To(Equal("current"))
			Expect(args["config_version"]).To(Equal("revision"))
			readonly := []string{
				"version",
				"edit_allowed",
				"is_bcs_managed",
				"create_time",
				"create_user",
				"update_user",
			}
			for _, key := range readonly {
				Expect(args).NotTo(HaveKey(key))
			}
			_, _ = io.WriteString(w, `{"result":true,"data":{"saved":true}}`)
		})
		cmd := newConfigCmd(catalogData.ByChange["update_alarm_strategy"], systemtest.BuildDeps(false))
		setFlags(
			cmd,
			"body",
			strings.Replace(detail, `"edit_allowed":true`, `"edit_allowed":false`, 1),
			"confirm",
			"true",
		)
		_, err := runProfileCommand(cmd)
		Expect(err).To(HaveOccurred())
		Expect(err.(*output.CLIError).Code).To(Equal("strategy_not_editable"))
		setFlags(cmd, "body", strings.Replace(detail, `"is_bcs_managed":false`, `"is_bcs_managed":true`, 1))
		_, err = runProfileCommand(cmd)
		Expect(err).To(HaveOccurred())
		Expect(err.(*output.CLIError).Code).To(Equal("strategy_not_editable"))
		Expect(calls.Load()).To(BeZero())
		setFlags(cmd, "body", detail)
		_, err = runProfileCommand(cmd)
		Expect(err).NotTo(HaveOccurred())
		Expect(calls.Load()).To(Equal(int32(1)))
	})

	It("sends numeric business IDs when the MCP resource requires an integer", func() {
		start(func(w http.ResponseWriter, r *http.Request) {
			Expect(r.URL.Path).To(Equal("/bk-monitor/prod/mcp/delete_active_profiling_plan/"))
			args := readMonitorRequest(r)
			Expect(args["bk_biz_id"]).To(Equal(float64(2)))
			Expect(args["confirm"]).To(BeTrue())
			_, _ = io.WriteString(w, `{"result":true,"data":{"saved":true}}`)
		})
		for _, flags := range [][]string{
			{"bk_biz_id", "2", "task_id", "7"},
			{"body", `{"bk_biz_id":"2","task_id":7}`},
		} {
			cmd := newConfigCmd(
				catalogData.ByChange["delete_active_profiling_plan"],
				systemtest.BuildDeps(false),
			)
			setFlags(cmd, append(flags, "confirm", "true")...)
			_, err := runProfileCommand(cmd)
			Expect(err).NotTo(HaveOccurred())
		}
		Expect(calls.Load()).To(BeNumerically("==", 2))
	})

	It("uses the dedicated operation path for stdin JSON and typed flags", func() {
		start(func(w http.ResponseWriter, r *http.Request) {
			Expect(r.Method).To(Equal(http.MethodPost))
			args := readMonitorRequest(r)
			Expect(args["confirm"]).To(BeTrue())
			switch r.URL.Path {
			case "/bk-monitor/prod/mcp/create_dashboard/":
				Expect(args["bk_biz_id"]).To(Equal("2"))
				Expect(args["configs"]).To(HaveKey("grafana/demo.json"))
				_, _ = io.WriteString(w, `{"result":true,"data":{},"errors":{},"message":""}`)
			case "/bk-monitor/testing/mcp/create_alarm_strategy/":
				Expect(args["name"]).To(Equal("demo"))
				Expect(args["scenario"]).To(Equal("os"))
				_, _ = io.WriteString(w, `{"result":true,"code":200,"data":{"id":1,"name":"demo"}}`)
			default:
				Fail("unexpected route " + r.URL.Path)
			}
		})
		cmd := newConfigCmd(catalogData.ByChange["create_dashboard"], systemtest.BuildDeps(false))
		cmd.SetIn(strings.NewReader(body))
		setFlags(cmd, "body", "-", "confirm", "true")
		env, err := runProfileCommand(cmd)
		Expect(err).NotTo(HaveOccurred())
		Expect(env["data"]).To(Equal(map[string]any{}))
		cmd = newConfigCmd(catalogData.ByChange["create_alarm_strategy"], systemtest.BuildDeps(false))
		setFlags(cmd, "stage", "testing", "bk_biz_id", "2", "name", "demo", "scenario", "os", "confirm", "true")
		_, err = runProfileCommand(cmd)
		Expect(err).To(HaveOccurred())
		Expect(err.(*output.CLIError).Code).To(Equal("missing_arguments"))
		setFlags(
			cmd,
			"metric",
			`{"data_source_label":"bk_monitor","data_type_label":"time_series","result_table_id":"demo.table","metric_field":"value"}`,
			"detect",
			`{"level":2,"algorithm_type":"Threshold","method":"gt","threshold":5,"trigger_count":1,"check_window":3}`,
			"notice_group_ids",
			"1",
		)
		env, err = runProfileCommand(cmd)
		Expect(err).NotTo(HaveOccurred())
		Expect(env["data"]).To(HaveKeyWithValue("id", BeNumerically("==", 1)))
		Expect(calls.Load()).To(BeNumerically("==", 2))
	})

	DescribeTable(
		"does not redirect, retry or report uncertain writes as successful",
		func(status int, response, code string) {
			start(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "/must-not-follow")
				w.WriteHeader(status)
				_, _ = io.WriteString(w, response)
			})
			_, err := dashboard(false, "confirm", "true", "body", body)
			Expect(err).To(HaveOccurred())
			if code != "" {
				Expect(err.(*output.CLIError).Code).To(Equal(code))
			}
			Expect(calls.Load()).To(BeNumerically("==", 1))
		},
		Entry("redirect", 307, "{}", "configuration_result_unknown"),
		Entry("unavailable", 503, "{}", "configuration_result_unknown"),
		Entry("missing envelope", 200, "{}", "configuration_result_unknown"),
		Entry(
			"dashboard import errors",
			200,
			`{"result":false,"data":null,"errors":{"grafana/demo.json":"invalid"},"message":"1 configs import failed"}`,
			"business_error",
		),
		Entry("stale storage", 409, `{"result":false,"data":{"error_code":3311014}}`, "configuration_conflict"),
		Entry("partial", 200, `{"result":true,"data":{"errors":["item"]}}`, "configuration_failed"),
		Entry(
			"deployment",
			200,
			`{"result":true,"data":{"saved":true,"execution":{"succeeded":false}}}`,
			"configuration_failed",
		),
	)

	DescribeTable("prints a single JSON error for an uncertain write", func(timeout bool, header string) {
		start(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			if timeout {
				select {
				case <-r.Context().Done():
				case <-time.After(3 * time.Second):
				}
				return
			}
			w.Header().Set("X-Request-Id", "other-request")
			w.Header().Set(header, "sample-request")
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, `{"result":`)
		})
		if timeout {
			path := config.ConfigPath("default")
			cfg, err := config.Load(path)
			Expect(err).NotTo(HaveOccurred())
			cfg.Timeout = 300 * time.Millisecond
			Expect(cfg.Save(path)).To(Succeed())
		}

		// Capture the shared executor and command output together, as a caller sees stderr.
		stderr, err := os.CreateTemp(GinkgoT().TempDir(), "stderr")
		Expect(err).NotTo(HaveOccurred())
		original := os.Stderr
		DeferCleanup(func() { os.Stderr = original; _ = stderr.Close() })
		os.Stderr = stderr
		cmd := newConfigCmd(catalogData.ByChange["create_dashboard"], systemtest.BuildDeps(false))
		cmd.SetErr(stderr)
		setFlags(cmd, "confirm", "true", "body", body)
		err = cmd.RunE(cmd, nil)
		os.Stderr = original
		Expect(err).To(HaveOccurred())
		Expect(err.(*output.CLIError).ExitCode).To(Equal(2))
		raw, err := os.ReadFile(stderr.Name())
		Expect(err).NotTo(HaveOccurred())
		var envelope output.Envelope
		Expect(json.Unmarshal(raw, &envelope)).To(Succeed())
		Expect(envelope.Error.Code).To(Equal("configuration_result_unknown"))
		Expect(envelope.Error.Message).To(ContainSubstring("回查"))
		if !timeout {
			Expect(envelope.Data).To(HaveKeyWithValue("request_id", "sample-request"))
		}
		Expect(calls.Load()).To(Equal(int32(1)))
	},
		Entry("timeout", true, ""),
		Entry("incomplete response body", false, "X-Bkapi-Request-Id"),
		Entry("incomplete response with a generic request ID", false, "X-Request-Id"),
	)

	It("checks the exact business and management permission and refuses older read-only results", func() {
		start(func(w http.ResponseWriter, r *http.Request) {
			Expect(r.URL.Path).To(HaveSuffix("/mcp/lookup_permissions/"))
			Expect(readMonitorRequest(r)["for_config"]).To(BeTrue())
			scope := map[string]any{
				"tool_name":  "create_dashboard",
				"action_id":  "manage_dashboard_v2",
				"mode":       "management",
				"resource":   map[string]any{"bk_biz_id": "2"},
				"state":      "granted",
				"authorized": true,
			}
			data := map[string]any{"scopes": []any{scope}, "authorized": true}
			if calls.Load() != 1 {
				data["config_action"] = "manage_dashboard_v2"
			}
			switch calls.Load() {
			case 3:
				scope["resource"] = map[string]any{"bk_biz_id": "3"}
			case 4:
				// The fixed service contract serializes the business ID as a string.
				scope["resource"] = map[string]any{"bk_biz_id": 2}
			}
			Expect(json.NewEncoder(w).Encode(map[string]any{"result": true, "data": data})).To(Succeed())
		})
		for i := 1; i <= 4; i++ {
			cmd := newPermissionCheckCmd(systemtest.BuildDeps(false))
			setFlags(cmd, "bk_biz_id", "2", "tool", "create_dashboard")
			env, err := runProfileCommand(cmd)
			if i == 2 {
				Expect(err).NotTo(HaveOccurred())
				Expect(env["data"]).To(HaveKeyWithValue("decision", "ready"))
			} else {
				Expect(err).To(HaveOccurred())
				Expect(err.(*output.CLIError).Code).To(Equal("permission_response_invalid"))
			}
		}
	})

	It("uses the top-level management action and application link from a missing configuration scope", func() {
		start(func(w http.ResponseWriter, r *http.Request) {
			Expect(readMonitorRequest(r)["for_config"]).To(BeTrue())
			scope := map[string]any{
				"mode":          "management",
				"tool_name":     "create_alarm_strategy",
				"state":         "missing",
				"authorized":    false,
				"resource":      map[string]any{"bk_biz_id": "2"},
				"resource_type": "space",
				"system_id":     "bk_monitorv3",
				"action_id":     "manage_rule_v2",
				"apply_url":     "https://iam.invalid/manage",
			}
			Expect(json.NewEncoder(w).Encode(map[string]any{"result": true, "data": map[string]any{
				"authorized":          false,
				"config_action":       "manage_rule_v2",
				"scopes":              []any{scope},
				"missing_permissions": []any{scope},
			}})).To(Succeed())
		})
		cmd := newPermissionApplyCmd(systemtest.BuildDeps(false))
		setFlags(cmd, "bk_biz_id", "2", "tool", "create_alarm_strategy")
		env, err := runProfileCommand(cmd)
		Expect(err).NotTo(HaveOccurred())
		Expect(env["data"]).To(HaveKeyWithValue("applications", []any{map[string]any{
			"tool": "create_alarm_strategy", "all_of": []any{map[string]any{
				"system_id": "bk_monitorv3", "action_id": "manage_rule_v2",
				"resource_type": "space", "apply_url": "https://iam.invalid/manage",
			}},
		}}))
	})

	DescribeTable(
		"binds configuration denials to the requested management scope",
		func(status int, detail, expected string) {
			start(func(w http.ResponseWriter, r *http.Request) {
				Expect(readMonitorRequest(r)["for_config"]).To(BeTrue())
				w.Header().Set("X-Request-Id", "scope-request")
				w.WriteHeader(status)
				_, _ = io.WriteString(w, `{"result":false,"detail":`+detail+`}`)
			})
			for _, cmd := range []*cobra.Command{
				newPermissionCheckCmd(systemtest.BuildDeps(false)), newPermissionApplyCmd(systemtest.BuildDeps(false)),
			} {
				setFlags(cmd, "bk_biz_id", "2", "tool", "create_dashboard")
				env, err := runProfileCommand(cmd)
				if expected == "permission_missing" && cmd.Name() == "apply" {
					Expect(err).NotTo(HaveOccurred())
					Expect(env["data"]).To(HaveKeyWithValue("decision", "apply_required"))
					Expect(env["data"]).To(HaveKeyWithValue("request_id", "scope-request"))
					continue
				}
				Expect(err).To(HaveOccurred())
				Expect(err.(*output.CLIError).Code).To(Equal(expected))
				Expect(env).To(BeEmpty())
			}
		},
		Entry(
			"legacy read permission",
			403,
			`{"state":"missing","legacy_permission":{"action_id":"using_dashboard_mcp"}}`,
			"permission_response_invalid",
		),
		Entry(
			"different business",
			403,
			`{"state":"missing","mode":"management","tool_name":"create_dashboard","action_id":"manage_dashboard_v2","resource":{"bk_biz_id":"3"}}`,
			"permission_response_invalid",
		),
		Entry(
			"different tool",
			403,
			`{"state":"missing","mode":"management","tool_name":"update_dashboard","action_id":"manage_dashboard_v2","resource":{"bk_biz_id":"2"}}`,
			"permission_response_invalid",
		),
		Entry(
			"different action",
			403,
			`{"state":"missing","mode":"management","tool_name":"create_dashboard","action_id":"using_dashboard_mcp","resource":{"bk_biz_id":"2"}}`,
			"permission_response_invalid",
		),
		Entry(
			"matching denial",
			403,
			`{"state":"missing","mode":"management","tool_name":"create_dashboard","action_id":"manage_dashboard_v2","resource":{"bk_biz_id":"2"},"authorized":false}`,
			"permission_missing",
		),
		Entry("authentication failure", 401, `{"state":"missing"}`, "auth_failed"),
		Entry("upstream failure", 500, `{"state":"missing"}`, "business_error"),
	)

	It("returns the saved collector ID on a failed deployment without echoing configuration", func() {
		start(func(w http.ResponseWriter, r *http.Request) {
			Expect(r.URL.Path).To(HaveSuffix("/mcp/retry_metric_collector/"))
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(
				w,
				`{"result":false,"data":{"error_type":"CollectConfigDeployError","status":"FAILED","id":7,"config":"private-content"}}`,
			)
		})
		cmd := newConfigCmd(catalogData.ByChange["retry_metric_collector"], systemtest.BuildDeps(false))
		setFlags(cmd, "bk_biz_id", "2", "id", "7", "confirm", "true")
		_, err := runProfileCommand(cmd)
		Expect(err).To(HaveOccurred())
		Expect(err.(*output.CLIError).Code).To(Equal("configuration_deploy_failed"))
		Expect(err.Error()).To(ContainSubstring("7"))
		Expect(err.Error()).NotTo(ContainSubstring("private-content"))
		Expect(calls.Load()).To(BeNumerically("==", 1))
	})

	It("filters the tool search and binds schema discovery to the reviewed management action", func() {
		start(func(w http.ResponseWriter, r *http.Request) {
			args := readMonitorRequest(r)
			switch facade(r.URL.Path) {
			case "lookup_tool":
				Expect(args["for_cli"]).To(BeTrue())
				Expect(args["page"]).To(BeNumerically("==", 2))
				_, _ = io.WriteString(w, `{"result":true,"data":{"tools":[
                    {"name":"create_dashboard","risk":"mutation","requires_confirmation":true,"config_action":"manage_dashboard_v2"},
                    {"name":"update_dashboard","risk":"mutation","requires_confirmation":true,"config_action":"read"},
                    {"name":"whale_private_test","risk":"query","requires_confirmation":false}]}}`)
			case "lookup_tool_schema":
				Expect(args["for_config"]).To(BeTrue())
				_, _ = io.WriteString(w, `{"result":true,"data":{"tool_name":"create_dashboard",
                    "execution":{"requires_confirmation":true},
                    "permission":{"mode":"management","action_id":"manage_dashboard_v2"}}}`)
			default:
				Fail("unrecognized discovery route")
			}
		})
		cmd := newSearchToolsCmd(systemtest.BuildDeps(false))
		setFlags(cmd, "bk_biz_id", "2", "page", "2")
		env, err := runProfileCommand(cmd)
		Expect(err).NotTo(HaveOccurred())
		cards := monitorapi.List(monitorapi.Map(env["data"])["tools"])
		Expect(cards).To(HaveLen(1))
		Expect(cards[0]).To(HaveKeyWithValue("command", "bk-cli monitor dashboard create_dashboard"))
		cmd = newSchemaCmd(systemtest.BuildDeps(false), toolsByName)
		setFlags(cmd, "tool", "create_dashboard")
		env, err = runProfileCommand(cmd)
		Expect(err).NotTo(HaveOccurred())
		Expect(env["data"]).To(HaveKeyWithValue("gateway_resource", "create_dashboard"))
		Expect(env["data"]).To(HaveKeyWithValue("confirmation_flag", "--confirm"))
		Expect(calls.Load()).To(BeNumerically("==", 2))
	})
})
