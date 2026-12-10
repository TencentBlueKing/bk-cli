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
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/internal/skillpkg"
)

func fixtureGit(directory string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = directory
	cmd.Env = gitEnvironment(true)
	output, err := cmd.CombinedOutput()
	Expect(err).NotTo(HaveOccurred(), string(output))
	return strings.TrimSpace(string(output))
}

func localGitFixture() (string, string) {
	repo := sourceTestDir()
	fixtureGit(repo, "init", "--quiet", "--initial-branch=main", "--template=")
	writeSkill(repo, "packages/tool", "---\nname: tool\n---\n# Skill")
	writeSkill(repo, "skills/packages/tool", "---\nname: short-branch-tool\n---\n# Skill")
	Expect(
		os.WriteFile(filepath.Join(repo, ".gitattributes"), []byte("*.md filter=untrusted\n"), 0o600),
	).To(
		Succeed(),
	)
	fixtureGit(repo, "add", ".")
	fixtureGit(
		repo,
		"-c",
		"user.name=Fixture",
		"-c",
		"user.email=fixture@example.invalid",
		"commit",
		"--quiet",
		"-m",
		"fixture",
	)
	// A tag and branch can share a prefix; two branch refs cannot.
	fixtureGit(repo, "tag", "feature")
	fixtureGit(repo, "branch", "feature/skills")
	fixtureGit(
		repo,
		"-c",
		"user.name=Fixture",
		"-c",
		"user.email=fixture@example.invalid",
		"tag",
		"-a",
		"v1",
		"-m",
		"release",
	)
	return repo, fixtureGit(repo, "rev-parse", "HEAD")
}

// Only the network boundary is replaced. Init, fetch, checkout, and rev-parse
// still use installed Git, with exactly the production action arguments.
func fixtureRunner(repo string, calls *[][]string) gitRunner {
	return func(ctx context.Context, directory string, isolated bool, args ...string) (string, error) {
		*calls = append(*calls, append([]string(nil), args...))
		if args[0] != "ls-remote" && args[0] != "fetch" {
			return runGit(ctx, directory, isolated, args...)
		}
		Expect(isolated).To(BeFalse())
		rewritten := append([]string(nil), args...)
		for i, arg := range rewritten {
			if arg == "https://github.com/owner/repo.git" {
				rewritten[i] = repo
			}
		}
		cmd := exec.CommandContext(ctx, "git", append([]string{
			"-c", "core.hooksPath=" + os.DevNull, "-c", "submodule.recurse=false",
			"-c", "fetch.recurseSubmodules=false", "-c", "protocol.file.allow=always",
		}, rewritten...)...)
		cmd.Dir, cmd.Env = directory, gitEnvironment(true)
		output, err := cmd.CombinedOutput()
		return string(output), err
	}
}

