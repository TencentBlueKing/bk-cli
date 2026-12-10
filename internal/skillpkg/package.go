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

// Package skillpkg validates and snapshots skill packages before installing them.
// It never executes package content and does not depend on command/output packages.
package skillpkg

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"unicode"

	"go.yaml.in/yaml/v3"
)

const (
	MaxDownloadSize int64 = 32 << 20
	MaxExpandedSize int64 = 128 << 20
	MaxFiles              = 4096
	// MetadataFilename is reserved at every depth in incoming packages.
	MetadataFilename = ".bk-cli-install.json"
	StatusInstalled  = "installed"
	StatusUnchanged  = "unchanged"
)

var (
	ErrInvalidPackage = errors.New("invalid skill package")
	ErrTargetExists   = errors.New("target exists")
	ErrUnsafePath     = errors.New("unsafe filesystem path")
)

// Package owns an immutable disk snapshot. Call Close to release it.
// Name, Files, and Hash describe the snapshot; changing them does not change it.
// Methods may be called concurrently, but callers must serialize writes to the
// same target directory across packages and processes.
type Package struct {
	Name     string
	Files    int
	Hash     string
	mu       sync.Mutex
	snapshot *os.File
	entries  []entry
	name     string
	hash     string
	files    int
}

// Result describes a completed operation. Extract leaves Status empty; Install
// returns installed or unchanged. Files counts regular files, excluding metadata.
type Result struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Hash        string `json:"hash"`
	Files       int    `json:"files"`
	Overwritten bool   `json:"overwritten"`
	Status      string `json:"status,omitempty"`
}

type entry struct {
	name   string
	mode   fs.FileMode
	offset int64
	size   int64
}

type builder struct {
	p        *Package
	paths    map[string]entry
	folded   map[string]string
	explicit map[string]bool
	size     int64
	count    int
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidPackage, fmt.Sprintf(format, args...))
}

// OpenZip validates every archive entry and reads every file (including CRC
// checks) before returning. The archive must have exactly one top directory,
// whose SKILL.md frontmatter names that directory and has a description.
func OpenZip(filename string) (*Package, error) {
	f, err := openRegular(filename)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxDownloadSize {
		return nil, invalid("archive exceeds %d bytes", MaxDownloadSize)
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return nil, invalid("read zip: %v", err)
	}
	if len(z.File) == 0 || len(z.File) > MaxFiles {
		return nil, invalid("archive entry count must be between 1 and %d", MaxFiles)
	}
	b, err := newBuilder()
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = b.p.Close()
		}
	}()
	var expanded, compressed uint64
	for _, file := range z.File {
		mode := file.Mode()
		name, err := safePackagePath(file.Name, mode.IsDir())
		if err != nil {
			return nil, err
		}
		parts := strings.SplitN(name, "/", 2)
		if b.p.name == "" {
			b.p.name = parts[0]
		}
		if b.p.name != parts[0] {
			return nil, invalid("multiple top directories")
		}
		if mode.Type() != 0 && mode.Type() != fs.ModeDir {
			return nil, invalid("special file %q", file.Name)
		}
		if file.UncompressedSize64 > uint64(MaxExpandedSize)-expanded {
			return nil, invalid("expanded archive exceeds %d bytes", MaxExpandedSize)
		}
		if file.CompressedSize64 > uint64(MaxDownloadSize)-compressed {
			return nil, invalid("compressed archive exceeds %d bytes", MaxDownloadSize)
		}
		expanded += file.UncompressedSize64
		compressed += file.CompressedSize64
		if len(parts) == 1 {
			if !mode.IsDir() {
				return nil, invalid("top entry must be a directory")
			}
			if b.explicit[""] {
				return nil, invalid("duplicate top directory")
			}
			b.explicit[""] = true
			if file.UncompressedSize64 != 0 {
				return nil, invalid("directory contains data")
			}
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return nil, invalid("open %q: %v", file.Name, err)
		}
		addErr := b.add(parts[1], mode, reader)
		closeErr := reader.Close()
		if addErr != nil {
			return nil, addErr
		}
		if closeErr != nil {
			return nil, invalid("close %q: %v", file.Name, closeErr)
		}
	}
	p, err := b.finish()
	if err != nil {
		return nil, err
	}
	ok = true
	return p, nil
}

