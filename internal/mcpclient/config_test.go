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

package mcpclient_test

import (
	"encoding/json"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

const secret = "s3cr3t-value"

func writeConfig(content string) string {
	path := filepath.Join(GinkgoT().TempDir(), "mcp.json")
	Expect(os.WriteFile(path, []byte(content), 0o600)).To(Succeed())
	return path
}

func expectError(err error, code string) *mcpclient.Error {
	Expect(err).To(HaveOccurred())
	failure, ok := err.(*mcpclient.Error)
	Expect(ok).To(BeTrue())
	Expect(failure.Code).To(Equal(code))
	Expect(failure.Error()).NotTo(ContainSubstring(secret))
	return failure
}

var _ = Describe("Configuration", func() {
	Describe("file selection", func() {
		It("never defaults an empty path to a global mcp.json", func() {
			dir := GinkgoT().TempDir()
			GinkgoT().Setenv("BK_CLI_CONFIG_DIR", dir)
			Expect(
				os.WriteFile(filepath.Join(dir, "mcp.json"), []byte(`{"mcpServers":{}}`), 0o600),
			).To(
				Succeed(),
			)
			_, err := mcpclient.LoadConfig("")
			expectError(err, mcpclient.CodeInvalidConfig)
		})

		It("uses only the explicit file, resolved against the working directory", func() {
			dir := GinkgoT().TempDir()
			GinkgoT().Setenv("BK_CLI_CONFIG_DIR", dir)
			Expect(
				os.WriteFile(
					filepath.Join(dir, "mcp.json"),
					[]byte(`{"mcpServers":{"default":{"type":"http","url":"https://a.example"}}}`),
					0o600,
				),
			).To(
				Succeed(),
			)
			project, err := filepath.EvalSymlinks(GinkgoT().TempDir())
			Expect(err).NotTo(HaveOccurred())
			Expect(
				os.WriteFile(
					filepath.Join(project, ".mcp.json"),
					[]byte(`{"mcpServers":{"project":{"type":"http","url":"https://b.example"}}}`),
					0o600,
				),
			).To(
				Succeed(),
			)
			GinkgoT().Chdir(project)
			cfg, err := mcpclient.LoadConfig("./.mcp.json")
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.File).To(Equal(filepath.Join(project, ".mcp.json")))
			Expect(cfg.Servers).To(HaveLen(1))
			Expect(cfg.Servers[0].Name).To(Equal("project"))
		})

		It("does not fall back when the selected file is missing", func() {
			dir := GinkgoT().TempDir()
			GinkgoT().Setenv("BK_CLI_CONFIG_DIR", dir)
			Expect(
				os.WriteFile(filepath.Join(dir, "mcp.json"), []byte(`{"mcpServers":{}}`), 0o600),
			).To(
				Succeed(),
			)
			_, err := mcpclient.LoadConfig(filepath.Join(dir, "missing.json"))
			expectError(err, mcpclient.CodeConfigNotFound)
		})
	})

	Describe("structure", func() {
		It("loads servers sorted by name with literal header values", func() {
			cfg, err := mcpclient.LoadConfig(writeConfig(`{"mcpServers":{
				"zeta":{"type":"http","url":"https://z.example/mcp/?a=1","headers":{"X-Key":"${NOT_EXPANDED}"}},
				"alpha":{"type":"http","url":"http://127.0.0.1:8080/mcp"}}}`))
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Servers[0].Name).To(Equal("alpha"))
			Expect(cfg.Servers[0].HasHeaders()).To(BeFalse())
			zeta, err := cfg.Server("zeta")
			Expect(err).NotTo(HaveOccurred())
			Expect(zeta.URL).To(Equal("https://z.example/mcp/?a=1"))
			Expect(zeta.MaskedHeaders()).To(Equal(map[string]string{"X-Key": "***"}))
			headers, err := zeta.RequestHeaders()
			Expect(err).NotTo(HaveOccurred())
			Expect(headers.Get("X-Key")).To(Equal("${NOT_EXPANDED}"))
		})

		It("matches server names exactly", func() {
			cfg, err := mcpclient.LoadConfig(
				writeConfig(`{"mcpServers":{"Demo.v1_x-y":{"type":"http","url":"https://a.example"}}}`),
			)
			Expect(err).NotTo(HaveOccurred())
			_, err = cfg.Server("Demo.v1_x-y")
			Expect(err).NotTo(HaveOccurred())
			_, err = cfg.Server("demo.v1_x-y")
			expectError(err, mcpclient.CodeServerNotFound)
		})

		It("rejects truncated JSON without echoing credentials", func() {
			_, err := mcpclient.LoadConfig(
				writeConfig(`{"mcpServers":{"a":{"headers":{"X":"` + secret + `"}`),
			)
			failure := expectError(err, mcpclient.CodeInvalidConfig)
			// Decoder.Token reports EOF on Go 1.25 and a syntax error on Go 1.27.
			Expect(
				failure.Message,
			).To(
				Or(
					ContainSubstring("incomplete JSON"),
					ContainSubstring("invalid JSON at byte offset"),
				),
			)
		})

		DescribeTable(
			"rejects unusable files without echoing their content",
			func(content, fragment string) {
				_, err := mcpclient.LoadConfig(writeConfig(content))
				failure := expectError(err, mcpclient.CodeInvalidConfig)
				Expect(failure.Message).To(ContainSubstring(fragment))
			},
			Entry("invalid JSON", `{"mcpServers": `+secret+`}`, "invalid JSON"),
			Entry(
				"duplicate keys",
				`{"mcpServers":{"a":{"type":"http","url":"https://a.example"},"a":{}}}`,
				"duplicate JSON key",
			),
			Entry("unsupported format", `{"servers":{}}`, `"servers" format is not supported`),
			Entry("missing mcpServers", `{}`, `missing top-level "mcpServers"`),
			Entry("unknown top-level field", `{"mcpServers":{},"inputs":[]}`, `unsupported field "inputs"`),
		)

		DescribeTable(
			"reports an invalid entry only when it is selected, without echoing values",
			func(name, content, fragment string) {
				cfg, err := mcpclient.LoadConfig(writeConfig(content))
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.Servers).To(BeEmpty())
				Expect(cfg.Unsupported).To(HaveLen(1))
				Expect(cfg.Unsupported[0].Reason).NotTo(ContainSubstring(secret))
				_, err = cfg.Server(name)
				failure := expectError(err, mcpclient.CodeInvalidConfig)
				Expect(failure.Message).To(ContainSubstring(fragment))
			},
			Entry(
				"unknown server field", "a",
				`{"mcpServers":{"a":{"type":"http","url":"https://a.example","command":"x"}}}`,
				`unsupported field "command"`,
			),
			Entry(
				"missing type",
				"a",
				`{"mcpServers":{"a":{"url":"https://a.example"}}}`,
				`"type" must be`,
			),
			Entry(
				"stdio type", "a",
				`{"mcpServers":{"a":{"type":"stdio","url":"https://a.example"}}}`,
				`unsupported type "stdio"`,
			),
			Entry(
				"URL without a hostname", "a",
				`{"mcpServers":{"a":{"type":"http","url":"http://:8080/mcp"}}}`,
				"absolute http or https URL",
			),
			Entry(
				"relative URL", "a",
				`{"mcpServers":{"a":{"type":"http","url":"/mcp"}}}`,
				"absolute http or https URL",
			),
			Entry(
				"other scheme", "a",
				`{"mcpServers":{"a":{"type":"http","url":"ftp://a.example"}}}`,
				"absolute http or https URL",
			),
			Entry(
				"userinfo", "a",
				`{"mcpServers":{"a":{"type":"http","url":"https://u:`+secret+`@a.example"}}}`,
				"user information",
			),
			Entry(
				"fragment", "a",
				`{"mcpServers":{"a":{"type":"http","url":"https://a.example/#x"}}}`,
				"fragment",
			),
			Entry(
				"empty name", "",
				`{"mcpServers":{"":{"type":"http","url":"https://a.example"}}}`,
				"must not be empty",
			),
			Entry(
				"dash name", "-a",
				`{"mcpServers":{"-a":{"type":"http","url":"https://a.example"}}}`,
				"must not start with '-'",
			),
			Entry(
				"space in name", "a b",
				`{"mcpServers":{"a b":{"type":"http","url":"https://a.example"}}}`,
				"whitespace",
			),
			Entry(
				"non-string header", "a",
				`{"mcpServers":{"a":{"type":"http","url":"https://a.example","headers":{"X":1}}}}`,
				"string value",
			),
			Entry(
				"case-variant headers",
				"a",
				`{"mcpServers":{"a":{"type":"http","url":"https://a.example","headers":{"X-Key":"`+secret+`","x-key":"`+secret+`"}}}}`,
				"differ only in case",
			),
			Entry(
				"protocol header",
				"a",
				`{"mcpServers":{"a":{"type":"http","url":"https://a.example","headers":{"Mcp-Session-Id":"`+secret+`"}}}}`,
				"managed by the MCP transport",
			),
			Entry(
				"HTTP stack header",
				"a",
				`{"mcpServers":{"a":{"type":"http","url":"https://a.example","headers":{"content-type":"x"}}}}`,
				"managed by the MCP transport",
			),
			Entry(
				"control characters",
				"a",
				`{"mcpServers":{"a":{"type":"http","url":"https://a.example","headers":{"X":"`+secret+`\n"}}}}`,
				"control characters",
			),
			Entry(
				"stdio server",
				"a",
				`{"mcpServers":{"a":{"command":"npx","args":["x"],"env":{"T":"`+secret+`"}}}}`,
				"stdio servers are not supported",
			),
		)

		It("skips unsupported entries without blocking the others", func() {
			cfg, err := mcpclient.LoadConfig(writeConfig(`{"mcpServers":{
				"good":{"type":"http","url":"https://a.example"},
				"alias":{"type":"streamable-http","url":"https://b.example"},
				"local":{"command":"npx"},
				"legacy":{"type":"sse","url":"https://a.example"}}}`))
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Servers).To(HaveLen(2))
			Expect(cfg.Servers[0].Name).To(Equal("alias"))
			Expect(cfg.Unsupported).To(HaveLen(2))
			Expect(cfg.Unsupported[0].Name).To(Equal("legacy"))
			Expect(cfg.Unsupported[1].Name).To(Equal("local"))
		})

		It("validates authentication only for the selected server", func() {
			cfg, err := mcpclient.LoadConfig(writeConfig(`{"mcpServers":{
				"good":{"type":"http","url":"https://a.example","headers":{"Authorization":"Bearer t"}},
				"bad":{"type":"http","url":"https://a.example","headers":{"Authorization":"Bearer "}}}}`))
			Expect(err).NotTo(HaveOccurred())
			good, _ := cfg.Server("good")
			_, err = good.RequestHeaders()
			Expect(err).NotTo(HaveOccurred())
			bad, _ := cfg.Server("bad")
			_, err = bad.RequestHeaders()
			expectError(err, mcpclient.CodeInvalidConfig)
		})
	})

	Describe("authentication headers", func() {
		headersFor := func(headers map[string]string) error {
			encoded, err := json.Marshal(map[string]any{
				"mcpServers": map[string]any{
					"a": map[string]any{
						"type":    "http",
						"url":     "https://a.example",
						"headers": headers,
					},
				},
			})
			Expect(err).NotTo(HaveOccurred())
			cfg, err := mcpclient.LoadConfig(writeConfig(string(encoded)))
			Expect(err).NotTo(HaveOccurred())
			server, _ := cfg.Server("a")
			_, err = server.RequestHeaders()
			return err
		}

		DescribeTable(
			"accepts the supported forms",
			func(headers map[string]string) {
				Expect(headersFor(headers)).To(Succeed())
			},
			Entry("personal Bearer token", map[string]string{"Authorization": "Bearer " + secret}),
			Entry("other Authorization scheme", map[string]string{"authorization": "Basic " + secret}),
			Entry(
				"app + ticket",
				map[string]string{
					"X-Bkapi-Authorization": `{"bk_app_code":"a","bk_app_secret":"` + secret + `","bk_ticket":"t"}`,
				},
			),
			Entry(
				"app + token",
				map[string]string{
					"x-bkapi-authorization": `{"bk_app_code":"a","bk_app_secret":"` + secret + `","bk_token":"t"}`,
				},
			),
			Entry(
				"access token",
				map[string]string{"X-Bkapi-Authorization": `{"access_token":"` + secret + `"}`},
			),
			Entry("custom API key", map[string]string{"X-API-Key": secret}),
			Entry("anonymous", map[string]string{}),
		)

		It("rejects two authentication headers", func() {
			err := headersFor(map[string]string{
				"authorization":         "Bearer " + secret,
				"X-BKAPI-AUTHORIZATION": `{"access_token":"` + secret + `"}`,
			})
			expectError(err, mcpclient.CodeAuthConflict)
		})

		DescribeTable(
			"rejects invalid credentials without echoing them",
			func(headers map[string]string) {
				expectError(headersFor(headers), mcpclient.CodeInvalidConfig)
			},
			Entry("empty Authorization", map[string]string{"Authorization": " "}),
			Entry("empty Bearer", map[string]string{"Authorization": "Bearer"}),
			Entry("Bearer with spaces", map[string]string{"Authorization": "Bearer a " + secret}),
			Entry("non-JSON BlueKing auth", map[string]string{"X-Bkapi-Authorization": secret}),
			Entry("JSON array", map[string]string{"X-Bkapi-Authorization": `["` + secret + `"]`}),
			Entry("empty field", map[string]string{"X-Bkapi-Authorization": `{"access_token":""}`}),
			Entry("non-string field", map[string]string{"X-Bkapi-Authorization": `{"access_token":1}`}),
			Entry(
				"mixed access token",
				map[string]string{
					"X-Bkapi-Authorization": `{"access_token":"` + secret + `","bk_app_code":"a"}`,
				},
			),
			Entry(
				"missing secret",
				map[string]string{
					"X-Bkapi-Authorization": `{"bk_app_code":"a","bk_ticket":"` + secret + `"}`,
				},
			),
			Entry(
				"ticket and token",
				map[string]string{
					"X-Bkapi-Authorization": `{"bk_app_code":"a","bk_app_secret":"b","bk_ticket":"` + secret + `","bk_token":"t"}`,
				},
			),
			Entry(
				"unknown field",
				map[string]string{
					"X-Bkapi-Authorization": `{"bk_app_code":"a","bk_app_secret":"b","bk_token":"` + secret + `","extra":"x"}`,
				},
			),
			Entry(
				"duplicate field",
				map[string]string{
					"X-Bkapi-Authorization": `{"access_token":"` + secret + `","access_token":"x"}`,
				},
			),
		)
	})
})
