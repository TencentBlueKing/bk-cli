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

package skillpkg_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/skillpkg"
)

type zipEntry struct {
	name string
	body string
	mode fs.FileMode
}

const skillDoc = "---\nname: demo\ndescription: Example skill\n---\n# Demo\n"

func tempDir() string {
	dir, err := os.MkdirTemp("", "skillpkg-test-")
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(func() { Expect(os.RemoveAll(dir)).To(Succeed()) })
	resolved, err := filepath.EvalSymlinks(dir)
	Expect(err).NotTo(HaveOccurred())
	return resolved
}

func writeZip(entries ...zipEntry) string {
	filename := filepath.Join(tempDir(), "package.zip")
	f, err := os.Create(filename)
	Expect(err).NotTo(HaveOccurred())
	w := zip.NewWriter(f)
	for _, entry := range entries {
		h := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		mode := entry.mode
		if mode == 0 {
			mode = 0o644
		}
		h.SetMode(mode)
		out, err := w.CreateHeader(h)
		Expect(err).NotTo(HaveOccurred())
		_, err = out.Write([]byte(entry.body))
		Expect(err).NotTo(HaveOccurred())
	}
	Expect(w.Close()).To(Succeed())
	Expect(f.Close()).To(Succeed())
	return filename
}

func openZip(filename string) *skillpkg.Package {
	p, err := skillpkg.OpenZip(filename)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(func() { Expect(p.Close()).To(Succeed()) })
	return p
}

func readFile(filename string) string {
	b, err := os.ReadFile(filename)
	Expect(err).NotTo(HaveOccurred())
	return string(b)
}

