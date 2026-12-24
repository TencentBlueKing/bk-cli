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
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/validate"
)

// configFileName is local to one bk-cli context.
const configFileName = "mcp.json"

const listHint = "Run 'bk-cli mcp --list' with the same --config path"

// TransportHTTP is the only supported transport: MCP Streamable HTTP. Entries
// may also spell it "streamable-http", as some other clients do.
const TransportHTTP = "http"

const transportStreamableHTTP = "streamable-http"

// MaskedValue replaces every configured header value in all displayed output.
const MaskedValue = "***"

// Config is one loaded MCP configuration file. Files are never merged.
type Config struct {
	File    string
	Servers []*Server // sorted by name
	// Unsupported are entries bk-cli cannot use, such as stdio servers shared
	// with other clients. They do not prevent using the other servers, are
	// reported only when selected, and are kept unchanged by add/remove.
	Unsupported []UnsupportedServer // sorted by name
}

// UnsupportedServer is a configuration entry that bk-cli skips.
type UnsupportedServer struct {
	Name   string
	Reason string
}

// Server is one named entry from mcpServers.
type Server struct {
	Name       string
	URL        string
	ConfigFile string
	headers    map[string]string // configured name -> value
}

// ResolveContextConfig returns the selected name and file without loading API settings
// or credentials. Never guess an environment or change the active selection.
func ResolveContextConfig(name string) (string, string, error) {
	if name == "" {
		active, err := config.ActiveContextName()
		if err != nil {
			return "", "", newError(
				"read_active_failed",
				err.Error(),
				"Use --context NAME or --config PATH",
			)
		}
		if active == "" {
			return "", "", newError(
				"context_not_found",
				"No active context",
				"Run 'bk-cli context list' and select with --context NAME or 'bk-cli context use NAME'. "+
					"For a new setup, use 'bk-cli context init' or --config PATH.",
			)
		}
		name = active
	}
	if err := validate.ValidateContextName(name); err != nil {
		return "", "", newError(
			"invalid_context_name",
			err.Error(),
			"Run 'bk-cli context list' to see available contexts",
		)
	}
	if !config.ContextExists(name) {
		return "", "", newError("context_not_found", fmt.Sprintf("Context %q not found", name),
			"Run 'bk-cli context list', then pass --context NAME or switch with 'bk-cli context use NAME'")
	}
	path, err := configPath(filepath.Join(config.ContextDir(name), configFileName))
	return name, path, err
}

func configPath(path string) (string, error) {
	if path == "" {
		return "", configError("MCP configuration path is required")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", newError(CodeInvalidConfig, "Cannot resolve the MCP configuration path", "")
	}
	return absolute, nil
}

// LoadConfig reads and structurally validates the selected file. Credentials
// are validated later, and only for the server actually used.
func LoadConfig(explicit string) (*Config, error) {
	path, err := configPath(explicit)
	if err != nil {
		return nil, err
	}
	cfg, _, err := loadDocument(path, false)
	return cfg, err
}

// loadDocument also returns the raw document, so add and remove can rewrite it
// with unsupported entries kept exactly as decoded. With allowMissing, a
// missing file is an empty configuration.
func loadDocument(path string, allowMissing bool) (*Config, map[string]any, error) {
	data, err := readConfigFile(path)
	var failure *Error
	if allowMissing && errors.As(err, &failure) && failure.Code == CodeConfigNotFound {
		return &Config{File: path}, map[string]any{"mcpServers": map[string]any{}}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	document, err := DecodeObject(data)
	if err != nil {
		return nil, nil, configError(fmt.Sprintf("%s: %v", path, err))
	}
	servers, unsupported, err := parseServers(document)
	if err != nil {
		return nil, nil, configError(fmt.Sprintf("%s: %v", path, err))
	}
	for _, server := range servers {
		server.ConfigFile = path
	}
	return &Config{File: path, Servers: servers, Unsupported: unsupported}, document, nil
}

func configNotFound(path string) *Error {
	return newError(
		CodeConfigNotFound,
		"MCP configuration file not found: "+path,
		"Check --config PATH or create the file with 'bk-cli mcp add SERVER URL --config PATH'",
	)
}

func readConfigFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, configNotFound(path)
	}
	if err != nil {
		return nil, configError("cannot read " + path)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, MaxResponseBytes+1))
	if err != nil {
		return nil, configError("cannot read " + path)
	}
	if len(data) > MaxResponseBytes {
		return nil, configError(fmt.Sprintf("%s exceeds %d bytes", path, MaxResponseBytes))
	}
	return data, nil
}

