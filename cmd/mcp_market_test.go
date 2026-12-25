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
	"io"
	"net/http"
	"net/http/httptest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
)

var _ = Describe("mcp search", func() {
	BeforeEach(func() {
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
	})

	It("shows help for the group and rejects unknown subcommands", func() {
		root := newRootCmd()
		var stdout bytes.Buffer
		root.SetOut(&stdout)
		Expect(executeRoot(root, []string{"mcp"})).To(Succeed())
		Expect(stdout.String()).To(ContainSubstring("search"))
		stdout.Reset()
		Expect(
			executeRoot(root, []string{"mcp", "demo"}),
		).To(
			MatchError(ContainSubstring(`unknown command "demo"`)),
		)
		Expect(stdout.String()).To(BeEmpty())
	})

	It("lists remote servers without filters and supports results without install guidance", func() {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer GinkgoRecover()
			Expect(r.Method).To(Equal(http.MethodGet))
			Expect(r.URL.RequestURI()).To(Equal("/bk-apigateway/prod/api/v2/open/mcp-servers/"))
			Expect(r.Header.Get("X-Bkapi-Authorization")).To(MatchJSON(`{"access_token":"token-123"}`))
			_, _ = io.WriteString(w, `{"data":{"count":1,"results":[{"name":"bk-job"}]}}`)
		}))
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		root := newRootCmd()
		var stdout bytes.Buffer
		root.SetOut(&stdout)
		Expect(executeRoot(root, []string{"mcp", "search", "--jq", ".data.data.results[].name"})).To(Succeed())
		Expect(stdout.String()).To(Equal("\"bk-job\"\n"))
	})

	DescribeTable("previews the explicit official server filter as a boolean", func(args []string, want bool) {
		Expect(testutil.SetupTestContext("https://example.com")).To(Succeed())
		env, err := runMarketCommand(newMCPSearchCmd(testutil.BuildDeps(true)), args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Request.Params).To(Equal(map[string]any{"is_official": want}))
	},
		Entry("official", []string{"--is_official", "true"}, true),
		Entry("non-official", []string{"--is_official=false"}, false),
	)

	It("previews only explicit filters on the selected stage without sending a request", func() {
		Expect(testutil.SetupTestContext("https://example.com")).To(Succeed())
		env, err := runMarketCommand(
			newMCPCmd(testutil.BuildDeps(true)),
			"search",
			"--keyword=",
			"--category",
			"official",
			"--limit",
			"2",
			"--offset",
			"0",
			"--stage",
			"test",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.DryRun).To(BeTrue())
		Expect(env.Request.URL).To(Equal("https://example.com/bk-apigateway/test/api/v2/open/mcp-servers/"))
		Expect(env.Request.Params).To(Equal(map[string]any{
			"keyword": "", "category": "official", "limit": float64(2), "offset": float64(0),
		}))
		Expect(env.Request.Headers).To(HaveKeyWithValue("X-Bkapi-Authorization", "{...redacted...}"))
	})

	DescribeTable("rejects unsupported input before resolving credentials", func(args []string, want string) {
		_, err := runMarketCommand(newMCPCmd(testutil.BuildDeps(false)), append([]string{"search"}, args...)...)
		Expect(err).To(MatchError(ContainSubstring(want)))
	},
		Entry("missing official filter value", []string{"--is_official"}, "needs an argument"),
		Entry("invalid official filter", []string{"--is_official=invalid"}, "invalid argument"),
		Entry("nonpositive limit", []string{"--limit", "0"}, "limit must be greater than 0"),
		Entry("negative offset", []string{"--offset", "-1"}, "offset must be greater than or equal to 0"),
		Entry("positional keyword", []string{"cmdb"}, "cmdb"),
		Entry("request body", []string{"--body", "{}"}, "unknown flag"),
		Entry("Skill filter", []string{"--tag", "monitor"}, "unknown flag"),
	)
})

var _ = Describe("mcp get", func() {
	BeforeEach(func() {
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
	})

	It("fetches one remote server by decimal ID and projects its tools", func() {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer GinkgoRecover()
			Expect(r.Method).To(Equal(http.MethodGet))
			Expect(r.URL.RequestURI()).To(Equal("/bk-apigateway/testing/api/v2/open/mcp-servers/42/"))
			Expect(r.Header.Get("X-Example")).To(Equal("detail"))
			_, _ = io.WriteString(w, `{"data":{"id":42,"tools":[{"tool_name":"list_hosts"}]}}`)
		}))
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		root := newRootCmd()
		var stdout bytes.Buffer
		root.SetOut(&stdout)
		args := []string{
			"mcp", "get", "--id", "042", "--stage", "testing", "--header", "X-Example:detail",
			"--jq", ".data.data.tools[].tool_name",
		}
		Expect(executeRoot(root, args)).To(Succeed())
		Expect(stdout.String()).To(Equal("\"list_hosts\"\n"))
	})

	DescribeTable("rejects invalid input before resolving credentials", func(args []string, want string) {
		_, err := runMarketCommand(newMCPCmd(testutil.BuildDeps(false)), append([]string{"get"}, args...)...)
		Expect(err).To(MatchError(ContainSubstring(want)))
	},
		Entry("missing ID", []string{}, "--id"),
		Entry("zero", []string{"--id", "0"}, "--id"),
		Entry("negative", []string{"--id", "-1"}, "--id"),
		Entry("path segment", []string{"--id", "42/permissions"}, "--id"),
		Entry("positional ID", []string{"42"}, "unknown command"),
		Entry("search filter", []string{"--id", "42", "--keyword", "cmdb"}, "unknown flag"),
		Entry("request body", []string{"--id", "42", "--body", "{}"}, "unknown flag"),
	)
})
