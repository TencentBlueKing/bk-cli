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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// MaxJSONDepth bounds nesting for every JSON document handled by MCP commands.
const MaxJSONDepth = 128

// decodeJSON decodes exactly one JSON value. Numbers stay json.Number so no
// value is changed by a float64 round trip. With rejectDuplicates, repeated
// object keys are an error instead of silently keeping the last value.
//
// Errors describe only the position, never the input text, because the input
// may contain credentials.
func decodeJSON(data []byte, rejectDuplicates bool) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	reader := &jsonReader{decoder: decoder, rejectDuplicates: rejectDuplicates}
	value, err := reader.value(0)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("unexpected data after the JSON value at byte offset %d", decoder.InputOffset())
	}
	return value, nil
}

// decodeJSONObject decodes a document whose top level must be an object.
func decodeJSONObject(data []byte, rejectDuplicates bool) (map[string]any, error) {
	value, err := decodeJSON(data, rejectDuplicates)
	if err != nil {
		return nil, err
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("the JSON value must be an object")
	}
	return object, nil
}

type jsonReader struct {
	decoder          *json.Decoder
	rejectDuplicates bool
}

func (r *jsonReader) value(depth int) (any, error) {
	token, err := r.decoder.Token()
	if err != nil {
		return nil, r.syntaxError(err)
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return token, nil
	}
	if depth >= MaxJSONDepth {
		return nil, fmt.Errorf("JSON nesting exceeds %d levels", MaxJSONDepth)
	}
	// A value can only start with an opening delimiter.
	if delim == '{' {
		return r.object(depth)
	}
	return r.array(depth)
}

func (r *jsonReader) object(depth int) (map[string]any, error) {
	object := map[string]any{}
	for r.decoder.More() {
		keyToken, err := r.decoder.Token()
		if err != nil {
			return nil, r.syntaxError(err)
		}
		key, _ := keyToken.(string) // object keys are always strings
		if _, exists := object[key]; exists && r.rejectDuplicates {
			return nil, fmt.Errorf("duplicate JSON key %q at byte offset %d", key, r.decoder.InputOffset())
		}
		if object[key], err = r.value(depth + 1); err != nil {
			return nil, err
		}
	}
	_, err := r.decoder.Token() // consume '}'
	return object, r.syntaxError(err)
}

func (r *jsonReader) array(depth int) ([]any, error) {
	array := []any{}
	for r.decoder.More() {
		item, err := r.value(depth + 1)
		if err != nil {
			return nil, err
		}
		array = append(array, item)
	}
	_, err := r.decoder.Token() // consume ']'
	return array, r.syntaxError(err)
}

func (r *jsonReader) syntaxError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errors.New("incomplete JSON input")
	}
	return fmt.Errorf("invalid JSON at byte offset %d", r.decoder.InputOffset())
}

// DecodeArguments decodes a complete tools/call arguments object: strict JSON,
// one top-level object, no duplicate keys, numbers preserved exactly.
func DecodeArguments(data []byte) (map[string]any, error) {
	return decodeJSONObject(data, true)
}
