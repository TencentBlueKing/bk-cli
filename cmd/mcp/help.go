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

package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

const generalHelp = `Discover and call tools of configured remote MCP servers (Streamable HTTP).

Usage:
  bk-cli mcp add <name> <url> [--header 'Name: value' ...]   Add a server to the configuration
  bk-cli mcp remove <name>                  Remove a server from the configuration
  bk-cli mcp --list                         List configured servers (local, no network)
  bk-cli mcp <server>                       Show how to use a server (local, no network)
  bk-cli mcp <server> --check               Check connection, protocol and full tool discovery
  bk-cli mcp <server> --tools               List all tools with their schemas
  bk-cli mcp <server> <tool> --help         Show a tool's options (reads its schema; does not call it)
  bk-cli mcp <server> <tool> [--name value ...]
  bk-cli mcp <server> <tool> --body '<json>' | --body @file | --body -
  bk-cli mcp <server> <tool> --body '<json>' --dry-run

Configuration:
  Each context has its own ~/.bk-cli/contexts/<name>/mcp.json.
  BK_CLI_CONFIG_DIR overrides ~/.bk-cli. Choose a context with --context or
  'bk-cli context use'. There is no global fallback. Before the first add,
  --list returns an empty list for that context.
  If a server is missing, run 'bk-cli context list' and check the target with
  'bk-cli mcp --list --context <name>'. Repeat --context on each command.
  Use --config instead of --context to work with a standalone file.

  {"mcpServers": {"demo": {"type": "http", "url": "https://mcp.example.com/demo/mcp/",
    "headers": {"Authorization": "Bearer <token>"}}}}

  Header values are sent exactly as written; no environment variables are expanded.
  Authentication comes only from the server's headers, never from bk-cli contexts.

Options:
  --context <name>     Use this context for this invocation only
  --config <path>      Use only this file, without a context (excludes --context)
  --body <json>        Complete tool arguments object: inline JSON, @file or - (stdin)
  --timeout <duration> Total time for connecting, discovery and the call (default 60s)
  --jq <expression>    Project the final JSON envelope
  --dry-run            Preview a --body call offline, without connecting
  --insecure           Skip HTTPS certificate verification
  -v, --verbose        Write masked diagnostics to stderr
  -h, --help           Show help

Examples:
  bk-cli mcp add demo https://mcp.example.com/demo/mcp/ --header 'Authorization: Bearer <token>'
  bk-cli mcp --list
  bk-cli mcp --list --context test
  bk-cli mcp --list --config ./mcp.json
  bk-cli mcp demo --check
  bk-cli mcp demo --tools --jq '.data.tools[].name'
  bk-cli mcp demo search --help
  bk-cli mcp demo search --keyword 'gateway error' --limit 20 --enabled=true
  bk-cli mcp demo search --body @arguments.json
  bk-cli mcp demo search --body '{}' --dry-run
  bk-cli mcp demo --help -- --check  # Help for a tool named --check
  bk-cli mcp demo --body '{}' -- --check

Put all options before -- when a tool name starts with a dash.

Each invocation sends at most one tools/call and never retries it. Tools may
have side effects; a successful discovery does not prove business permissions.
`

var actionHelp = map[string]string{
	"add": `Add a remote MCP server (Streamable HTTP) to the configuration file.

Usage:
  bk-cli mcp add <name> <url> [--header 'Name: value' ...] [--context <name> | --config <path>]

Creates the file with owner-only permissions when it does not exist. To replace
a server, remove it first using the same --context or --config option if specified.
Header values are stored and sent exactly as given, and are validated before
the file is written. Values passed on the command line may remain in shell history.

Examples:
  bk-cli mcp add demo https://mcp.example.com/demo/mcp/ --header 'Authorization: Bearer <token>'
  bk-cli mcp add demo-app https://mcp.example.com/demo/mcp/ \
    --header 'X-Bkapi-Authorization: {"access_token":"<token>"}'
  bk-cli mcp add public-docs https://mcp.example.com/public/mcp/
`,
	"remove": `Remove a server from the MCP configuration file.

Usage:
  bk-cli mcp remove <name> [--context <name> | --config <path>]
`,
}

