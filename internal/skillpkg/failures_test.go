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

package skillpkg

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func testRoot() *os.Root {
	dir, err := os.MkdirTemp("", "skillpkg-failure-")
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(func() { Expect(os.RemoveAll(dir)).To(Succeed()) })
	root, err := os.OpenRoot(dir)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(func() { _ = root.Close() })
	return root
}

func putFile(root *os.Root, name, body string) {
	Expect(root.WriteFile(name, []byte(body), 0o644)).To(Succeed())
}

func getFile(root *os.Root, name string) string {
	data, err := root.ReadFile(name)
	Expect(err).NotTo(HaveOccurred())
	return string(data)
}

func failedReader() io.Reader { return errorReader{} }

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("injected read failure") }

var _ = Describe("Publication failure recovery", func() {
	It("restores the full previous directory when publishing the stage fails", func() {
		root := testRoot()
		Expect(root.Mkdir("demo", 0o755)).To(Succeed())
		Expect(root.Mkdir("stage", 0o755)).To(Succeed())
		putFile(root, "demo/old", "preserve")
		putFile(root, "stage/new", "replace")
		fault := errors.New("publish failed")
		rename := func(from, to string) error {
			if from == "stage" {
				return fault
			}
			return root.Rename(from, to)
		}
		overwritten, err := replaceDirectory(root, "stage", "demo", true, rename)
		Expect(errors.Is(err, fault)).To(BeTrue())
		Expect(overwritten).To(BeFalse())
		Expect(getFile(root, "demo/old")).To(Equal("preserve"))
		Expect(getFile(root, "stage/new")).To(Equal("replace"))
		entries, err := os.ReadDir(root.Name())
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(HaveLen(2))
	})

	It("retains a recoverable backup and reports its path when rollback fails", func() {
		root := testRoot()
		Expect(root.Mkdir("demo", 0o755)).To(Succeed())
		Expect(root.Mkdir("stage", 0o755)).To(Succeed())
		putFile(root, "demo/old", "preserve")
		rename := func(from, to string) error {
			if to == "demo" {
				return fmt.Errorf("injected rename %s", from)
			}
			return root.Rename(from, to)
		}
		_, err := replaceDirectory(root, "stage", "demo", true, rename)
		Expect(err).To(MatchError(ContainSubstring("restore previous directory from")))
		backups, err := filepath.Glob(filepath.Join(root.Name(), ".bk-cli-stage-*/previous/old"))
		Expect(err).NotTo(HaveOccurred())
		Expect(backups).To(HaveLen(1))
		content, err := os.ReadFile(backups[0])
		Expect(err).NotTo(HaveOccurred())
		Expect(string(content)).To(Equal("preserve"))
	})

	It("keeps the previous target when moving it aside fails", func() {
		root := testRoot()
		Expect(root.Mkdir("demo", 0o755)).To(Succeed())
		Expect(root.Mkdir("stage", 0o755)).To(Succeed())
		putFile(root, "demo/old", "preserve")
		_, err := replaceDirectory(
			root,
			"stage",
			"demo",
			true,
			func(string, string) error { return errors.New("move failed") },
		)
		Expect(err).To(HaveOccurred())
		Expect(getFile(root, "demo/old")).To(Equal("preserve"))
		entries, err := os.ReadDir(root.Name())
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(HaveLen(2))
	})

	It("refuses a concurrent target conflict before moving the previous directory", func() {
		root := testRoot()
		Expect(root.Mkdir("demo", 0o755)).To(Succeed())
		_, err := replaceDirectory(root, "stage", "demo", false, root.Rename)
		Expect(errors.Is(err, ErrTargetExists)).To(BeTrue())
		putFile(root, "file", "keep")
		_, err = replaceDirectory(root, "stage", "file", true, root.Rename)
		Expect(errors.Is(err, ErrUnsafePath)).To(BeTrue())
		Expect(getFile(root, "file")).To(Equal("keep"))
	})
})