var _ = Describe("Skill package installation", func() {
	It("extracts every resource and executable, then replaces the entire old version", func() {
		p := openZip(writeZip(
			zipEntry{name: "demo/SKILL.md", body: skillDoc},
			zipEntry{name: "demo/references/api.md", body: "reference"},
			zipEntry{name: "demo/scripts/run.sh", body: "#!/bin/sh\nexit 0\n", mode: 0o4755},
			zipEntry{name: "demo/assets/", mode: fs.ModeDir | 0o777},
		))
		dir := tempDir()
		result, err := p.Extract(dir, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Name).To(Equal("demo"))
		Expect(result.Files).To(Equal(3))
		Expect(result.Hash).To(Equal(p.Hash))
		Expect(result.Path).To(Equal(filepath.Join(dir, "demo")))
		Expect(result.Overwritten).To(BeFalse())
		Expect(readFile(filepath.Join(result.Path, "references/api.md"))).To(Equal("reference"))
		info, err := os.Stat(filepath.Join(result.Path, "scripts/run.sh"))
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Mode()).To(Equal(fs.FileMode(0o755)))
		Expect(os.WriteFile(filepath.Join(result.Path, "stale"), []byte("old"), 0o644)).To(Succeed())
		_, err = p.Extract(dir, false)
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
		result, err = p.Extract(dir, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Overwritten).To(BeTrue())
		_, err = os.Lstat(filepath.Join(result.Path, "stale"))
		Expect(os.IsNotExist(err)).To(BeTrue())
		_, err = os.Lstat(filepath.Join(result.Path, ".bk-cli-install.json"))
		Expect(os.IsNotExist(err)).To(BeTrue())
	})

	DescribeTable("rejects unsafe archive entries before touching a destination",
		func(entry zipEntry) {
			_, err := skillpkg.OpenZip(writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc}, entry))
			Expect(errors.Is(err, skillpkg.ErrInvalidPackage)).To(BeTrue(), "%v", err)
		},
		Entry("traversal", zipEntry{name: "demo/../escape"}),
		Entry("internal traversal", zipEntry{name: "demo/references/../escape"}),
		Entry("absolute", zipEntry{name: "/demo/escape"}),
		Entry("drive", zipEntry{name: "C:/escape"}),
		Entry("backslash", zipEntry{name: "demo\\escape"}),
		Entry("symlink", zipEntry{name: "demo/link", body: "outside", mode: fs.ModeSymlink | 0o777}),
		Entry("fifo", zipEntry{name: "demo/pipe", mode: fs.ModeNamedPipe | 0o644}),
		Entry("duplicate", zipEntry{name: "demo/SKILL.md", body: skillDoc}),
		Entry("another root", zipEntry{name: "other/file"}),
		Entry("reserved metadata", zipEntry{name: "demo/.bk-cli-install.json", body: "{}"}),
	)

	It("detects local modification and provenance conflicts before replacing an install", func() {
		p := openZip(writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc}))
		dir := tempDir()
		result, err := p.Install(dir, false, "market:p_demo", "1.0.0")
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal("installed"))
		result, err = p.Install(dir, false, "market:p_demo", "1.0.0")
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal("unchanged"))
		_, err = p.Install(dir, false, "local:demo", "1.0.0")
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
		Expect(
			os.WriteFile(filepath.Join(dir, "demo/SKILL.md"), []byte(skillDoc+"local edit"), 0o644),
		).To(
			Succeed(),
		)
		_, err = p.Install(dir, false, "market:p_demo", "1.0.0")
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
		Expect(readFile(filepath.Join(dir, "demo/SKILL.md"))).To(ContainSubstring("local edit"))
		result, err = p.Install(dir, true, "market:p_demo", "1.0.0")
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Overwritten).To(BeTrue())
		Expect(result.Status).To(Equal("installed"))
	})

	DescribeTable("hashes installed .git contents when checking for unchanged packages", func(relative string) {
		p := openZip(writeZip(
			zipEntry{name: "demo/SKILL.md", body: skillDoc},
			zipEntry{name: "demo/" + relative, body: "original"},
		))
		dir := tempDir()
		result, err := p.Install(dir, false, "local:package.zip", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal("installed"))
		result, err = p.Install(dir, false, "local:package.zip", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal("unchanged"))
		Expect(os.WriteFile(filepath.Join(result.Path, relative), []byte("edited"), 0o644)).To(Succeed())
		_, err = p.Install(dir, false, "local:package.zip", "")
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
		Expect(readFile(filepath.Join(result.Path, relative))).To(Equal("edited"))
	},
		Entry("root Git directory", ".git/config"),
		Entry("nested Git directory", "nested/.git/config"),
		Entry("worktree file", ".git"),
	)

	DescribeTable("detects added .git content in an installed target", func(relative string) {
		p := openZip(writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc}))
		dir := tempDir()
		result, err := p.Install(dir, false, "local:package.zip", "")
		Expect(err).NotTo(HaveOccurred())
		filename := filepath.Join(result.Path, relative)
		Expect(os.MkdirAll(filepath.Dir(filename), 0o755)).To(Succeed())
		Expect(os.WriteFile(filename, []byte("local addition"), 0o644)).To(Succeed())
		_, err = p.Install(dir, false, "local:package.zip", "")
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
		Expect(readFile(filename)).To(Equal("local addition"))
	},
		Entry("root Git directory", ".git/added"),
		Entry("nested Git directory", "nested/.git/added"),
		Entry("worktree file", ".git"),
	)
})

func localDir(name string) string {
	dir := filepath.Join(tempDir(), name)
	Expect(os.Mkdir(dir, 0o755)).To(Succeed())
	Expect(os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillDoc), 0o644)).To(Succeed())
	return dir
}

func openLocal(dir string) *skillpkg.Package {
	p, err := skillpkg.OpenLocal(dir)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(func() { Expect(p.Close()).To(Succeed()) })
	return p
}

func assertInvalid(filename string) {
	p, err := skillpkg.OpenZip(filename)
	if p != nil {
		Expect(p.Close()).To(Succeed())
	}
	Expect(errors.Is(err, skillpkg.ErrInvalidPackage)).To(BeTrue(), "%v", err)
}

// Patch a central-directory field to test forged sizes, methods and checksums
// without allocating a bomb's advertised payload.
func patchZip(filename string, offset int, value uint32) {
	data, err := os.ReadFile(filename)
	Expect(err).NotTo(HaveOccurred())
	index := bytes.Index(data, []byte{'P', 'K', 1, 2})
	Expect(index).To(BeNumerically(">=", 0))
	binary.LittleEndian.PutUint32(data[index+offset:], value)
	Expect(os.WriteFile(filename, data, 0o644)).To(Succeed())
}

