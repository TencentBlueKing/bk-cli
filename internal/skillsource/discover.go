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

package skillsource

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	maxWalkEntries = 20000
	maxWalkDepth   = 32
	maxSkillBytes  = 1024 * 1024
)

var ErrSelectionRequired = errors.New("skill selection required")

var skillNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// Candidate describes one complete skill directory. Name comes from SKILL.md
// frontmatter, falling back to the directory basename if name is absent.
type Candidate struct {
	Name      string
	Directory string
}

// Discover resolves the user source directory, then recursively finds SKILL.md
// without following package symlinks. An empty
// selection returns all candidates so the caller can report non-interactive
// choices. Selection first matches frontmatter name, then a relative directory;
// a ./ prefix selects a directory explicitly, and . selects the root.
// File count, depth, and metadata size are bounded; .git directories are skipped.
// Links, special files, and invalid metadata are ignored; the caller must
// independently validate the contents of a selected package.
func Discover(root, selected string) ([]Candidate, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve discovery root: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("resolve discovery root: %w", err)
	}
	info, err := os.Lstat(root)
	if err != nil {
		return nil, fmt.Errorf("read discovery root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("skill discovery root must be a directory")
	}
	selector := strings.TrimPrefix(selected, "./")
	if selected != "" && (!fs.ValidPath(selector) || strings.ContainsAny(selected, "\\\x00\r\n")) {
		return nil, fmt.Errorf("--skill must be a name or relative directory inside the source")
	}
	var candidates []Candidate
	entries := 0
	err = filepath.WalkDir(root, func(location string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Name() == ".git" && entry.IsDir() {
			return filepath.SkipDir
		}
		entries++
		if entries > maxWalkEntries {
			return fmt.Errorf("skill discovery exceeds %d entries", maxWalkEntries)
		}
		relative, err := filepath.Rel(root, location)
		if err != nil {
			return err
		}
		if strings.Count(filepath.ToSlash(relative), "/") >= maxWalkDepth {
			return fmt.Errorf("skill discovery exceeds depth %d", maxWalkDepth)
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeType != 0 {
			return nil
		}
		if entry.Name() != "SKILL.md" {
			return nil
		}
		name, err := readSkillName(location)
		if err != nil {
			return nil //nolint:nilerr // Invalid candidates must not prevent selecting another valid Skill.
		}
		candidates = append(candidates, Candidate{Name: name, Directory: filepath.Dir(location)})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("discover skills: %w", err)
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("source contains no SKILL.md files")
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Name == candidates[j].Name {
			return candidates[i].Directory < candidates[j].Directory
		}
		return candidates[i].Name < candidates[j].Name
	})
	if selected == "" {
		return candidates, nil
	}
	return selectCandidate(root, selected, candidates)
}

func selectCandidate(root, selected string, candidates []Candidate) ([]Candidate, error) {
	var matches []Candidate
	explicitDirectory := selected == "." || strings.HasPrefix(selected, "./")
	if !explicitDirectory {
		for _, candidate := range candidates {
			if candidate.Name == selected {
				matches = append(matches, candidate)
			}
		}
	}
	if len(matches) == 0 {
		for _, candidate := range candidates {
			relative, err := filepath.Rel(root, candidate.Directory)
			if err != nil {
				return nil, err
			}
			if filepath.ToSlash(relative) == strings.TrimPrefix(selected, "./") {
				matches = append(matches, candidate)
			}
		}
	}
	if len(matches) != 1 {
		choices, err := CandidateChoices(root, candidates)
		if err != nil {
			return nil, err
		}
		if len(matches) > 1 {
			return nil, fmt.Errorf(
				"%w: --skill %q matches %d skills; choose one of: %s",
				ErrSelectionRequired,
				selected,
				len(matches),
				strings.Join(choices, ", "),
			)
		}
		return nil, fmt.Errorf(
			"--skill %q matches %d skills; choose one of: %s",
			selected,
			len(matches),
			strings.Join(choices, ", "),
		)
	}
	return matches, nil
}

// CandidateChoices provides copyable selectors, including for duplicate names.
func CandidateChoices(root string, candidates []Candidate) ([]string, error) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	choices := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		relative, err := filepath.Rel(root, candidate.Directory)
		if err != nil {
			return nil, err
		}
		selector := filepath.ToSlash(relative)
		if selector != "." {
			selector = "./" + selector
		}
		choices = append(choices, fmt.Sprintf("%s (--skill %s)", candidate.Name, selector))
	}
	return choices, nil
}

func readSkillName(location string) (string, error) {
	file, err := os.Open(location)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxSkillBytes+1))
	if err != nil {
		return "", err
	}
	if len(content) > maxSkillBytes {
		return "", fmt.Errorf("SKILL.md exceeds %d bytes", maxSkillBytes)
	}
	content = bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
	content = bytes.TrimPrefix(content, []byte{0xef, 0xbb, 0xbf})
	name := filepath.Base(filepath.Dir(location))
	if bytes.HasPrefix(content, []byte("---\n")) {
		lines := bytes.Split(content[4:], []byte("\n"))
		end := -1
		for i, line := range lines {
			if bytes.Equal(line, []byte("---")) || bytes.Equal(line, []byte("...")) {
				end = i
				break
			}
		}
		if end == -1 {
			return "", fmt.Errorf("unterminated SKILL.md frontmatter")
		}
		var frontmatter struct {
			Name string `yaml:"name"`
		}
		if err := yaml.Unmarshal(bytes.Join(lines[:end], []byte("\n")), &frontmatter); err != nil {
			return "", fmt.Errorf("invalid SKILL.md frontmatter: %w", err)
		}
		if frontmatter.Name != "" {
			name = frontmatter.Name
		}
	}
	if !skillNamePattern.MatchString(name) || strings.Contains(name, "..") || strings.HasSuffix(name, ".") {
		return "", fmt.Errorf("unsafe skill name %q", name)
	}
	return name, nil
}
