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
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/output"
	"github.com/TencentBlueKing/bk-cli/internal/skillpkg"
	"github.com/TencentBlueKing/bk-cli/internal/skillsource"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

type skillInstallOptions struct {
	skill, agent, dir, ref, version, stage string
	global, force, copy                    bool
	headers                                []string
}

func newSkillsInstallCmd(deps systemcmd.BuildDeps) *cobra.Command {
	var opts skillInstallOptions
	cmd := &cobra.Command{
		Use:   "install <source>",
		Short: "Install a complete Skill from marketplace, GitHub or a local directory/zip",
		Args:  cobra.ExactArgs(1),
		Long: `Copy a complete Skill into an agent directory, without executing its scripts.
Default: project .agents/skills (user ~/.agents/skills with -g). Codex, Cursor,
Gemini CLI and GitHub Copilot share this location. Use --agent claude-code for
.claude/skills, -g for user scope, or --dir for a custom parent directory.
Multiple skills require --skill.
The installer records its own source/version/hash, skips identical installations,
and requires --force for different sources or modified files. It does not restore
or update upstream skills-lock.json files. --copy is accepted; all installs copy.`,
		Example: `  bk-cli skills install skillhub:p_bk-apigateway-skill-creator --agent codex
  bk-cli skills install TencentBlueKing/bk-cli --skill bk-cli-shared --agent claude-code
  bk-cli skills install ./downloaded.zip --dir ./agent-skills
  bk-cli --dry-run skills install ./local-skill -g`,
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := validateInstallFlags(cmd); err != nil {
			return err
		}
		if opts.dir != "" && (cmd.Flags().Changed("agent") || cmd.Flags().Changed("global")) {
			return output.UserError(
				"invalid_argument",
				"--dir cannot be combined with --agent or --global",
				"",
			)
		}
		target, err := installDirectory(opts)
		if err != nil {
			return err
		}
		source, err := resolveInstallSource(cmd, args[0], opts)
		if err != nil {
			return err
		}
		dryRun := deps.IsDryRun != nil && deps.IsDryRun()
		if dryRun && source.Kind != skillsource.KindHub {
			return output.WriteCommandEnvelope(
				cmd,
				&output.Envelope{
					OK:     true,
					DryRun: true,
					Data: map[string]any{
						"source": source.StableID,
						"ref":    source.Ref,
						"skill":  opts.skill,
						"dir":    target,
						"mode":   "copy",
					},
				},
			)
		}
		install := func(pkg *skillpkg.Package, version string) (any, error) {
			if opts.skill != "" && pkg.Name != opts.skill &&
				(source.Kind == skillsource.KindHub || source.Kind == skillsource.KindZIP) {
				return nil, output.UserError(
					"skill_not_found",
					fmt.Sprintf("package contains %q, requested %q", pkg.Name, opts.skill),
					"",
				)
			}
			result, err := pkg.Install(target, opts.force, source.StableID, version)
			if err != nil {
				return nil, skillError(err, source.Kind == skillsource.KindHub)
			}
			return map[string]any{
				"source":      source.StableID,
				"version":     version,
				"name":        result.Name,
				"hash":        result.Hash,
				"path":        result.Path,
				"files":       result.Files,
				"mode":        "copy",
				"state":       result.Status,
				"overwritten": result.Overwritten,
			}, nil
		}
		if source.Kind == skillsource.KindHub {
			runtime, err := systemcmd.ResolveRuntime(deps)
			if err != nil {
				return err
			}
			return executeMarketDownload(
				cmd,
				runtime,
				marketDownload{
					id:      source.Location,
					version: opts.version,
					stage:   opts.stage,
					headers: opts.headers,
				},
				install,
			)
		}
		directory := source.Location
		version := "local"
		if source.Kind == skillsource.KindGitHub {
			ctx, cancel := context.WithTimeout(cmd.Context(), 2*time.Minute)
			defer cancel()
			checkout, err := skillsource.FetchGitHub(ctx, source)
			if err != nil {
				return output.SystemError(
					"skill_source_error",
					err.Error(),
					"Check git installation, network and existing Git authentication",
				)
			}
			defer func() { _ = checkout.Cleanup() }()
			directory = checkout.Directory
			version = checkout.Commit
			if checkout.Source != "" {
				source.StableID = checkout.Source
			}
		}
		var pkg *skillpkg.Package
		if source.Kind == skillsource.KindZIP {
			pkg, err = skillpkg.OpenZip(directory)
		} else {
			candidates, discoverErr := skillsource.Discover(directory, opts.skill)
			if discoverErr != nil {
				return output.UserError("skill_not_found", discoverErr.Error(), "")
			}
			if len(candidates) != 1 {
				names := make([]string, 0, len(candidates))
				for _, candidate := range candidates {
					names = append(names, candidate.Name)
				}
				return output.UserError(
					"skill_selection_required",
					"Select one Skill: "+strings.Join(names, ", "),
					"Repeat with --skill <name>",
				)
			}
			pkg, err = skillpkg.OpenLocal(candidates[0].Directory)
		}
		if err != nil {
			return skillError(err, false)
		}
		defer func() { _ = pkg.Close() }()
		data, err := install(pkg, version)
		if err != nil {
			return err
		}
		return output.WriteCommandEnvelope(cmd, output.SuccessData(data))
	}
	cmd.Flags().StringVar(&opts.skill, "skill", "", "Select one Skill by its frontmatter name")
	cmd.Flags().StringVar(
		&opts.agent,
		"agent",
		"",
		"Target agent: codex, cursor, gemini-cli, github-copilot or claude-code; default .agents/skills",
	)
	cmd.Flags().BoolVarP(&opts.global, "global", "g", false, "Use user scope instead of project scope")
	cmd.Flags().StringVar(&opts.dir, "dir", "", "Custom parent directory (exclusive with --agent/--global)")
	cmd.Flags().StringVar(&opts.ref, "ref", "", "GitHub branch, tag or commit; disambiguates tree URLs")
	cmd.Flags().StringVar(&opts.version, "version", "", "Marketplace version; omitted installs the online version")
	cmd.Flags().BoolVar(
		&opts.copy,
		"copy",
		false,
		"Compatibility flag; installs always copy the complete directory",
	)
	cmd.Flags().BoolVar(&opts.force, "force", false, "Replace conflicting or locally modified installations")
	systemcmd.AddCommonRequestFlagsWithoutBody(cmd, &opts.stage, &opts.headers)
	return cmd
}

