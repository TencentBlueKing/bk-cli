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
	"net/http"

	"github.com/spf13/cobra"

	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

func marketSpec(stage string, headers []string) syslib.RequestSpec {
	return syslib.RequestSpec{
		GatewayName: "bk-apigateway", Method: http.MethodGet, Stage: stage, Headers: headers,
		AuthConfig: &syslib.AuthConfig{AppVerifiedRequired: true},
	}
}

type marketFilter struct {
	usage  string
	isBool bool
}

func newMarketSearchCmd(deps systemcmd.BuildDeps, path string, filters map[string]marketFilter) *cobra.Command {
	var stage string
	var headers []string
	cmd := &cobra.Command{Use: "search", Args: cobra.NoArgs}
	for name, filter := range filters {
		if filter.isBool {
			cmd.Flags().Bool(name, false, filter.usage)
			// Require an explicit value so both --flag false and --flag=false work.
			cmd.Flags().Lookup(name).NoOptDefVal = ""
		} else {
			cmd.Flags().String(name, "", filter.usage)
		}
	}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		limit, _ := cmd.Flags().GetInt("limit")
		if err := systemcmd.ValidatePositiveIntFlagIfChanged(
			"limit",
			limit,
			cmd.Flags().Changed("limit"),
		); err != nil {
			return err
		}
		offset, _ := cmd.Flags().GetInt("offset")
		if err := systemcmd.ValidateNonNegativeIntFlag("offset", offset); err != nil {
			return err
		}
		query := map[string]any{}
		for key, filter := range filters {
			if !cmd.Flags().Changed(key) {
				continue
			}
			if filter.isBool {
				query[key], _ = cmd.Flags().GetBool(key)
			} else {
				query[key], _ = cmd.Flags().GetString(key)
			}
		}
		if cmd.Flags().Changed("limit") {
			query["limit"] = limit
		}
		if cmd.Flags().Changed("offset") {
			query["offset"] = offset
		}
		params, err := systemcmd.MarshalJSON(query)
		if err != nil {
			return err
		}
		runtime, err := systemcmd.ResolveRuntime(deps)
		if err != nil {
			return err
		}
		spec := marketSpec(stage, headers)
		spec.Path = path
		spec.ParamsJSON = params
		return systemcmd.ExecuteRequest(cmd, runtime, cmd.CommandPath(), spec, nil)
	}
	cmd.Flags().Int("limit", 10, "Positive page size; server default 10")
	cmd.Flags().Int("offset", 0, "Nonnegative offset; server default 0")
	systemcmd.AddCommonRequestFlagsWithoutBody(cmd, &stage, &headers)
	return cmd
}