var _ = Describe("Complete package validation", func() {
	DescribeTable("rejects malformed package layouts", func(entries []zipEntry) {
		assertInvalid(writeZip(entries...))
	},
		Entry("empty archive", []zipEntry{}),
		Entry("missing skill", []zipEntry{{name: "demo/reference.md"}}),
		Entry("skill directory", []zipEntry{{name: "demo/SKILL.md/", mode: fs.ModeDir | 0o755}}),
		Entry("top file", []zipEntry{{name: "demo", body: skillDoc}}),
		Entry("root skill", []zipEntry{{name: "SKILL.md", body: skillDoc}}),
		Entry("duplicate directory", []zipEntry{
			{name: "demo/", mode: fs.ModeDir | 0o755}, {name: "demo/", mode: fs.ModeDir | 0o755},
		}),
		Entry("file then directory", []zipEntry{
			{name: "demo/SKILL.md", body: skillDoc}, {name: "demo/a"}, {name: "demo/a/b"},
		}),
		Entry("directory then file", []zipEntry{
			{name: "demo/SKILL.md", body: skillDoc}, {name: "demo/a/b"}, {name: "demo/a"},
		}),
		Entry("case conflict", []zipEntry{
			{name: "demo/SKILL.md", body: skillDoc}, {name: "demo/A"}, {name: "demo/a"},
		}),
		Entry("case ancestor conflict", []zipEntry{
			{name: "demo/SKILL.md", body: skillDoc}, {name: "demo/A/x"}, {name: "demo/a/y"},
		}),
	)

	DescribeTable("rejects ambiguous and cross-platform paths", func(name string) {
		assertInvalid(writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc}, zipEntry{name: name}))
	},
		Entry("empty", ""), Entry("dot", "demo/./a"), Entry("empty segment", "demo//a"),
		Entry("trailing slash repeated", "demo/a//"), Entry("colon stream", "demo/file:stream"),
		Entry("UNC", "//server/share"), Entry("drive relative", "C:escape"),
		Entry("control", "demo/a\x00b"), Entry("space suffix", "demo/a "),
		Entry("dot suffix", "demo/a."), Entry("device", "demo/NUL.txt"),
		Entry("COM device", "demo/COM1"), Entry("LPT device", "demo/LPT9.log"),
		Entry("nested metadata", "demo/assets/.bk-cli-install.json"),
		Entry("metadata case", "demo/.BK-CLI-INSTALL.JSON"),
	)

	DescribeTable("validates frontmatter", func(body string) {
		assertInvalid(writeZip(zipEntry{name: "demo/SKILL.md", body: body}))
	},
		Entry("missing", "# Demo"), Entry("unclosed", "---\nname: demo\ndescription: x"),
		Entry("invalid YAML", "---\nname: [\ndescription: x\n---\n"),
		Entry("mismatch", "---\nname: other\ndescription: x\n---\n"),
		Entry("numeric name", "---\nname: 12\ndescription: x\n---\n"),
		Entry("empty description", "---\nname: demo\ndescription: ' '\n---\n"),
		Entry("numeric description", "---\nname: demo\ndescription: 12\n---\n"),
		Entry("unsafe name", "---\nname: ../demo\ndescription: x\n---\n"),
		Entry("duplicate key", "---\nname: demo\nname: demo\ndescription: x\n---\n"),
		Entry("missing name", "---\ndescription: x\n---\n"),
		Entry("missing description", "---\nname: demo\n---\n"),
	)

	It("accepts CRLF, multiline descriptions and a closing delimiter at EOF", func() {
		for _, body := range []string{
			strings.ReplaceAll(skillDoc, "\n", "\r\n"),
			"---\nname: demo\ndescription: |\n  One\n  Two\n---\n",
			"---\nname: demo\ndescription: example\n---",
		} {
			Expect(openZip(writeZip(zipEntry{name: "demo/SKILL.md", body: body})).Name).To(Equal("demo"))
		}
	})

	It("checks checksums and unsupported compression methods", func() {
		filename := writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc})
		patchZip(filename, 16, 0)
		assertInvalid(filename)
		filename = writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc})
		patchZip(filename, 10, 99)
		assertInvalid(filename)
	})

	It("checks download and forged compressed/expanded size limits", func() {
		filename := filepath.Join(tempDir(), "oversized.zip")
		f, err := os.Create(filename)
		Expect(err).NotTo(HaveOccurred())
		Expect(f.Truncate(skillpkg.MaxDownloadSize + 1)).To(Succeed())
		Expect(f.Close()).To(Succeed())
		assertInvalid(filename)
		for _, field := range []int{20, 24} {
			filename = writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc})
			patchZip(filename, field, ^uint32(0))
			assertInvalid(filename)
		}
	})

	It("rejects excessive archive entries and expanded directory paths", func() {
		entries := []zipEntry{{name: "demo/SKILL.md", body: skillDoc}}
		for i := 0; i < skillpkg.MaxFiles; i++ {
			entries = append(entries, zipEntry{name: fmt.Sprintf("demo/file-%d", i)})
		}
		assertInvalid(writeZip(entries...))
		entries = []zipEntry{{name: "demo/SKILL.md", body: skillDoc}}
		for i := 0; i < skillpkg.MaxFiles/2+1; i++ {
			entries = append(entries, zipEntry{name: fmt.Sprintf("demo/dir-%d/file", i)})
		}
		assertInvalid(writeZip(entries...))
	})

	It("limits actual expanded data, including highly compressed zip bombs", func() {
		filename := filepath.Join(tempDir(), "bomb.zip")
		f, err := os.Create(filename)
		Expect(err).NotTo(HaveOccurred())
		w := zip.NewWriter(f)
		out, err := w.Create("demo/SKILL.md")
		Expect(err).NotTo(HaveOccurred())
		_, err = io.WriteString(out, skillDoc)
		Expect(err).NotTo(HaveOccurred())
		out, err = w.Create("demo/bomb")
		Expect(err).NotTo(HaveOccurred())
		block := make([]byte, 1<<20)
		for i := int64(0); i <= skillpkg.MaxExpandedSize>>20; i++ {
			_, err = out.Write(block)
			Expect(err).NotTo(HaveOccurred())
		}
		Expect(w.Close()).To(Succeed())
		Expect(f.Close()).To(Succeed())
		assertInvalid(filename)
	})

	It("keeps the existing target untouched when validation fails", func() {
		dir := tempDir()
		Expect(os.Mkdir(filepath.Join(dir, "demo"), 0o755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "demo/old"), []byte("keep"), 0o644)).To(Succeed())
		assertInvalid(
			writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc}, zipEntry{name: "demo/../escape"}),
		)
		Expect(readFile(filepath.Join(dir, "demo/old"))).To(Equal("keep"))
		entries, err := os.ReadDir(dir)
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(HaveLen(1))
	})
})

