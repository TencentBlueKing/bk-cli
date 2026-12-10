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
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/TencentBlueKing/bk-cli/internal/output"
	"github.com/TencentBlueKing/bk-cli/internal/skillpkg"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

func marketSpec(stage string, headers []string) syslib.RequestSpec {
	return syslib.RequestSpec{
		GatewayName: "bk-apigateway", Method: http.MethodGet, Stage: stage, Headers: headers,
		AuthConfig: &syslib.AuthConfig{AppVerifiedRequired: true},
	}
}

func newSkillsSearchCmd(deps systemcmd.BuildDeps) *cobra.Command {
	var stage string
	var headers []string
	cmd := &cobra.Command{
		Use:   "search",
		Short: "Search the gateway Skill marketplace",
		Args:  cobra.NoArgs,
		Example: `  bk-cli skills search --keyword monitor
  bk-cli skills search --tag apigateway --limit 20 --offset 20
  bk-cli skills search --jq '.data.data.results[] | {skill_id, version}'`,
	}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		limit, _ := cmd.Flags().GetInt("limit")
		if err := systemcmd.ValidatePositiveIntFlagIfChanged(
			"limit",
			limit,
			cmd.Flags().Changed("limit"),
		); err != nil {
			return err
		}
		offset, _ := cmd.Flags().GetInt("offset")
		if err := systemcmd.ValidateNonNegativeIntFlag("offset", offset); err != nil {
			return err
		}
		query := map[string]any{}
		for _, key := range []string{"keyword", "tag", "type", "order_by"} {
			if cmd.Flags().Changed(key) {
				query[key], _ = cmd.Flags().GetString(key)
			}
		}
		if cmd.Flags().Changed("limit") {
			query["limit"] = limit
		}
		if cmd.Flags().Changed("offset") {
			query["offset"] = offset
		}
		params, err := systemcmd.MarshalJSON(query)
		if err != nil {
			return err
		}
		runtime, err := systemcmd.ResolveRuntime(deps)
		if err != nil {
			return err
		}
		spec := marketSpec(stage, headers)
		spec.Path = "/api/v2/open/skills/"
		spec.ParamsJSON = params
		return systemcmd.ExecuteRequest(cmd, runtime, "skills search", spec, nil)
	}
	cmd.Flags().String("keyword", "", "Search names, descriptions, tags and related gateways")
	cmd.Flags().String("tag", "", "Exact tag match (case insensitive)")
	cmd.Flags().String("type", "", "platform or gateway; omitted means all")
	cmd.Flags().String("order_by", "", "-published_time (server default), -download_count or name")
	cmd.Flags().Int("limit", 10, "Positive page size; server default 10")
	cmd.Flags().Int("offset", 0, "Nonnegative offset; server default 0")
	systemcmd.AddCommonRequestFlagsWithoutBody(cmd, &stage, &headers)
	return cmd
}

type marketDownload struct {
	id, version, output, dir, stage string
	headers                         []string
	force                           bool
	plan                            map[string]any
}

func newSkillsDownloadCmd(deps systemcmd.BuildDeps) *cobra.Command {
	var opts marketDownload
	cmd := &cobra.Command{
		Use:   "download",
		Short: "Download a marketplace Skill zip or extract its complete directory",
		Args:  cobra.NoArgs,
		Example: `  bk-cli skills download --skill_id p_bk-apigateway-skill-creator
  bk-cli skills download --skill_id g_demo_release --version 1.0.0 --dir .claude/skills
  bk-cli --dry-run skills download --skill_id p_demo --output ./demo.zip`,
	}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if strings.TrimSpace(opts.id) == "" {
			return output.UserError(
				"missing_param",
				"--skill_id is required",
				"Run: bk-cli skills search --keyword <keyword>",
			)
		}
		if cmd.Flags().Changed("output") && cmd.Flags().Changed("dir") {
			return output.UserError("invalid_argument", "--output and --dir are mutually exclusive", "")
		}
		for _, key := range []string{"output", "dir", "version"} {
			if cmd.Flags().Changed(key) {
				value, _ := cmd.Flags().GetString(key)
				if strings.TrimSpace(value) == "" {
					return output.UserError("invalid_argument", "--"+key+" cannot be empty", "")
				}
			}
		}
		// Parameter validation precedes context resolution; dry-run does not inspect paths.
		if deps.IsDryRun == nil || !deps.IsDryRun() {
			if err := opts.preflight(); err != nil {
				return skillError(err, false)
			}
		}
		runtime, err := systemcmd.ResolveRuntime(deps)
		if err != nil {
			return err
		}
		return executeMarketDownload(cmd, runtime, opts, nil)
	}
	cmd.Flags().StringVar(&opts.id, "skill_id", "", "Required; ID from skills search")
	cmd.Flags().StringVar(
		&opts.version,
		"version",
		"",
		"Optional marketplace version; omitted means online version",
	)
	cmd.Flags().StringVar(&opts.output, "output", "", "Save zip to this file (parents are created)")
	cmd.Flags().StringVar(&opts.dir, "dir", "", "Extract to <dir>/<skill-name>, preserving the complete skill")
	cmd.Flags().BoolVar(&opts.force, "force", false, "Replace an existing target after the new package is ready")
	systemcmd.AddCommonRequestFlagsWithoutBody(cmd, &opts.stage, &opts.headers)
	return cmd
}

