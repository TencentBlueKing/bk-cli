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

// Package mcpclient loads MCP server configuration and runs one bounded,
// non-replaying MCP operation per CLI invocation over Streamable HTTP.
//
// It never reads bk-cli contexts or stored credentials: the selected server's
// configured headers are the only source of authentication.
package mcpclient

// Error codes are part of the machine-readable CLI contract.
const (
	// Local input, configuration and usage errors.
	CodeInvalidConfig     = "invalid_mcp_config"
	CodeConfigNotFound    = "mcp_config_not_found"
	CodeServerNotFound    = "mcp_server_not_found"
	CodeServerExists      = "mcp_server_exists"
	CodeAuthConflict      = "mcp_auth_conflict"
	CodeInvalidArguments  = "invalid_mcp_arguments"
	CodeUnsupportedOption = "unsupported_option"
	CodeToolNotFound      = "mcp_tool_not_found"

	// Remote and runtime errors.
	CodeAuthRequired          = "mcp_auth_required"
	CodePermissionDenied      = "mcp_permission_denied"
	CodeConnectionError       = "mcp_connection_error"
	CodeTimeout               = "mcp_timeout"
	CodeProtocolError         = "mcp_protocol_error"
	CodeDiscoveryIncomplete   = "mcp_discovery_incomplete"
	CodeResponseTooLarge      = "mcp_response_too_large"
	CodeToolError             = "mcp_tool_error"
	CodeCapabilityUnsupported = "mcp_capability_unsupported"
)

// Error is a classified MCP failure. Messages never contain header values or
// configuration content; remote payloads travel separately in Data.
type Error struct {
	Code    string
	Message string
	Hint    string
	// Data carries safe structured details such as an HTTP status or a
	// server-provided JSON-RPC error object.
	Data map[string]any
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func newError(code, message, hint string) *Error {
	return &Error{Code: code, Message: message, Hint: hint}
}

func configError(message string) *Error {
	return newError(CodeInvalidConfig, message, "Fix the selected MCP configuration file")
}

func argumentError(message string) *Error {
	return newError(CodeInvalidArguments, message, "Run the tool with --help to see its parameters")
}