var _ = Describe("Local snapshots and provenance", func() {
	It("uses frontmatter name in a renamed directory and copies all resources", func() {
		dir := localDir("downloaded")
		Expect(os.MkdirAll(filepath.Join(dir, "references"), 0o755)).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(dir, "scripts"), 0o755)).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(dir, "assets/empty"), 0o755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "references/api.md"), []byte("reference"), 0o600)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "scripts/run"), []byte("do not execute"), 0o711)).To(Succeed())
		p := openLocal(dir)
		Expect(p.Name).To(Equal("demo"))
		Expect(p.Files).To(Equal(3))
		result, err := p.Install(tempDir(), false, "local:downloaded", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(filepath.Base(result.Path)).To(Equal("demo"))
		Expect(readFile(filepath.Join(result.Path, "scripts/run"))).To(Equal("do not execute"))
		info, err := os.Stat(filepath.Join(result.Path, "assets/empty"))
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Mode().Perm()).To(Equal(fs.FileMode(0o755)))
		Expect(openLocal(result.Path).Hash).To(Equal(p.Hash))
	})

	It("hashes contents and paths deterministically, including executable bits and empty directories", func() {
		plain := []zipEntry{{name: "demo/SKILL.md", body: skillDoc}, {name: "demo/script", body: "abc"}}
		p := openZip(writeZip(plain...))
		reverse := openZip(writeZip(plain[1], plain[0], zipEntry{name: "demo/", mode: fs.ModeDir | 0o755}))
		Expect(reverse.Hash).To(Equal(p.Hash))
		changed := append([]zipEntry(nil), plain...)
		changed[1].mode = 0o755
		Expect(openZip(writeZip(changed...)).Hash).NotTo(Equal(p.Hash))
		changed[1].mode = 0o600
		Expect(openZip(writeZip(changed...)).Hash).To(Equal(p.Hash))
		changed[1].body = "abd"
		Expect(openZip(writeZip(changed...)).Hash).NotTo(Equal(p.Hash))
		changed[1].body = "abc"
		changed[1].name = "demo/renamed"
		Expect(openZip(writeZip(changed...)).Hash).NotTo(Equal(p.Hash))
		empty := append(plain, zipEntry{name: "demo/empty/", mode: fs.ModeDir | 0o755})
		Expect(openZip(writeZip(empty...)).Hash).NotTo(Equal(p.Hash))
		extracted, err := p.Extract(tempDir(), false)
		Expect(err).NotTo(HaveOccurred())
		Expect(openLocal(extracted.Path).Hash).To(Equal(p.Hash))
	})

	It("snapshots sources before later edits, removals or replacement", func() {
		source := localDir("downloaded")
		p := openLocal(source)
		Expect(os.RemoveAll(source)).To(Succeed())
		result, err := p.Extract(tempDir(), false)
		Expect(err).NotTo(HaveOccurred())
		Expect(readFile(filepath.Join(result.Path, "SKILL.md"))).To(Equal(skillDoc))
		zipPath := writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc})
		z := openZip(zipPath)
		Expect(os.WriteFile(zipPath, []byte("corrupted"), 0o644)).To(Succeed())
		_, err = z.Extract(tempDir(), false)
		Expect(err).NotTo(HaveOccurred())
	})

	It("requires force for version changes, untracked targets and extra files", func() {
		p := openZip(writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc}))
		dir := tempDir()
		_, err := p.Extract(dir, false)
		Expect(err).NotTo(HaveOccurred())
		_, err = p.Install(dir, false, "market:p_demo", "1")
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
		_, err = p.Install(dir, true, "market:p_demo", "1")
		Expect(err).NotTo(HaveOccurred())
		_, err = p.Install(dir, false, "market:p_demo", "2")
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
		Expect(os.WriteFile(filepath.Join(dir, "demo/extra"), []byte("local"), 0o644)).To(Succeed())
		_, err = p.Install(dir, false, "market:p_demo", "1")
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
		modified := openLocal(filepath.Join(dir, "demo"))
		Expect(modified.Hash).NotTo(Equal(p.Hash))
		copied, err := modified.Install(tempDir(), false, "local:modified", "local")
		Expect(err).NotTo(HaveOccurred())
		Expect(readFile(filepath.Join(copied.Path, "extra"))).To(Equal("local"))
	})

	It("records complete metadata and rejects malformed or forged records", func() {
		p := openZip(writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc}))
		dir := tempDir()
		result, err := p.Install(dir, false, "market:p_demo", "1")
		Expect(err).NotTo(HaveOccurred())
		filename := filepath.Join(result.Path, skillpkg.MetadataFilename)
		original := readFile(filename)
		var metadata skillpkg.Metadata
		Expect(json.Unmarshal([]byte(original), &metadata)).To(Succeed())
		Expect(metadata).To(Equal(skillpkg.Metadata{
			Source:  "market:p_demo",
			Version: "1",
			Name:    "demo",
			Hash:    p.Hash,
			Target:  result.Path,
			Mode:    "install",
		}))
		for _, content := range []string{"{", "{}", original + "{}", strings.Repeat(" ", 65537), strings.Replace(original, p.Hash, strings.Repeat("z", 64), 1)} {
			Expect(os.WriteFile(filename, []byte(content), 0o644)).To(Succeed())
			_, err = p.Install(dir, false, "market:p_demo", "1")
			Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
			_, err = skillpkg.OpenLocal(result.Path)
			Expect(errors.Is(err, skillpkg.ErrInvalidPackage)).To(BeTrue())
		}
		metadata.Hash = strings.Repeat("0", 64)
		forged, err := json.Marshal(metadata)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(filename, forged, 0o644)).To(Succeed())
		_, err = p.Install(dir, false, "market:p_demo", "1")
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
	})

	It("detects executable-bit and deleted-file modifications", func() {
		p := openZip(
			writeZip(
				zipEntry{name: "demo/SKILL.md", body: skillDoc},
				zipEntry{name: "demo/script", body: "exit"},
			),
		)
		dir := tempDir()
		_, err := p.Install(dir, false, "market:p_demo", "1")
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Chmod(filepath.Join(dir, "demo/script"), 0o755)).To(Succeed())
		_, err = p.Install(dir, false, "market:p_demo", "1")
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
		Expect(os.Remove(filepath.Join(dir, "demo/script"))).To(Succeed())
		_, err = p.Install(dir, false, "market:p_demo", "1")
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
	})

	It("rejects local symlinks, unsafe filenames and size/file limits", func() {
		dir := localDir("downloaded")
		outside := filepath.Join(tempDir(), "outside")
		Expect(os.WriteFile(outside, []byte("outside"), 0o644)).To(Succeed())
		Expect(os.Symlink(outside, filepath.Join(dir, "link"))).To(Succeed())
		_, err := skillpkg.OpenLocal(dir)
		Expect(errors.Is(err, skillpkg.ErrInvalidPackage)).To(BeTrue())
		Expect(os.Remove(filepath.Join(dir, "link"))).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "bad:name"), nil, 0o644)).To(Succeed())
		_, err = skillpkg.OpenLocal(dir)
		Expect(errors.Is(err, skillpkg.ErrInvalidPackage)).To(BeTrue())
		Expect(os.Remove(filepath.Join(dir, "bad:name"))).To(Succeed())
		large, err := os.Create(filepath.Join(dir, "large"))
		Expect(err).NotTo(HaveOccurred())
		Expect(large.Truncate(skillpkg.MaxExpandedSize + 1)).To(Succeed())
		Expect(large.Close()).To(Succeed())
		_, err = skillpkg.OpenLocal(dir)
		Expect(errors.Is(err, skillpkg.ErrInvalidPackage)).To(BeTrue())
		Expect(os.Remove(filepath.Join(dir, "large"))).To(Succeed())
		for i := 0; i < skillpkg.MaxFiles; i++ {
			Expect(os.WriteFile(filepath.Join(dir, fmt.Sprint(i)), nil, 0o644)).To(Succeed())
		}
		_, err = skillpkg.OpenLocal(dir)
		Expect(errors.Is(err, skillpkg.ErrInvalidPackage)).To(BeTrue())
	})
})

