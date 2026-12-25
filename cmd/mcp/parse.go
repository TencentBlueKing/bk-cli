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
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/TencentBlueKing/bk-cli/internal/config"
	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
	"github.com/TencentBlueKing/bk-cli/internal/output"
)

type invocation struct {
	server, tool, url               string
	headers                         []string
	configPath, contextName, body   string
	configSet, bodySet              bool
	timeout                         time.Duration
	help, dryRun, verbose, insecure bool
	named                           []mcpclient.NamedArgument
}

// AddLocalCommands registers commands that use a local MCP configuration.
// Gateway catalog flags and credentials belong only to search and get.
func AddLocalCommands(parent *cobra.Command, getVersion func() string) {
	add := &cobra.Command{
		Use:   "add <name> <url>",
		Short: "Add a Streamable HTTP server to the local configuration",
		Long: `Create the file with owner-only permissions if missing. To replace an entry,
remove it first from the same context or file. Header values are stored literally
and may remain in your shell history.`,
		Example: `  bk-cli mcp add demo https://mcp.example.com/demo/mcp/ --header 'Authorization: Bearer <token>'`,
	}
	show := &cobra.Command{
		Use:   "show <name>",
		Short: "Show a local server by name offline, with header values masked",
		Example: `  bk-cli mcp show demo
  bk-cli mcp show search --config ./mcp.json
  # For a remote catalog ID use bk-cli mcp get --id 42`,
	}
	call := &cobra.Command{
		Use:   "call <name> <tool> [--option value ...]",
		Short: "Call a tool once, or read its schema with <name> <tool> --help",
		Long: `Discover a tool on the configured server and call it at most once, without retries.
Use --help after the tool name to fetch its schema without calling it.
A complete --body replaces named arguments. Offline --dry-run requires --body.
For tool names starting with a dash, put all options before -- and the tool name after it.`,
		Example: `  bk-cli mcp call demo search --help
  bk-cli mcp call demo search --keyword cmdb --limit 10
  bk-cli mcp call demo search --body '{"keyword":"cmdb"}'
  bk-cli mcp call demo search --body @arguments.json --dry-run
  bk-cli mcp call demo --help -- --check`,
		DisableFlagParsing: true,
	}
	for _, cmd := range []*cobra.Command{
		add, show, call,
		{Use: "remove <name>", Short: "Remove a server from the local configuration"},
		{Use: "list", Short: "List configured servers offline, with header values masked"},
		{Use: "check <name>", Short: "Check connection, protocol and complete tool discovery"},
		{Use: "tools <name>", Short: "List all tools and schemas on a configured server"},
	} {
		inv := &invocation{}
		flags := cmd.Flags()
		selectorFlag(flags, "config", "Standalone MCP file `path` (excludes --context)", &inv.configPath)
		selectorFlag(flags, "context", "Select context by `name` for this invocation only", &inv.contextName)
		output.AddJQFlag(cmd)
		switch cmd.Name() {
		case "add":
			flags.StringArrayVar(&inv.headers, "header", nil, "Server header 'Name: value' (repeatable)")
		case "check", "tools", "call":
			flags.DurationVar(
				&inv.timeout,
				"timeout",
				config.DefaultTimeout,
				"Total time for connection, discovery and invocation",
			)
		}
		if cmd == call {
			flags.StringVar(&inv.body, "body", "", "Complete tool arguments as JSON, @file or - (stdin)")
		}
		cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
			return (&runner{cmd: cmd}).localFailure(flagError(err))
		})
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			r := &runner{cmd: cmd, inv: inv, version: getVersion()}
			if err := inv.parse(cmd, args); err != nil {
				return r.localFailure(err)
			}
			if inv.help && inv.tool == "" {
				return cmd.Help()
			}
			return r.run()
		}
		parent.AddCommand(cmd)
	}
}

// A repeated selector must not silently redirect an add or remove to another file.
func selectorFlag(flags *pflag.FlagSet, name, usage string, target *string) {
	flags.Func(name, usage, func(value string) error {
		if flags.Changed(name) {
			return fmt.Errorf("--%s may be specified only once", name)
		}
		if strings.TrimSpace(value) == "" || looksLikeOption(value) {
			return fmt.Errorf("--%s requires a value", name)
		}
		*target = value
		return nil
	})
}

