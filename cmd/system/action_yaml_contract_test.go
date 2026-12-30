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
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/TencentBlueKing/bk-cli/internal/api"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
)

const testActionYAML = `name: demo
gateway_name: bk-demo
actions:
  - name: list_items
    description: List items
    method: GET
    path: /items/{id}
    authConfig:
      appVerifiedRequired: true
      userVerifiedRequired: false
      resourcePermissionRequired: false
    params:
      - {name: id, in: path, type: string, required: true}
      - {name: limit, in: query, type: int, default: "5"}
`

func TestStrictActionYAML(t *testing.T) {
	if _, err := loadCheckedActionYAML([]byte(testActionYAML)); err != nil {
		t.Fatalf("valid action: %v", err)
	}
	for _, tc := range []struct{ old, replacement, want string }{
		{"gateway_name: bk-demo", "gateway_name: bk-demo\nextra: true", "extra"},
		{"resourcePermissionRequired: false", "resourcePermissionRequired: false\n      newAuthKey: false", "newAuthKey"},
		{"resourcePermissionRequired: false", "appVerifiedRequired: false", "already defined"},
		{"description: List items", "description: null", "description"},
		{"description: List items", "description: true", "description"},
		{"userVerifiedRequired: false", "userVerifiedRequired: 'false'", "userVerifiedRequired"},
		{"userVerifiedRequired: false", "", "userVerifiedRequired"},
		{"method: GET", "method: UNKNOWN", "method"},
		{"path: /items/{id}", "path: https://example.com/items/{id}", "path"},
		{"method: GET", "method: GET\n    timeout: 0s", "timeout"},
		{"method: GET", "method: GET\n    body_required: 'true'", "body_required"},
		{"method: GET", "method: GET\n    body_schema: [invalid]", "body_schema"},
		{"path: /items/{id}", "path: /items/{id}/{other}", "{other}"},
		{"in: path, type: string, required: true", "in: path, type: string", "default"},
		{"default: \"5\"", "default: invalid", "default"},
		{"default: \"5\"", "default: 5", "default"},
		{"default: \"5\"", "default: ''", "default"},
		{"type: int, default: \"5\"", "type: bool, default: 'yes'", "default"},
		{"type: int, default: \"5\"", "type: unknown, default: '5'", "type"},
		{"name: limit", "name: format", "conflict"},
		{"name: limit", "name: id", "conflict"},
		{"", "", "document"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			content := strings.Replace(testActionYAML, tc.old, tc.replacement, 1)
			if tc.want == "document" {
				content += "---\nname: another\n"
			}
			if _, err := loadCheckedActionYAML(
				[]byte(content),
			); err == nil ||
				!strings.Contains(err.Error(), tc.want) {
				t.Errorf("wanted error containing %q, got %v", tc.want, err)
			}
		})
	}
}

// Keep the runtime's permissive loader for installed builds. The checked-in YAML
// must pass the strict reader as well as the real loader and flag builder.
func loadCheckedActionYAML(data []byte) (*syslib.System, error) {
	reader := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := reader.Decode(&doc); err != nil {
		return nil, err
	}
	if err := reader.Decode(new(yaml.Node)); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("expected a single YAML document")
	}
	if err := checkActionYAMLTypes(doc.Content[0], reflect.TypeFor[syslib.System](), "system"); err != nil {
		return nil, err
	}
	sys, err := syslib.LoadFromYAML(data)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(sys.Name) == "" || len(sys.Actions) == 0 {
		return nil, fmt.Errorf("system requires a name and at least one action")
	}
	seen := make(map[string]bool)
	for i := range sys.Actions {
		action := &sys.Actions[i]
		if seen[action.Name] {
			return nil, fmt.Errorf("duplicate action %q", action.Name)
		}
		seen[action.Name] = true
		if err := checkYAMLAction(action); err != nil {
			return nil, fmt.Errorf("action %q: %w", action.Name, err)
		}
	}
	return sys, nil
}

