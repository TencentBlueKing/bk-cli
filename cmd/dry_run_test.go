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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/credential"
)

var _ = Describe("root dry-run safeguards", func() {
	const template = "http://127.0.0.1:1/{gateway_name}/"
	var dir string

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", dir)
		DeferCleanup(func() { rootDryRun = false })
	})

	run := func(args ...string) (string, error) {
		root := newRootCmd()
		var out bytes.Buffer
		root.SetOut(&out)
		err := executeRoot(root, args)
		return out.String(), err
	}

	DescribeTable("rejects unsupported writes without changing local files",
		func(args ...string) {
			for _, name := range []string{"alpha", "beta"} {
				Expect(config.CreateContext(name, &config.Config{BkAPIURLTmpl: template})).To(Succeed())
			}
			Expect(config.SetActiveContext("alpha")).To(Succeed())
			path := config.CredentialsPath("alpha")
			Expect(os.WriteFile(path, []byte("original"), 0o600)).To(Succeed())
			out, err := run(args...)
			Expect(err).To(MatchError(ContainSubstring("dry_run_not_supported")))
			Expect(out).To(BeEmpty())
			Expect(config.ActiveContextName()).To(Equal("alpha"))
			Expect(config.ListContexts()).To(ConsistOf("alpha", "beta"))
			Expect(os.ReadFile(path)).To(Equal([]byte("original")))
		},
		Entry("init", "context", "init", "--bk_api_url_tmpl", template, "--dry-run"),
		Entry("create", "--dry-run", "context", "create", "gamma", "--bk_api_url_tmpl", template),
		Entry("use", "context", "--dry-run", "use", "beta"),
		Entry("delete", "context", "delete", "beta", "--dry-run"),
		Entry("login", "auth", "login", "--access_token", "sample", "--dry-run"),
		Entry("logout", "--dry-run", "auth", "logout"),
	)

	It("rejects doctor before probing connectivity", func() {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		DeferCleanup(server.Close)
		Expect(
			config.CreateContext("alpha", &config.Config{BkAPIURLTmpl: server.URL + "/{gateway_name}/"}),
		).To(
			Succeed(),
		)
		out, err := run("doctor", "--dry-run")
		Expect(calls.Load()).To(BeZero())
		Expect(err).To(MatchError(ContainSubstring("dry_run_not_supported")))
		Expect(out).To(BeEmpty())
	})

	DescribeTable("uses the first available context without writing current",
		func(args ...string) {
			Expect(config.CreateContext("alpha", &config.Config{BkAPIURLTmpl: template})).To(Succeed())
			key, err := credential.DeriveKey()
			Expect(err).NotTo(HaveOccurred())
			cred := &credential.Credential{Type: credential.TypeAccessToken, AccessToken: "sample"}
			Expect(credential.Save(config.CredentialsPath("alpha"), cred, key)).To(Succeed())
			out, err := run(append(args, "--dry-run")...)
			Expect(err).NotTo(HaveOccurred())
			Expect(out).NotTo(BeEmpty())
			Expect(filepath.Join(dir, config.CurrentFileName)).NotTo(BeAnExistingFile())
		},
		Entry("auth status", "auth", "status"),
		Entry("auth check", "auth", "check"),
		Entry("raw API", "api", "bk-demo", "GET", "/ping"),
		Entry("YAML action", "apigateway", "list_gateways"),
		Entry("Go action", "cmdb", "list_biz_hosts_all", "--bk_biz_id", "2"),
	)

	It("keeps failed previews read-only when credentials are missing", func() {
		Expect(config.CreateContext("alpha", &config.Config{BkAPIURLTmpl: template})).To(Succeed())
		_, err := run("--dry-run", "skills", "search")
		Expect(err).To(MatchError(ContainSubstring("auth_required")))
		Expect(filepath.Join(dir, config.CurrentFileName)).NotTo(BeAnExistingFile())
	})

	It("allows normal execution with an explicit false value", func() {
		_, err := run("context", "init", "--bk_api_url_tmpl", template, "--dry-run=false")
		Expect(err).NotTo(HaveOccurred())
		Expect(config.ActiveContextName()).To(Equal("default"))
	})
})
