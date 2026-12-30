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
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

var _ = Describe("deployment safeguards", func() {
	var calls atomic.Int32
	BeforeEach(func() {
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
		GinkgoT().Setenv("BK_CLI_CONTEXT", "")
		Expect(os.Unsetenv("BK_CLI_CONTEXT")).To(Succeed())
		calls.Store(0)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusNoContent)
		}))
		DeferCleanup(server.Close)
		DeferCleanup(func() { rootContext = ""; rootDryRun = false })
		for _, name := range []string{"alpha", "beta"} {
			cfg := &config.Config{BkAPIURLTmpl: server.URL + "/" + name + "/{gateway_name}/"}
			Expect(config.CreateContext(name, cfg)).To(Succeed())
		}
	})

	run := func(args ...string) (string, error) {
		root := newRootCmd()
		var out bytes.Buffer
		root.SetOut(&out)
		err := executeRoot(root, args)
		return out.String(), err
	}

	DescribeTable(
		"rejects ambiguous deployment selectors before a request or state change",
		func(code string, args ...string) {
			out, err := run(args...)
			Expect(err).To(HaveOccurred())
			var cliErr *output.CLIError
			Expect(errors.As(err, &cliErr)).To(BeTrue())
			Expect(cliErr.Code).To(Equal(code))
			Expect(cliErr.ExitCode).To(Equal(1))
			Expect(out).To(BeEmpty())
			Expect(calls.Load()).To(BeZero())
			Expect(config.ActiveContextName()).To(BeEmpty())
		},
		Entry("raw", "invalid_stage", "api", "bk-demo", "GET", "/ping", "--stage="),
		Entry("yaml", "invalid_stage", "apigateway", "list_gateways", "--stage", "  ", "--dry-run"),
		Entry("Go", "invalid_stage", "cmdb", "search_business", "--stage", ""),
		Entry("option as stage", "invalid_stage", "api", "bk-demo", "POST", "/ping", "--stage", "--dry-run"),
		Entry("masked stage", "invalid_stage", "doctor", "--stage", "--dry-run", "--stage", "testing"),
		Entry(
			"masked context",
			"invalid_context",
			"context",
			"status",
			"--context",
			"--dry-run",
			"--context",
			"beta",
		),
		Entry("stage path", "invalid_stage", "doctor", "--stage=dev/other"),
		Entry("market", "invalid_stage", "skills", "search", "--stage", ""),
		Entry("doctor", "invalid_stage", "doctor", "--stage="),
		Entry("empty context", "invalid_context", "--context=", "context", "status"),
		Entry("ambiguous gateway", "config_error", "apigateway", "list_gateways", "--dry-run"),
		Entry("ambiguous login", "context_error", "auth", "login", "--access_token", "fake"),
		Entry("ambiguous status", "context_error", "context", "status"),
	)

	It("refuses empty process selection without overriding explicit flags", func() {
		Expect(config.SetActiveContext("alpha")).To(Succeed())
		GinkgoT().Setenv("BK_CLI_CONTEXT", "")
		for _, args := range [][]string{{"version"}, {"context", "list"}} {
			_, err := run(args...)
			Expect(err).NotTo(HaveOccurred())
		}
		_, err := run("context", "status")
		Expect(err).To(MatchError(ContainSubstring("BK_CLI_CONTEXT")))
		out, err := run("context", "status", "--context", "beta")
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(ContainSubstring("/beta/"))
	})

	It("prefers flag over process context over current without changing it", func() {
		Expect(config.SetActiveContext("alpha")).To(Succeed())
		GinkgoT().Setenv("BK_CLI_CONTEXT", "beta")
		out, err := run("context", "status")
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(ContainSubstring("/beta/"))
		out, err = run("context", "status", "--context", "alpha")
		Expect(err).NotTo(HaveOccurred())
		Expect(out).To(ContainSubstring("/alpha/"))
		Expect(config.ActiveContextName()).To(Equal("alpha"))
		GinkgoT().Setenv("BK_CLI_CONTEXT", "missing")
		_, err = run("context", "status")
		Expect(err).To(MatchError(ContainSubstring("missing")))
	})
})
