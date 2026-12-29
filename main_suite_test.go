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

package main

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	syscmd "github.com/TencentBlueKing/bk-cli/cmd/system"
)

func TestEmbeddedContent(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Embedded Content Suite")
}

var _ = Describe("Command guidance", func() {
	It("validates every embedded document against the registered systems and Skills", func() {
		root := &cobra.Command{Use: "bk-cli"}
		Expect(syscmd.RegisterAll(root, nil, nil, nil, nil)).To(Succeed())
		paths, err := fs.Glob(skillsFS, "affordance/*.md")
		Expect(err).NotTo(HaveOccurred())
		// Only existing systems without a document may omit guidance. Remove an
		// exception when its system adopts guidance, so deleting a file fails CI.
		var unguided []string
		for _, system := range root.Commands() {
			if !slices.Contains(paths, "affordance/"+system.Name()+".md") {
				unguided = append(unguided, system.Name())
			}
		}
		Expect(unguided).To(ConsistOf("bcs", "cmdb", "gse", "job", "nodeman"),
			"new systems need affordance/<system>.md; remove a legacy exception when adding its document")

		for _, path := range paths {
			name := strings.TrimSuffix(strings.TrimPrefix(path, "affordance/"), ".md")
			resolve := syscmd.NewGuidanceResolver(root, skillsFS, name)
			system, _, err := root.Find([]string{name})
			Expect(err).NotTo(HaveOccurred(), path)
			var check func(*cobra.Command)
			check = func(cmd *cobra.Command) {
				command := cmd.CommandPath()
				g, err := resolve(command)
				Expect(err).NotTo(HaveOccurred(), path)
				Expect(g).NotTo(BeNil(), "missing guidance for %s in %s", command, path)
				Expect(g.Summary).NotTo(BeEmpty(), "missing summary for %s", command)
				Expect(
					g.Skills,
				).To(
					ContainElement("bk-cli-"+name),
					"missing system Skill for %s",
					command,
				)
				if cmd.HasSubCommands() {
					Expect(len(g.AvoidWhen)+len(g.Prerequisites)+len(g.Tips)).To(
						BeZero(),
						"%s only renders its summary and Skills; move advice to an action",
						command,
					)
				}
				for _, child := range cmd.Commands() {
					if child.IsAvailableCommand() {
						check(child)
					}
				}
			}
			check(system)
		}
	})
})
