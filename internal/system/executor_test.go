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

package system_test

import (
	"bytes"

	json "github.com/goccy/go-json"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/credential"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
)

var _ = Describe("YAML action execution", func() {
	const actionName = "devops.pipeline.inspect"
	var (
		catalog   *syslib.ActionCatalog
		action    *syslib.Action
		inputSpec *syslib.ActionInputSpec
		runtime   *syslib.Runtime
	)

	BeforeEach(func() {
		action = &syslib.Action{
			Name:         "inspect",
			Method:       "post",
			Path:         "/v1/{gateway_name}/items/{id}/",
			AuthConfig:   requiredAuthConfig(),
			BodyRequired: true,
			Params: []syslib.Param{
				{Name: "gateway_name", In: "path", Type: "string", Required: true},
				{Name: "id", In: "path", Type: "string", Required: true},
				{Name: "tag", In: "query", Type: "string", Default: "stable"},
				{Name: "limit", In: "query", Type: "int", Default: "10"},
				{Name: "fuzzy", In: "query", Type: "bool", Default: "true"},
				{Name: "details", In: "query", Type: "bool"},
				{Name: "X-Trace-Id", In: "header", Type: "string"},
			},
		}
		var err error
		inputSpec, err = syslib.BuildActionInputSpec(action)
		Expect(err).NotTo(HaveOccurred())
		catalog = syslib.NewActionCatalog()
		Expect(catalog.Add(actionName, "devops-pipeline", action, inputSpec)).To(Succeed())
		runtime = &syslib.Runtime{
			Config: &config.Config{
				BkAPIURLTmpl: "https://bkapi.example.com/api/{gateway_name}/",
				TenantID:     "tenant-1",
			},
			Credential: &credential.Credential{Type: credential.TypeAccessToken, AccessToken: "test-token"},
			DryRun:     true,
		}
	})

	DescribeTable(
		"builds the same request as the CLI",
		func(params map[string]any, flags map[string]string, expected map[string]any, stage string) {
			const body = `{"name":"demo"}`
			params["id"] = "path/with space"
			params["gateway_name"] = "bk-iam"

			cmd := buildNestedActionCmd(action)
			Expect(cmd.Flags().Set("id", "path/with space")).To(Succeed())
			Expect(cmd.Flags().Set("gateway_name", "bk-iam")).To(Succeed())
			for name, value := range flags {
				Expect(cmd.Flags().Set(name, value)).To(Succeed())
			}
			Expect(cmd.Flags().Set(syslib.ActionBodyFlagName, body)).To(Succeed())
			headers := []string{"X-Trace-Id:req-123", "X-Extra:second"}
			for _, header := range headers {
				Expect(cmd.Flags().Set(syslib.ActionHeaderFlagName, header)).To(Succeed())
			}
			var cli bytes.Buffer
			cmd.SetOut(&cli)
			cliStage := stage
			if cliStage == "" {
				cliStage = "prod"
			}
			Expect(
				syslib.RunAction(action, inputSpec, "devops-pipeline", cmd, runtime, cliStage),
			).To(
				Succeed(),
			)

			var result *syslib.RequestResult
			stdout, err := captureStdout(func() error {
				var runErr error
				result, runErr = catalog.Call(runtime, actionName, syslib.ActionInput{
					Params: params, Body: body, Headers: headers, Stage: stage,
				})
				return runErr
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(stdout).To(BeEmpty())
			raw, err := json.Marshal(result.Envelope)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).To(MatchJSON(cli.String()))
			Expect(result.DryRunRequest.URL).To(Equal(
				"https://bkapi.example.com/api/devops-pipeline/" + cliStage + "/v1/bk-iam/items/path%2Fwith%20space/",
			))
			Expect(result.DryRunRequest.Method).To(Equal("POST"))
			Expect(
				result.DryRunRequest.Headers,
			).To(
				HaveKeyWithValue("X-Bkapi-Authorization", "{...redacted...}"),
			)
			Expect(result.DryRunRequest.Headers).To(HaveKeyWithValue("X-Bk-Tenant-Id", "tenant-1"))
			actual, err := json.Marshal(result.DryRunRequest.Params)
			Expect(err).NotTo(HaveOccurred())
			expectedJSON, err := json.Marshal(expected)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(actual)).To(MatchJSON(string(expectedJSON)))
		},
		Entry(
			"omitted values",
			map[string]any{},
			map[string]string{},
			map[string]any{"tag": "stable", "fuzzy": true},
			"",
		),
		Entry("explicit zero and false",
			map[string]any{"limit": 0, "fuzzy": false, "details": false, "tag": ""},
			map[string]string{"limit": "0", "fuzzy": "false", "details": "false", "tag": ""},
			map[string]any{"limit": 0, "fuzzy": false, "details": false},
			"testing",
		),
	)

	DescribeTable("returns invalid input to the caller without printing it",
		func(name string, input syslib.ActionInput, message string) {
			stderr, err := captureStderr(func() error {
				result, callErr := catalog.Call(runtime, name, input)
				Expect(result).To(BeNil())
				return callErr
			})
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(stderr).To(BeEmpty())
		},
		Entry("an unregistered path", "pipeline.inspect", syslib.ActionInput{}, "unknown YAML action"),
		Entry("missing required body", actionName, syslib.ActionInput{Body: "  "}, "body"),
		Entry("missing required parameter", actionName, syslib.ActionInput{Body: "{}"}, "gateway_name"),
		Entry("unchecked gateway path", actionName, syslib.ActionInput{
			Body: "{}", Params: map[string]any{"gateway_name": "bk-iam/extra", "id": "123"},
		}, "gateway_name"),
		Entry("invalid numeric type", actionName, syslib.ActionInput{
			Body: "{}", Params: map[string]any{"gateway_name": "bk-iam", "id": "123", "limit": "10"},
		}, "limit"),
		Entry("a header passed as a query parameter", actionName, syslib.ActionInput{
			Body:   "{}",
			Params: map[string]any{"gateway_name": "bk-iam", "id": "123", "X-Trace-Id": "example"},
		}, "X-Trace-Id"),
	)

	It("rejects duplicate keys and tracks available actions by full path", func() {
		Expect(catalog.Has(actionName)).To(BeTrue())
		Expect(catalog.Has("pipeline.inspect")).To(BeFalse())
		Expect(
			catalog.Add(actionName, "devops-pipeline", action, inputSpec),
		).To(
			MatchError(ContainSubstring("already")),
		)
	})
})