var _ = Describe("Anchored filesystem failures", func() {
	It("rejects identities replaced between validation and opening", func() {
		root := testRoot()
		putFile(root, "file", "first")
		before, err := root.Lstat("file")
		Expect(err).NotTo(HaveOccurred())
		putFile(root, "new", "second")
		Expect(root.Rename("new", "file")).To(Succeed())
		f, err := openChildRegular(root, "file", before)
		Expect(f).To(BeNil())
		Expect(errors.Is(err, ErrUnsafePath)).To(BeTrue())
		Expect(root.Mkdir("dir", 0o755)).To(Succeed())
		before, err = root.Lstat("dir")
		Expect(err).NotTo(HaveOccurred())
		Expect(root.Rename("dir", "moved")).To(Succeed())
		Expect(root.Mkdir("dir", 0o755)).To(Succeed())
		sub, err := openChildDirectory(root, "dir", before)
		Expect(sub).To(BeNil())
		Expect(errors.Is(err, ErrUnsafePath)).To(BeTrue())
	})

	It("rejects missing files and closed roots without staging partial targets", func() {
		root := testRoot()
		putFile(root, "file", "before")
		fileInfo, err := root.Lstat("file")
		Expect(err).NotTo(HaveOccurred())
		Expect(root.Remove("file")).To(Succeed())
		_, err = openChildRegular(root, "file", fileInfo)
		Expect(os.IsNotExist(err)).To(BeTrue())
		Expect(root.Mkdir("dir", 0o755)).To(Succeed())
		dirInfo, err := root.Lstat("dir")
		Expect(err).NotTo(HaveOccurred())
		Expect(root.Remove("dir")).To(Succeed())
		_, err = openChildDirectory(root, "dir", dirInfo)
		Expect(os.IsNotExist(err)).To(BeTrue())
		Expect(root.Close()).To(Succeed())
		_, err = targetInfo(root, "file", false)
		Expect(err).To(HaveOccurred())
		_, err = stageDirectory(root)
		Expect(err).To(HaveOccurred())
		_, err = replaceDirectory(root, "stage", "target", false, root.Rename)
		Expect(err).To(HaveOccurred())
		_, err = snapshotLocal(root, "demo", snapshotOptions{})
		Expect(err).To(HaveOccurred())
	})

	It("cleans up snapshots when temporary storage is unavailable", func() {
		root := testRoot()
		old, exists := os.LookupEnv("TMPDIR")
		Expect(os.Setenv("TMPDIR", filepath.Join(root.Name(), "missing"))).To(Succeed())
		DeferCleanup(func() {
			if exists {
				Expect(os.Setenv("TMPDIR", old)).To(Succeed())
			} else {
				Expect(os.Unsetenv("TMPDIR")).To(Succeed())
			}
		})
		_, err := newBuilder()
		Expect(os.IsNotExist(err)).To(BeTrue())
		_, err = snapshotLocal(root, "demo", snapshotOptions{})
		Expect(os.IsNotExist(err)).To(BeTrue())
	})

	It("propagates failed staging reads and writes instead of publishing partial content", func() {
		root := testRoot()
		err := writeFile(root, "failed", failedReader(), 0o644)
		Expect(err).To(MatchError(ContainSubstring("injected read failure")))
		putFile(root, "existing", "keep")
		err = writeFile(root, "existing", strings.NewReader("replace"), 0o644)
		Expect(os.IsExist(err)).To(BeTrue())
		Expect(getFile(root, "existing")).To(Equal("keep"))
		_, err = readFrontmatter(failedReader())
		Expect(errors.Is(err, ErrInvalidPackage)).To(BeTrue())
		b, err := newBuilder()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(b.p.Close()).To(Succeed()) })
		err = b.add("file", 0o644, failedReader())
		Expect(errors.Is(err, ErrInvalidPackage)).To(BeTrue())
		err = b.add("empty", os.ModeDir|0o755, failedReader())
		Expect(errors.Is(err, ErrInvalidPackage)).To(BeTrue())
		err = b.add("data", os.ModeDir|0o755, strings.NewReader("unexpected"))
		Expect(errors.Is(err, ErrInvalidPackage)).To(BeTrue())
	})

	It("refuses oversize streamed input even when size metadata would fit", func() {
		b, err := newBuilder()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(b.p.Close()).To(Succeed()) })
		b.size = MaxExpandedSize - 1
		err = b.add("file", 0o644, strings.NewReader("more than one byte"))
		Expect(errors.Is(err, ErrInvalidPackage)).To(BeTrue())
	})

	It("rejects conflicts in a staging tree without truncating existing files", func() {
		root := testRoot()
		p := &Package{entries: []entry{{name: "existing", mode: 0o644}}, snapshot: nil}
		putFile(root, "existing", "keep")
		Expect(p.write(root)).To(HaveOccurred())
		Expect(getFile(root, "existing")).To(Equal("keep"))
		p.entries = []entry{{name: "existing/child", mode: os.ModeDir | 0o755}}
		Expect(p.write(root)).To(HaveOccurred())
	})
})
