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
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

// loadServer writes a one-server configuration pointing at url.
func loadServer(url, headers string) *mcpclient.Server {
	if headers == "" {
		headers = "{}"
	}
	path := writeConfig(fmt.Sprintf(`{"mcpServers":{"test":{"type":"http","url":%q,"headers":%s}}}`, url, headers))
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
			expectError(session.Connect(ctx), mcpclient.CodeProtocolError)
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
			expectError(err, mcpclient.CodeAuthRequired)
			headers := session.ResponseHeaders()
			Expect(headers).To(HaveKeyWithValue("X-Api-Key", "***"))
			Expect(headers).To(HaveKeyWithValue("Mcp-Session-Id", "***"))
			Expect(headers).To(HaveKeyWithValue("X-Request-Id", "req-1"))
		})

		It("keeps mismatched session IDs out of protocol errors", func() {
			fake.Handle = func(method string, _ json.RawMessage) fakeReply {
				if method == "tools/list" {
					return fakeReply{
						Header: map[string]string{"Mcp-Session-Id": "replacement-secret"},
						Result: `{"tools":[]}`,
					}
				}
				return fakeReply{}
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			failure := expectError(err, mcpclient.CodeProtocolError)
			Expect(failure.Message).NotTo(ContainSubstring("session-secret-1"))
			Expect(failure.Message).NotTo(ContainSubstring("replacement-secret"))
			Expect(session.ResponseHeaders()).To(HaveKeyWithValue("Mcp-Session-Id", "***"))
		})

		It("does not let auxiliary notifications overwrite operation response headers", func() {
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			// initialize returned Mcp-Session-Id; notifications/initialized answered 202 without it.
			Expect(session.ResponseHeaders()).To(HaveKeyWithValue("Mcp-Session-Id", "***"))
		})
	})

	Describe("HTTP failures", func() {
		DescribeTable("reports failed initialization notifications",
			func(status int, code string) {
				fake.Handle = func(method string, _ json.RawMessage) fakeReply {
					if method == "notifications/initialized" {
						return fakeReply{
							Status: status,
							Header: map[string]string{"X-Request-Id": "notify"},
						}
					}
					return fakeReply{}
				}
				session := connect(ctx, loadServer(fake.URL, ""))
				failure := expectError(session.Connect(ctx), code)
				Expect(failure.Data).To(HaveKeyWithValue("http_status", status))
				Expect(session.ResponseHeaders()).To(HaveKeyWithValue("X-Request-Id", "notify"))
				Expect(fake.Count("notifications/initialized")).To(Equal(1))
			},
			Entry("401", http.StatusUnauthorized, mcpclient.CodeAuthRequired),
			Entry("403", http.StatusForbidden, mcpclient.CodePermissionDenied),
		)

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
				expectError(err, code)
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
			expectError(err, mcpclient.CodeConnectionError)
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
			expectError(session.Connect(ctx), mcpclient.CodeConnectionError)
			Expect(session.Reached()).To(BeFalse())
		})

		It("reports a TLS failure as a connection error unless --insecure", func() {
			tlsServer := httptest.NewUnstartedServer(fake.Config.Handler)
			tlsServer.Config.ErrorLog = log.New(io.Discard, "", 0)
			tlsServer.StartTLS()
			DeferCleanup(tlsServer.Close)
			server := loadServer(tlsServer.URL, "")
			expectError(connect(ctx, server).Connect(ctx), mcpclient.CodeConnectionError)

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
				`[{"name":"b","inputSchema":{"type":["object","null"]},"annotations":{"readOnlyHint":true}}]`,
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
			expectError(err, mcpclient.CodeDiscoveryIncomplete)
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
			expectError(err, mcpclient.CodeDiscoveryIncomplete)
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
			expectError(err, mcpclient.CodeConnectionError)
		})

		DescribeTable(
			"rejects invalid catalogs",
			func(page string, modern bool) {
				if modern {
					fake.Handle = func(method string, _ json.RawMessage) fakeReply {
						if method == "server/discover" {
							return fakeReply{
								Result: `{"supportedVersions":["2026-07-28"],"capabilities":{"tools":{}}}`,
							}
						}
						return fakeReply{}
					}
				}
				fake.Pages = []string{page}
				session := connect(ctx, loadServer(fake.URL, ""))
				Expect(session.Connect(ctx)).To(Succeed())
				tools, err := session.ListTools(ctx)
				expectError(err, mcpclient.CodeProtocolError)
				Expect(tools).To(BeEmpty())
				Expect(fake.Count("tools/call")).To(BeZero())
			},
			Entry(
				"duplicate tool names",
				`[{"name":"a","inputSchema":{}},{"name":"a","inputSchema":{}}]`,
				false,
			),
			Entry("missing input schema", `[{"name":"a"}]`, false),
			Entry("non-object input schema", `[{"name":"a","inputSchema":{"type":"string"}}]`, false),
			Entry(
				"non-object input type union",
				`[{"name":"a","inputSchema":{"type":["string","null"]}}]`,
				false,
			),
			Entry(
				"SDK rejected header annotation",
				`[{"name":"a","inputSchema":{"type":"object","properties":{"tag":{"type":"string","x-mcp-header":"not valid"}}}}]`,
				true,
			),
		)

		It("bounds a single oversized response", func() {
			description := strings.Repeat("x", mcpclient.MaxResponseBytes)
			fake.Pages = []string{
				fmt.Sprintf(`[{"name":"a","description":%q,"inputSchema":{}}]`, description),
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			expectError(err, mcpclient.CodeResponseTooLarge)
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
			expectError(err, mcpclient.CodeResponseTooLarge)
		})

		It("counts both bytes of CRLF against the SSE event limit", func() {
			// Construct one SSE event whose size is MaxResponseBytes before the final LF of CRLF.
			prefix := `data: {"jsonrpc":"2.0","id":{{id}},"result":{"tools":[{"name":"a","description":"`
			suffix := `","inputSchema":{}}]}}`
			// Total bytes: prefix(with id "2" -> -4 bytes for "{{id}}"->"2") + padding + suffix +
			// "\r\n\r\n" Make it exactly MaxResponseBytes + 1 so the final '\n' of the trailing CRLF
			// crosses the limit.
			overhead := len(strings.ReplaceAll(prefix, "{{id}}", "2")) + len(suffix) + len("\r\n\r\n")
			raw := prefix + strings.Repeat("x", mcpclient.MaxResponseBytes+1-overhead) + suffix + "\r\n\r\n"
			fake.Handle = func(method string, _ json.RawMessage) fakeReply {
				if method == "tools/list" {
					return fakeReply{RawSSE: raw}
				}
				return fakeReply{}
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			_, err := session.ListTools(ctx)
			expectError(err, mcpclient.CodeResponseTooLarge)
		})

		It("flushes a terminal SSE event at EOF without a trailing blank line", func() {
			raw := `data: {"jsonrpc":"2.0","id":{{id}},"result":{"tools":[{"name":"eof-tool","inputSchema":{"type":"object"}}]}}`
			fake.Handle = func(method string, _ json.RawMessage) fakeReply {
				if method == "tools/list" {
					return fakeReply{RawSSE: raw}
				}
				return fakeReply{}
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			tools, err := session.ListTools(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(tools).To(HaveLen(1))
			Expect(tools[0].Name).To(Equal("eof-tool"))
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
			expectError(err, mcpclient.CodeResponseTooLarge)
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

		It("keeps the session ID out of interrupted SSE errors", func() {
			outcome, err := callWith(fakeReply{RawSSE: "id: 123\ndata: \n\n"}, 3*time.Second)
			failure := expectError(err, mcpclient.CodeProtocolError)
			Expect(failure.Message).NotTo(ContainSubstring("session-secret-1"))
			Expect(outcome.ExecutionUnknown).To(BeTrue())
			Expect(fake.Count("tools/call")).To(Equal(1))
		})

		DescribeTable("keeps the first matching SSE response",
			func(singleWrite bool) {
				first := `{"jsonrpc":"2.0","id":{{id}},"result":{"content":[],"isError":true}}`
				const success = `{"content":[{"type":"text","text":"late duplicate"}]}`
				reply := fakeReply{Before: []string{first}, Result: success}
				if singleWrite {
					reply = fakeReply{
						RawSSE: "data: " + first + "\n\ndata: " +
							`{"jsonrpc":"2.0","id":{{id}},"result":` + success + "}\n\n",
					}
				}
				fake.SSE = true
				outcome, err := callWith(reply, 3*time.Second)
				expectError(err, mcpclient.CodeToolError)
				Expect(outcome.Result).To(HaveKeyWithValue("isError", true))
				Expect(outcome.ExecutionUnknown).To(BeFalse())
				Expect(fake.Count("tools/call")).To(Equal(1))
			},
			Entry("single write", true),
			Entry("separate writes with flushes", false),
		)

		It("preserves a header mismatch without an implicit catalog refresh", func() {
			fake.Handle = func(method string, _ json.RawMessage) fakeReply {
				switch method {
				case "server/discover":
					return fakeReply{
						Result: `{"supportedVersions":["2026-07-28"],"capabilities":{"tools":{}}}`,
					}
				case "tools/list":
					if fake.Count("tools/list") > 1 {
						return fakeReply{Status: http.StatusUnauthorized}
					}
				case "tools/call":
					return fakeReply{
						Error:  `{"code":-32020,"message":"header mismatch"}`,
						Header: map[string]string{"X-Request-Id": "call"},
					}
				}
				return fakeReply{}
			}
			session := connect(ctx, loadServer(fake.URL, ""))
			Expect(session.Connect(ctx)).To(Succeed())
			Expect(session.ProtocolVersion()).To(Equal("2026-07-28"))
			_, err := session.ListTools(ctx)
			Expect(err).NotTo(HaveOccurred())
			outcome, err := session.CallTool(ctx, "echo", map[string]any{})
			Expect(fake.Count("tools/list")).To(Equal(1))
			Expect(fake.Count("tools/call")).To(Equal(1))
			failure := expectError(err, mcpclient.CodeProtocolError)
			Expect(failure.Data["rpc_error"]).To(HaveKeyWithValue("code", json.Number("-32020")))
			Expect(session.ResponseHeaders()).To(HaveKeyWithValue("X-Request-Id", "call"))
			Expect(outcome.ExecutionUnknown).To(BeFalse())
		})

		DescribeTable("tracks calls with maximum-depth arguments",
			func(reply fakeReply, unknown bool) {
				body := strings.Repeat(`{"x":`, 128) + "1" + strings.Repeat("}", 128)
				arguments, err := mcpclient.DecodeObject([]byte(body))
				Expect(err).NotTo(HaveOccurred())
				fake.Handle = func(method string, _ json.RawMessage) fakeReply {
					if method == "tools/call" {
						return reply
					}
					return fakeReply{}
				}
				session := connect(ctx, loadServer(fake.URL, ""))
				Expect(session.Connect(ctx)).To(Succeed())
				callCtx, cancel := context.WithTimeout(ctx, time.Second)
				defer cancel()
				outcome, err := session.CallTool(callCtx, "echo", arguments)
				Expect(fake.Count("tools/call")).To(Equal(1))
				Expect(outcome.ExecutionUnknown).To(Equal(unknown))
				if unknown {
					expectError(err, mcpclient.CodeTimeout)
				} else {
					Expect(err).NotTo(HaveOccurred())
					Expect(outcome.Result).To(HaveKey("content"))
				}
			},
			Entry("success", fakeReply{Result: `{"content":[]}`}, false),
			Entry("lost result", fakeReply{Hang: true}, true),
		)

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

		It("reports isError as a tool error and keeps the result", func() {
			outcome, err := callWith(
				fakeReply{Result: `{"content":[{"type":"text","text":"bad"}],"isError":true}`},
				0,
			)
			expectError(err, mcpclient.CodeToolError)
			Expect(outcome.Result).To(HaveKeyWithValue("isError", true))
			Expect(outcome.ExecutionUnknown).To(BeFalse())
		})

		It("preserves valid text, media and resource content", func() {
			const result = `{"content":[
				{"type":"text","text":""},
				{"type":"image","mimeType":"image/png","data":"eA=="},
				{"type":"audio","mimeType":"audio/wav","data":"eA=="},
				{"type":"resource_link","uri":"test://link","name":"link"},
				{"type":"resource","resource":{"uri":"test://embedded","text":""}},
				{"type":"resource","resource":{"uri":"test://binary","blob":"eA=="}}
			]}`
			outcome, err := callWith(fakeReply{Result: result}, 0)
			Expect(err).NotTo(HaveOccurred())
			Expect(marshal(outcome.Result)).To(MatchJSON(result))
			Expect(outcome.ExecutionUnknown).To(BeFalse())
		})

		It("reports a JSON-RPC error as a known protocol failure", func() {
			outcome, err := callWith(fakeReply{Error: `{"code":-32602,"message":"Unknown tool"}`}, 0)
			expectError(err, mcpclient.CodeProtocolError)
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
			expectError(err, mcpclient.CodeProtocolError)
			Expect(err.(*mcpclient.Error).Data).To(HaveKey("rpc_error"))
			Expect(outcome.ExecutionUnknown).To(BeFalse())
		})

		DescribeTable(
			"reports incomplete results as unsupported without continuing",
			func(result string) {
				outcome, err := callWith(fakeReply{Result: result}, 0)
				expectError(err, mcpclient.CodeCapabilityUnsupported)
				Expect(outcome.Result).NotTo(BeNil())
				Expect(outcome.ExecutionUnknown).To(BeFalse())
				Expect(fake.Count("tools/call")).To(Equal(1))
			},
			Entry(
				"input_required",
				`{"resultType":"input_required","inputRequests":{"a":{"method":"elicitation/create","params":{"message":"Confirm","requestedSchema":{"type":"object"}}}}}`,
			),
			Entry(
				"input_required with state only",
				`{"resultType":"input_required","content":null,"requestState":"pending"}`,
			),
			Entry(
				"input_required asks the client to wait",
				`{"resultType":"input_required","inputRequests":{}}`,
			),
			Entry("task", `{"content":[],"task":{"taskId":"t-1"}}`),
			Entry("taskId without task", `{"content":[],"taskId":"t-1"}`),
		)

		It("reports SDK content decoding failures without marking execution unknown", func() {
			outcome, err := callWith(
				fakeReply{Result: `{"content":[{"type":"unknown_media","data":"abc"}]}`},
				0,
			)
			expectError(err, mcpclient.CodeProtocolError)
			Expect(outcome.Result).To(HaveKey("content"))
			Expect(outcome.ExecutionUnknown).To(BeFalse())
		})

		It("reports a server-initiated request as unsupported", func() {
			fake.SSE = true
			outcome, err := callWith(fakeReply{
				Before: []string{
					`{"jsonrpc":"2.0","id":"srv-1","method":"sampling/createMessage","params":{}}`,
				},
				Error: `{"code":-32603,"message":"client cannot sample"}`,
			}, 0)
			expectError(err, mcpclient.CodeCapabilityUnsupported)
			Expect(
				err.(*mcpclient.Error).Data["unsupported_request"],
			).To(
				HaveKeyWithValue("method", "sampling/createMessage"),
			)
			Expect(outcome.ExecutionUnknown).To(BeFalse())
		})

		It(
			"retains the interaction and marks execution unknown when the SSE stream ends without a result",
			func() {
				request := `{"jsonrpc":"2.0","id":"srv-1","method":"sampling/createMessage","params":{}}`
				outcome, err := callWith(fakeReply{RawSSE: "data: " + request + "\n\n"}, time.Second)
				failure := expectError(err, mcpclient.CodeCapabilityUnsupported)
				Expect(
					failure.Data["unsupported_request"],
				).To(
					HaveKeyWithValue("method", "sampling/createMessage"),
				)
				Expect(outcome.ExecutionUnknown).To(BeTrue())
				Expect(fake.Count("tools/call")).To(Equal(1))
			},
		)

		It("marks a lost response as unknown and never resends the call", func() {
			outcome, err := callWith(fakeReply{Hang: true}, 300*time.Millisecond)
			expectError(err, mcpclient.CodeTimeout)
			Expect(outcome.ExecutionUnknown).To(BeTrue())
			Expect(fake.Count("tools/call")).To(Equal(1))
		})

		It("marks a lost SSE response as unknown", func() {
			fake.SSE = true
			outcome, err := callWith(fakeReply{Hang: true}, 300*time.Millisecond)
			expectError(err, mcpclient.CodeTimeout)
			Expect(outcome.ExecutionUnknown).To(BeTrue())
			Expect(fake.Count("tools/call")).To(Equal(1))
		})

		DescribeTable(
			"marks undecidable answers as unknown",
			func(reply fakeReply, code string) {
				outcome, err := callWith(reply, 0)
				expectError(err, code)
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
				expectError(err, code)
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
