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

package monitor

import (
	"encoding/json"
	"errors"

	"go.yaml.in/yaml/v3"
)

type profileIndexID int64

// UnmarshalYAML rejects fractional IDs before yaml.v3 can truncate them.
func (id *profileIndexID) UnmarshalYAML(node *yaml.Node) error {
	if node.ShortTag() != "!!int" {
		return errors.New("index_set_id must be an integer")
	}
	return node.Decode((*int64)(id))
}

type profileValues map[string]any

// UnmarshalYAML preserves numeric literals in dynamic profile parameters.
func (values *profileValues) UnmarshalYAML(node *yaml.Node) error {
	// Let yaml.v3 validate duplicate keys, cycles and alias expansion before
	// following any aliases. Recover numeric tokens from their source nodes.
	var fields map[string]any
	if err := node.Decode(&fields); err != nil {
		return err
	}
	if err := restoreProfileNumbers(node, fields); err != nil {
		return err
	}
	*values = fields
	return nil
}

func restoreProfileNumbers(node *yaml.Node, fields map[string]any) error {
	// Decode the keys with YAML merge semantics so inherited values use the
	// correct source node even when a local field overrides an anchor.
	var sources map[string]yaml.Node
	if err := node.Decode(&sources); err != nil {
		return err
	}
	for key, value := range fields {
		source := sources[key]
		exact, err := profileValue(&source, value)
		if err != nil {
			return err
		}
		fields[key] = exact
	}
	return nil
}

func profileValue(node *yaml.Node, value any) (any, error) {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	switch v := value.(type) {
	case map[string]any:
		return v, restoreProfileNumbers(node, v)
	case map[any]any:
		return nil, errors.New("expected string keys in profile parameters")
	case []any:
		if len(v) != len(node.Content) {
			return nil, errors.New("invalid profile sequence")
		}
		for i, item := range v {
			exact, err := profileValue(node.Content[i], item)
			if err != nil {
				return nil, err
			}
			v[i] = exact
		}
	case string:
		// yaml.v3 falls back to a string for plain numbers outside float64's range.
		if node.Style == 0 && json.Valid([]byte(v)) && decimalParts.MatchString(v) {
			return nil, errors.New("profile number out of range")
		}
	case float64:
		// Includes integer literals outside uint64. Never format the rounded value.
		number, ok := parseNumber(node.Value)
		if !ok {
			return nil, errors.New("expected a JSON number")
		}
		return number, nil
	}
	return value, nil
}