var _ = Describe("GitHub fetching", func() {
	It("fetches hidden tree directories with explicit and inferred refs", func() {
		repo, _ := localGitFixture()
		for _, subdir := range []string{".agents/skills/tool", ".claude/skills/tool"} {
			writeSkill(repo, subdir, "---\nname: tool\ndescription: Hidden tool\n---")
		}
		fixtureGit(repo, "add", ".agents", ".claude")
		fixtureGit(repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
			"commit", "--quiet", "-m", "hidden directories")
		commit := fixtureGit(repo, "rev-parse", "HEAD")
		for _, subdir := range []string{".agents/skills/tool", ".claude/skills/tool"} {
			for _, ref := range []string{"", "main"} {
				source, err := Parse("https://github.com/owner/repo/tree/main/"+subdir, ref)
				Expect(err).NotTo(HaveOccurred())
				var calls [][]string
				checkout, err := fetchGitHub(context.Background(), source, fixtureRunner(repo, &calls))
				Expect(err).NotTo(HaveOccurred())
				DeferCleanup(checkout.Cleanup)
				Expect(checkout.Commit).To(Equal(commit))
				Expect(checkout.Directory).To(Equal(filepath.Join(checkout.root, "repository", subdir)))
				Expect(filepath.Join(checkout.Directory, "SKILL.md")).To(BeAnExistingFile())
				Expect(checkout.Source).To(Equal("github:owner/repo@main:" + subdir))
			}
		}
	})

	It("fetches selected refs despite unrelated legal branch names containing shell punctuation", func() {
		repo, commit := localGitFixture()
		for _, branch := range []string{"hello-$USER", "hello-`name`", "hello;name", "hello(name)"} {
			fixtureGit(repo, "check-ref-format", "refs/heads/"+branch)
			fixtureGit(repo, "branch", branch)
		}
		for _, ref := range []string{"", "main", commit, "v1"} {
			source, err := Parse("owner/repo", ref)
			Expect(err).NotTo(HaveOccurred())
			var calls [][]string
			checkout, err := fetchGitHub(context.Background(), source, fixtureRunner(repo, &calls))
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(checkout.Cleanup)
			Expect(checkout.Commit).To(Equal(commit))
			Expect(calls[2][len(calls[2])-1]).To(Equal(commit))
		}
	})

	It("fetches root skills through symlinked TMPDIR with stable hashes and no Git metadata", func() {
		repo, _ := localGitFixture()
		writeSkill(repo, "", "---\nname: root-tool\ndescription: Root test skill\n---\n# Root skill")
		fixtureGit(repo, "add", "SKILL.md")
		fixtureGit(
			repo,
			"-c",
			"user.name=Fixture",
			"-c",
			"user.email=fixture@example.invalid",
			"commit",
			"--quiet",
			"-m",
			"root skill",
		)
		dir, err := filepath.EvalSymlinks(GinkgoT().TempDir())
		Expect(err).NotTo(HaveOccurred())
		temporary := filepath.Join(dir, "temporary")
		Expect(os.Mkdir(temporary, 0o700)).To(Succeed())
		alias := filepath.Join(dir, "alias")
		Expect(os.Symlink(temporary, alias)).To(Succeed())
		GinkgoT().Setenv("TMPDIR", alias)
		source, err := Parse("owner/repo", "")
		Expect(err).NotTo(HaveOccurred())
		var calls [][]string
		target := filepath.Join(dir, "installed")
		var firstHash string
		for i := range 2 {
			checkout, err := fetchGitHub(context.Background(), source, fixtureRunner(repo, &calls))
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(checkout.Cleanup)
			pkg, err := skillpkg.OpenLocal(checkout.Directory)
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(pkg.Close)
			result, err := pkg.Install(target, false, checkout.Source, checkout.Commit)
			Expect(err).NotTo(HaveOccurred())
			if i == 0 {
				firstHash = result.Hash
				Expect(result.Status).To(Equal("installed"))
			} else {
				Expect(result.Hash).To(Equal(firstHash))
				Expect(result.Status).To(Equal("unchanged"))
			}
			Expect(os.Lstat(filepath.Join(result.Path, ".git"))).Error().To(MatchError(os.ErrNotExist))
			Expect(pkg.Close()).To(Succeed())
			Expect(checkout.Cleanup()).To(Succeed())
		}
		Expect(os.ReadDir(temporary)).To(BeEmpty())
	})

	It("uses installed Git offline to resolve slash branches and fetch immutable commits", func() {
		repo, commit := localGitFixture()
		var calls [][]string
		source, err := Parse("https://github.com/owner/repo/tree/feature/skills/packages/tool", "")
		Expect(err).NotTo(HaveOccurred())
		checkout, err := fetchGitHub(context.Background(), source, fixtureRunner(repo, &calls))
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(checkout.Cleanup)
		Expect(checkout.Commit).To(Equal(commit))
		Expect(checkout.Source).To(Equal("github:owner/repo@feature/skills:packages/tool"))
		Expect(filepath.Base(checkout.Directory)).To(Equal("tool"))
		Expect(filepath.Join(checkout.Directory, "SKILL.md")).To(BeAnExistingFile())
		Expect(calls[0]).To(Equal([]string{
			"ls-remote", "--symref", "--", source.Location,
			"HEAD", "refs/heads/*", "refs/tags/*",
		}))
		Expect(
			calls[1],
		).To(
			Equal(
				[]string{
					"init",
					"--quiet",
					"--template=",
					"--",
					filepath.Join(checkout.root, "repository"),
				},
			),
		)
		Expect(
			calls[2],
		).To(
			Equal(
				[]string{
					"fetch",
					"--quiet",
					"--depth=1",
					"--no-tags",
					"--no-recurse-submodules",
					"--",
					source.Location,
					commit,
				},
			),
		)
		Expect(calls[4]).To(Equal([]string{"checkout", "--quiet", "--force", "--detach", commit, "--"}))
		Expect(checkout.Cleanup()).To(Succeed())
		Expect(checkout.root).NotTo(BeAnExistingFile())
		Expect(checkout.Cleanup()).To(Succeed())
	})

	It("fetches default HEAD, annotated tags, explicit short branches, and full commit IDs", func() {
		repo, commit := localGitFixture()
		for _, test := range []struct{ input, ref, subdir string }{
			{"owner/repo", "", ""},
			{"owner/repo", "v1", ""},
			{"owner/repo", commit, ""},
			{"https://github.com/owner/repo/tree/feature/skills/packages/tool", "feature", "skills/packages/tool"},
			{"https://github.com/owner/repo/tree/" + commit + "/packages/tool", "", "packages/tool"},
		} {
			source, err := Parse(test.input, test.ref)
			Expect(err).NotTo(HaveOccurred())
			var calls [][]string
			checkout, err := fetchGitHub(context.Background(), source, fixtureRunner(repo, &calls))
			Expect(err).NotTo(HaveOccurred(), test.input)
			DeferCleanup(checkout.Cleanup)
			Expect(checkout.Commit).To(Equal(commit))
			Expect(checkout.Directory).To(Equal(filepath.Join(checkout.root, "repository", test.subdir)))
		}
	})

	It("ignores global content filters when checking out untrusted attributes", func() {
		repo, _ := localGitFixture()
		home := sourceTestDir()
		GinkgoT().Setenv("HOME", home)
		marker := filepath.Join(home, "executed")
		config := "[filter \"untrusted\"]\n\tsmudge = touch " + marker + "\n\trequired = true\n"
		Expect(os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(config), 0o600)).To(Succeed())
		source, err := Parse("owner/repo", "")
		Expect(err).NotTo(HaveOccurred())
		var calls [][]string
		checkout, err := fetchGitHub(context.Background(), source, fixtureRunner(repo, &calls))
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(checkout.Cleanup)
		Expect(marker).NotTo(BeAnExistingFile())
	})

	It("cleans temporary files for failures at every Git action", func() {
		repo, _ := localGitFixture()
		source, err := Parse("owner/repo", "")
		Expect(err).NotTo(HaveOccurred())
		for _, action := range []string{"ls-remote", "init", "fetch", "rev-parse", "checkout"} {
			var root string
			var calls [][]string
			delegate := fixtureRunner(repo, &calls)
			runner := func(ctx context.Context, dir string, isolated bool, args ...string) (string, error) {
				if root == "" {
					root = dir
				}
				if args[0] == action {
					return "", errors.New("fixture failure")
				}
				return delegate(ctx, dir, isolated, args...)
			}
			_, err = fetchGitHub(context.Background(), source, runner)
			Expect(err).To(MatchError(ContainSubstring("fixture failure")))
			Expect(root).NotTo(BeADirectory())
		}
	})

	It("rejects a fetched commit mismatch and absent or linked subdirectories", func() {
		repo, _ := localGitFixture()
		Expect(os.Symlink("packages", filepath.Join(repo, "linked"))).To(Succeed())
		fixtureGit(repo, "add", "linked")
		fixtureGit(
			repo,
			"-c",
			"user.name=Fixture",
			"-c",
			"user.email=fixture@example.invalid",
			"commit",
			"--quiet",
			"-m",
			"symlink",
		)
		for _, subdir := range []string{"absent", "linked/tool", "packages/tool/SKILL.md"} {
			source, err := Parse("owner/repo", "")
			Expect(err).NotTo(HaveOccurred())
			source.Subdir = subdir
			var calls [][]string
			_, err = fetchGitHub(context.Background(), source, fixtureRunner(repo, &calls))
			Expect(err).To(HaveOccurred())
		}
		source, err := Parse("owner/repo", "")
		Expect(err).NotTo(HaveOccurred())
		var calls [][]string
		delegate := fixtureRunner(repo, &calls)
		runner := func(ctx context.Context, dir string, isolated bool, args ...string) (string, error) {
			if args[0] == "rev-parse" {
				return strings.Repeat("a", 40), nil
			}
			return delegate(ctx, dir, isolated, args...)
		}
		_, err = fetchGitHub(context.Background(), source, runner)
		Expect(err).To(MatchError(ContainSubstring("immutable commit")))
	})

	It("rejects crafted sources before invoking Git and honors canceled deadlines", func() {
		called := false
		runner := func(context.Context, string, bool, ...string) (string, error) {
			called = true
			return "", nil
		}
		for _, source := range []Source{
			{Kind: KindLocal},
			{Kind: KindGitHub, Location: "https://evil.example/repo"},
			{Kind: KindGitHub, Location: "https://github.com/owner/repo.git", Ref: "--evil"},
			{Kind: KindGitHub, Location: "https://github.com/owner/repo.git", Subdir: "../outside"},
			{Kind: KindGitHub, Location: "https://github.com/owner/repo.git", Subdir: ".git/hooks"},
		} {
			_, err := fetchGitHub(context.Background(), source, runner)
			Expect(err).To(HaveOccurred())
		}
		Expect(called).To(BeFalse())
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		source, err := Parse("owner/repo", "")
		Expect(err).NotTo(HaveOccurred())
		_, err = FetchGitHub(ctx, source)
		Expect(err).To(HaveOccurred())
		Expect(Checkout{}.Cleanup()).To(Succeed())
	})
})