func writeServerHelp(w io.Writer, server *mcpclient.Server) error {
	headers := "(none)"
	if server.HasHeaders() {
		names := make([]string, 0)
		for name := range server.MaskedHeaders() {
			names = append(names, name+": "+mcpclient.MaskedValue)
		}
		sort.Strings(names)
		headers = strings.Join(names, ", ")
	}
	_, err := fmt.Fprintf(w, `MCP server %[1]q

Config:    %[2]s
Transport: Streamable HTTP
URL:       %[3]s
Headers:   %[4]s

Usage:
  bk-cli mcp %[5]s --check               Check connection, protocol and full tool discovery
  bk-cli mcp %[5]s --tools               List all tools with their schemas
  bk-cli mcp %[5]s <tool> --help         Show a tool's options
  bk-cli mcp %[5]s <tool> [--name value ...] | --body '<json>'

Repeat any --context or --config option when running these examples.
This help is local: the server was not contacted.
`, server.Name, server.ConfigFile, server.URL, headers, shellArgument(server.Name))
	return err
}

func writeToolHelp(w io.Writer, server string, tool mcpclient.Tool) error {
	var b strings.Builder
	fmt.Fprintf(&b, "Tool %q on MCP server %q\n", tool.Name, server)
	if title, ok := tool.Descriptor["title"].(string); ok && title != "" {
		fmt.Fprintf(&b, "\n%s\n", title)
	}
	if description, ok := tool.Descriptor["description"].(string); ok && description != "" {
		fmt.Fprintf(&b, "\n%s\n", strings.TrimSpace(description))
	}
	command := "bk-cli mcp " + shellArgument(server)
	toolArg := shellArgument(tool.Name)
	prefix, suffix := command+" "+toolArg, ""
	if looksLikeOption(tool.Name) {
		prefix, suffix = command, " -- "+toolArg
	}
	fmt.Fprintf(&b, "\nUsage:\n  %s [options]%s\n", prefix, suffix)
	fmt.Fprintf(&b, "  %s --body '<arguments JSON>'%s\n", prefix, suffix)

	var options, bodyOnly []mcpclient.Parameter
	for _, parameter := range mcpclient.Parameters(tool.InputSchema) {
		if parameter.BodyOnly == "" {
			options = append(options, parameter)
		} else {
			bodyOnly = append(bodyOnly, parameter)
		}
	}
	if len(options) > 0 {
		b.WriteString("\nOptions (only the values you pass are sent):\n")
		table := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
		for _, parameter := range options {
			_, _ = fmt.Fprintf(table, "  %s\t%s\n", optionUsage(parameter), optionDetails(parameter))
		}
		_ = table.Flush()
	}
	if len(bodyOnly) > 0 {
		b.WriteString("\nArguments accepted only through --body:\n")
		for _, parameter := range bodyOnly {
			required := ""
			if parameter.Required {
				required = "required, "
			}
			fmt.Fprintf(&b, "  %s (%s%s)\n", parameter.Name, required, parameter.BodyOnly)
		}
	}
	if annotations, ok := tool.Descriptor["annotations"].(map[string]any); ok && len(annotations) > 0 {
		fmt.Fprintf(&b, "\nAnnotations: %s\n", compactJSON(annotations))
	}
	b.WriteString(`
Notes:
  Repeat any --context or --config option when calling this tool.
  Put all options before -- when a tool name starts with a dash.
  --body is the complete arguments object and replaces all named options.
  Pass it as inline JSON, @file, or - (stdin).
  Booleans are written --name=true or --name=false; arrays and objects take JSON.
  Required fields, basic types and enums are checked locally; the server
  validates everything else.
`)
	query := ".data.tools[] | select(.name == " + compactJSON(tool.Name) + ") | .inputSchema"
	fmt.Fprintf(&b, "  Full input schema: %s --tools --jq %s\n", command, shellArgument(query))
	_, err := io.WriteString(w, b.String())
	return err
}

var simpleShellArgument = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)

// shellArgument renders a single argument in a POSIX shell example.
func shellArgument(value string) string {
	if simpleShellArgument.MatchString(value) {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

func optionUsage(parameter mcpclient.Parameter) string {
	if parameter.Type == "boolean" {
		return "--" + parameter.Name + "=<true|false>"
	}
	return "--" + parameter.Name + " <" + parameter.Type + ">"
}

func optionDetails(parameter mcpclient.Parameter) string {
	var parts []string
	if parameter.Required {
		parts = append(parts, "(required)")
	}
	if parameter.Description != "" {
		parts = append(parts, strings.Join(strings.Fields(parameter.Description), " "))
	}
	if len(parameter.Enum) > 0 {
		parts = append(parts, "one of "+compactJSON(parameter.Enum))
	}
	return strings.Join(parts, " ")
}

func compactJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(data)
}
