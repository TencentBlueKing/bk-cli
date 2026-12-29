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

package job

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

var _ = Describe("job +run-script", func() {
	const firstHost = `{"bk_host_id":9007199254740993,"bk_host_innerip":"10.0.0.1","bk_cloud_id":0}`
	const secondHost = `{"bk_host_id":102,"bk_host_innerip":"10.0.0.2","bk_cloud_id":27}`

	var cmdbPages map[int]string
	var jobReply string
	var jobStatus int
	var jobNetworkError bool
	var cmdbRequests chan recordedRequest
	var jobRequests chan recordedRequest

	BeforeEach(func() {
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
		cmdbPages = map[int]string{
			0: cmdbPage(2, firstHost),
			1: cmdbPage(2, secondHost),
		}
		jobReply = `{"result":true,"code":0,"data":{"job_instance_id":42}}`
		jobStatus = http.StatusOK
		jobNetworkError = false
		cmdbRequests = make(chan recordedRequest, 10)
		jobRequests = make(chan recordedRequest, 10)
	})

	run := func(dryRun bool, args ...string) (string, error) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer GinkgoRecover()
			raw, err := io.ReadAll(r.Body)
			Expect(err).NotTo(HaveOccurred())
			req := recordedRequest{
				method:  r.Method,
				path:    r.URL.Path,
				body:    string(raw),
				headers: r.Header.Clone(),
			}
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/list_hosts"):
				cmdbRequests <- req
				var body struct{ Page struct{ Start int } }
				Expect(json.Unmarshal(raw, &body)).To(Succeed())
				_, err = io.WriteString(w, cmdbPages[body.Page.Start])
			case strings.HasSuffix(r.URL.Path, "/fast_execute_script"):
				jobRequests <- req
				if jobNetworkError {
					conn, _, hijackErr := w.(http.Hijacker).Hijack()
					Expect(hijackErr).NotTo(HaveOccurred())
					Expect(conn.Close()).To(Succeed())
					return
				}
				w.Header().Set("Location", r.URL.Path)
				w.Header().Set("X-Bkapi-Request-Id", "test-job-request-id")
				w.WriteHeader(jobStatus)
				_, err = io.WriteString(w, jobReply)
			default:
				Fail("unexpected upstream request " + r.URL.Path)
			}
			Expect(err).NotTo(HaveOccurred())
		}))
		DeferCleanup(server.Close)
		Expect(systemtest.SetupTestContext(server.URL)).To(Succeed())
		cmd := NewRunScriptCmd(systemtest.BuildDeps(dryRun))
		var stdout, stderr bytes.Buffer
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SetArgs(append([]string{
			"--biz", "2", "--hosts", "10.0.0.1,27:10.0.0.2",
			"--script_content", "echo hello", "--script_param", "sensitive-argument",
			"--account_alias", "ops",
		}, args...))
		err := cmd.Execute()
		return stdout.String(), err
	}

	It("reads all matching pages and dispatches once with the exact host IDs", func() {
		stdout, err := run(
			false,
			"--yes",
			"--stage",
			"testing",
			"--header",
			"X-Run-Script:job-only",
			"--jq",
			".data.data.job_instance_id",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(stdout).To(Equal("42\n"))
		Expect(cmdbRequests).To(HaveLen(2))
		Expect(jobRequests).To(HaveLen(1))
		first, second := <-cmdbRequests, <-cmdbRequests
		Expect(first.method).To(Equal("POST"))
		Expect(first.path).To(Equal("/bk-cmdb/testing/api/v3/open/hosts/app/2/list_hosts"))
		Expect(first.body).To(ContainSubstring(`"sort":"bk_host_id"`))
		Expect(first.headers.Get("X-Run-Script")).To(BeEmpty())
		Expect(second.body).To(ContainSubstring(`"start":1`))
		job := <-jobRequests
		Expect(job.method).To(Equal("POST"))
		Expect(job.path).To(Equal("/bk-job/testing/api/v3/fast_execute_script"))
		Expect(job.headers.Get("X-Run-Script")).To(Equal("job-only"))
		Expect(job.headers.Get("Accept")).To(Equal("application/json"))
		Expect(job.body).To(ContainSubstring(`"account_alias":"ops"`))
		Expect(job.body).To(ContainSubstring(`"host_id_list":[9007199254740993,102]`))
		Expect(job.body).To(ContainSubstring(`"script_content":"ZWNobyBoZWxsbw=="`))
	})

	It("shows the planned lookup and pending submission without script material or HTTP requests", func() {
		stdout, err := run(true)
		Expect(err).NotTo(HaveOccurred())
		var env output.Envelope
		Expect(json.Unmarshal([]byte(stdout), &env)).To(Succeed())
		Expect(env.DryRun).To(BeTrue())
		Expect(env.Request.URL).To(HaveSuffix("/bk-cmdb/prod/api/v3/open/hosts/app/2/list_hosts"))
		Expect(stdout).To(ContainSubstring("resolve_hosts"))
		Expect(stdout).To(ContainSubstring("fast_execute_script"))
		Expect(stdout).To(ContainSubstring("host_id_list"))
		Expect(stdout).NotTo(ContainSubstring("echo hello"))
		Expect(stdout).NotTo(ContainSubstring("ZWNobyBoZWxsbw=="))
		Expect(stdout).NotTo(ContainSubstring("sensitive-argument"))
		Expect(stdout).NotTo(ContainSubstring("c2Vuc2l0aXZlLWFyZ3VtZW50"))
		Expect(cmdbRequests).To(BeEmpty())
		Expect(jobRequests).To(BeEmpty())
	})

	It("requires explicit confirmation before any HTTP request", func() {
		_, err := run(false)
		Expect(err).To(MatchError(ContainSubstring("confirmation_required")))
		Expect(cmdbRequests).To(BeEmpty())
		Expect(jobRequests).To(BeEmpty())
	})

	DescribeTable("validates local JOB arguments before any HTTP request",
		func(flag, value string) {
			_, err := run(false, "--yes", "--"+flag, value)
			Expect(err).To(MatchError(ContainSubstring(flag)))
			Expect(cmdbRequests).To(BeEmpty())
			Expect(jobRequests).To(BeEmpty())
		},
		Entry("invalid language", "script_language", "invalid"),
		Entry("blank account alias", "account_alias", "  "),
		Entry("zero timeout", "timeout", "0"),
	)

	DescribeTable("rejects per-step identity and tenant overrides",
		func(header string) {
			_, err := run(false, "--yes", "--header", header)
			Expect(err).To(MatchError(ContainSubstring("the shortcut uses one identity and tenant")))
			Expect(cmdbRequests).To(BeEmpty())
			Expect(jobRequests).To(BeEmpty())
		},
		Entry("Bearer auth", "authorization:test-only"),
		Entry("gateway auth", "x-bkapi-authorization:test-only"),
		Entry("tenant", "x-bk-tenant-id:test-only"),
	)

	DescribeTable("rejects network retry headers before querying CMDB",
		func(header string) {
			_, err := run(false, "--yes", "--header", header)
			Expect(err).To(MatchError(ContainSubstring("idempotency headers")))
			Expect(cmdbRequests).To(BeEmpty())
			Expect(jobRequests).To(BeEmpty())
		},
		Entry("idempotency key", "idempotency-key:test-only"),
		Entry("alternate idempotency key", "x-idempotency-key:test-only"),
	)

	DescribeTable(
		"stops when CMDB cannot resolve the exact set",
		func(reply, code string) {
			cmdbPages = map[int]string{0: reply}
			_, err := run(false, "--yes")
			Expect(err).To(MatchError(ContainSubstring(code)))
			Expect(jobRequests).To(BeEmpty())
		},
		Entry("missing host", cmdbPage(1, firstHost), "host_resolution_failed"),
		Entry(
			"wrong cloud",
			cmdbPage(2, firstHost, strings.ReplaceAll(secondHost, ":27", ":0")),
			"host_resolution_failed",
		),
		Entry(
			"two host IDs for the same IP and cloud",
			cmdbPage(2, firstHost, strings.ReplaceAll(firstHost, "9007199254740993", "42")),
			"host_resolution_failed",
		),
		Entry(
			"missing cloud ID",
			cmdbPage(1, strings.ReplaceAll(firstHost, `,"bk_cloud_id":0`, "")),
			"cmdb_lookup_failed",
		),
		Entry(
			"business failure with host rows",
			strings.Replace(cmdbPage(1, firstHost), `"result":true`, `"result":false`, 1),
			"cmdb_lookup_failed",
		),
	)

	It("rejects inconsistent counts across pages", func() {
		cmdbPages[1] = cmdbPage(3, secondHost)
		_, err := run(false, "--yes")
		Expect(err).To(MatchError(ContainSubstring("cmdb_lookup_failed")))
		Expect(jobRequests).To(BeEmpty())
	})

	DescribeTable(
		"does not replay a failed or uncertain JOB submission",
		func(reply string, status int, networkError bool, code string) {
			jobReply, jobStatus, jobNetworkError = reply, status, networkError
			_, err := run(false, "--yes")
			Expect(err).To(MatchError(ContainSubstring(code)))
			Expect(jobRequests).To(HaveLen(1))
		},
		Entry("business rejection", `{"result":false,"code":42}`, http.StatusOK, false, "job_submit_failed"),
		Entry(
			"missing task ID",
			`{"result":true,"code":0,"data":{}}`,
			http.StatusOK,
			false,
			"job_submit_unknown",
		),
		Entry("HTTP redirect", `{}`, http.StatusTemporaryRedirect, false, "job_submit_unknown"),
		Entry("transport failure", "", 0, true, "job_submit_unknown"),
	)
})

type recordedRequest struct {
	method  string
	path    string
	body    string
	headers http.Header
}

func cmdbPage(count int, rows ...string) string {
	return fmt.Sprintf(
		`{"result":true,"code":0,"data":{"count":%s,"info":[%s]}}`,
		strconv.Itoa(count),
		strings.Join(rows, ","),
	)
}
