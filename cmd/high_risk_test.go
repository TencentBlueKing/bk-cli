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
	"slices"
	"strings"
	"testing"

	"github.com/TencentBlueKing/bk-cli/tests/integration/runner"
)

// Keep explicit failure scenarios for operations whose retries or implicit
// approval can cause side effects. Request counts are tested at the HTTP boundary.
func TestHighRiskFailures(t *testing.T) {
	required := map[string][]string{
		"apigateway apply_gateway_permission": {"confirmation_required", "unsupported_credential_type"},
		"monitor dashboard create_dashboard":  {"confirmation_required"},
		"mcp call":                            {"mcp_timeout"},
	}
	root := newRootCmd()
	if c, _, err := root.Find([]string{"job", "+run-script"}); err == nil && c.Name() == "+run-script" {
		required["job +run-script"] = []string{"confirmation_required", "host_resolution_failed"}
	}
	cases, err := runner.LoadCases("../tests/integration/cases")
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range cases {
		for _, step := range scenario.Steps {
			if step.Expect.ExitCode.Matches(0) || slices.ContainsFunc(step.Command, func(arg string) bool {
				name, _, _ := strings.Cut(arg, "=")
				return name == "--dry-run" || name == "--help" || name == "-h"
			}) {
				continue
			}
			for command, codes := range required {
				words := strings.Fields(command)
				if len(step.Command) < len(words) || !slices.Equal(step.Command[:len(words)], words) {
					continue
				}
				for _, check := range step.Expect.Checks {
					code, ok := check.Equals.(string)
					if check.Path == "error.code" && ok {
						required[command] = slices.DeleteFunc(
							codes,
							func(c string) bool { return c == code },
						)
						break
					}
				}
			}
		}
	}
	for command, codes := range required {
		if len(codes) > 0 {
			t.Errorf(
				"bk-cli %s: missing nonzero integration steps asserting error.code for %v",
				command,
				codes,
			)
		}
	}
}
