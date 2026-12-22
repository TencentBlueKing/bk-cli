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

package system

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/credential"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

var _ = Describe("SOPS grouped and flat commands", func() {
	var dir string
	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", dir)
	})
	build := func(dryRun bool) *cobra.Command {
		root := &cobra.Command{Use: "bk-cli", SilenceUsage: true, SilenceErrors: true}
		specs := []systemcmd.SystemSpec{newSOPSSystemSpec()}
		Expect(registerSystemSpecs(root, specs, systemtest.BuildDeps(dryRun), actionsFS)).To(Succeed())
		return root
	}
	run := func(dryRun bool, args ...string) (string, error) {
		cmd := build(dryRun)
		cmd.SetArgs(append([]string{"sops"}, args...))
		return systemtest.CaptureCommandStdout(cmd.Execute)
	}
	It("exposes seven modules with examples, without removing any flat commands", func() {
		root := build(true)
		counts := map[string]int{
			"project": 2, "template": 8, "task": 9, "node": 6, "periodic": 6, "plugin": 3, "analytics": 2,
		}
		for name, count := range counts {
			group, _, err := root.Find([]string{"sops", name})
			Expect(err).NotTo(HaveOccurred())
			Expect(group.Commands()).To(HaveLen(count), name)
			for _, cmd := range group.Commands() {
				Expect(cmd.Example).To(ContainSubstring(cmd.CommandPath()), cmd.Name())
				Expect(cmd.Flags().Lookup("stage")).NotTo(BeNil())
			}
		}
		flat := []string{
			"get_template_list", "get_task_list", "get_task_detail", "get_task_status",
			"create_task", "start_task", "operate_task",
		}
		for _, name := range flat {
			cmd, _, err := root.Find([]string{"sops", name})
			Expect(err).NotTo(HaveOccurred())
			Expect(cmd.CommandPath()).To(Equal("bk-cli sops " + name))
		}
	})
	DescribeTable(
		"selects the SOPS route from the context credential",
		func(cred credential.Credential, prefix string) {
			Expect(systemtest.SetupTestContext("https://example.com/api")).To(Succeed())
			key, err := credential.DeriveKey()
			Expect(err).NotTo(HaveOccurred())
			Expect(credential.Save(config.CredentialsPath("default"), &cred, key)).To(Succeed())

			for _, tc := range []struct{ args, path string }{
				{"project get_user_project_list", "get_user_project_list/"},
				{"template get_template_info --template_id 9 --bk_biz_id 2", "get_template_info/9/2/"},
				{"task create_task --template_id 9 --bk_biz_id 2 --name smoke", "create_task/9/2/"},
				{"node get_task_node_data --task_id 7 --bk_biz_id 2 --node_id n --component_code bk_display", "get_task_node_data/2/7/"},
				{"periodic get_periodic_task_list --bk_biz_id 2", "get_periodic_task_list/2/"},
				{"plugin get_plugin_list --bk_biz_id 2", "get_plugin_list/2/"},
				{"analytics get_task_effective_time --task_id 7 --bk_biz_id 2", "get_task_effective_time/7/2/"},
				{"get_task_list --bk_biz_id 2", "get_task_list/2/"},
				{"start_task --task_id 7 --bk_biz_id 2", "start_task/7/2/"},
			} {
				out, err := run(true, append(strings.Fields(tc.args), "--stage", "testing")...)
				Expect(err).NotTo(HaveOccurred(), tc.args)
				Expect(
					out,
				).To(
					ContainSubstring("https://example.com/api/bk-sops/testing/"+prefix+tc.path),
					tc.args,
				)
			}
		},
		Entry(
			"personal token",
			credential.Credential{Type: credential.TypePersonalToken, PersonalToken: "test-personal"},
			"tools/",
		),
		Entry(
			"access token",
			credential.Credential{Type: credential.TypeAccessToken, AccessToken: "test-access"},
			"",
		),
		Entry("app and token", credential.Credential{
			Type: credential.TypeAppUser, BkAppCode: "app", BkAppSecret: "secret", BkToken: "token",
		}, ""),
		Entry("app and ticket", credential.Credential{
			Type: credential.TypeAppUser, BkAppCode: "app", BkAppSecret: "secret", BkTicket: "ticket",
		}, ""),
	)
	DescribeTable("treats an empty optional body like an omitted body", func(args string) {
		Expect(systemtest.SetupTestContext("https://example.com")).To(Succeed())
		base := append(strings.Fields(args), "--bk_biz_id", "2")
		want, err := run(true, base...)
		Expect(err).NotTo(HaveOccurred())
		for _, flag := range [][]string{{"--body", ""}, {"--body="}} {
			got, err := run(true, append(base, flag...)...)
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(MatchJSON(want))
		}
	},
		Entry("templates", "get_template_list"),
		Entry("tasks", "get_task_list"),
		Entry("task detail", "get_task_detail --task_id 10"),
		Entry("task status", "get_task_status --task_id 10"),
		Entry("create", "create_task --template_id 3 --name demo"),
		Entry("start", "start_task --task_id 10"),
		Entry("operate", "operate_task --task_id 10 --action pause"),
	)
	It("reports missing flags before reading a file or waiting on an open stdin pipe", func() {
		Expect(systemtest.SetupTestContext("https://example.com")).To(Succeed())
		binary := filepath.Join(dir, "bk-cli")
		output, err := exec.Command("go", "build", "-o", binary, "../..").CombinedOutput()
		Expect(err).NotTo(HaveOccurred(), string(output))

		for _, tc := range []struct{ args, missing string }{
			{"start_task --bk_biz_id 2", "task_id"},
			{"task start_task --bk_biz_id 2", "task_id"},
			{"create_task --bk_biz_id 2", "template_id"},
			{"task create_task --template_id 3", "bk_biz_id"},
			{"operate_task --bk_biz_id 2 --action pause", "task_id"},
			{"get_task_detail --bk_biz_id 2", "task_id"},
			{"task get_tasks_status", "bk_biz_id"},
			{"template create_template_scheme --bk_biz_id 2", "template_id"},
			{"plugin get_plugin_detail --bk_biz_id 2", "code"},
		} {
			args := append([]string{"sops"}, strings.Fields(tc.args)...)
			args = append(args, "--dry-run", "--body", "-")
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			child := exec.CommandContext(ctx, binary, args...)
			// Keep the writer open until the child exits. Reading stdin would block.
			stdin, err := child.StdinPipe()
			Expect(err).NotTo(HaveOccurred())
			output, err := child.CombinedOutput()
			timedOut := ctx.Err()
			cancel()
			_ = stdin.Close()
			Expect(timedOut).NotTo(HaveOccurred(), tc.args)
			Expect(err).To(BeAssignableToTypeOf(&exec.ExitError{}), tc.args)
			Expect(string(output)).To(MatchRegexp(`"message": "[^\n]*`+tc.missing), tc.args)

			_, err = run(
				true,
				append(strings.Fields(tc.args), "--body", "@"+filepath.Join(dir, "missing"))...)
			Expect(err).To(MatchError(ContainSubstring(tc.missing)), tc.args)
		}
	})
	It("preserves legacy array previews from inline, file and stdin overrides", func() {
		Expect(systemtest.SetupTestContext("https://example.com")).To(Succeed())
		path := filepath.Join(dir, "body.json")
		Expect(os.WriteFile(path, []byte("[]"), 0o600)).To(Succeed())
		original := os.Stdin
		DeferCleanup(func() { os.Stdin = original })
		for _, args := range []string{"start_task", "task start_task", "operate_task", "task operate_task"} {
			input, err := os.Open(path)
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(input.Close)
			os.Stdin = input
			base := append(strings.Fields(args), "--bk_biz_id", "2", "--task_id", "10", "--body")
			for _, body := range []string{"[]", "@" + path, "-"} {
				out, err := run(true, append(base, body)...)
				Expect(err).NotTo(HaveOccurred())
				Expect(out).To(ContainSubstring(`"body": []`))
			}
		}
		_, err := run(true, "start_task", "--bk_biz_id", "2", "--task_id", "10", "--body", "[")
		Expect(err).To(HaveOccurred())
		_, err = run(true, "task", "get_tasks_status", "--bk_biz_id", "2", "--body", "[]")
		Expect(err).To(MatchError(ContainSubstring("JSON object")))
	})
	DescribeTable("keeps flat create_task overrides on the shared JSON path", func(payload, groupedError string) {
		Expect(systemtest.SetupTestContext("https://example.com")).To(Succeed())
		path := filepath.Join(dir, "task.json")
		Expect(os.WriteFile(path, []byte(payload), 0o600)).To(Succeed())
		input, err := os.Open(path)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(input.Close)
		original := os.Stdin
		os.Stdin = input
		DeferCleanup(func() { os.Stdin = original })

		for _, body := range []string{payload, "@" + path, "-"} {
			out, err := run(true, "create_task", "--bk_biz_id", "2", "--template_id", "100",
				"--name", "ignored", "--constants", "ignored", "--body", body)
			if payload == "[" {
				Expect(err).To(MatchError(ContainSubstring("request_error")), body)
				continue
			}
			Expect(err).NotTo(HaveOccurred(), body)
			Expect(out).To(ContainSubstring(`"body": `+payload), body)
			Expect(out).NotTo(ContainSubstring("ignored"))
		}
		_, err = run(true, "task", "create_task", "--bk_biz_id", "2", "--template_id", "100", "--body", payload)
		Expect(err).To(MatchError(ContainSubstring(groupedError)))
	},
		Entry("array", "[]", "JSON object"),
		Entry("empty object", "{}", "name cannot be empty"),
		Entry("invalid JSON", "[", "JSON object"),
	)
	It("documents the task filter version limits in both flag descriptions", func() {
		cmd, _, err := build(true).Find([]string{"sops", "task", "get_task_list"})
		Expect(err).NotTo(HaveOccurred())
		for _, key := range []string{"template_source", "create_info"} {
			usage := cmd.Flags().Lookup(key).Usage
			Expect(usage).To(ContainSubstring("internal V3.6.X API Server"))
			Expect(usage).To(ContainSubstring("ignored by public bk-sops"))
		}
	})
	It("keeps rejecting missing required bodies and empty files", func() {
		_, err := run(false, "task", "get_tasks_status", "--bk_biz_id", "2", "--body=")
		Expect(err).To(MatchError(ContainSubstring("required parameter --body")))
		Expect(systemtest.SetupTestContext("https://example.com")).To(Succeed())
		path := filepath.Join(dir, "empty.json")
		Expect(os.WriteFile(path, nil, 0o600)).To(Succeed())
		_, err = run(true, "start_task", "--bk_biz_id", "2", "--task_id", "10", "--body", "@"+path)
		Expect(err).To(MatchError(ContainSubstring("is empty")))
	})
	It("sends exact constants and integer batch IDs to the gateway", func() {
		bodies := make(chan string, 2)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			bodies <- string(body)
			_, _ = fmt.Fprintln(w, `{"result":true}`)
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		_, err := run(false, "create_task", "--name", "deploy", "--bk_biz_id", "2", "--template_id", "100",
			"--constants", `{"id":9007199254740993,"nested":[987654321012345678,{"k":1.25}]}`)
		Expect(err).NotTo(HaveOccurred())
		Expect(
			bodies,
		).To(
			Receive(And(ContainSubstring("9007199254740993"), ContainSubstring("987654321012345678"))),
		)
		_, err = run(
			false,
			"task",
			"get_tasks_status",
			"--bk_biz_id",
			"2",
			"--body",
			`{"task_id_list":[1.0,1e1,9007199254740993.0],"include_children_status":false,"scope":"project"}`,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(bodies).To(Receive(And(ContainSubstring(`[1,10,9007199254740993]`),
			ContainSubstring(`"include_children_status":false`), ContainSubstring(`"scope":"project"`))))
	})
	DescribeTable(
		"sends the expected query to the gateway",
		func(args string, expected url.Values) {
			queries := make(chan url.Values, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				queries <- r.URL.Query()
				_, _ = fmt.Fprintln(w, `{"result":true}`)
			}))
			DeferCleanup(server.Close)
			Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
			_, err := run(false, append(strings.Fields(args), "--bk_biz_id", "2")...)
			Expect(err).NotTo(HaveOccurred())
			Expect(queries).To(Receive(Equal(expected)))
		},
		Entry("legacy count only", "get_task_list --limit 0", url.Values{"limit": {"0"}}),
		Entry("default pagination", "get_task_list", url.Values{}),
		Entry("zero offset and limit", "analytics get_mini_app_list --limit 0 --offset 0",
			url.Values{"limit": {"0"}, "offset": {"0"}}),
		Entry(
			"project source",
			"task get_task_list --template_source project",
			url.Values{"template_source": {"project"}},
		),
		Entry(
			"stored source and explicit false filter",
			"task get_task_list --template_source business --is_started=false",
			url.Values{"template_source": {"project"}, "is_started": {"false"}},
		),
		Entry("one-time tasks", "task get_task_list --template_source onetime --template_id 001",
			url.Values{"template_source": {"onetime"}, "template_id": {"001"}}),
		Entry("internal task filters", "task get_task_list --template_source business --create_info sample",
			url.Values{"template_source": {"project"}, "create_info": {"sample"}}),
		Entry("omitted template format", "template get_template_info --template_id 3", url.Values{}),
		Entry("explicit template options", "template get_template_info --template_id 3 --template_format json "+
			"--include_constants=false --include_subprocess --unfold_subprocess --include_executor_proxy "+
			"--include_notify --include_webhook --scope project",
			url.Values{
				"format":             {"json"},
				"include_constants":  {"false"},
				"include_subprocess": {"true"},
				"unfold_subprocess": {
					"true",
				},
				"include_executor_proxy": {"true"},
				"include_notify":         {"true"},
				"include_webhook":        {"true"},
				"scope":                  {"project"},
			}),
		Entry("project templates", "template get_template_list --template_source project",
			url.Values{"template_source": {"project"}}),
		Entry(
			"YAML export",
			"template get_template_info --template_id 3 --template_format yaml --template_source project",
			url.Values{"format": {"yaml"}, "template_source": {"project"}},
		),
		Entry(
			"flat status omits false",
			"get_task_status --task_id 1 --with_ex_data=false --with_failed_node_info=false",
			url.Values{},
		),
		Entry(
			"mixed status",
			"task get_task_status --task_id 1 --with_ex_data --with_failed_node_info=false --with_auto_retry_status",
			url.Values{"with_ex_data": {"true"}, "with_auto_retry_status": {"true"}},
		),
	)
	It("preserves project as a template source in legacy request bodies", func() {
		Expect(systemtest.SetupTestContext("https://example.com")).To(Succeed())
		out, err := run(true, "create_task", "--bk_biz_id", "2", "--template_id", "3",
			"--body", `{"name":"demo","template_source":"project"}`)
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(ContainSubstring(`"template_source": "project"`))
	})
	DescribeTable(
		"rejects invalid parameters before dispatch",
		func(args, field string) {
			_, err := run(false, strings.Fields(args)...)
			Expect(err).To(MatchError(ContainSubstring(field)))
		},
		Entry(
			"reserved format",
			"template get_template_info --bk_biz_id 2 --template_id 1 --format yaml",
			"unknown flag",
		),
		Entry("negative limit", "get_task_list --bk_biz_id 2 --limit -1", "limit"),
		Entry("negative offset", "analytics get_mini_app_list --bk_biz_id 2 --offset -1", "offset"),
		Entry("template path ID", "template get_template_info --bk_biz_id 2 --template_id 0", "template_id"),
		Entry(
			"template format",
			"template get_template_info --bk_biz_id 2 --template_id 1 --template_format xml",
			"format",
		),
		Entry(
			"task-only source",
			"template get_template_list --bk_biz_id 2 --template_source onetime",
			"template_source",
		),
		Entry("unknown source", "task get_task_list --bk_biz_id 2 --template_source other", "template_source"),
	)
	It("uses a raw file instead of synthesized flags, validating the actual request", func() {
		Expect(systemtest.SetupTestContext("https://example.com")).To(Succeed())
		path := filepath.Join(dir, "task.json")
		payload := []byte(`{"name":"from-file","template_schemes_id":["a",23]}`)
		Expect(os.WriteFile(path, payload, 0o600)).To(Succeed())
		args := []string{
			"task", "create_task", "--bk_biz_id", "2", "--template_id", "10", "--body", "@" + path,
			"--name", "ignored", "--template_source", "ignored",
		}
		result, err := run(true, args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(ContainSubstring("from-file"))
		Expect(result).NotTo(ContainSubstring("ignored"))
		conflict := []byte(`{"name":"from-file","template_schemes_id":12,"pipeline_tree":{}}`)
		Expect(os.WriteFile(path, conflict, 0o600)).To(Succeed())
		_, err = run(true, "task", "create_task", "--bk_biz_id", "2", "--template_id", "10", "--body", "@"+path)
		Expect(err).To(MatchError(ContainSubstring("pipeline_tree")))
	})
	It("preserves an IAM denial without retrying or printing the access token", func() {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintln(w, `{"result":false,"message":"no template permission"}`)
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		result, err := run(false, "template", "get_template_info", "--bk_biz_id", "2", "--template_id", "10")
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(ContainSubstring("no template permission"))
		Expect(result).To(ContainSubstring("403"))
		Expect(result).NotTo(ContainSubstring("token-123"))
		Expect(requests.Load()).To(Equal(int32(1)))
	})
	It("does not send previews or invalid inputs, and does not retry a timed out write", func() {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			time.Sleep(400 * time.Millisecond)
			_, _ = fmt.Fprintln(w, `{"result":true}`)
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		path := config.ConfigPath("default")
		cfg, err := config.Load(path)
		Expect(err).NotTo(HaveOccurred())
		cfg.Timeout = 150 * time.Millisecond
		Expect(cfg.Save(path)).To(Succeed())
		args := []string{"task", "start_task", "--bk_biz_id", "2", "--task_id", "10"}
		_, err = run(true, args...)
		Expect(err).NotTo(HaveOccurred())
		_, err = run(
			false,
			"periodic",
			"set_periodic_task_enabled",
			"--bk_biz_id",
			"2",
			"--task_id",
			"10",
			"--body",
			"{}",
		)
		Expect(err).To(MatchError(ContainSubstring("enabled")))
		Expect(requests.Load()).To(BeZero())
		_, err = run(false, args...)
		Expect(err).To(HaveOccurred())
		Expect(requests.Load()).To(Equal(int32(1)))
	})
})