// yaml.v3 coerces some scalars into strings and booleans. Inspect tags before
// unmarshalling while keeping field types and names tied to the runtime model.
func checkActionYAMLTypes(node *yaml.Node, typ reflect.Type, field string) error {
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	want := map[reflect.Kind]struct {
		kind yaml.Kind
		tag  string
	}{
		reflect.Struct: {yaml.MappingNode, "!!map"},
		reflect.Slice:  {yaml.SequenceNode, "!!seq"},
		reflect.String: {yaml.ScalarNode, "!!str"},
		reflect.Bool:   {yaml.ScalarNode, "!!bool"},
	}[typ.Kind()]
	if node.Kind != want.kind || node.ShortTag() != want.tag {
		return fmt.Errorf("line %d: %s requires %s with YAML tag %s", node.Line, field, typ.Kind(), want.tag)
	}
	switch typ.Kind() {
	case reflect.Slice:
		for i, item := range node.Content {
			if err := checkActionYAMLTypes(item, typ.Elem(), fmt.Sprintf("%s[%d]", field, i)); err != nil {
				return err
			}
		}
	case reflect.Struct:
		fields := make(map[string]reflect.Type)
		for i := range typ.NumField() {
			f := typ.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
			fields[name] = f.Type
		}
		present := make(map[string]*yaml.Node)
		for i := 0; i < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			name := key.Value
			ft, ok := fields[name]
			fieldName := field + "." + name
			if !ok || key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
				return fmt.Errorf("line %d: unknown field %s", key.Line, fieldName)
			}
			if present[name] != nil {
				return fmt.Errorf("line %d: %s is already defined", key.Line, fieldName)
			}
			present[name] = value
			if err := checkActionYAMLTypes(value, ft, fieldName); err != nil {
				return err
			}
			if (name == "timeout" || name == "body_schema") && strings.TrimSpace(value.Value) == "" {
				return fmt.Errorf("line %d: %s must not be empty", value.Line, fieldName)
			}
		}
		switch typ {
		case reflect.TypeFor[syslib.AuthConfig]():
			for i := range typ.NumField() {
				name := typ.Field(i).Tag.Get("yaml")
				if present[name] == nil {
					return fmt.Errorf("line %d: %s.%s must be explicit", node.Line, field, name)
				}
			}
		case reflect.TypeFor[syslib.Param]():
			if d, k := present["default"], present["type"]; d != nil && k != nil && d.Value == "" &&
				k.Value != "string" {
				return fmt.Errorf("line %d: %s.default requires a %s value", d.Line, field, k.Value)
			}
		}
	}
	return nil
}

func checkYAMLAction(action *syslib.Action) error {
	if fields := strings.Fields(
		action.Name,
	); len(fields) != 1 || fields[0] != action.Name ||
		strings.HasPrefix(action.Name, "-") {
		return fmt.Errorf("name must be a nonempty command word")
	}
	if strings.TrimSpace(action.Description) == "" {
		return fmt.Errorf("description is required")
	}
	switch action.Method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodOptions, http.MethodConnect, http.MethodTrace:
	default:
		return fmt.Errorf("invalid HTTP method %q", action.Method)
	}
	if !strings.HasPrefix(action.Path, "/") || strings.HasPrefix(action.Path, "//") {
		return fmt.Errorf("path must start with one slash and be relative to the gateway")
	}
	if action.Timeout != "" {
		timeout, err := time.ParseDuration(action.Timeout)
		if err != nil || timeout <= 0 {
			return fmt.Errorf("timeout must be a positive duration")
		}
	}
	if _, err := syslib.BuildActionInputSpec(action); err != nil {
		return err
	}

	paths := make(map[string]string)
	headers := make(map[string]bool)
	for _, param := range action.Params {
		if err := checkYAMLParam(param); err != nil {
			return fmt.Errorf("param %q: %w", param.Name, err)
		}
		switch param.In {
		case "path":
			paths[param.Name] = "sample"
		case "header":
			name := strings.ToLower(param.Name)
			if headers[name] {
				return fmt.Errorf("duplicate header param %q", param.Name)
			}
			headers[name] = true
		}
	}
	resolvedPath, err := api.SubstitutePathValues(action.Path, paths, nil)
	if err != nil {
		return err
	}
	if strings.ContainsAny(resolvedPath, "{}") {
		return fmt.Errorf("path has malformed placeholders: %q", action.Path)
	}
	return nil
}

func checkYAMLParam(param syslib.Param) error {
	if strings.TrimSpace(param.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if param.In == "path" && !param.Required && strings.TrimSpace(param.Default) == "" {
		return fmt.Errorf("path param must be required or have a nonempty default")
	}
	switch param.Type {
	case "string":
	case "int":
		if param.Default != "" {
			if _, err := strconv.Atoi(param.Default); err != nil {
				return fmt.Errorf("invalid integer default %q", param.Default)
			}
		}
	case "bool":
		if param.Default != "" && param.Default != "true" && param.Default != "false" {
			return fmt.Errorf("boolean default must be true or false")
		}
	default:
		return fmt.Errorf("unsupported param type %q", param.Type)
	}
	return nil
}