var _ = Describe("Filesystem boundaries and zip saves", func() {
	It("expands quoted home paths and rejects unsupported or missing homes", func() {
		home := tempDir()
		old, exists := os.LookupEnv("HOME")
		Expect(os.Setenv("HOME", home)).To(Succeed())
		DeferCleanup(func() {
			if exists {
				Expect(os.Setenv("HOME", old)).To(Succeed())
			} else {
				Expect(os.Unsetenv("HOME")).To(Succeed())
			}
		})
		Expect(skillpkg.ExpandPath("~/skills")).To(Equal(filepath.Join(home, "skills")))
		Expect(skillpkg.ExpandPath("~")).To(Equal(home))
		absolute, err := skillpkg.ExpandPath("./relative")
		Expect(err).NotTo(HaveOccurred())
		Expect(filepath.IsAbs(absolute)).To(BeTrue())
		_, err = skillpkg.ExpandPath("")
		Expect(errors.Is(err, skillpkg.ErrUnsafePath)).To(BeTrue())
		_, err = skillpkg.ExpandPath("~another/skills")
		Expect(errors.Is(err, skillpkg.ErrUnsafePath)).To(BeTrue())
		Expect(os.Unsetenv("HOME")).To(Succeed())
		_, err = skillpkg.ExpandPath("~/skills")
		Expect(err).To(HaveOccurred())
	})

	It("preflights without writing and atomically saves/replaces full zip files", func() {
		source := writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc})
		dir := tempDir()
		dest := filepath.Join(dir, "nested/skill.zip")
		Expect(skillpkg.CheckTarget(dest, false)).To(Succeed())
		_, err := os.Stat(filepath.Dir(dest))
		Expect(os.IsNotExist(err)).To(BeTrue())
		overwritten, err := skillpkg.SaveZip(source, dest, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(overwritten).To(BeFalse())
		Expect(readFile(dest)).To(Equal(readFile(source)))
		Expect(errors.Is(skillpkg.CheckTarget(dest, false), skillpkg.ErrTargetExists)).To(BeTrue())
		Expect(skillpkg.CheckTarget(dest, true)).To(Succeed())
		_, err = skillpkg.SaveZip(source, dest, false)
		Expect(errors.Is(err, skillpkg.ErrTargetExists)).To(BeTrue())
		Expect(os.WriteFile(dest, []byte("stale"), 0o644)).To(Succeed())
		overwritten, err = skillpkg.SaveZip(source, dest, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(overwritten).To(BeTrue())
		Expect(readFile(dest)).To(Equal(readFile(source)))
		entries, err := os.ReadDir(filepath.Dir(dest))
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(HaveLen(1))
	})

	It("allows existing directory symlinks while rejecting final file and package links", func() {
		dir := tempDir()
		outside := tempDir()
		link := filepath.Join(dir, "link")
		Expect(os.Symlink(outside, link)).To(Succeed())
		source := writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc})
		p := openZip(source)
		Expect(skillpkg.CheckTarget(filepath.Join(link, "skill.zip"), false)).To(Succeed())
		_, err := skillpkg.SaveZip(source, filepath.Join(link, "skill.zip"), false)
		Expect(err).NotTo(HaveOccurred())
		for _, force := range []bool{false, true} {
			result, err := p.Extract(filepath.Join(link, "nested"), force)
			Expect(err).NotTo(HaveOccurred())
			Expect(openLocal(result.Path).Hash).To(Equal(p.Hash))
			Expect(os.Symlink(outside, filepath.Join(dir, "demo"))).To(Succeed())
			_, err = p.Extract(dir, force)
			Expect(errors.Is(err, skillpkg.ErrUnsafePath)).To(BeTrue())
			Expect(os.Remove(filepath.Join(dir, "demo"))).To(Succeed())
		}
		Expect(os.Symlink(source, filepath.Join(dir, "file.zip"))).To(Succeed())
		Expect(
			errors.Is(skillpkg.CheckTarget(filepath.Join(dir, "file.zip"), true), skillpkg.ErrUnsafePath),
		).To(
			BeTrue(),
		)
		_, err = skillpkg.OpenZip(filepath.Join(dir, "file.zip"))
		Expect(errors.Is(err, skillpkg.ErrUnsafePath)).To(BeTrue())
		linkedSource := filepath.Join(dir, "linked-source")
		Expect(os.Symlink(filepath.Join(outside, "nested", "demo"), linkedSource)).To(Succeed())
		Expect(openLocal(linkedSource).Hash).To(Equal(p.Hash))
	})

	It("rejects broken symlinks, directories and non-directory parents", func() {
		dir := tempDir()
		link := filepath.Join(dir, "broken")
		Expect(os.Symlink(filepath.Join(dir, "missing"), link)).To(Succeed())
		Expect(errors.Is(skillpkg.CheckTarget(link, true), skillpkg.ErrUnsafePath)).To(BeTrue())
		Expect(errors.Is(skillpkg.CheckTarget(dir, true), skillpkg.ErrUnsafePath)).To(BeTrue())
		Expect(errors.Is(skillpkg.CheckTarget("/", true), skillpkg.ErrUnsafePath)).To(BeTrue())
		Expect(os.WriteFile(filepath.Join(dir, "file"), nil, 0o644)).To(Succeed())
		Expect(
			errors.Is(skillpkg.CheckTarget(filepath.Join(dir, "file/child"), true), skillpkg.ErrUnsafePath),
		).To(
			BeTrue(),
		)
		p := openZip(writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc}))
		Expect(os.WriteFile(filepath.Join(dir, "demo"), []byte("keep"), 0o644)).To(Succeed())
		_, err := p.Extract(dir, true)
		Expect(errors.Is(err, skillpkg.ErrUnsafePath)).To(BeTrue())
		Expect(readFile(filepath.Join(dir, "demo"))).To(Equal("keep"))
	})

	It("keeps old zip and missing parent untouched for oversized or missing source", func() {
		dir := tempDir()
		destination := filepath.Join(dir, "old.zip")
		Expect(os.WriteFile(destination, []byte("keep"), 0o644)).To(Succeed())
		source := filepath.Join(dir, "large.zip")
		f, err := os.Create(source)
		Expect(err).NotTo(HaveOccurred())
		Expect(f.Truncate(skillpkg.MaxDownloadSize + 1)).To(Succeed())
		Expect(f.Close()).To(Succeed())
		_, err = skillpkg.SaveZip(source, destination, true)
		Expect(errors.Is(err, skillpkg.ErrInvalidPackage)).To(BeTrue())
		Expect(readFile(destination)).To(Equal("keep"))
		_, err = skillpkg.SaveZip(filepath.Join(dir, "missing"), filepath.Join(dir, "new/file.zip"), false)
		Expect(os.IsNotExist(err)).To(BeTrue())
		_, err = os.Stat(filepath.Join(dir, "new"))
		Expect(os.IsNotExist(err)).To(BeTrue())
	})

	It("rejects invalid arguments and operations after Close", func() {
		p := openZip(writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc}))
		_, err := p.Install(tempDir(), false, " ", "")
		Expect(err).To(HaveOccurred())
		_, err = p.Extract("", false)
		Expect(errors.Is(err, skillpkg.ErrUnsafePath)).To(BeTrue())
		Expect(skillpkg.CheckTarget("", false)).To(HaveOccurred())
		_, err = skillpkg.OpenLocal("")
		Expect(err).To(HaveOccurred())
		_, err = skillpkg.OpenLocal(filepath.Join(tempDir(), "missing"))
		Expect(os.IsNotExist(err)).To(BeTrue())
		_, err = skillpkg.OpenZip("")
		Expect(err).To(HaveOccurred())
		_, err = skillpkg.OpenZip(filepath.Join(tempDir(), "missing"))
		Expect(os.IsNotExist(err)).To(BeTrue())
		filename := filepath.Join(tempDir(), "broken.zip")
		Expect(os.WriteFile(filename, []byte("not a zip"), 0o644)).To(Succeed())
		assertInvalid(filename)
		Expect(p.Close()).To(Succeed())
		Expect(p.Close()).To(Succeed())
		_, err = p.Extract(tempDir(), true)
		Expect(errors.Is(err, os.ErrClosed)).To(BeTrue())
	})
})

