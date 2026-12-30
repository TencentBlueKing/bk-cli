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
	"errors"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/bk-cli/tests/integration/runner"
)

var _ = Describe("YAML case runner", func() {
	Describe("LoadCases", func() {
		It("loads valid YAML cases and sorts them by id", func() {
			root := GinkgoT().TempDir()
			Expect(os.MkdirAll(filepath.Join(root, "api"), 0o755)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(root, "api", "B-002-second.yaml"), []byte(`
id: B-002
name: second
steps:
  - name: noop
    command: ["version"]
    expect:
      exit_code: 0
      checks:
        - path: ok
          equals: true
`), 0o644)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(root, "api", "A-001-first.yaml"), []byte(`
id: A-001
name: first
steps:
  - name: noop
    command: ["version"]
    expect:
      exit_code: 0
      checks:
        - path: ok
          equals: true
`), 0o644)).To(Succeed())

			cases, err := runner.LoadCases(root)
			Expect(err).NotTo(HaveOccurred())
			Expect(cases).To(HaveLen(2))
			Expect(cases[0].ID).To(Equal("A-001"))
			Expect(cases[1].ID).To(Equal("B-002"))
		})

		It("rejects duplicate case ids", func() {
			root := GinkgoT().TempDir()
			Expect(os.WriteFile(filepath.Join(root, "first.yaml"), []byte(`
id: API-001
name: first
steps:
  - name: noop
    command: ["version"]
    expect:
      exit_code: 0
      checks:
        - path: ok
          equals: true
`), 0o644)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(root, "second.yaml"), []byte(`
id: API-001
name: second
steps:
  - name: noop
    command: ["version"]
    expect:
      exit_code: 0
      checks:
        - path: ok
          equals: true
`), 0o644)).To(Succeed())

			_, err := runner.LoadCases(root)
			Expect(err).To(MatchError(ContainSubstring("duplicate case id")))
		})
	})

	Describe("SelectCases", func() {
		It("filters by scenario id and case path", func() {
			root := GinkgoT().TempDir()
			Expect(os.MkdirAll(filepath.Join(root, "api"), 0o755)).To(Succeed())
			firstPath := filepath.Join(root, "api", "API-001.yaml")
			secondPath := filepath.Join(root, "api", "API-002.yaml")
			Expect(os.WriteFile(firstPath, []byte(`
id: API-001
name: first
steps:
  - name: noop
    command: ["version"]
    expect:
      exit_code: 0
      checks:
        - path: ok
          equals: true
`), 0o644)).To(Succeed())
			Expect(os.WriteFile(secondPath, []byte(`
id: API-002
name: second
steps:
  - name: noop
    command: ["version"]
    expect:
      exit_code: 0
      checks:
        - path: ok
          equals: true
`), 0o644)).To(Succeed())

			cases, err := runner.LoadCases(root)
			Expect(err).NotTo(HaveOccurred())

			selected, err := runner.SelectCases(cases, root, "API-002", "")
			Expect(err).NotTo(HaveOccurred())
			Expect(selected).To(HaveLen(1))
			Expect(selected[0].ID).To(Equal("API-002"))

			selected, err = runner.SelectCases(cases, root, "", filepath.Join("api", "API-001.yaml"))
			Expect(err).NotTo(HaveOccurred())
			Expect(selected).To(HaveLen(1))
			Expect(selected[0].Path).To(Equal(firstPath))
		})
	})

	Describe("EvaluateExpectations", func() {
		It("checks every help fragment on stdout without requiring JSON", func() {
			expect := runner.Expectation{StdoutContains: []string{"Usage:", "Guidance:"}}
			result := runner.ExecutionResult{Stdout: "Usage: demo", Stderr: "Guidance:"}
			Expect(
				runner.EvaluateExpectations(result, expect),
			).To(
				MatchError(ContainSubstring("Guidance:")),
			)
			result.Stdout += "\nGuidance: choose a gateway"
			Expect(runner.EvaluateExpectations(result, expect)).To(Succeed())
		})

		It("supports stderr JSON fallback and structured checks", func() {
			result := runner.ExecutionResult{
				Command:  []string{"bk-cli", "auth", "check"},
				ExitCode: 1,
				Stderr:   `{"ok":false,"error":{"code":"no_credentials","message":"No credentials found"}}`,
			}

			err := runner.EvaluateExpectations(result, runner.Expectation{
				ExitCode: runner.ExitCodeExpectation{Mode: runner.ExitCodeNonZero},
				Checks: []runner.Check{
					{Path: "ok", Equals: false},
					{Path: "error.code", Equals: "no_credentials"},
					{Path: "error.message", Contains: "No credentials"},
				},
			})
			Expect(err).NotTo(HaveOccurred())
		})

		It("returns the declared mismatch category for failed assertions", func() {
			result := runner.ExecutionResult{
				Command:  []string{"bk-cli", "devops", "start_build"},
				ExitCode: 0,
				Stdout:   `{"ok":true,"status":500,"data":{"error":"unexpected"}}`,
			}

			err := runner.EvaluateExpectations(result, runner.Expectation{
				ExitCode: runner.ExitCodeExpectation{Mode: runner.ExitCodeExact, Value: 0},
				Category: runner.CategoryMockMismatch,
				Checks: []runner.Check{
					{Path: "status", Equals: 201},
				},
			})
			Expect(err).To(HaveOccurred())

			var mismatch *runner.ExpectationError
			Expect(err).To(MatchError(ContainSubstring("status to equal 201")))
			Expect(errors.As(err, &mismatch)).To(BeTrue())
			Expect(mismatch.Category).To(Equal(runner.CategoryMockMismatch))
		})
	})
})

