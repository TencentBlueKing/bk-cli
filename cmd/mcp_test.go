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

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/output"
)

var _ = Describe("mcp root wiring", func() {
	var requests atomic.Int32
	var path string

	BeforeEach(func() {
		sdk := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		sdk.AddTool(
			&mcp.Tool{Name: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)},
			func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "ok"}}}, nil
			},
		)
		sdk.AddTool(
			&mcp.Tool{
				Name: "search",
				InputSchema: json.RawMessage(
					`{"type":"object","properties":{"limit":{"type":"integer"},"stage":{"type":"string"},"tenant":{"type":"string"}}}`,
				),
			},
			func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return &mcp.CallToolResult{
					Content:           []mcp.Content{},
					StructuredContent: req.Params.Arguments,
				}, nil
			},
		)
		handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return sdk }, nil)
		requests.Store(0)
		fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			handler.ServeHTTP(w, r)
		}))
		DeferCleanup(fake.Close)
		dir := GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", dir)
		config := fmt.Sprintf(
			`{"mcpServers":{"demo":{"type":"http","url":%[1]q},"search":{"type":"http","url":%[1]q}}}`,
			fake.URL,
		)
		prod := filepath.Join(dir, "contexts", "prod")
		Expect(os.MkdirAll(prod, 0o700)).To(Succeed())
		path = filepath.Join(prod, "mcp.json")
		Expect(os.WriteFile(path, []byte(config), 0o600)).To(Succeed())
		// The active context points at a context that does not exist.
		Expect(os.WriteFile(filepath.Join(dir, "current"), []byte("missing-context"), 0o600)).To(Succeed())
		rootContext, rootDryRun, rootVerbose, rootInsecure = "", false, false, false
	})

	execute := func(args ...string) (string, string, error) {
		root := newRootCmd()
		var stdout, stderr bytes.Buffer
		root.SetOut(&stdout)
		root.SetErr(&stderr)
		err := executeRoot(root, args)
		return stdout.String(), stderr.String(), err
	}

	It("registers mcp as a root command", func() {
		stdout, _, err := execute("--help")
		Expect(err).NotTo(HaveOccurred())
		Expect(stdout).To(MatchRegexp(`mcp\s+\[root\] Search the API Gateway catalog`))
	})

	It("keeps the search server and tool distinct from catalog pagination", func() {
		stdout, stderr, err := execute(
			"--context",
			"prod",
			"mcp",
			"call",
			"search",
			"search",
			"--limit",
			"10",
			"--stage",
			"dev",
			"--tenant",
			"test",
			"--jq",
			".data.result.structuredContent",
		)
		Expect(err).NotTo(HaveOccurred(), stderr)
		Expect(stdout).To(MatchJSON(`{"limit":10,"stage":"dev","tenant":"test"}`))
	})

	It("shows remote IDs and local names in the same help without I/O", func() {
		for _, args := range [][]string{{"mcp"}, {"mcp", "-h"}} {
			stdout, _, err := execute(args...)
			Expect(err).NotTo(HaveOccurred())
			Expect(stdout).To(ContainSubstring("mcp get --id 42"))
			Expect(stdout).To(ContainSubstring("mcp show demo"))
		}
		stdout, _, err := execute("mcp", "call", "--help")
		Expect(err).NotTo(HaveOccurred())
		Expect(stdout).To(ContainSubstring("mcp call demo search --help"))
		Expect(requests.Load()).To(BeZero())
	})

	It("bypasses a broken active context with --config", func() {
		// Control: context-based commands fail in this configuration.
		_, _, err := execute("api", "demo", "GET", "/x", "--dry-run")
		Expect(err).To(HaveOccurred())

		stdout, stderr, err := execute("mcp", "check", "demo", "--config", path)
		Expect(err).NotTo(HaveOccurred(), stderr)
		Expect(stdout).To(ContainSubstring(`"tools": "passed"`))
	})

	It("accepts global flags placed before mcp", func() {
		_, stderr, err := execute("-v", "--context", "prod", "mcp", "check", "demo")
		Expect(err).NotTo(HaveOccurred())
		Expect(stderr).To(ContainSubstring("mcp: server=demo"))
	})

	It("rejects repeated selectors before changing either configuration", func() {
		before, err := os.ReadFile(path)
		Expect(err).NotTo(HaveOccurred())
		for _, args := range [][]string{
			{"--context", "missing", "mcp", "remove", "demo", "--context=prod"},
			{"mcp", "remove", "demo", "--config=missing", "--config", path},
		} {
			stdout, stderr, err := execute(args...)
			Expect(err).To(HaveOccurred())
			Expect(stdout).To(BeEmpty())
			Expect(stderr).To(ContainSubstring("invalid_mcp_arguments"))
			Expect(os.ReadFile(path)).To(Equal(before))
		}
	})

	It("rejects a root --context combined with --config", func() {
		_, stderr, err := execute("--context", "prod", "mcp", "check", "demo", "--config", path)
		var cliErr *output.CLIError
		Expect(errors.As(err, &cliErr)).To(BeTrue())
		Expect(cliErr.ExitCode).To(Equal(1))
		Expect(stderr).To(ContainSubstring("invalid_mcp_arguments"))
		Expect(requests.Load()).To(BeZero())
	})
})
