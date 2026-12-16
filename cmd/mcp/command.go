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

// Package mcp implements `bk-cli mcp`: discovery and invocation of tools on
// configured remote MCP servers. It is independent of bk-cli contexts.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/textproto"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
	"github.com/TencentBlueKing/bk-cli/internal/output"
	"github.com/TencentBlueKing/bk-cli/internal/requestexec"
)

// NewCommand builds the mcp command. Construction reads no configuration and
// contacts no server.
func NewCommand(getVersion func() string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp [add|remove|<server> [<tool>]] [options]",
		Short: "Discover and call tools of configured remote MCP servers",
		// Tool options come from remote schemas, so arguments are parsed by
		// parseInvocation instead of Cobra.
		DisableFlagParsing: true,
		SilenceUsage:       true,
		SilenceErrors:      true,
		RunE: func(cmd *cobra.Command, args []string) error {
			inv, err := parseInvocation(cmd, args)
			if err != nil {
				return localFailure(cmd, err)
			}
			r := &runner{cmd: cmd, inv: inv, version: getVersion()}
			return r.run()
		},
	}
	output.AddJQFlag(cmd)
	cmd.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		_, _ = io.WriteString(cmd.OutOrStdout(), generalHelp)
	})
	return cmd
}

type runner struct {
	cmd     *cobra.Command
	inv     *invocation
	version string
}

func (r *runner) run() error {
	inv := r.inv
	switch {
	case inv.action != "" && inv.help:
		_, err := io.WriteString(r.cmd.OutOrStdout(), actionHelp[inv.action])
		return err
	case inv.action == "add":
		return r.addServer()
	case inv.action == "remove":
		return r.removeServer()
	}
	if inv.list && !inv.help {
		return r.listServers()
	}
	if inv.server == "" {
		_, err := io.WriteString(r.cmd.OutOrStdout(), generalHelp)
		return err
	}
	cfg, err := mcpclient.LoadConfig(inv.configPath)
	if err != nil {
		return localFailure(r.cmd, err)
	}
	server, err := cfg.Server(inv.server)
	if err != nil {
		return localFailure(r.cmd, err)
	}
	if inv.tool == "" && (inv.help || (!inv.check && !inv.tools)) {
		return writeServerHelp(r.cmd.OutOrStdout(), server)
	}
	headers, err := server.RequestHeaders()
	if err != nil {
		return localFailure(r.cmd, err)
	}
	var body map[string]any
	if inv.bodySet && !inv.help {
		if body, err = readBody(r.cmd, inv.body); err != nil {
			return localFailure(r.cmd, err)
		}
	}
	if inv.dryRun {
		return r.dryRun(server, body)
	}
	return r.remote(server, headers, body)
}

func (r *runner) listServers() error {
	cfg, err := mcpclient.LoadConfig(r.inv.configPath)
	if err != nil {
		return localFailure(r.cmd, err)
	}
	servers := make([]map[string]any, 0, len(cfg.Servers))
	for _, server := range cfg.Servers {
		servers = append(servers, map[string]any{
			"name":      server.Name,
			"transport": mcpclient.TransportHTTP,
			"url":       server.URL,
			"headers":   server.MaskedHeaders(),
		})
	}
	unsupported := make([]map[string]any, 0, len(cfg.Unsupported))
	for _, entry := range cfg.Unsupported {
		unsupported = append(unsupported, map[string]any{"name": entry.Name, "reason": entry.Reason})
	}
	return output.WriteCommandEnvelope(r.cmd, output.SuccessData(map[string]any{
		"config_file":         cfg.File,
		"server_count":        len(servers),
		"servers":             servers,
		"unsupported_servers": unsupported,
	}))
}

func (r *runner) addServer() error {
	headers, err := parseHeaderOptions(r.inv.headers)
	if err != nil {
		return localFailure(r.cmd, err)
	}
	server, path, err := mcpclient.AddServer(r.inv.configPath, r.inv.server, r.inv.url, headers)
	if err != nil {
		return localFailure(r.cmd, err)
	}
	return output.WriteCommandEnvelope(r.cmd, output.SuccessData(map[string]any{
		"config_file": path,
		"server": map[string]any{
			"name":      server.Name,
			"transport": mcpclient.TransportHTTP,
			"url":       server.URL,
			"headers":   server.MaskedHeaders(),
		},
	}))
}

func (r *runner) removeServer() error {
	path, err := mcpclient.RemoveServer(r.inv.configPath, r.inv.server)
	if err != nil {
		return localFailure(r.cmd, err)
	}
	return output.WriteCommandEnvelope(
		r.cmd,
		output.SuccessData(map[string]any{"config_file": path, "server": r.inv.server}),
	)
}

