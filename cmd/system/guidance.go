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

package system

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/affordance"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
)

// BindGuidance adds optional offline help after all systems have been registered.
func BindGuidance(root *cobra.Command, files fs.FS) {
	if files == nil {
		return
	}
	for _, group := range root.Commands() {
		if strings.HasPrefix(group.Short, systemCommandPrefix) {
			bindHelp(group, NewGuidanceResolver(root, files, group.Name()))
		}
	}
}

// NewGuidanceResolver checks references against canonical names in the registered system tree.
func NewGuidanceResolver(root *cobra.Command, files fs.FS, system string) affordance.Resolver {
	return affordance.NewResolver(files, system, func(path string) bool {
		cmd := root
		for name := range strings.SplitSeq(strings.TrimPrefix(path, "bk-cli "), " ") {
			children := cmd.Commands()
			i := slices.IndexFunc(children, func(child *cobra.Command) bool { return child.Name() == name })
			if i < 0 {
				return false
			}
			cmd = children[i]
			if cmd.Parent() == root && !strings.HasPrefix(cmd.Short, systemCommandPrefix) {
				return false
			}
		}
		return true
	})
}

func bindHelp(cmd *cobra.Command, resolve affordance.Resolver) {
	// Capture each original handler before Cobra can inherit a wrapped parent.
	for _, child := range cmd.Commands() {
		bindHelp(child, resolve)
	}
	original := cmd.HelpFunc()
	cmd.SetHelpFunc(func(c *cobra.Command, args []string) {
		full, _ := c.Flags().GetBool(syslib.ActionBodySchemaFlagName)
		if full {
			original(c, args)
			return
		}
		g, err := resolve(c.CommandPath())
		if err != nil || g == nil {
			original(c, args)
			return
		}
		if c.Flags().Lookup(syslib.ActionBodySchemaFlagName) != nil {
			writeYAMLActionHelpWithSchemaHint(c, g)
			return
		}

		writeHelpWithGuidance(c, g)
	})
}

func writeHelpWithGuidance(c *cobra.Command, g *affordance.Guidance) {
	out := c.OutOrStdout()
	description := c.Long
	if description == "" {
		description = c.Short
	}
	if description != "" {
		_, _ = fmt.Fprintf(out, "%s\n\n", strings.TrimRight(description, " \t\r\n"))
	}

	// Keep Cobra's formatting. Search from the end so an example can contain a Flags: line.
	usage := c.UsageString()
	pos := strings.LastIndex(usage, "\nFlags:\n")
	if pos < 0 {
		pos = strings.LastIndex(usage, "\nGlobal Flags:\n")
	}
	if pos < 0 {
		pos = len(usage)
	}
	_, _ = fmt.Fprintln(out, strings.TrimRight(usage[:pos], "\n"))
	writeGuidance(c, g)
	_, _ = fmt.Fprint(out, usage[pos:])
}

func writeGuidance(c *cobra.Command, g *affordance.Guidance) {
	if g == nil {
		return
	}
	out := c.OutOrStdout()
	group := c.HasSubCommands()
	if g.Summary != "" || (!group && len(g.AvoidWhen)+len(g.Prerequisites)+len(g.Tips) > 0) {
		_, _ = fmt.Fprintln(out, "\nGuidance:")
	}
	if g.Summary != "" {
		_, _ = fmt.Fprintln(out, " ", g.Summary)
	}
	if !group {
		writeItems := func(label string, items []string) {
			for _, item := range items {
				_, _ = fmt.Fprintf(out, "  %s: %s\n", label, item)
			}
		}
		writeItems("Avoid when", g.AvoidWhen)
		writeItems("Prerequisites", g.Prerequisites)
		writeItems("Tips", g.Tips)
	}
	if len(g.Skills) > 0 {
		_, _ = fmt.Fprintln(out, "\nSkills:")
		for _, skill := range g.Skills {
			_, _ = fmt.Fprintf(out, "  bk-cli skills read %s --raw\n", skill)
		}
	}
}
