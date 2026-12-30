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
	"bytes"
	"io/fs"
	"os"
	"path"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/TencentBlueKing/bk-cli/internal/output"
	syslib "github.com/TencentBlueKing/bk-cli/internal/system"
	systemcmd "github.com/TencentBlueKing/bk-cli/internal/systemcmd"
)

func TestSystemCatalogContract(t *testing.T) {
	specs := systemCatalog()
	disk := os.DirFS(".")
	byName := make(map[string]bool)
	for _, spec := range specs {
		byName[spec.Name] = true
		for _, name := range []string{path.Join(spec.Name, "spec.go"), spec.Name + ".go"} {
			info, err := fs.Stat(disk, name)
			if err != nil {
				t.Errorf("system %q requires %s: %v", spec.Name, name, err)
			} else if !info.Mode().IsRegular() {
				t.Errorf("system %q requires a file at %s", spec.Name, name)
			}
		}
	}

	references := make(map[string]string)
	groups := make(map[string]bool)
	actions := make(map[string]*syslib.Action)
	var collect func([]systemcmd.SystemSpec, string, string)
	collect = func(specs []systemcmd.SystemSpec, dir, command string) {
		for _, spec := range specs {
			groupDir := path.Join(dir, spec.Name)
			groupPath := command + " " + spec.Name
			groups[groupPath] = true
			if spec.YAMLFile != "" {
				checked := checkYAMLReference(t, disk, spec, groupDir)
				if previous, exists := references[spec.YAMLFile]; exists {
					t.Errorf("%s is used by both %s and %s", spec.YAMLFile, previous, groupPath)
				}
				references[spec.YAMLFile] = groupPath
				if checked != nil {
					for _, action := range checked.Actions {
						actions[groupPath+" "+action.Name] = &action
					}
				}
			}
			collect(spec.Subsystems, groupDir, groupPath)
		}
	}
	collect(specs, "", "bk-cli")

	checkSystemFiles(t, disk, byName, references)
	checkSystemFiles(t, actionsFS, nil, references)
	// Invalid YAML can cause a warning or a panic while registering flags.
	if t.Failed() {
		return
	}

	root := &cobra.Command{Use: "bk-cli"}
	var warnings bytes.Buffer
	if err := registerSystemSpecs(root, specs, testBuildDeps(&warnings), actionsFS); err != nil {
		t.Fatal(err)
	}
	if warnings.Len() != 0 {
		t.Errorf("registering the system catalog emitted warnings:\n%s", warnings.String())
	}
	checkRegisteredSystems(t, root, groups, actions)
}

func checkYAMLReference(t *testing.T, disk fs.FS, spec systemcmd.SystemSpec, groupDir string) *syslib.System {
	t.Helper()
	expected := path.Join(groupDir, "actions.yaml")
	if spec.YAMLFile != expected {
		t.Errorf("%s must use YAML file %s, got %s", groupDir, expected, spec.YAMLFile)
		return nil
	}
	diskData, err := fs.ReadFile(disk, expected)
	if err != nil {
		t.Errorf("reading %s: %v", expected, err)
		return nil
	}
	embedded, err := fs.ReadFile(actionsFS, expected)
	if err != nil || !bytes.Equal(diskData, embedded) {
		t.Errorf("%s must be embedded and match the file on disk: %v", expected, err)
		return nil
	}
	sys, err := loadCheckedActionYAML(diskData)
	if err != nil {
		t.Errorf("%s: %v", expected, err)
		return nil
	}
	if sys.Name != spec.Name {
		t.Errorf("%s declares name %q, want %q", expected, sys.Name, spec.Name)
	}
	return sys
}