// OpenLocal snapshots the entire directory, including references, scripts,
// assets and empty directories. Name comes from SKILL.md, independent of the
// source basename. Existing user directory ancestors may be symlinks; package
// entries and special files are rejected.
// Git metadata directories and worktree .git files are excluded at every level.
// A root tracking record is excluded only after its fields are validated. Modified
// contents are snapshotted with a new hash. Its source/version are not propagated
// into a subsequent Install.
func OpenLocal(dir string) (*Package, error) {
	absolute, err := ExpandPath(dir)
	if err != nil {
		return nil, err
	}
	root, err := openDirectory(absolute, false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	_, metadataErr := root.Lstat(MetadataFilename)
	tracked := metadataErr == nil
	if metadataErr != nil && !errors.Is(metadataErr, fs.ErrNotExist) {
		return nil, metadataErr
	}
	p, err := snapshotLocal(root, "", snapshotOptions{excludeMetadata: tracked, excludeGit: true})
	if err != nil {
		return nil, err
	}
	if tracked {
		_, metadataErr := readMetadata(root, p.name)
		if metadataErr != nil {
			_ = p.Close()
			return nil, invalid("invalid tracking metadata in local source: %v", metadataErr)
		}
	}
	return p, nil
}

type snapshotOptions struct {
	excludeMetadata bool
	excludeGit      bool
}

func snapshotLocal(root *os.Root, name string, options snapshotOptions) (*Package, error) {
	b, err := newBuilder()
	if err != nil {
		return nil, err
	}
	b.p.name = name
	ok := false
	defer func() {
		if !ok {
			_ = b.p.Close()
		}
	}()
	var walk func(*os.Root, string) error
	walk = func(dir *os.Root, prefix string) error {
		f, err := dir.Open(".")
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		for {
			children, readErr := f.ReadDir(64)
			for _, child := range children {
				relative := path.Join(prefix, child.Name())
				info, err := dir.Lstat(child.Name())
				if err != nil {
					return err
				}
				if options.excludeGit && child.Name() == ".git" &&
					(info.IsDir() || info.Mode().IsRegular()) {
					continue
				}
				if options.excludeMetadata && relative == MetadataFilename {
					if !info.Mode().IsRegular() {
						return invalid("tracking metadata is not a regular file")
					}
					continue
				}
				if _, err := safePackagePath(relative, info.IsDir()); err != nil {
					return err
				}
				if info.IsDir() {
					if err := b.add(relative, info.Mode(), nil); err != nil {
						return err
					}
					sub, err := openChildDirectory(dir, child.Name(), info)
					if err != nil {
						return err
					}
					err = walk(sub, relative)
					closeErr := sub.Close()
					if err != nil {
						return err
					}
					if closeErr != nil {
						return closeErr
					}
				} else {
					if !info.Mode().IsRegular() {
						return invalid("special file %q", relative)
					}
					if info.Size() > MaxExpandedSize-b.size {
						return invalid("local package exceeds %d bytes", MaxExpandedSize)
					}
					file, err := openChildRegular(dir, child.Name(), info)
					if err != nil {
						return err
					}
					err = b.add(relative, info.Mode(), file)
					closeErr := file.Close()
					if err != nil {
						return err
					}
					if closeErr != nil {
						return closeErr
					}
				}
			}
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			if readErr != nil {
				return readErr
			}
		}
	}
	if err := walk(root, ""); err != nil {
		return nil, err
	}
	p, err := b.finish()
	if err != nil {
		return nil, err
	}
	ok = true
	return p, nil
}

func newBuilder() (*builder, error) {
	f, err := os.CreateTemp("", "bk-cli-skill-snapshot-*")
	if err != nil {
		return nil, err
	}
	return &builder{
		p:        &Package{snapshot: f},
		paths:    make(map[string]entry),
		folded:   make(map[string]string),
		explicit: make(map[string]bool),
	}, nil
}

func (b *builder) add(name string, mode fs.FileMode, reader io.Reader) error {
	b.count++
	if b.count > MaxFiles {
		return invalid("package exceeds %d entries", MaxFiles)
	}
	if b.explicit[name] {
		return invalid("duplicate path %q", name)
	}
	b.explicit[name] = true
	if _, err := safePackagePath(name, mode.IsDir()); err != nil {
		return err
	}
	if mode.Type() != 0 && mode.Type() != fs.ModeDir {
		return invalid("special file %q", name)
	}
	parts := strings.Split(name, "/")
	for i := 1; i <= len(parts); i++ {
		current := strings.Join(parts[:i], "/")
		dir := i < len(parts) || mode.IsDir()
		folded := strings.ToLower(current)
		if previous, exists := b.folded[folded]; exists && previous != current {
			return invalid("case-conflicting paths %q and %q", previous, current)
		}
		b.folded[folded] = current
		old, exists := b.paths[current]
		if exists && old.mode.IsDir() != dir {
			return invalid("file/directory conflict at %q", current)
		}
		if !exists {
			if len(b.paths) >= MaxFiles {
				return invalid("package exceeds %d paths", MaxFiles)
			}
			e := entry{name: current, mode: 0o644 | (mode.Perm() & 0o111)}
			if dir {
				e.mode = fs.ModeDir | 0o755
			}
			b.paths[current] = e
		}
	}
	if mode.IsDir() {
		if reader != nil {
			n, err := io.Copy(io.Discard, io.LimitReader(reader, 1))
			if err != nil || n != 0 {
				return invalid("directory %q contains data or is corrupt", name)
			}
		}
		return nil
	}
	e := b.paths[name]
	e.offset = b.size
	n, err := io.Copy(b.p.snapshot, io.LimitReader(reader, MaxExpandedSize-b.size+1))
	if err != nil {
		return invalid("read %q: %v", name, err)
	}
	if n > MaxExpandedSize-b.size {
		return invalid("package exceeds %d expanded bytes", MaxExpandedSize)
	}
	e.size = n
	b.size += n
	b.paths[name] = e
	b.p.files++
	return nil
}

func (b *builder) finish() (*Package, error) {
	skill, exists := b.paths["SKILL.md"]
	if !exists || skill.mode.IsDir() {
		return nil, invalid("missing regular SKILL.md")
	}
	name, err := readFrontmatter(io.NewSectionReader(b.p.snapshot, skill.offset, skill.size))
	if err != nil {
		return nil, err
	}
	if b.p.name != "" && b.p.name != name {
		return nil, invalid("frontmatter name must equal directory %q", b.p.name)
	}
	b.p.name = name
	for _, e := range b.paths {
		b.p.entries = append(b.p.entries, e)
	}
	sort.Slice(b.p.entries, func(i, j int) bool { return b.p.entries[i].name < b.p.entries[j].name })
	h := sha256.New()
	for _, e := range b.p.entries {
		var header [20]byte
		binary.BigEndian.PutUint64(header[:8], uint64(len(e.name)))
		binary.BigEndian.PutUint32(header[8:12], uint32(e.mode))
		binary.BigEndian.PutUint64(header[12:], uint64(e.size))
		_, _ = h.Write(header[:])
		_, _ = io.WriteString(h, e.name)
		if _, err := io.Copy(h, io.NewSectionReader(b.p.snapshot, e.offset, e.size)); err != nil {
			return nil, err
		}
	}
	b.p.hash = hex.EncodeToString(h.Sum(nil))
	b.p.Name, b.p.Files, b.p.Hash = b.p.name, b.p.files, b.p.hash
	return b.p, nil
}

func safePackagePath(name string, directory bool) (string, error) {
	if directory {
		name = strings.TrimSuffix(name, "/")
	}
	if name == "" || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") {
		return "", invalid("unsafe path %q", name)
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, ":<>\"|?*") ||
			strings.TrimRight(part, " .") != part ||
			strings.ContainsFunc(part, unicode.IsControl) {
			return "", invalid("unsafe path %q", name)
		}
		base := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		numberedDevice := len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT"))
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" ||
			(numberedDevice && base[3] >= '0' && base[3] <= '9') {
			return "", invalid("Windows device path %q", name)
		}
		if strings.EqualFold(part, MetadataFilename) {
			return "", invalid("reserved tracking file %q", name)
		}
	}
	return name, nil
}

