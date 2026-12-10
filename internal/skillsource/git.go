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
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const maxGitOutput = 4 * 1024 * 1024

var errGitOutputLimit = errors.New("git output exceeded its limit")

type boundedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (b *boundedBuffer) len() int {
	return b.buffer.Len()
}

func (b *boundedBuffer) String() string {
	return b.buffer.String()
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.len()
	if len(p) > remaining {
		_, _ = b.buffer.Write(p[:remaining])
		return remaining, errGitOutputLimit
	}
	return b.buffer.Write(p)
}

func runGit(ctx context.Context, directory string, isolated bool, args ...string) (string, error) {
	// Network operations retain Git's configured credential helpers. Worktree
	// operations ignore global/system config so content filters cannot execute.
	options := []string{
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "submodule.recurse=false",
		"-c", "fetch.recurseSubmodules=false",
		"-c", "protocol.allow=never",
		"-c", "protocol.https.allow=always",
		"-c", "http.followRedirects=false",
		"-c", "credential.interactive=false",
	}
	if !isolated {
		if err := rejectURLRewrites(ctx, directory); err != nil {
			return "", err
		}
	}
	// Inputs are canonical GitHub URLs and validated refs, passed as argv with
	// option terminators. Git is a fixed executable; no shell is involved.
	cmd := exec.CommandContext(ctx, "git", append(options, args...)...) //nolint:gosec // Validated argv, no shell.
	cmd.Dir = directory
	cmd.Env = gitEnvironment(isolated)
	cmd.WaitDelay = time.Second
	stdout := &boundedBuffer{limit: maxGitOutput}
	stderr := &boundedBuffer{limit: maxGitOutput}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("git operation canceled or timed out: %w", ctx.Err())
		}
		// stderr can contain credential helper output; keep it out of errors.
		return "", fmt.Errorf(
			"git %s failed (verify GitHub access and installed Git authentication): %w",
			args[0],
			err,
		)
	}
	return stdout.String(), nil
}

func gitEnvironment(isolated bool) []string {
	env := make([]string, 0, len(os.Environ())+5)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "GIT_") || strings.HasPrefix(key, "BK_") {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1", "GIT_ATTR_NOSYSTEM=1")
	if isolated {
		env = append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	}
	return env
}

func rejectURLRewrites(ctx context.Context, directory string) error {
	// insteadOf can redirect even a canonical GitHub URL to a different host or
	// transport. Refuse configured rewrites rather than trusting their target.
	cmd := exec.CommandContext(ctx, "git", "config", "--get-regexp", `^url\..*\.(insteadof|pushinsteadof)$`)
	cmd.Dir = directory
	cmd.Env = gitEnvironment(false)
	cmd.WaitDelay = time.Second
	output := &boundedBuffer{limit: maxGitOutput}
	cmd.Stdout = output
	err := cmd.Run()
	if err == nil {
		return fmt.Errorf("git URL rewrites are configured; disable insteadOf for GitHub-only skill fetching")
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return nil
	}
	return fmt.Errorf("check Git URL rewrite configuration: %w", err)
}