// Server returns the named server; names match exactly and case-sensitively.
// Selecting an unsupported entry reports why it cannot be used.
func (c *Config) Server(name string) (*Server, error) {
	for _, server := range c.Servers {
		if server.Name == name {
			return server, nil
		}
	}
	for _, entry := range c.Unsupported {
		if entry.Name == name {
			return nil, configError(fmt.Sprintf("%s: %s", c.File, entry.Reason))
		}
	}
	hint := listHint
	if len(c.Servers) == 0 {
		hint = "The configuration file defines no servers"
	}
	return nil, newError(
		CodeServerNotFound,
		fmt.Sprintf("MCP server %q is not defined in %s", name, c.File),
		hint,
	)
}

// parseServers fails only when the file itself is unusable. Each entry is
// validated on its own; entries that fail are returned as unsupported.
func parseServers(document map[string]any) ([]*Server, []UnsupportedServer, error) {
	if _, ok := document["mcpServers"]; !ok {
		if _, ok := document["servers"]; ok {
			return nil, nil, errors.New(
				`the "servers" format is not supported; use a top-level "mcpServers" object`,
			)
		}
		return nil, nil, errors.New(`missing top-level "mcpServers" object`)
	}
	if err := rejectUnknownKeys("configuration", document, "mcpServers"); err != nil {
		return nil, nil, err
	}
	entries, ok := document["mcpServers"].(map[string]any)
	if !ok {
		return nil, nil, errors.New(`"mcpServers" must be an object`)
	}
	servers := make([]*Server, 0, len(entries))
	var unsupported []UnsupportedServer
	for name, raw := range entries {
		server, err := parseServer(name, raw)
		if err != nil {
			unsupported = append(unsupported, UnsupportedServer{Name: name, Reason: err.Error()})
			continue
		}
		servers = append(servers, server)
	}
	sort.Slice(servers, func(i, j int) bool { return servers[i].Name < servers[j].Name })
	sort.Slice(unsupported, func(i, j int) bool { return unsupported[i].Name < unsupported[j].Name })
	return servers, unsupported, nil
}

func parseServer(name string, raw any) (*Server, error) {
	if err := validateServerName(name); err != nil {
		return nil, err
	}
	entry, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("server %q must be an object", name)
	}
	transport, ok := entry["type"].(string)
	switch {
	case !ok && entry["command"] != nil:
		return nil, fmt.Errorf(`server %q: stdio servers are not supported; only Streamable HTTP is`, name)
	case !ok:
		return nil, fmt.Errorf(`server %q: "type" must be "http" or "streamable-http"`, name)
	case transport != TransportHTTP && transport != transportStreamableHTTP:
		return nil, fmt.Errorf(
			`server %q: unsupported type %q; only "http" or "streamable-http" (Streamable HTTP) is supported`,
			name,
			transport,
		)
	}
	if err := rejectUnknownKeys(fmt.Sprintf("server %q", name), entry, "type", "url", "headers"); err != nil {
		return nil, err
	}
	endpoint, ok := entry["url"].(string)
	if !ok {
		return nil, fmt.Errorf(`server %q: "url" must be a string`, name)
	}
	if err := validateEndpoint(endpoint); err != nil {
		return nil, fmt.Errorf("server %q: %w", name, err)
	}
	headers, err := parseHeaders(entry["headers"])
	if err != nil {
		return nil, fmt.Errorf("server %q: %w", name, err)
	}
	return &Server{Name: name, URL: endpoint, headers: headers}, nil
}

// rejectUnknownKeys reports the first unknown key in sorted order, so the
// message is stable across runs.
func rejectUnknownKeys(owner string, object map[string]any, allowed ...string) error {
	keys := make([]string, 0, len(object))
	for key := range object {
		if !slices.Contains(allowed, key) {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys)
	return fmt.Errorf("%s: unsupported field %q", owner, keys[0])
}

func validateServerName(name string) error {
	if name == "" {
		return errors.New("server names must not be empty")
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("server name %q must not start with '-'", name)
	}
	if ReservedServerName(name) {
		return fmt.Errorf("server name %q is reserved for the 'bk-cli mcp %s' command", name, name)
	}
	for _, r := range name {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return fmt.Errorf("server name %q must not contain whitespace or control characters", name)
		}
	}
	return nil
}

// ReservedServerName reports whether name is an mcp subcommand.
func ReservedServerName(name string) bool { return name == "add" || name == "remove" }

func validateEndpoint(endpoint string) error {
	for _, r := range endpoint {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return errors.New(`"url" must not contain whitespace or control characters`)
		}
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return errors.New(`"url" must be an absolute http or https URL`)
	}
	if parsed.User != nil {
		return errors.New(`"url" must not contain user information; put credentials in headers`)
	}
	if strings.Contains(endpoint, "#") {
		return errors.New(`"url" must not contain a fragment`)
	}
	return nil
}

