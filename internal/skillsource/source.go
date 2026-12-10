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

// Package skillsource resolves marketplace, local, and GitHub skill sources.
// It does not install skills or execute content from a source.
package skillsource

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

const (
	KindHub    = "skillhub"
	KindLocal  = "local"
	KindZIP    = "zip"
	KindGitHub = "github"
)

var (
	hubIDPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	ownerPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)
	repoPattern   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	commitPattern = regexp.MustCompile(`^[a-fA-F0-9]{40}$`)
)

// Source is a parsed source. Location is a canonical GitHub clone URL, an
// absolute local path, or a hub ID. StableID excludes credentials and revisions.
// A tree URL without --ref is resolved only by FetchGitHub, not by Parse.
type Source struct {
	Kind     string
	Location string
	Ref      string
	Subdir   string
	StableID string

	treeSuffix string
}

// Parse validates supported source syntax without reading source files or
// making network requests. Local existence and safety checks belong to
// Discover/the shared archive installer. Ref applies only to GitHub sources.
func Parse(input, ref string) (Source, error) {
	if input == "" || input != strings.TrimSpace(input) || strings.ContainsAny(input, "\x00\r\n") {
		return Source{}, fmt.Errorf("source is empty or contains whitespace/control characters")
	}
	if err := validateRef(ref); err != nil {
		return Source{}, err
	}
	if filepath.IsAbs(input) || strings.HasPrefix(input, "./") ||
		strings.HasPrefix(input, "../") || strings.HasPrefix(input, "~/") ||
		strings.HasPrefix(input, "."+string(filepath.Separator)) ||
		strings.HasPrefix(input, ".."+string(filepath.Separator)) ||
		strings.HasPrefix(input, "~"+string(filepath.Separator)) || input == "~" {
		if ref != "" {
			return Source{}, fmt.Errorf("--ref is supported only for GitHub sources")
		}
		return parseLocal(input)
	}
	if strings.HasPrefix(input, "skillhub:") || !strings.ContainsAny(input, "/:\\") {
		id := strings.TrimPrefix(input, "skillhub:")
		if !hubIDPattern.MatchString(id) || strings.Contains(id, "..") || strings.HasSuffix(id, ".") {
			return Source{}, fmt.Errorf("invalid SkillHub ID")
		}
		if ref != "" {
			return Source{}, fmt.Errorf(
				"--ref is supported only for GitHub sources; use --version for SkillHub",
			)
		}
		return Source{Kind: KindHub, Location: id, StableID: "skillhub:" + id}, nil
	}
	return parseGitHub(input, ref)
}

func parseLocal(input string) (Source, error) {
	if input == "~" || len(input) > 1 && input[0] == '~' && os.IsPathSeparator(input[1]) {
		home, err := os.UserHomeDir()
		if err != nil {
			return Source{}, fmt.Errorf("resolve home directory: %w", err)
		}
		input = filepath.Join(
			home,
			strings.TrimLeftFunc(
				input[1:],
				func(r rune) bool { return r == '/' || r == rune(filepath.Separator) },
			),
		)
	}
	location, err := filepath.Abs(input)
	if err != nil {
		return Source{}, fmt.Errorf("resolve local source: %w", err)
	}
	kind := KindLocal
	if strings.EqualFold(filepath.Ext(location), ".zip") {
		kind = KindZIP
	}
	return Source{Kind: kind, Location: location, StableID: "local:" + location}, nil
}

func parseGitHub(input, ref string) (Source, error) {
	var parts []string
	if strings.Contains(input, ":") {
		u, err := url.Parse(input)
		if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil ||
			u.RawQuery != "" || u.ForceQuery || strings.Contains(input, "#") || u.Opaque != "" ||
			strings.ContainsAny(u.EscapedPath(), "%\\") {
			return Source{}, fmt.Errorf(
				"source must be an HTTPS github.com URL without authentication, query, or fragment",
			)
		}
		parts = strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	} else {
		parts = strings.Split(input, "/")
		if len(parts) != 2 {
			return Source{}, fmt.Errorf(
				"GitHub shorthand must be owner/repo; use an explicit ./ path for local sources",
			)
		}
	}
	if len(parts) < 2 {
		return Source{}, fmt.Errorf("GitHub source requires owner/repo")
	}
	owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
	if !ownerPattern.MatchString(owner) || len(owner) > 39 || strings.HasSuffix(owner, "-") ||
		!repoPattern.MatchString(repo) || repo == "." || repo == ".." || len(repo) > 100 {
		return Source{}, fmt.Errorf("invalid GitHub owner or repository name")
	}
	source := Source{
		Kind: KindGitHub, Location: "https://github.com/" + owner + "/" + repo + ".git",
		Ref: ref, StableID: "github:" + strings.ToLower(owner+"/"+repo),
	}
	if len(parts) == 2 {
		return source, nil
	}
	if len(parts) < 4 || parts[2] != "tree" {
		return Source{}, fmt.Errorf("GitHub URL must name a repository or /tree/<ref>/<path>")
	}
	suffix := strings.Join(parts[3:], "/")
	if err := validateRef(suffix); err != nil {
		return Source{}, fmt.Errorf("invalid GitHub tree path: %w", err)
	}
	source.treeSuffix = suffix
	if ref != "" {
		subdir, ok := trimRefPrefix(suffix, ref)
		if !ok {
			return Source{}, fmt.Errorf("--ref must match a complete prefix of the GitHub tree URL")
		}
		source.Subdir = subdir
	}
	return source, nil
}

func validateRef(ref string) error {
	if ref == "" {
		return nil
	}
	if ref == "@" || strings.HasPrefix(ref, "-") || strings.HasSuffix(ref, ".") ||
		strings.Contains(ref, "..") || strings.Contains(ref, "@{") || strings.ContainsAny(ref, " ~^:?*[\\") {
		return fmt.Errorf("invalid Git ref; use a branch, tag, or full commit SHA with --ref")
	}
	for _, r := range ref {
		if unicode.IsControl(r) || unicode.IsSpace(r) || strings.ContainsRune(";$`\"'<>|&(){}", r) {
			return fmt.Errorf("invalid Git ref; shell syntax and control characters are forbidden")
		}
	}
	for part := range strings.SplitSeq(ref, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return fmt.Errorf("invalid Git ref component")
		}
	}
	return nil
}

func trimRefPrefix(suffix, ref string) (string, bool) {
	if suffix == ref {
		return "", true
	}
	if subdir, ok := strings.CutPrefix(suffix, ref+"/"); ok {
		return subdir, true
	}
	return "", false
}

// rejectSymlinkPath checks ancestors as well as the selected path. Cleaning a
// path first would hide traversal through a symlink, so callers pass canonical
// absolute paths and source/discovery never follow directory entries.
func rejectSymlinkPath(location string) error {
	for current := location; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return fmt.Errorf("read source path: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink source paths are not allowed: %s", current)
		}
		if parent := filepath.Dir(current); parent == current {
			return nil
		}
	}
}
