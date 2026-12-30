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

package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	mcpcmd "github.com/TencentBlueKing/bk-cli/cmd/mcp"
	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

const secret = "s3cr3t-token"

type result struct {
	stdout, stderr string
	exit           int
}

func (r result) json(stream string) map[string]any {
	var document map[string]any
	Expect(json.Unmarshal([]byte(stream), &document)).To(Succeed(), stream)
	return document
}

// failingReader fails the test if the command reads stdin.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	Fail("stdin must not be read")
	return 0, io.EOF
}

type partialWriter struct{ writes int }

func (w *partialWriter) Write(_ []byte) (int, error) {
	w.writes++
	return 1, io.ErrShortWrite
}

func newTestCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "mcp", SilenceErrors: true, SilenceUsage: true}
	cmd.PersistentFlags().String("context", "", "")
	cmd.PersistentFlags().Bool("dry-run", false, "")
	cmd.PersistentFlags().BoolP("verbose", "v", false, "")
	cmd.PersistentFlags().Bool("insecure", false, "")
	mcpcmd.AddLocalCommands(cmd, func() string { return "test" })
	return cmd
}

func run(stdin io.Reader, args ...string) result {
	cmd := newTestCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetIn(stdin)
	cmd.SetArgs(args)
	err := cmd.Execute()
	exit := 0
	if err != nil {
		var cliErr *output.CLIError
		Expect(errors.As(err, &cliErr)).To(BeTrue(), err.Error())
		exit = cliErr.ExitCode
	}
	return result{stdout: stdout.String(), stderr: stderr.String(), exit: exit}
}

func setupContext() {
	GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
	Expect(os.MkdirAll(config.ContextDir("prod"), 0o700)).To(Succeed())
	Expect(config.SetActiveContext("prod")).To(Succeed())
}

func writeConfig(servers string) {
	setupContext()
	dir := config.ContextDir("prod")
	content := `{"mcpServers":{` + servers + `}}`
	Expect(os.WriteFile(filepath.Join(dir, "mcp.json"), []byte(content), 0o600)).To(Succeed())
}

func server(name, url, headers string) string {
	if headers == "" {
		headers = "{}"
	}
	return fmt.Sprintf(`%q:{"type":"http","url":%q,"headers":%s}`, name, url, headers)
}

var searchTool = `[{"name":"search","description":"Search things","inputSchema":{"type":"object","required":["keyword"],
	"properties":{"keyword":{"type":"string"},"limit":{"type":"integer"},"enabled":{"type":"boolean"},
	"body":{"type":"string"}}}},{"name":"other","inputSchema":{"type":"object"}}]`

