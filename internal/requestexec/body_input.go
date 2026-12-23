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

package requestexec

import (
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	bodyFilePrefix = "@"
	bodyStdinToken = "-"
)

// ResolveBodyJSON reads the inline, file or stdin form of --body for commands
// that need to validate the JSON before passing it to the shared executor.
func ResolveBodyJSON(body string) (string, error) {
	data, err := ReadBodyInput(body, os.Stdin, 0)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ReadBodyInput resolves the shared --body syntax: inline text, @file, or - for
// stdin. A positive limit rejects file and stdin input larger than limit bytes
// while reading, so oversized input is never fully buffered.
func ReadBodyInput(body string, stdin io.Reader, limit int64) ([]byte, error) {
	switch {
	case body == bodyStdinToken:
		data, err := readLimited(stdin, limit)
		if err != nil {
			return nil, fmt.Errorf("failed to read --body stdin: %w", err)
		}
		return bodyData("stdin", data)
	case strings.HasPrefix(body, bodyFilePrefix):
		path := strings.TrimPrefix(body, bodyFilePrefix)
		if path == "" {
			return nil, fmt.Errorf("--body @file path is required")
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read --body file %q: %w", path, err)
		}
		defer func() { _ = file.Close() }()
		data, err := readLimited(file, limit)
		if err != nil {
			return nil, fmt.Errorf("failed to read --body file %q: %w", path, err)
		}
		return bodyData(fmt.Sprintf("file %q", path), data)
	default:
		if limit > 0 && int64(len(body)) > limit {
			return nil, fmt.Errorf("--body exceeds %d bytes", limit)
		}
		return []byte(body), nil
	}
}

func readLimited(reader io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 {
		return io.ReadAll(reader)
	}
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("input exceeds %d bytes", limit)
	}
	return data, nil
}

func bodyData(source string, data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("--body %s is empty", source)
	}
	return data, nil
}
