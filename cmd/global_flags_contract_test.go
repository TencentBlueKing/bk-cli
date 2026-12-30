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
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestSystemGlobalFlagsContract(t *testing.T) {
	root := newRootCmd()
	globals := []struct{ name, kind, shorthand, defValue, bareValue string }{
		{"context", "string", "", "", ""},
		{"dry-run", "bool", "", "false", "true"},
		{"verbose", "bool", "v", "false", "true"},
		{"insecure", "bool", "", "false", "true"},
	}
	for _, global := range globals {
		f := root.PersistentFlags().Lookup(global.name)
		if f == nil || f.Hidden || f.Value.Type() != global.kind || f.Shorthand != global.shorthand ||
			f.DefValue != global.defValue || f.NoOptDefVal != global.bareValue {
			t.Errorf("root --%s must be visible and have type %s, shorthand %q and default %q",
				global.name, global.kind, global.shorthand, global.defValue)
		}
	}

	var visit func(*cobra.Command)
	visit = func(cmd *cobra.Command) {
		for _, global := range globals {
			if cmd.InheritedFlags().Lookup(global.name) != root.PersistentFlags().Lookup(global.name) {
				t.Errorf("%s must inherit --%s without shadowing it", cmd.CommandPath(), global.name)
			}
		}
		cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
			for _, global := range globals {
				if global.shorthand != "" && f.Shorthand == global.shorthand {
					t.Errorf(
						"%s --%s uses the global shorthand -%s",
						cmd.CommandPath(),
						f.Name,
						f.Shorthand,
					)
				}
			}
		})
		for _, child := range cmd.Commands() {
			visit(child)
		}
	}
	for _, cmd := range root.Commands() {
		if isSystemCommandPath(cmd) {
			visit(cmd)
		}
	}
}