func flagError(err error) error {
	var invalid *pflag.InvalidValueError
	if errors.As(err, &invalid) && invalid.GetFlag().Name == "jq" {
		return &mcpclient.Error{Code: "command_error", Message: err.Error(), Hint: "Fix the --jq expression"}
	}
	var unknown *pflag.NotExistError
	if errors.As(err, &unknown) {
		return unsupported(err.Error())
	}
	return usageError(err.Error())
}

func (inv *invocation) parse(cmd *cobra.Command, args []string) error {
	if cmd.Name() == "call" {
		var err error
		args, err = inv.parseCall(cmd, args)
		if err != nil {
			return err
		}
	}
	f := cmd.Flags()
	inv.configSet = f.Changed("config")

	inv.dryRun, _ = f.GetBool("dry-run")
	inv.verbose, _ = f.GetBool("verbose")
	inv.insecure, _ = f.GetBool("insecure")
	inv.bodySet = f.Changed("body")
	inv.help, _ = f.GetBool("help")
	switch {
	case inv.configSet && f.Changed("context"):
		return usageError("--context and --config are mutually exclusive")
	case f.Changed("timeout") && inv.timeout <= 0:
		return usageError("--timeout expects a positive duration such as 30s or 2m")
	case inv.dryRun && cmd.Name() != "call":
		return usageError("--dry-run is only supported by mcp call")
	case inv.dryRun && inv.help:
		return usageError("--dry-run cannot be combined with --help")
	case inv.dryRun && (len(inv.named) > 0 || !inv.bodySet):
		return usageError("--dry-run requires a complete --body object without named options")
	case inv.help && len(args) < 2:
		return nil
	}
	want := 1
	switch cmd.Name() {
	case "list":
		want = 0
	case "add", "call":
		want = 2
	}
	if len(args) != want {
		return usageError("usage: bk-cli mcp " + cmd.Use)
	}
	if want > 0 {
		inv.server = args[0]
	}
	switch cmd.Name() {
	case "add":
		inv.url = args[1]
	case "call":
		inv.tool = args[1]
		if inv.tool == "" {
			return usageError("a tool name is required")
		}
	}
	return nil
}

// Only call accepts flags not known until discovery. Set registered options
// through pflag so durations, booleans and jq compile before any I/O.
func (inv *invocation) parseCall(cmd *cobra.Command, args []string) ([]string, error) {
	var positionals []string
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return append(positionals, args[i+1:]...), nil
		}
		if !looksLikeOption(arg) {
			positionals = append(positionals, arg)
			continue
		}
		name, value, hasValue := strings.Cut(arg[1:], "=")
		switch {
		case strings.HasPrefix(name, "-"):
			name = name[1:]
		case name == "h":
			name = "help"
		case name == "v":
			name = "verbose"
		default:
			return nil, unsupported("unknown short option; tool options use the --name form")
		}
		if name == "" || seen[name] {
			return nil, usageError("invalid or repeated option --" + name)
		}
		seen[name] = true
		flag := cmd.Flags().Lookup(name)
		if flag == nil && mcpclient.ReservedOption(name) {
			return nil, unsupported(fmt.Sprintf("--%s is not supported by mcp call", name))
		}
		if !hasValue {
			if flag != nil && flag.NoOptDefVal != "" {
				value = flag.NoOptDefVal
			} else {
				if i+1 >= len(args) || looksLikeOption(args[i+1]) {
					return nil, usageError(
						fmt.Sprintf("--%s requires a value; use --%s=<value>", name, name),
					)
				}
				i++
				value = args[i]
			}
		}
		if flag == nil {
			inv.named = append(inv.named, mcpclient.NamedArgument{Name: name, Value: value})
		} else if err := cmd.Flags().Set(name, value); err != nil {
			return nil, flagError(err)
		}
	}
	return positionals, nil
}

func looksLikeOption(arg string) bool { return len(arg) > 1 && strings.HasPrefix(arg, "-") }

func usageError(message string) *mcpclient.Error {
	return &mcpclient.Error{Code: mcpclient.CodeInvalidArguments, Message: message}
}

func unsupported(message string) *mcpclient.Error {
	return &mcpclient.Error{Code: mcpclient.CodeUnsupportedOption, Message: message}
}
