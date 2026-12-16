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
	"io/fs"
	"os"
	"path/filepath"
)

const addHint = "Run 'bk-cli mcp add --help' for usage"

// AddServer adds a new server to the configuration file, creating the file
// when it does not exist. The existing file must be valid, the name must be
// new, and the new entry must pass the same checks as loading, including its
// authentication headers; otherwise nothing is written.
func AddServer(explicit, name, endpoint string, headers map[string]string) (*Server, string, error) {
	path, document, err := readDocument(explicit, true)
	if err != nil {
		return nil, "", err
	}
	entries, _ := document["mcpServers"].(map[string]any)
	if _, exists := entries[name]; exists {
		return nil, path, newError(
			CodeServerExists,
			fmt.Sprintf("MCP server %q is already defined in %s", name, path),
			fmt.Sprintf("Run 'bk-cli mcp remove %s' first, or choose another name", name),
		)
	}
	entry := map[string]any{"type": TransportHTTP, "url": endpoint}
	if len(headers) > 0 {
		values := make(map[string]any, len(headers))
		for key, value := range headers {
			values[key] = value
		}
		entry["headers"] = values
	}
	// Problems with the new entry come from the command line, not the file.
	server, err := parseServer(name, entry)
	if err != nil {
		return nil, path, newError(CodeInvalidArguments, err.Error(), addHint)
	}
	if _, err := server.RequestHeaders(); err != nil {
		var failure *Error
		if errors.As(err, &failure) && failure.Code == CodeInvalidConfig {
			return nil, path, newError(CodeInvalidArguments, failure.Message, addHint)
		}
		return nil, path, err
	}
	server.ConfigFile = path
	entries[name] = entry
	return server, path, writeDocument(path, document)
}

// RemoveServer deletes a server from an existing, valid configuration file.
func RemoveServer(explicit, name string) (string, error) {
	path, document, err := readDocument(explicit, false)
	if err != nil {
		return "", err
	}
	entries, _ := document["mcpServers"].(map[string]any)
	if _, exists := entries[name]; !exists {
		return path, newError(
			CodeServerNotFound,
			fmt.Sprintf("MCP server %q is not defined in %s", name, path),
			"Run 'bk-cli mcp --list' to see configured servers",
		)
	}
	delete(entries, name)
	return path, writeDocument(path, document)
}

// readDocument returns the raw configuration document after validating it like
// LoadConfig, so a broken file is reported instead of being overwritten. Entries
// bk-cli does not support are kept exactly as decoded.
func readDocument(explicit string, allowMissing bool) (string, map[string]any, error) {
	path, err := ConfigPath(explicit)
	if err != nil {
		return "", nil, err
	}
	data, err := readConfigFile(path)
	var failure *Error
	if allowMissing && errors.As(err, &failure) && failure.Code == CodeConfigNotFound {
		return path, map[string]any{"mcpServers": map[string]any{}}, nil
	}
	if err != nil {
		return "", nil, err
	}
	document, err := decodeJSONObject(data, true)
	if err != nil {
		return "", nil, configError(fmt.Sprintf("%s: %v", path, err))
	}
	if _, _, err := parseServers(document); err != nil {
		return "", nil, configError(fmt.Sprintf("%s: %v", path, err))
	}
	return path, document, nil
}

// writeDocument replaces the file atomically with owner-only permissions. A
// symlinked configuration file is updated at its target.
func writeDocument(path string, document map[string]any) error {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(document); err != nil {
		return configError("cannot encode the MCP configuration")
	}
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	} else if !errors.Is(err, fs.ErrNotExist) {
		return configError("cannot resolve " + path)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return configError("cannot create " + dir)
	}
	temp, err := os.CreateTemp(dir, ".mcp-*.json")
	if err != nil {
		return configError("cannot write " + path)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, writeErr := temp.Write(buffer.Bytes())
	if writeErr == nil {
		writeErr = temp.Sync()
	}
	if closeErr := temp.Close(); writeErr == nil {
		writeErr = closeErr
	}
	if writeErr == nil {
		writeErr = os.Rename(temp.Name(), path)
	}
	if writeErr != nil {
		return configError("cannot write " + path)
	}
	return nil
}
