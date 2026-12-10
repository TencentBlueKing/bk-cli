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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Parse", func() {
	It("recognizes explicit platform separator paths and expands home without reading files", func() {
		GinkgoT().Setenv("HOME", sourceTestDir())
		for _, input := range []string{"." + string(filepath.Separator) + "missing", ".." + string(filepath.Separator) + "missing", "~" + string(filepath.Separator) + "missing", "~"} {
			source, err := Parse(input, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(source.Kind).To(Equal(KindLocal))
			Expect(filepath.IsAbs(source.Location)).To(BeTrue())
			if input[0] == '~' {
				home, err := os.UserHomeDir()
				Expect(err).NotTo(HaveOccurred())
				Expect(source.Location).To(HavePrefix(home))
			}
		}
	})

	DescribeTable("accepts GitHub repository formats without networking",
		func(input string) {
			source, err := Parse(input, "feature/skills")
			Expect(err).NotTo(HaveOccurred())
			Expect(source.Kind).To(Equal("github"))
			Expect(source.Location).To(Equal("https://github.com/owner/repo.git"))
			Expect(source.Ref).To(Equal("feature/skills"))
			Expect(source.StableID).To(Equal("github:owner/repo"))
		},
		Entry("shorthand", "owner/repo"),
		Entry("HTTPS", "https://github.com/owner/repo"),
		Entry("HTTPS git", "https://github.com/owner/repo.git"),
	)

	It("accepts explicit and bare marketplace identifiers", func() {
		for _, input := range []string{"skillhub:my-skill_123", "my-skill_123"} {
			source, err := Parse(input, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(
				source,
			).To(
				Equal(
					Source{
						Kind:     "skillhub",
						Location: "my-skill_123",
						StableID: "skillhub:my-skill_123",
					},
				),
			)
		}
	})

	It("defers ambiguous tree URLs until refs can be enumerated", func() {
		source, err := Parse("https://github.com/owner/repo/tree/feature/skills/packages/tool", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(source.Kind).To(Equal("github"))
		Expect(source.Ref).To(BeEmpty())
		Expect(source.treeSuffix).To(Equal("feature/skills/packages/tool"))
	})

	It("uses an explicit ref to disambiguate tree paths", func() {
		source, err := Parse(
			"https://github.com/owner/repo/tree/feature/skills/packages/tool",
			"feature/skills",
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(source.Ref).To(Equal("feature/skills"))
		Expect(source.Subdir).To(Equal("packages/tool"))
		_, err = Parse("https://github.com/owner/repo/tree/main/tool", "other")
		Expect(err).To(MatchError(ContainSubstring("--ref")))
	})

	It("accepts existing explicit local directories and ZIP files", func() {
		root := sourceTestDir()
		dir := filepath.Join(root, "skill")
		Expect(os.Mkdir(dir, 0o700)).To(Succeed())
		zip := filepath.Join(root, "market.zip")
		Expect(os.WriteFile(zip, []byte("ZIP is validated by the installer"), 0o600)).To(Succeed())
		for _, test := range []struct{ input, kind string }{{dir, "local"}, {zip, "zip"}} {
			source, err := Parse(test.input, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(source.Kind).To(Equal(test.kind))
			Expect(source.Location).To(Equal(test.input))
			Expect(source.StableID).To(Equal("local:" + test.input))
		}
	})

	It("expands home paths and distinguishes explicit relative paths from GitHub shorthand", func() {
		root := sourceTestDir()
		GinkgoT().Setenv("HOME", root)
		Expect(os.Mkdir(filepath.Join(root, "my-skill"), 0o700)).To(Succeed())
		source, err := Parse("~/my-skill", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(source.Location).To(Equal(filepath.Join(root, "my-skill")))
		wd, err := os.Getwd()
		Expect(err).NotTo(HaveOccurred())
		source, err = Parse("./", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(source.Location).To(Equal(wd))
	})

	It("parses explicit paths lexically without requiring existing files", func() {
		root := sourceTestDir()
		file := filepath.Join(root, "SKILL.md")
		Expect(os.WriteFile(file, nil, 0o600)).To(Succeed())
		link := filepath.Join(root, "link")
		Expect(os.Symlink(root, link)).To(Succeed())
		for _, input := range []string{filepath.Join(root, "missing"), file, filepath.Join(link, "SKILL.md")} {
			source, err := Parse(input, "")
			Expect(err).NotTo(HaveOccurred(), input)
			Expect(source.Kind).To(Equal(KindLocal))
			_, err = Discover(source.Location, "")
			Expect(err).To(HaveOccurred(), input)
		}
		_, err := Parse(root, "main")
		Expect(err).To(HaveOccurred())
		_, err = Parse("skillhub:my-skill", "main")
		Expect(err).To(HaveOccurred())
	})

	DescribeTable("rejects untrusted or malformed sources",
		func(input string) {
			_, err := Parse(input, "")
			Expect(err).To(HaveOccurred())
		},
		Entry("empty", ""), Entry("space", " owner/repo"),
		Entry("other host", "https://gitlab.com/owner/repo"),
		Entry("HTTP", "http://github.com/owner/repo"),
		Entry("SSH", "git@github.com:owner/repo"),
		Entry("userinfo", "https://token@github.com/owner/repo"),
		Entry("port", "https://github.com:443/owner/repo"),
		Entry("query", "https://github.com/owner/repo?ref=main"),
		Entry("empty query", "https://github.com/owner/repo?"),
		Entry("fragment", "https://github.com/owner/repo#main"),
		Entry("empty fragment", "https://github.com/owner/repo#"),
		Entry("escaped slash", "https://github.com/owner/repo/tree/main%2Fbad/skill"),
		Entry("traversal", "https://github.com/owner/repo/tree/main/../skill"),
		Entry("empty segment", "https://github.com/owner/repo/tree/main//skill"),
		Entry("Git metadata", "https://github.com/owner/repo/tree/main/.git/skill"),
		Entry("nested Git metadata", "https://github.com/owner/repo/tree/main/.agents/.GIT/skill"),
		Entry("control character", "https://github.com/owner/repo/tree/main/.agents/\u007fskill"),
		Entry("missing ref", "https://github.com/owner/repo/tree"),
		Entry("unknown route", "https://github.com/owner/repo/blob/main/SKILL.md"),
		Entry("shell input", "owner/repo;touch foo"),
		Entry("bad hub id", "skillhub:../../bad"),
		Entry("owner option", "-owner/repo"),
		Entry("repo option", "owner/-repo"),
	)

	DescribeTable("rejects refs that are invalid or usable as injected options",
		func(ref string) {
			_, err := Parse("owner/repo", ref)
			Expect(err).To(HaveOccurred())
		},
		Entry("option", "--upload-pack=evil"), Entry("revision", "main^{commit}"),
		Entry("reflog", "main@{1}"), Entry("colon", "main:SKILL.md"),
		Entry("glob", "refs/*"), Entry("space", "bad branch"),
		Entry("newline", "main\n--evil"), Entry("dotdot", "bad..ref"),
		Entry("dot segment", "feature/.hidden"), Entry("lock", "main.lock"),
		Entry("trailing slash", "feature/"), Entry("backslash", "bad\\ref"),
		Entry("at sign", "@"), Entry("double slash", "bad//ref"),
	)
})
