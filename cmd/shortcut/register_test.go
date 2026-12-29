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

package shortcut

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

var _ = Describe("shortcut registration", func() {
	var root, pipeline *cobra.Command
	action := func(name string) *cobra.Command {
		return &cobra.Command{Use: name, Run: func(*cobra.Command, []string) {}}
	}
	BeforeEach(func() {
		root = &cobra.Command{Use: "bk-cli"}
		devops := &cobra.Command{Use: "devops", Short: "[system] DevOps"}
		pipeline = &cobra.Command{Use: "pipeline"}
		pipeline.AddCommand(action("get_build_list"))
		devops.AddCommand(pipeline, action("list"))
		root.AddCommand(devops, &cobra.Command{Use: "auth"})
	})

	It("mounts under a subsystem and rejects duplicate commands", func() {
		path := []string{"devops", "pipeline"}
		cmd := action("+latest")
		Expect(mount(root, path, cmd)).To(Succeed())
		Expect(cmd.Parent()).To(Equal(pipeline))
		Expect(mount(root, path, action("+latest"))).To(MatchError(ContainSubstring("duplicate")))
	})

	It("rejects invalid parents and names", func() {
		for _, path := range [][]string{
			nil,
			{"auth"},
			{"unknown"},
			{"devops", "list"},
			{"devops", "unknown"},
			{"devops", "pipeline", "more"},
		} {
			Expect(mount(root, path, action("+test"))).To(HaveOccurred(), "%v", path)
		}
		Expect(mount(root, []string{"devops"}, action("test"))).To(HaveOccurred())
	})

	It("does not mount find-api if a required YAML action was skipped", func() {
		job := &cobra.Command{Use: "job", Short: "[system] JOB"}
		gateway := &cobra.Command{Use: "apigateway", Short: "[system] APIGateway"}
		root.AddCommand(job, gateway)
		err := RegisterAll(root, systemcmd.BuildDeps{}, syslib.NewActionCatalog())
		Expect(err).To(MatchError(ContainSubstring("apigateway.list_gateways")))
		Expect(gateway.Commands()).To(BeEmpty())
		Expect(job.Commands()).To(HaveLen(1))
	})
})