// parseHeaderOptions parses repeated --header 'Name: value' options. Errors
// name the option position, never the value.
func parseHeaderOptions(raw []string) (map[string]string, error) {
	headers := make(map[string]string, len(raw))
	seen := map[string]bool{}
	for i, option := range raw {
		name, value, ok := strings.Cut(option, ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, usageError(fmt.Sprintf("--header #%d must have the form 'Name: value'", i+1))
		}
		canonical := textproto.CanonicalMIMEHeaderKey(name)
		if seen[canonical] {
			return nil, usageError(fmt.Sprintf("header %q is given more than once", name))
		}
		seen[canonical] = true
		headers[name] = strings.TrimSpace(value)
	}
	return headers, nil
}

// readBody reads --body once. It is the complete arguments object.
func readBody(cmd *cobra.Command, value string) (map[string]any, error) {
	data, err := requestexec.ReadBodyInput(value, cmd.InOrStdin(), mcpclient.MaxResponseBytes)
	if err != nil {
		return nil, &mcpclient.Error{Code: mcpclient.CodeInvalidArguments, Message: err.Error()}
	}
	arguments, err := mcpclient.DecodeArguments(data)
	if err != nil {
		return nil, &mcpclient.Error{Code: mcpclient.CodeInvalidArguments, Message: "--body: " + err.Error()}
	}
	return arguments, nil
}

func (r *runner) dryRun(server *mcpclient.Server, arguments map[string]any) error {
	env := output.DryRun(&output.DryRunRequest{
		Method:  http.MethodPost,
		URL:     server.URL,
		Headers: server.MaskedHeaders(),
		Body:    map[string]any{"name": r.inv.tool, "arguments": arguments},
	})
	env.Data = map[string]any{
		"server":          server.Name,
		"tool":            r.inv.tool,
		"config_file":     server.ConfigFile,
		"transport":       mcpclient.TransportHTTP,
		"verified_remote": false,
		"unverified": []string{
			"tool existence",
			"input schema",
			"authentication validity",
			"business permissions",
		},
	}
	return output.WriteCommandEnvelope(r.cmd, env)
}

func (r *runner) remote(server *mcpclient.Server, headers http.Header, body map[string]any) error {
	parent := r.cmd.Context()
	if parent == nil {
		parent = context.Background()
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, r.inv.timeout)
	defer cancel()

	var log io.Writer
	if r.inv.verbose {
		log = r.cmd.ErrOrStderr()
		_, _ = fmt.Fprintf(log, "mcp: server=%s config=%s url=%s headers=%s\n",
			server.Name, server.ConfigFile, server.URL, compactJSON(server.MaskedHeaders()))
	}
	session := mcpclient.NewSession(ctx, server, headers, mcpclient.Options{
		Insecure: r.inv.insecure, ClientVersion: r.version, Log: log,
	})
	defer session.Close()

	switch {
	case r.inv.check:
		return r.checkServer(ctx, server, session)
	case r.inv.tools:
		return r.listTools(ctx, server, session)
	default:
		return r.callTool(ctx, server, session, body)
	}
}

func (r *runner) checkServer(ctx context.Context, server *mcpclient.Server, session *mcpclient.Session) error {
	checks := map[string]string{
		"config":     "passed",
		"connection": "not_run",
		"protocol":   "not_run",
		"tools":      "not_run",
	}
	data := map[string]any{
		"server":      server.Name,
		"config_file": server.ConfigFile,
		"transport":   mcpclient.TransportHTTP,
		"checks":      checks,
		"complete":    false,
	}
	if err := session.Connect(ctx); err != nil {
		if session.Reached() {
			checks["connection"], checks["protocol"] = "passed", "failed"
		} else {
			checks["connection"] = "failed"
		}
		return r.remoteFailure(session, data, err)
	}
	checks["connection"], checks["protocol"] = "passed", "passed"
	data["protocol_version"] = session.ProtocolVersion()
	tools, err := session.ListTools(ctx)
	if err != nil {
		checks["tools"] = "failed"
		return r.remoteFailure(session, data, err)
	}
	checks["tools"] = "passed"
	source := "none"
	if server.HasHeaders() {
		source = "server_headers"
	}
	data["authentication"] = map[string]any{"source": source, "discovery_accepted": true}
	data["tool_count"] = len(tools)
	data["complete"] = true
	return output.WriteCommandEnvelope(r.cmd, output.SuccessData(data))
}

