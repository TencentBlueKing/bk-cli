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

package system

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/output"
)

// RunAction adapts Cobra flags to action inputs and writes the final envelope.
func RunAction(
	action *Action,
	inputSpec *ActionInputSpec,
	gatewayName string,
	cmd *cobra.Command,
	runtime *Runtime,
	stage string,
) error {
	body, _ := cmd.Flags().GetString(ActionBodyFlagName)
	headers, _ := cmd.Flags().GetStringArray(ActionHeaderFlagName)
	params := make(map[string]any)
	for _, flag := range inputSpec.GeneratedFlags {
		if !cmd.Flags().Changed(flag.FlagName) {
			continue
		}
		value, err := readFlagValue(cmd, flag)
		if err != nil {
			return err
		}
		params[flag.Param.Name] = value
	}

	result, err := executeAction(runtime, gatewayName, action, inputSpec, ActionInput{
		Params:  params,
		Body:    body,
		Stage:   stage,
		Headers: headers,
	})
	if err != nil {
		var inputErr *actionRequestError
		if errors.As(err, &inputErr) {
			return printActionRequestError(cmd, inputErr)
		}
		return err
	}

	return output.WriteCommandEnvelope(cmd, result.Envelope)
}

// ValidateRequiredBody returns a local input error before runtime resolution
// when a YAML action requires an explicit JSON body.
func ValidateRequiredBody(action *Action, cmd *cobra.Command) error {
	body, _ := cmd.Flags().GetString(ActionBodyFlagName)
	if err := validateActionBody(action, body); err != nil {
		return printActionRequestError(cmd, err)
	}
	return nil
}

func readFlagValue(cmd *cobra.Command, flag ActionFlag) (any, error) {
	switch flag.Param.Type {
	case "bool":
		return cmd.Flags().GetBool(flag.FlagName)
	case "int":
		return cmd.Flags().GetInt(flag.FlagName)
	default:
		return cmd.Flags().GetString(flag.FlagName)
	}
}

func printActionRequestError(cmd *cobra.Command, err *actionRequestError) error {
	hint := err.hint
	if err.missingFlag != "" {
		hint = requiredParamUsage(cmd, err.missingFlag)
	}
	return output.UserError(err.code, err.message, hint)
}

func requiredParamUsage(cmd *cobra.Command, flagName string) string {
	commandPath := cmd.CommandPath()
	if commandPath == "" {
		commandPath = cmd.Name()
	}
	if commandPath != "bk-cli" && !strings.HasPrefix(commandPath, "bk-cli ") {
		commandPath = "bk-cli " + commandPath
	}
	return fmt.Sprintf("Usage: %s --%s=VALUE", commandPath, flagName)
}
