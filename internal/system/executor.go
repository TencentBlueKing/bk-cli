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
	"maps"
	"net/url"
	"slices"
	"strings"

	json "github.com/goccy/go-json"

	"github.com/TencentBlueKing/bk-cli/internal/api"
	"github.com/TencentBlueKing/bk-cli/internal/validate"
)

// ActionInput supplies path and query parameters, request body, stage, and header
// overrides for a YAML action. Param keys use the YAML names and values are
// strings, ints, or bools as declared in the YAML. Omit a key to use its default.
type ActionInput struct {
	Params  map[string]any
	Body    string
	Stage   string
	Headers []string
}

type actionRequestError struct {
	code        string
	message     string
	hint        string
	missingFlag string
}

func (e *actionRequestError) Error() string {
	return e.message
}

func missingActionParam(flag string) *actionRequestError {
	return &actionRequestError{
		code:        "missing_param",
		message:     fmt.Sprintf("required parameter --%s is missing", flag),
		missingFlag: flag,
	}
}

func validateActionBody(action *Action, body string) *actionRequestError {
	if action.BodyRequired && strings.TrimSpace(body) == "" {
		return missingActionParam(ActionBodyFlagName)
	}
	return nil
}

func executeAction(
	runtime *Runtime,
	gatewayName string,
	action *Action,
	inputSpec *ActionInputSpec,
	input ActionInput,
) (*RequestResult, error) {
	if err := validateActionBody(action, input.Body); err != nil {
		return nil, err
	}

	pathValues, query, err := bindActionParams(inputSpec, input.Params)
	if err != nil {
		return nil, err
	}

	path, err := buildActionPath(action.Path, pathValues)
	if err != nil {
		return nil, err
	}

	var paramsJSON string
	if len(query) > 0 {
		data, err := json.Marshal(query)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal params: %w", err)
		}
		paramsJSON = string(data)
	}

	return ExecuteRequest(runtime, RequestSpec{
		GatewayName: gatewayName,
		Method:      strings.ToUpper(action.Method),
		Path:        path,
		ParamsJSON:  paramsJSON,
		BodyJSON:    input.Body,
		Headers:     input.Headers,
		Stage:       input.Stage,
		Timeout:     action.Timeout,
		AuthConfig:  action.AuthConfig,
	})
}

func bindActionParams(spec *ActionInputSpec, params map[string]any) (map[string]string, map[string]any, error) {
	path := make(map[string]string)
	query := make(map[string]any)
	unused := maps.Clone(params)
	for _, flag := range spec.GeneratedFlags {
		value, provided := params[flag.Param.Name]
		delete(unused, flag.Param.Name)

		value, err := resolveActionParam(flag, value, provided)
		if err != nil {
			return nil, nil, err
		}

		switch flag.Param.In {
		case "path":
			segment := fmt.Sprint(value)
			// Gateway names are validated against a restricted character set.
			// Keep the raw value for the validator's existing error messages.
			if flag.Param.Name != "gateway_name" {
				segment = url.PathEscape(segment)
			}
			path[flag.Param.Name] = segment
		case "query":
			if shouldIncludeQueryParam(value, provided, flag.Param.Required) {
				query[flag.Param.Name] = value
			}
		}
	}
	if len(unused) > 0 {
		names := strings.Join(slices.Sorted(maps.Keys(unused)), ", ")
		return nil, nil, fmt.Errorf("unknown YAML action parameters: %s", names)
	}
	return path, query, nil
}

func resolveActionParam(flag ActionFlag, value any, provided bool) (any, error) {
	param := flag.Param
	if !provided {
		if param.Required {
			return nil, missingActionParam(flag.FlagName)
		}
		return actionParamDefault(param), nil
	}

	var valid bool
	switch param.Type {
	case "bool":
		_, valid = value.(bool)
	case "int":
		_, valid = value.(int)
	default:
		var raw string
		raw, valid = value.(string)
		if valid && param.Required && raw == "" {
			return nil, missingActionParam(flag.FlagName)
		}
	}
	if !valid {
		return nil, fmt.Errorf("invalid type %T for YAML action parameter %q", value, param.Name)
	}
	return value, nil
}

func buildActionPath(path string, values map[string]string) (string, error) {
	result, err := api.SubstitutePathValues(path, values, map[string]api.PathValueValidator{
		"gateway_name": validate.ValidateGatewayName,
	})
	if err == nil {
		return result, nil
	}
	var fieldErr *validate.FieldError
	if errors.As(err, &fieldErr) && fieldErr.Field == "gateway_name" {
		return "", &actionRequestError{
			code:    "invalid_gateway_name",
			message: err.Error(),
			hint:    "Use a gateway name matching ^[a-z][a-z0-9-]{2,29}$",
		}
	}
	return "", &actionRequestError{
		code:    "path_error",
		message: err.Error(),
		hint:    "Check that all path params are defined and provided",
	}
}

// shouldIncludeQueryParam preserves the CLI's legacy query default behavior.
func shouldIncludeQueryParam(value any, provided, required bool) bool {
	switch val := value.(type) {
	case bool:
		return val || provided
	case int:
		return provided || required
	case string:
		return val != ""
	default:
		return false
	}
}
