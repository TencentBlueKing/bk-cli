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

package requestexec

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/api"
)

var _ = Describe("raw response handling", func() {
	BeforeEach(func() {
		dir, err := os.MkdirTemp("", "raw-response-*")
		Expect(err).NotTo(HaveOccurred())
		old := os.Getenv("BK_CLI_CONFIG_DIR")
		Expect(os.Setenv("BK_CLI_CONFIG_DIR", dir)).To(Succeed())
		DeferCleanup(func() { _ = os.Setenv("BK_CLI_CONFIG_DIR", old); _ = os.RemoveAll(dir) })
	})
	It("preserves trace headers, skips callbacks for failures/dry-run, and propagates callback errors", func() {
		status := 200
		requests := 0
		calls := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			w.Header().Set("X-Request-Id", "trace")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"upstream"}`))
		}))
		DeferCleanup(server.Close)
		writeRequestExecContext("default", server.URL, true)
		runtime, err := ResolveRuntime("", false, false)
		Expect(err).NotTo(HaveOccurred())
		sentinel := errors.New("consumer failed")
		spec := RequestSpec{
			GatewayName: "bk-apigateway",
			Method:      "GET",
			Path:        "/download",
			AuthConfig:  &api.AuthRequirements{AppVerifiedRequired: true},
			HandleResponse: func(resp *http.Response) (any, error) {
				calls++
				b, err := io.ReadAll(resp.Body)
				return string(b), err
			},
		}
		result, err := ExecuteRequest(runtime, spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Envelope.Data).To(Equal(`{"error":"upstream"}`))
		Expect(result.Envelope.Headers["X-Request-Id"]).To(Equal("trace"))
		status = 404
		result, err = ExecuteRequest(runtime, spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Envelope.OK).To(BeFalse())
		Expect(result.Envelope.Data).To(HaveKeyWithValue("error", "upstream"))
		Expect(calls).To(Equal(1))
		runtime.DryRun = true
		_, err = ExecuteRequest(runtime, spec)
		Expect(err).NotTo(HaveOccurred())
		Expect(requests).To(Equal(2))
		Expect(calls).To(Equal(1))
		runtime.DryRun = false
		status = 200
		spec.HandleResponse = func(*http.Response) (any, error) { return nil, sentinel }
		_, err = ExecuteRequest(runtime, spec)
		Expect(err).To(MatchError(sentinel))
	})
	It("does not follow raw download redirects with credentials", func() {
		followed := false
		other := httptest.NewServer(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed = true }),
		)
		DeferCleanup(other.Close)
		server := httptest.NewServer(
			http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, http.StatusFound) },
			),
		)
		DeferCleanup(server.Close)
		writeRequestExecContext("default", server.URL, true)
		runtime, err := ResolveRuntime("", false, false)
		Expect(err).NotTo(HaveOccurred())
		result, err := ExecuteRequest(
			runtime,
			RequestSpec{
				GatewayName:    "bk-apigateway",
				Method:         "GET",
				Path:           "/download",
				AuthConfig:     &api.AuthRequirements{AppVerifiedRequired: true},
				HandleResponse: func(*http.Response) (any, error) { Fail("unexpected callback"); return nil, nil },
			},
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Envelope.Status).To(Equal(302))
		Expect(followed).To(BeFalse())
		Expect(strings.Contains(result.Envelope.Data.(string), other.URL)).To(BeTrue())
	})
})
