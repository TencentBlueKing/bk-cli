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
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/textproto"
	"strings"
	"sync"
)

// Fixed limits, enforced while reading rather than after buffering.
const (
	// MaxResponseBytes bounds one JSON response body, one SSE event, and
	// local JSON inputs such as the configuration file and --body.
	MaxResponseBytes = 16 << 20
	// maxCatalogBytes bounds the accumulated tools/list responses.
	maxCatalogBytes = 32 << 20
	// MaxDiscoveryPages bounds tools/list pagination.
	MaxDiscoveryPages = 100
)

var (
	errResponseTooLarge = errors.New("MCP response exceeds the size limit")
	errToolCallReplay   = errors.New("refusing to refresh or replay after tools/call")
)

// alwaysMasked response headers carry credentials or session secrets.
var alwaysMasked = map[string]bool{
	"Authorization": true, "Cookie": true, "Mcp-Session-Id": true,
	"Proxy-Authorization": true, "Set-Cookie": true, "X-Bkapi-Authorization": true,
}

// wire is the HTTP transport underneath the SDK's Streamable HTTP client.
//
// The SDK owns the MCP protocol: negotiation, sessions and SSE handling. The
// wire adds what the CLI contract needs and the SDK cannot provide:
//   - the configured headers on every request, including session cleanup;
//   - at most one tools/call per invocation, no matter what the SDK retries;
//   - size limits applied while the SDK reads each response;
//   - the raw JSON-RPC responses, decoded losslessly, because the SDK decodes
//     schemas, metadata and content into float64;
//   - the HTTP status and network failure behind an SDK error.
//
// One MCP operation runs at a time; begin() starts recording a new one.
type wire struct {
	base      *http.Transport
	headers   http.Header
	userAgent string
	log       io.Writer
	// ctx bounds every request, including SDK requests sent on detached contexts.
	ctx context.Context

	mu        sync.Mutex
	toolCalls int
	pending   map[string]string // request ID -> method, for the current operation
	op        operation
	reached   bool // any request received a 2xx response
}

// operation is what was observed while one SDK call was in progress.
type operation struct {
	responses map[string]*rawResponse // method -> latest JSON-RPC response
	status    int                     // latest HTTP status, excluding session cleanup
	header    http.Header
	netErr    error
	tooLarge  bool
	incoming  map[string]any // first server-initiated request
}

type rawResponse struct {
	message map[string]any
	size    int
}

func newWire(ctx context.Context, headers http.Header, insecure bool, userAgent string, log io.Writer) *wire {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		base = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	base = base.Clone()
	if insecure {
		base.TLSClientConfig = &tls.Config{}
		base.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // Explicit --insecure mirrors curl.
	}
	w := &wire{base: base, headers: headers, userAgent: userAgent, log: log, ctx: ctx}
	w.begin()
	return w
}

// begin starts recording a new MCP operation.
func (w *wire) begin() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending = map[string]string{}
	w.op = operation{responses: map[string]*rawResponse{}}
}

// RoundTrip sends one SDK request with the configured headers and records it.
func (w *wire) RoundTrip(request *http.Request) (*http.Response, error) {
	method, id, err := requestIdentity(request)
	if err != nil {
		return nil, err
	}
	// Auxiliary requests (DELETE cleanup, notifications and replies to server
	// requests) must not overwrite the primary operation's status or headers.
	auxiliary := request.Method == http.MethodDelete ||
		(method != "server/discover" && method != "initialize" &&
			method != "tools/list" && method != "tools/call")
	w.mu.Lock()
	// The SDK can refresh the catalog on a header mismatch before retrying.
	// Keep the first call's response intact and all discovery under ListTools.
	if w.toolCalls > 0 && (method == "tools/list" || method == "tools/call") {
		w.mu.Unlock()
		return nil, errToolCallReplay
	}
	if method == "tools/call" {
		w.toolCalls++
	}
	if method != "" && id != "" {
		w.pending[id] = method
	}
	w.mu.Unlock()

	ctx, cancel := context.WithCancel(request.Context())
	stop := context.AfterFunc(w.ctx, cancel)
	release := func() { stop(); cancel() }
	outgoing := request.Clone(ctx)
	outgoing.Header.Set("User-Agent", w.userAgent)
	maps.Copy(outgoing.Header, w.headers)
	// Never give net/http a way to resend an MCP request body.
	outgoing.GetBody = nil

	response, err := w.base.RoundTrip(outgoing)
	if err != nil {
		release()
		w.logf("mcp: %s %s failed: network error", request.Method, describe(method))
		if !auxiliary || method == "notifications/initialized" {
			w.mu.Lock()
			w.op.netErr = err
			w.mu.Unlock()
		}
		return nil, err
	}
	w.logf("mcp: %s %s -> %d", request.Method, describe(method), response.StatusCode)
	success := response.StatusCode >= 200 && response.StatusCode < 300
	// A failed initialized notification fails Connect. A successful one
	// must leave the initialize response visible.
	if !auxiliary || (method == "notifications/initialized" && !success) {
		w.mu.Lock()
		w.op.status, w.op.header = response.StatusCode, response.Header.Clone()
		w.reached = w.reached || success
		w.mu.Unlock()
	}
	if !success {
		// Read error bodies here: the SDK may discard them, and a non-2xx
		// response can still carry the JSON-RPC error that explains it.
		defer release()
		data, err := io.ReadAll(io.LimitReader(response.Body, MaxResponseBytes+1))
		_ = response.Body.Close()
		if len(data) > MaxResponseBytes {
			w.markTooLarge()
			return nil, errResponseTooLarge
		}
		if err != nil {
			return nil, err
		}
		w.observe(bytes.TrimSpace(data))
		response.Body = io.NopCloser(bytes.NewReader(data))
		return response, nil
	}
	capture := &capturedBody{source: response.Body, wire: w, release: release}
	if strings.HasPrefix(strings.ToLower(response.Header.Get("Content-Type")), "text/event-stream") {
		capture.events = &sseParser{}
	}
	response.Body = capture
	return response, nil
}

