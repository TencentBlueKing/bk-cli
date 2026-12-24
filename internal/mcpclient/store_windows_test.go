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

package mcpclient_test

import (
	"path/filepath"
	"unsafe"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/sys/windows"

	"github.com/TencentBlueKing/bk-cli/internal/mcpclient"
)

var _ = Describe("Windows configuration permissions", func() {
	It("keeps configuration private when creating or replacing it in a shared directory", func() {
		account, err := windows.GetCurrentProcessToken().GetTokenUser()
		Expect(err).NotTo(HaveOccurred())
		sid := account.User.Sid

		dir := GinkgoT().TempDir()
		// A normal file in this directory would inherit read access for Everyone.
		sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + sid.String() + ")(A;OICI;FR;;;WD)")
		Expect(err).NotTo(HaveOccurred())
		dacl, _, err := sd.DACL()
		Expect(err).NotTo(HaveOccurred())
		Expect(windows.SetNamedSecurityInfo(
			dir,
			windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
			nil, nil, dacl, nil,
		)).To(Succeed())

		path := filepath.Join(dir, "mcp.json")
		_, _, err = mcpclient.AddServer(path, "demo", "https://d.example/mcp", map[string]string{
			"Authorization": "Bearer " + secret,
		})
		Expect(err).NotTo(HaveOccurred())
		expectOwnerOnlyDACL(path, sid)

		_, _, err = mcpclient.AddServer(path, "other", "https://other.example/mcp", nil)
		Expect(err).NotTo(HaveOccurred())
		expectOwnerOnlyDACL(path, sid)

		_, err = mcpclient.RemoveServer(path, "other")
		Expect(err).NotTo(HaveOccurred())
		expectOwnerOnlyDACL(path, sid)
	})
})

func expectOwnerOnlyDACL(path string, sid *windows.SID) {
	GinkgoHelper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	Expect(err).NotTo(HaveOccurred())
	Expect(sd).NotTo(BeNil())
	control, _, err := sd.Control()
	Expect(err).NotTo(HaveOccurred())
	Expect(control & windows.SE_DACL_PROTECTED).NotTo(BeZero())
	dacl, _, err := sd.DACL()
	Expect(err).NotTo(HaveOccurred())
	Expect(dacl).NotTo(BeNil())
	Expect(dacl.AceCount).To(Equal(uint16(1)))
	var ace *windows.ACCESS_ALLOWED_ACE
	Expect(windows.GetAce(dacl, 0, &ace)).To(Succeed())
	Expect(ace.Header.AceType).To(Equal(uint8(windows.ACCESS_ALLOWED_ACE_TYPE)))
	aceSID := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
	Expect(aceSID.Equals(sid)).To(BeTrue())
}
