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

package mcpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// supportedProtocolVersions are the MCP versions this CLI accepts after
// negotiation. The SDK may know older versions; they are rejected.
var supportedProtocolVersions = []string{protocolWithAnyStructuredContent, "2025-11-25", "2025-06-18", "2025-03-26"}

const protocolWithAnyStructuredContent = "2026-07-28"

// Options configure one session.
type Options struct {
	Insecure      bool
	ClientVersion string
	// Log receives masked diagnostics; nil disables them.
	Log io.Writer
}

// Session is one connection to one server, used for one CLI invocation.
type Session struct {
	server        *Server
	clientVersion string
	wire          *wire
	session       *mcp.ClientSession
}

// Tool is one discovered tool. Descriptor is the complete tool object exactly
// as received, with numbers preserved.
type Tool struct {
	Name        string
	InputSchema map[string]any
	Descriptor  map[string]any
}

// CallResult is the outcome of one tools/call.
type CallResult struct {
	// Result is the complete tool result as received, when one was received.
	Result map[string]any
	// ExecutionUnknown means the call may have been executed but no complete,
	// decidable response was received. It must not be retried blindly.
	ExecutionUnknown bool
}

// NewSession prepares a session; no network activity happens until Connect.
// ctx bounds every HTTP request of the session, including cleanup.
func NewSession(ctx context.Context, server *Server, headers http.Header, opts Options) *Session {
	return &Session{
		server:        server,
		clientVersion: opts.ClientVersion,
		wire:          newWire(ctx, headers, opts.Insecure, "bk-cli/"+opts.ClientVersion, opts.Log),
	}
}

// Connect negotiates the protocol through the SDK. Retries, reconnection,
// multi-round-trip input handling and the standalone SSE stream are disabled.
func (s *Session) Connect(ctx context.Context) error {
	httpClient := &http.Client{
		Transport:     s.wire,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	client := mcp.NewClient(
		&mcp.Implementation{Name: "bk-cli", Version: s.clientVersion},
		&mcp.ClientOptions{
			Capabilities:   &mcp.ClientCapabilities{},
			MultiRoundTrip: &mcp.MultiRoundTripOptions{Disabled: true},
			Logger:         slog.New(slog.DiscardHandler),
		},
	)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             s.server.URL,
		HTTPClient:           httpClient,
		MaxRetries:           -1,
		DisableStandaloneSSE: true,
		MaxEventSize:         MaxResponseBytes,
	}
	s.wire.begin()
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return s.wire.classify(ctx, err, "initialize")
	}
	s.session = session
	if version := s.ProtocolVersion(); !slices.Contains(supportedProtocolVersions, version) {
		return newError(
			CodeProtocolError,
			fmt.Sprintf("The server negotiated unsupported MCP protocol version %q", version),
			"",
		)
	}
	return nil
}

// Reached reports whether any request received a successful HTTP response,
// which separates connection failures from protocol failures.
func (s *Session) Reached() bool { return s.wire.reachedServer() }

// ProtocolVersion returns the negotiated version; call it only after Connect.
func (s *Session) ProtocolVersion() string {
	return s.session.InitializeResult().ProtocolVersion
}

// ResponseHeaders returns the latest response headers, masked.
func (s *Session) ResponseHeaders() map[string]string { return s.wire.responseHeaders() }

// Close ends the MCP session and releases connections.
func (s *Session) Close() {
	if s.session != nil {
		_ = s.session.Close()
	}
	s.wire.base.CloseIdleConnections()
}

// ListTools discovers the complete tool catalog. Any incomplete, oversized,
// cyclic or conflicting catalog is an error, never a partial success.
func (s *Session) ListTools(ctx context.Context) ([]Tool, error) {
	var tools []Tool
	names := map[string]bool{}
	cursors := map[string]bool{}
	cursor, total := "", 0
	for range MaxDiscoveryPages {
		s.wire.begin()
		_, err := s.session.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if err != nil {
			return nil, s.wire.classify(ctx, err, "tools/list")
		}
		response, ok := s.wire.response("tools/list")
		if !ok {
			return nil, newError(CodeProtocolError, "The tools/list response could not be captured", "")
		}
		if total += response.size; total > maxCatalogBytes {
			return nil, newError(
				CodeResponseTooLarge,
				fmt.Sprintf("The tool catalog exceeds the fixed %d-byte limit", maxCatalogBytes),
				"",
			)
		}
		result, _ := response.message["result"].(map[string]any)
		page, err := parseToolPage(result, names)
		if err != nil {
			return nil, err
		}
		tools = append(tools, page...)
		// The SDK has already rejected a non-string nextCursor.
		next, _ := result["nextCursor"].(string)
		if next == "" {
			return tools, nil
		}
		if cursors[next] {
			return nil, newError(CodeDiscoveryIncomplete, "The server repeated a tools/list cursor", "")
		}
		cursors[next], cursor = true, next
	}
	return nil, newError(
		CodeDiscoveryIncomplete,
		fmt.Sprintf("Tool discovery did not finish within %d pages", MaxDiscoveryPages),
		"",
	)
}

