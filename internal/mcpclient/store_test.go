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
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

var _ = Describe("Configuration writes", func() {
	const existing = `{"mcpServers":{"other":{"type":"http","url":"https://o.example/mcp",
		"headers":{"X-Api-Key":"keep-me"}}}}`

	// unchanged asserts that a failed write left the file exactly as it was.
	unchanged := func(path, before string) {
		after, err := os.ReadFile(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(after)).To(Equal(before))
	}

	Describe("AddServer", func() {
		It("creates a missing file with owner-only permissions", func() {
			dir := filepath.Join(GinkgoT().TempDir(), "nested")
			GinkgoT().Setenv("BK_CLI_CONFIG_DIR", dir)
			headers := map[string]string{"Authorization": "Bearer " + secret, "X-Literal": "${HOME}"}
			server, path, err := mcpclient.AddServer("", "demo", "https://d.example/mcp", headers)
			Expect(err).NotTo(HaveOccurred())
			Expect(path).To(Equal(filepath.Join(dir, "mcp.json")))
			Expect(server.MaskedHeaders()).To(HaveKeyWithValue("Authorization", "***"))

			info, err := os.Stat(path)
			Expect(err).NotTo(HaveOccurred())
			Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o600)))
			cfg, err := mcpclient.LoadConfig("")
			Expect(err).NotTo(HaveOccurred())
			loaded, err := cfg.Server("demo")
			Expect(err).NotTo(HaveOccurred())
			sent, err := loaded.RequestHeaders()
			Expect(err).NotTo(HaveOccurred())
			Expect(sent.Get("Authorization")).To(Equal("Bearer " + secret))
			Expect(sent.Get("X-Literal")).To(Equal("${HOME}"))
		})

		It("keeps the other servers of an existing file", func() {
			path := writeConfig(existing)
			_, _, err := mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			Expect(err).NotTo(HaveOccurred())
			cfg, err := mcpclient.LoadConfig(path)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Servers).To(HaveLen(2))
			other, err := cfg.Server("other")
			Expect(err).NotTo(HaveOccurred())
			sent, err := other.RequestHeaders()
			Expect(err).NotTo(HaveOccurred())
			Expect(sent.Get("X-Api-Key")).To(Equal("keep-me"))
		})

		It("updates a symlinked file at its target", func() {
			target := writeConfig(existing)
			link := filepath.Join(GinkgoT().TempDir(), "mcp.json")
			Expect(os.Symlink(target, link)).To(Succeed())
			_, _, err := mcpclient.AddServer(link, "demo", "https://d.example/mcp", nil)
			Expect(err).NotTo(HaveOccurred())
			info, err := os.Lstat(link)
			Expect(err).NotTo(HaveOccurred())
			Expect(info.Mode() & os.ModeSymlink).NotTo(BeZero())
			cfg, err := mcpclient.LoadConfig(target)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Servers).To(HaveLen(2))
		})

		It("refuses to replace an existing server", func() {
			path := writeConfig(existing)
			_, _, err := mcpclient.AddServer(path, "other", "https://d.example/mcp", nil)
			expectLocalError(err, mcpclient.CodeServerExists)
			unchanged(path, existing)
		})

		DescribeTable("validates the new entry before writing",
			func(name, endpoint string, headers map[string]string, code string) {
				path := writeConfig(existing)
				_, _, err := mcpclient.AddServer(path, name, endpoint, headers)
				expectLocalError(err, code)
				unchanged(path, existing)
			},
			Entry("reserved name", "remove", "https://d.example/mcp", nil, mcpclient.CodeInvalidArguments),
			Entry("relative URL", "demo", "/mcp", nil, mcpclient.CodeInvalidArguments),
			Entry("transport header", "demo", "https://d.example/mcp",
				map[string]string{"Mcp-Session-Id": secret}, mcpclient.CodeInvalidArguments),
			Entry("malformed BlueKing authorization", "demo", "https://d.example/mcp",
				map[string]string{"X-Bkapi-Authorization": `{"bk_token":"` + secret + `"}`},
				mcpclient.CodeInvalidArguments),
			Entry("conflicting authorization", "demo", "https://d.example/mcp",
				map[string]string{
					"Authorization":         "Bearer " + secret,
					"X-Bkapi-Authorization": `{"access_token":"` + secret + `"}`,
				}, mcpclient.CodeAuthConflict),
		)

		It("does not create a file when the entry is invalid", func() {
			path := filepath.Join(GinkgoT().TempDir(), "mcp.json")
			_, _, err := mcpclient.AddServer(path, "demo", "ftp://d.example", nil)
			expectLocalError(err, mcpclient.CodeInvalidArguments)
			Expect(path).NotTo(BeAnExistingFile())
		})

		It("keeps entries bk-cli does not support", func() {
			shared := `{"mcpServers":{"local":{"command":"npx","args":["-y","x"],"env":{"N":1.50}}}}`
			path := writeConfig(shared)
			_, _, err := mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			Expect(err).NotTo(HaveOccurred())
			_, err = mcpclient.RemoveServer(path, "demo")
			Expect(err).NotTo(HaveOccurred())
			after, err := os.ReadFile(path)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(after)).To(MatchJSON(shared))
			Expect(string(after)).To(ContainSubstring("1.50"))
		})

		It("does not overwrite an invalid file", func() {
			broken := `{"servers":{"old":{"type":"http"}}}`
			path := writeConfig(broken)
			_, _, err := mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			expectLocalError(err, mcpclient.CodeInvalidConfig)
			unchanged(path, broken)
		})
	})

	Describe("RemoveServer", func() {
		It("removes only the named server", func() {
			path := writeConfig(existing)
			_, _, err := mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			Expect(err).NotTo(HaveOccurred())
			_, err = mcpclient.RemoveServer(path, "demo")
			Expect(err).NotTo(HaveOccurred())
			cfg, err := mcpclient.LoadConfig(path)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Servers).To(HaveLen(1))
			Expect(cfg.Servers[0].Name).To(Equal("other"))
		})

		It("reports a missing server without writing", func() {
			path := writeConfig(existing)
			_, err := mcpclient.RemoveServer(path, "demo")
			expectLocalError(err, mcpclient.CodeServerNotFound)
			unchanged(path, existing)
		})

		It("reports a missing file without creating it", func() {
			path := filepath.Join(GinkgoT().TempDir(), "mcp.json")
			_, err := mcpclient.RemoveServer(path, "demo")
			expectLocalError(err, mcpclient.CodeConfigNotFound)
			Expect(path).NotTo(BeAnExistingFile())
		})
	})
})
