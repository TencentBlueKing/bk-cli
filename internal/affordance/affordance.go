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

// Package affordance resolves offline command guidance from embedded Markdown.
package affordance

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Guidance contains only the advice for one exact command path.
type Guidance struct {
	Summary       string
	AvoidWhen     []string
	Prerequisites []string
	Tips          []string
	Skills        []string
}

// Resolver looks up canonical paths including the executable name.
type Resolver func(path string) (*Guidance, error)

// NewResolver reads one system's file on first use. The cache belongs to this command tree.
func NewResolver(files fs.FS, system string, known func(string) bool) Resolver {
	load := sync.OnceValues(func() (map[string]*Guidance, error) {
		file := "affordance/" + system + ".md"
		data, err := fs.ReadFile(files, file)
		if err != nil {
			return nil, err
		}
		p := parser{files: files, root: "bk-cli " + system, known: known, entries: make(map[string]*Guidance)}
		for i, line := range strings.Split(string(data), "\n") {
			if err := p.line(strings.TrimSpace(line)); err != nil {
				return nil, fmt.Errorf("%s:%d: %w", file, i+1, err)
			}
		}
		for path, entry := range p.entries {
			if entry.Summary == "" && len(entry.Skills) == 0 {
				return nil, fmt.Errorf("%s: missing summary for %q", file, path)
			}
		}
		if p.current == nil {
			return nil, fmt.Errorf("%s: missing system heading", file)
		}
		return p.entries, nil
	})
	return func(path string) (*Guidance, error) {
		entries, err := load()
		return entries[path], err
	}
}

type parser struct {
	files        fs.FS
	root         string
	known        func(string) bool
	entries      map[string]*Guidance
	current      *Guidance
	section      string
	seen         map[string]bool
	defaultSkill string
}

func (p *parser) line(s string) error {
	switch {
	case s == "":
		return nil
	case p.current == nil:
		if s != "# "+strings.TrimPrefix(p.root, "bk-cli ") {
			return fmt.Errorf("expected heading for %q", p.root)
		}
		return p.start(p.root)
	case strings.HasPrefix(s, "## "):
		return p.start(p.root + " " + strings.TrimPrefix(s, "## "))
	case strings.HasPrefix(s, "### "):
		key := strings.TrimPrefix(s, "### ")
		switch key {
		case "Avoid when", "Prerequisites", "Tips", "Skills":
			if p.seen[key] {
				return fmt.Errorf("duplicate section %q", key)
			}
			p.section, p.seen[key] = key, true
			return nil
		}
		return fmt.Errorf("unknown section %q", key)
	case strings.HasPrefix(s, "> skill: "):
		if p.current != p.entries[p.root] || p.defaultSkill != "" || p.section != "" {
			return fmt.Errorf("unexpected default skill %q", s)
		}
		p.defaultSkill = strings.TrimPrefix(s, "> skill: ")
		return p.addSkill(p.defaultSkill)
	case strings.HasPrefix(s, "#") || strings.HasPrefix(s, ">") || strings.HasPrefix(s, "```"):
		return fmt.Errorf("unsupported markup %q", s)
	}

	item, bullet := strings.CutPrefix(s, "- ")
	if bullet != (p.section != "") {
		return fmt.Errorf("expected summary or section list item, got %q", s)
	}
	if p.section == "Skills" {
		return p.addSkill(item)
	}
	text, err := p.expand(item)
	if err != nil {
		return err
	}
	g := p.current
	switch p.section {
	case "":
		g.Summary = strings.TrimSpace(g.Summary + " " + text)
	case "Avoid when":
		g.AvoidWhen = append(g.AvoidWhen, text)
	case "Prerequisites":
		g.Prerequisites = append(g.Prerequisites, text)
	case "Tips":
		g.Tips = append(g.Tips, text)
	}
	return nil
}

func (p *parser) start(path string) error {
	if !p.known(path) {
		return fmt.Errorf("unknown command %q", path)
	}
	if p.entries[path] != nil {
		return fmt.Errorf("duplicate command %q", path)
	}
	p.current = &Guidance{}
	p.entries[path] = p.current
	p.section, p.seen = "", make(map[string]bool)
	if p.defaultSkill != "" {
		p.current.Skills = []string{p.defaultSkill}
	}
	return nil
}

var skillTarget = regexp.MustCompile(
	`^[a-z0-9][a-z0-9-]*(/references/([a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-][a-zA-Z0-9_.-]*)?$`,
)

func (p *parser) addSkill(target string) error {
	if !skillTarget.MatchString(target) {
		return fmt.Errorf("invalid skill target %q", target)
	}
	path := "skills/" + target
	if !strings.Contains(target, "/") {
		path += "/SKILL.md"
	}
	if info, err := fs.Stat(p.files, path); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("missing embedded skill file %q", path)
	}
	if !slices.Contains(p.current.Skills, target) {
		p.current.Skills = append(p.current.Skills, target)
	}
	return nil
}

func (p *parser) expand(text string) (string, error) {
	var result strings.Builder
	for {
		before, rest, found := strings.Cut(text, "[[")
		if strings.Contains(before, "]]") {
			return "", fmt.Errorf("unexpected ]] in %q", text)
		}
		result.WriteString(before)
		if !found {
			return result.String(), nil
		}
		ref, after, closed := strings.Cut(rest, "]]")
		if !closed || ref == "" {
			return "", fmt.Errorf("invalid command reference in %q", text)
		}
		if !strings.HasPrefix(ref, "bk-cli ") {
			ref = p.root + " " + ref
		}
		if !p.known(ref) {
			return "", fmt.Errorf("unknown command reference %q", ref)
		}
		result.WriteString(ref)
		text = after
	}
}