func installDirectory(opts skillInstallOptions) (string, error) {
	if opts.dir != "" {
		dir, err := skillpkg.ExpandPath(opts.dir)
		if err != nil {
			return "", skillError(err, false)
		}
		return dir, nil
	}
	relative := ".agents/skills"
	switch opts.agent {
	case "", "codex", "cursor", "gemini-cli", "github-copilot":
	case "claude-code":
		relative = ".claude/skills"
	default:
		return "", output.UserError(
			"invalid_argument",
			"--agent must be codex, cursor, gemini-cli, github-copilot or claude-code",
			"Use --dir for another agent",
		)
	}
	if opts.global {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", skillError(err, false)
		}
		relative = filepath.Join(home, relative)
	}
	absolute, err := filepath.Abs(relative)
	if err != nil {
		return "", skillError(err, false)
	}
	return absolute, nil
}

func validateInstallFlags(cmd *cobra.Command) error {
	for _, flag := range []string{"skill", "agent", "dir", "ref", "version"} {
		if cmd.Flags().Changed(flag) {
			value, _ := cmd.Flags().GetString(flag)
			if strings.TrimSpace(value) == "" {
				return output.UserError("invalid_argument", "--"+flag+" cannot be empty", "")
			}
		}
	}
	return nil
}

func resolveInstallSource(cmd *cobra.Command, input string, opts skillInstallOptions) (skillsource.Source, error) {
	source, err := skillsource.Parse(input, opts.ref)
	if err != nil {
		return skillsource.Source{}, output.UserError(
			"invalid_source",
			err.Error(),
			"Use skillhub:<id>, owner/repo, a GitHub URL, or a local directory/zip",
		)
	}
	if source.Kind != skillsource.KindHub && opts.version != "" {
		return skillsource.Source{}, output.UserError(
			"invalid_argument",
			"--version is only supported for marketplace sources",
			"Use --ref for GitHub",
		)
	}
	if source.Kind != skillsource.KindGitHub && opts.ref != "" {
		return skillsource.Source{}, output.UserError(
			"invalid_argument",
			"--ref is only supported for GitHub sources",
			"",
		)
	}
	if source.Kind != skillsource.KindHub &&
		(cmd.Flags().Changed("stage") || cmd.Flags().Changed("header")) {
		return skillsource.Source{}, output.UserError(
			"invalid_argument",
			"--stage and --header are only supported for marketplace sources",
			"",
		)
	}
	return source, nil
}
