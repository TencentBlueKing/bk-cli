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

package cmd

import (
	"strconv"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/output"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

const mcpServersPath = "/api/v2/open/mcp-servers/"

func newMCPCmd(deps systemcmd.BuildDeps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Discover public MCP servers on the API Gateway",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	search := newMarketSearchCmd(deps, mcpServersPath, map[string]string{
		"keyword":  "Search names, titles, descriptions, labels, resources and tools",
		"category": "Exact category name, e.g. official",
	})
	search.Short = "List or search public MCP servers in the selected context"
	search.Long = `Search the remote API Gateway catalog. Omit filters to list one page.
Results include installation guidance when available. This command does
not install servers, read local MCP configuration or call tools.`
	search.Example = `  bk-cli mcp search
  bk-cli mcp search --keyword cmdb --category official --limit 10 --offset 0
  bk-cli mcp search --keyword cmdb --jq '.data.data.results[] | {id, name, protocol_type, url, install}'`
	cmd.AddCommand(search, newMCPGetCmd(deps))
	return cmd
}

func newMCPGetCmd(deps systemcmd.BuildDeps) *cobra.Command {
	var rawID, stage string
	var headers []string
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Get public MCP server details from the API Gateway by ID",
		Args:  cobra.NoArgs,
		Example: `  bk-cli mcp get --id 42
  bk-cli mcp get --id 42 --jq '.data.data.tools[].tool_name'`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			id, err := strconv.ParseUint(rawID, 10, 63)
			if err != nil || id == 0 {
				return output.UserError("invalid_argument", "--id must be a positive integer",
					"Use the server ID returned by bk-cli mcp search")
			}
			runtime, err := systemcmd.ResolveRuntime(deps)
			if err != nil {
				return err
			}
			spec := marketSpec(stage, headers)
			spec.Path = mcpServersPath + strconv.FormatUint(id, 10) + "/"
			return systemcmd.ExecuteRequest(cmd, runtime, cmd.CommandPath(), spec, nil)
		},
	}
	cmd.Flags().StringVar(&rawID, "id", "", "Required; positive integer server ID from mcp search")
	systemcmd.AddCommonRequestFlagsWithoutBody(cmd, &stage, &headers)
	return cmd
}