var _ = Describe("Integration case contracts", func() {
	const scenario = `id: CHECK-001
name: check the result
steps:
  - name: read result
    command: [version]
    expect: `
	load := func(source string) ([]runner.CaseFile, error) {
		root := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(root, "case.yaml"), []byte(source), 0o600)).To(Succeed())
		return runner.LoadCases(root)
	}

	It("loads all checked-in cases together", func() {
		cases, err := runner.LoadCases("../cases")
		Expect(err).NotTo(HaveOccurred())
		Expect(cases).NotTo(BeEmpty())
	})

	It("requires a single directory name for case logs", func() {
		for _, id := range []string{".", "..", "group/case", "a/../b"} {
			_, err := load(strings.Replace(scenario, "CHECK-001", id, 1) + "{exit_code: 0}")
			Expect(err).To(MatchError(ContainSubstring("id")), id)
		}
	})

	It("does not silently drop null steps or command arguments", func() {
		_, err := load(scenario + "{exit_code: 0}\n  - null")
		Expect(err).To(MatchError(ContainSubstring("steps")))
		_, err = load(strings.Replace(scenario, "[version]", "[version, null]", 1) + "{exit_code: 0}")
		Expect(err).To(MatchError(ContainSubstring("command")))
	})

	It("rejects invalid checks passed directly to the evaluator", func() {
		err := runner.EvaluateExpectations(runner.ExecutionResult{Stdout: `{"ok":true}`}, runner.Expectation{
			ExitCode: runner.ExitCodeExpectation{Mode: runner.ExitCodeExact},
			Checks:   []runner.Check{{Path: "ok"}},
		})
		Expect(err).To(MatchError(ContainSubstring("operator")))
	})

	It("rejects an empty cases directory", func() {
		_, err := runner.LoadCases(GinkgoT().TempDir())
		Expect(err).To(HaveOccurred())
	})

	DescribeTable(
		"rejects malformed scenarios before execution",
		func(expect, problem string) {
			_, err := load(scenario + expect)
			Expect(err).To(MatchError(ContainSubstring(problem)))
			Expect(err.Error()).To(ContainSubstring("case.yaml"))
		},
		Entry("extra document", "{exit_code: 0}\n---\nid: OTHER", "document"),
		Entry("duplicate key", "{exit_code: 0, exit_code: 1}", "exit_code"),
		Entry("unknown expectation field", "{exit_code: 0, check: []}", "check"),
		Entry("missing exit code", "{}", "exit_code"),
		Entry("blank help fragment", "{exit_code: 0, stdout_contains: ['  ']}", "stdout_contains"),
		Entry("empty exit code", "{exit_code: ''}", "exit_code"),
		Entry("null exit code", "{exit_code: null}", "exit_code"),
		Entry(
			"success on stderr",
			"{exit_code: 0, stream: stderr, checks: [{path: ok, equals: true}]}",
			"stdout",
		),
		Entry("empty stream", "{exit_code: 0, stream: ''}", "stream"),
		Entry("null stream", "{exit_code: 0, stream: null}", "stream"),
		Entry("null check", "{exit_code: 0, checks: [null]}", "check"),
		Entry(
			"null check via alias",
			"{exit_code: 0, checks: [{path: data, equals: &empty null}, *empty]}",
			"check",
		),
		Entry(
			"empty stream via alias",
			"{exit_code: 2, checks: [{path: data, equals: &empty ''}], stream: *empty}",
			"stream",
		),
		Entry("unknown stream", "{exit_code: 0, stream: output}", "stream"),
		Entry(
			"duplicate name",
			"{exit_code: 0}\n  - {name: read result, command: [version], expect: {exit_code: 0}}",
			"read result",
		),
		Entry(
			"log collision",
			"{exit_code: 0}\n  - {name: READ_result, command: [version], expect: {exit_code: 0}}",
			"READ_result",
		),
	)

	DescribeTable("rejects ineffective checks", func(check, problem string) {
		_, err := load(scenario + "{exit_code: 0, checks: [{" + check + "}]}")
		Expect(err).To(MatchError(ContainSubstring(problem)))
	},
		Entry("typo even with another operator", "path: data, kind: number, equal: 1", "equal"),
		Entry("tagged sequence key", "path: data, equals: {!!str [x]: true}", "key"),
		Entry("complex object key", "path: data, equals: {[x]: true}", "key"),
		Entry("missing path", "equals: true", "path"),
		Entry("empty path segment", "path: data..value, equals: true", "path"),
		Entry("bare path", "path: data", "operator"),
		Entry("empty contains", "path: data, contains: '', kind: string", "contains"),
		Entry("invalid type", "path: data, kind: array", "kind"),
		Entry("negative length", "path: data, length_at_least: -1", "length_at_least"),
		Entry("duplicate operator", "path: data, equals: true, equals: false", "equals"),
	)

	DescribeTable(
		"compares YAML expectations with JSON without rounding",
		func(expected, stdout string, matches bool) {
			cases, err := load(
				scenario + "{exit_code: 0, checks: [{path: data, equals: " + expected + "}]}",
			)
			Expect(err).NotTo(HaveOccurred())
			err = runner.EvaluateExpectations(
				runner.ExecutionResult{Stdout: stdout},
				cases[0].Steps[0].Expect,
			)
			if matches {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(err).To(HaveOccurred())
			}
		},
		Entry("adjacent IDs", "9007199254740993", `{"data":9007199254740992}`, false),
		Entry("same ID", "9007199254740993", `{"data":9007199254740993}`, true),
		Entry("beyond uint64", "18446744073709551617", `{"data":18446744073709551616}`, false),
		Entry("decimal", "0.10000000000000001", `{"data":0.1}`, false),
		Entry(
			"nested numbers",
			"{ids: [1, 18446744073709551617]}",
			`{"data":{"ids":[1.0,18446744073709551617]}}`,
			true,
		),
		Entry("array containing null", "[null]", `{"data":[null]}`, true),
		Entry("nested mismatch", "[9007199254740993]", `{"data":[9007199254740992]}`, false),
		Entry("equivalent exponent", "1", `{"data":1e0}`, true),
		Entry("different scalar types", "1", `{"data":"1"}`, false),
		Entry("explicit null", "null", `{"data":null}`, true),
		Entry("empty object", "null", `{"data":{}}`, false),
		Entry("empty string", "null", `{"data":""}`, false),
		Entry("list order", "[1, 2]", `{"data":[2,1]}`, false),
		Entry("non-null", "null", `{"data":123}`, false),
		Entry("missing field", "null", `{}`, false),
		Entry("missing nested field", "{a: null}", `{"data":{"b":null}}`, false),
		Entry("empty array", "[]", `{"data":null}`, false),
	)

	DescribeTable("checks exactly one JSON value from the intended stream",
		func(options string, exit int, stdout, stderr string, matches bool) {
			cases, err := load(
				scenario + "{" + options + ", checks: [{path: status, kind: number, equals: 200}]}",
			)
			Expect(err).NotTo(HaveOccurred())
			result := runner.ExecutionResult{ExitCode: exit, Stdout: stdout, Stderr: stderr}
			err = runner.EvaluateExpectations(result, cases[0].Steps[0].Expect)
			if matches {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(err).To(HaveOccurred())
			}
		},
		Entry("success requires stdout", "exit_code: 0", 0, "", `{"status":200}`, false),
		Entry("no fallback from broken stdout", "exit_code: nonzero", 2, "{", `{"status":200}`, false),
		Entry("completed request", "exit_code: 2", 2, `{"status":200}`, `{"status":400}`, true),
		Entry("explicit stderr", "exit_code: 2, stream: stderr", 2, `{"status":400}`, `{"status":200}`, true),
		Entry("explicit stdout", "exit_code: 2, stream: stdout", 2, "", `{"status":200}`, false),
		Entry("extra JSON", "exit_code: 0", 0, `{"status":200} {}`, "", false),
		Entry("trailing garbage", "exit_code: 0", 0, `{"status":200} x`, "", false),
	)
})
