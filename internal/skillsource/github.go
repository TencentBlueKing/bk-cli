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
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const fetchTimeout = 2 * time.Minute

// gitRunner is the subprocess boundary used by offline tests. Production uses
// installed Git; arguments are never interpreted by a shell.
type gitRunner func(context.Context, string, bool, ...string) (string, error)

// Checkout owns a temporary GitHub checkout. Directory includes any selected
// tree subdirectory, Commit is immutable, and Source is stable provenance.
type Checkout struct {
	Directory string
	Commit    string
	Source    string

	root string
}

// Cleanup removes the temporary checkout. It is safe to call repeatedly.
func (c Checkout) Cleanup() error {
	if c.root == "" {
		return nil
	}
	return os.RemoveAll(c.root)
}

// FetchGitHub fetches a source through installed Git and its authentication.
// Caller must invoke Checkout.Cleanup after consuming the complete directory.
func FetchGitHub(ctx context.Context, source Source) (Checkout, error) {
	return fetchGitHub(ctx, source, runGit)
}

func fetchGitHub(ctx context.Context, source Source, run gitRunner) (Checkout, error) {
	source, err := validateGitHubSource(source)
	if err != nil {
		return Checkout{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	// System temporary paths may have trusted symlink ancestors (e.g. on
	// Darwin). Keep checkout/subdirectory validation on the resolved path.
	temporary, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return Checkout{}, fmt.Errorf("resolve temporary checkout parent: %w", err)
	}
	root, err := os.MkdirTemp(temporary, "bk-cli-skills-*")
	if err != nil {
		return Checkout{}, fmt.Errorf("create temporary checkout: %w", err)
	}
	checkout := Checkout{root: root}
	succeeded := false
	defer func() {
		if !succeeded {
			_ = checkout.Cleanup()
		}
	}()
	refs, err := run(ctx, root, false, "ls-remote", "--symref", "--", source.Location,
		"HEAD", "refs/heads/*", "refs/tags/*")
	if err != nil {
		return Checkout{}, fmt.Errorf("enumerate GitHub refs: %w", err)
	}
	resolved, commit, err := resolveGitHubRef(source, refs)
	if err != nil {
		return Checkout{}, err
	}
	repo := filepath.Join(root, "repository")
	if _, err := run(ctx, root, true, "init", "--quiet", "--template=", "--", repo); err != nil {
		return Checkout{}, fmt.Errorf("initialize GitHub checkout: %w", err)
	}
	if _, err := run(ctx, repo, false, "fetch", "--quiet", "--depth=1", "--no-tags",
		"--no-recurse-submodules", "--", resolved.Location, commit); err != nil {
		return Checkout{}, fmt.Errorf("fetch GitHub commit: %w", err)
	}
	actual, err := run(ctx, repo, true, "rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return Checkout{}, fmt.Errorf("verify GitHub commit: %w", err)
	}
	actual = strings.TrimSpace(actual)
	if !commitPattern.MatchString(actual) || !strings.EqualFold(actual, commit) {
		return Checkout{}, fmt.Errorf("fetched GitHub commit does not match the resolved immutable commit")
	}
	if _, err := run(ctx, repo, true, "checkout", "--quiet", "--force", "--detach", actual, "--"); err != nil {
		return Checkout{}, fmt.Errorf("checkout GitHub commit: %w", err)
	}
	directory := filepath.Join(repo, filepath.FromSlash(resolved.Subdir))
	if err := rejectSymlinkPath(directory); err != nil {
		return Checkout{}, fmt.Errorf("validate GitHub subdirectory: %w", err)
	}
	info, err := os.Stat(directory)
	if err != nil || !info.IsDir() {
		return Checkout{}, fmt.Errorf("GitHub tree path must be an existing directory")
	}
	checkout.Directory, checkout.Commit = directory, strings.ToLower(actual)
	checkout.Source = resolved.StableID
	if resolved.Ref != "" {
		checkout.Source += "@" + resolved.Ref
	}
	if resolved.Subdir != "" {
		checkout.Source += ":" + resolved.Subdir
	}
	succeeded = true
	return checkout, nil
}

func validateGitHubSource(source Source) (Source, error) {
	if source.Kind != KindGitHub {
		return Source{}, fmt.Errorf("FetchGitHub requires a GitHub source")
	}
	parsed, err := parseGitHub(source.Location, source.Ref)
	if err != nil || parsed.treeSuffix != "" {
		return Source{}, fmt.Errorf("invalid canonical GitHub source location")
	}
	if source.Subdir != "" && !safeSubdir(source.Subdir) {
		return Source{}, fmt.Errorf("unsafe GitHub source subdirectory")
	}
	if err := validateRef(source.Ref); err != nil {
		return Source{}, err
	}
	if source.treeSuffix != "" && !safeSubdir(source.treeSuffix) {
		return Source{}, fmt.Errorf("unsafe GitHub tree path")
	}
	parsed.Subdir, parsed.treeSuffix = source.Subdir, source.treeSuffix
	return parsed, nil
}

func safeSubdir(subdir string) bool {
	if strings.ContainsAny(subdir, "\\\x00\r\n") || strings.HasPrefix(subdir, "/") {
		return false
	}
	for _, r := range subdir {
		if unicode.IsControl(r) {
			return false
		}
	}
	for part := range strings.SplitSeq(subdir, "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return false
		}
	}
	return true
}
