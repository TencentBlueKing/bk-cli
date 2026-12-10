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
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ExpandPath expands ~ and ~/ using os.UserHomeDir and returns an absolute
// path, using platform path separators. Other tilde forms are rejected;
// environment variables are not expanded.
func ExpandPath(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("%w: empty path", ErrUnsafePath)
	}
	if name == "~" || len(name) > 1 && name[0] == '~' && os.IsPathSeparator(name[1]) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		name = filepath.Join(
			home,
			strings.TrimLeftFunc(
				name[1:],
				func(r rune) bool { return r == '/' || r == rune(filepath.Separator) },
			),
		)
	} else if strings.HasPrefix(name, "~") {
		return "", fmt.Errorf("%w: unsupported tilde expansion %q", ErrUnsafePath, name)
	}
	return filepath.Abs(name)
}

func unsafe(name string) error {
	return fmt.Errorf("%w: path changed or symlink component %q", ErrUnsafePath, name)
}

// resolveDirectory trusts existing user directory ancestors after resolving
// symlinks. Missing components remain below that anchor and writers create them
// through checked Roots. Package entries and final file/package targets never
// use this normalization.
func resolveDirectory(absolute string) (string, error) {
	ancestor := absolute
	var missing []string
	for {
		info, err := os.Lstat(ancestor)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			parent := filepath.Dir(ancestor)
			if parent == ancestor {
				return "", err
			}
			missing = append(missing, filepath.Base(ancestor))
			ancestor = parent
			continue
		}
		if err != nil {
			return "", err
		}
		resolved, err := filepath.EvalSymlinks(ancestor)
		if err != nil {
			if info.Mode()&fs.ModeSymlink != 0 && errors.Is(err, fs.ErrNotExist) {
				return "", fmt.Errorf("%w: broken directory symlink %q", ErrUnsafePath, ancestor)
			}
			return "", err
		}
		info, err = os.Stat(resolved)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("%w: non-directory component %q", ErrUnsafePath, ancestor)
		}
		for i := len(missing) - 1; i >= 0; i-- {
			resolved = filepath.Join(resolved, missing[i])
		}
		return resolved, nil
	}
}

// CheckDirectory performs read-only preflight of a destination parent, allowing
// missing directories and existing directory symlinks. It cannot guarantee
// future write permissions, free space, or unchanged filesystem state.
func CheckDirectory(name string) error {
	absolute, err := ExpandPath(name)
	if err != nil {
		return err
	}
	_, err = resolveDirectory(absolute)
	return err
}

// openDirectory resolves existing user ancestors, then walks with anchored Roots.
// Each opened root is checked against its original Lstat identity.
func openDirectory(absolute string, create bool) (*os.Root, error) {
	absolute, err := resolveDirectory(absolute)
	if err != nil {
		return nil, err
	}
	volume := filepath.VolumeName(absolute)
	root, err := os.OpenRoot(volume + string(filepath.Separator))
	if err != nil {
		return nil, err
	}
	remainder := strings.TrimPrefix(strings.TrimPrefix(absolute, volume), string(filepath.Separator))
	if remainder == "" {
		return root, nil
	}
	for component := range strings.SplitSeq(remainder, string(filepath.Separator)) {
		info, err := root.Lstat(component)
		if errors.Is(err, fs.ErrNotExist) && create {
			err = root.Mkdir(component, 0o755)
			if err == nil {
				err = root.Chmod(component, 0o755)
			}
			if err != nil && !errors.Is(err, fs.ErrExist) {
				_ = root.Close()
				return nil, err
			}
			info, err = root.Lstat(component)
		}
		if err != nil {
			_ = root.Close()
			return nil, err
		}
		child, err := openChildDirectory(root, component, info)
		_ = root.Close()
		if err != nil {
			return nil, err
		}
		root = child
	}
	return root, nil
}

func openChildDirectory(root *os.Root, name string, before fs.FileInfo) (*os.Root, error) {
	if before.Mode()&fs.ModeSymlink != 0 {
		return nil, unsafe(name)
	}
	if !before.IsDir() {
		return nil, fmt.Errorf("%w: non-directory component %q", ErrUnsafePath, name)
	}
	sub, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := sub.Stat(".")
	after, checkErr := root.Lstat(name)
	if err != nil || checkErr != nil || !os.SameFile(before, opened) || !os.SameFile(before, after) ||
		!after.IsDir() {
		_ = sub.Close()
		return nil, unsafe(name)
	}
	return sub, nil
}

