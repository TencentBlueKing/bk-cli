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
	"strings"
	"text/tabwriter"

	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

func writeToolHelp(w io.Writer, server string, tool mcpclient.Tool) error {
	var b strings.Builder
	fmt.Fprintf(&b, "Tool %q on MCP server %q\n", tool.Name, server)
	if title, ok := tool.Descriptor["title"].(string); ok && title != "" {
		fmt.Fprintf(&b, "\n%s\n", title)
	}
	if description, ok := tool.Descriptor["description"].(string); ok && description != "" {
		fmt.Fprintf(&b, "\n%s\n", strings.TrimSpace(description))
	}
	command := "bk-cli mcp call " + shellArgument(server)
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
	fmt.Fprintf(
		&b,
		"  Full input schema: bk-cli mcp tools %s --jq %s\n",
		shellArgument(server),
		shellArgument(query),
	)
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