func checkSystemFiles(t *testing.T, source fs.FS, dirs map[string]bool, references map[string]string) {
	t.Helper()
	err := fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && name != "." {
			switch entry.Name() {
			case "testdata", "testutil", "internal":
				return fs.SkipDir
			}
			if dirs != nil && path.Dir(name) == "." && !dirs[name] {
				t.Errorf("system directory %s is missing from the catalog", name)
			}
		}
		if entry.Name() == "actions.yaml" {
			depth := strings.Count(name, "/")
			if depth != 1 && depth != 2 {
				t.Errorf("%s must be inside a system or one-level subsystem", name)
			}
			if _, ok := references[name]; !ok {
				t.Errorf("%s is not referenced by a SystemSpec", name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkRegisteredSystems(
	t *testing.T, root *cobra.Command, groups map[string]bool, actions map[string]*syslib.Action,
) {
	t.Helper()
	// These commands read profile files locally and do not accept gateway stage
	// or headers. Keep the exact public paths so network actions cannot opt out.
	localOnly := map[string]bool{
		"bk-cli monitor profile list": true,
		"bk-cli monitor profile show": true,
	}
	var visit func(*cobra.Command)
	visit = func(cmd *cobra.Command) {
		current := cmd.CommandPath()
		group := groups[current]
		if group != cmd.HasSubCommands() || group && !cmd.HasAvailableSubCommands() {
			t.Errorf(
				"%s must match the catalog's system and subsystem groups, each with available children",
				current,
			)
		}
		if group && cmd.Parent() == root && !strings.HasPrefix(cmd.Short, systemCommandPrefix) {
			t.Errorf("%s must be marked as a system", current)
		}
		delete(groups, current)

		if !group && cmd.IsAvailableCommand() {
			action := actions[current]
			delete(actions, current)
			checkSystemActionFlags(t, cmd, action, localOnly[current])
			delete(localOnly, current)
		}
		for _, child := range cmd.Commands() {
			visit(child)
		}
	}
	for _, cmd := range root.Commands() {
		visit(cmd)
	}
	for group := range groups {
		t.Errorf("catalog group %s is missing from the command tree", group)
	}
	for action := range actions {
		t.Errorf("YAML action %s is missing from the command tree", action)
	}
	for action := range localOnly {
		t.Errorf("remove stale local-only exception for %s", action)
	}
}

func checkSystemActionFlags(t *testing.T, cmd *cobra.Command, action *syslib.Action, localOnly bool) {
	t.Helper()
	flags := cmd.LocalNonPersistentFlags()
	check := func(name, kind, value string) {
		t.Helper()
		f := flags.Lookup(name)
		if f == nil {
			t.Errorf("%s must provide --%s", cmd.CommandPath(), name)
		} else if f.Value.Type() != kind || f.DefValue != value || f.Hidden || f.Shorthand != "" {
			t.Errorf("%s --%s must be visible and have type %s, default %q and no shorthand",
				cmd.CommandPath(), name, kind, value)
		}
	}

	check("jq", "expression", "")
	shared := &cobra.Command{}
	output.AddJQFlag(shared)
	if jq := flags.Lookup("jq"); jq != nil {
		if reflect.TypeOf(jq.Value) != reflect.TypeOf(shared.Flag("jq").Value) || jq.Value.Set("[") == nil {
			t.Errorf("%s --jq must use output.AddJQFlag and reject invalid expressions", cmd.CommandPath())
		}
	}
	if localOnly {
		if action != nil || flags.Lookup("stage") != nil || flags.Lookup("header") != nil {
			t.Errorf("%s no longer qualifies for the local-only exception", cmd.CommandPath())
		}
	} else {
		check("stage", "string", "prod")
		check("header", "stringArray", "[]")
	}
	if action != nil || flags.Lookup("body") != nil {
		check("body", "string", "")
	}
	schema := flags.Lookup("body-schema")
	if action != nil && (schema != nil) != (action.BodySchema != "") {
		t.Errorf("%s --body-schema must match the YAML body_schema declaration", cmd.CommandPath())
	}
	if schema != nil {
		check("body-schema", "bool", "false")
	}

	if cmd.Flag("format") != nil {
		t.Errorf("%s defines the reserved flag --format", cmd.CommandPath())
	}
	if action == nil {
		return
	}
	expected := map[string]bool{"stage": true, "body": true, "header": true, "jq": true, "help": true}
	if action.BodySchema != "" {
		expected["body-schema"] = true
	}
	for _, param := range action.Params {
		if param.In == "header" {
			continue
		}
		name := syslib.GeneratedFlagName(param)
		expected[name] = true
		value := param.Default
		if value == "" && param.Type == "bool" {
			value = "false"
		}
		if value == "" && param.Type == "int" {
			value = "0"
		}
		check(name, param.Type, value)
		if flag := flags.Lookup(name); flag != nil {
			required := flag.Annotations[cobra.BashCompOneRequiredFlag]
			if (len(required) > 0 && required[0] == "true") != param.Required {
				t.Errorf("%s --%s must match YAML required=%t", cmd.CommandPath(), name, param.Required)
			}
		}
	}
	flags.VisitAll(func(f *pflag.Flag) {
		if !expected[f.Name] {
			t.Errorf("%s --%s is neither a shared flag nor generated from a path or query param",
				cmd.CommandPath(), f.Name)
		}
	})
}
