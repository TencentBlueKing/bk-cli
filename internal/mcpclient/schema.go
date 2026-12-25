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

package mcpclient

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Numeric validation bounds prevent unbounded big.Rat allocations from huge
// exponents while keeping exact wire text for accepted numbers.
const (
	maxNumberChars    = 4096
	maxNumberExponent = 10000
)

// reservedOptions are CLI option names that tool properties can never use.
// Single letters cover the -h/-v short options.
var reservedOptions = map[string]bool{
	"body": true, "config": true, "context": true, "dry-run": true,
	"format": true, "h": true, "header": true, "help": true, "insecure": true, "jq": true,
	"timeout": true, "v": true, "verbose": true,
}

// ReservedOption reports whether name belongs to the CLI rather than a tool.
func ReservedOption(name string) bool { return reservedOptions[name] }

var optionNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// flagTypes are the JSON Schema types that map unambiguously to one option.
var flagTypes = map[string]bool{
	"string": true, "integer": true, "number": true, "boolean": true, "array": true, "object": true,
}

// Parameter describes one top-level inputSchema property.
type Parameter struct {
	Name        string
	Type        string // the single JSON Schema type, or "" when not a single type
	Required    bool
	Description string
	Enum        []any
	// BodyOnly is non-empty when the property cannot be an option and must be
	// passed through --body; it explains why.
	BodyOnly string
}

// Parameters lists schema properties and required keys, required ones first.
func Parameters(schema map[string]any) []Parameter {
	properties, _ := schema["properties"].(map[string]any)
	required := map[string]bool{}
	if names, ok := schema["required"].([]any); ok {
		for _, name := range names {
			if text, ok := name.(string); ok {
				required[text] = true
			}
		}
	}
	parameters := make([]Parameter, 0, len(properties))
	for name, raw := range properties {
		property, _ := raw.(map[string]any)
		parameter := Parameter{Name: name, Required: required[name]}
		parameter.Type, _ = property["type"].(string)
		parameter.Enum, _ = property["enum"].([]any)
		if description, ok := property["description"].(string); ok {
			parameter.Description = description
		} else if title, ok := property["title"].(string); ok {
			parameter.Description = title
		}
		switch {
		case reservedOptions[name]:
			parameter.BodyOnly = "the name is reserved by bk-cli"
		case !optionNamePattern.MatchString(name):
			parameter.BodyOnly = "the name cannot be used as an option"
		case !flagTypes[parameter.Type] || hasCombinator(property):
			parameter.BodyOnly = "the schema is not a single basic type"
		}
		parameters = append(parameters, parameter)
	}
	// JSON Schema allows required keys without a corresponding property.
	// There is no type to infer for an option, so only --body can supply them.
	for name := range required {
		if _, defined := properties[name]; !defined {
			parameters = append(parameters, Parameter{
				Name: name, Required: true, BodyOnly: "the schema does not define this property",
			})
		}
	}
	sort.Slice(parameters, func(i, j int) bool {
		if parameters[i].Required != parameters[j].Required {
			return parameters[i].Required
		}
		return parameters[i].Name < parameters[j].Name
	})
	return parameters
}

func hasCombinator(property map[string]any) bool {
	for _, key := range []string{"$ref", "allOf", "anyOf", "oneOf", "not"} {
		if _, ok := property[key]; ok {
			return true
		}
	}
	return false
}

// NamedArgument is one --name value option given after the tool name.
type NamedArgument struct {
	Name  string
	Value string
}

// BuildArguments returns the final tools/call arguments. A non-nil body is the
// complete arguments object: named options are then checked for validity but
// not merged or sent. Only explicitly provided values are ever included.
func BuildArguments(schema map[string]any, named []NamedArgument, body map[string]any) (map[string]any, error) {
	parameters := map[string]Parameter{}
	for _, parameter := range Parameters(schema) {
		parameters[parameter.Name] = parameter
	}
	arguments := map[string]any{}
	for _, argument := range named {
		parameter, ok := parameters[argument.Name]
		if !ok {
			return nil, argumentError(fmt.Sprintf("unknown option --%s for this tool", argument.Name))
		}
		if parameter.BodyOnly != "" {
			return nil, argumentError(
				fmt.Sprintf(
					"--%s cannot be passed as an option because %s; use --body",
					argument.Name,
					parameter.BodyOnly,
				),
			)
		}
		value, err := parseOptionValue(parameter.Type, argument.Value)
		if err != nil {
			return nil, argumentError(fmt.Sprintf("--%s: %v", argument.Name, err))
		}
		arguments[argument.Name] = value
	}
	if body != nil {
		arguments = body
	}
	if err := checkArguments(parameters, arguments); err != nil {
		return nil, err
	}
	return arguments, nil
}

