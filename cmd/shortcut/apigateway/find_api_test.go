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

package apigateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
	"github.com/TencentBlueKing/bk-cli/internal/output"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
)

const gatewayListPath = "/bk-apigateway/prod/api/v2/open/gateways/"

type discoveryRequest struct {
	path  string
	query url.Values
}

var _ = Describe("apigateway +find-api", func() {
	var (
		actions *syslib.ActionCatalog
		routes  map[string]string
		mu      sync.Mutex
		calls   []discoveryRequest
	)

	BeforeEach(func() {
		GinkgoT().Setenv("BK_CLI_CONFIG_DIR", GinkgoT().TempDir())
		sys, err := syslib.LoadSystemFromFS(os.DirFS("../../system/apigateway"), "actions.yaml")
		Expect(err).NotTo(HaveOccurred())
		actions = syslib.NewActionCatalog()
		for i := range sys.Actions {
			action := &sys.Actions[i]
			spec, err := syslib.BuildActionInputSpec(action)
			Expect(err).NotTo(HaveOccurred())
			Expect(actions.Add(sys.Name+"."+action.Name, sys.GatewayName, action, spec)).To(Succeed())
		}
		calls = nil
		routes = make(map[string]string)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, discoveryRequest{path: r.URL.Path, query: r.URL.Query()})
			if body, ok := routes[r.URL.Path]; ok {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprint(w, body)
				return
			}
			if r.URL.Path == gatewayListPath+"bk-iam/resources/draft/" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusForbidden)
		}))
		DeferCleanup(server.Close)
		Expect(testutil.SetupTestContext(server.URL)).To(Succeed())
	})

	addRoute := func(path, body string) {
		mu.Lock()
		defer mu.Unlock()
		routes[path] = body
	}

	requests := func() []discoveryRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]discoveryRequest(nil), calls...)
	}

	execute := func(dryRun bool, args ...string) (string, error) {
		GinkgoHelper()
		var stdout bytes.Buffer
		cmd := NewFindAPICmd(testutil.BuildDeps(dryRun), actions)
		cmd.SilenceErrors = true
		cmd.SilenceUsage = true
		cmd.SetArgs(args)
		cmd.SetOut(&stdout)
		err := cmd.Execute()
		return stdout.String(), err
	}

	resultData := func(stdout string) map[string]any {
		GinkgoHelper()
		var env output.Envelope
		Expect(json.Unmarshal([]byte(stdout), &env)).To(Succeed())
		Expect(env.OK).To(BeTrue())
		data, ok := env.Data.(map[string]any)
		Expect(ok).To(BeTrue())
		return data
	}

	It("returns released details and a dry-run template for a unique result", func() {
		list := gatewayListPath + "bk-iam/resources/"
		addRoute(list, `{"data":[{"name":"list_systems","description":"List systems"}]}`)
		addRoute(list+"list_systems/", `{"data":{"name":"list_systems","method":"GET",`+
			`"path":"/v1/system/{id}/","schema":{"openapi":"3.0.3"},"auth_config":{"app_verified_required":true}}}`)

		stdout, err := execute(false, "--gateway", "bk-iam", "--keyword", "system", "--stage_name", "testing",
			"--emit-call", "--header", "X-Trace:example")
		Expect(err).NotTo(HaveOccurred())
		data := resultData(stdout)
		Expect(data).To(HaveKeyWithValue("complete", true))
		Expect(data["detail"]).To(HaveKeyWithValue("method", "GET"))
		call, ok := data["call"].(string)
		Expect(ok).To(BeTrue())
		Expect(call).To(ContainSubstring("bk-cli api"))
		Expect(call).To(ContainSubstring("--stage='testing'"))
		Expect(call).To(ContainSubstring("--path"))
		Expect(call).To(HaveSuffix("--dry-run"))
		Expect(call).NotTo(ContainSubstring("X-Trace"))
		Expect(requests()).To(HaveLen(2))
		Expect(requests()[0].query.Get("keyword")).To(Equal("system"))
		Expect(requests()[1].query.Get("stage_name")).To(Equal("testing"))
	})

	It(
		"enumerates gateways independently of the resource keyword and does not pick among multiple matches",
		func() {
			addRoute(gatewayListPath, `{"data":[{"name":"bk-iam"},{"name":"bk-other"}]}`)
			addRoute(gatewayListPath+"bk-iam/resources/", `{"data":[{"name":"list_systems"}]}`)
			addRoute(gatewayListPath+"bk-other/resources/", `{"data":[{"name":"get_system"}]}`)

			stdout, err := execute(false, "--keyword", "system", "--emit-call")
			Expect(err).NotTo(HaveOccurred())
			data := resultData(stdout)
			Expect(data).To(HaveKeyWithValue("complete", true))
			Expect(data["candidates"]).To(HaveLen(2))
			Expect(data).NotTo(HaveKey("detail"))
			Expect(data).NotTo(HaveKey("call"))
			Expect(requests()).To(HaveLen(3))
			Expect(requests()[0].path).To(Equal(gatewayListPath))
			Expect(requests()[0].query).NotTo(HaveKey("keyword"))
		},
	)

	It("leaves a match unresolved when the gateway scan reaches its limit", func() {
		gateways := make([]map[string]string, 21)
		for i := range gateways {
			gateway := fmt.Sprintf("gateway-%02d", i)
			gateways[i] = map[string]string{"name": gateway}
			addRoute(gatewayListPath+gateway+"/resources/", `{"data":[]}`)
		}
		addRoute(gatewayListPath+"gateway-00/resources/", `{"data":[{"name":"get_system"}]}`)
		raw, err := json.Marshal(map[string]any{"data": gateways})
		Expect(err).NotTo(HaveOccurred())
		addRoute(gatewayListPath, string(raw))

		stdout, err := execute(false, "--keyword", "system", "--emit-call")
		Expect(err).NotTo(HaveOccurred())
		data := resultData(stdout)
		Expect(data).To(HaveKeyWithValue("complete", false))
		Expect(data["candidates"]).To(HaveLen(1))
		Expect(data).NotTo(HaveKey("detail"))
		Expect(data).NotTo(HaveKey("call"))
		Expect(requests()).To(HaveLen(21))
	})

	It("previews the first request and dependent steps offline", func() {
		stdout, err := execute(true, "--gateway", "bk-iam", "--keyword", "system", "--emit-call")
		Expect(err).NotTo(HaveOccurred())
		var env output.Envelope
		Expect(json.Unmarshal([]byte(stdout), &env)).To(Succeed())
		Expect(env.DryRun).To(BeTrue())
		Expect(env.Request).NotTo(BeNil())
		Expect(env.Request.URL).To(HaveSuffix(gatewayListPath + "bk-iam/resources/"))
		Expect(resultData(stdout)["steps"]).To(HaveLen(2))
		Expect(requests()).To(BeEmpty())
	})

	It("applies projection only to the completed result", func() {
		addRoute(gatewayListPath+"bk-iam/resources/", `{"data":[]}`)
		stdout, err := execute(false, "--gateway", "bk-iam", "--keyword", "system", "--jq", ".data.candidates")
		Expect(err).NotTo(HaveOccurred())
		Expect(stdout).To(Equal("[]\n"))
	})

	It("keeps an unpublished candidate when its released detail is missing", func() {
		addRoute(gatewayListPath+"bk-iam/resources/", `{"data":[{"name":"draft"}]}`)
		stdout, err := execute(false, "--gateway", "bk-iam", "--keyword", "draft", "--emit-call")
		Expect(err).NotTo(HaveOccurred())
		data := resultData(stdout)
		Expect(data["complete"]).To(BeTrue())
		Expect(data["candidates"]).To(HaveLen(1))
		Expect(data["detail_unavailable"]).To(Equal("not_found_in_stage"))
		Expect(data).NotTo(HaveKey("detail"))
		Expect(data).NotTo(HaveKey("call"))
	})

	It("does not treat a detail permission failure as missing release data", func() {
		addRoute(gatewayListPath+"bk-iam/resources/", `{"data":[{"name":"restricted"}]}`)
		_, err := execute(false, "--gateway", "bk-iam", "--keyword", "restricted")
		Expect(err).To(MatchError(ContainSubstring("HTTP 403")))
	})

	It("preserves details when no concrete request method is available", func() {
		list := gatewayListPath + "bk-iam/resources/"
		addRoute(list, `{"data":[{"name":"list_systems"}]}`)
		addRoute(list+"list_systems/", `{"data":{"name":"list_systems","method":"ANY","path":"/v1/system/"}}`)

		stdout, err := execute(false, "--gateway", "bk-iam", "--keyword", "system", "--emit-call")
		Expect(err).NotTo(HaveOccurred())
		data := resultData(stdout)
		Expect(data["detail"]).To(HaveKeyWithValue("method", "ANY"))
		Expect(data).To(HaveKey("call_unavailable"))
		Expect(data).NotTo(HaveKey("call"))
	})

	It("rejects a business error even on HTTP 200 and does not request detail", func() {
		addRoute(gatewayListPath+"bk-iam/resources/", `{"code":1000,"data":[{"name":"get_system"}]}`)
		stdout, err := execute(false, "--gateway", "bk-iam", "--keyword", "system", "--emit-call")
		Expect(err).To(MatchError(ContainSubstring("upstream_business_error")))
		Expect(stdout).To(BeEmpty())
		Expect(requests()).To(HaveLen(1))
	})

	It("fails when the discovery endpoint denies access", func() {
		stdout, err := execute(false, "--gateway", "bk-iam", "--keyword", "system", "--emit-call")
		Expect(err).To(MatchError(ContainSubstring("HTTP 403")))
		Expect(stdout).To(BeEmpty())
		Expect(requests()).To(HaveLen(1))
	})

	It("rejects blank keywords before contacting the gateway", func() {
		_, err := execute(false, "--gateway", "bk-iam", "--keyword", " ")
		Expect(err).To(MatchError(ContainSubstring("--keyword")))
		Expect(requests()).To(BeEmpty())
	})
})

var _ = Describe("API call template", func() {
	It("quotes a path containing shell metacharacters", func() {
		call, reason := apiCallTemplate("default", "bk-iam", "prod", map[string]any{
			"method": "GET",
			"path":   "/v1/example';$HOME/",
		})
		Expect(reason).To(BeEmpty())
		Expect(call).To(Equal(`bk-cli api 'bk-iam' GET '/v1/example'"'"';$HOME/' ` +
			`--context='default' --stage='prod' --dry-run`))
	})
})
