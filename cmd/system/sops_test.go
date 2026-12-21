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

package system

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/config"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

var _ = Describe("SOPS grouped and flat commands", func() {
	var dir string
	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", dir)
	})
	build := func(dryRun bool) *cobra.Command {
		root := &cobra.Command{Use: "bk-cli", SilenceUsage: true, SilenceErrors: true}
		specs := []systemcmd.SystemSpec{newSOPSSystemSpec()}
		Expect(registerSystemSpecs(root, specs, systemtest.BuildDeps(dryRun), actionsFS)).To(Succeed())
		return root
	}
	run := func(dryRun bool, args ...string) (string, error) {
		cmd := build(dryRun)
		cmd.SetArgs(append([]string{"sops"}, args...))
		return systemtest.CaptureCommandStdout(cmd.Execute)
	}
	It("exposes seven modules with examples, without removing any flat commands", func() {
		root := build(true)
		counts := map[string]int{
			"project": 2, "template": 8, "task": 9, "node": 6, "periodic": 6, "plugin": 3, "analytics": 2,
		}
		for name, count := range counts {
			group, _, err := root.Find([]string{"sops", name})
			Expect(err).NotTo(HaveOccurred())
			Expect(group.Commands()).To(HaveLen(count), name)
			for _, cmd := range group.Commands() {
				Expect(cmd.Example).To(ContainSubstring(cmd.CommandPath()), cmd.Name())
				Expect(cmd.Flags().Lookup("stage")).NotTo(BeNil())
			}
		}
		flat := []string{
			"get_template_list", "get_task_list", "get_task_detail", "get_task_status",
			"create_task", "start_task", "operate_task",
		}
		for _, name := range flat {
			cmd, _, err := root.Find([]string{"sops", name})
			Expect(err).NotTo(HaveOccurred())
			Expect(cmd.CommandPath()).To(Equal("bk-cli sops " + name))
		}
	})
	It("uses a raw file instead of synthesized flags, validating the actual request", func() {
		Expect(systemtest.SetupTestContext("https://example.com")).To(Succeed())
		path := filepath.Join(dir, "task.json")
		payload := []byte(`{"name":"from-file","template_schemes_id":["a",23]}`)
		Expect(os.WriteFile(path, payload, 0o600)).To(Succeed())
		args := []string{
			"task", "create_task", "--bk_biz_id", "2", "--template_id", "10", "--body", "@" + path,
			"--name", "ignored", "--template_source", "ignored",
		}
		result, err := run(true, args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(ContainSubstring("from-file"))
		Expect(result).NotTo(ContainSubstring("ignored"))
		conflict := []byte(`{"name":"from-file","template_schemes_id":12,"pipeline_tree":{}}`)
		Expect(os.WriteFile(path, conflict, 0o600)).To(Succeed())
		_, err = run(true, "create_task", "--bk_biz_id", "2", "--template_id", "10", "--body", "@"+path)
		Expect(err).To(MatchError(ContainSubstring("pipeline_tree")))
	})
	It("preserves an IAM denial without retrying or printing the access token", func() {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintln(w, `{"result":false,"message":"no template permission"}`)
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		result, err := run(false, "template", "get_template_info", "--bk_biz_id", "2", "--template_id", "10")
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(ContainSubstring("no template permission"))
		Expect(result).To(ContainSubstring("403"))
		Expect(result).NotTo(ContainSubstring("token-123"))
		Expect(requests.Load()).To(Equal(int32(1)))
	})
	It("does not send previews or invalid inputs, and does not retry a timed out write", func() {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			time.Sleep(400 * time.Millisecond)
			_, _ = fmt.Fprintln(w, `{"result":true}`)
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		path := config.ConfigPath("default")
		cfg, err := config.Load(path)
		Expect(err).NotTo(HaveOccurred())
		cfg.Timeout = 150 * time.Millisecond
		Expect(cfg.Save(path)).To(Succeed())
		args := []string{"task", "start_task", "--bk_biz_id", "2", "--task_id", "10"}
		_, err = run(true, args...)
		Expect(err).NotTo(HaveOccurred())
		_, err = run(
			false,
			"periodic",
			"set_periodic_task_enabled",
			"--bk_biz_id",
			"2",
			"--task_id",
			"10",
			"--body",
			"{}",
		)
		Expect(err).To(MatchError(ContainSubstring("enabled")))
		Expect(requests.Load()).To(BeZero())
		_, err = run(false, args...)
		Expect(err).To(HaveOccurred())
		Expect(requests.Load()).To(Equal(int32(1)))
	})
})
