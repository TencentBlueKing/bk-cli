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

package systemcmd

import (
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("systemcmd parser helpers", func() {
	It("preserves nested JSON numbers when composing a request from flags", func() {
		value, err := ParseJSONObjectFlag("target_server", `{"host_id_list":[9007199254740993,1.2300,3e+08]}`)

		Expect(err).NotTo(HaveOccurred())
		Expect(value).To(Equal(map[string]any{
			"host_id_list": []any{
				json.Number("9007199254740993"),
				json.Number("1.2300"),
				json.Number("3e+08"),
			},
		}))
	})

	It("rejects trailing JSON or garbage after an object", func() {
		for _, raw := range []string{`{} {}`, `{} null`, `{} trailing`} {
			_, err := ParseJSONObjectFlag("target_server", raw)
			Expect(err).To(MatchError("invalid_argument: target_server must be a valid JSON object"), raw)
		}
	})

	It("rejects non-object JSON flag values", func() {
		_, err := ParseJSONObjectFlag("target_server", `["bad"]`)

		Expect(err).To(MatchError("invalid_argument: target_server must be a JSON object"))
	})
})
