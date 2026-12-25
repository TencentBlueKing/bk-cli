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
// in an existing directory. The existing file must be valid, the name must be
// new, and the new entry must pass the same checks as loading, including its
// authentication headers; otherwise the configuration is unchanged.
func AddServer(explicit, name, endpoint string, headers map[string]string) (*Server, string, error) {
	write, err := beginConfigWrite(explicit, true)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = write.lock.Close() }()
	_, document, err := loadDocument(write.target, true)
	if err != nil {
		return nil, "", err
	}
	path := write.path
	entries, _ := document["mcpServers"].(map[string]any)
	if _, exists := entries[name]; exists {
		return nil, path, newError(
			CodeServerExists,
			fmt.Sprintf("MCP server %q is already defined in %s", name, path),
			"Choose another name or run 'bk-cli mcp remove' with the same --config path",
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
	return server, path, writeDocument(write.target, document)
}

// RemoveServer deletes a server from an existing, valid configuration file.
func RemoveServer(explicit, name string) (string, error) {
	write, err := beginConfigWrite(explicit, false)
	if err != nil {
		return "", err
	}
	defer func() { _ = write.lock.Close() }()
	_, document, err := loadDocument(write.target, false)
	if err != nil {
		return "", err
	}
	path := write.path
	entries, _ := document["mcpServers"].(map[string]any)
	if _, exists := entries[name]; !exists {
		return path, newError(
			CodeServerNotFound,
			fmt.Sprintf("MCP server %q is not defined in %s", name, path),
			listHint,
		)
	}
	delete(entries, name)
	return path, writeDocument(write.target, document)
}

type configWrite struct {
	path   string   // user-selected path, for output
	target string   // resolved path, for the entire read/modify/write transaction
	lock   *os.File // closing the handle releases the lock
}

func beginConfigWrite(explicit string, create bool) (*configWrite, error) {
	path, err := configPath(explicit)
	if err != nil {
		return nil, err
	}
	target, err := configWriteTarget(path, create)
	if err != nil {
		if !create && errors.Is(err, fs.ErrNotExist) {
			return nil, configNotFound(path)
		}
		return nil, configError("cannot resolve " + path)
	}

	// The lock must survive atomic replacement of the configuration. Keep its
	// path stable so every process waiting on it uses the same file.
	lock, err := openConfigLock(target + ".lock")
	if err != nil {
		return nil, configError(fmt.Sprintf("cannot lock %s: %v", path, err))
	}
	if err := lockConfigFile(lock); err != nil {
		_ = lock.Close()
		return nil, configError(fmt.Sprintf("cannot lock %s: %v", path, err))
	}
	return &configWrite{path: path, target: target, lock: lock}, nil
}

// openConfigLock creates a new sidecar exclusively. Never create a file
// through a dangling link or use an unrelated configuration as the lock.
func openConfigLock(path string) (*os.File, error) {
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if !errors.Is(err, fs.ErrExist) {
		return lock, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != 0 {
		return nil, errors.New("expected an empty regular lock file")
	}
	lock, err = os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	opened, err := lock.Stat()
	if err != nil || !os.SameFile(info, opened) {
		_ = lock.Close()
		return nil, errors.New("lock file changed while opening")
	}
	return lock, nil
}

func configWriteTarget(path string, create bool) (string, error) {
	// Lstat distinguishes a missing file from a dangling symlink. The latter
	// must be reported instead of replacing the link itself.
	_, err := os.Lstat(path)
	if err == nil {
		return filepath.EvalSymlinks(path)
	}
	if !create || !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	// A context may have been deleted since selection. Never recreate it here.
	targetDir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(targetDir, filepath.Base(path)), nil
}

// writeDocument replaces the resolved file atomically with owner-only permissions.
// The caller must hold its configuration lock.
func writeDocument(path string, document map[string]any) error {
	// Keep the encoding compact so nesting cannot amplify its size through indentation.
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(document); err != nil {
		return configError("cannot encode the MCP configuration")
	}
	if buffer.Len() > MaxResponseBytes {
		return configError(fmt.Sprintf("updated configuration exceeds %d bytes: %s", MaxResponseBytes, path))
	}
	temp, err := createConfigTemp(filepath.Dir(path))
	if err != nil {
		return configError(fmt.Sprintf("cannot create a private temporary file for %s: %v", path, err))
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
