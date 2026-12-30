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

package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	"github.com/TencentBlueKing/bk-cli/tests/integration/runner"
)

type coverageStep struct {
	scenario string
	step     runner.Step
}

func TestPublicActionCoverage(t *testing.T) {
	successfulSteps(t, yamlActionGroups(t))
}

func yamlActionGroups(t *testing.T) map[string][]syslib.Action {
	t.Helper()
	groups := make(map[string][]syslib.Action)
	source := os.DirFS("system")
	for _, pattern := range []string{"*/actions.yaml", "*/*/actions.yaml"} {
		files, err := fs.Glob(source, pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasPrefix(file, "testdata/") {
				continue
			}
			system, err := syslib.LoadSystemFromFS(source, file)
			if err != nil {
				t.Fatalf("%s: %v", file, err)
			}
			prefix := "bk-cli " + strings.ReplaceAll(path.Dir(file), "/", " ")
			groups[prefix] = system.Actions
		}
	}
	if len(groups) == 0 {
		t.Fatal("no YAML action groups found")
	}
	return groups
}

// Load once for coverage and for the opt-in YAML action behavior test. The
// running command tree supplies the public paths, including mounted shortcuts.
func successfulSteps(t *testing.T, groups map[string][]syslib.Action) map[string]coverageStep {
	t.Helper()
	root := newRootCmd()
	casesDir, err := filepath.Abs("../tests/integration/cases")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := runner.LoadCases(casesDir)
	if err != nil {
		t.Fatal(err)
	}
	systemDir := filepath.Join(casesDir, "system")

	actions := publicSystemActions(root)
	methods := make(map[string]string)
	for prefix, group := range groups {
		for _, action := range group {
			methods[prefix+" "+action.Name] = action.Method
		}
	}
	matched := make(map[string]coverageStep)
	rejected := make(map[string][]string)
	for _, scenario := range cases {
		for _, step := range scenario.Steps {
			candidate := actionPrefix(step.Command)
			cmd := actions[candidate]
			if cmd == nil {
				continue
			}
			if _, found := matched[candidate]; found {
				continue
			}
			expectedDir := filepath.Join(systemDir, step.Command[0])
			relative, err := filepath.Rel(expectedDir, scenario.Path)
			if err != nil || !filepath.IsLocal(relative) {
				rejected[candidate] = append(rejected[candidate], scenario.ID+": outside "+expectedDir)
				continue
			}
			if err := successfulAction(root, step, methods[candidate]); err != nil {
				rejected[candidate] = append(
					rejected[candidate],
					scenario.ID+"/"+step.Name+": "+err.Error(),
				)
				continue
			}
			matched[candidate] = coverageStep{scenario.ID, step}
		}
	}
	for _, path := range slices.Sorted(maps.Keys(actions)) {
		if _, ok := matched[path]; ok {
			continue
		}
		system := strings.Fields(path)[1]
		t.Errorf(
			"%s: add a direct success step under cases/system/%s/ (candidates: %v)",
			path,
			system,
			rejected[path],
		)
	}
	t.Logf("Direct success coverage: %d/%d public system actions and shortcuts", len(matched), len(actions))
	return matched
}

func publicSystemActions(root *cobra.Command) map[string]*cobra.Command {
	actions := make(map[string]*cobra.Command)
	var visit func(*cobra.Command)
	visit = func(cmd *cobra.Command) {
		if !cmd.IsAvailableCommand() {
			return
		}
		if cmd.Runnable() {
			actions[cmd.CommandPath()] = cmd
		}
		for _, child := range cmd.Commands() {
			visit(child)
		}
	}
	for _, system := range root.Commands() {
		if isSystemCommandPath(system) && system.IsAvailableCommand() {
			for _, child := range system.Commands() {
				visit(child)
			}
		}
	}
	return actions
}

func actionPrefix(args []string) string {
	for i, arg := range args {
		if strings.HasPrefix(arg, "-") {
			args = args[:i]
			break
		}
	}
	return "bk-cli " + strings.Join(args, " ")
}

