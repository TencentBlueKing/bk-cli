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

package mcpclient_test

import (
	"context"
	"encoding/json"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

var _ = Describe("Tool response validation", func() {
	DescribeTable(
		"reports an unknown execution state for an invalid response",
		func(reply fakeReply) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			fake := newFakeServer()
			DeferCleanup(fake.Close)
			fake.Handle = func(method string, _ json.RawMessage) fakeReply {
				if method == "tools/call" {
					return reply
				}
				return fakeReply{}
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			outcome, err := session.CallTool(ctx, "echo", nil)
			expectError(err, mcpclient.CodeProtocolError)
			Expect(outcome.ExecutionUnknown).To(BeTrue())
			Expect(fake.Count("tools/call")).To(Equal(1))
		},
		Entry("legacy structured null", fakeReply{Result: `{"structuredContent":null}`}),
		Entry("legacy structured array", fakeReply{Result: `{"content":[],"structuredContent":[]}`}),
		Entry("null content block", fakeReply{Result: `{"content":[null]}`}),
		Entry("text block without text", fakeReply{Result: `{"content":[{"type":"text"}]}`}),
		Entry(
			"image block without data",
			fakeReply{Result: `{"content":[{"type":"image","mimeType":"image/png"}]}`},
		),
		Entry("malformed audio data", fakeReply{
			Result: `{"content":[{"type":"audio","mimeType":"audio/wav","data":"not base64"}]}`,
		}),
		Entry(
			"resource link without name",
			fakeReply{Result: `{"content":[{"type":"resource_link","uri":"test://one"}]}`},
		),
		Entry(
			"resource without text or blob",
			fakeReply{Result: `{"content":[{"type":"resource","resource":{"uri":"test://one"}}]}`},
		),
		Entry("null result type", fakeReply{Result: `{"resultType":null}`}),
		Entry("unrecognized result type", fakeReply{Result: `{"resultType":"pending","content":[]}`}),
		Entry("empty task", fakeReply{Result: `{"task":{}}`}),
		Entry("empty task ID", fakeReply{Result: `{"taskId":"  ","content":[]}`}),
		Entry(
			"request state without result type",
			fakeReply{Result: `{"requestState":"pending","content":[]}`},
		),
		Entry("malformed input request", fakeReply{
			Result: `{"resultType":"input_required","inputRequests":{"request":null}}`,
		}),
		Entry("incomplete error", fakeReply{Error: `{}`}),
		Entry("string error code", fakeReply{Error: `{"code":"unknown","message":"invalid"}`}),
		Entry("fractional error code", fakeReply{Error: `{"code":-1.5,"message":"invalid"}`}),
		Entry("invalid error message", fakeReply{Error: `{"code":-32602,"message":null}`}),
		Entry("both error and result", fakeReply{
			RawSSE: "data: " + `{"jsonrpc":"2.0","id":{{id}},"error":{"code":-32602,"message":"invalid"},` +
				`"result":{"content":[]}}` + "\n\n",
		}),
		Entry("wrong JSON-RPC version", fakeReply{
			RawSSE: "data: " + `{"jsonrpc":"1.0","id":{{id}},"result":{"content":[]}}` + "\n\n",
		}),
	)

	It("preserves modern structured null as an explicit result", func(ctx SpecContext) {
		fake := newFakeServer()
		DeferCleanup(fake.Close)
		fake.Handle = func(method string, _ json.RawMessage) fakeReply {
			switch method {
			case "server/discover":
				return fakeReply{
					Result: `{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}}}`,
				}
			case "tools/call":
				return fakeReply{
					Result: `{"resultType":"complete","content":[],"structuredContent":null}`,
				}
			}
			return fakeReply{}
		}
		session := connect(ctx, loadServer(fake.URL, ""))
		Expect(session.Connect(ctx)).To(Succeed())
		Expect(session.ProtocolVersion()).To(Equal("2026-07-28"))
		outcome, err := session.CallTool(ctx, "echo", nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(outcome.Result).To(HaveKeyWithValue("structuredContent", BeNil()))
		Expect(outcome.ExecutionUnknown).To(BeFalse())
		Expect(fake.Count("tools/call")).To(Equal(1))
	}, SpecTimeout(3*time.Second))
})