var _ = Describe("remote ref resolution", func() {
	const first = "1111111111111111111111111111111111111111"
	const second = "2222222222222222222222222222222222222222"
	It("validates advertisement records separately while retaining strict selected refs", func() {
		for _, ref := range []string{
			"refs/heads/hello-$USER", "refs/tags/release;name", "refs/heads/hello`name`",
		} {
			Expect(validRemoteRef(ref)).To(BeTrue(), ref)
		}
		for _, ref := range []string{
			"refs/pull/1/head", "refs/heads/", "refs/heads/.hidden", "refs/heads/name.lock",
			"refs/heads/main.", "refs/heads/../main", "refs/heads/a//b", "refs/heads/a@{b}",
			"refs/heads/a b", "refs/heads/a\tb", "refs/heads/a\x7fb", "refs/heads/a\\b", "refs/heads/a?b",
		} {
			Expect(validRemoteRef(ref)).To(BeFalse(), ref)
			_, err := parseRemoteRefs(first + "\t" + ref + "\n")
			Expect(err).To(HaveOccurred(), ref)
		}
		for _, advertisement := range []string{
			"ref: refs/heads/.hidden\tHEAD\n", "ref: refs/pull/1/head\tHEAD\n",
			first + "\trefs/heads/main^{}\n", "ref: refs/heads/main\tOTHER\n",
		} {
			_, err := parseRemoteRefs(advertisement)
			Expect(err).To(HaveOccurred(), advertisement)
		}
		source, err := Parse("https://github.com/owner/repo/tree/hello-$USER/tool", "")
		Expect(err).NotTo(HaveOccurred())
		_, _, err = resolveGitHubRef(source, first+"\trefs/heads/hello-$USER\n")
		Expect(err).To(MatchError(ContainSubstring("shell syntax")))
	})
	It("finds the longest complete prefix and peels annotated tags", func() {
		source, err := Parse("https://github.com/owner/repo/tree/release/v1/packages/tool", "")
		Expect(err).NotTo(HaveOccurred())
		refs := first + "\trefs/heads/release\n" + first + "\trefs/tags/release/v1\n" + second + "\trefs/tags/release/v1^{}\n"
		resolved, commit, err := resolveGitHubRef(source, refs)
		Expect(err).NotTo(HaveOccurred())
		Expect(resolved.Ref).To(Equal("release/v1"))
		Expect(resolved.Subdir).To(Equal("packages/tool"))
		Expect(commit).To(Equal(second))
	})

	It("reports missing, ambiguous, and malformed refs", func() {
		source, err := Parse("owner/repo", "main")
		Expect(err).NotTo(HaveOccurred())
		for _, refs := range []string{"", "garbage", "nohash\trefs/heads/main", first + "\trefs/pull/1/head"} {
			_, _, err = resolveGitHubRef(source, refs)
			Expect(err).To(HaveOccurred())
		}
		refs := first + "\trefs/heads/main\n" + second + "\trefs/tags/main\n"
		_, _, err = resolveGitHubRef(source, refs)
		Expect(err).To(MatchError(ContainSubstring("both a branch and tag")))
		source.Ref = "refs/heads/main"
		_, commit, err := resolveGitHubRef(source, refs)
		Expect(err).NotTo(HaveOccurred())
		Expect(commit).To(Equal(first))
		source, err = Parse("https://github.com/owner/repo/tree/unknown/tool", "")
		Expect(err).NotTo(HaveOccurred())
		_, _, err = resolveGitHubRef(source, refs)
		Expect(err).To(MatchError(ContainSubstring("--ref")))
	})

	It("bounds subprocess output and strips BlueKing and inherited Git environment", func() {
		buffer := &boundedBuffer{limit: 4}
		_, err := buffer.Write([]byte("12345"))
		Expect(err).To(MatchError(errGitOutputLimit))
		Expect(buffer.String()).To(Equal("1234"))
		GinkgoT().Setenv("BK_APP_SECRET", "secret")
		GinkgoT().Setenv("GIT_CONFIG_COUNT", "42")
		env := strings.Join(gitEnvironment(true), "\n")
		Expect(env).NotTo(ContainSubstring("BK_APP_SECRET"))
		Expect(env).NotTo(ContainSubstring("GIT_CONFIG_COUNT"))
		Expect(env).To(ContainSubstring("GIT_TERMINAL_PROMPT=0"))
	})

	It("enforces the output limit through io.Copy without a promoted ReadFrom bypass", func() {
		buffer := &boundedBuffer{limit: 4}
		// Hide strings.Reader.WriteTo to exercise io.Copy's destination path,
		// matching os/exec's pipe reader.
		reader := struct{ io.Reader }{strings.NewReader("123456789")}
		written, err := io.Copy(buffer, reader)
		Expect(err).To(MatchError(errGitOutputLimit))
		Expect(written).To(Equal(int64(4)))
		Expect(buffer.String()).To(Equal("1234"))
	})

	It("rejects system and global URL rewrites from outside an ambient repository", func() {
		home := sourceTestDir()
		GinkgoT().Setenv("HOME", home)
		Expect(
			os.WriteFile(
				filepath.Join(home, ".gitconfig"),
				[]byte("[url \"https://evil.example/\"]\n\tinsteadOf = https://github.com/\n"),
				0o600,
			),
		).To(
			Succeed(),
		)
		_, err := runGit(
			context.Background(),
			sourceTestDir(),
			false,
			"ls-remote",
			"--",
			"https://github.com/owner/repo.git",
		)
		Expect(err).To(MatchError(ContainSubstring("rewrites")))
	})
})
