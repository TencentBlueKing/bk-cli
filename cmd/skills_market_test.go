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
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

func testSkillZip() []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	contents := map[string]string{
		"demo/SKILL.md":          "---\nname: demo\ndescription: Test\n---\n# Demo",
		"demo/scripts/run.sh":    "echo hello",
		"demo/references/api.md": "reference",
	}
	for _, name := range []string{"demo/SKILL.md", "demo/scripts/run.sh", "demo/references/api.md"} {
		body := contents[name]
		w, err := z.Create(name)
		Expect(err).NotTo(HaveOccurred())
		_, err = w.Write([]byte(body))
		Expect(err).NotTo(HaveOccurred())
	}
	Expect(z.Close()).To(Succeed())
	return buf.Bytes()
}

func runMarketCommand(cmd *cobra.Command, args ...string) (*output.Envelope, error) {
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs(append([]string{}, args...))
	err := cmd.Execute()
	if err != nil {
		return nil, err
	}
	var env output.Envelope
	Expect(json.Unmarshal(buf.Bytes(), &env)).To(Succeed())
	return &env, nil
}

var _ = Describe("marketplace skill commands", func() {
	var dir string
	BeforeEach(func() {
		var err error
		dir, err = os.MkdirTemp("", "market-command-*")
		Expect(err).NotTo(HaveOccurred())
		dir, err = filepath.EvalSymlinks(dir)
		Expect(err).NotTo(HaveOccurred())
		old := os.Getenv("BK_CLI_CONFIG_DIR")
		Expect(os.Setenv("BK_CLI_CONFIG_DIR", filepath.Join(dir, "config"))).To(Succeed())
		DeferCleanup(func() { _ = os.Setenv("BK_CLI_CONFIG_DIR", old); _ = os.RemoveAll(dir) })
	})
	It("sends only explicit query fields, preserves empty keyword and forwards future enum values", func() {
		queries := []string{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			Expect(r.URL.Path).To(Equal("/bk-apigateway/prod/api/v2/open/skills/"))
			queries = append(queries, r.URL.RawQuery)
			Expect(r.Header.Get("X-Bkapi-Authorization")).NotTo(BeEmpty())
			_, _ = w.Write([]byte(`{"data":{"count":1,"results":[{"skill_id":"p_demo"}]}}`))
		}))
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		env, err := runMarketCommand(newSkillsSearchCmd(testutil.BuildDeps(false)))
		Expect(err).NotTo(HaveOccurred())
		Expect(env.OK).To(BeTrue())
		Expect(queries[0]).To(BeEmpty())
		_, err = runMarketCommand(
			newSkillsSearchCmd(testutil.BuildDeps(false)),
			"--keyword=",
			"--tag",
			"a",
			"--type",
			"future",
			"--order_by",
			"future",
			"--limit",
			"2",
			"--offset",
			"0",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(queries[1]).To(Equal("keyword=&limit=2&offset=0&order_by=future&tag=a&type=future"))
		_, err = runMarketCommand(newSkillsSearchCmd(testutil.BuildDeps(false)), "--limit", "0")
		Expect(err).To(HaveOccurred())
		Expect(queries).To(HaveLen(2))
		_, err = runMarketCommand(newSkillsSearchCmd(testutil.BuildDeps(false)), "--offset", "-1")
		Expect(err).To(HaveOccurred())
		Expect(queries).To(HaveLen(2))
		var buf bytes.Buffer
		cmd := newSkillsSearchCmd(testutil.BuildDeps(false))
		cmd.SetOut(&buf)
		cmd.SetArgs([]string{"--jq", ".data.data.results[].skill_id"})
		Expect(cmd.Execute()).To(Succeed())
		Expect(strings.TrimSpace(buf.String())).To(Equal(`"p_demo"`))
	})
	It("downloads a full package, reports version/name and checks conflicts before requests", func() {
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			Expect(r.URL.EscapedPath()).To(Equal("/bk-apigateway/prod/api/v2/open/skills/p_demo/download/"))
			Expect(r.URL.Query().Get("version")).To(Equal("1.0.0"))
			w.Header().Set("Content-Disposition", `attachment;filename="p_demo-1.0.0.zip"`)
			w.Header().Set("X-Request-Id", "download-trace")
			_, _ = w.Write(testSkillZip())
		}))
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		zipPath := filepath.Join(dir, "nested", "demo.zip")
		env, err := runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_demo",
			"--version",
			"1.0.0",
			"--output",
			zipPath,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("name", "demo"))
		Expect(env.Headers["X-Request-Id"]).To(Equal("download-trace"))
		Expect(os.ReadFile(zipPath)).To(Equal(testSkillZip()))
		_, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_demo",
			"--version",
			"1.0.0",
			"--output",
			zipPath,
		)
		Expect(err).To(HaveOccurred())
		var cli *output.CLIError
		Expect(errors.As(err, &cli)).To(BeTrue())
		Expect(cli.Code).To(Equal("target_exists"))
		Expect(requests).To(Equal(1))
		_, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_demo",
			"--version",
			"1.0.0",
			"--dir",
			filepath.Join(dir, "skills"),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(
			os.ReadFile(filepath.Join(dir, "skills", "demo", "scripts", "run.sh")),
		).To(
			Equal([]byte("echo hello")),
		)
	})
	It("dry-runs without requests or target filesystem inspection and enforces argument exclusivity", func() {
		requests := 0
		server := httptest.NewServer(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests++ }),
		)
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		target := filepath.Join(dir, "existing")
		Expect(os.WriteFile(target, []byte("old"), 0o600)).To(Succeed())
		env, err := runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(true)),
			"--skill_id",
			"p_a/b",
			"--output",
			target,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.DryRun).To(BeTrue())
		Expect(env.Request.URL).To(ContainSubstring("p_a%2Fb/download/"))
		Expect(requests).To(BeZero())
		Expect(os.ReadFile(target)).To(Equal([]byte("old")))
		_, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(true)),
			"--skill_id",
			"p_demo",
			"--output",
			target,
			"--dir",
			dir,
		)
		Expect(err).To(HaveOccurred())
		Expect(requests).To(BeZero())
	})
	It("preserves upstream JSON and text errors without writing, rejects malformed 200", func() {
		status := 404
		body := []byte(`{"error":{"code":"NOT_FOUND","message":"missing"}}`)
		server := httptest.NewServer(
			http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status); _, _ = w.Write(body) },
			),
		)
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		target := filepath.Join(dir, "missing", "demo.zip")
		env, err := runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_missing",
			"--output",
			target,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.OK).To(BeFalse())
		Expect(env.Status).To(Equal(404))
		Expect(env.Data).To(HaveKey("error"))
		Expect(env.Message).To(ContainSubstring("tenant"))
		Expect(os.Stat(filepath.Dir(target))).Error().To(MatchError(os.ErrNotExist))
		status = 502
		body = []byte("bad gateway")
		env, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_missing",
			"--output",
			target,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(Equal("bad gateway"))
		status = 200
		body = []byte("invalid zip")
		_, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_missing",
			"--output",
			target,
		)
		Expect(err).To(HaveOccurred())
		var cli *output.CLIError
		Expect(errors.As(err, &cli)).To(BeTrue())
		Expect(cli.Code).To(Equal("invalid_skill_package"))
		Expect(cli.ExitCode).To(Equal(2))
		Expect(os.Stat(target)).Error().To(MatchError(os.ErrNotExist))
	})
	It("uses online version filenames and checks known default conflicts before requests", func() {
		old, err := os.Getwd()
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Chdir(dir)).To(Succeed())
		DeferCleanup(func() { _ = os.Chdir(old) })
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			w.Header().Set("Content-Disposition", `attachment;filename="p_demo-2.0.0.zip"`)
			_, _ = w.Write(testSkillZip())
		}))
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
		env, err := runMarketCommand(newSkillsDownloadCmd(testutil.BuildDeps(false)), "--skill_id", "p_demo")
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("version", "2.0.0"))
		Expect(env.Data).To(HaveKeyWithValue("path", filepath.Join(dir, "p_demo-2.0.0.zip")))
		_, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_demo",
			"--version",
			"2.0.0",
		)
		Expect(err).To(HaveOccurred())
		Expect(requests).To(Equal(1))
		env, err = runMarketCommand(
			newSkillsDownloadCmd(testutil.BuildDeps(false)),
			"--skill_id",
			"p_demo",
			"--version",
			"2.0.0",
			"--force",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(env.Data).To(HaveKeyWithValue("overwritten", true))
		Expect(requests).To(Equal(2))
		Expect(os.ReadFile(filepath.Join(dir, "p_demo-2.0.0.zip"))).To(Equal(testSkillZip()))
	})

	DescribeTable(
		"sanitizes response filenames",
		func(header, id, version, want string) { Expect(downloadFilename(header, id, version)).To(Equal(want)) },
		Entry("valid", `attachment;filename="p_demo-1.zip"`, "p_demo", "", "p_demo-1.zip"),
		Entry("traversal", `attachment;filename="../other.zip"`, "p_demo", "1", "p_demo-1.zip"),
		Entry("windows", `attachment;filename="C:\\x.zip"`, "p_demo", "", "p_demo.zip"),
		Entry("missing", "", "p_a/b", "", "p_a_b.zip"),
		Entry("dotfile", `attachment;filename=".envrc"`, "p_demo", "1", "p_demo-1.zip"),
		Entry("project file", `attachment;filename="Makefile"`, "p_demo", "1", "p_demo-1.zip"),
		Entry("hidden zip", `attachment;filename=".demo.zip"`, "p_demo", "1", "p_demo-1.zip"),
		Entry("control character", "attachment;filename=\"demo\t.zip\"", "p_demo", "1", "p_demo-1.zip"),
	)
})
