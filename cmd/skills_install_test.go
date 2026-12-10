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
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

var _ = Describe("skill installation command", func() {
	var dir string
	BeforeEach(func() {
		var err error
		dir, err = os.MkdirTemp("", "install-command-*")
		Expect(err).NotTo(HaveOccurred())
		dir, err = filepath.EvalSymlinks(dir)
		Expect(err).NotTo(HaveOccurred())
		old := os.Getenv("BK_CLI_CONFIG_DIR")
		Expect(os.Setenv("BK_CLI_CONFIG_DIR", filepath.Join(dir, "config"))).To(Succeed())
		DeferCleanup(func() { _ = os.Setenv("BK_CLI_CONFIG_DIR", old); _ = os.RemoveAll(dir) })
	})
	It("installs an offline marketplace archive without context and preserves scripts/references", func() {
		source := filepath.Join(dir, "demo.zip")
		Expect(os.WriteFile(source, testSkillZip(), 0o600)).To(Succeed())
		target := filepath.Join(dir, "agent-skills")
		env, err := runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			source,
			"--dir",
			target,
			"--copy",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.OK).To(BeTrue())
		Expect(env.Data).To(HaveKeyWithValue("name", "demo"))
		Expect(env.Data).To(HaveKeyWithValue("state", "installed"))
		Expect(env.Data).To(HaveKey("hash"))
		Expect(
			os.ReadFile(filepath.Join(target, "demo", "references", "api.md")),
		).To(
			Equal([]byte("reference")),
		)
		Expect(os.ReadFile(filepath.Join(target, "demo", "scripts", "run.sh"))).To(Equal([]byte("echo hello")))
		env, err = runMarketCommand(newSkillsInstallCmd(testutil.BuildDeps(false)), source, "--dir", target)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("state", "unchanged"))
		Expect(
			os.WriteFile(
				filepath.Join(target, "demo", "references", "api.md"),
				[]byte("local changes"),
				0o644,
			),
		).To(
			Succeed(),
		)
		_, err = runMarketCommand(newSkillsInstallCmd(testutil.BuildDeps(false)), source, "--dir", target)
		Expect(err).To(HaveOccurred())
		var cli *output.CLIError
		Expect(errors.As(err, &cli)).To(BeTrue())
		Expect(cli.Code).To(Equal("target_exists"))
		Expect(
			os.ReadFile(filepath.Join(target, "demo", "references", "api.md")),
		).To(
			Equal([]byte("local changes")),
		)
		env, err = runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			source,
			"--dir",
			target,
			"--force",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("overwritten", true))
		Expect(
			os.ReadFile(filepath.Join(target, "demo", "references", "api.md")),
		).To(
			Equal([]byte("reference")),
		)
	})
	It("selects a full skill directory and reports multiple skills without prompting", func() {
		root := filepath.Join(dir, "repo")
		for _, name := range []string{"one", "two"} {
			Expect(os.MkdirAll(filepath.Join(root, "skills", name, "assets"), 0o755)).To(Succeed())
			Expect(
				os.WriteFile(
					filepath.Join(root, "skills", name, "SKILL.md"),
					[]byte("---\nname: "+name+"\ndescription: Test\n---\n# Test"),
					0o644,
				),
			).To(
				Succeed(),
			)
			Expect(
				os.WriteFile(
					filepath.Join(root, "skills", name, "assets", "file"),
					[]byte("asset"),
					0o644,
				),
			).To(
				Succeed(),
			)
		}
		_, err := runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			root,
			"--dir",
			filepath.Join(dir, "agent"),
		)
		Expect(err).To(HaveOccurred())
		var cli *output.CLIError
		Expect(errors.As(err, &cli)).To(BeTrue())
		Expect(cli.Code).To(Equal("skill_selection_required"))
		Expect(cli.Message).To(ContainSubstring("one"))
		Expect(cli.Message).To(ContainSubstring("two"))
		env, err := runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			root,
			"--skill",
			"two",
			"--dir",
			filepath.Join(dir, "agent"),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("name", "two"))
		Expect(os.ReadFile(filepath.Join(dir, "agent", "two", "assets", "file"))).To(Equal([]byte("asset")))
	})
	It("installs a marketplace package with resolved version and shared authentication", func() {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			Expect(r.Header.Get("X-Bkapi-Authorization")).NotTo(BeEmpty())
			Expect(r.URL.Path).To(Equal("/bk-apigateway/prod/api/v2/open/skills/p_demo/download/"))
			w.Header().Set("Content-Disposition", `attachment;filename="p_demo-1.0.0.zip"`)
			_, _ = w.Write(testSkillZip())
		}))
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		env, err := runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			"skillhub:p_demo",
			"--dir",
			filepath.Join(dir, "agent"),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("source", "skillhub:p_demo"))
		Expect(env.Data).To(HaveKeyWithValue("version", "1.0.0"))
	})
	It("previews missing local sources without inspecting them, fetching or requiring context", func() {
		source := filepath.Join(dir, "missing")
		target := filepath.Join(dir, "missing-target")
		env, err := runMarketCommand(newSkillsInstallCmd(testutil.BuildDeps(true)), source, "--dir", target)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.DryRun).To(BeTrue())
		Expect(os.Stat(target)).Error().To(MatchError(os.ErrNotExist))
		_, err = runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(true)),
			"owner/repo",
			"--dir",
			target,
			"--agent",
			"codex",
		)
		Expect(err).To(HaveOccurred())
		_, err = runMarketCommand(newSkillsInstallCmd(testutil.BuildDeps(true)), source, "--version", "1")
		Expect(err).To(HaveOccurred())
	})
	It("maps explicit agent/scope to stable directory conventions", func() {
		GinkgoT().Setenv("HOME", dir)
		target, err := installDirectory(skillInstallOptions{agent: "claude-code"})
		Expect(err).NotTo(HaveOccurred())
		Expect(target).To(HaveSuffix(filepath.Join(".claude", "skills")))
		home, err := os.UserHomeDir()
		Expect(err).NotTo(HaveOccurred())
		target, err = installDirectory(skillInstallOptions{agent: "codex", global: true})
		Expect(err).NotTo(HaveOccurred())
		Expect(target).To(Equal(filepath.Join(home, ".agents", "skills")))
		for _, agent := range []string{"cursor", "gemini-cli", "github-copilot"} {
			target, err = installDirectory(skillInstallOptions{agent: agent})
			Expect(err).NotTo(HaveOccurred())
			Expect(target).To(HaveSuffix(filepath.Join(".agents", "skills")))
			target, err = installDirectory(skillInstallOptions{agent: agent, global: true})
			Expect(err).NotTo(HaveOccurred())
			Expect(target).To(Equal(filepath.Join(home, ".agents", "skills")))
		}
		// Global installation is exercised only inside an isolated temporary home.
		source := filepath.Join(dir, "demo.zip")
		Expect(os.WriteFile(source, testSkillZip(), 0o600)).To(Succeed())
		env, err := runMarketCommand(
			newSkillsInstallCmd(testutil.BuildDeps(false)),
			source,
			"--agent",
			"codex",
			"--global",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("path", filepath.Join(home, ".agents", "skills", "demo")))
		Expect(os.ReadFile(filepath.Join(home, ".agents", "skills", "demo", "SKILL.md"))).NotTo(BeEmpty())
		Expect(os.Stat(filepath.Join(home, ".codex"))).Error().To(MatchError(os.ErrNotExist))
	})
})
