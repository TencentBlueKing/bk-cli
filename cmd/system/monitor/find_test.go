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
	"path/filepath"

	json "github.com/goccy/go-json"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

var _ = Describe("monitor find", func() {
	BeforeEach(func() {
		tmpDir, err := os.MkdirTemp("", "bk-cli-monitor-find-*")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Setenv("BK_CLI_CONFIG_DIR", tmpDir)).To(Succeed())
		DeferCleanup(func() {
			Expect(os.Unsetenv("BK_CLI_CONFIG_DIR")).To(Succeed())
			Expect(os.RemoveAll(tmpDir)).To(Succeed())
		})
	})

	It("searches every type with its own API and keeps a failed type local", func() {
		requests := map[string]map[string]any{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tool := facade(r.URL.Path)
			args := map[string]any{}
			for key := range r.URL.Query() {
				args[key] = r.URL.Query().Get(key)
			}
			if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
				Expect(json.Unmarshal(raw, &args)).To(Succeed())
			}
			requests[tool] = args
			switch tool {
			case "search_spaces":
				_, _ = w.Write([]byte(`{"result":true,"data":{"count":2,"list":[` +
					`{"id":3,"space_id":"2","space_type_id":"bkcc","space_uid":"bkcc__2","space_name":"kafka biz"},` +
					`{"id":131,"space_id":"proj","space_type_id":"bkci","space_uid":"bkci__proj","space_name":"kafka ci"}]}}`))
			case "find_metrics":
				_, _ = w.Write(
					[]byte(`{"result":true,"data":{"total":1,"metrics":[{"metric_field":"lag"}],` +
						`"alert":{"related_tables":["2_kafka.base"]}}}`),
				)
			case "find_index_sets":
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"result":false,"message":"not found"}`))
			case "find_log_collectors":
				_, _ = w.Write(
					[]byte(
						`{"result":true,"data":{"status":"success","total":81,"page":1,"page_size":80,` +
							`"has_more":true,"continuation":{"bk_biz_id":2,"keyword":"kafka","page":2,"page_size":80},` +
							`"items":[{"id":3,"name":"kafka collector","next_tool":{"name":"get_log_collector"}}]}}`,
					),
				)
			default:
				_, _ = w.Write([]byte(`{"result":true,"data":{"total":0,"items":[]}}`))
			}
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		cmd := newFindCmd(systemtest.BuildDeps(false))
		setFlags(cmd, "bk-biz-id", "2", "keyword", "kafka", "alert-id", "a1", "page_size", "80")

		stdout, err := systemtest.CaptureCommandStdout(func() error { return cmd.RunE(cmd, nil) })
		Expect(err).NotTo(HaveOccurred())
		var env map[string]any
		Expect(json.Unmarshal([]byte(stdout), &env)).To(Succeed())
		Expect(env["ok"]).To(BeTrue())
		results := env["data"].(map[string]any)["results"].([]any)
		byType := map[string]map[string]any{}
		for _, raw := range results {
			row := raw.(map[string]any)
			byType[row["type"].(string)] = row
		}
		Expect(byType).To(HaveLen(5))

		spaces := byType["space"]["items"].([]any)
		Expect(spaces[0].(map[string]any)["bk_biz_id"]).To(Equal("2"))
		Expect(spaces[1].(map[string]any)["bk_biz_id"]).To(Equal("-131"))
		Expect(byType["metric"]["alert"]).To(HaveKeyWithValue("related_tables", ContainElement("2_kafka.base")))
		Expect(byType["index_set"]["error"]).To(HaveKeyWithValue("code", "api_not_found"))
		Expect(byType["apm_application"]["total"]).To(BeNumerically("==", 0))
		Expect(byType["log_collector"]).To(HaveKeyWithValue("has_more", true))
		Expect(byType["log_collector"]["continuation"]).To(HaveKeyWithValue("page", BeNumerically("==", 2)))
		collector := byType["log_collector"]["items"].([]any)[0]
		Expect(collector).To(HaveKeyWithValue("next_tool", HaveKeyWithValue("name", "get_log_collector")))

		Expect(requests["find_metrics"]).To(HaveKeyWithValue("alert_id", "a1"))
		Expect(requests["find_metrics"]).To(HaveKeyWithValue("page_size", BeNumerically("==", 50)))
		Expect(requests["find_metrics"]).NotTo(HaveKey("mode"))
		Expect(requests["find_metrics"]).NotTo(HaveKey("candidate_limit"))
		Expect(requests["find_metrics"]).NotTo(HaveKey("entity_ref"))
		Expect(requests["find_metrics"]).NotTo(HaveKey("window_page"))
		Expect(requests["find_metrics"]).NotTo(HaveKey("include_all_templates"))
		Expect(requests["find_index_sets"]).To(HaveKeyWithValue("page_size", "80"))
		Expect(requests["find_index_sets"]).NotTo(HaveKey("alert_id"))
		Expect(requests["search_spaces"]).To(HaveKeyWithValue("space_name", "kafka"))
		Expect(requests["find_log_collectors"]).To(Equal(map[string]any{
			"bk_biz_id": "2", "keyword": "kafka", "page": "1", "page_size": "80",
		}))
	})

	It("keeps default listing unchanged without a keyword", func() {
		opts := findOptions{biz: "2", page: 1, pageSize: 20}
		types, err := opts.validate()
		Expect(err).NotTo(HaveOccurred())
		Expect(types).To(Equal([]string{"metric", "index_set", "apm_application"}))
	})

	It("uses the provided page for a deduplicated comma-separated and repeated selection", func() {
		var requests []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer GinkgoRecover()
			requests = append(requests, facade(r.URL.Path))
			Expect(r.URL.Query().Get("page")).To(Equal("2"))
			_, _ = w.Write(
				[]byte(
					`{"result":true,"data":{"total":0,"items":[],"has_more":false,"continuation":null}}`,
				),
			)
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		cmd := newFindCmd(systemtest.BuildDeps(false))
		Expect(cmd.Flags().Parse([]string{
			"--type", "log_collector,index_set", "--type", "log_collector",
			"--bk_biz_id", "2", "--keyword", "kafka", "--page", "2",
		})).To(Succeed())

		stdout, err := systemtest.CaptureCommandStdout(func() error { return cmd.RunE(cmd, nil) })
		Expect(err).NotTo(HaveOccurred())
		Expect(requests).To(Equal([]string{"find_log_collectors", "find_index_sets"}))
		var env map[string]any
		Expect(json.Unmarshal([]byte(stdout), &env)).To(Succeed())
		rows := env["data"].(map[string]any)["results"].([]any)
		Expect(rows[0]).To(HaveKeyWithValue("continuation", BeNil()))
		Expect(rows[0]).To(HaveKeyWithValue("has_more", false))
	})

	It("fails with the API error when every requested type fails", func() {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"result":false,"message":"not found"}`))
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		cmd := newFindCmd(systemtest.BuildDeps(false))
		setFlags(cmd, "type", "metric", "bk_biz_id", "2")

		cmd.SetErr(io.Discard)
		err := cmd.RunE(cmd, nil)
		Expect(err.(*output.CLIError).Code).To(Equal("api_not_found"))
	})

	It("reports when a legacy server ignores an explicit diagnostic request", func() {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"result":true,"data":{"total":0,"metrics":[]}}`))
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		cmd := newFindCmd(systemtest.BuildDeps(false))
		setFlags(cmd, "type", "metric", "bk_biz_id", "2", "mode", "diagnostic", "keyword", "demo")

		cmd.SetErr(io.Discard)
		err := cmd.RunE(cmd, nil)
		Expect(err.(*output.CLIError).Code).To(Equal("diagnostic_unavailable"))
	})

	DescribeTable(
		"rejects inputs that cannot be sent",
		func(code string, values ...string) {
			Expect(systemtest.SetupTestContext("https://bkapi.example.com/api")).To(Succeed())
			cmd := newFindCmd(systemtest.BuildDeps(false))
			setFlags(cmd, values...)
			cmd.SetErr(io.Discard)
			err := cmd.RunE(cmd, nil)
			Expect(err.(*output.CLIError).Code).To(Equal(code))
		},
		Entry("unknown type", "invalid_type", "type", "dashboard", "bk_biz_id", "2"),
		Entry("all mixed with one type", "invalid_type", "type", "all,index_set", "bk_biz_id", "2"),
		Entry("invalid page", "invalid_page", "page", "0", "bk_biz_id", "2"),
		Entry(
			"metric-only flag on index sets",
			"invalid_arguments",
			"type",
			"index_set",
			"bk_biz_id",
			"2",
			"table_id",
			"t",
		),
		Entry("space without keyword", "missing_arguments", "type", "space"),
		Entry("log collector without keyword", "missing_arguments", "type", "log_collector", "bk_biz_id", "2"),
		Entry("unsupported mode", "invalid_mode", "type", "metric", "bk_biz_id", "2", "mode", "future"),
		Entry("diagnostic options with legacy", "invalid_arguments", "bk_biz_id", "2", "candidate_limit", "2"),
		Entry(
			"diagnostic without metrics",
			"invalid_arguments",
			"type",
			"index_set",
			"bk_biz_id",
			"2",
			"mode",
			"diagnostic",
			"keyword",
			"demo",
		),
		Entry(
			"diagnostic without inputs",
			"missing_arguments",
			"type",
			"metric",
			"bk_biz_id",
			"2",
			"mode",
			"diagnostic",
		),
		Entry(
			"window without alert",
			"missing_arguments",
			"type",
			"metric",
			"bk_biz_id",
			"2",
			"mode",
			"diagnostic",
			"keyword",
			"demo",
			"window_page",
			"2",
		),
		Entry(
			"entity without alert",
			"missing_arguments",
			"type",
			"metric",
			"bk_biz_id",
			"2",
			"mode",
			"diagnostic",
			"keyword",
			"demo",
			"entity-ref",
			"fixture",
		),
		Entry(
			"candidate limit above bound",
			"invalid_candidate_limit",
			"type",
			"metric",
			"bk_biz_id",
			"2",
			"mode",
			"diagnostic",
			"keyword",
			"demo",
			"candidate_limit",
			"21",
		),
		Entry(
			"invalid window page",
			"invalid_window_page",
			"type",
			"metric",
			"bk_biz_id",
			"2",
			"mode",
			"diagnostic",
			"alert_id",
			"demo",
			"window_page",
			"0",
		),
		Entry(
			"legacy page controls in metric diagnostic output",
			"invalid_arguments",
			"type",
			"metric",
			"bk_biz_id",
			"2",
			"mode",
			"diagnostic",
			"keyword",
			"demo",
			"page",
			"2",
		),
		Entry("business types without business", "missing_arguments", "keyword", "kafka"),
	)

	Context("profile scoping and business alias checks", func() {
		var dir, v1File, v2File string

		BeforeEach(func() {
			dir = GinkgoT().TempDir()
			GinkgoT().Setenv("BK_CLI_CONFIG_DIR", dir)
			GinkgoT().Setenv("BK_CLI_MONITOR_PROFILE_FILE", "")
			v1File = filepath.Join(dir, "v1.yaml")
			v2File = filepath.Join(dir, "v2.yaml")
			Expect(os.WriteFile(v1File, []byte(testProfiles), 0o600)).To(Succeed())
			Expect(os.WriteFile(v2File, []byte(testProfilesV2), 0o600)).To(Succeed())
		})

		It("rejects --bk-biz-id alias conflicts and accepts matching alias under V1 and V2 profiles", func() {
			var called int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer GinkgoRecover()
				called++
				body := readMonitorRequest(r)
				Expect(body["bk_biz_id"]).To(Equal("100100"))
				_, _ = w.Write([]byte(`{"result":true,"data":{"total":0,"metrics":[]}}`))
			}))
			DeferCleanup(server.Close)
			Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
			Expect(
				config.CreateContext(
					"cloud",
					&config.Config{BkAPIURLTmpl: server.URL + "/{gateway_name}"},
				),
			).To(Succeed())
			cred, err := os.ReadFile(config.CredentialsPath("default"))
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(config.CredentialsPath("cloud"), cred, 0o600)).To(Succeed())

			// V1 conflict via --bk-biz-id alias must stop before any request.
			cmd := newFindCmd(v2Deps(false))
			setFlags(
				cmd,
				"type",
				"metric",
				"profile",
				"worker",
				"profile_file",
				v1File,
				"bk-biz-id",
				"200200",
			)
			_, err = runProfileCommand(cmd)
			Expect(err.(*output.CLIError).Code).To(Equal("profile_business_mismatch"))
			Expect(called).To(Equal(0))

			// V2 conflict via --bk-biz-id alias must stop before any request.
			cmd = newFindCmd(v2Deps(false))
			setFlags(
				cmd,
				"type", "metric",
				"profile", "monitor-prod",
				"component", "backend",
				"binding", "traffic",
				"profile_file", v2File,
				"bk-biz-id", "200200",
			)
			_, err = runProfileCommand(cmd)
			Expect(err.(*output.CLIError).Code).To(Equal("profile_business_mismatch"))
			Expect(called).To(Equal(0))

			// Matching --bk-biz-id succeeds without marking bk_biz_id as profile-applied.
			cmd = newFindCmd(v2Deps(false))
			setFlags(
				cmd,
				"type",
				"metric",
				"profile",
				"worker",
				"profile_file",
				v1File,
				"bk-biz-id",
				"100100",
			)
			env, err := runProfileCommand(cmd)
			Expect(err).NotTo(HaveOccurred())
			Expect(called).To(Equal(1))
			Expect(env["profile"]).To(HaveKeyWithValue("applied_fields", BeEmpty()))

			cmd = newFindCmd(v2Deps(false))
			setFlags(
				cmd,
				"type", "metric",
				"profile", "monitor-prod",
				"component", "backend",
				"binding", "traffic",
				"profile_file", v2File,
				"bk-biz-id", "100100",
			)
			env, err = runProfileCommand(cmd)
			Expect(err).NotTo(HaveOccurred())
			Expect(called).To(Equal(2))
			Expect(env["profile"]).To(HaveKeyWithValue("applied_fields", BeEmpty()))
		})

		DescribeTable(
			"enforces V2 binding capability boundaries for monitor find",
			func(code string, values ...string) {
				cmd := newFindCmd(v2Deps(true))
				args := append([]string{"profile", "monitor-prod", "profile_file", v2File}, values...)
				setFlags(cmd, args...)
				_, err := runProfileCommand(cmd)
				Expect(err.(*output.CLIError).Code).To(Equal(code))
			},
			Entry(
				"metric type with log binding",
				"profile_binding_mismatch",
				"component", "backend", "binding", "log", "type", "metric",
			),
			Entry(
				"metric type not bound on worker",
				"profile_binding_missing",
				"component", "worker", "type", "metric",
			),
			Entry(
				"metric type ambiguous across multiple metric bindings",
				"needs_binding",
				"component", "backend", "type", "metric",
			),
			Entry(
				"multi-type find with explicit binding",
				"profile_binding_mismatch",
				"component", "backend", "binding", "log", "type", "metric,index_set",
			),
			Entry(
				"multi-type find without binding",
				"profile_binding_mismatch",
				"component", "backend", "type", "metric,index_set",
			),
			Entry(
				"explicit --type all under V2 profile",
				"profile_binding_mismatch",
				"component", "backend", "binding", "log", "type", "all",
			),
			Entry(
				"non-find module binding without --type",
				"profile_binding_mismatch",
				"component", "backend", "binding", "policy",
			),
			Entry(
				"omitted --type and --binding on multi-binding component",
				"needs_binding",
				"component", "backend",
			),
		)

		It("routes V2 find requests to each binding's heterogeneous source and scopes omitted --type", func() {
			type hit struct {
				server string
				tool   string
				biz    string
			}
			var hits []hit
			handler := func(label string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					defer GinkgoRecover()
					tool := facade(r.URL.Path)
					biz := r.URL.Query().Get("bk_biz_id")
					if body := readMonitorRequest(r); biz == "" && body["bk_biz_id"] != nil {
						biz = jsonText(body["bk_biz_id"])
					}
					hits = append(hits, hit{server: label, tool: tool, biz: biz})
					switch tool {
					case "find_metrics":
						_, _ = w.Write(
							[]byte(`{"result":true,"data":{"total":0,"metrics":[]}}`),
						)
					default:
						_, _ = w.Write([]byte(`{"result":true,"data":{"total":0,"items":[]}}`))
					}
				}
			}
			logsServer := httptest.NewServer(handler("logs"))
			tracesServer := httptest.NewServer(handler("traces"))
			DeferCleanup(logsServer.Close)
			DeferCleanup(tracesServer.Close)
			Expect(systemtest.SetupTestContext(logsServer.URL)).To(Succeed())
			Expect(
				config.CreateContext(
					"cloud",
					&config.Config{BkAPIURLTmpl: tracesServer.URL + "/{gateway_name}"},
				),
			).To(Succeed())
			cred, err := os.ReadFile(config.CredentialsPath("default"))
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(config.CredentialsPath("cloud"), cred, 0o600)).To(Succeed())

			// 1. Explicit metric binding routes to traces source (cloud / 100100).
			cmd := newFindCmd(v2Deps(false))
			setFlags(
				cmd,
				"profile", "monitor-prod", "profile_file", v2File,
				"component", "backend", "binding", "traffic", "type", "metric",
			)
			env, err := runProfileCommand(cmd)
			Expect(err).NotTo(HaveOccurred())
			Expect(env["profile"]).To(HaveKeyWithValue("module", "metric"))
			Expect(env["profile"]).To(HaveKeyWithValue("context", "cloud"))
			Expect(hits).To(Equal([]hit{{server: "traces", tool: "find_metrics", biz: "100100"}}))

			// 2. Auto-selected single log binding routes index_set to logs source (default / 200200).
			hits = nil
			cmd = newFindCmd(v2Deps(false))
			setFlags(
				cmd,
				"profile", "monitor-prod", "profile_file", v2File,
				"component", "backend", "type", "index_set",
			)
			env, err = runProfileCommand(cmd)
			Expect(err).NotTo(HaveOccurred())
			Expect(env["profile"]).To(HaveKeyWithValue("module", "log"))
			Expect(env["profile"]).To(HaveKeyWithValue("context", "default"))
			Expect(hits).To(Equal([]hit{{server: "logs", tool: "find_index_sets", biz: "200200"}}))

			// 3. Omitting --type with --binding log stays on index_set and never queries metrics/apm on
			// logs source.
			hits = nil
			cmd = newFindCmd(v2Deps(false))
			setFlags(
				cmd,
				"profile", "monitor-prod", "profile_file", v2File,
				"component", "backend", "binding", "log", "keyword", "kafka",
			)
			env, err = runProfileCommand(cmd)
			Expect(err).NotTo(HaveOccurred())
			Expect(env["profile"]).To(HaveKeyWithValue("module", "log"))
			Expect(hits).To(Equal([]hit{{server: "logs", tool: "find_index_sets", biz: "200200"}}))

			// 4. Auto-selected single apm binding routes apm_application to traces source (cloud / 100100).
			hits = nil
			cmd = newFindCmd(v2Deps(false))
			setFlags(
				cmd,
				"profile", "monitor-prod", "profile_file", v2File,
				"component", "backend", "type", "apm_application",
			)
			env, err = runProfileCommand(cmd)
			Expect(err).NotTo(HaveOccurred())
			Expect(env["profile"]).To(HaveKeyWithValue("module", "apm"))
			Expect(env["profile"]).To(HaveKeyWithValue("context", "cloud"))
			Expect(hits).To(Equal([]hit{{server: "traces", tool: "find_apm_applications", biz: "100100"}}))
		})
	})
})
