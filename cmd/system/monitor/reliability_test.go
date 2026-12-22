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
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	json "github.com/goccy/go-json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/cmd/system/internal/monitorapi"
	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

var _ = Describe("monitor reliability boundaries", func() {
	var dir string
	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", dir)
		GinkgoT().Setenv("BK_CLI_MONITOR_PROFILE_FILE", "")
	})

	It("constructs a dry-run request for every catalog tool without any network call", func() {
		calls := 0
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		for _, item := range catalogData.Tools {
			cmd := toolCommand(item.Name, true)
			window := hasParam(item, "start_time") && hasParam(item, "end_time")
			for _, p := range item.Params {
				if !p.Required || (window && (p.Name == "start_time" || p.Name == "end_time")) {
					continue
				}
				value := "sample"
				if len(p.Enum) > 0 {
					value = p.Enum[0]
				}
				switch p.Type {
				case "integer", "number":
					value = "1"
				case "boolean":
					value = "true"
				case "object":
					value = "{}"
				case "array":
					if p.Items == "integer" || p.Items == "number" {
						value = "1"
					} else if !isScalar(p.Items) {
						value = "[]"
					}
				}
				if p.Name == "bk_biz_id" {
					value = "100100"
				}
				if p.TimeUnit != "" {
					value = "now"
				}
				setFlags(cmd, p.Name, value)
			}
			if item.Name == "search_logs" || item.Name == "analyze_field" {
				setFlags(cmd, "index_set_id", "101003")
			}
			if window {
				setFlags(cmd, "since", "15m")
			}
			env, err := runProfileCommand(cmd)
			Expect(err).NotTo(HaveOccurred(), item.Name)
			Expect(env["dry_run"]).To(BeTrue(), item.Name)
			request := env["request"].(map[string]any)
			body := previewArgs(env)
			Expect(request["method"]).To(Equal(item.Endpoint.Method))
			Expect(request["url"]).To(HaveSuffix(item.Endpoint.Path))
			Expect(body).NotTo(HaveKey("tool_name"))
			Expect(body).NotTo(HaveKey("tool_args"))
			for _, p := range item.Params {
				if p.Required {
					Expect(body).To(HaveKey(p.Name), item.Name)
				}
			}
		}
		Expect(calls).To(BeZero())
	})

	It("preserves the actual denied index in the application hint and excludes query text", func() {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"result":false,"code":403,"detail":{"state":"missing"}}`))
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		profileFile := filepath.Join(dir, "profiles.yaml")
		Expect(os.WriteFile(profileFile, []byte(testProfiles), 0o600)).To(Succeed())
		cmd := toolCommand("search_logs", false)
		setFlags(
			cmd,
			"profile",
			"worker",
			"profile_file",
			profileFile,
			"index_set_id",
			"222",
			"query_string",
			"DO-NOT-ECHO",
			"since",
			"15m",
		)
		stderr := &bytes.Buffer{}
		cmd.SetErr(stderr)
		err := cmd.RunE(cmd, nil)
		Expect(err.(*output.CLIError).Code).To(Equal("permission_missing"))
		var env map[string]any
		Expect(json.Unmarshal(stderr.Bytes(), &env)).To(Succeed())
		next := env["data"].(map[string]any)["next"].([]any)[0].(string)
		Expect(next).To(ContainSubstring(`"index_set_id":222`))
		Expect(next).To(ContainSubstring("--context default"))
		Expect(next).To(ContainSubstring("--profile worker"))
		Expect(next).NotTo(ContainSubstring("DO-NOT-ECHO"))
	})

	It("returns executable scoped hints for permission lists and metadata errors", func() {
		p := &selectedProfile{
			Name:    "worker",
			File:    "profiles.yaml",
			Profile: queryProfile{Context: "default", BizID: "100100"},
		}
		row := permissionRow("get_index_set_fields", "requires_resource", "100100", "default", p)
		Expect(row["next"]).NotTo(ContainSubstring("<resource json>"))
		Expect(row["next"]).To(ContainSubstring("--tool get_index_set_fields"))
		change := permissionRow("create_dashboard", "missing", "2", "default", p)
		Expect(change["next"]).To(ContainSubstring("--tool create_dashboard"))
		Expect(change["next"]).NotTo(ContainSubstring("--profile"))
		for _, code := range []string{"resource_blocked", "resource_not_found", "retry_later"} {
			next := profileDiagnosticNext(map[string]any{"decision": code}, "list_time_series_metrics", p)
			Expect(strings.Join(next, " ")).NotTo(ContainSubstring("permission apply"))
			Expect(strings.Join(next, " ")).NotTo(ContainSubstring("permission check"))
		}
		decision := monitorapi.InputError("permission_missing", "denied")
		err := preservePermissionTarget(
			decision,
			"default",
			"get_index_set_fields",
			"100100",
			map[string]any{"index_set_id": 101003},
		)
		Expect(err).To(Equal(decision))
		Expect(decision.Next[0]).To(ContainSubstring(`"index_set_id":101003`))
	})

	It("accepts exact string indices and saved Profile metadata for the same scope", func() {
		Expect(systemtest.SetupTestContext("https://bkapi.example.com/api")).To(Succeed())
		file := filepath.Join(dir, "anchor.json")
		Expect(
			os.WriteFile(
				file,
				[]byte(
					`{"ok":true,"profile":{"context":"default","bk_biz_id":"100100","resolved_parameters":{"index_set_id":"101003"}},"data":{"list":[{"dtEventTimeStamp":"1","serverIp":"ip","gseIndex":9007199254740993}]}}`,
				),
				0o600,
			),
		).To(
			Succeed(),
		)
		cmd := toolCommand("search_index_set_context", true)
		setFlags(cmd, "bk_biz_id", "100100", "from", file)
		args := dryRunArgs(cmd)
		Expect(args["index_set_id"]).To(BeNumerically("==", 101003))
		Expect(args["gseIndex"]).To(Equal("9007199254740993"))
	})

	DescribeTable(
		"checks each relation item instead of trusting the outer success",
		func(payload, decision string) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write(
					[]byte(
						`{"result":true,"data":` + payload + `}`,
					),
				)
			}))
			DeferCleanup(server.Close)
			Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
			cmd := toolCommand("find_relations", false)
			setFlags(cmd, "bk_biz_id", "100100", "query_list", `[{"timestamp":1,"source_info":{}}]`)
			stderr := &bytes.Buffer{}
			cmd.SetErr(stderr)
			_, err := systemtest.CaptureCommandStdout(func() error { return cmd.RunE(cmd, nil) })
			if decision == "" {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(err.(*output.CLIError).Code).To(Equal(decision))
			}
			Expect(stderr.String()).NotTo(ContainSubstring("SECRET upstream"))
		},
		Entry("successful but no matching target", `{"data":[{"code":200,"target_list":[]}]}`, ""),
		Entry(
			"one failed item",
			`{"data":[{"code":400,"message":"SECRET upstream"}]}`,
			"relation_query_failed",
		),
		Entry("missing item", `{"data":[]}`, "partial_result"),
		Entry("missing per-item success code", `{"data":[{}]}`, "relation_query_failed"),
		Entry(
			"missing relation storage route",
			`{"data":[{"code":400,"message":"binding lookup failed for space=SECRET upstream: no usable SurrealDB result table route found"}]}`,
			"relation_route_unavailable",
		),
	)

	It("rejects trailing JSON instead of silently using only the first object", func() {
		Expect(systemtest.SetupTestContext("https://bkapi.example.com/api")).To(Succeed())
		cmd := toolCommand("list_alerts", true)
		setFlags(cmd, "body", `{"bk_biz_id":"100100"} {"bk_biz_id":"200200"}`, "since", "15m")
		_, err := runProfileCommand(cmd)
		Expect(err).To(HaveOccurred())
		Expect(err.(*output.CLIError).Code).To(Equal("invalid_body"))
	})

	It("bounds inline bodies as well as file and stdin bodies", func() {
		Expect(systemtest.SetupTestContext("https://bkapi.example.com/api")).To(Succeed())
		cmd := toolCommand("list_alerts", true)
		setFlags(
			cmd,
			"body",
			`{"bk_biz_id":"100100","query_string":"`+strings.Repeat("x", maxInputBytes)+`"}`,
			"since",
			"15m",
		)
		_, err := runProfileCommand(cmd)
		Expect(err).To(HaveOccurred())
		Expect(err.(*output.CLIError).Code).To(Equal("invalid_body"))
	})

	It("preserves large integers in structured named flags", func() {
		Expect(systemtest.SetupTestContext("https://bkapi.example.com/api")).To(Succeed())
		cmd := toolCommand("list_alerts", true)
		setFlags(
			cmd,
			"bk_biz_id",
			"100100",
			"conditions",
			`[{"key":"id","value":[9007199254740993]}]`,
			"since",
			"15m",
		)
		stdout, err := systemtest.CaptureCommandStdout(func() error { return cmd.RunE(cmd, nil) })
		Expect(err).NotTo(HaveOccurred())
		Expect(stdout).To(ContainSubstring("9007199254740993"))
	})

	DescribeTable(
		"rejects unusable saved anchors",
		func(raw, code string) {
			Expect(systemtest.SetupTestContext("https://bkapi.example.com/api")).To(Succeed())
			file := filepath.Join(dir, "anchor.json")
			Expect(os.WriteFile(file, []byte(raw), 0o600)).To(Succeed())
			cmd := toolCommand("search_index_set_context", true)
			setFlags(cmd, "bk_biz_id", "100100", "index_set_id", "101003", "from", file)
			_, err := runProfileCommand(cmd)
			Expect(err).To(HaveOccurred())
			Expect(err.(*output.CLIError).Code).To(Equal(code))
		},
		Entry(
			"nested mock",
			`{"ok":true,"data":{"list":[{"__demo_mock__":true,"__index_set_id__":101003,"dtEventTimeStamp":"1","serverIp":"ip","gseIndex":"2"}]}}`,
			"mock_record",
		),
		Entry(
			"failed envelope",
			`{"ok":false,"data":{"list":[{"__index_set_id__":101003,"dtEventTimeStamp":"1","serverIp":"ip","gseIndex":"2"}]}}`,
			"invalid_from",
		),
		Entry("trailing data", `{"dtEventTimeStamp":"1","serverIp":"ip","gseIndex":"2"} {}`, "invalid_from"),
		Entry(
			"invalid index must not be ignored",
			`{"__index_set_id__":"bad","dtEventTimeStamp":"1","serverIp":"ip","gseIndex":"2"}`,
			"invalid_anchor_index",
		),
		Entry(
			"saved in another context",
			`{"ok":true,"profile":{"context":"other","bk_biz_id":"100100"},"data":{"list":[{"__index_set_id__":101003,"dtEventTimeStamp":"1","serverIp":"ip","gseIndex":"2"}]}}`,
			"anchor_context_mismatch",
		),
		Entry(
			"saved from another business",
			`{"ok":true,"profile":{"context":"default","bk_biz_id":"200200"},"data":{"list":[{"__index_set_id__":101003,"dtEventTimeStamp":"1","serverIp":"ip","gseIndex":"2"}]}}`,
			"anchor_business_mismatch",
		),
	)

	DescribeTable(
		"never treats a mismatched or inconsistent permission reply as ready",
		func(permission string) {
			calls := []string{}
			server := checkServer(&calls, permission)
			DeferCleanup(server.Close)
			Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
			cmd := newPermissionCheckCmd(systemtest.BuildDeps(false))
			setFlags(
				cmd,
				"bk_biz_id",
				"100100",
				"tool",
				"get_index_set_fields",
				"body",
				`{"index_set_id":101003}`,
			)
			stderr := &bytes.Buffer{}
			cmd.SetErr(stderr)
			err := cmd.RunE(cmd, nil)
			Expect(err).To(HaveOccurred())
			Expect(err.(*output.CLIError).Code).To(Equal("permission_response_invalid"))
			Expect(calls).NotTo(ContainElement("execute_tool"))
		},
		Entry("empty scopes", `{"result":true,"data":{"authorized":true,"scopes":[]}}`),
		Entry(
			"wrong tool",
			`{"result":true,"data":{"authorized":true,"scopes":[{"tool_name":"list_alerts","state":"granted"}]}}`,
		),
		Entry(
			"denied scope but granted summary",
			`{"result":true,"data":{"authorized":true,"scopes":[{"tool_name":"get_index_set_fields","state":"missing"}]}}`,
		),
		Entry(
			"duplicate scopes",
			`{"result":true,"data":{"authorized":true,"scopes":[{"tool_name":"get_index_set_fields","state":"granted"},{"tool_name":"get_index_set_fields","state":"granted"}]}}`,
		),
	)

	DescribeTable(
		"distinguishes execute_range_query 400 syntax errors from 500 timeouts and server failures",
		func(status int, payload, wantCode string, wantExit int, wantMessageSub, forbidSub string) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Bkapi-Request-Id", "req-promql-1")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(payload))
			}))
			DeferCleanup(server.Close)
			Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())

			cmd := toolCommand("execute_range_query", false)
			setFlags(cmd, "bk_biz_id", "100100", "promql", "sum_without_time(metric)", "since", "15m")
			stderr := &bytes.Buffer{}
			cmd.SetErr(stderr)

			err := cmd.RunE(cmd, nil)
			Expect(err).To(HaveOccurred())
			cliErr := err.(*output.CLIError)
			Expect(cliErr.Code).To(Equal(wantCode))
			Expect(cliErr.ExitCode).To(Equal(wantExit))

			var env map[string]any
			Expect(json.Unmarshal(stderr.Bytes(), &env)).To(Succeed())
			Expect(env["ok"]).To(BeFalse())
			errObj := env["error"].(map[string]any)
			Expect(errObj["code"]).To(Equal(wantCode))
			Expect(env["data"].(map[string]any)["request_id"]).To(Equal("req-promql-1"))
			if wantMessageSub != "" {
				Expect(errObj["message"].(string)).To(ContainSubstring(wantMessageSub))
			}
			if forbidSub != "" {
				Expect(stderr.String()).NotTo(ContainSubstring(forbidSub))
			}
		},
		Entry(
			"HTTP 400 PromQL syntax error surfaces sanitized reason as invalid_arguments",
			http.StatusBadRequest,
			`{"result":false,"code":400,"message":"请求系统'unify-query'错误，{\"error\":\"parse error: unknown function with name \\\"sum_without_time\\\"\"}"}`,
			"invalid_arguments",
			output.ExitCodeUserError,
			`parse error: unknown function with name "sum_without_time"`,
			"",
		),
		Entry(
			"HTTP 500 query_sync timeout becomes upstream_timeout without echoing secrets",
			http.StatusInternalServerError,
			`{"result":false,"code":500,"message":"请求系统'unify-query'错误，query_sync: context deadline exceeded SECRET"}`,
			"upstream_timeout",
			output.ExitCodeSystemError,
			"超时",
			"SECRET",
		),
		Entry(
			"HTTP 500 non-timeout stays business_error without echoing secrets",
			http.StatusInternalServerError,
			`{"result":false,"code":500,"message":"internal engine error SECRET"}`,
			"business_error",
			output.ExitCodeSystemError,
			"服务端没有返回成功",
			"SECRET",
		),
		Entry(
			"HTTP 500 with conflicting body code 400 never echoes secrets",
			http.StatusInternalServerError,
			`{"result":false,"code":400,"message":"internal engine error SECRET"}`,
			"business_error",
			output.ExitCodeSystemError,
			"服务端没有返回成功",
			"SECRET",
		),
		Entry(
			"HTTP 429 becomes rate_limited without echoing secrets",
			http.StatusTooManyRequests,
			`{"result":false,"code":429,"message":"rate limit SECRET"}`,
			"rate_limited",
			output.ExitCodeSystemError,
			"限流",
			"SECRET",
		),
		Entry(
			"HTTP 429 with permission service unavailable stays rate_limited",
			http.StatusTooManyRequests,
			`{"result":false,"code":429,"message":"permission service is unavailable SECRET"}`,
			"rate_limited",
			output.ExitCodeSystemError,
			"限流",
			"SECRET",
		),
		Entry(
			"HTTP 500 with data.error_code 3324002 stays business_error",
			http.StatusInternalServerError,
			`{"result":false,"code":500,"data":{"error_code":3324002},"message":"SECRET"}`,
			"business_error",
			output.ExitCodeSystemError,
			"服务端没有返回成功",
			"SECRET",
		),
		Entry(
			"HTTP 504 with data.state missing stays upstream_timeout",
			http.StatusGatewayTimeout,
			`{"result":false,"code":504,"data":{"state":"missing"},"message":"SECRET"}`,
			"upstream_timeout",
			output.ExitCodeSystemError,
			"超时",
			"SECRET",
		),
		Entry(
			"HTTP 403 with table does not exist stays permission_denied",
			http.StatusForbidden,
			`{"result":false,"code":403,"message":"table does not exist SECRET"}`,
			"permission_denied",
			output.ExitCodeUserError,
			"请求被拒绝",
			"SECRET",
		),
		Entry(
			"HTTP 400 Digest header never leaks response credential into stderr",
			http.StatusBadRequest,
			`{"result":false,"code":400,"message":"bad header Authorization: Digest username=\"u\", realm=\"r\", nonce=\"n\", response=\"SYNTHETIC_DIGEST_SECRET\""}`,
			"invalid_arguments",
			output.ExitCodeUserError,
			"请求参数或查询语句有误",
			"SYNTHETIC_DIGEST_SECRET",
		),
		Entry(
			"HTTP 400 JSON personal_token never leaks into stderr",
			http.StatusBadRequest,
			`{"result":false,"code":400,"message":"bad payload {\"personal_token\":\"SYNTHETIC_PERSONAL_TOKEN\"}"}`,
			"invalid_arguments",
			output.ExitCodeUserError,
			"请求参数或查询语句有误",
			"SYNTHETIC_PERSONAL_TOKEN",
		),
		Entry(
			"nested data.result=false with code 400 reuses classifier",
			http.StatusOK,
			`{"result":true,"data":{"result":false,"code":400,"message":"parse error: unexpected token"}}`,
			"invalid_arguments",
			output.ExitCodeUserError,
			"parse error: unexpected token",
			"",
		),
	)

	DescribeTable(
		"distinguishes execute_sql_query qualified missing columns from missing tables",
		func(payload, wantCode, wantSub, forbidSub string) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Bkapi-Request-Id", "req-sql-1")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(payload))
			}))
			DeferCleanup(server.Close)
			Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())

			cmd := toolCommand("execute_sql_query", false)
			setFlags(
				cmd,
				"bk_biz_id", "100100",
				"table_id", "demo.table",
				"sql", "SELECT t.missing FROM demo.table t",
				"since", "15m",
			)
			stderr := &bytes.Buffer{}
			cmd.SetErr(stderr)

			err := cmd.RunE(cmd, nil)
			Expect(err).To(HaveOccurred())
			cliErr := err.(*output.CLIError)
			Expect(cliErr.Code).To(Equal(wantCode))
			Expect(cliErr.ExitCode).To(Equal(output.ExitCodeUserError))
			Expect(stderr.String()).To(ContainSubstring(wantSub))
			if forbidSub != "" {
				Expect(stderr.String()).NotTo(ContainSubstring(forbidSub))
			}
		},
		Entry(
			"qualified SQL column missing keeps column name as invalid_arguments",
			`{"result":false,"code":400,"message":"column t.missing does not exist"}`,
			"invalid_arguments",
			"column t.missing does not exist",
			"",
		),
		Entry(
			"missing SQL table stays resource_not_found without echoing secrets",
			`{"result":false,"code":400,"message":"table demo.table does not exist SECRET"}`,
			"resource_not_found",
			"资源不存在",
			"SECRET",
		),
	)

	It("rejects preview_log_etl success=false payloads instead of returning ok", func() {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Bkapi-Request-Id", "req-etl-1")
			_, _ = w.Write([]byte(
				`{"result":true,"data":{"success":false,"fields":[],"error":{"code":"invalid_etl_config","message":"invalid delimiter"}}}`,
			))
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())

		cmd := toolCommand("preview_log_etl", false)
		setFlags(cmd, "bk_biz_id", "100100", "data", "a|b", "etl_config", "bk_log_delimiter")
		stderr := &bytes.Buffer{}
		cmd.SetErr(stderr)

		err := cmd.RunE(cmd, nil)
		Expect(err).To(HaveOccurred())
		cliErr := err.(*output.CLIError)
		Expect(cliErr.Code).To(Equal("invalid_arguments"))
		Expect(cliErr.ExitCode).To(Equal(output.ExitCodeUserError))
		Expect(stderr.String()).To(ContainSubstring("invalid delimiter"))
	})
})
