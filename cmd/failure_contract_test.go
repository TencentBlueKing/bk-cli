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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

var _ = Describe("command output failures", func() {
	It("classifies a failed stdout write as a system error", func() {
		file, err := os.CreateTemp(GinkgoT().TempDir(), "closed")
		Expect(err).NotTo(HaveOccurred())
		Expect(file.Close()).To(Succeed())
		root := newRootCmd()
		root.SetOut(file)
		err = executeRoot(root, []string{"version"})
		Expect(err).To(MatchError(ContainSubstring("output_error")))
		Expect(err.(*output.CLIError).ExitCode).To(Equal(output.ExitCodeSystemError))
	})
})

var _ = Describe("gateway failure contract", func() {
	var calls atomic.Int32
	var stdout, stderr bytes.Buffer

	BeforeEach(func() {
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
		calls.Store(0)
		stdout.Reset()
		stderr.Reset()
	})

	run := func(handler http.HandlerFunc, args ...string) error {
		server := httptest.NewServer(handler)
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		root := newRootCmd()
		root.SetOut(&stdout)
		root.SetErr(&stderr)
		return executeRoot(root, append(args, "--jq", "empty"))
	}

	denied := func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("X-Request-Id", "denied-1")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"result":false,"message":"no access"}`)
	}

	DescribeTable("keeps an HTTP failure intact on stdout despite --jq empty", func(command string) {
		Expect(run(denied, strings.Fields(command)...)).To(Succeed())
		Expect(calls.Load()).To(Equal(int32(1)))
		Expect(stderr.Len()).To(BeZero())
		var env output.Envelope
		Expect(json.Unmarshal(stdout.Bytes(), &env)).To(Succeed())
		Expect(env.OK).To(BeFalse())
		Expect(env.Status).To(Equal(http.StatusForbidden))
		Expect(env.Headers).To(HaveKeyWithValue("X-Request-Id", "denied-1"))
		Expect(env.Data).To(Equal(map[string]any{"result": false, "message": "no access"}))
	},
		Entry("raw", "api bk-demo GET /items/"),
		Entry("YAML", "apigateway list_gateways"),
		Entry("Go with local metadata", "apigateway demo_action"),
		Entry("Go with list normalization", "cmdb find_host_biz_relations --bk_host_ids 1"),
		Entry("paginated Go", "cmdb list_biz_hosts_all --bk_biz_id 2"),
	)

	It("stops before consuming a failed page even if it looks like a full page", func() {
		err := run(func(w http.ResponseWriter, _ *http.Request) {
			switch calls.Add(1) {
			case 1:
				_, _ = io.WriteString(w, `{"count":3,"info":[{"bk_host_id":1}]}`)
			case 2:
				w.Header().Set("X-Request-Id", "failed-2")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = io.WriteString(
					w,
					`{"count":3,"info":[{"bk_host_id":2}],"message":"failed page"}`,
				)
			default:
				_, _ = io.WriteString(w, `{"count":3,"info":[]}`)
			}
		}, "cmdb", "list_biz_hosts_all", "--bk_biz_id", "2", "--page_limit", "1")
		Expect(err).NotTo(HaveOccurred())
		Expect(calls.Load()).To(Equal(int32(2)))
		Expect(stderr.Len()).To(BeZero())
		var env output.Envelope
		Expect(json.Unmarshal(stdout.Bytes(), &env)).To(Succeed())
		Expect(env.OK).To(BeFalse())
		Expect(env.Status).To(Equal(http.StatusInternalServerError))
		Expect(env.Headers).To(HaveKeyWithValue("X-Request-Id", "failed-2"))
		Expect(env.Data).To(HaveKeyWithValue("message", "failed page"))
	})

	It("keeps the failing status without echoing a rejected Monitor configuration", func() {
		err := run(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"message":"sensitive response"}`)
		}, "monitor", "dashboard", "create_dashboard", "--confirm", "--body",
			`{"bk_biz_id":"2","configs":{"grafana/demo.json":"{}"}}`)
		Expect(err).To(HaveOccurred())
		Expect(err.(*output.CLIError).ExitCode).To(Equal(output.ExitCodeSystemError))
		Expect(calls.Load()).To(Equal(int32(1)))
		Expect(stdout.Len()).To(BeZero())
		Expect(stderr.String()).NotTo(ContainSubstring("sensitive response"))
		var env output.Envelope
		Expect(json.Unmarshal(stderr.Bytes(), &env)).To(Succeed())
		Expect(env.Error.Code).To(Equal("configuration_result_unknown"))
		Expect(env.Status).To(Equal(http.StatusServiceUnavailable))
	})

	It("keeps Monitor's classified error on stderr with HTTP status and request ID", func() {
		err := run(
			denied,
			"monitor",
			"metric",
			"execute_range_query",
			"--bk_biz_id",
			"2",
			"--promql",
			"up",
			"--since",
			"15m",
		)
		Expect(err).To(HaveOccurred())
		Expect(err.(*output.CLIError).ExitCode).To(Equal(output.ExitCodeUserError))
		Expect(calls.Load()).To(Equal(int32(1)))
		Expect(stdout.Len()).To(BeZero())
		var env output.Envelope
		Expect(json.Unmarshal(stderr.Bytes(), &env)).To(Succeed())
		Expect(env.OK).To(BeFalse())
		Expect(env.Error.Code).To(Equal("permission_denied"))
		Expect(env.Status).To(Equal(http.StatusForbidden))
		Expect(env.Data).To(HaveKeyWithValue("request_id", "denied-1"))
	})
})
