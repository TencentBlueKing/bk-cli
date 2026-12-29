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

package affordance

import (
	"slices"
	"testing/fstest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Guidance resolver", func() {
	const root = "bk-cli one"
	known := func(path string) bool {
		return slices.Contains([]string{root, root + " list", root + " sub list", "bk-cli two get"}, path)
	}
	files := func(body string) fstest.MapFS {
		return fstest.MapFS{
			"affordance/one.md":                {Data: []byte(body)},
			"skills/default/SKILL.md":          {},
			"skills/extra/SKILL.md":            {},
			"skills/extra/references/debug.md": {},
		}
	}

	It("expands exact relative and cross-system references and only inherits the default Skill", func() {
		resolve := NewResolver(files(`# one
> skill: default
Choose an operation.
### Skills
- extra
## list
List items.
### Avoid when
- Use [[sub list]] for the subsystem.
### Prerequisites
- Get the name from [[bk-cli two get]].
### Tips
- Read every page.
### Skills
- default
- extra/references/debug.md
- extra/references/debug.md
## sub list
List subsystem items.
`), "one", known)
		Expect(
			resolve(root),
		).To(
			Equal(&Guidance{Summary: "Choose an operation.", Skills: []string{"default", "extra"}}),
		)
		Expect(resolve(root + " list")).To(Equal(&Guidance{
			Summary:       "List items.",
			AvoidWhen:     []string{"Use bk-cli one sub list for the subsystem."},
			Prerequisites: []string{"Get the name from bk-cli two get."},
			Tips:          []string{"Read every page."},
			Skills:        []string{"default", "extra/references/debug.md"},
		}))
		Expect(
			resolve(root + " sub list"),
		).To(
			Equal(&Guidance{Summary: "List subsystem items.", Skills: []string{"default"}}),
		)
		entry, err := resolve(root + " missing")
		Expect(err).NotTo(HaveOccurred())
		Expect(entry).To(BeNil())
	})

	It("loads on demand and keeps cached documents local to one tree", func() {
		fsys := files("invalid")
		first := NewResolver(fsys, "one", known)
		fsys["affordance/one.md"].Data = []byte("# one\nFirst.")
		Expect(first(root)).To(Equal(&Guidance{Summary: "First."}))
		fsys["affordance/one.md"].Data = []byte("# one\nSecond.")
		Expect(first(root)).To(Equal(&Guidance{Summary: "First."}))
		Expect(NewResolver(fsys, "one", known)(root)).To(Equal(&Guidance{Summary: "Second."}))
		_, err := NewResolver(fsys, "two", known)("bk-cli two")
		Expect(err).To(HaveOccurred())
	})

	DescribeTable("rejects invalid documents", func(content, problem string) {
		_, err := NewResolver(files(content), "one", known)(root)
		Expect(err).To(MatchError(ContainSubstring(problem)))
	},
		Entry("empty", "", "missing system heading"),
		Entry("wrong domain", "# two", "expected heading"),
		Entry("renamed action", "# one\n## lists", "unknown command"),
		Entry("duplicate action", "# one\n## list\n## list", "duplicate command"),
		Entry("duplicate section", "# one\n### Tips\n- First\n### Tips", "duplicate section"),
		Entry("action without text", "# one\nChoose.\n## list", "missing summary"),
		Entry("examples belong to commands", "# one\n### Examples", "unknown section"),
		Entry("unexpected heading", "# one\n#### Tips", "unsupported markup"),
		Entry("missing list marker", "# one\n### Tips\nOops", "expected summary"),
		Entry("default on action", "# one\n## list\n> skill: default", "unexpected default"),
		Entry("removed command", "# one\nSee [[deleted]].", "unknown command reference"),
		Entry("implicit cross-system path", "# one\nSee [[two get]].", "unknown command reference"),
		Entry("unclosed reference", "# one\nSee [[list", "invalid command reference"),
		Entry("stray closing brackets", "# one\nSee list]]", "unexpected ]]"),
		Entry("missing Skill", "# one\n> skill: gone", "missing embedded"),
		Entry("removed reference", "# one\n### Skills\n- extra/references/gone.md", "missing embedded"),
		Entry("traversal", "# one\n### Skills\n- extra/references/../SKILL.md", "invalid skill"),
		Entry("absolute path", "# one\n### Skills\n- /etc/passwd", "invalid skill"),
		Entry("remote URL", "# one\n### Skills\n- https://example.com/file", "invalid skill"),
		Entry("shell tokens", "# one\n### Skills\n- extra --help", "invalid skill"),
	)
})
