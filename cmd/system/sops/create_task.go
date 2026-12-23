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
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

func newCreateTaskCmd(deps systemcmd.BuildDeps, grouped bool) *cobra.Command {
	var (
		bizID           int
		templateID      int
		name            string
		constants       string
		source, schemes string
		stage           string
		body            string
		headers         []string
	)

	cmd := &cobra.Command{
		Use:   "create_task",
		Short: "Create a task from a flow template",
		Example: strings.Join([]string{
			`  bk-cli sops create_task --bk_biz_id 2 --template_id 100 --name deploy --template_schemes_id '[12]'`,
			"  bk-cli sops create_task --bk_biz_id 2 --template_id 100 --name \"deploy-v1\"",
			`  bk-cli sops create_task --bk_biz_id 2 --template_id 100 --name "deploy" --constants '{"${key}":"value"}'`,
		}, "\n"),
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime, err := systemcmd.ResolveRuntime(deps)
			if err != nil {
				return err
			}

			if err := systemcmd.ValidatePositiveIntFlag("bk_biz_id", bizID); err != nil {
				return err
			}
			if err := systemcmd.ValidatePositiveIntFlag("template_id", templateID); err != nil {
				return err
			}

			// The flat command leaves explicit bodies to the shared JSON reader, as in v0.3.1.
			bodyJSON := body
			switch {
			case body == "":
				bodyJSON, err = buildCreateTaskBody(name, constants, source, schemes)
			case grouped:
				bodyJSON, err = validatedBody("create_task", body)
			}
			if err != nil {
				return err
			}

			return systemcmd.ExecuteRequest(cmd, runtime, "create_task", syslib.RequestSpec{
				GatewayName: gatewayName,
				Method:      "POST",
				Path:        fmt.Sprintf("/tools/create_task/%d/%d/", templateID, bizID),
				BodyJSON:    bodyJSON,
				Headers:     headers,
				Stage:       stage,
				AuthConfig: &syslib.AuthConfig{
					AppVerifiedRequired:        true,
					UserVerifiedRequired:       true,
					ResourcePermissionRequired: true,
				},
			}, nil)
		},
	}

	cmd.Flags().IntVar(&bizID, "bk_biz_id", 0, "Business ID (required)")
	cmd.Flags().IntVar(&templateID, "template_id", 0, "Template ID (required)")
	cmd.Flags().StringVar(&name, "name", "", "Task name (required)")
	cmd.Flags().StringVar(&constants, "constants", "", "Template constants as JSON object")
	cmd.Flags().StringVar(&source, "template_source", "", "Template source: business, project or common")
	cmd.Flags().StringVar(&schemes, "template_schemes_id", "", "Execution scheme ID or JSON array of IDs")
	systemcmd.AddCommonRequestFlags(cmd, &stage, &body, &headers)

	return cmd
}

func buildCreateTaskBody(name, constants, source, schemes string) (string, error) {
	if err := systemcmd.ValidateNonEmptyStringFlag("name", name); err != nil {
		return "", err
	}
	payload := map[string]any{
		"name":      name,
		"flow_type": "common",
	}
	if constants != "" {
		var decodedConstants map[string]any
		if !decodeInput(constants, &decodedConstants) || decodedConstants == nil {
			return "", invalid("constants must be a JSON object")
		}
		payload["constants"] = decodedConstants
	}
	if source != "" {
		if err := validateSource(source); err != nil {
			return "", err
		}
		payload["template_source"] = source
	}
	if schemes != "" {
		ids, err := parseSchemeFlag(schemes)
		if err != nil {
			return "", err
		}
		payload["template_schemes_id"] = ids
	}
	return systemcmd.MarshalJSON(payload)
}
