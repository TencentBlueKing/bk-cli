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

package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// UnmarshalYAML preserves explicit null and the original spelling of decimal
// numbers. Custom decoders must check unknown keys themselves.
func (c *Check) UnmarshalYAML(node *yaml.Node) error {
	var fields map[string]yaml.Node
	if err := node.Decode(&fields); err != nil {
		return err
	}
	*c = Check{}
	for name, value := range fields {
		switch name {
		case "path", "kind", "contains":
			if value.Kind == yaml.AliasNode {
				value = *value.Alias
			}
			if value.Kind != yaml.ScalarNode || value.ShortTag() != "!!str" ||
				strings.TrimSpace(value.Value) == "" {
				return fmt.Errorf("line %d: %s must be a nonempty string", value.Line, name)
			}
			switch name {
			case "path":
				c.Path = value.Value
			case "kind":
				c.Kind = strings.ToLower(value.Value)
			case "contains":
				c.Contains = value.Value
			}
		case "length_at_least":
			if value.ShortTag() != "!!int" || value.Decode(&c.LengthAtLeast) != nil {
				return fmt.Errorf("line %d: length_at_least must be an integer", value.Line)
			}
		case "equals":
			want, err := expectedValue(&value)
			if err != nil {
				return fmt.Errorf("line %d: equals: %w", value.Line, err)
			}
			c.Equals, c.equalsSet = want, true
		default:
			return fmt.Errorf("line %d: unknown check field %q", value.Line, name)
		}
	}
	return nil
}

func (c Check) validate() error {
	for part := range strings.SplitSeq(c.Path, ".") {
		if strings.TrimSpace(part) == "" {
			return fmt.Errorf("invalid check path %q", c.Path)
		}
	}
	if !c.equalsSet && c.Equals == nil && c.Kind == "" && c.Contains == "" && c.LengthAtLeast == nil {
		return errors.New("check requires an operator (equals, contains, kind or length_at_least)")
	}
	switch c.Kind {
	case "", "string", "number", "bool", "list", "map", "null":
	default:
		return fmt.Errorf("invalid kind %q", c.Kind)
	}
	if c.LengthAtLeast != nil && *c.LengthAtLeast < 0 {
		return errors.New("length_at_least must be nonnegative")
	}
	return nil
}

// yaml.v3 otherwise rounds decimals and integers larger than uint64 to float64.
func expectedValue(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.MappingNode:
		out := make(map[string]any)
		for i := 0; i < len(n.Content); i += 2 {
			if n.Content[i].Kind != yaml.ScalarNode || n.Content[i].ShortTag() != "!!str" {
				return nil, errors.New("expected a string object key")
			}
			key := n.Content[i].Value
			if _, exists := out[key]; exists {
				return nil, fmt.Errorf("duplicate key %q", key)
			}
			v, err := expectedValue(n.Content[i+1])
			if err != nil {
				return nil, err
			}
			out[key] = v
		}
		return out, nil
	case yaml.SequenceNode:
		out := make([]any, len(n.Content))
		for i, elem := range n.Content {
			v, err := expectedValue(elem)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	case yaml.ScalarNode:
		if n.ShortTag() == "!!float" {
			if _, ok := exactNumber(n.Value); !ok {
				return nil, fmt.Errorf("invalid number %q", n.Value)
			}
			return json.Number(n.Value), nil
		}
		var value any
		err := n.Decode(&value)
		return value, err
	default:
		return nil, errors.New("expected a JSON value")
	}
}

func valuesEqual(actual, expected any) bool {
	switch got := actual.(type) {
	case map[string]any:
		want, ok := expected.(map[string]any)
		return ok && maps.EqualFunc(got, want, valuesEqual)
	case []any:
		want, ok := expected.([]any)
		return ok && slices.EqualFunc(got, want, valuesEqual)
	case json.Number:
		switch expected.(type) {
		case json.Number, int, int32, int64, uint, uint32, uint64, float32, float64:
			left, lok := exactNumber(got.String())
			right, rok := exactNumber(fmt.Sprint(expected))
			return lok && rok && left.Cmp(right) == 0
		}
		return false
	default:
		return actual == expected
	}
}

// Bound work before expanding powers of ten, as in internal/mcpclient.
func exactNumber(text string) (*big.Rat, bool) {
	if len(text) > 4096 {
		return nil, false
	}
	if i := strings.IndexAny(text, "eE"); i >= 0 {
		exp, err := strconv.Atoi(text[i+1:])
		if err != nil || exp > 10000 || exp < -10000 {
			return nil, false
		}
	}
	return new(big.Rat).SetString(text)
}
