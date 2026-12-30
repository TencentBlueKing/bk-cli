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

package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

func TestImportBoundaries(t *testing.T) {
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	module := modfile.ModulePath(mod)
	if module == "" {
		t.Fatal("missing module path in go.mod")
	}

	files := token.NewFileSet()
	err = fs.WalkDir(os.DirFS("."), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "vendor", "testdata", "node_modules", "artifacts", "bin":
				return fs.SkipDir
			}
			if name != "." && strings.HasPrefix(entry.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		src, err := parser.ParseFile(files, name, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range src.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if target, ok := strings.CutPrefix(imported, module+"/"); ok {
				if reason := invalidImport(name, target); reason != "" {
					t.Errorf("%s: import %s: %s", files.Position(spec.Pos()), target, reason)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestImportExamples(t *testing.T) {
	for _, tc := range []struct {
		file, target string
		invalid      bool
	}{
		{"internal/config/x.go", "cmd", true},
		{"internal/config/x.go", "cmd/system/job", true},
		{"cmd/system/a/b/x.go", "cmd/system/ab", true},
		{"cmd/system/a/x.go", "cmd/system/a/b", false},
		{"cmd/system/new/x.go", "cmd/auth", true},
		{"cmd/system/new/x.go", "cmd/shortcut/new", true},
		{"cmd/system/new/x.go", "cmd/system/internal/common", false},
		{"cmd/system/new/x.go", "cmd/system/testutil", true},
		{"cmd/system/new/x_test.go", "cmd/system/testutil", false},
		{"cmd/shortcut/job/x.go", "cmd/system/job", false},
	} {
		if msg := invalidImport(tc.file, tc.target); (msg != "") != tc.invalid {
			t.Errorf("%s imports %s: unexpected verdict %q", tc.file, tc.target, msg)
		}
	}
}

// A new system is subject to the same boundaries before registration.
func invalidImport(file, target string) string {
	in := func(pkg, root string) bool { return pkg == root || strings.HasPrefix(pkg, root+"/") }
	if in(file, "internal") && in(target, "cmd") {
		return "internal packages cannot import commands"
	}
	if !strings.HasSuffix(file, "_test.go") && strings.Contains("/"+target+"/", "/testutil/") {
		return "test helpers are only available to tests"
	}
	if !in(file, "cmd/system") || !in(target, "cmd") {
		return ""
	}
	if in(target, "cmd/shortcut") {
		return "systems cannot import shortcuts"
	}
	if !in(target, "cmd/system") {
		return "use shared helpers instead of root commands"
	}
	system := func(pkg string) string {
		name, _, _ := strings.Cut(strings.TrimPrefix(pkg+"/", "cmd/system/"), "/")
		switch name {
		case "testutil", "internal":
			return ""
		}
		return name
	}
	source, dest := system(path.Dir(file)), system(target)
	if source != "" && dest != "" && source != dest {
		return "move shared logic out of system implementations"
	}
	return ""
}
