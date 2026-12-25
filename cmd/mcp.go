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

	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

func newMCPCmd(deps systemcmd.BuildDeps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Discover public MCP servers on the API Gateway",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	search := newMarketSearchCmd(deps, "/api/v2/open/mcp-servers/", map[string]string{
		"keyword":  "Search names, titles, descriptions, labels, resources and tools",
		"category": "Exact category name, e.g. official",
	})
	search.Short = "List or search public MCP servers in the selected context"
	search.Long = `Search the remote API Gateway catalog. Omit filters to list one page.
Results include installation guidance when available. This command does
not install servers, read local MCP configuration or call tools.`
	search.Example = `  bk-cli mcp search
  bk-cli mcp search --keyword cmdb --category official --limit 10 --offset 0
  bk-cli mcp search --keyword cmdb --jq '.data.data.results[] | {name, protocol_type, url, install}'`
	cmd.AddCommand(search)
	return cmd
}