func readFrontmatter(reader io.Reader) (string, error) {
	// Only the frontmatter needs parsing; cap its scan independently of body size.
	data, err := io.ReadAll(io.LimitReader(reader, 1<<20))
	if err != nil {
		return "", invalid("read SKILL.md: %v", err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return "", invalid("SKILL.md requires YAML frontmatter")
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 && strings.HasSuffix(text[4:], "\n---") {
		end = len(text[4:]) - 4
	}
	if end < 0 {
		return "", invalid("missing frontmatter delimiter (maximum 1 MiB)")
	}
	var fields map[string]any
	if err := yaml.Unmarshal([]byte(text[4:4+end]), &fields); err != nil {
		return "", invalid("invalid frontmatter: %v", err)
	}
	frontName, ok := fields["name"].(string)
	if !ok || frontName == "" || strings.Contains(frontName, "/") {
		return "", invalid("frontmatter name must be a single safe path component")
	}
	if _, err := safePackagePath(frontName, false); err != nil {
		return "", err
	}
	description, ok := fields["description"].(string)
	if !ok || strings.TrimSpace(description) == "" {
		return "", invalid("frontmatter requires a non-empty string description")
	}
	return frontName, nil
}

// Close releases the snapshot and is idempotent.
func (p *Package) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.snapshot == nil {
		return nil
	}
	filename := p.snapshot.Name()
	err := p.snapshot.Close()
	p.snapshot = nil
	return errors.Join(err, os.Remove(filename))
}
