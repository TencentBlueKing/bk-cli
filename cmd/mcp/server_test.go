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

package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// testServer runs the SDK's own MCP server behind a thin recording layer, so
// command tests exercise an independent protocol implementation. Wire-level
// fault injection lives in the internal/mcpclient tests.
type testServer struct {
	*httptest.Server

	// reject, when set, may answer a JSON-RPC method with an HTTP error instead
	// of passing it to the SDK server.
	reject func(method string, w http.ResponseWriter) bool
	// call, when set, replaces the default tool handler, which echoes the raw
	// arguments back as structuredContent.
	call mcp.ToolHandler

	mu       sync.Mutex
	requests []recordedRequest
}

type recordedRequest struct {
	method string // JSON-RPC method; empty for GET/DELETE
	params json.RawMessage
}

// newTestServer serves the given tools, a raw JSON array of tool objects.
func newTestServer(tools string) *testServer {
	s := &testServer{}
	sdk := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	var definitions []*mcp.Tool
	Expect(json.Unmarshal([]byte(tools), &definitions)).To(Succeed())
	for _, tool := range definitions {
		sdk.AddTool(tool, func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if s.call != nil {
				return s.call(ctx, request)
			}
			return &mcp.CallToolResult{
				Content:           []mcp.Content{&mcp.TextContent{Text: "ok"}},
				StructuredContent: request.Params.Arguments,
			}, nil
		})
	}
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return sdk }, nil)
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		Expect(err).NotTo(HaveOccurred())
		var message struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(data, &message) // GET and DELETE have no body
		s.mu.Lock()
		s.requests = append(s.requests, recordedRequest{method: message.Method, params: message.Params})
		s.mu.Unlock()
		if s.reject != nil && s.reject(message.Method, w) {
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		handler.ServeHTTP(w, r)
	}))
	DeferCleanup(s.Close)
	return s
}

// Requests returns every HTTP request received so far.
func (s *testServer) Requests() []recordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recordedRequest(nil), s.requests...)
}

// Count returns how many requests used the JSON-RPC method.
func (s *testServer) Count(method string) int {
	count := 0
	for _, request := range s.Requests() {
		if request.method == method {
			count++
		}
	}
	return count
}

// CallArguments returns the arguments of the single tools/call request.
func (s *testServer) CallArguments() map[string]any {
	var calls []json.RawMessage
	for _, request := range s.Requests() {
		if request.method == "tools/call" {
			calls = append(calls, request.params)
		}
	}
	Expect(calls).To(HaveLen(1))
	var params struct {
		Arguments map[string]any `json:"arguments"`
	}
	Expect(json.Unmarshal(calls[0], &params)).To(Succeed())
	return params.Arguments
}
