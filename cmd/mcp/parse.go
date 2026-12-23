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
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

// invocation is one parsed `bk-cli mcp ...` command line.
type invocation struct {
	// action is "add" or "remove" for the configuration subcommands; server
	// is then the server being added or removed.
	action       string
	server, tool string
	url          string
	headers      []string // raw --header values for add, in order
	given        map[string]bool

	configPath  string
	contextName string
	body        string
	bodySet     bool
	timeout     time.Duration

	list, check, tools, help, dryRun, verbose, insecure bool

	named []mcpclient.NamedArgument
}

var shortOptions = map[string]string{"h": "help", "v": "verbose"}

// parseInvocation parses arguments by hand: tool options are only known after
// remote discovery, so unknown long options are collected as tool arguments.
// --jq is compiled here, before any configuration, stdin or network access.
func parseInvocation(cmd *cobra.Command, args []string) (*invocation, error) {
	inv := &invocation{timeout: config.DefaultTimeout, given: map[string]bool{}}
	switches := inv.switches()
	var positionals []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			positionals = append(positionals, arg)
			continue
		}
		name, value, hasValue, err := splitOption(arg)
		if err != nil {
			return nil, err
		}
		if switches[name] == nil {
			if inv.given[name] && name != "header" {
				return nil, usageError(fmt.Sprintf("--%s is given more than once", name))
			}
			if !hasValue {
				if i+1 >= len(args) || looksLikeOption(args[i+1]) {
					return nil, usageError(
						fmt.Sprintf("--%s requires a value; use --%s=<value>", name, name),
					)
				}
				i++
				value = args[i]
			}
		}
		inv.given[name] = true
		if err := inv.apply(cmd, switches[name], name, value, hasValue); err != nil {
			return nil, err
		}
	}
	if err := inv.setPositionals(positionals); err != nil {
		return nil, err
	}
	return inv, inv.validate()
}

func looksLikeOption(arg string) bool {
	return len(arg) > 1 && strings.HasPrefix(arg, "-")
}

func splitOption(arg string) (name, value string, hasValue bool, err error) {
	if strings.HasPrefix(arg, "--") {
		name, value, hasValue = strings.Cut(arg[2:], "=")
		if name == "" {
			return "", "", false, usageError(fmt.Sprintf("invalid option %q", arg))
		}
		return name, value, hasValue, nil
	}
	short, value, hasValue := strings.Cut(arg[1:], "=")
	long, ok := shortOptions[short]
	if !ok {
		return "", "", false, unsupported(
			fmt.Sprintf("unknown short option %q; tool options use the --name form", "-"+short),
		)
	}
	return long, value, hasValue, nil
}

// switches maps each boolean option to the field it sets.
func (inv *invocation) switches() map[string]*bool {
	return map[string]*bool{
		"list": &inv.list, "check": &inv.check, "tools": &inv.tools, "help": &inv.help,
		"dry-run": &inv.dryRun, "verbose": &inv.verbose, "insecure": &inv.insecure,
	}
}

func (inv *invocation) apply(cmd *cobra.Command, target *bool, name, value string, hasValue bool) error {
	if target != nil {
		enabled := true
		if hasValue {
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return usageError(fmt.Sprintf("--%s expects true or false", name))
			}
			enabled = parsed
		}
		*target = enabled
		return nil
	}
	// Every CLI option must be reserved, so a tool property can never take it.
	if !mcpclient.ReservedOption(name) {
		inv.named = append(inv.named, mcpclient.NamedArgument{Name: name, Value: value})
		return nil
	}
	switch name {
	case "config":
		if strings.TrimSpace(value) == "" {
			return usageError("--config requires a non-empty path")
		}
		inv.configPath = value
	case "body":
		inv.body, inv.bodySet = value, true
	case "header":
		inv.headers = append(inv.headers, value)
	case "timeout":
		timeout, err := time.ParseDuration(value)
		if err != nil || timeout <= 0 {
			return usageError("--timeout expects a positive duration such as 30s or 2m")
		}
		inv.timeout = timeout
	case "jq":
		if err := cmd.Flags().Set("jq", value); err != nil {
			return &mcpclient.Error{
				Code:    "command_error",
				Message: err.Error(),
				Hint:    "Fix the --jq expression",
			}
		}
	case "context":
		if strings.TrimSpace(value) == "" {
			return usageError("--context requires a non-empty name")
		}
		inv.contextName = value
	default:
		return unsupported(fmt.Sprintf("--%s is not supported by mcp", name))
	}
	return nil
}

