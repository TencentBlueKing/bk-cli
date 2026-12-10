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
	"fmt"
	"strings"
)

func resolveGitHubRef(source Source, output string) (Source, string, error) {
	refs, err := parseRemoteRefs(output)
	if err != nil {
		return Source{}, "", err
	}
	if source.treeSuffix != "" && source.Ref == "" {
		ref := longestTreeRef(source.treeSuffix, refs)
		if ref == "" {
			return Source{}, "", fmt.Errorf(
				"GitHub tree URL has no matching branch/tag; specify --ref explicitly",
			)
		}
		source.Ref = ref
	}
	if err := validateRef(source.Ref); err != nil {
		return Source{}, "", err
	}
	if source.treeSuffix != "" {
		subdir, ok := trimRefPrefix(source.treeSuffix, source.Ref)
		if !ok || (subdir != "" && !safeSubdir(subdir)) {
			return Source{}, "", fmt.Errorf("--ref does not select a safe GitHub tree subdirectory")
		}
		source.Subdir = subdir
	}
	if source.Ref == "" {
		commit := refs["HEAD"]
		if commit == "" {
			return Source{}, "", fmt.Errorf("GitHub repository has no default HEAD commit")
		}
		return source, commit, nil
	}
	if commitPattern.MatchString(source.Ref) {
		return source, strings.ToLower(source.Ref), nil
	}
	commit, err := findRefCommit(source.Ref, refs)
	if err != nil {
		return Source{}, "", err
	}
	return source, commit, nil
}

func parseRemoteRefs(output string) (map[string]string, error) {
	refs := make(map[string]string)
	for line := range strings.SplitSeq(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 2 {
			return nil, fmt.Errorf("git returned malformed remote refs")
		}
		if strings.HasPrefix(fields[0], "ref: ") && fields[1] == "HEAD" {
			if !validRemoteRef(strings.TrimPrefix(fields[0], "ref: ")) {
				return nil, fmt.Errorf("git returned an invalid symbolic HEAD")
			}
			continue
		}
		name := strings.TrimSuffix(fields[1], "^{}")
		if !commitPattern.MatchString(fields[0]) || (name != "HEAD" && !validRemoteRef(name)) ||
			(name != fields[1] && !strings.HasPrefix(name, "refs/tags/")) {
			return nil, fmt.Errorf("git returned invalid remote refs")
		}
		refs[fields[1]] = strings.ToLower(fields[0])
	}
	return refs, nil
}

// validRemoteRef checks Git's advertised branch/tag syntax. Unlike user input,
// remote names may contain shell punctuation: only a resolved commit is fetched.
func validRemoteRef(ref string) bool {
	if !strings.HasPrefix(ref, "refs/heads/") && !strings.HasPrefix(ref, "refs/tags/") {
		return false
	}
	if strings.HasSuffix(ref, ".") || strings.Contains(ref, "..") || strings.Contains(ref, "@{") ||
		strings.ContainsAny(ref, " ~^:?*[\\") {
		return false
	}
	for _, r := range ref {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	for part := range strings.SplitSeq(ref, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func longestTreeRef(suffix string, refs map[string]string) string {
	longest := ""
	for ref := range refs {
		var name string
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			name = strings.TrimPrefix(ref, "refs/heads/")
		case strings.HasPrefix(ref, "refs/tags/"):
			name = strings.TrimSuffix(strings.TrimPrefix(ref, "refs/tags/"), "^{}")
		default:
			continue
		}
		if _, ok := trimRefPrefix(suffix, name); ok && len(name) > len(longest) {
			longest = name
		}
	}
	// GitHub accepts full immutable commit IDs in tree URLs as well.
	first, _, _ := strings.Cut(suffix, "/")
	if longest == "" && commitPattern.MatchString(first) {
		return first
	}
	return longest
}

func findRefCommit(ref string, refs map[string]string) (string, error) {
	if strings.HasPrefix(ref, "refs/heads/") || strings.HasPrefix(ref, "refs/tags/") {
		if commit := peeledCommit(ref, refs); commit != "" {
			return commit, nil
		}
		return "", fmt.Errorf("GitHub ref %q was not found", ref)
	}
	branch, tag := refs["refs/heads/"+ref], peeledCommit("refs/tags/"+ref, refs)
	if branch != "" && tag != "" && branch != tag {
		return "", fmt.Errorf(
			"GitHub ref %q is both a branch and tag; use --ref refs/heads/%s or refs/tags/%s",
			ref,
			ref,
			ref,
		)
	}
	if branch != "" {
		return branch, nil
	}
	if tag != "" {
		return tag, nil
	}
	return "", fmt.Errorf("GitHub ref %q was not found; choose an existing branch, tag, or full commit SHA", ref)
}

func peeledCommit(ref string, refs map[string]string) string {
	if peeled := refs[ref+"^{}"]; peeled != "" {
		return peeled
	}
	return refs[ref]
}