// requestIdentity reads the JSON-RPC method and ID of an outgoing request and
// restores the body for sending.
func requestIdentity(request *http.Request) (method, id string, err error) {
	if request.Body == nil || request.Body == http.NoBody {
		return "", "", nil
	}
	data, err := io.ReadAll(request.Body)
	_ = request.Body.Close()
	if err != nil {
		return "", "", err
	}
	// SDK framing adds depth around already validated arguments. Only decode
	// the envelope here, without applying the input depth limit a second time.
	var message struct {
		Method string `json:"method"`
		ID     any    `json:"id"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&message); err != nil {
		return "", "", errors.New("invalid outgoing MCP message")
	}
	id = messageID(message.ID)
	// Notifications have no ID, and replies to server requests have no method.
	if (message.Method == "" || message.Method == "tools/call") && id == "" {
		return "", "", errors.New("missing outgoing MCP message ID")
	}
	request.Body = io.NopCloser(bytes.NewReader(data))
	return message.Method, id, nil
}

// messageID canonicalizes a JSON-RPC ID so requests and responses match.
func messageID(value any) string {
	switch id := value.(type) {
	case json.Number:
		return "n:" + string(id)
	case string:
		return "s:" + id
	}
	return ""
}

func describe(method string) string {
	if method == "" {
		return "(session)"
	}
	return method
}

// observe records one complete JSON-RPC message received from the server.
func (w *wire) observe(data []byte) {
	if len(data) == 0 {
		return
	}
	value, err := decodeJSON(data, false)
	if err != nil {
		return // the SDK reports malformed messages
	}
	message, ok := value.(map[string]any)
	if !ok {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if method, isRequest := message["method"].(string); isRequest {
		if _, hasID := message["id"]; hasID && method != "ping" && w.op.incoming == nil {
			w.op.incoming = message
		}
		return
	}
	id := messageID(message["id"])
	if method, ok := w.pending[id]; ok {
		// The SDK uses the first matching response, even if a read contains
		// several events for the same request.
		delete(w.pending, id)
		w.op.responses[method] = &rawResponse{message: message, size: len(data)}
	}
}

func (w *wire) markTooLarge() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.op.tooLarge = true
}

// response returns the raw JSON-RPC response to the latest request of method
// in the current operation.
func (w *wire) response(method string) (*rawResponse, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	response, ok := w.op.responses[method]
	return response, ok
}

func (w *wire) incomingRequest() map[string]any {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.op.incoming
}

func (w *wire) toolCallSent() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.toolCalls > 0
}

func (w *wire) reachedServer() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.reached
}

// responseHeaders returns the latest response headers with configured and
// credential-bearing headers masked.
func (w *wire) responseHeaders() map[string]string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.op.header == nil {
		return nil
	}
	masked := make(map[string]string, len(w.op.header))
	for name, values := range w.op.header {
		canonical := textproto.CanonicalMIMEHeaderKey(name)
		if _, configured := w.headers[canonical]; configured || alwaysMasked[canonical] {
			masked[name] = MaskedValue
		} else {
			masked[name] = strings.Join(values, ", ")
		}
	}
	return masked
}

// classify explains an SDK error for an operation using what the wire saw.
func (w *wire) classify(ctx context.Context, err error, method string) *Error {
	if ctx.Err() != nil {
		return newError(
			CodeTimeout,
			"The MCP operation timed out or was cancelled",
			"Increase --timeout if the server is slow",
		)
	}
	w.mu.Lock()
	op := w.op
	w.mu.Unlock()
	if op.tooLarge || errors.Is(err, errResponseTooLarge) {
		return newError(
			CodeResponseTooLarge,
			fmt.Sprintf("An MCP response exceeds the fixed %d-byte limit", MaxResponseBytes),
			"",
		)
	}
	switch {
	case op.status == http.StatusUnauthorized:
		return withStatus(newError(
			CodeAuthRequired,
			"The MCP server rejected the request as unauthenticated; the configured credentials are missing or no longer valid",
			"Update the headers of this server in the selected configuration file",
		), op.status)
	case op.status == http.StatusForbidden:
		return withStatus(newError(
			CodePermissionDenied,
			"The MCP server denied permission for this identity",
			"Check the permissions of the configured identity for this server, tool and business resource",
		), op.status)
	case op.status >= 300 && op.status < 400:
		return withStatus(newError(
			CodeConnectionError,
			"The MCP endpoint answered with a redirect, which is not followed",
			"Configure the final endpoint URL directly",
		), op.status)
	}
	if response, ok := op.responses[method]; ok {
		if rpcError, ok := validRPCError(response.message); ok {
			failure := newError(CodeProtocolError, "The MCP server returned a JSON-RPC error", "")
			failure.Data = map[string]any{"rpc_error": rpcError}
			return failure
		}
	}
	if op.status != 0 && (op.status < 200 || op.status >= 300) {
		return withStatus(newError(
			CodeConnectionError,
			fmt.Sprintf("The MCP endpoint returned HTTP %d", op.status),
			"Check the configured endpoint URL and the server status",
		), op.status)
	}
	if op.netErr != nil {
		return newError(
			CodeConnectionError,
			"Cannot reach the MCP endpoint: "+op.netErr.Error(),
			"Check the endpoint URL, network and TLS settings",
		)
	}
	// SDK errors may include session IDs, even when response headers are masked.
	return newError(CodeProtocolError, "Invalid MCP response during "+method, "")
}

func withStatus(err *Error, status int) *Error {
	err.Data = map[string]any{"http_status": status}
	return err
}

func (w *wire) logf(format string, args ...any) {
	if w.log != nil {
		_, _ = fmt.Fprintf(w.log, format+"\n", args...)
	}
}

// capturedBody passes a successful response through to the SDK unchanged
// while bounding it and recording the JSON-RPC messages it carries.
type capturedBody struct {
	source  io.ReadCloser
	wire    *wire
	release func()
	events  *sseParser // nil for a plain JSON response
	data    []byte     // JSON response buffer
	done    bool
}

func (b *capturedBody) Read(p []byte) (int, error) {
	n, err := b.source.Read(p)
	if b.events != nil {
		for _, message := range b.events.feed(p[:n]) {
			b.wire.observe(message)
		}
		if b.events.tooLarge {
			b.wire.markTooLarge()
			return 0, errResponseTooLarge
		}
		if errors.Is(err, io.EOF) && !b.done {
			b.done = true
			if message := b.events.flush(); message != nil {
				b.wire.observe(message)
			}
		}
		return n, err
	}
	if len(b.data)+n > MaxResponseBytes {
		b.wire.markTooLarge()
		return 0, errResponseTooLarge
	}
	b.data = append(b.data, p[:n]...)
	if errors.Is(err, io.EOF) && !b.done {
		b.done = true
		b.wire.observe(bytes.TrimSpace(b.data))
	}
	return n, err
}

// Close releases the request's cancellation hook and the response body.
func (b *capturedBody) Close() error {
	b.release()
	return b.source.Close()
}

// sseParser extracts the data of "message" events from a text/event-stream
// and bounds the size of each event.
type sseParser struct {
	line     []byte
	data     []byte
	event    string
	size     int
	afterCR  bool
	tooLarge bool
}

func (p *sseParser) feed(chunk []byte) [][]byte {
	var messages [][]byte
	for _, c := range chunk {
		// Delay dispatching a bare CR until the next byte so both bytes of a
		// CRLF pair are counted in the current event budget.
		if p.afterCR {
			p.afterCR = false
			if c != '\n' {
				if message := p.endLine(); message != nil {
					messages = append(messages, message)
				}
			}
		}
		p.size++
		if p.size > MaxResponseBytes {
			p.tooLarge = true
			return messages
		}
		if c == '\r' {
			p.afterCR = true
			continue
		}
		if c == '\n' {
			if message := p.endLine(); message != nil {
				messages = append(messages, message)
			}
			continue
		}
		p.line = append(p.line, c)
	}
	return messages
}

// flush commits a pending trailing line and event at EOF, matching the SDK's
// SSE reader when a server closes the stream without a final blank line.
func (p *sseParser) flush() []byte {
	if p.afterCR || len(p.line) > 0 {
		p.afterCR = false
		if message := p.endLine(); message != nil {
			return message
		}
	}
	return p.dispatch()
}

// endLine processes one complete line and returns an event's data when a
// blank line dispatches it.
func (p *sseParser) endLine() []byte {
	line := p.line
	p.line = nil
	if len(line) == 0 {
		return p.dispatch()
	}
	field, value, _ := bytes.Cut(line, []byte{':'})
	value = bytes.TrimPrefix(value, []byte{' '})
	switch string(field) {
	case "data":
		p.data = append(append(p.data, value...), '\n')
	case "event":
		p.event = string(value)
	}
	return nil
}

func (p *sseParser) dispatch() []byte {
	data, event := p.data, p.event
	p.data, p.event, p.size = nil, "", 0
	if len(data) == 0 || (event != "" && event != "message") {
		return nil
	}
	return bytes.TrimSuffix(data, []byte{'\n'})
}
