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

// Package sops implements the Standard OPS system command and its Go-implemented actions.
package sops

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/credential"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

// NewSystemSpec keeps the original flat commands alongside the grouped API.
func NewSystemSpec() systemcmd.SystemSpec {
	return systemcmd.SystemSpec{
		Name:              "sops",
		Description:       "BlueKing Standard OPS (SOPS) commands",
		YAMLFile:          "sops/actions.yaml",
		RegisterGoActions: registerCommands,
		ResolvePath:       requestPath,
		Subsystems: []systemcmd.SystemSpec{
			module("project", "Discover accessible projects"),
			module("template", "Inspect and create flow templates and execution schemes"),
			module("task", "Create, run and inspect tasks"),
			module("node", "Inspect execution data and operate on task nodes"),
			module("periodic", "Manage recurring tasks and schedules"),
			module("plugin", "Discover plugins and their versions"),
			module("analytics", "List mini apps and measure effective execution time"),
		},
	}
}

func module(name, description string) systemcmd.SystemSpec {
	return systemcmd.SystemSpec{
		Name:              name,
		Description:       description,
		YAMLFile:          "sops/" + name + "/actions.yaml",
		RegisterGoActions: registerCommands,
		ResolvePath:       requestPath,
	}
}

func requestPath(kind credential.CredentialType, path string) string {
	if kind == credential.TypePersonalToken {
		return "/tools/" + strings.TrimLeft(path, "/")
	}
	return path
}

func registerCommands(parent *cobra.Command, deps systemcmd.BuildDeps) error {
	if parent.Name() == "template" {
		parent.AddCommand(newGetTemplateInfoCmd(deps))
	}
	if parent.Name() == "sops" || parent.Name() == "task" {
		grouped := parent.Name() == "task"
		for _, cmd := range []*cobra.Command{
			newCreateTaskCmd(deps, grouped), newStartTaskCmd(deps), newOperateTaskCmd(deps),
		} {
			if grouped {
				cmd.Example = strings.ReplaceAll(cmd.Example, "bk-cli sops ", "bk-cli sops task ")
			}
			parent.AddCommand(cmd)
		}
	}
	for _, cmd := range parent.Commands() {
		cmd.PreRunE = validateInputs
	}
	return nil
}
