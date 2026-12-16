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
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

// loadServer writes a one-server configuration pointing at url.
func loadServer(url, headers string) *mcpclient.Server {
	dir := GinkgoT().TempDir()
	path := filepath.Join(dir, "mcp.json")
	if headers == "" {
		headers = "{}"
	}
	content := fmt.Sprintf(`{"mcpServers":{"test":{"type":"http","url":%q,"headers":%s}}}`, url, headers)
	Expect(os.WriteFile(path, []byte(content), 0o600)).To(Succeed())
	cfg, err := mcpclient.LoadConfig(path)
	Expect(err).NotTo(HaveOccurred())
	server, err := cfg.Server("test")
	Expect(err).NotTo(HaveOccurred())
	return server
}

func connect(ctx context.Context, server *mcpclient.Server) *mcpclient.Session {
	headers, err := server.RequestHeaders()
	Expect(err).NotTo(HaveOccurred())
	session := mcpclient.NewSession(ctx, server, headers, mcpclient.Options{ClientVersion: "test"})
	DeferCleanup(session.Close)
	return session
}

func codeOf(err error) string {
	var failure *mcpclient.Error
	Expect(err).To(BeAssignableToTypeOf(failure))
	return err.(*mcpclient.Error).Code
}

func marshal(value any) string {
	data, err := json.Marshal(value)
	Expect(err).NotTo(HaveOccurred())
	return string(data)
}

