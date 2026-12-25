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
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

// TestMCPConfigWriteProcess runs a single mutation in a separate process for
// the concurrent writer tests.
func TestMCPConfigWriteProcess(t *testing.T) {
	if len(os.Args) < 6 || os.Args[2] != "--" {
		t.Skip("subprocess only")
	}
	action, path, name := os.Args[3], os.Args[4], os.Args[5]
	var err error
	switch action {
	case "remove":
		_, err = mcpclient.RemoveServer(path, name)
	case "add":
		_, _, err = mcpclient.AddServer(path, name, "https://d.example/mcp", nil)
	default:
		t.Fatalf("unknown action: %q", action)
	}
	var failure *mcpclient.Error
	switch {
	case err == nil:
		fmt.Println("config result: ok")
	case errors.As(err, &failure):
		fmt.Println("config result:", failure.Code)
	default:
		t.Fatal(err)
	}
}

func concurrentConfigWrites(ctx context.Context, updates ...[3]string) []string {
	GinkgoHelper()
	executable, err := os.Executable()
	Expect(err).NotTo(HaveOccurred())
	outputs := make([][]byte, len(updates))
	errs := make([]error, len(updates))
	var group sync.WaitGroup
	for i, update := range updates {
		group.Go(func() {
			args := []string{"-test.run=^TestMCPConfigWriteProcess$", "--"}
			cmd := exec.CommandContext(ctx, executable, append(args, update[:]...)...)
			outputs[i], errs[i] = cmd.CombinedOutput()
		})
	}
	group.Wait()
	results := make([]string, len(updates))
	for i, err := range errs {
		Expect(err).NotTo(HaveOccurred(), string(outputs[i]))
		for line := range strings.Lines(string(outputs[i])) {
			if result, found := strings.CutPrefix(line, "config result: "); found {
				results[i] = strings.TrimSpace(result)
				break
			}
		}
		Expect(results[i]).NotTo(BeEmpty(), string(outputs[i]))
	}
	return results
}

