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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

// fakeRequest is one HTTP request received by the server.
type fakeRequest struct {
	HTTPMethod string
	Path       string
	RPCMethod  string
	Header     http.Header
	Params     json.RawMessage
}

// fakeReply customizes the answer to one JSON-RPC request. Exactly one of the
// fields is normally set; a zero fakeReply means "use the default behavior".
type fakeReply struct {
	// Status, when non-zero, is the HTTP status; Body is then sent with every
	// "{{id}}" replaced by the JSON-RPC request ID.
	Status int
	Body   string
	Header map[string]string
	// Result is a raw JSON result object, Error a raw JSON-RPC error object.
	Result string
	Error  string
	// Before are raw JSON-RPC messages streamed before the response (SSE only),
	// with "{{id}}" replaced by the JSON-RPC request ID.
	Before []string
	// Hang blocks until the client gives up, simulating a lost response.
	Hang bool
	// RawSSE, when non-empty, writes the body directly as text/event-stream
	// (with "{{id}}" replaced) without appending extra framing.
	RawSSE string
}

// fakeServer is a scriptable MCP Streamable HTTP server. It speaks the
// session-based protocol versions (initialize handshake), injects faults the
// SDK server never produces, and records every request so tests can assert
// wire-level behavior. Protocol 2026-07-28 is covered by the SDK's own server.
// Configure fields before the first request.
type fakeServer struct {
	*httptest.Server

	// Version is the protocol version answered to initialize.
	Version string
	// SSE answers with text/event-stream instead of application/json.
	SSE bool
	// Pages are the tools/list pages: raw JSON arrays of tool objects. Page i
	// links to page i+1 through the cursor "page-<i+1>".
	Pages []string
	// Cursor overrides the nextCursor of page i when set.
	Cursor func(page int) any
	// Handle overrides the reply for any JSON-RPC method.
	Handle func(method string, params json.RawMessage) fakeReply

	mu       sync.Mutex
	requests []fakeRequest
}

// newFakeServer starts a server answering protocol version 2025-11-25 with one tool.
func newFakeServer() *fakeServer {
	s := &fakeServer{
		Version: "2025-11-25",
		Pages:   []string{`[{"name":"echo","inputSchema":{"type":"object"}}]`},
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Requests returns every request received so far.
func (s *fakeServer) Requests() []fakeRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]fakeRequest(nil), s.requests...)
}

// Count returns how many requests used the JSON-RPC method.
func (s *fakeServer) Count(method string) int {
	count := 0
	for _, request := range s.Requests() {
		if request.RPCMethod == method {
			count++
		}
	}
	return count
}

func (s *fakeServer) serve(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	_ = json.Unmarshal(data, &message)
	s.mu.Lock()
	s.requests = append(s.requests, fakeRequest{
		HTTPMethod: r.Method,
		Path:       r.URL.Path,
		RPCMethod:  message.Method,
		Header:     r.Header.Clone(),
		Params:     message.Params,
	})
	s.mu.Unlock()

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusOK)
		return
	}
	reply := fakeReply{}
	if s.Handle != nil {
		reply = s.Handle(message.Method, message.Params)
	}
	if message.ID == nil && reply.isEmpty() { // notification
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if reply.isEmpty() {
		reply = s.defaultReply(message.Method, message.Params)
	}
	s.write(w, r, message.ID, reply)
}

func (r fakeReply) isEmpty() bool {
	return r.Status == 0 && r.Result == "" && r.Error == "" && !r.Hang && len(r.Before) == 0 && r.RawSSE == ""
}

func (s *fakeServer) defaultReply(method string, params json.RawMessage) fakeReply {
	switch method {
	case "initialize":
		return fakeReply{
			Result: fmt.Sprintf(
				`{"protocolVersion":%q,"capabilities":{"tools":{}},"serverInfo":{"name":"mock","version":"1"}}`,
				s.Version,
			),
			Header: map[string]string{"Mcp-Session-Id": "session-secret-1"},
		}
	case "tools/list":
		var request struct {
			Cursor string `json:"cursor"`
		}
		_ = json.Unmarshal(params, &request)
		page := 0
		if request.Cursor != "" {
			_, _ = fmt.Sscanf(request.Cursor, "page-%d", &page)
		}
		if page >= len(s.Pages) {
			return fakeReply{Error: `{"code":-32602,"message":"bad cursor"}`}
		}
		result := map[string]any{"tools": json.RawMessage(s.Pages[page])}
		switch {
		case s.Cursor != nil:
			result["nextCursor"] = s.Cursor(page)
		case page+1 < len(s.Pages):
			result["nextCursor"] = fmt.Sprintf("page-%d", page+1)
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			return fakeReply{Error: `{"code":-32603,"message":"cannot encode page"}`}
		}
		return fakeReply{Result: string(encoded)}
	case "tools/call":
		var request struct {
			Arguments json.RawMessage `json:"arguments"`
		}
		_ = json.Unmarshal(params, &request)
		arguments := strings.TrimSpace(string(request.Arguments))
		if arguments == "" {
			arguments = "{}"
		}
		return fakeReply{
			Result: `{"content":[{"type":"text","text":"ok"}],"structuredContent":` + arguments + `}`,
		}
	}
	return fakeReply{Error: `{"code":-32601,"message":"Method not found"}`}
}

func (s *fakeServer) write(w http.ResponseWriter, r *http.Request, id json.RawMessage, reply fakeReply) {
	for name, value := range reply.Header {
		w.Header().Set(name, value)
	}
	if reply.Hang {
		if s.SSE {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			flush(w)
		}
		<-r.Context().Done()
		return
	}
	if reply.RawSSE != "" {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, strings.ReplaceAll(reply.RawSSE, "{{id}}", string(id)))
		return
	}
	if reply.Status != 0 {
		w.WriteHeader(reply.Status)
		_, _ = io.WriteString(w, strings.ReplaceAll(reply.Body, "{{id}}", string(id)))
		return
	}
	var response string
	if reply.Error != "" {
		response = fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"error":%s}`, id, reply.Error)
	} else {
		response = fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":%s}`, id, reply.Result)
	}
	if !s.SSE {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, response)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	for _, message := range append(append([]string(nil), reply.Before...), response) {
		_, _ = fmt.Fprintf(
			w,
			"event: message\r\ndata: %s\r\n\r\n",
			strings.ReplaceAll(message, "{{id}}", string(id)),
		)
		flush(w)
	}
}

func flush(w http.ResponseWriter) {
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}
