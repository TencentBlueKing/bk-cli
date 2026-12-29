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
		Expect(paths).To(ContainElement("affordance/apigateway.md"))
		for _, path := range paths {
			name := strings.TrimSuffix(strings.TrimPrefix(path, "affordance/"), ".md")
			resolve := syscmd.NewGuidanceResolver(root, skillsFS, name)
			_, err := resolve("bk-cli " + name)
			Expect(err).NotTo(HaveOccurred(), path)
		}
	})
})