var _ = Describe("Directory preflight", func() {
	It("rejects malformed paths and directory link loops without changing the source", func() {
		Expect(errors.Is(skillpkg.CheckDirectory(""), skillpkg.ErrUnsafePath)).To(BeTrue())
		Expect(skillpkg.CheckDirectory(filepath.Join(tempDir(), "bad\x00path"))).To(HaveOccurred())
		dir := tempDir()
		first := filepath.Join(dir, "first")
		second := filepath.Join(dir, "second")
		Expect(os.Symlink(second, first)).To(Succeed())
		Expect(os.Symlink(first, second)).To(Succeed())
		Expect(skillpkg.CheckDirectory(first)).To(HaveOccurred())
		_, err := skillpkg.OpenLocal(first)
		Expect(err).To(HaveOccurred())
		_, err = skillpkg.OpenLocal(filepath.Join(dir, "bad\x00path"))
		Expect(err).To(HaveOccurred())
		p := openZip(writeZip(zipEntry{name: "demo/SKILL.md", body: skillDoc}))
		_, err = p.Extract(first, false)
		Expect(err).To(HaveOccurred())
		Expect(os.Readlink(first)).To(Equal(second))
	})

	It("accepts missing children and existing links without creating directories", func() {
		parent := tempDir()
		link := filepath.Join(tempDir(), "link")
		Expect(os.Symlink(parent, link)).To(Succeed())
		missing := filepath.Join(link, "missing", "child")
		Expect(skillpkg.CheckDirectory(missing)).To(Succeed())
		_, err := os.Stat(filepath.Join(parent, "missing"))
		Expect(os.IsNotExist(err)).To(BeTrue())
		GinkgoT().Setenv("HOME", parent)
		home, err := os.UserHomeDir()
		Expect(err).NotTo(HaveOccurred())
		expanded, err := skillpkg.ExpandPath("~" + string(filepath.Separator) + "skills")
		Expect(err).NotTo(HaveOccurred())
		Expect(expanded).To(Equal(filepath.Join(home, "skills")))
	})
	It("rejects broken links and file ancestors with specific input errors", func() {
		dir := tempDir()
		broken := filepath.Join(dir, "broken")
		Expect(os.Symlink("absent", broken)).To(Succeed())
		err := skillpkg.CheckDirectory(filepath.Join(broken, "child"))
		Expect(errors.Is(err, skillpkg.ErrUnsafePath)).To(BeTrue())
		Expect(err.Error()).To(ContainSubstring("broken directory symlink"))
		file := filepath.Join(dir, "plain")
		Expect(os.WriteFile(file, []byte("keep"), 0o600)).To(Succeed())
		err = skillpkg.CheckDirectory(filepath.Join(file, "child"))
		Expect(errors.Is(err, skillpkg.ErrUnsafePath)).To(BeTrue())
		Expect(err.Error()).To(ContainSubstring("non-directory component"))
		Expect(os.ReadFile(file)).To(Equal([]byte("keep")))
	})
})