var _ = Describe("bk-cli mcp", func() {
	var fake *testServer

	BeforeEach(func() {
		fake = newTestServer(searchTool)
		writeConfig(server("demo", fake.URL, `{"Authorization":"Bearer `+secret+`"}`))
	})

	Describe("local help and listing", func() {
		It("prints command help without any configuration or requests", func() {
			GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
			for _, name := range []string{"list", "show", "add", "remove", "check", "tools", "call"} {
				r := run(failingReader{}, name, "--help")
				Expect(r.exit).To(Equal(0))
				Expect(r.stdout).To(ContainSubstring("mcp " + name))
			}
			Expect(fake.Requests()).To(BeEmpty())
		})

		It("lists servers with every header value masked", func() {
			writeConfig(
				server(
					"zeta",
					"https://z.example/mcp",
					`{"X-Api-Key":"`+secret+`","Authorization":"Bearer `+secret+`"}`,
				) +
					"," + server(
					"alpha",
					"https://a.example/mcp",
					"",
				),
			)
			r := run(failingReader{}, "list")
			Expect(r.exit).To(Equal(0))
			Expect(r.stdout).NotTo(ContainSubstring(secret))
			data := r.json(r.stdout)["data"].(map[string]any)
			Expect(data["server_count"]).To(BeEquivalentTo(2))
			servers := data["servers"].([]any)
			Expect(servers[0].(map[string]any)["name"]).To(Equal("alpha"))
			Expect(
				servers[1].(map[string]any)["headers"],
			).To(
				Equal(map[string]any{"X-Api-Key": "***", "Authorization": "***"}),
			)
		})

		It("shows a masked configuration offline even with invalid credentials", func() {
			writeConfig(server("demo", fake.URL, `{"Authorization":"Bearer ","X-Api-Key":"`+secret+`"}`))
			r := run(failingReader{}, "show", "demo", "--jq", ".data.server")
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(r.json(r.stdout)).To(HaveKeyWithValue("name", "demo"))
			Expect(r.json(r.stdout)["headers"]).To(HaveKeyWithValue("X-Api-Key", "***"))
			Expect(r.stdout).NotTo(ContainSubstring(secret))
			Expect(fake.Requests()).To(BeEmpty())
		})

		It("allows server and argument names that match subcommands", func() {
			fake = newTestServer(
				`[{"name":"add","inputSchema":{"type":"object","properties":{"list":{"type":"integer"},"tools":{"type":"boolean"},"check":{"type":"string"}}}}]`,
			)
			for _, name := range []string{"add", "remove"} {
				Expect(run(failingReader{}, "add", name, fake.URL).exit).To(Equal(0))
				Expect(run(failingReader{}, "show", name).exit).To(Equal(0))
			}
			r := run(
				failingReader{},
				"call",
				"remove",
				"add",
				"--list",
				"5",
				"--tools=false",
				"--check",
				"abc",
			)
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(
				fake.CallArguments(),
			).To(
				Equal(map[string]any{"list": float64(5), "tools": false, "check": "abc"}),
			)
		})

		It("lists entries it cannot use without failing", func() {
			writeConfig(server("demo", fake.URL, "") + `,"local":{"command":"npx"}`)
			r := run(failingReader{}, "list")
			Expect(r.exit).To(Equal(0), r.stderr)
			data := r.json(r.stdout)["data"].(map[string]any)
			Expect(data["server_count"]).To(BeEquivalentTo(1))
			Expect(data["unsupported_servers"]).To(ConsistOf(HaveKeyWithValue("name", "local")))
		})
	})

	Describe("context file selection", func() {
		It("uses the process context unless an explicit context or standalone file is selected", func() {
			Expect(os.MkdirAll(config.ContextDir("test"), 0o700)).To(Succeed())
			GinkgoT().Setenv("BK_CLI_CONTEXT", "test")
			result := run(failingReader{}, "add", "demo", "https://test.example/mcp")
			Expect(result.exit).To(Equal(0), result.stderr)
			Expect(result.json(result.stdout)["data"]).To(HaveKeyWithValue(
				"config_file", filepath.Join(config.ContextDir("test"), "mcp.json"),
			))
			GinkgoT().Setenv("BK_CLI_CONTEXT", "missing")
			Expect(run(failingReader{}, "list", "--context=prod").exit).To(Equal(0))
			file := filepath.Join(config.ContextDir("test"), "mcp.json")
			Expect(run(failingReader{}, "list", "--config", file).exit).To(Equal(0))
			Expect(config.ActiveContextName()).To(Equal("prod"))
		})

		It("isolates the same server name across contexts without changing current", func() {
			Expect(os.MkdirAll(config.ContextDir("test"), 0o700)).To(Succeed())
			r := run(failingReader{}, "add", "demo", "https://test.example/mcp", "--context", "test")
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(
				r.json(r.stdout)["data"],
			).To(
				HaveKeyWithValue("config_file", filepath.Join(config.ContextDir("test"), "mcp.json")),
			)

			r = run(failingReader{}, "--context=test", "call", "demo", "search", "--body={}", "--dry-run")
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(r.json(r.stdout)["request"]).To(HaveKeyWithValue("url", "https://test.example/mcp"))
			r = run(failingReader{}, "check", "demo")
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(fake.Count("tools/list")).To(Equal(1))

			r = run(failingReader{}, "remove", "demo", "--context=test")
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(run(failingReader{}, "list", "--jq", ".data.server_count").stdout).To(Equal("1\n"))
			Expect(config.ActiveContextName()).To(Equal("prod"))
		})

		It("helps locate a server in another context without switching or contacting it", func() {
			Expect(os.MkdirAll(config.ContextDir("test"), 0o700)).To(Succeed())
			Expect(run(failingReader{}, "add", "other", fake.URL, "--context", "test").exit).To(Equal(0))
			r := run(failingReader{}, "check", "other")
			Expect(r.exit).To(Equal(1))
			failure := r.json(r.stderr)["error"].(map[string]any)
			Expect(failure["code"]).To(Equal("mcp_server_not_found"))
			Expect(failure["hint"]).To(ContainSubstring("context 'prod'"))
			Expect(failure["hint"]).To(ContainSubstring("bk-cli context list"))
			Expect(failure["hint"]).To(ContainSubstring("bk-cli mcp list --context NAME"))
			Expect(config.ActiveContextName()).To(Equal("prod"))
			Expect(fake.Requests()).To(BeEmpty())
		})

		It("keeps replacement guidance scoped to the selected file", func() {
			Expect(os.MkdirAll(config.ContextDir("test"), 0o700)).To(Succeed())
			args := []string{"add", "demo", fake.URL, "--context", "test"}
			Expect(run(failingReader{}, args...).exit).To(Equal(0))
			r := run(failingReader{}, args...)
			Expect(r.exit).To(Equal(1))
			failure := r.json(r.stderr)["error"].(map[string]any)
			Expect(failure["code"]).To(Equal("mcp_server_exists"))
			Expect(failure["hint"]).To(ContainSubstring("--context"))
			Expect(failure["hint"]).To(ContainSubstring("--context test"))
			Expect(failure["hint"]).NotTo(ContainSubstring("bk-cli mcp remove demo"))
		})

		It("lists an empty context without creating a file or falling back to the old global config", func() {
			global := filepath.Join(config.BaseDirectory(), "mcp.json")
			Expect(
				os.WriteFile(
					global,
					[]byte(`{"mcpServers":{`+server("demo", fake.URL, "")+`}}`),
					0o600,
				),
			).To(
				Succeed(),
			)
			Expect(os.MkdirAll(config.ContextDir("empty"), 0o700)).To(Succeed())
			Expect(config.SetActiveContext("empty")).To(Succeed())
			r := run(failingReader{}, "list")
			Expect(r.exit).To(Equal(0), r.stderr)
			data := r.json(r.stdout)["data"].(map[string]any)
			Expect(data["servers"]).To(Equal([]any{}))
			Expect(data["server_count"]).To(BeEquivalentTo(0))
			Expect(data["config_file"]).To(Equal(filepath.Join(config.ContextDir("empty"), "mcp.json")))
			Expect(os.ReadDir(config.ContextDir("empty"))).To(BeEmpty())
			r = run(failingReader{}, "check", "demo")
			Expect(r.exit).To(Equal(1))
			Expect(r.stderr).To(ContainSubstring("mcp_config_not_found"))
			Expect(r.stderr).To(ContainSubstring("context 'empty'"))
			Expect(r.stderr).To(ContainSubstring("context use NAME"))
			Expect(fake.Requests()).To(BeEmpty())
		})

		It("does not select or activate the first context when current is absent", func() {
			Expect(os.Remove(filepath.Join(config.BaseDirectory(), "current"))).To(Succeed())
			r := run(failingReader{}, "add", "another", fake.URL)
			Expect(r.exit).To(Equal(1))
			Expect(r.stderr).To(ContainSubstring("context_not_found"))
			Expect(config.ActiveContextName()).To(BeEmpty())
			Expect(filepath.Join(config.BaseDirectory(), "mcp.json")).NotTo(BeAnExistingFile())
			Expect(run(failingReader{}, "--context=prod", "list").exit).To(Equal(0))
			Expect(config.ActiveContextName()).To(BeEmpty())
		})

		It(
			"supports an external file without initializing a context and reports a missing explicit path",
			func() {
				dir := GinkgoT().TempDir()
				GinkgoT().Setenv("BK_CLI_CONFIG_DIR", filepath.Join(dir, "unused"))
				path := filepath.Join(dir, "nested", "external.json")
				r := run(failingReader{}, "list", "--config", path)
				Expect(r.exit).To(Equal(1))
				Expect(r.stderr).To(ContainSubstring("mcp_config_not_found"))
				Expect(r.stderr).NotTo(ContainSubstring("context list"))
				r = run(failingReader{}, "add", "demo", fake.URL, "--config", path)
				Expect(r.exit).To(Equal(0), r.stderr)
				Expect(run(failingReader{}, "check", "demo", "--config", path).exit).To(Equal(0))
				Expect(run(failingReader{}, "remove", "demo", "--config", path).exit).To(Equal(0))
				Expect(config.BaseDirectory()).NotTo(BeADirectory())
			},
		)

		It("rejects unsafe active names and never creates a context from mcp add", func() {
			Expect(config.SetActiveContext("../outside")).To(Succeed())
			Expect(run(failingReader{}, "list").stderr).To(ContainSubstring("invalid_context_name"))
			r := run(failingReader{}, "add", "demo", fake.URL, "--context", "missing")
			Expect(r.stderr).To(ContainSubstring("context_not_found"))
			Expect(config.ContextDir("missing")).NotTo(BeADirectory())
		})
	})

	Describe("usage errors", func() {
		DescribeTable(
			"fail locally with exit 1 and no network",
			func(code string, args ...string) {
				r := run(failingReader{}, args...)
				Expect(r.exit).To(Equal(1))
				Expect(r.stdout).To(BeEmpty())
				Expect(r.json(r.stderr)["error"]).To(HaveKeyWithValue("code", code))
				Expect(fake.Requests()).To(BeEmpty())
			},
			Entry("missing context", "context_not_found", "check", "demo", "--context", "missing"),
			Entry("invalid context", "invalid_context_name", "list", "--context", "../prod"),
			Entry("empty context", "invalid_mcp_arguments", "list", "--context="),
			Entry("empty config", "invalid_mcp_arguments", "list", "--config="),
			Entry(
				"conflicting selectors",
				"invalid_mcp_arguments",
				"--context=prod",
				"--config=f",
				"list",
			),
			Entry(
				"conflicting write",
				"invalid_mcp_arguments",
				"remove",
				"demo",
				"--context=prod",
				"--config=f",
			),
			Entry("format", "unsupported_option", "tools", "demo", "--format=json"),
			Entry("unknown short option", "unsupported_option", "call", "demo", "search", "-x"),
			Entry("multi-character short option", "unsupported_option", "call", "demo", "search", "-bad"),
			Entry("missing tool", "invalid_mcp_arguments", "call", "demo"),
			Entry("dry-run cannot modify config", "invalid_mcp_arguments", "remove", "demo", "--dry-run"),
			Entry("check and tools", "unsupported_option", "check", "demo", "--tools"),
			Entry("check with body", "unsupported_option", "check", "demo", "--body", "{}"),
			Entry("list with server", "invalid_mcp_arguments", "list", "demo"),
			Entry("check without server", "invalid_mcp_arguments", "check"),
			Entry("too many arguments", "invalid_mcp_arguments", "call", "demo", "search", "extra"),
			Entry(
				"duplicate option",
				"invalid_mcp_arguments",
				"call",
				"demo",
				"search",
				"--keyword",
				"a",
				"--keyword",
				"b",
			),
			Entry("missing value", "invalid_mcp_arguments", "call", "demo", "search", "--keyword"),
			Entry(
				"short help as option value",
				"invalid_mcp_arguments",
				"call",
				"demo",
				"search",
				"--keyword",
				"-h",
			),
			Entry("short help as config value", "invalid_mcp_arguments", "list", "--config", "-h"),
			Entry("bad timeout", "invalid_mcp_arguments", "check", "demo", "--timeout=-1s"),
			Entry("invalid jq", "command_error", "check", "demo", "--jq", ".["),
			Entry(
				"dry-run with help",
				"invalid_mcp_arguments",
				"call",
				"demo",
				"search",
				"--body",
				"{}",
				"--dry-run",
				"--help",
			),
			Entry(
				"dry-run with named options",
				"invalid_mcp_arguments",
				"call",
				"demo",
				"search",
				"--body",
				"{}",
				"--keyword",
				"x",
				"--dry-run",
			),
			Entry("dry-run without body", "invalid_mcp_arguments", "call", "demo", "search", "--dry-run"),
			Entry("unknown server", "mcp_server_not_found", "check", "nope"),
			Entry("invalid body", "invalid_mcp_arguments", "call", "demo", "search", "--body", "[1]"),
			Entry(
				"missing body file",
				"invalid_mcp_arguments",
				"call",
				"demo",
				"search",
				"--body",
				"@/nonexistent/args.json",
			),
		)

		It("rejects invalid credentials of the selected server before connecting", func() {
			writeConfig(
				server(
					"demo",
					fake.URL,
					`{"Authorization":"Bearer `+secret+`","X-Bkapi-Authorization":"{}"}`,
				),
			)
			r := run(failingReader{}, "check", "demo")
			Expect(r.exit).To(Equal(1))
			Expect(r.stderr).To(ContainSubstring("mcp_auth_conflict"))
			Expect(r.stderr).NotTo(ContainSubstring(secret))
			Expect(fake.Requests()).To(BeEmpty())
		})
	})

	Describe("check", func() {
		It("reports every stage", func() {
			r := run(failingReader{}, "check", "demo")
			Expect(r.exit).To(Equal(0), r.stderr)
			data := r.json(r.stdout)["data"].(map[string]any)
			Expect(data["checks"]).To(Equal(map[string]any{
				"config": "passed", "connection": "passed", "protocol": "passed", "tools": "passed",
			}))
			Expect(
				data["authentication"],
			).To(
				Equal(map[string]any{"source": "server_headers", "discovery_accepted": true}),
			)
			Expect(data["tool_count"]).To(BeEquivalentTo(2))
			Expect(data["complete"]).To(BeTrue())
			Expect(data["protocol_version"]).To(Equal("2025-11-25"))
			Expect(fake.Count("tools/call")).To(BeZero())
		})

		It("reports anonymous servers", func() {
			writeConfig(server("demo", fake.URL, ""))
			r := run(failingReader{}, "check", "demo")
			Expect(
				r.json(r.stdout)["data"].(map[string]any)["authentication"],
			).To(
				HaveKeyWithValue("source", "none"),
			)
		})

		It("keeps completed stages when authentication fails", func() {
			fake.reject = func(method string, w http.ResponseWriter) bool {
				if method != "tools/list" {
					return false
				}
				w.Header().Set("X-Bkapi-Error-Code", "1640001")
				w.WriteHeader(http.StatusUnauthorized)
				return true
			}
			r := run(failingReader{}, "check", "demo", "--jq", ".ok")
			Expect(r.exit).To(Equal(2))
			Expect(r.stderr).To(BeEmpty())
			envelope := r.json(r.stdout) // failed envelopes are not projected
			Expect(envelope["error"]).To(HaveKeyWithValue("code", "mcp_auth_required"))
			hint := envelope["error"].(map[string]any)["hint"]
			Expect(hint).To(ContainSubstring("context 'prod'"))
			Expect(hint).To(ContainSubstring(filepath.Join(config.ContextDir("prod"), "mcp.json")))
			Expect(hint).To(ContainSubstring("--context NAME"))
			Expect(hint).To(ContainSubstring("headers"))
			Expect(r.stdout).NotTo(ContainSubstring(secret))
			Expect(envelope["headers"]).To(HaveKeyWithValue("X-Bkapi-Error-Code", "1640001"))
			data := envelope["data"].(map[string]any)
			Expect(data["checks"]).To(Equal(map[string]any{
				"config": "passed", "connection": "passed", "protocol": "passed", "tools": "failed",
			}))
			Expect(data["complete"]).To(BeFalse())
			Expect(data["http_status"]).To(BeEquivalentTo(http.StatusUnauthorized))
		})

		It("separates protocol failures from connection failures", func() {
			fake.reject = func(method string, w http.ResponseWriter) bool {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("not json"))
				return method == "initialize"
			}
			r := run(failingReader{}, "check", "demo")
			Expect(r.exit).To(Equal(2))
			Expect(r.json(r.stdout)["data"].(map[string]any)["checks"]).To(Equal(map[string]any{
				"config": "passed", "connection": "passed", "protocol": "failed", "tools": "not_run",
			}))
		})

		It("separates connection failures", func() {
			fake.Close()
			r := run(failingReader{}, "check", "demo")
			Expect(r.exit).To(Equal(2))
			Expect(r.json(r.stdout)["data"].(map[string]any)["checks"]).To(Equal(map[string]any{
				"config": "passed", "connection": "failed", "protocol": "not_run", "tools": "not_run",
			}))
		})
	})

	Describe("tools", func() {
		It("lists complete tool definitions", func() {
			r := run(failingReader{}, "tools", "demo")
			Expect(r.exit).To(Equal(0))
			data := r.json(r.stdout)["data"].(map[string]any)
			Expect(data["tool_count"]).To(BeEquivalentTo(2))
			Expect(data["tools"].([]any)[0]).To(HaveKey("inputSchema"))
		})

		It("projects the final envelope with --jq", func() {
			r := run(failingReader{}, "tools", "demo", "--jq", ".data.tools[].name")
			Expect(r.exit).To(Equal(0))
			Expect(r.stdout).To(Equal("\"other\"\n\"search\"\n")) // SDK server order
		})
	})

	DescribeTable(
		"identifies the standalone configuration after remote auth rejection",
		func(status int, code string, args []string) {
			path := filepath.Join(GinkgoT().TempDir(), "standalone config.json")
			document := `{"mcpServers":{` + server("demo", fake.URL, "") + `}}`
			Expect(os.WriteFile(path, []byte(document), 0o600)).To(Succeed())
			fake.reject = func(method string, w http.ResponseWriter) bool {
				if method != "tools/list" {
					return false
				}
				w.WriteHeader(status)
				return true
			}

			r := run(failingReader{}, append(args, "--config", path)...)
			Expect(r.exit).To(Equal(2))
			Expect(r.stderr).To(BeEmpty())
			envelope := r.json(r.stdout)
			Expect(envelope["data"]).To(HaveKeyWithValue("config_file", path))
			failure := envelope["error"].(map[string]any)
			Expect(failure["code"]).To(Equal(code))
			Expect(failure["hint"]).To(ContainSubstring("bk-cli mcp list --config '" + path + "'"))
			Expect(failure["hint"]).NotTo(ContainSubstring("--context"))
			Expect(fake.Count("tools/call")).To(BeZero())
		},
		Entry("401 during tools", http.StatusUnauthorized, "mcp_auth_required", []string{"tools", "demo"}),
		Entry(
			"403 during a call",
			http.StatusForbidden,
			"mcp_permission_denied",
			[]string{"call", "demo", "search"},
		),
	)

	Describe("tool help", func() {
		It("shows usable help for a tool name that looks like an option", func() {
			fake = newTestServer(`[{"name":"--check","inputSchema":{"type":"object"}}]`)
			writeConfig(server("team's", fake.URL, ""))
			serverHelp := run(failingReader{}, "show", "team's")
			Expect(
				serverHelp.json(serverHelp.stdout)["data"],
			).To(
				HaveKeyWithValue("server", HaveKeyWithValue("name", "team's")),
			)

			r := run(failingReader{}, "call", "team's", "--help", "--", "--check")
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(r.stdout).To(ContainSubstring(`bk-cli mcp call 'team'"'"'s' [options] -- --check`))
			Expect(
				r.stdout,
			).To(
				ContainSubstring(`bk-cli mcp call 'team'"'"'s' --body '<arguments JSON>' -- --check`),
			)
			Expect(fake.Count("tools/call")).To(BeZero())

			call := run(failingReader{}, "call", "team's", "--body", "{}", "--", "--check")
			Expect(call.exit).To(Equal(0), call.stdout)
			Expect(call.json(call.stdout)["data"]).To(HaveKeyWithValue("tool", "--check"))
			Expect(fake.Count("tools/call")).To(Equal(1))
		})

		It("reads the schema without calling the tool or reading stdin", func() {
			r := run(failingReader{}, "call", "demo", "search", "--help", "--body", "-")
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(r.stdout).To(ContainSubstring("--keyword <string>"))
			Expect(r.stdout).To(ContainSubstring("(required)"))
			Expect(r.stdout).To(ContainSubstring("--enabled=<true|false>"))
			Expect(r.stdout).To(MatchRegexp(`body \(the name is reserved`))
			Expect(r.stdout).To(ContainSubstring(`select(.name == "search") | .inputSchema`))
			Expect(fake.Count("tools/list")).To(Equal(1))
			Expect(fake.Count("tools/call")).To(BeZero())
		})
	})

	Describe("tool calls", func() {
		DescribeTable("classifies partial stdout writes after a call as system errors",
			func(toolError bool, extra ...string) {
				fake.call = func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
					return &mcp.CallToolResult{
						Content: []mcp.Content{&mcp.TextContent{Text: "result"}},
						IsError: toolError,
					}, nil
				}
				cmd := newTestCmd()
				var stdout partialWriter
				var stderr bytes.Buffer
				cmd.SetOut(&stdout)
				cmd.SetErr(&stderr)
				cmd.SetArgs(append([]string{"call", "demo", "search", "--keyword", "x"}, extra...))
				err := cmd.Execute()
				Expect(fake.Count("tools/call")).To(Equal(1))
				Expect(stdout.writes).To(Equal(1))
				var cliErr *output.CLIError
				Expect(errors.As(err, &cliErr)).To(BeTrue(), "%v", err)
				Expect(cliErr.ExitCode).To(Equal(2))
				Expect(cliErr.Code).To(Equal("mcp_output_error"))
				Expect(stderr.String()).To(ContainSubstring("Verify the result"))
				Expect(stderr.String()).NotTo(ContainSubstring("unknown"))
				if toolError {
					Expect(stderr.String()).To(ContainSubstring("mcp_tool_error"))
				} else {
					Expect(stderr.String()).To(ContainSubstring("call completed"))
				}
			},
			Entry("ordinary result", false),
			Entry("projected result", false, "--jq", ".data.result"),
			Entry("remote failure", true),
		)

		It("keeps projection errors after a completed call", func() {
			r := run(failingReader{}, "call", "demo", "search", "--keyword", "x", "--jq", "error(1)")
			Expect(r.exit).To(Equal(2))
			Expect(r.json(r.stderr)["error"]).To(HaveKeyWithValue("code", "jq_execution_error"))
			Expect(r.json(r.stdout)["ok"]).To(BeTrue())
			Expect(fake.Count("tools/call")).To(Equal(1))
		})

		It("calls once with named options and preserves numbers", func() {
			r := run(
				failingReader{},
				"call",
				"demo",
				"search",
				"--keyword",
				"网关 $(x)",
				"--limit=123456789012345678901234567890",
				"--enabled=false",
				"--jq",
				".data.result.structuredContent.limit",
			)
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(r.stdout).To(Equal("123456789012345678901234567890\n"))
			Expect(fake.Count("tools/call")).To(Equal(1))
			arguments := fake.CallArguments()
			Expect(arguments).To(HaveKeyWithValue("keyword", "网关 $(x)"))
			Expect(arguments).To(HaveKeyWithValue("enabled", false))
		})

		It("accepts explicit dash-prefixed values with equals", func() {
			r := run(failingReader{}, "call", "demo", "search", "--keyword=-h")
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(fake.CallArguments()).To(HaveKeyWithValue("keyword", "-h"))
			Expect(fake.Count("tools/call")).To(Equal(1))
		})

		It("reads --body from stdin once and does not merge named options", func() {
			stdin := strings.NewReader(`{"keyword":"from-stdin","body":"reserved names work"}`)
			r := run(stdin, "call", "demo", "search", "--body", "-", "--limit", "5")
			Expect(r.exit).To(Equal(0), r.stderr)
			data := r.json(r.stdout)["data"].(map[string]any)
			Expect(data).To(HaveKeyWithValue("server", "demo"))
			Expect(data).To(HaveKeyWithValue("tool", "search"))
			structured := data["result"].(map[string]any)["structuredContent"]
			Expect(
				structured,
			).To(
				Equal(map[string]any{"keyword": "from-stdin", "body": "reserved names work"}),
			)
		})

		DescribeTable("rejects invalid arguments after discovery without calling",
			func(args ...string) {
				r := run(failingReader{}, append([]string{"call", "demo", "search"}, args...)...)
				Expect(r.exit).To(Equal(1))
				Expect(r.stdout).To(BeEmpty())
				Expect(r.json(r.stderr)["error"]).To(HaveKeyWithValue("code", "invalid_mcp_arguments"))
				Expect(fake.Count("tools/list")).To(Equal(1))
				Expect(fake.Count("tools/call")).To(BeZero())
			},
			Entry("named options", "--limit", "1"),
			Entry("--body", "--body", `{"limit":1}`),
		)

		It("requires keys even when properties is omitted and accepts them through --body", func() {
			tool := newTestServer(`[{"name":"lookup","inputSchema":{"type":"object","required":["key"]}}]`)
			writeConfig(server("demo", tool.URL, ""))
			help := run(failingReader{}, "call", "demo", "lookup", "--help")
			Expect(help.stdout).To(ContainSubstring("key (required,"))
			Expect(help.stdout).NotTo(ContainSubstring("--key "))

			r := run(failingReader{}, "call", "demo", "lookup", "--body", "{}")
			Expect(r.exit).To(Equal(1))
			Expect(r.json(r.stderr)["error"]).To(HaveKeyWithValue("code", "invalid_mcp_arguments"))
			Expect(tool.Count("tools/call")).To(BeZero())

			r = run(failingReader{}, "call", "demo", "lookup", "--body", `{"key":"value"}`)
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(tool.CallArguments()).To(HaveKeyWithValue("key", "value"))
		})

		It("rejects a missing tool without calling", func() {
			r := run(failingReader{}, "call", "demo", "missing", "--body", "{}")
			Expect(r.exit).To(Equal(1))
			Expect(r.json(r.stderr)["error"]).To(HaveKeyWithValue("code", "mcp_tool_not_found"))
			Expect(r.stderr).To(ContainSubstring("context 'prod'"))
			Expect(r.stderr).To(ContainSubstring("tools demo --context prod"))
			Expect(fake.Count("tools/call")).To(BeZero())
		})

		It("keeps the result of a tool error", func() {
			fake.call = func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return &mcp.CallToolResult{
					Content: []mcp.Content{&mcp.TextContent{Text: "quota exceeded"}},
					IsError: true,
				}, nil
			}
			r := run(failingReader{}, "call", "demo", "search", "--keyword", "x")
			Expect(r.exit).To(Equal(2))
			Expect(r.stderr).To(BeEmpty())
			envelope := r.json(r.stdout)
			Expect(envelope["error"]).To(HaveKeyWithValue("code", "mcp_tool_error"))
			Expect(envelope["data"].(map[string]any)["result"]).To(HaveKeyWithValue("isError", true))
			Expect(envelope["data"]).NotTo(HaveKey("execution_state"))
		})

		It("reports an unknown execution state when the response is lost", func() {
			release := make(chan struct{})
			DeferCleanup(func() { close(release) }) // runs before the server closes
			fake.call = func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				select {
				case <-ctx.Done():
				case <-release:
				}
				return nil, ctx.Err()
			}
			r := run(failingReader{}, "call", "demo", "search", "--keyword", "x", "--timeout", "300ms")
			Expect(r.exit).To(Equal(2))
			envelope := r.json(r.stdout)
			Expect(envelope["error"]).To(HaveKeyWithValue("code", "mcp_timeout"))
			Expect(envelope["error"].(map[string]any)["hint"]).To(ContainSubstring("may have executed"))
			Expect(envelope["data"]).To(HaveKeyWithValue("execution_state", "unknown"))
			Expect(fake.Count("tools/call")).To(Equal(1))
		})
	})

	Describe("add and remove", func() {
		BeforeEach(setupContext)

		It("adds a usable server and masks its headers", func() {
			r := run(failingReader{}, "add", "demo", fake.URL, "--header", "Authorization: Bearer "+secret)
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(r.stdout).NotTo(ContainSubstring(secret))
			server := r.json(r.stdout)["data"].(map[string]any)["server"]
			Expect(server).To(HaveKeyWithValue("headers", map[string]any{"Authorization": "***"}))
			Expect(fake.Requests()).To(BeEmpty())

			r = run(failingReader{}, "check", "demo")
			Expect(r.exit).To(Equal(0), r.stderr)
			r = run(failingReader{}, "remove", "demo")
			Expect(r.exit).To(Equal(0), r.stderr)
			r = run(failingReader{}, "list", "--jq", ".data.server_count")
			Expect(r.stdout).To(Equal("0\n"))
		})

		It("does not echo header values in errors", func() {
			r := run(failingReader{}, "add", "demo", fake.URL, "--header", secret)
			Expect(r.exit).To(Equal(1))
			Expect(r.json(r.stderr)["error"]).To(HaveKeyWithValue("code", "invalid_mcp_arguments"))
			Expect(r.stderr).NotTo(ContainSubstring(secret))
		})

		DescribeTable(
			"rejects invalid usage without writing",
			func(code string, args ...string) {
				r := run(failingReader{}, args...)
				Expect(r.exit).To(Equal(1))
				Expect(r.json(r.stderr)["error"]).To(HaveKeyWithValue("code", code))
				Expect(filepath.Join(config.ContextDir("prod"), "mcp.json")).NotTo(BeAnExistingFile())
			},
			Entry("missing url", "invalid_mcp_arguments", "add", "demo"),
			Entry("extra argument", "invalid_mcp_arguments", "remove", "demo", "extra"),
			Entry(
				"execution option",
				"unsupported_option",
				"add",
				"demo",
				"https://d.example/mcp",
				"--check",
			),
			Entry("duplicate header", "invalid_mcp_arguments",
				"add", "demo", "https://d.example/mcp", "--header", "A: 1", "--header", "a: 2"),
		)

		It("prints help without writing", func() {
			r := run(failingReader{}, "add", "demo", "https://d.example/mcp", "--help")
			Expect(r.exit).To(Equal(0))
			Expect(r.stdout).To(ContainSubstring("mcp add <name> <url>"))
			Expect(filepath.Join(config.ContextDir("prod"), "mcp.json")).NotTo(BeAnExistingFile())
		})

		It("rejects --header outside add", func() {
			writeConfig(server("demo", fake.URL, ""))
			r := run(failingReader{}, "check", "demo", "--header", "X-Extra: 1")
			Expect(r.exit).To(Equal(1))
			Expect(r.json(r.stderr)["error"]).To(HaveKeyWithValue("code", "unsupported_option"))
			Expect(fake.Requests()).To(BeEmpty())
		})
	})

	Describe("--dry-run", func() {
		It("previews offline with masked headers", func() {
			r := run(
				strings.NewReader(`{"keyword":"x","n":123456789012345678901234567890}`),
				"call",
				"demo",
				"search",
				"--body",
				"-",
				"--dry-run",
			)
			Expect(r.exit).To(Equal(0), r.stderr)
			Expect(fake.Requests()).To(BeEmpty())
			Expect(r.stdout).NotTo(ContainSubstring(secret))
			Expect(r.stdout).To(ContainSubstring("123456789012345678901234567890"))
			envelope := r.json(r.stdout)
			Expect(envelope["dry_run"]).To(BeTrue())
			request := envelope["request"].(map[string]any)
			Expect(request["url"]).To(Equal(fake.URL))
			Expect(request["headers"]).To(Equal(map[string]any{"Authorization": "***"}))
			Expect(request["body"]).To(HaveKeyWithValue("name", "search"))
			Expect(envelope["data"]).To(HaveKeyWithValue("verified_remote", false))
			Expect(
				envelope["data"],
			).To(
				HaveKeyWithValue("unverified", ContainElement("authentication validity")),
			)
		})
	})

	Describe("--verbose", func() {
		It("writes masked diagnostics to stderr", func() {
			r := run(failingReader{}, "check", "demo", "-v")
			Expect(r.exit).To(Equal(0))
			Expect(r.stderr).To(ContainSubstring(`headers={"Authorization":"***"}`))
			Expect(r.stderr).To(ContainSubstring("POST tools/list -> 200"))
			Expect(r.stderr + r.stdout).NotTo(ContainSubstring(secret))
		})
	})
})
