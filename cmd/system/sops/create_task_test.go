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

package sops

import (
	"os"
	"strconv"

	json "github.com/goccy/go-json"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	systemtest "github.com/TencentBlueKing/bk-cli/cmd/system/testutil"
)

var _ = Describe("sops create_task", func() {
	var tmpDir string

	BeforeEach(func() {
		var err error
		tmpDir, err = os.MkdirTemp("", "bk-cli-sops-create-task-*")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Setenv("BK_CLI_CONFIG_DIR", tmpDir)).To(Succeed())
	})

	AfterEach(func() {
		Expect(os.Unsetenv("BK_CLI_CONFIG_DIR")).To(Succeed())
		Expect(os.RemoveAll(tmpDir)).To(Succeed())
	})

	It("encodes constants as a nested JSON object", func() {
		Expect(systemtest.SetupTestContext("https://bkapi.example.com/api")).To(Succeed())

		cmd := newCreateTaskCmd(systemtest.BuildDeps(true))
		Expect(cmd.Flags().Set("bk_biz_id", "2")).To(Succeed())
		Expect(cmd.Flags().Set("template_id", "100")).To(Succeed())
		Expect(cmd.Flags().Set("name", "deploy")).To(Succeed())
		Expect(cmd.Flags().Set("constants", `{"${key}":"value"}`)).To(Succeed())

		stdout, err := systemtest.CaptureCommandStdout(func() error {
			return cmd.RunE(cmd, nil)
		})
		Expect(err).NotTo(HaveOccurred())

		var env map[string]any
		Expect(json.Unmarshal([]byte(stdout), &env)).To(Succeed())

		request := env["request"].(map[string]any)
		body := request["body"].(map[string]any)
		Expect(body).To(HaveKeyWithValue("name", "deploy"))
		Expect(body).To(HaveKeyWithValue("flow_type", "common"))
		Expect(body).To(HaveKeyWithValue("constants", map[string]any{
			"${key}": "value",
		}))
	})

	It("rejects constants that are not a JSON object", func() {
		_, err := buildCreateTaskBody("", "deploy", `["bad"]`, "", "")
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("constants"))
	})
})

var _ = Describe("SOPS request validation", func() {
	It("accepts scheme keys, numeric IDs and arrays without rounding large IDs", func() {
		for _, id := range []string{"12", "team-A", `[9007199254740993,"team-A"]`} {
			body, err := buildCreateTaskBody("", "deploy", "", "common", id)
			Expect(err).NotTo(HaveOccurred())
			Expect(body).To(ContainSubstring(id))
			Expect(body).To(ContainSubstring(`"template_source":"common"`))
		}
	})
	It("rejects invalid IDs and template sources", func() {
		for _, input := range []string{"-1", "0", "[", "[]", "[false]", `[""]`, "[1.5]", "{}"} {
			_, err := buildCreateTaskBody("", "deploy", "", "business", input)
			Expect(err).To(HaveOccurred(), input)
		}
		_, err := buildCreateTaskBody("", "deploy", "", "invalid", "")
		Expect(err).To(HaveOccurred())
	})
	It("compares numeric and named schemes without losing integer precision", func() {
		for _, value := range []string{`[12,12]`, `[12,"12"]`, `["012",12]`, `["x","x"]`, `[12,"１２"]`, `["٠١٢","１２"]`, `["０1２",12]`} {
			_, err := buildCreateTaskBody("", "deploy", "", "project", value)
			Expect(err).To(MatchError(ContainSubstring("duplicate")), value)
		}
		const ids = `[9007199254740992,9007199254740993,"release","a１２","a12"]`
		body, err := buildCreateTaskBody("", "deploy", "", "project", ids)
		Expect(err).NotTo(HaveOccurred())
		Expect(body).To(ContainSubstring(ids))
		Expect(body).To(ContainSubstring(`"template_source":"project"`))
	})
	It("checks the selected nodes against the execution scheme", func() {
		for _, key := range []string{"execute_task_nodes_id", "exclude_task_nodes_id"} {
			fields := map[string]any{"name": "t", "template_schemes_id": "team-A", key: []any{"optional"}}
			Expect(validateBody("create_task", fields)).To(MatchError(ContainSubstring(key)))
			fields[key] = []any{}
			Expect(validateBody("create_task", fields)).To(Succeed())
		}
	})
	It("rejects empty, oversized or malformed batches", func() {
		ids := make([]any, 51)
		for i := range ids {
			ids[i] = json.Number(strconv.Itoa(i + 1))
		}
		for _, value := range []any{nil, ids, []any{}, []any{json.Number("0")}, []any{"wrong"}} {
			Expect(
				validateBody("get_tasks_status", map[string]any{"task_id_list": value}),
			).To(
				HaveOccurred(),
			)
		}
		Expect(validateBody("get_tasks_status", map[string]any{"task_id_list": ids[:50]})).To(Succeed())
	})
	DescribeTable("rejects unsafe or incomplete writes", func(action, raw string) {
		var fields map[string]any
		Expect(decodeInput(raw, &fields)).To(BeTrue())
		Expect(validateBody(action, fields)).To(HaveOccurred())
	},
		Entry("fractional batch ID", "get_tasks_status", `{"task_id_list":[1.1]}`),
		Entry("exponent below one", "get_tasks_status", `{"task_id_list":[1e-1]}`),
		Entry("out of range", "get_tasks_status", `{"task_id_list":[9223372036854775808.0]}`),
		Entry("rounded fraction", "get_tasks_status", `{"task_id_list":[9007199254740992.1]}`),
		Entry("zero batch ID", "get_tasks_status", `{"task_id_list":[0.0]}`),
		Entry("Unicode scheme ID", "create_task", `{"name":"demo","template_schemes_id":[12,"０１２"]}`),
		Entry("all-zero scheme", "create_task", `{"name":"demo","template_schemes_id":"００"}`),
		Entry("string boolean", "set_periodic_task_enabled", `{"enabled":"false"}`),
		Entry("empty schedule", "modify_cron_for_periodic_task", `{"cron":{}}`),
		Entry("missing constants", "modify_constants_for_task", `{}`),
		Entry("missing name", "create_periodic_task", `{"cron":{"minute":"0"}}`),
		Entry("invalid scope", "operate_node", `{"scope":"unknown","node_id":"n","action":"retry"}`),
		Entry("missing branch", "operate_node", `{"node_id":"n","action":"skip_exg"}`),
		Entry("invalid scheme", "create_template_scheme", `{"name":"x","data":"not a list"}`),
		Entry("empty scheme", "create_template_scheme", `{"name":"x","data":[]}`),
		Entry("encoded empty scheme", "create_template_scheme", `{"name":"x","data":"[]"}`),
		Entry("duplicate scheme keys", "create_task", `{"name":"x","template_schemes_id":["x","x"]}`),
		Entry("duplicate numeric schemes", "create_task", `{"name":"x","template_schemes_id":[12,"012"]}`),
		Entry("invalid node inputs", "operate_node", `{"node_id":"n","action":"retry","inputs":[]}`),
		Entry("invalid node data", "operate_node", `{"node_id":"n","action":"callback","data":null}`),
		Entry("task-only template source", "create_periodic_task",
			`{"name":"x","cron":{"hour":"1"},"template_source":"onetime"}`),
		Entry("missing pipeline", "create_template", `{"name":"x"}`),
	)
})