func (inv *invocation) setPositionals(positionals []string) error {
	if len(positionals) > 0 && mcpclient.ReservedServerName(positionals[0]) {
		return inv.setActionPositionals(positionals)
	}
	if len(positionals) > 2 {
		return usageError(
			fmt.Sprintf("unexpected argument %q; expected at most <server> <tool>", positionals[2]),
		)
	}
	if len(positionals) > 0 {
		inv.server = positionals[0]
	}
	if len(positionals) > 1 {
		inv.tool = positionals[1]
	}
	return nil
}

// actionUsage lists the arguments and options each subcommand accepts.
var actionUsage = map[string]struct {
	arguments string
	options   map[string]bool
}{
	"add": {
		"<name> <url>",
		map[string]bool{"header": true, "config": true, "context": true, "jq": true, "help": true},
	},
	"remove": {"<name>", map[string]bool{"config": true, "context": true, "jq": true, "help": true}},
}

func (inv *invocation) setActionPositionals(positionals []string) error {
	inv.action = positionals[0]
	arguments := positionals[1:]
	want := 1
	if inv.action == "add" {
		want = 2
	}
	if len(arguments) > want || (len(arguments) < want && !inv.help) {
		return usageError(fmt.Sprintf(
			"usage: bk-cli mcp %s %s", inv.action, actionUsage[inv.action].arguments,
		))
	}
	if len(arguments) > 0 {
		inv.server = arguments[0]
	}
	if len(arguments) > 1 {
		inv.url = arguments[1]
	}
	return nil
}

// validate rejects ambiguous combinations before anything is read or sent.
func (inv *invocation) validate() error {
	if inv.given["context"] && inv.given["config"] {
		return usageError("--context and --config are mutually exclusive")
	}
	if inv.action != "" {
		for name := range inv.given {
			if !actionUsage[inv.action].options[name] {
				return usageError(
					fmt.Sprintf("--%s cannot be used with 'bk-cli mcp %s'", name, inv.action),
				)
			}
		}
		return nil
	}
	if len(inv.headers) > 0 {
		return unsupported(
			"--header is only supported by 'bk-cli mcp add'; calls send only the server's configured headers",
		)
	}
	call := inv.tool != ""
	modes := 0
	for _, enabled := range []bool{inv.check, inv.tools, call} {
		if enabled {
			modes++
		}
	}
	toolInput := inv.bodySet || len(inv.named) > 0 || inv.dryRun
	switch {
	case inv.list && (inv.server != "" || modes > 0 || toolInput):
		return usageError("--list takes no server, tool or execution options")
	case modes > 1:
		return usageError("--check, --tools and a tool call are mutually exclusive")
	case inv.server == "" && modes > 0:
		return usageError("a server name is required")
	case !call && toolInput:
		return usageError("--body, --dry-run and tool options require a tool name")
	case inv.dryRun && inv.help:
		return usageError("--dry-run cannot be combined with --help")
	case inv.dryRun && len(inv.named) > 0:
		return usageError("--dry-run accepts only a complete --body; named tool options need the remote schema")
	case inv.dryRun && !inv.bodySet:
		return usageError(
			"--dry-run requires a complete --body object; use --body '{}' for a tool without arguments",
		)
	}
	return nil
}

func usageError(message string) *mcpclient.Error {
	return &mcpclient.Error{Code: mcpclient.CodeInvalidArguments, Message: message}
}

func unsupported(message string) *mcpclient.Error {
	return &mcpclient.Error{Code: mcpclient.CodeUnsupportedOption, Message: message}
}