func parseOptionValue(kind, raw string) (any, error) {
	switch kind {
	case "string":
		if !utf8.ValidString(raw) {
			return nil, errors.New("expected valid UTF-8")
		}
		return raw, nil
	case "boolean":
		switch raw {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return nil, fmt.Errorf("expected true or false")
	}
	value, err := decodeJSON([]byte(raw), true)
	if err != nil || !matchesType(kind, value) {
		return nil, fmt.Errorf("expected a JSON %s", kind)
	}
	return value, nil
}

// checkArguments applies the constraints that can be checked safely locally:
// required properties, single basic types and enum membership. Everything
// else is left to the server, which remains the final validator.
func checkArguments(parameters map[string]Parameter, arguments map[string]any) error {
	names := make([]string, 0, len(parameters))
	for name := range parameters {
		names = append(names, name)
	}
	sort.Strings(names)
	var missing []string
	for _, name := range names {
		parameter := parameters[name]
		value, present := arguments[name]
		if !present {
			if parameter.Required {
				missing = append(missing, name)
			}
			continue
		}
		if parameter.Type != "" && !matchesType(parameter.Type, value) {
			return argumentError(fmt.Sprintf("%q must be a JSON %s", name, parameter.Type))
		}
		if len(parameter.Enum) > 0 && !enumContains(parameter.Enum, value) {
			return argumentError(fmt.Sprintf("%q must be one of %s", name, encodeCompact(parameter.Enum)))
		}
	}
	if len(missing) > 0 {
		return argumentError("missing required arguments: " + strings.Join(missing, ", "))
	}
	return nil
}

func matchesType(kind string, value any) bool {
	switch kind {
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "number":
		number, ok := value.(json.Number)
		if !ok {
			return false
		}
		_, ok = parseRational(number)
		return ok
	case "integer":
		number, ok := value.(json.Number)
		if !ok {
			return false
		}
		rat, ok := parseRational(number)
		return ok && rat.IsInt()
	case "array":
		_, ok := value.([]any)
		return ok
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "null":
		return value == nil
	}
	return true // unknown keywords are left to the server
}

func enumContains(enum []any, value any) bool {
	return slices.ContainsFunc(enum, func(candidate any) bool {
		return equalJSON(value, candidate)
	})
}

// JSON objects are unordered, arrays are ordered and numbers compare by value.
func equalJSON(left, right any) bool {
	switch v := left.(type) {
	case json.Number:
		n, ok := right.(json.Number)
		return ok && (v == n || sameNumber(v, n))
	case []any:
		items, ok := right.([]any)
		return ok && slices.EqualFunc(v, items, equalJSON)
	case map[string]any:
		fields, ok := right.(map[string]any)
		return ok && maps.EqualFunc(v, fields, equalJSON)
	default:
		return left == right
	}
}

func sameNumber(left, right json.Number) bool {
	l, lok := parseRational(left)
	r, rok := parseRational(right)
	return lok && rok && l.Cmp(r) == 0
}

func parseRational(number json.Number) (*big.Rat, bool) {
	text := string(number)
	if len(text) > maxNumberChars {
		return nil, false
	}
	if index := strings.IndexAny(text, "eE"); index >= 0 {
		exponent, err := strconv.Atoi(text[index+1:])
		if err != nil || exponent > maxNumberExponent || exponent < -maxNumberExponent {
			return nil, false
		}
	}
	return new(big.Rat).SetString(text)
}

func encodeCompact(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "the allowed values"
	}
	return string(data)
}