func parseToolPage(result map[string]any, names map[string]bool) ([]Tool, error) {
	entries, ok := result["tools"].([]any)
	if !ok {
		return nil, newError(CodeProtocolError, `The tools/list result has no "tools" array`, "")
	}
	tools := make([]Tool, 0, len(entries))
	for _, entry := range entries {
		descriptor, _ := entry.(map[string]any)
		name, _ := descriptor["name"].(string)
		schema, hasSchema := descriptor["inputSchema"].(map[string]any)
		if name == "" || !hasSchema {
			return nil, newError(CodeProtocolError, "A discovered tool has no name or input schema", "")
		}
		if names[name] {
			return nil, newError(
				CodeProtocolError,
				fmt.Sprintf("The server lists tool %q more than once", name),
				"",
			)
		}
		names[name] = true
		tools = append(tools, Tool{Name: name, InputSchema: schema, Descriptor: descriptor})
	}
	return tools, nil
}

// CallTool sends exactly one tools/call and judges its outcome. A returned
// CallResult is never nil; inspect it even when err is non-nil.
func (s *Session) CallTool(ctx context.Context, name string, arguments map[string]any) (*CallResult, error) {
	// Encode arguments ourselves: json.Number values keep their exact text.
	encoded, err := json.Marshal(arguments)
	if err != nil {
		return &CallResult{}, fmt.Errorf("encode arguments: %w", err)
	}
	s.wire.begin()
	_, callErr := s.session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(encoded)})
	response, received := s.wire.response("tools/call")
	var isRPCError bool
	if received {
		_, isRPCError = validRPCError(response.message)
		_, hasError := response.message["error"]
		result, hasResult := response.message["result"].(map[string]any)
		if isRPCResponse(response.message) && !hasError && hasResult &&
			wellFormed(result, s.ProtocolVersion()) {
			outcome, err := judgeResult(result)
			if err != nil {
				return outcome, err
			}
			if callErr != nil {
				return outcome, s.wire.classify(ctx, callErr, "tools/call")
			}
			return outcome, nil
		}
	}
	if request := s.wire.incomingRequest(); request != nil {
		failure := newError(
			CodeCapabilityUnsupported,
			"The server requested an interaction that bk-cli does not support",
			"Nothing was answered or retried; inspect data.unsupported_request",
		)
		failure.Data = map[string]any{"unsupported_request": request}
		return &CallResult{ExecutionUnknown: !isRPCError && s.wire.toolCallSent()}, failure
	}
	if received {
		if isRPCError {
			return &CallResult{}, s.wire.classify(ctx, callErr, "tools/call")
		}
		// A response arrived, but its result or error cannot be interpreted.
		return &CallResult{ExecutionUnknown: true},
			newError(
				CodeProtocolError,
				"The tools/call response does not contain a valid result or JSON-RPC error",
				"",
			)
	}
	failure := s.wire.classify(ctx, callErr, "tools/call")
	return &CallResult{ExecutionUnknown: s.mayHaveExecuted(failure)}, failure
}

// isRPCResponse checks the shared framing. The wire already matched the
// response ID to the pending request.
func isRPCResponse(message map[string]any) bool {
	_, hasMethod := message["method"]
	return message["jsonrpc"] == "2.0" && !hasMethod
}

// validRPCError verifies that the matching response contains a JSON-RPC error.
// A malformed error object does not establish that the server rejected a call.
func validRPCError(message map[string]any) (map[string]any, bool) {
	_, hasResult := message["result"]
	rpcError, ok := message["error"].(map[string]any)
	if !isRPCResponse(message) || hasResult || !ok {
		return nil, false
	}
	code, hasCode := rpcError["code"].(json.Number)
	_, hasMessage := rpcError["message"].(string)
	if !hasCode || !hasMessage {
		return nil, false
	}
	if _, err := code.Int64(); err != nil {
		return nil, false
	}
	return rpcError, true
}

// wellFormed reports whether a tools/call result can be judged: incomplete
// results, or content or structuredContent with an optional boolean isError.
func wellFormed(result map[string]any, protocolVersion string) bool {
	if incomplete(result) {
		return true
	}
	structured, hasStructured := result["structuredContent"]
	if hasStructured && protocolVersion < protocolWithAnyStructuredContent {
		if _, ok := structured.(map[string]any); !ok {
			return false
		}
	}
	if content, present := result["content"]; present {
		if _, ok := content.([]any); !ok {
			return false
		}
	} else if !hasStructured {
		return false
	}
	if value, present := result["isError"]; present {
		_, ok := value.(bool)
		return ok
	}
	return true
}

// judgeResult classifies a well-formed tools/call result.
func judgeResult(result map[string]any) (*CallResult, error) {
	outcome := &CallResult{Result: result}
	if incomplete(result) {
		return outcome, newError(
			CodeCapabilityUnsupported,
			"The tool did not complete: it requires further input or asynchronous handling, which bk-cli does not support",
			"Nothing was continued or polled; inspect data.result",
		)
	}
	if result["isError"] == true {
		return outcome, newError(CodeToolError, "The tool reported an error", "Inspect data.result for details")
	}
	return outcome, nil
}

// incomplete reports whether the result asks for further input or is an
// asynchronous task instead of a final result.
func incomplete(result map[string]any) bool {
	if kind, ok := result["resultType"]; ok && kind != "complete" {
		return true
	}
	for _, key := range []string{"task", "taskId", "inputRequests", "requestState"} {
		if result[key] != nil {
			return true
		}
	}
	return false
}

// mayHaveExecuted reports whether a sent tools/call lacks a decidable answer.
// A 3xx/4xx HTTP answer is a decided rejection; anything else is unknown.
func (s *Session) mayHaveExecuted(failure *Error) bool {
	if !s.wire.toolCallSent() {
		return false
	}
	if status, ok := failure.Data["http_status"].(int); ok && status >= 300 && status < 500 {
		return false
	}
	return true
}
