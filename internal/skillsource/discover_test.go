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
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func writeSkill(root, relative, content string) string {
	dir := filepath.Join(root, relative)
	Expect(os.MkdirAll(dir, 0o700)).To(Succeed())
	Expect(os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o600)).To(Succeed())
	return dir
}

var _ = Describe("Discover", func() {
	It("finds root and nested skills, sorts choices, and skips .git", func() {
		root := GinkgoT().TempDir()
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
		root := GinkgoT().TempDir()
		writeSkill(root, "one", "---\nname: same\n---")
		writeSkill(root, "two", "---\nname: same\n---")
		_, err := Discover(root, "same")
		Expect(err).To(MatchError(ContainSubstring("--skill one")))
		Expect(err).To(MatchError(ContainSubstring("--skill two")))
		_, err = Discover(root, "missing")
		Expect(err).To(MatchError(ContainSubstring("--skill")))
		selected, err := Discover(root, "one")
		Expect(err).NotTo(HaveOccurred())
		Expect(selected).To(HaveLen(1))
	})

	It("prefers frontmatter names over directory aliases", func() {
		root := GinkgoT().TempDir()
		first := writeSkill(root, "first", "---\nname: second\n---")
		writeSkill(root, "second", "---\nname: other\n---")
		selected, err := Discover(root, "second")
		Expect(err).NotTo(HaveOccurred())
		Expect(selected).To(Equal([]Candidate{{Name: "second", Directory: first}}))
	})

	It("rejects links without following them, including root ancestors", func() {
		root := GinkgoT().TempDir()
		outside := GinkgoT().TempDir()
		writeSkill(outside, "skill", "# Skill")
		Expect(os.Symlink(outside, filepath.Join(root, "linked"))).To(Succeed())
		_, err := Discover(root, "")
		Expect(err).To(MatchError(ContainSubstring("symlink")))
		_, err = Discover(filepath.Join(root, "linked", "skill"), "")
		Expect(err).To(MatchError(ContainSubstring("symlink")))
	})

	It("rejects unsafe names, malformed frontmatter, and oversized metadata", func() {
		for _, content := range []string{
			"---\nname: ../../escape\n---", "---\nname: [bad\n---", "---\nname: missing-close",
			"---\nname: []\n---", strings.Repeat("x", maxSkillBytes+1),
		} {
			root := GinkgoT().TempDir()
			writeSkill(root, "skill", content)
			_, err := Discover(root, "")
			Expect(err).To(HaveOccurred())
		}
	})

	It("rejects missing skills, unsafe selections, and oversized walks", func() {
		root := GinkgoT().TempDir()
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