func (opts marketDownload) preflight() error {
	target := opts.output
	if target == "" && opts.dir == "" && opts.version != "" {
		target = downloadFilename("", opts.id, opts.version)
	}
	if opts.dir != "" {
		return skillpkg.CheckDirectory(opts.dir)
	}
	if target == "" {
		return skillpkg.CheckDirectory(".")
	}
	resolved, err := skillpkg.ExpandPath(target)
	if err != nil {
		return err
	}
	return skillpkg.CheckTarget(resolved, opts.force)
}

// install receives the already validated package, never command stdout.
func executeMarketDownload(cmd *cobra.Command, runtime *syslib.Runtime, opts marketDownload,
	install func(*skillpkg.Package, string) (any, error),
) error {
	spec := marketSpec(opts.stage, opts.headers)
	spec.Path = "/api/v2/open/skills/" + url.PathEscape(opts.id) + "/download/"
	if opts.version != "" {
		params, err := systemcmd.MarshalJSON(map[string]any{"version": opts.version})
		if err != nil {
			return err
		}
		spec.ParamsJSON = params
	}
	spec.HandleResponse = func(resp *http.Response) (result any, err error) {
		defer func() { err = writeDownloadError(resp, err) }()
		// Resolve the system temporary parent before creating the download file.
		temporary, err := filepath.EvalSymlinks(os.TempDir())
		if err != nil {
			return nil, skillError(err, true)
		}
		temp, err := os.CreateTemp(temporary, "bk-cli-skill-*.zip")
		if err != nil {
			return nil, skillError(err, true)
		}
		defer func() { _ = os.Remove(temp.Name()) }()
		defer func() { _ = temp.Close() }()
		if resp.ContentLength > skillpkg.MaxDownloadSize {
			return nil, invalidDownloaded("download exceeds size limit")
		}
		size, err := io.Copy(temp, io.LimitReader(resp.Body, skillpkg.MaxDownloadSize+1))
		if err != nil {
			return nil, skillError(err, true)
		}
		if size > skillpkg.MaxDownloadSize {
			return nil, invalidDownloaded("download exceeds size limit")
		}
		if err = temp.Close(); err != nil {
			return nil, skillError(err, true)
		}
		pkg, err := skillpkg.OpenZip(temp.Name())
		if err != nil {
			return nil, skillError(err, true)
		}
		defer func() { _ = pkg.Close() }()
		filename := downloadFilename(resp.Header.Get("Content-Disposition"), opts.id, opts.version)
		version := opts.version
		if version == "" && strings.HasPrefix(filename, opts.id+"-") && strings.HasSuffix(filename, ".zip") {
			version = strings.TrimSuffix(strings.TrimPrefix(filename, opts.id+"-"), ".zip")
		}
		if install != nil {
			return install(pkg, version)
		}
		data := map[string]any{
			"skill_id": opts.id,
			"version":  version,
			"name":     pkg.Name,
			"filename": filename,
			"size":     size,
		}
		if opts.dir != "" {
			dir, err := skillpkg.ExpandPath(opts.dir)
			if err != nil {
				return nil, skillError(err, true)
			}
			result, err := pkg.Extract(dir, opts.force)
			if err != nil {
				return nil, skillError(err, true)
			}
			data["mode"] = "extract"
			data["path"] = result.Path
			data["files"] = result.Files
			data["overwritten"] = result.Overwritten
		} else {
			target := opts.output
			if target == "" {
				target = filename
			}
			target, err = skillpkg.ExpandPath(target)
			if err != nil {
				return nil, skillError(err, true)
			}
			overwritten, err := skillpkg.SaveZip(temp.Name(), target, opts.force)
			if err != nil {
				return nil, skillError(err, true)
			}
			data["mode"] = "save"
			data["path"] = target
			data["overwritten"] = overwritten
		}
		return data, nil
	}
	return systemcmd.ExecuteRequest(cmd, runtime, "skills download", spec, func(env *output.Envelope) error {
		if env.DryRun && opts.plan != nil {
			env.Data = opts.plan
		}
		if env.Status >= 300 && env.Status < 400 {
			env.Message = "Skill download endpoint must return a zip directly; " +
				"deployment returned a redirect, which was not followed"
		}
		if env.Status == http.StatusNotFound {
			env.Message = "Skill/version not found, archived, gateway disabled or invisible to this tenant; " +
				"confirm --skill_id with skills search"
		}
		// A binary endpoint only succeeds on 200, including when servers return 204/206.
		if !env.DryRun && env.Status != http.StatusOK {
			env.OK = false
		}
		return nil
	})
}

