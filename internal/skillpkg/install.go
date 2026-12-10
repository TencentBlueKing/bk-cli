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

package skillpkg

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Metadata records provenance written by Install. Hash covers package contents
// and executable bits, excluding this record. Mode is always "install" and
// Target is the absolute installed package directory. It is informational;
// unchanged detection verifies the actual contents and supplied provenance.
type Metadata struct {
	Source  string `json:"source"`
	Version string `json:"version"`
	Name    string `json:"name"`
	Hash    string `json:"hash"`
	Target  string `json:"target"`
	Mode    string `json:"mode"`
}

// Extract writes an untracked package to <dir>/<Name>. Existing directories
// require force, even when their contents match. The complete new tree is staged
// before the old tree is moved aside; failed publication restores the old tree.
func (p *Package) Extract(dir string, force bool) (Result, error) {
	return p.materialize(dir, force, nil)
}

// Install writes a tracked package to <dir>/<Name>. Without force, an existing
// directory is unchanged only if metadata, source, version and actual content
// match. Changed content/provenance or an untracked directory requires force.
func (p *Package) Install(dir string, force bool, source, version string) (Result, error) {
	if strings.TrimSpace(source) == "" {
		return Result{}, errors.New("install source must not be empty")
	}
	return p.materialize(dir, force, &Metadata{Source: source, Version: version})
}

func (p *Package) materialize(dir string, force bool, metadata *Metadata) (Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.snapshot == nil {
		return Result{}, os.ErrClosed
	}
	absolute, err := ExpandPath(dir)
	if err != nil {
		return Result{}, err
	}
	root, err := openDirectory(absolute, true)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = root.Close() }()
	result := Result{Name: p.name, Path: filepath.Join(absolute, p.name), Hash: p.hash, Files: p.files}
	exists, err := targetInfo(root, p.name, true)
	if err != nil {
		return Result{}, err
	}
	if exists && metadata != nil && !force {
		if p.unchanged(root, *metadata) {
			result.Status = StatusUnchanged
			return result, nil
		}
	}
	if exists && !force {
		return Result{}, fmt.Errorf("%w: %s (use force to replace)", ErrTargetExists, result.Path)
	}
	stage, err := stageDirectory(root)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = root.RemoveAll(stage) }()
	stageRoot, err := root.OpenRoot(stage)
	if err != nil {
		return Result{}, err
	}
	writeErr := p.write(stageRoot)
	if metadata != nil && writeErr == nil {
		metadata.Name, metadata.Hash = p.name, p.hash
		metadata.Target, metadata.Mode = result.Path, "install"
		data, marshalErr := json.MarshalIndent(metadata, "", "  ")
		if marshalErr != nil {
			writeErr = marshalErr
		} else {
			writeErr = writeFile(stageRoot, MetadataFilename, strings.NewReader(string(data)+"\n"), 0o644)
		}
	}
	if writeErr == nil {
		writeErr = stageRoot.Chmod(".", 0o755)
	}
	closeErr := stageRoot.Close()
	if writeErr != nil || closeErr != nil {
		return Result{}, errors.Join(writeErr, closeErr)
	}
	overwritten, err := replaceDirectory(root, stage, p.name, force, root.Rename)
	if err != nil {
		return Result{}, err
	}
	result.Overwritten = overwritten
	if metadata != nil {
		result.Status = StatusInstalled
	}
	return result, nil
}

func (p *Package) write(root *os.Root) error {
	for _, e := range p.entries {
		if e.mode.IsDir() {
			if err := root.MkdirAll(filepath.FromSlash(e.name), 0o755); err != nil {
				return err
			}
			if err := root.Chmod(filepath.FromSlash(e.name), 0o755); err != nil {
				return err
			}
			continue
		}
		if err := writeFile(
			root,
			filepath.FromSlash(e.name),
			io.NewSectionReader(p.snapshot, e.offset, e.size),
			e.mode,
		); err != nil {
			return err
		}
	}
	return nil
}

func writeFile(root *os.Root, name string, reader io.Reader, mode os.FileMode) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, reader)
	if err == nil {
		err = f.Chmod(mode.Perm())
	}
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// rename is a narrow fault-injection seam for testing publication/rollback with
// real directories, without global state or a fake filesystem.
func replaceDirectory(
	root *os.Root,
	stage, target string,
	force bool,
	rename func(string, string) error,
) (bool, error) {
	exists, err := targetInfo(root, target, true)
	if err != nil {
		return false, err
	}
	if exists && !force {
		return false, fmt.Errorf("%w: %s", ErrTargetExists, target)
	}
	if !exists {
		return false, rename(stage, target)
	}
	backup, err := stageDirectory(root)
	if err != nil {
		return false, err
	}
	// Keep the backup's parent reserved while moving the old target into it.
	old := filepath.Join(backup, "previous")
	if err := rename(target, old); err != nil {
		_ = root.RemoveAll(backup)
		return false, err
	}
	if err := rename(stage, target); err != nil {
		rollbackErr := rename(old, target)
		if rollbackErr != nil {
			return false, errors.Join(
				err,
				fmt.Errorf(
					"restore previous directory from %s: %w",
					filepath.Join(root.Name(), old),
					rollbackErr,
				),
			)
		}
		_ = root.RemoveAll(backup)
		return false, err
	}
	if err := root.RemoveAll(backup); err != nil {
		return true, fmt.Errorf(
			"package published, remove previous directory %s: %w",
			filepath.Join(root.Name(), backup),
			err,
		)
	}
	return true, nil
}

func readMetadata(root *os.Root, name string) (Metadata, error) {
	info, err := root.Lstat(MetadataFilename)
	if err != nil {
		return Metadata{}, err
	}
	if info.Size() > 64<<10 {
		return Metadata{}, invalid("tracking metadata exceeds 64 KiB")
	}
	f, err := openChildRegular(root, MetadataFilename, info)
	if err != nil {
		return Metadata{}, err
	}
	defer func() { _ = f.Close() }()
	var metadata Metadata
	dec := json.NewDecoder(io.LimitReader(f, (64<<10)+1))
	if err := dec.Decode(&metadata); err != nil {
		return Metadata{}, invalid("invalid tracking metadata: %v", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return Metadata{}, invalid("trailing tracking metadata")
	}
	_, hashErr := hex.DecodeString(metadata.Hash)
	if hashErr != nil || metadata.Name != name || strings.TrimSpace(metadata.Source) == "" ||
		len(metadata.Hash) != 64 ||
		metadata.Mode != "install" ||
		!filepath.IsAbs(metadata.Target) {
		return Metadata{}, invalid("invalid tracking metadata fields")
	}
	return metadata, nil
}

func (p *Package) unchanged(parent *os.Root, expected Metadata) bool {
	info, err := parent.Lstat(p.name)
	if err != nil {
		return false
	}
	root, err := openChildDirectory(parent, p.name, info)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	metadata, err := readMetadata(root, p.name)
	if err != nil || metadata.Source != expected.Source || metadata.Version != expected.Version ||
		metadata.Hash != p.hash {
		return false
	}
	installed, err := snapshotLocal(root, p.name, snapshotOptions{excludeMetadata: true})
	if err != nil {
		return false
	}
	defer func() { _ = installed.Close() }()
	return installed.hash == p.hash
}