var _ = Describe("Session", func() {
	var (
		fake *fakeServer
		ctx  context.Context
	)

	BeforeEach(func() {
		fake = newFakeServer()
		DeferCleanup(fake.Close)
		ctx = context.Background()
	})

	Describe("protocol versions", func() {
		DescribeTable("negotiates session-based versions over JSON and SSE",
			func(version string, sse bool) {
				fake.Version, fake.SSE = version, sse
				session := connect(ctx, loadServer(fake.URL, ""))
				Expect(session.Connect(ctx)).To(Succeed())
				Expect(session.ProtocolVersion()).To(Equal(version))
				tools, err := session.ListTools(ctx)
				Expect(err).NotTo(HaveOccurred())
				Expect(tools).To(HaveLen(1))
				outcome, err := session.CallTool(ctx, "echo", map[string]any{})
				Expect(err).NotTo(HaveOccurred())
				Expect(outcome.Result).To(HaveKey("content"))
			},
			Entry("2025-03-26 JSON", "2025-03-26", false),
			Entry("2025-06-18 SSE", "2025-06-18", true),
			Entry("2025-11-25 JSON", "2025-11-25", false),
			Entry("2025-11-25 SSE", "2025-11-25", true),
		)

		It("negotiates 2026-07-28 with a stateless SDK server", func() {
			sdk := mcp.NewServer(&mcp.Implementation{Name: "sdk", Version: "1"}, nil)
			sdk.AddTool(
				&mcp.Tool{Name: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)},
				func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
					return &mcp.CallToolResult{
						Content: []mcp.Content{&mcp.TextContent{Text: "ok"}},
					}, nil
				},
			)
			handler := mcp.NewStreamableHTTPHandler(
				func(*http.Request) *mcp.Server { return sdk },
				&mcp.StreamableHTTPOptions{Stateless: true},
			)
			server := httptest.NewServer(handler)
			DeferCleanup(server.Close)
			session := connect(ctx, loadServer(server.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			Expect(session.ProtocolVersion()).To(Equal("2026-07-28"))
			outcome, err := session.CallTool(ctx, "echo", map[string]any{})
			Expect(err).NotTo(HaveOccurred())
			Expect(outcome.Result["content"]).To(HaveLen(1))
		})

		It("rejects a version outside the supported matrix", func() {
			fake.Version = "2024-11-05"
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(codeOf(session.Connect(ctx))).To(Equal(mcpclient.CodeProtocolError))
		})
	})

	Describe("headers", func() {
		It("sends the configured headers on every request, including cleanup", func() {
			server := loadServer(
				fake.URL,
				`{"X-Bkapi-Authorization":"{\"access_token\":\"tok-1\"}","X-Api-Key":"k-1"}`,
			)
			session := connect(ctx, server)
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			Expect(err).NotTo(HaveOccurred())
			_, err = session.CallTool(ctx, "echo", map[string]any{})
			Expect(err).NotTo(HaveOccurred())
			session.Close()

			requests := fake.Requests()
			Expect(requests).NotTo(BeEmpty())
			Expect(requests[len(requests)-1].HTTPMethod).To(Equal(http.MethodDelete))
			for _, request := range requests {
				Expect(
					request.Header.Get("X-Bkapi-Authorization"),
				).To(
					Equal(`{"access_token":"tok-1"}`),
				)
				Expect(request.Header.Get("X-Api-Key")).To(Equal("k-1"))
				Expect(request.Header.Get("Authorization")).To(BeEmpty())
				Expect(request.Header.Get("User-Agent")).To(Equal("bk-cli/test"))
			}
		})

		It("masks configured and session headers in response headers", func() {
			fake.Handle = func(method string, _ json.RawMessage) fakeReply {
				if method == "tools/list" {
					return fakeReply{Status: http.StatusUnauthorized, Header: map[string]string{
						"X-Api-Key":      "echoed-secret",
						"Mcp-Session-Id": "sess",
						"X-Request-Id":   "req-1",
					}}
				}
				return fakeReply{}
			}
			session := connect(ctx, loadServer(fake.URL, `{"x-api-key":"k-1"}`))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeAuthRequired))
			headers := session.ResponseHeaders()
			Expect(headers).To(HaveKeyWithValue("X-Api-Key", "***"))
			Expect(headers).To(HaveKeyWithValue("Mcp-Session-Id", "***"))
			Expect(headers).To(HaveKeyWithValue("X-Request-Id", "req-1"))
		})
	})

	Describe("HTTP failures", func() {
		DescribeTable("classifies statuses without retrying",
			func(status int, code string) {
				fake.Handle = func(method string, _ json.RawMessage) fakeReply {
					if method == "initialize" {
						return fakeReply{Status: status}
					}
					return fakeReply{}
				}
				session := connect(ctx, loadServer(fake.URL, ""))
				err := session.Connect(ctx)
				Expect(codeOf(err)).To(Equal(code))
				Expect(err.(*mcpclient.Error).Data).To(HaveKeyWithValue("http_status", status))
				Expect(fake.Count("initialize")).To(Equal(1))
				Expect(session.Reached()).To(BeTrue()) // server/discover fallback answered 200
			},
			Entry("401", http.StatusUnauthorized, mcpclient.CodeAuthRequired),
			Entry("403", http.StatusForbidden, mcpclient.CodePermissionDenied),
			Entry("server error", http.StatusInternalServerError, mcpclient.CodeConnectionError),
		)

		It("does not follow redirects, even within the same origin", func() {
			// The SDK would follow a same-origin, method-preserving redirect.
			fake.Handle = func(method string, _ json.RawMessage) fakeReply {
				if method == "initialize" {
					return fakeReply{
						Status: http.StatusTemporaryRedirect,
						Header: map[string]string{"Location": fake.URL + "/moved"},
					}
				}
				return fakeReply{}
			}
			session := connect(ctx, loadServer(fake.URL, `{"X-Api-Key":"k-1"}`))
			err := session.Connect(ctx)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeConnectionError))
			Expect(
				err.(*mcpclient.Error).Data,
			).To(
				HaveKeyWithValue("http_status", http.StatusTemporaryRedirect),
			)
			for _, request := range fake.Requests() {
				Expect(request.Path).NotTo(Equal("/moved"))
			}
		})

		It("reports an unreachable endpoint as a connection error", func() {
			fake.Close()
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(codeOf(session.Connect(ctx))).To(Equal(mcpclient.CodeConnectionError))
			Expect(session.Reached()).To(BeFalse())
		})

		It("reports a TLS failure as a connection error unless --insecure", func() {
			tlsServer := httptest.NewUnstartedServer(fake.Config.Handler)
			tlsServer.Config.ErrorLog = log.New(io.Discard, "", 0)
			tlsServer.StartTLS()
			DeferCleanup(tlsServer.Close)
			server := loadServer(tlsServer.URL, "")
			Expect(codeOf(connect(ctx, server).Connect(ctx))).To(Equal(mcpclient.CodeConnectionError))

			insecure := mcpclient.NewSession(ctx, server, http.Header{}, mcpclient.Options{Insecure: true})
			DeferCleanup(insecure.Close)
			Expect(insecure.Connect(ctx)).To(Succeed())
		})
	})

	Describe("discovery", func() {
		It("collects every page and preserves numbers in schemas and metadata", func() {
			fake.Pages = []string{
				`[{"name":"a","inputSchema":{"type":"object","properties":{"n":{"type":"integer","maximum":123456789012345678901234567890}}},"_meta":{"v":1.000000000000000000001}}]`,
				`[]`,
				`[{"name":"b","inputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}]`,
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			tools, err := session.ListTools(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(tools).To(HaveLen(2))
			Expect(
				marshal(tools[0].Descriptor),
			).To(
				ContainSubstring(`"maximum":123456789012345678901234567890`),
			)
			Expect(marshal(tools[0].Descriptor)).To(ContainSubstring(`"v":1.000000000000000000001`))
			Expect(tools[1].Descriptor).To(HaveKey("annotations"))
			Expect(fake.Count("tools/list")).To(Equal(3))
		})

		It("succeeds with an empty catalog", func() {
			fake.Pages = []string{`[]`}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			Expect(session.ListTools(ctx)).To(BeEmpty())
		})

		It("fails on a repeated cursor", func() {
			fake.Pages = []string{`[{"name":"a","inputSchema":{}}]`, `[{"name":"b","inputSchema":{}}]`}
			fake.Cursor = func(int) any { return "page-1" }
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeDiscoveryIncomplete))
		})

		It("fails when pagination never ends", func() {
			fake.Pages = []string{`[]`}
			fake.Handle = func(method string, params json.RawMessage) fakeReply {
				if method != "tools/list" {
					return fakeReply{}
				}
				var request struct{ Cursor string }
				_ = json.Unmarshal(params, &request)
				return fakeReply{
					Result: fmt.Sprintf(`{"tools":[],"nextCursor":"%s+"}`, request.Cursor),
				}
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeDiscoveryIncomplete))
			Expect(fake.Count("tools/list")).To(Equal(mcpclient.MaxDiscoveryPages))
		})

		It("fails when a page request fails midway", func() {
			fake.Pages = []string{`[{"name":"a","inputSchema":{}}]`, `[]`}
			fake.Handle = func(method string, params json.RawMessage) fakeReply {
				if method == "tools/list" && strings.Contains(string(params), "page-1") {
					return fakeReply{Status: http.StatusBadGateway}
				}
				return fakeReply{}
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeConnectionError))
		})

		DescribeTable("rejects invalid catalogs",
			func(page string) {
				fake.Pages = []string{page}
				session := connect(ctx, loadServer(fake.URL, ""))
				Expect(session.Connect(ctx)).To(Succeed())
				_, err := session.ListTools(ctx)
				Expect(codeOf(err)).To(Equal(mcpclient.CodeProtocolError))
			},
			Entry("duplicate tool names", `[{"name":"a","inputSchema":{}},{"name":"a","inputSchema":{}}]`),
			Entry("missing input schema", `[{"name":"a"}]`),
		)

		It("bounds a single oversized response", func() {
			description := strings.Repeat("x", mcpclient.MaxResponseBytes)
			fake.Pages = []string{
				fmt.Sprintf(`[{"name":"a","description":%q,"inputSchema":{}}]`, description),
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeResponseTooLarge))
		})

		It("bounds a single oversized SSE event", func() {
			fake.SSE = true
			description := strings.Repeat("x", mcpclient.MaxResponseBytes)
			fake.Pages = []string{
				fmt.Sprintf(`[{"name":"a","description":%q,"inputSchema":{}}]`, description),
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeResponseTooLarge))
		})

		It("bounds the accumulated catalog", func() {
			page := fmt.Sprintf(
				`[{"name":"%%s","description":%q,"inputSchema":{}}]`,
				strings.Repeat("x", 12<<20),
			)
			fake.Pages = []string{fmt.Sprintf(page, "a"), fmt.Sprintf(page, "b"), fmt.Sprintf(page, "c")}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeResponseTooLarge))
			Expect(fake.Count("tools/list")).To(Equal(3))
		})
	})

	Describe("tool calls", func() {
		callWith := func(reply fakeReply, timeout time.Duration) (*mcpclient.CallResult, error) {
			fake.Handle = func(method string, _ json.RawMessage) fakeReply {
				if method == "tools/call" {
					return reply
				}
				return fakeReply{}
			}
			callCtx := ctx
			if timeout > 0 {
				var cancel context.CancelFunc
				callCtx, cancel = context.WithTimeout(ctx, timeout)
				DeferCleanup(cancel)
			}
			session := connect(callCtx, loadServer(fake.URL, ""))
			Expect(session.Connect(callCtx)).To(Succeed())
			return session.CallTool(
				callCtx,
				"echo",
				map[string]any{"id": json.Number("123456789012345678901234567890")},
			)
		}

		It("sends arguments and returns the result losslessly", func() {
			outcome, err := callWith(fakeReply{}, 0)
			Expect(err).NotTo(HaveOccurred())
			Expect(
				marshal(outcome.Result["structuredContent"]),
			).To(
				Equal(`{"id":123456789012345678901234567890}`),
			)
			Expect(
				string(fake.Requests()[len(fake.Requests())-1].Params),
			).To(
				ContainSubstring(`123456789012345678901234567890`),
			)
			Expect(fake.Count("tools/call")).To(Equal(1))
		})

		It("preserves numbers in content metadata and _meta", func() {
			outcome, err := callWith(fakeReply{
				Result: `{"content":[{"type":"text","text":"x","_meta":{"n":9007199254740993}}],"_meta":{"m":1e400}}`,
			}, 0)
			Expect(err).NotTo(HaveOccurred())
			Expect(marshal(outcome.Result)).To(ContainSubstring(`"n":9007199254740993`))
			Expect(marshal(outcome.Result)).To(ContainSubstring(`"m":1e400`))
		})

		It("reports isError as a tool error and keeps the result", func() {
			outcome, err := callWith(
				fakeReply{Result: `{"content":[{"type":"text","text":"bad"}],"isError":true}`},
				0,
			)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeToolError))
			Expect(outcome.Result).To(HaveKeyWithValue("isError", true))
			Expect(outcome.ExecutionUnknown).To(BeFalse())
		})

		It("reports a JSON-RPC error as a known protocol failure", func() {
			outcome, err := callWith(fakeReply{Error: `{"code":-32602,"message":"Unknown tool"}`}, 0)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeProtocolError))
			Expect(err.(*mcpclient.Error).Data["rpc_error"]).To(HaveKeyWithValue("message", "Unknown tool"))
			Expect(outcome.ExecutionUnknown).To(BeFalse())
		})

		It("keeps the JSON-RPC error carried by a non-2xx response", func() {
			body := `{"jsonrpc":"2.0","id":{{id}},"error":{"code":-32602,"message":"invalid params"}}`
			fake.Handle = func(method string, _ json.RawMessage) fakeReply {
				if method == "tools/call" {
					return fakeReply{Status: http.StatusBadRequest, Body: body}
				}
				return fakeReply{}
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			outcome, err := session.CallTool(ctx, "echo", map[string]any{})
			Expect(codeOf(err)).To(Equal(mcpclient.CodeProtocolError))
			Expect(err.(*mcpclient.Error).Data).To(HaveKey("rpc_error"))
			Expect(outcome.ExecutionUnknown).To(BeFalse())
		})

		DescribeTable(
			"reports incomplete results as unsupported without continuing",
			func(result string) {
				outcome, err := callWith(fakeReply{Result: result}, 0)
				Expect(codeOf(err)).To(Equal(mcpclient.CodeCapabilityUnsupported))
				Expect(outcome.Result).NotTo(BeNil())
				Expect(outcome.ExecutionUnknown).To(BeFalse())
				Expect(fake.Count("tools/call")).To(Equal(1))
			},
			Entry(
				"input_required",
				`{"resultType":"input_required","inputRequests":{"a":{"method":"elicitation/create"}}}`,
			),
			Entry("task", `{"content":[],"task":{"taskId":"t-1"}}`),
		)

		It("reports a server-initiated request as unsupported", func() {
			fake.SSE = true
			outcome, err := callWith(fakeReply{
				Before: []string{
					`{"jsonrpc":"2.0","id":"srv-1","method":"sampling/createMessage","params":{}}`,
				},
				Error: `{"code":-32603,"message":"client cannot sample"}`,
			}, 0)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeCapabilityUnsupported))
			Expect(
				err.(*mcpclient.Error).Data["unsupported_request"],
			).To(
				HaveKeyWithValue("method", "sampling/createMessage"),
			)
			Expect(outcome.ExecutionUnknown).To(BeFalse())
		})

		It("marks a lost response as unknown and never resends the call", func() {
			outcome, err := callWith(fakeReply{Hang: true}, 300*time.Millisecond)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeTimeout))
			Expect(outcome.ExecutionUnknown).To(BeTrue())
			Expect(fake.Count("tools/call")).To(Equal(1))
		})

		It("marks a lost SSE response as unknown", func() {
			fake.SSE = true
			outcome, err := callWith(fakeReply{Hang: true}, 300*time.Millisecond)
			Expect(codeOf(err)).To(Equal(mcpclient.CodeTimeout))
			Expect(outcome.ExecutionUnknown).To(BeTrue())
			Expect(fake.Count("tools/call")).To(Equal(1))
		})

		DescribeTable(
			"marks undecidable answers as unknown",
			func(reply fakeReply, code string) {
				outcome, err := callWith(reply, 0)
				Expect(codeOf(err)).To(Equal(code))
				Expect(outcome.ExecutionUnknown).To(BeTrue())
			},
			Entry(
				"gateway failure",
				fakeReply{Status: http.StatusBadGateway},
				mcpclient.CodeConnectionError,
			),
			Entry(
				"malformed result rejected by the SDK",
				fakeReply{Result: `{"content":"text"}`},
				mcpclient.CodeProtocolError,
			),
			// The SDK accepts this result, so only the CLI's own judgment
			// rejects it; this once crashed with a nil error.
			Entry(
				"malformed result accepted by the SDK",
				fakeReply{Result: `{}`},
				mcpclient.CodeProtocolError,
			),
			Entry(
				"non-boolean isError",
				fakeReply{Result: `{"content":[],"isError":"true"}`},
				mcpclient.CodeProtocolError,
			),
			Entry("oversized result", fakeReply{
				Result: fmt.Sprintf(
					`{"content":[{"type":"text","text":%q}]}`,
					strings.Repeat("x", mcpclient.MaxResponseBytes),
				),
			}, mcpclient.CodeResponseTooLarge),
		)

		DescribeTable("treats HTTP rejections as decided",
			func(status int, code string) {
				outcome, err := callWith(fakeReply{Status: status}, 0)
				Expect(codeOf(err)).To(Equal(code))
				Expect(outcome.ExecutionUnknown).To(BeFalse())
			},
			Entry("401", http.StatusUnauthorized, mcpclient.CodeAuthRequired),
			Entry("403", http.StatusForbidden, mcpclient.CodePermissionDenied),
		)

		It("refuses a second tools/call in one session", func() {
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.CallTool(ctx, "echo", map[string]any{})
			Expect(err).NotTo(HaveOccurred())
			_, err = session.CallTool(ctx, "echo", map[string]any{})
			Expect(err).To(HaveOccurred())
			Expect(fake.Count("tools/call")).To(Equal(1))
		})
	})
})
