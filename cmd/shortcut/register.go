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

// Package shortcut mounts workflows on existing system commands.
package shortcut

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/cmd/shortcut/apigateway"
	"github.com/TencentBlueKing/bk-cli/cmd/shortcut/job"
	syscmd "github.com/TencentBlueKing/bk-cli/cmd/system"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

// RegisterAll attaches shortcuts after the ordinary actions have been registered.
func RegisterAll(root *cobra.Command, deps systemcmd.BuildDeps, actions *syslib.ActionCatalog) error {
	if err := mount(root, []string{"job"}, job.NewRunScriptCmd(deps)); err != nil {
		return err
	}

	// Registration can skip individual malformed YAML actions. Never advertise
	// a discovery workflow that cannot complete all of its steps.
	for _, name := range apigateway.RequiredActions() {
		if !actions.Has(name) {
			return fmt.Errorf("apigateway +find-api requires YAML action %q", name)
		}
	}
	return mount(root, []string{"apigateway"}, apigateway.NewFindAPICmd(deps, actions))
}

func mount(root *cobra.Command, path []string, child *cobra.Command) error {
	if len(path) < 1 || len(path) > 2 || child == nil || !child.Runnable() ||
		!strings.HasPrefix(child.Name(), "+") || child.Name() == "+" {
		return fmt.Errorf("invalid shortcut for command group %q", strings.Join(path, " "))
	}

	parent := root
	for i, name := range path {
		group := directChild(parent, name)
		if group == nil || group.Runnable() ||
			(i == 0 && !strings.HasPrefix(group.Short, syscmd.SystemCommandPrefix)) {
			return fmt.Errorf("missing system command group %q", strings.Join(path, " "))
		}
		parent = group
	}
	for _, existing := range parent.Commands() {
		if existing.Name() == child.Name() || existing.HasAlias(child.Name()) {
			return fmt.Errorf("duplicate command %q under %q", child.Name(), parent.CommandPath())
		}
	}
	parent.AddCommand(child)
	return nil
}

func directChild(parent *cobra.Command, name string) *cobra.Command {
	for _, child := range parent.Commands() {
		if child.Name() == name {
			return child
		}
	}
	return nil
}