// reservedHeaders are owned by the HTTP stack or the MCP transport.
var reservedHeaders = map[string]bool{
	"Accept": true, "Accept-Encoding": true, "Connection": true, "Content-Length": true,
	"Content-Type": true, "Host": true, "Keep-Alive": true, "Last-Event-Id": true,
	"Proxy-Connection": true, "Te": true, "Trailer": true, "Transfer-Encoding": true, "Upgrade": true,
}

func parseHeaders(raw any) (map[string]string, error) {
	if raw == nil {
		return nil, nil
	}
	entries, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New(`"headers" must be an object of strings`)
	}
	headers := make(map[string]string, len(entries))
	seen := map[string]string{}
	for name, rawValue := range entries {
		if validate.ValidateHeaderName(name) != nil {
			return nil, fmt.Errorf("invalid header name %q", name)
		}
		canonical := textproto.CanonicalMIMEHeaderKey(name)
		if previous, ok := seen[canonical]; ok {
			return nil, fmt.Errorf("headers %q and %q differ only in case", previous, name)
		}
		seen[canonical] = name
		if reservedHeaders[canonical] || strings.HasPrefix(canonical, "Mcp-") {
			return nil, fmt.Errorf(
				"header %q is managed by the MCP transport and cannot be configured",
				name,
			)
		}
		value, ok := rawValue.(string)
		if !ok {
			return nil, fmt.Errorf("header %q must have a string value", name)
		}
		// The shared validator echoes the value; report only the name.
		if validate.ValidateHeaderValue(value) != nil {
			return nil, fmt.Errorf("header %q contains line breaks or control characters", name)
		}
		headers[name] = value
	}
	return headers, nil
}

// MaskedHeaders returns every configured header name with a fixed masked value.
func (s *Server) MaskedHeaders() map[string]string {
	masked := make(map[string]string, len(s.headers))
	for name := range s.headers {
		masked[name] = MaskedValue
	}
	return masked
}

// HasHeaders reports whether the server sends any configured header.
func (s *Server) HasHeaders() bool { return len(s.headers) > 0 }

// RequestHeaders validates the recognised authentication headers of this
// server and returns the exact headers to send on every MCP HTTP request.
func (s *Server) RequestHeaders() (http.Header, error) {
	headers := make(http.Header, len(s.headers))
	for name, value := range s.headers {
		headers.Set(name, value)
	}
	authorization, bkAuthorization := headers.Values("Authorization"), headers.Values("X-Bkapi-Authorization")
	if authorization != nil && bkAuthorization != nil {
		return nil, newError(
			CodeAuthConflict,
			fmt.Sprintf("server %q configures both Authorization and X-Bkapi-Authorization", s.Name),
			"Keep exactly one authentication header for the server",
		)
	}
	if authorization != nil {
		if err := validateAuthorization(authorization[0]); err != nil {
			return nil, configError(fmt.Sprintf("server %q: Authorization %v", s.Name, err))
		}
	}
	if bkAuthorization != nil {
		if err := validateBKAuthorization(bkAuthorization[0]); err != nil {
			return nil, configError(fmt.Sprintf("server %q: X-Bkapi-Authorization %v", s.Name, err))
		}
	}
	return headers, nil
}

func validateAuthorization(value string) error {
	scheme, credentials, _ := strings.Cut(strings.TrimSpace(value), " ")
	if scheme == "" {
		return errors.New("must not be empty")
	}
	if strings.EqualFold(scheme, "Bearer") {
		token := strings.TrimSpace(credentials)
		if token == "" || strings.ContainsAny(token, " \t") {
			return errors.New("must be 'Bearer <token>' with a non-empty token")
		}
	}
	return nil
}

// validateBKAuthorization accepts exactly the supported BlueKing forms:
// {"access_token"} alone, or app code + secret with one of bk_ticket/bk_token.
func validateBKAuthorization(value string) error {
	fields, err := DecodeObject([]byte(value))
	if err != nil {
		return errors.New("must be a JSON object string")
	}
	for key, raw := range fields {
		text, ok := raw.(string)
		if !ok || strings.TrimSpace(text) == "" {
			return fmt.Errorf("field %q must be a non-empty string", key)
		}
	}
	has := func(key string) bool { _, ok := fields[key]; return ok }
	if has("access_token") {
		if len(fields) != 1 {
			return errors.New(`"access_token" must not be combined with other fields`)
		}
		return nil
	}
	if !has("bk_app_code") || !has("bk_app_secret") || has("bk_ticket") == has("bk_token") {
		return errors.New(
			`must contain "access_token" alone, or "bk_app_code", "bk_app_secret" and exactly one of "bk_ticket"/"bk_token"`,
		)
	}
	if len(fields) != 3 {
		return errors.New("contains unsupported fields")
	}
	return nil
}
