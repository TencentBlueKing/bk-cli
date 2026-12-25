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
	"github.com/spf13/cobra"

	mcpcmd "github.com/TencentBlueKing/bk-cli/cmd/mcp"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

func newMCPCmd(deps systemcmd.BuildDeps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Search the API Gateway catalog and call configured MCP tools",
		Long: `Search the public API Gateway catalog, then use get with the remote server ID.
Both commands use application authentication from the selected context.
An install guide does not configure a server or grant access.
List and show read local configuration offline. Check, tools and call use only
the named server's headers. Use --context for contexts/<name>/mcp.json or
--config for a standalone file. These options are mutually exclusive.`,
		Example: `  bk-cli mcp search --keyword cmdb --limit 10
  bk-cli mcp get --id 42
  bk-cli mcp add demo https://mcp.example.com/demo/mcp/
  bk-cli mcp list
  bk-cli mcp show demo
  bk-cli mcp check demo
  bk-cli mcp tools demo --jq '.data.tools[].name'
  bk-cli mcp call demo search --help
  bk-cli mcp call demo search --body '{"keyword":"cmdb"}'`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newMCPSearchCmd(deps), newMCPGetCmd(deps))
	mcpcmd.AddLocalCommands(cmd, GetVersion)
	return cmd
}