func successfulAction(root *cobra.Command, step runner.Step, method string) error {
	if exit := step.Expect.ExitCode; exit.Mode != runner.ExitCodeExact || exit.Value != 0 {
		return errors.New("success requires explicit exit_code: 0")
	}
	if step.Expect.Stream != "" && step.Expect.Stream != "stdout" {
		return errors.New("success requires stdout")
	}
	if !expectsSuccess(step.Expect.Checks, method) {
		return errors.New("success requires original ok: true and a result check or an exact no-content status")
	}

	args := normalizeSystemCommandBoolArgs(root, step.Command)
	cmd, rest, err := root.Find(args)
	if err != nil {
		return err
	}
	if cmd.CommandPath() != actionPrefix(args) || cmd.Hidden || !cmd.Runnable() {
		return errors.New("use the complete canonical action path before flags")
	}
	parser := newExampleFlagParser(cmd)
	if err := parser.ParseFlags(rest); err != nil {
		return err
	}
	for _, name := range []string{"help", "dry-run", "body-schema", "jq"} {
		if parser.Flags().Changed(name) {
			return fmt.Errorf("--%s cannot count as direct success coverage", name)
		}
	}
	if parser.Flags().NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments %q", parser.Flags().Args())
	}
	if err := checkInvocationFlags(parser); err != nil {
		return err
	}
	// An optional empty body tests the same local default as omission.
	if body := parser.Flag("body"); body != nil && body.Value.String() == "" &&
		!strings.HasPrefix(body.Usage, "[Required]") {
		return nil
	}
	return checkExampleBody(parser)
}

// Some HTTP and domain errors exit zero, so positive result checks must
// accompany the explicit top-level ok: true assertion.
func expectsSuccess(checks []runner.Check, method string) bool {
	var ok, result bool
	for _, check := range checks {
		switch check.Path {
		case "ok":
			value, boolean := check.Equals.(bool)
			if boolean && !value {
				return false
			}
			ok = ok || (boolean && value)
		case "status":
			if check.Equals != nil {
				status, exact := check.Equals.(int)
				if !exact || status < 200 || status >= 300 {
					return false
				}
				result = result || method == http.MethodHead || status == http.StatusNoContent ||
					status == http.StatusResetContent
			}
		default:
			field, _, _ := strings.Cut(check.Path, ".")
			if field == "error" || check.Path == "data.error" ||
				strings.HasPrefix(check.Path, "data.error.") {
				return false
			}
			switch check.Path {
			case "data.ok", "data.result", "data.success":
				if value, boolean := check.Equals.(bool); boolean && !value {
					return false
				}
			}
			if field == "data" || field == "headers" {
				result = result || check.Equals != nil || check.Contains != "" || check.Kind != "" ||
					(check.LengthAtLeast != nil && *check.LengthAtLeast > 0)
			}
		}
	}
	return ok && result
}

func TestDirectSuccessStep(t *testing.T) {
	root := newRootCmd()
	base := runner.Step{
		Command: []string{"apigateway", "list_gateway_apis", "--gateway_name", "demo"},
		Expect: runner.Expectation{
			ExitCode: runner.ExitCodeExpectation{Mode: runner.ExitCodeExact},
			Checks: []runner.Check{
				{Path: "ok", Equals: true},
				{Path: "data.path", Contains: "/api/v2/"},
			},
		},
	}
	if err := successfulAction(root, base, http.MethodGet); err != nil {
		t.Fatalf("valid direct call: %v", err)
	}
	for _, flag := range []string{
		"--typo", "--dry-run", "--dry-run=true", "-h", "-vh", "--help", "--body-schema", "--jq={ok:true}", "--${FLAG}",
	} {
		t.Run(flag, func(t *testing.T) {
			s := base
			s.Command = append(slices.Clone(base.Command), flag)
			if err := successfulAction(root, s, http.MethodGet); err == nil {
				t.Fatalf("counted %q", s.Command)
			}
		})
	}
	if !expectsSuccess(
		[]runner.Check{{Path: "ok", Equals: true}, {Path: "data.error_count", Equals: 0}},
		http.MethodGet,
	) {
		t.Error("error_count is a result field")
	}
	for _, status := range []int{200, 400} {
		s := base
		s.Expect.Checks = []runner.Check{{Path: "ok", Equals: true}, {Path: "status", Equals: status}}
		if err := successfulAction(root, s, http.MethodGet); err == nil {
			t.Fatalf("counted status %d without a result check", status)
		}
	}
	s := base
	s.Expect.Checks = []runner.Check{{Path: "ok", Equals: true}, {Path: "status", Equals: 204}}
	if err := successfulAction(root, s, http.MethodGet); err != nil {
		t.Fatalf("rejected exact no-content status: %v", err)
	}
	s.Expect.Checks[1].Equals = 205
	if err := successfulAction(root, s, http.MethodGet); err != nil {
		t.Fatalf("rejected exact reset-content status: %v", err)
	}
	s.Expect.Checks[1].Equals = http.StatusOK
	if !expectsSuccess(s.Expect.Checks, http.MethodHead) {
		t.Fatal("HEAD responses have no body")
	}
	s.Expect.Checks[1].Equals = http.StatusNoContent
	s.Command = base.Command[:2]
	if err := successfulAction(root, s, http.MethodGet); err == nil {
		t.Fatal("counted a call missing required flags")
	}
}