func (r *runner) listTools(ctx context.Context, server *mcpclient.Server, session *mcpclient.Session) error {
	data := map[string]any{"server": server.Name, "complete": false}
	tools, err := r.discover(ctx, session, data)
	if err != nil {
		return err
	}
	descriptors := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		descriptors = append(descriptors, tool.Descriptor)
	}
	data["tools"] = descriptors
	data["tool_count"] = len(tools)
	data["complete"] = true
	return output.WriteCommandEnvelope(r.cmd, output.SuccessData(data))
}

func (r *runner) callTool(
	ctx context.Context,
	server *mcpclient.Server,
	session *mcpclient.Session,
	body map[string]any,
) error {
	data := map[string]any{"server": server.Name, "tool": r.inv.tool}
	tools, err := r.discover(ctx, session, data)
	if err != nil {
		return err
	}
	tool, ok := findTool(tools, r.inv.tool)
	if !ok {
		return localFailure(r.cmd, &mcpclient.Error{
			Code: mcpclient.CodeToolNotFound,
			Message: fmt.Sprintf(
				"tool %q is not provided by server %q after complete discovery",
				r.inv.tool,
				server.Name,
			),
			Hint: fmt.Sprintf(
				"Run 'bk-cli mcp %s --tools' to see available tools; names are case-sensitive",
				server.Name,
			),
		})
	}
	if r.inv.help {
		return writeToolHelp(r.cmd.OutOrStdout(), server.Name, tool)
	}
	arguments, err := mcpclient.BuildArguments(tool.InputSchema, r.inv.named, body)
	if err != nil {
		return localFailure(r.cmd, err)
	}
	outcome, err := session.CallTool(ctx, tool.Name, arguments)
	if outcome.Result != nil {
		data["result"] = outcome.Result
	}
	if err != nil {
		if outcome.ExecutionUnknown {
			data["execution_state"] = "unknown"
		}
		return r.remoteFailure(session, data, err)
	}
	return output.WriteCommandEnvelope(r.cmd, output.SuccessData(data))
}

// discover connects and lists the complete catalog for tools, help and calls.
func (r *runner) discover(
	ctx context.Context,
	session *mcpclient.Session,
	data map[string]any,
) ([]mcpclient.Tool, error) {
	if err := session.Connect(ctx); err != nil {
		return nil, r.remoteFailure(session, data, err)
	}
	data["protocol_version"] = session.ProtocolVersion()
	tools, err := session.ListTools(ctx)
	if err != nil {
		return nil, r.remoteFailure(session, data, err)
	}
	return tools, nil
}

func findTool(tools []mcpclient.Tool, name string) (mcpclient.Tool, bool) {
	for _, tool := range tools {
		if tool.Name == name {
			return tool, true
		}
	}
	return mcpclient.Tool{}, false
}

// remoteFailure writes one ok:false envelope to stdout, keeping completed
// stages and any received result, and exits with the remote error code.
func (r *runner) remoteFailure(session *mcpclient.Session, data map[string]any, err error) error {
	var failure *mcpclient.Error
	if !errors.As(err, &failure) {
		failure = &mcpclient.Error{Code: mcpclient.CodeProtocolError, Message: err.Error()}
	}
	maps.Copy(data, failure.Data)
	hint := failure.Hint
	if data["execution_state"] == "unknown" {
		hint = "The server may have executed the tool; verify through a business query before calling it again"
	}
	env := output.Err(failure.Code, failure.Message, hint)
	env.Data = data
	env.Headers = session.ResponseHeaders()
	if err := output.WriteCommandEnvelope(r.cmd, env); err != nil {
		return err
	}
	return &output.CLIError{ExitCode: output.ExitCodeSystemError, Code: failure.Code, Message: failure.Message}
}

// localFailure writes a structured usage/configuration error to stderr and
// exits 1. No business result is written to stdout.
func localFailure(cmd *cobra.Command, err error) error {
	var failure *mcpclient.Error
	if !errors.As(err, &failure) {
		failure = &mcpclient.Error{Code: mcpclient.CodeInvalidArguments, Message: err.Error()}
	}
	hint := failure.Hint
	if hint == "" {
		hint = "Run 'bk-cli mcp --help' for usage"
	}
	if writeErr := output.Err(failure.Code, failure.Message, hint).WriteJSON(cmd.ErrOrStderr()); writeErr != nil {
		return writeErr
	}
	return &output.CLIError{ExitCode: output.ExitCodeUserError, Code: failure.Code, Message: failure.Message}
}