func downloadFilename(disposition, id, version string) string {
	_, params, err := mime.ParseMediaType(disposition)
	filename := params["filename"]
	if err == nil && strings.HasSuffix(filename, ".zip") && !strings.HasPrefix(filename, ".") &&
		strings.IndexFunc(filename, unicode.IsControl) < 0 && !strings.ContainsAny(filename, "/\\:") &&
		!strings.Contains(filename, "..") &&
		filepath.Base(filename) == filename {
		return filename
	}
	safe := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' ||
				r == '-' ||
				r == '.' {
				return r
			}
			return '_'
		}, s)
	}
	base := safe(id)
	if version != "" {
		base += "-" + safe(version)
	}
	base = strings.ReplaceAll(base, "..", "_")
	return base + ".zip"
}

func writeDownloadError(resp *http.Response, err error) error {
	var pending *skillDownloadError
	if !errors.As(err, &pending) {
		return err
	}
	parts := []string{pending.message}
	for _, key := range []string{"X-Request-Id", "X-Bkapi-Request-Id"} {
		value := resp.Header.Get(key)
		if value != "" && len(value) <= 256 && strings.IndexFunc(value, unicode.IsControl) < 0 {
			parts = append(parts, key+": "+value)
		}
	}
	return output.PrintError(pending.exitCode, pending.code, strings.Join(parts, "; "), pending.hint)
}

// Download errors are printed once, after the callback attaches safe trace IDs.
type skillDownloadError struct {
	exitCode            int
	code, message, hint string
}

func (e *skillDownloadError) Error() string { return e.code + ": " + e.message }

func invalidDownloaded(message string) error {
	return &skillDownloadError{
		output.ExitCodeSystemError,
		"invalid_skill_package",
		message,
		"Download count has already increased; no automatic retry",
	}
}

func skillError(err error, downloaded bool) error {
	hint := ""
	if downloaded {
		hint = "Download count has already increased; no automatic retry"
	}
	code, exitCode := "skill_write_error", output.ExitCodeSystemError
	switch {
	case errors.Is(err, skillpkg.ErrTargetExists):
		code, exitCode = "target_exists", output.ExitCodeUserError
		hint = strings.TrimSpace("Use --force to replace the existing target. " + hint)
	case errors.Is(err, skillpkg.ErrUnsafePath):
		code, exitCode = "invalid_argument", output.ExitCodeUserError
	case errors.Is(err, skillpkg.ErrInvalidPackage):
		code = "invalid_skill_package"
	}
	if downloaded {
		return &skillDownloadError{exitCode, code, err.Error(), hint}
	}
	return output.PrintError(exitCode, code, err.Error(), hint)
}
