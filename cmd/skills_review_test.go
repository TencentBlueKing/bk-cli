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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
)

var _ = Describe("skill review regressions", func() {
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
