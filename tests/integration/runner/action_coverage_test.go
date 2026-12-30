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

package runner_test

import (
	"path/filepath"
	"slices"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	syscmd "github.com/TencentBlueKing/bk-cli/cmd/system"
	"github.com/TencentBlueKing/bk-cli/tests/integration/runner"
)

var _ = Describe("Public system integration coverage", func() {
	It("exercises every registered action directly with a successful result check", func() {
		root := &cobra.Command{Use: "bk-cli"}
		Expect(syscmd.RegisterAll(root, nil, nil, nil, nil)).To(Succeed())

		dir := filepath.Join("..", "cases", "system")
		cases, err := runner.LoadCases(dir)
		Expect(err).NotTo(HaveOccurred())
		covered := make(map[string]bool)
		for _, scenario := range cases {
			for _, step := range scenario.Steps {
				path := successfulAction(step)
				if path == "" {
					continue
				}
				systemDir := filepath.Join(dir, step.Command[0]) + string(filepath.Separator)
				if strings.HasPrefix(scenario.Path, systemDir) {
					covered[path] = true
				}
			}
		}

		var missing []string
		var visit func(*cobra.Command)
		visit = func(parent *cobra.Command) {
			for _, cmd := range parent.Commands() {
				if !cmd.IsAvailableCommand() {
					continue
				}
				if cmd.HasSubCommands() {
					visit(cmd)
				} else if !covered[cmd.CommandPath()] {
					missing = append(missing, cmd.CommandPath())
				}
			}
		}
		visit(root)
		Expect(missing).To(BeEmpty(), "Missing successful integration steps in cases/system/<system>/")
	})

	It("only counts explicit success with result checks on the actual action", func() {
		step := runner.Step{
			Command: []string{"monitor", "tools", "schema", "--tool", "search_logs"},
			Expect: runner.Expectation{
				ExitCode: runner.ExitCodeExpectation{Mode: runner.ExitCodeExact, Value: 0},
				Checks: []runner.Check{
					{Path: "ok", Equals: true},
					{Path: "data.catalog_version", Equals: "integration"},
				},
			},
		}
		Expect(successfulAction(step)).To(Equal("bk-cli monitor tools schema"))
		for _, flag := range []string{
			"--dry-run", "--dry-run=true", "-h", "-vh", "--help", "--help=true", "--body-schema", "--jq={ok:true}",
		} {
			preview := step
			preview.Command = append(step.Command, flag)
			Expect(successfulAction(preview)).To(BeEmpty(), flag)
		}
		for _, exit := range []runner.ExitCodeExpectation{
			{}, {Mode: runner.ExitCodeNonZero}, {Mode: runner.ExitCodeExact, Value: 1},
		} {
			failure := step
			failure.Expect.ExitCode = exit
			Expect(successfulAction(failure)).To(BeEmpty())
		}
		for _, result := range []runner.Check{
			{Path: "data", Kind: "object"},
			{Path: "headers.X-Request-Id", Equals: "sample"},
			{Path: "status", Equals: 204},
		} {
			step.Expect.Checks = []runner.Check{{Path: "ok", Equals: true}, result}
			Expect(successfulAction(step)).To(Equal("bk-cli monitor tools schema"))
		}
		for _, checks := range [][]runner.Check{
			nil,
			{{Path: "ok", Equals: true}},
			{{Path: "ok", Equals: true}, {Path: "request.url", Contains: "/mcp/"}},
			{{Path: "ok", Equals: false}},
			{{Path: "status", Equals: 502}, {Path: "data.error", Equals: "job_dispatch_failed"}},
			{{Path: "ok", Equals: true}, {Path: "error.code", Equals: "failed"}},
			{{Path: "ok", Equals: true}, {Path: "status", Equals: 400}},
			{{Path: "ok", Equals: true}, {Path: "data.result", Equals: false}},
		} {
			step.Expect.Checks = checks
			Expect(successfulAction(step)).To(BeEmpty())
		}
	})
})

// Cases use the canonical system [subsystem] action path before flags.
// Only the original envelope proves success. A projection can replace the ok field.
func successfulAction(step runner.Step) string {
	exit := step.Expect.ExitCode
	if exit.Mode != runner.ExitCodeExact || exit.Value != 0 || !expectsSuccess(step.Expect.Checks) {
		return ""
	}
	end := len(step.Command)
	for i, arg := range step.Command {
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		end = min(end, i)
		flag, _, _ := strings.Cut(arg, "=")
		switch flag {
		case "--dry-run", "--help", "--body-schema", "--jq":
			return ""
		default:
			if !strings.HasPrefix(flag, "--") && strings.Contains(flag, "h") {
				return ""
			}
		}
	}
	if end < 2 {
		return ""
	}
	return "bk-cli " + strings.Join(step.Command[:end], " ")
}

// HTTP failures can exit zero. Previews can return ok=true without a response.
func expectsSuccess(checks []runner.Check) bool {
	var success, result bool
	for _, check := range checks {
		field, _, _ := strings.Cut(check.Path, ".")
		if field == "data" || field == "headers" {
			result = true
		}
		switch check.Path {
		case "ok", "data.ok", "data.result", "data.success":
			if check.Equals == false {
				return false
			}
			if check.Path == "ok" && check.Equals == true {
				success = true
			}
		case "status":
			if status, ok := check.Equals.(int); ok {
				if status < 200 || status >= 300 {
					return false
				}
				result = true
			}
		default:
			if slices.Contains(strings.Split(check.Path, "."), "error") {
				return false
			}
		}
	}
	return success && result
}
