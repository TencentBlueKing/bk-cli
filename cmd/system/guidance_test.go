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

package system

import (
	"bytes"
	"strings"
	"testing/fstest"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

var _ = Describe("Command guidance", func() {
	It("keeps group summaries local and distinguishes subsystem actions with the same name", func() {
		root := &cobra.Command{Use: "bk-cli"}
		group := func(name string) systemcmd.SystemSpec {
			return systemcmd.SystemSpec{
				Name:        name,
				Description: name,
				RegisterGoActions: func(parent *cobra.Command, _ systemcmd.BuildDeps) error {
					parent.AddCommand(
						&cobra.Command{Use: "list", Run: func(*cobra.Command, []string) {}},
					)
					return nil
				},
			}
		}
		spec := group("demo")
		spec.Subsystems = []systemcmd.SystemSpec{group("first"), group("second")}
		Expect(registerSystemSpecs(root, []systemcmd.SystemSpec{spec}, testBuildDeps(nil), nil)).To(Succeed())
		help := func(path string) string {
			cmd, _, err := root.Find(strings.Fields(path))
			Expect(err).NotTo(HaveOccurred())
			var out bytes.Buffer
			cmd.SetOut(&out)
			Expect(cmd.Help()).To(Succeed())
			return out.String()
		}
		original := help("demo list")
		BindGuidance(root, fstest.MapFS{
			"affordance/demo.md": {Data: []byte(`# demo
> skill: sample
Pick a group.
## first
Pick a first operation.
### Tips
- Hidden group tip.
## first list
First items.
### Prerequisites
- Select the second subsystem and check its available items with [[second list]].
- Check the result.
### Tips
- Use this action to discover gateways before continuing to the step ([[second list]]).
- Check the available items in the second subsystem before using ` + "`[[second list]]`" + `.
## second list
Second items.
`)},
			"skills/sample/SKILL.md": {},
		})
		Expect(help("demo list")).To(Equal(original))
		Expect(help("demo")).To(ContainSubstring("Pick a group."))
		Expect(help("demo")).NotTo(ContainSubstring("First items."))
		Expect(help("demo first")).To(ContainSubstring("Pick a first operation."))
		Expect(help("demo first")).NotTo(ContainSubstring("Hidden group tip."))
		Expect(help("demo first")).To(ContainSubstring("Skills:\n  bk-cli skills read sample --raw"))
		Expect(help("demo first list")).To(ContainSubstring(`  First items.

  Prerequisites:
    - Select the second subsystem and check its available items with
      bk-cli demo second list.
    - Check the result.`))
		Expect(help("demo first list")).To(ContainSubstring("\n      (bk-cli demo second list)."))
		Expect(help("demo first list")).To(ContainSubstring("\n      `bk-cli demo second list`."))
		Expect(help("demo first list")).NotTo(ContainSubstring("Second items."))
		Expect(strings.Count(help("demo first list"), "Guidance:")).To(Equal(1))
		Expect(help("demo second list")).To(ContainSubstring("Second items."))
	})
})
