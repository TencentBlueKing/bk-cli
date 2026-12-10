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
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/skillpkg"
)

func snapshotFixtureGit(directory string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = directory
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
	}
	output, err := cmd.CombinedOutput()
	Expect(err).NotTo(HaveOccurred(), string(output))
	return strings.TrimSpace(string(output))
}

var _ = Describe("Git metadata exclusion from local snapshots", func() {
	It("gives independent checkouts of one root Skill commit a stable hash and unchanged install", func() {
		repo := localDir("repository")
		Expect(os.WriteFile(filepath.Join(repo, "resource.txt"), []byte("resource"), 0o644)).To(Succeed())
		snapshotFixtureGit(repo, "init", "--quiet", "--template=")
		snapshotFixtureGit(repo, "add", ".")
		snapshotFixtureGit(repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
			"commit", "--quiet", "-m", "root Skill")
		commit := snapshotFixtureGit(repo, "rev-parse", "HEAD")
		destination := tempDir()
		var hash string
		for i := 0; i < 2; i++ {
			checkout := tempDir()
			snapshotFixtureGit(checkout, "init", "--quiet", "--template=")
			snapshotFixtureGit(checkout, "-c", "protocol.file.allow=always", "fetch", "--quiet",
				"--depth=1", "--no-tags", "--", repo, commit)
			snapshotFixtureGit(checkout, "checkout", "--quiet", "--detach", commit, "--")
			Expect(snapshotFixtureGit(checkout, "rev-parse", "HEAD")).To(Equal(commit))
			// Guarantee distinct acquisition state without depending on clock resolution.
			Expect(os.WriteFile(filepath.Join(checkout, ".git", "acquisition-state"),
				[]byte(fmt.Sprint(i)), 0o600)).To(Succeed())
			p := openLocal(checkout)
			Expect(p.Files).To(Equal(2))
			if i == 0 {
				hash = p.Hash
			} else {
				Expect(p.Hash).To(Equal(hash))
			}
			result, err := p.Install(destination, false, "github:owner/repo", commit)
			Expect(err).NotTo(HaveOccurred())
			if i == 0 {
				Expect(result.Status).To(Equal("installed"))
			} else {
				Expect(result.Status).To(Equal("unchanged"))
			}
			_, err = os.Lstat(filepath.Join(result.Path, ".git"))
			Expect(os.IsNotExist(err)).To(BeTrue())
			Expect(readFile(filepath.Join(result.Path, "resource.txt"))).To(Equal("resource"))
		}
		worktree := tempDir()
		snapshotFixtureGit(repo, "worktree", "add", "--quiet", "--detach", worktree, commit)
		info, err := os.Lstat(filepath.Join(worktree, ".git"))
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Mode().IsRegular()).To(BeTrue())
		p := openLocal(worktree)
		Expect(p.Hash).To(Equal(hash))
		result, err := p.Install(destination, false, "github:owner/repo", commit)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal("unchanged"))
	})

	It("excludes .git directories and worktree files at every level before package limits and reads", func() {
		dir := localDir("source")
		baseline := openLocal(dir)
		Expect(os.MkdirAll(filepath.Join(dir, ".git", "objects"), 0o700)).To(Succeed())
		for i := 0; i <= skillpkg.MaxFiles; i++ {
			Expect(
				os.WriteFile(filepath.Join(dir, ".git", "objects", fmt.Sprint(i)), nil, 0o600),
			).To(
				Succeed(),
			)
		}
		large, err := os.Create(filepath.Join(dir, ".git", "large"))
		Expect(err).NotTo(HaveOccurred())
		Expect(large.Truncate(skillpkg.MaxExpandedSize + 1)).To(Succeed())
		Expect(large.Close()).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(dir, "nested", ".git"), 0o700)).To(Succeed())
		Expect(
			os.WriteFile(filepath.Join(dir, "nested", "resource.txt"), []byte("nested"), 0o644),
		).To(
			Succeed(),
		)
		Expect(os.WriteFile(filepath.Join(dir, "nested", ".git", "bad:name"), nil, 0o600)).To(Succeed())
		Expect(os.Mkdir(filepath.Join(dir, "worktree"), 0o700)).To(Succeed())
		Expect(
			os.WriteFile(filepath.Join(dir, "worktree", "resource.txt"), []byte("worktree"), 0o644),
		).To(
			Succeed(),
		)
		gitFile, err := os.Create(filepath.Join(dir, "worktree", ".git"))
		Expect(err).NotTo(HaveOccurred())
		Expect(gitFile.Truncate(skillpkg.MaxExpandedSize + 1)).To(Succeed())
		Expect(gitFile.Close()).To(Succeed())
		p := openLocal(dir)
		Expect(p.Files).To(Equal(baseline.Files + 2))
		result, err := p.Extract(tempDir(), false)
		Expect(err).NotTo(HaveOccurred())
		for _, relative := range []string{".git", "nested/.git", "worktree/.git"} {
			_, err := os.Lstat(filepath.Join(result.Path, relative))
			Expect(os.IsNotExist(err)).To(BeTrue())
		}
		Expect(readFile(filepath.Join(result.Path, "nested", "resource.txt"))).To(Equal("nested"))
		Expect(readFile(filepath.Join(result.Path, "worktree", "resource.txt"))).To(Equal("worktree"))
		Expect(os.RemoveAll(filepath.Join(dir, ".git"))).To(Succeed())
		gitFile, err = os.Create(filepath.Join(dir, ".git"))
		Expect(err).NotTo(HaveOccurred())
		Expect(gitFile.Truncate(skillpkg.MaxExpandedSize + 1)).To(Succeed())
		Expect(gitFile.Close()).To(Succeed())
		Expect(openLocal(dir).Hash).To(Equal(p.Hash))
	})
})
