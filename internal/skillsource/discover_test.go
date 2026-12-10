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
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/skillpkg"
)

func writeSkill(root, relative, content string) string {
	dir := filepath.Join(root, relative)
	Expect(os.MkdirAll(dir, 0o700)).To(Succeed())
	Expect(os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o600)).To(Succeed())
	return dir
}

var _ = Describe("Discover", func() {
	It("finds root and nested skills, sorts choices, and skips .git", func() {
		root := sourceTestDir()
		writeSkill(root, ".", "---\nname: root-skill\n---\n# Skill")
		tool := writeSkill(root, "packages/folder", "---\nname: tool\n---\n# Tool")
		fallback := writeSkill(root, "fallback", "# No frontmatter")
		writeSkill(root, ".git/hidden", "---\nname: hidden\n---")
		candidates, err := Discover(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(candidates).To(Equal([]Candidate{
			{
				Name:      "fallback",
				Directory: fallback,
			},
			{Name: "root-skill", Directory: root},
			{Name: "tool", Directory: tool},
		}))
		for _, selector := range []string{"tool", "packages/folder"} {
			selected, err := Discover(root, selector)
			Expect(err).NotTo(HaveOccurred())
			Expect(selected).To(Equal([]Candidate{{Name: "tool", Directory: tool}}))
		}
	})

	It("returns actionable choices for an unknown or ambiguous selection", func() {
		root := sourceTestDir()
		writeSkill(root, "one", "---\nname: same\n---")
		writeSkill(root, "two", "---\nname: same\n---")
		_, err := Discover(root, "same")
		Expect(err).To(MatchError(ContainSubstring("--skill ./one")))
		Expect(err).To(MatchError(ContainSubstring("--skill ./two")))
		_, err = Discover(root, "missing")
		Expect(err).To(MatchError(ContainSubstring("--skill")))
		selected, err := Discover(root, "one")
		Expect(err).NotTo(HaveOccurred())
		Expect(selected).To(HaveLen(1))
	})

	It("prefers frontmatter names over directory aliases", func() {
		root := sourceTestDir()
		first := writeSkill(root, "first", "---\nname: second\n---")
		writeSkill(root, "second", "---\nname: other\n---")
		selected, err := Discover(root, "second")
		Expect(err).NotTo(HaveOccurred())
		Expect(selected).To(Equal([]Candidate{{Name: "second", Directory: first}}))
	})

	It("round trips every suggested selector even when a directory collides with another name", func() {
		root := sourceTestDir()
		writeSkill(root, ".", "---\nname: root-tool\n---")
		writeSkill(root, "first", "---\nname: second\n---")
		writeSkill(root, "second", "---\nname: other\n---")
		writeSkill(root, "nested/second", "---\nname: second\n---")
		candidates, err := Discover(root, "")
		Expect(err).NotTo(HaveOccurred())
		choices, err := CandidateChoices(root, candidates)
		Expect(err).NotTo(HaveOccurred())
		for i, choice := range choices {
			_, selector, ok := strings.Cut(choice, " (--skill ")
			Expect(ok).To(BeTrue())
			selected, err := Discover(root, strings.TrimSuffix(selector, ")"))
			Expect(err).NotTo(HaveOccurred(), choice)
			Expect(selected).To(Equal([]Candidate{candidates[i]}), choice)
		}
		selected, err := Discover(root, "./second")
		Expect(err).NotTo(HaveOccurred())
		Expect(selected).To(Equal([]Candidate{{Name: "other", Directory: filepath.Join(root, "second")}}))
		for _, selector := range []string{"./../outside", "./second/../first", "./", "././second", "./second\\child"} {
			_, err := Discover(root, selector)
			Expect(err).To(HaveOccurred(), selector)
		}
	})

	It("skips package links without following them and accepts linked user root ancestors", func() {
		root := sourceTestDir()
		outside := sourceTestDir()
		writeSkill(outside, "skill", "---\nname: outside\n---\n# Skill")
		valid := writeSkill(root, "valid", "---\nname: valid\ndescription: Valid skill\n---")
		Expect(os.Symlink(outside, filepath.Join(root, "linked"))).To(Succeed())
		Expect(
			os.Symlink(filepath.Join(outside, "skill", "SKILL.md"), filepath.Join(root, "SKILL.md")),
		).To(
			Succeed(),
		)
		Expect(os.Symlink("missing", filepath.Join(root, "CLAUDE.md"))).To(Succeed())
		candidates, err := Discover(root, "")
		Expect(err).NotTo(HaveOccurred())
		Expect(candidates).To(Equal([]Candidate{{Name: "valid", Directory: valid}}))
		selected, err := Discover(root, "valid")
		Expect(err).NotTo(HaveOccurred())
		Expect(selected).To(Equal(candidates))
		p, err := skillpkg.OpenLocal(valid)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)
		linked, err := Discover(filepath.Join(root, "linked", "skill"), "")
		Expect(err).NotTo(HaveOccurred())
		Expect(linked).To(Equal([]Candidate{{Name: "outside", Directory: filepath.Join(outside, "skill")}}))
	})

	It("skips unrelated unsafe names, malformed frontmatter, and oversized metadata", func() {
		for _, content := range []string{
			"---\nname: ../../escape\n---", "---\nname: [bad\n---", "---\nname: missing-close",
			"---\nname: []\n---", strings.Repeat("x", maxSkillBytes+1),
		} {
			root := sourceTestDir()
			writeSkill(root, "invalid", content)
			valid := writeSkill(root, "valid", "---\nname: valid\n---")
			candidates, err := Discover(root, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(candidates).To(Equal([]Candidate{{Name: "valid", Directory: valid}}))
			selected, err := Discover(root, "valid")
			Expect(err).NotTo(HaveOccurred())
			Expect(selected).To(Equal(candidates))
			_, err = Discover(root, "invalid")
			Expect(err).To(MatchError(ContainSubstring("matches 0 skills")))
		}
	})

	It("keeps selected package validation independent from discovery", func() {
		root := sourceTestDir()
		valid := writeSkill(root, "valid", "---\nname: valid\ndescription: Valid skill\n---")
		Expect(os.Symlink("missing", filepath.Join(valid, "link"))).To(Succeed())
		candidates, err := Discover(root, "valid")
		Expect(err).NotTo(HaveOccurred())
		Expect(candidates).To(Equal([]Candidate{{Name: "valid", Directory: valid}}))
		_, err = skillpkg.OpenLocal(valid)
		Expect(errors.Is(err, skillpkg.ErrInvalidPackage)).To(BeTrue())
	})

	DescribeTable("skips unrelated nonregular files",
		func(relative string) {
			if runtime.GOOS == "windows" {
				Skip("Unix socket fixture")
			}
			root := sourceTestDir()
			valid := writeSkill(root, "valid", "---\nname: valid\n---")
			location := filepath.Join(root, relative)
			Expect(os.MkdirAll(filepath.Dir(location), 0o700)).To(Succeed())
			listener, err := net.Listen("unix", location)
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(listener.Close)
			candidates, err := Discover(root, "valid")
			Expect(err).NotTo(HaveOccurred())
			Expect(candidates).To(Equal([]Candidate{{Name: "valid", Directory: valid}}))
		},
		Entry("ordinary socket", "socket"),
		Entry("socket named SKILL.md", "invalid/SKILL.md"),
	)

	It("bounds entry counts even when unrelated links are skipped", func() {
		root := sourceTestDir()
		writeSkill(root, "valid", "# Skill")
		for i := 0; i < maxWalkEntries; i++ {
			Expect(os.Symlink("missing", filepath.Join(root, fmt.Sprintf("link-%05d", i)))).To(Succeed())
		}
		_, err := Discover(root, "valid")
		Expect(err).To(MatchError(ContainSubstring("exceeds 20000 entries")))
	})

	It("rejects missing skills, unsafe selections, and oversized walks", func() {
		root := sourceTestDir()
		_, err := Discover(root, "")
		Expect(err).To(MatchError(ContainSubstring("SKILL.md")))
		writeSkill(root, "skill", "# Skill")
		for _, selector := range []string{"../skill", "/skill", "a\\b"} {
			_, err = Discover(root, selector)
			Expect(err).To(HaveOccurred())
		}
		deep := strings.Repeat("deep/", maxWalkDepth+1)
		Expect(os.MkdirAll(filepath.Join(root, deep), 0o700)).To(Succeed())
		_, err = Discover(root, "")
		Expect(err).To(MatchError(ContainSubstring("depth")))
	})
})
