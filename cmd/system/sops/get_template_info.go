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

package sops

import (
	"github.com/spf13/cobra"

	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

func newGetTemplateInfoCmd(deps systemcmd.BuildDeps) *cobra.Command {
	action := &syslib.Action{
		Name:   "get_template_info",
		Method: "GET",
		Path:   "/tools/get_template_info/{template_id}/{bk_biz_id}/",
		AuthConfig: &syslib.AuthConfig{
			AppVerifiedRequired:        true,
			UserVerifiedRequired:       true,
			ResourcePermissionRequired: true,
		},
	}
	// Keep the reserved CLI name "format" separate from the gateway query key.
	query := func(name, kind, description string) syslib.ActionFlag {
		return syslib.ActionFlag{
			FlagName: name,
			Param:    syslib.Param{Name: name, In: "query", Type: kind, Description: description},
		}
	}
	format := query("format", "string", "Pipeline tree format: json (default) or yaml")
	format.FlagName = "template_format"
	input := &syslib.ActionInputSpec{GeneratedFlags: []syslib.ActionFlag{
		{FlagName: "template_id", Param: syslib.Param{
			Name: "template_id", In: "path", Type: "int", Required: true, Description: "Template ID",
		}},
		{FlagName: "bk_biz_id", Param: syslib.Param{
			Name: "bk_biz_id", In: "path", Type: "int", Required: true,
			Description: "CMDB business ID (project ID with scope=project)",
		}},
		query("template_source", "string", "Template source: business, project or common"),
		format,
		query("include_constants", "bool", "Include global variables"),
		query("include_subprocess", "bool", "Include subprocess"),
		query("unfold_subprocess", "bool", "Unfold subprocess"),
		query("include_executor_proxy", "bool", "Include executor proxy"),
		query("include_notify", "bool", "Include notify"),
		query("include_webhook", "bool", "Include webhook"),
		query("scope", "string", "ID namespace: cmdb_biz (default) or project"),
	}}
	var stage, body string
	var headers []string
	cmd := &cobra.Command{
		Use:     action.Name,
		Short:   "Get template details and input variables",
		Example: "  bk-cli sops template get_template_info --template_id 100 --bk_biz_id 2 --template_format yaml",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			runtime, err := systemcmd.ResolveRuntime(deps)
			if err != nil {
				return err
			}
			return syslib.RunAction(action, input, gatewayName, cmd, runtime, stage)
		},
	}
	syslib.RegisterActionFlags(cmd, input)
	systemcmd.AddCommonRequestFlags(cmd, &stage, &body, &headers)
	return cmd
}
