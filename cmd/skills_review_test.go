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
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	"github.com/TencentBlueKing/bk-cli/internal/output"
	"github.com/TencentBlueKing/bk-cli/internal/skillpkg"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
)

var _ = Describe("skill review regressions", func() {
	It("omits unsafe trace values and keeps target-exists hints free of trailing whitespace", func() {
		saved := os.Stderr
		reader, writer, err := os.Pipe()
		Expect(err).NotTo(HaveOccurred())
		os.Stderr = writer
		DeferCleanup(func() { os.Stderr = saved; _ = reader.Close(); _ = writer.Close() })
		response := &http.Response{Header: http.Header{}}
		response.Header.Set("X-Request-Id", "unsafe\nvalue")
		response.Header.Set("X-Bkapi-Request-Id", "safe-bk-id")
		err = writeDownloadError(response, skillError(skillpkg.ErrTargetExists, true))
		Expect(err).To(HaveOccurred())
		response.Header.Set("X-Request-Id", strings.Repeat("x", 257))
		response.Header.Del("X-Bkapi-Request-Id")
		err = writeDownloadError(response, invalidDownloaded("broken"))
		Expect(err).To(HaveOccurred())
		err = skillError(skillpkg.ErrTargetExists, false)
		Expect(err).To(HaveOccurred())
		Expect(writer.Close()).To(Succeed())
		os.Stderr = saved
		printed, err := io.ReadAll(reader)
		Expect(err).NotTo(HaveOccurred())
		Expect(printed).To(ContainSubstring("safe-bk-id"))
		Expect(printed).NotTo(ContainSubstring("unsafe"))
		Expect(printed).NotTo(ContainSubstring(strings.Repeat("x", 257)))
		decoder := json.NewDecoder(bytes.NewReader(printed))
		for range 3 {
			var env output.Envelope
			Expect(decoder.Decode(&env)).To(Succeed())
			Expect(env.Error).NotTo(BeNil())
			Expect(env.Error.Hint).To(Equal(strings.TrimSpace(env.Error.Hint)))
		}
	})

	It("accepts linked project and agent ancestors for save, extract, Hub and local copies", func() {
		dir := GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", filepath.Join(dir, "config"))
		real := filepath.Join(dir, "real")
		Expect(os.Mkdir(real, 0o755)).To(Succeed())
		link := filepath.Join(dir, "link")
		Expect(os.Symlink(real, link)).To(Succeed())
		requests := 0
		server := httptest.NewServer(
			http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) { requests++; _, _ = w.Write(testSkillZip()) },
			),
		)
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		GinkgoT().Chdir(link)
		GinkgoT().Setenv("PWD", link)
		_, err := runMarketCommand(newSkillsDownloadCmd(testutil.BuildDeps(false)), "--skill_id", "p_demo")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.ReadFile(filepath.Join(real, "p_demo.zip"))).To(Equal(testSkillZip()))
		_, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_demo",
			"--dir",
			filepath.Join(link, "extract"),
		)
		Expect(err).NotTo(HaveOccurred())
		GinkgoT().Setenv("HOME", dir)
		Expect(os.Symlink(real, filepath.Join(dir, ".claude"))).To(Succeed())
		_, err = runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			"skillhub:p_demo",
			"--agent",
			"claude-code",
			"--global",
		)
		Expect(err).NotTo(HaveOccurred())
		_, err = runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			filepath.Join(link, "extract", "demo"),
			"--dir",
			filepath.Join(link, "copy"),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(
			os.ReadFile(filepath.Join(real, "copy", "demo", "references", "api.md")),
		).To(
			Equal([]byte("reference")),
		)
		Expect(requests).To(Equal(3))
	})
	It("rejects known bad parents and Hub selection before sending a download", func() {
		dir := GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", filepath.Join(dir, "config"))
		file := filepath.Join(dir, "plain")
		Expect(os.WriteFile(file, []byte("keep"), 0o600)).To(Succeed())
		requests := 0
		server := httptest.NewServer(
			http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) { requests++; _, _ = w.Write(testSkillZip()) },
			),
		)
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		for _, args := range [][]string{
			{"--skill_id", "p_demo", "--dir", file},
			{"--skill_id", "p_demo", "--dir", filepath.Join(file, "child")},
			{"--skill_id", "p_demo", "--output", dir},
		} {
			_, err := runMarketCommand(newSkillsDownloadCmd(testutil.BuildDeps(false)), args...)
			var cli *output.CLIError
			Expect(errors.As(err, &cli)).To(BeTrue())
			Expect(cli.Code).To(Equal("invalid_argument"))
			Expect(cli.ExitCode).To(Equal(1))
		}
		for _, args := range [][]string{
			{"skillhub:p_demo", "--dir", file},
			{"skillhub:p_demo", "--skill", "demo", "--dir", filepath.Join(dir, "target")},
		} {
			_, err := runMarketCommand(newSkillsInstallCmd(testutil.BuildDeps(false)), args...)
			var cli *output.CLIError
			Expect(errors.As(err, &cli)).To(BeTrue())
			Expect(cli.Code).To(Equal("invalid_argument"))
			Expect(cli.ExitCode).To(Equal(1))
		}
		Expect(requests).To(BeZero())
	})
	It("previews the Hub target and source without touching either directory", func() {
		dir := GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", filepath.Join(dir, "config"))
		Expect(testutil.SetupTestContext("http://example.invalid")).To(Succeed())
		target := filepath.Join(dir, "missing", "skills")
		env, err := runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(true)),
			"skillhub:p_demo",
			"--dir",
			target,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.DryRun).To(BeTrue())
		Expect(env.Request).NotTo(BeNil())
		Expect(env.Data).To(HaveKeyWithValue("source", "skillhub:p_demo"))
		Expect(env.Data).To(HaveKeyWithValue("dir", target))
		Expect(env.Data).To(HaveKeyWithValue("mode", "copy"))
		_, err = os.Stat(filepath.Dir(target))
		Expect(os.IsNotExist(err)).To(BeTrue())
	})
	It("migrates edited tracked contents and records a new local hash", func() {
		dir := GinkgoT().TempDir()
		source := filepath.Join(dir, "source.zip")
		Expect(os.WriteFile(source, testSkillZip(), 0o600)).To(Succeed())
		first, err := runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			source,
			"--dir",
			filepath.Join(dir, "first"),
		)
		Expect(err).NotTo(HaveOccurred())
		installed := filepath.Join(dir, "first", "demo")
		Expect(
			os.WriteFile(filepath.Join(installed, "references", "api.md"), []byte("edited"), 0o644),
		).To(
			Succeed(),
		)
		second, err := runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			installed,
			"--dir",
			filepath.Join(dir, "second"),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(second.Data.(map[string]any)["hash"]).NotTo(Equal(first.Data.(map[string]any)["hash"]))
		Expect(
			os.ReadFile(filepath.Join(dir, "second", "demo", "references", "api.md")),
		).To(
			Equal([]byte("edited")),
		)
		var meta skillpkg.Metadata
		data, err := os.ReadFile(filepath.Join(dir, "second", "demo", skillpkg.MetadataFilename))
		Expect(err).NotTo(HaveOccurred())
		Expect(json.Unmarshal(data, &meta)).To(Succeed())
		Expect(meta.Source).To(Equal("local:" + installed))
		Expect(meta.Hash).To(Equal(second.Data.(map[string]any)["hash"]))
		Expect(
			os.WriteFile(filepath.Join(installed, skillpkg.MetadataFilename), []byte("{}"), 0o644),
		).To(
			Succeed(),
		)
		_, err = runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			installed,
			"--dir",
			filepath.Join(dir, "third"),
		)
		var cli *output.CLIError
		Expect(errors.As(err, &cli)).To(BeTrue())
		Expect(cli.Code).To(Equal("invalid_source"))
		Expect(cli.ExitCode).To(Equal(1))
		Expect(cli.Message).NotTo(ContainSubstring("<nil>"))
	})
	It("offers relative paths immediately and classifies ambiguous names consistently", func() {
		dir := GinkgoT().TempDir()
		for _, sub := range []string{"examples/a", "skills/a", "skills/b"} {
			name := "a"
			if strings.HasSuffix(sub, "b") {
				name = "b"
			}
			Expect(os.MkdirAll(filepath.Join(dir, sub), 0o755)).To(Succeed())
			Expect(
				os.WriteFile(
					filepath.Join(dir, sub, "SKILL.md"),
					[]byte("---\nname: "+name+"\ndescription: test\n---\n"),
					0o644,
				),
			).To(
				Succeed(),
			)
		}
		for _, selected := range []string{"", "a", "missing"} {
			args := []string{dir, "--dir", filepath.Join(GinkgoT().TempDir(), "target")}
			if selected != "" {
				args = append(args, "--skill", selected)
			}
			_, err := runMarketCommand(newSkillsInstallCmd(testutil.BuildDeps(false)), args...)
			var cli *output.CLIError
			Expect(errors.As(err, &cli)).To(BeTrue())
			if selected == "missing" {
				Expect(cli.Code).To(Equal("skill_not_found"))
			} else {
				Expect(cli.Code).To(Equal("skill_selection_required"))
				Expect(cli.Message).To(ContainSubstring("a (--skill ./examples/a)"))
				Expect(cli.Message).To(ContainSubstring("a (--skill ./skills/a)"))
			}
		}
	})
	It("installs the package identified by the suggested directory despite a competing name", func() {
		root := GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", filepath.Join(root, "config"))
		source := filepath.Join(root, "source")
		for _, item := range []struct{ directory, name string }{{"first", "second"}, {"second", "other"}} {
			dir := filepath.Join(source, item.directory)
			Expect(os.MkdirAll(dir, 0o755)).To(Succeed())
			Expect(os.WriteFile(
				filepath.Join(dir, "SKILL.md"),
				[]byte(
					"---\nname: "+item.name+"\ndescription: Test package\n---\n",
				),
				0o644,
			)).To(Succeed())
		}
		target := filepath.Join(root, "target")
		_, err := runMarketCommand(newSkillsInstallCmd(testutil.BuildDeps(false)), source, "--dir", target)
		var cli *output.CLIError
		Expect(errors.As(err, &cli)).To(BeTrue())
		Expect(cli.Code).To(Equal("skill_selection_required"))
		Expect(cli.Message).To(ContainSubstring("other (--skill ./second)"))
		Expect(target).NotTo(BeADirectory())
		env, err := runMarketCommand(newSkillsInstallCmd(testutil.BuildDeps(false)),
			source, "--dir", target, "--skill", "./second")
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("name", "other"))
		Expect(filepath.Join(target, "other", "SKILL.md")).To(BeAnExistingFile())
		Expect(filepath.Join(target, "second")).NotTo(BeADirectory())
		env, err = runMarketCommand(newSkillsInstallCmd(testutil.BuildDeps(false)),
			source, "--dir", target, "--skill", "second")
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("name", "second"))
	})
	It("keeps a safe request ID on callback errors and explains redirects without following them", func() {
		dir := GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", filepath.Join(dir, "config"))
		redirect := false
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			w.Header().Set("X-Request-Id", "trace-123")
			w.Header().Set("Authorization", "secret-response")
			if redirect {
				w.Header().Set("Location", "/redirect")
				w.WriteHeader(302)
			} else {
				_, _ = w.Write([]byte("bad zip"))
			}
		}))
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		saved := os.Stderr
		reader, writer, err := os.Pipe()
		Expect(err).NotTo(HaveOccurred())
		os.Stderr = writer
		DeferCleanup(func() { os.Stderr = saved; _ = reader.Close(); _ = writer.Close() })
		_, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_demo",
			"--output",
			filepath.Join(dir, "out.zip"),
		)
		Expect(err).To(HaveOccurred())
		Expect(writer.Close()).To(Succeed())
		os.Stderr = saved
		printed, err := io.ReadAll(reader)
		Expect(err).NotTo(HaveOccurred())
		Expect(bytes.Count(printed, []byte(`"ok"`))).To(Equal(1))
		Expect(printed).To(ContainSubstring("trace-123"))
		Expect(printed).NotTo(ContainSubstring("secret-response"))
		redirect = true
		env, err := runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_demo",
			"--output",
			filepath.Join(dir, "out.zip"),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.OK).To(BeFalse())
		Expect(env.Status).To(Equal(302))
		Expect(env.Message).To(ContainSubstring("redirect"))
		Expect(requests).To(Equal(2))
	})

	It("downloads and installs through a symlinked system temporary directory and cleans it", func() {
		dir, err := filepath.EvalSymlinks(GinkgoT().TempDir())
		Expect(err).NotTo(HaveOccurred())
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", filepath.Join(dir, "config"))
		temporary := filepath.Join(dir, "temporary")
		Expect(os.Mkdir(temporary, 0o700)).To(Succeed())
		alias := filepath.Join(dir, "alias")
		Expect(os.Symlink(temporary, alias)).To(Succeed())
		GinkgoT().Setenv("TMPDIR", alias)
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			w.Header().Set("Content-Disposition", `attachment;filename="p_demo-1.0.0.zip"`)
			_, _ = w.Write(testSkillZip())
		}))
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		saved := filepath.Join(dir, "download.zip")
		_, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_demo",
			"--output",
			saved,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.ReadFile(saved)).To(Equal(testSkillZip()))
		extracted := filepath.Join(dir, "extracted")
		_, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_demo",
			"--dir",
			extracted,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(
			os.ReadFile(filepath.Join(extracted, "demo", "scripts", "run.sh")),
		).To(
			Equal([]byte("echo hello")),
		)
		installed := filepath.Join(dir, "installed")
		env, err := runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			"skillhub:p_demo",
			"--dir",
			installed,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("state", "installed"))
		Expect(
			os.ReadFile(filepath.Join(installed, "demo", "references", "api.md")),
		).To(
			Equal([]byte("reference")),
		)
		Expect(requests).To(Equal(3))
		Expect(os.ReadDir(temporary)).To(BeEmpty())
	})
	It("passes dash-prefixed order_by values as query data without treating them as flags", func() {
		dir := GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", filepath.Join(dir, "config"))
		orders := []string{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			orders = append(orders, r.URL.Query().Get("order_by"))
			_, _ = w.Write([]byte(`{"data":{"results":[]}}`))
		}))
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		_, err := runMarketCommand(
			newSkillsSearchCmd(testutil.BuildDeps(false)),
			"--order_by",
			"-published_time",
		)
		Expect(err).NotTo(HaveOccurred())
		_, err = runMarketCommand(newSkillsSearchCmd(testutil.BuildDeps(false)), "--order_by=-published_time")
		Expect(err).NotTo(HaveOccurred())
		Expect(orders).To(Equal([]string{"-published_time", "-published_time"}))
	})
})