func openChildRegular(root *os.Root, name string, before fs.FileInfo) (*os.File, error) {
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: non-regular file %q", ErrUnsafePath, name)
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	after, checkErr := root.Lstat(name)
	if err != nil || checkErr != nil || !opened.Mode().IsRegular() || !after.Mode().IsRegular() ||
		!os.SameFile(before, opened) ||
		!os.SameFile(before, after) {
		_ = file.Close()
		return nil, unsafe(name)
	}
	return file, nil
}

func openRegular(filename string) (*os.File, error) {
	absolute, err := ExpandPath(filename)
	if err != nil {
		return nil, err
	}
	root, err := openDirectory(filepath.Dir(absolute), false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	name := filepath.Base(absolute)
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	return openChildRegular(root, name, before)
}

// CheckTarget performs a read-only preflight for a zip file target. Directories,
// special files, and symlinks are rejected even with force. Missing ancestors
// are permitted. Writers repeat this check after anchoring the parent directory.
func CheckTarget(filename string, force bool) error {
	absolute, err := ExpandPath(filename)
	if err != nil {
		return err
	}
	if absolute == filepath.Dir(absolute) {
		return fmt.Errorf("%w: target is a directory", ErrUnsafePath)
	}
	parent, err := resolveDirectory(filepath.Dir(absolute))
	if err != nil {
		return err
	}
	info, err := os.Lstat(filepath.Join(parent, filepath.Base(absolute)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return unsafe(absolute)
	}
	if info.IsDir() {
		return fmt.Errorf("%w: target is a directory: %s", ErrUnsafePath, absolute)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: target is not a regular file: %s", ErrUnsafePath, absolute)
	}
	if !force {
		return fmt.Errorf("%w: %s (use force to replace)", ErrTargetExists, absolute)
	}
	return nil
}

func targetInfo(root *os.Root, name string, directory bool) (bool, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return true, unsafe(name)
	}
	if directory && !info.IsDir() {
		return true, fmt.Errorf("%w: directory target is not a directory: %s", ErrUnsafePath, name)
	}
	if !directory && !info.Mode().IsRegular() {
		return true, fmt.Errorf("%w: file target is not a regular file: %s", ErrUnsafePath, name)
	}
	return true, nil
}

func temporaryName() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return ".bk-cli-stage-" + hex.EncodeToString(random[:]), nil
}

func stageDirectory(root *os.Root) (string, error) {
	for range 10 {
		name, err := temporaryName()
		if err != nil {
			return "", err
		}
		err = root.Mkdir(name, 0o700)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return name, nil
	}
	return "", errors.New("could not allocate staging directory")
}

// SaveZip copies a bounded regular source file into a sibling staging file and
// atomically publishes it. It does not validate zip structure: call OpenZip first
// when the source is untrusted. Existing directory ancestors may follow symlinks; final files cannot.
func SaveZip(source, destination string, force bool) (overwritten bool, err error) {
	if err = CheckTarget(destination, force); err != nil {
		return false, err
	}
	input, err := openRegular(source)
	if err != nil {
		return false, err
	}
	defer func() { _ = input.Close() }()
	info, err := input.Stat()
	if err != nil {
		return false, err
	}
	if info.Size() > MaxDownloadSize {
		return false, invalid("download exceeds %d bytes", MaxDownloadSize)
	}
	absolute, err := ExpandPath(destination)
	if err != nil {
		return false, err
	}
	root, err := openDirectory(filepath.Dir(absolute), true)
	if err != nil {
		return false, err
	}
	defer func() { _ = root.Close() }()
	name := filepath.Base(absolute)
	exists, err := targetInfo(root, name, false)
	if err != nil {
		return false, err
	}
	if exists && !force {
		return false, fmt.Errorf("%w: %s", ErrTargetExists, absolute)
	}
	stage, err := temporaryName()
	if err != nil {
		return false, err
	}
	output, err := root.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err
	}
	defer func() { _ = root.Remove(stage) }()
	n, copyErr := io.Copy(output, io.LimitReader(input, MaxDownloadSize+1))
	if n > MaxDownloadSize {
		copyErr = invalid("download exceeds %d bytes", MaxDownloadSize)
	}
	if copyErr == nil {
		copyErr = output.Chmod(0o644)
	}
	if copyErr == nil {
		copyErr = output.Sync()
	}
	closeErr := output.Close()
	if copyErr != nil || closeErr != nil {
		return false, errors.Join(copyErr, closeErr)
	}
	exists, err = targetInfo(root, name, false)
	if err != nil {
		return false, err
	}
	if exists && !force {
		return false, fmt.Errorf("%w: %s", ErrTargetExists, absolute)
	}
	if err = root.Rename(stage, name); err != nil {
		return false, err
	}
	return exists, nil
}