var _ = Describe("Configuration writes", func() {
	const existing = `{"mcpServers":{"other":{"type":"http","url":"https://o.example/mcp",
		"headers":{"X-Api-Key":"keep-me"}}}}`

	// unchanged asserts that a failed write left the file exactly as it was.
	unchanged := func(path, before string) {
		after, err := os.ReadFile(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(after)).To(Equal(before))
	}

	Describe("concurrent writers", func() {
		var target, link string

		BeforeEach(func() {
			// Keep each read/modify/write transaction busy long enough to overlap.
			// The unsupported entry also exercises preservation of shared config.
			target = writeConfig(`{"mcpServers":{"old":{"type":"http","url":"https://o.example"},` +
				`"local":{"command":"example","args":["` + strings.Repeat("x", 2<<20) + `"]}}}`)
			link = filepath.Join(GinkgoT().TempDir(), "mcp.json")
			Expect(os.Symlink(target, link)).To(Succeed())
		})

		It("keeps successful adds and removes through a symlink and its target", func(ctx SpecContext) {
			results := concurrentConfigWrites(ctx,
				[3]string{"add", target, "first"},
				[3]string{"add", link, "second"},
				[3]string{"remove", link, "old"},
			)
			Expect(results).To(Equal([]string{"ok", "ok", "ok"}))

			cfg, err := mcpclient.LoadConfig(target)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Servers).To(HaveLen(2))
			_, err = cfg.Server("first")
			Expect(err).NotTo(HaveOccurred())
			_, err = cfg.Server("second")
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Unsupported).To(HaveLen(1))
		}, SpecTimeout(30*time.Second))

		It("allows only one successful add for the same name", func(ctx SpecContext) {
			results := concurrentConfigWrites(ctx,
				[3]string{"add", target, "same"},
				[3]string{"add", link, "same"},
			)
			Expect(results).To(ConsistOf("ok", mcpclient.CodeServerExists))
		}, SpecTimeout(30*time.Second))
	})

	Describe("AddServer", func() {
		It("does not recreate a context deleted after selection", func() {
			GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
			dir := config.ContextDir("test")
			Expect(os.MkdirAll(dir, 0o700)).To(Succeed())
			_, path, err := mcpclient.ResolveContextConfig("test")
			Expect(err).NotTo(HaveOccurred())
			Expect(os.Remove(dir)).To(Succeed())

			_, _, err = mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			expectError(err, mcpclient.CodeInvalidConfig)
			Expect(dir).NotTo(BeADirectory())
		})

		It("creates a missing file with owner-only permissions", func() {
			dir := GinkgoT().TempDir()
			file := filepath.Join(dir, "mcp.json")
			headers := map[string]string{"Authorization": "Bearer " + secret, "X-Literal": "${HOME}"}
			server, path, err := mcpclient.AddServer(file, "demo", "https://d.example/mcp", headers)
			Expect(err).NotTo(HaveOccurred())
			Expect(path).To(Equal(file))
			Expect(server.MaskedHeaders()).To(HaveKeyWithValue("Authorization", "***"))

			if runtime.GOOS != "windows" {
				info, err := os.Stat(path)
				Expect(err).NotTo(HaveOccurred())
				Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o600)))
			}
			cfg, err := mcpclient.LoadConfig(path)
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
			server, path, err := mcpclient.AddServer(link, "demo", "https://d.example/mcp", nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(path).To(Equal(link))
			Expect(server.ConfigFile).To(Equal(link))
			info, err := os.Lstat(link)
			Expect(err).NotTo(HaveOccurred())
			Expect(info.Mode() & os.ModeSymlink).NotTo(BeZero())
			cfg, err := mcpclient.LoadConfig(target)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Servers).To(HaveLen(2))
		})

		It("preserves a dangling configuration symlink", func() {
			dir := GinkgoT().TempDir()
			target := filepath.Join(dir, "absent.json")
			link := filepath.Join(dir, "mcp.json")
			Expect(os.Symlink(target, link)).To(Succeed())
			_, _, err := mcpclient.AddServer(link, "demo", "https://d.example/mcp", nil)
			expectError(err, mcpclient.CodeInvalidConfig)
			Expect(os.Readlink(link)).To(Equal(target))
			Expect(target).NotTo(BeAnExistingFile())
		})

		It("leaves the configuration intact when its lock cannot be opened", func() {
			path := writeConfig(existing)
			Expect(os.Mkdir(path+".lock", 0o700)).To(Succeed())
			_, _, err := mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			failure := expectError(err, mcpclient.CodeInvalidConfig)
			Expect(failure.Message).To(ContainSubstring("cannot lock"))
			unchanged(path, existing)
		})

		It("does not create a file through a dangling lock symlink", func() {
			path := writeConfig(existing)
			target := filepath.Join(GinkgoT().TempDir(), "absent")
			Expect(os.Symlink(target, path+".lock")).To(Succeed())
			_, _, err := mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			expectError(err, mcpclient.CodeInvalidConfig)
			Expect(target).NotTo(BeAnExistingFile())
			unchanged(path, existing)
		})

		It("does not use another configuration as its lock file", func() {
			path := writeConfig(existing)
			Expect(os.WriteFile(path+".lock", []byte(existing), 0o600)).To(Succeed())
			_, _, err := mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			expectError(err, mcpclient.CodeInvalidConfig)
			unchanged(path, existing)
			unchanged(path+".lock", existing)
		})

		It("refuses to replace an existing server", func() {
			path := writeConfig(existing)
			_, _, err := mcpclient.AddServer(path, "other", "https://d.example/mcp", nil)
			expectError(err, mcpclient.CodeServerExists)
			unchanged(path, existing)
		})

		DescribeTable(
			"validates the new entry before writing",
			func(name, endpoint string, headers map[string]string, code string) {
				path := writeConfig(existing)
				_, _, err := mcpclient.AddServer(path, name, endpoint, headers)
				expectError(err, code)
				unchanged(path, existing)
			},
			Entry("relative URL", "demo", "/mcp", nil, mcpclient.CodeInvalidArguments),
			Entry(
				"URL without a hostname",
				"demo",
				"http://:8080/mcp",
				nil,
				mcpclient.CodeInvalidArguments,
			),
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
			expectError(err, mcpclient.CodeInvalidArguments)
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

		It("adds a server when indentation would expand a compact shared config past the read limit", func() {
			nested := strings.Repeat(
				"[",
				100,
			) + strings.Repeat(
				"0,",
				89_999,
			) + "0" + strings.Repeat(
				"]",
				100,
			)
			shared := `{"mcpServers":{"local":{"command":"example","args":` + nested + `}}}`
			path := writeConfig(shared)

			_, _, err := mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			Expect(err).NotTo(HaveOccurred())

			cfg, err := mcpclient.LoadConfig(path)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Servers).To(HaveLen(1))
			Expect(cfg.Servers[0].Name).To(Equal("demo"))
			Expect(cfg.Unsupported).To(HaveLen(1))
			data, err := os.ReadFile(path)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(data)).To(ContainSubstring(nested))
		})

		It("preserves the existing configuration when the encoded result exceeds the read limit", func() {
			const prefix = `{"mcpServers":{"local":{"command":"example","args":["`
			const suffix = `"]}}}`
			shared := prefix + strings.Repeat(
				"x",
				mcpclient.MaxResponseBytes-len(prefix)-len(suffix),
			) + suffix
			path := writeConfig(shared)
			_, err := mcpclient.LoadConfig(path)
			Expect(err).NotTo(HaveOccurred())

			_, _, err = mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			failure := expectError(err, mcpclient.CodeInvalidConfig)
			Expect(failure.Message).To(ContainSubstring("exceeds"))
			unchanged(path, shared)
		})

		It("does not overwrite an invalid file", func() {
			broken := `{"servers":{"old":{"type":"http"}}}`
			path := writeConfig(broken)
			_, _, err := mcpclient.AddServer(path, "demo", "https://d.example/mcp", nil)
			expectError(err, mcpclient.CodeInvalidConfig)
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
			expectError(err, mcpclient.CodeServerNotFound)
			unchanged(path, existing)
		})

		It("leaves the directory untouched when the config parent is absent", func() {
			dir := filepath.Join(GinkgoT().TempDir(), "absent")
			_, err := mcpclient.RemoveServer(filepath.Join(dir, "mcp.json"), "demo")
			expectError(err, mcpclient.CodeConfigNotFound)
			Expect(dir).NotTo(BeADirectory())
		})

		It("reports a missing file without creating it", func() {
			path := filepath.Join(GinkgoT().TempDir(), "mcp.json")
			_, err := mcpclient.RemoveServer(path, "demo")
			expectError(err, mcpclient.CodeConfigNotFound)
			Expect(path).NotTo(BeAnExistingFile())
			Expect(path + ".lock").NotTo(BeAnExistingFile())
		})
	})
})
