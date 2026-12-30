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
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/TencentBlueKing/bk-cli/internal/output"
)

func TestSystemHelpExamples(t *testing.T) {
	root := newRootCmd()
	var visit func(*cobra.Command)
	visit = func(cmd *cobra.Command) {
		for _, child := range cmd.Commands() {
			if child.IsAvailableCommand() {
				visit(child)
			}
		}
		if cmd.HasAvailableSubCommands() || (!isSystemCommandPath(cmd) && !strings.HasPrefix(cmd.Name(), "+")) {
			return
		}
		if strings.TrimSpace(cmd.Short) == "" {
			t.Errorf("%s needs a short description", cmd.CommandPath())
		}
		found := false
		for _, example := range parseCLIExamples(cmd.Example, 1) {
			location := fmt.Sprintf("%s example line %d", cmd.CommandPath(), example.line)
			target, err := checkCLIExample(t, root, location, example, false, nil)
			if err != nil {
				t.Errorf("%s: %v", location, err)
			}
			found = found || (err == nil && target == cmd.CommandPath())
		}
		if !found {
			t.Errorf("%s needs a runnable example with its full path", cmd.CommandPath())
		}
	}
	visit(root)
}

func TestSkillExamples(t *testing.T) {
	repo := os.DirFS("..")
	root := newRootCmd()
	for _, cmd := range root.Commands() {
		if !cmd.IsAvailableCommand() || !isSystemCommandPath(cmd) {
			continue
		}
		name := path.Join("skills", "bk-cli-"+cmd.Name(), "SKILL.md")
		if info, err := fs.Stat(repo, name); err != nil || info.IsDir() {
			t.Errorf("%s: missing usage skill at %s", cmd.CommandPath(), name)
		}
	}
	err := fs.WalkDir(repo, "skills", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || path.Ext(name) != ".md" {
			return err
		}
		contents, err := fs.ReadFile(repo, name)
		if err != nil {
			return err
		}
		if path.Base(name) == "SKILL.md" {
			meta, ok := parseSkillFrontMatter(contents)
			if !ok || meta.Name != path.Base(path.Dir(name)) || strings.TrimSpace(meta.Description) == "" {
				t.Errorf("%s: invalid skill frontmatter", name)
			}
		}
		checkSkillMarkdown(t, root, repo, name, string(contents))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

var (
	markdownLink       = regexp.MustCompile(`\]\(([^\s)]+)\)`)
	skillReadSpan      = regexp.MustCompile("`(bk-cli skills read [^`]+)`")
	examplePlaceholder = regexp.MustCompile(`<[^<>]+>|\[\.\.\.\]|\{\.\.\.\}|^\.\.\.$`)
)

func checkSkillMarkdown(t *testing.T, root *cobra.Command, repo fs.FS, name, contents string) {
	var fence string
	var shell bool
	var block strings.Builder
	start := 0
	for i, line := range strings.Split(contents, "\n") {
		trimmed := strings.TrimSpace(line)
		if marker := strings.TrimLeft(trimmed, "`"); len(trimmed)-len(marker) >= 3 {
			ticks := trimmed[:len(trimmed)-len(marker)]
			if fence == "" {
				fence = ticks
				start = i + 2
				switch strings.TrimSpace(marker) {
				case "bash", "shell", "sh", "zsh":
					shell = true
				case "":
					t.Errorf("%s:%d: fenced code block needs a language", name, i+1)
				}
				continue
			}
			if len(ticks) >= len(fence) && marker == "" {
				if shell {
					checkSkillBlock(t, root, repo, name, block.String(), start)
				}
				block.Reset()
				fence, shell = "", false
				continue
			}
		}
		if fence != "" {
			if shell {
				block.WriteString(line)
				block.WriteByte('\n')
			}
			continue
		}
		for _, match := range markdownLink.FindAllStringSubmatch(line, -1) {
			ref, _, _ := strings.Cut(match[1], "#")
			if ref == "" || strings.Contains(ref, ":") {
				continue
			}
			if _, err := fs.Stat(repo, path.Join(path.Dir(name), ref)); err != nil {
				t.Errorf("%s:%d: missing relative link %q", name, i+1, ref)
			}
		}
		for _, match := range skillReadSpan.FindAllStringSubmatch(line, -1) {
			if !examplePlaceholder.MatchString(match[1]) {
				checkSkillBlock(t, root, repo, name, match[1], i+1)
			}
		}
	}
	if fence != "" {
		t.Errorf("%s:%d: unclosed fenced code block", name, start-1)
	}
}

func checkSkillBlock(t *testing.T, root *cobra.Command, repo fs.FS, name, block string, start int) {
	t.Helper()
	for _, example := range parseCLIExamples(block, start) {
		location := fmt.Sprintf("%s:%d", name, example.line)
		if _, err := checkCLIExample(t, root, location, example, true, repo); err != nil {
			t.Errorf("%s: %v", location, err)
		}
	}
}

func checkCLIExample(
	t *testing.T,
	root *cobra.Command,
	location string,
	example cliExample,
	skill bool,
	repo fs.FS,
) (string, error) {
	t.Helper()
	if example.err != "" {
		return "", fmt.Errorf("%s", example.err)
	}
	if example.dynamic {
		t.Logf("%s: warning: expansion prevents static validation", location)
		return "", nil
	}
	if example.shell {
		t.Logf("%s: warning: only the literal bk-cli invocation is checked", location)
	}

	argv := normalizeSystemCommandBoolArgs(root, example.args)
	cmd, args, err := root.Find(argv)
	if err != nil {
		return "", err
	}
	if cmd.DisableFlagParsing {
		t.Logf("%s: warning: %s uses command-specific argument parsing", location, cmd.CommandPath())
		return "", nil
	}
	if err := replaceExamplePlaceholders(cmd, args, skill); err != nil {
		return "", err
	}
	scratch := newExampleFlagParser(cmd)
	if err := scratch.ParseFlags(args); err != nil {
		return "", err
	}
	positional := scratch.Flags().Args()
	if err := cmd.ValidateArgs(positional); err != nil {
		return "", err
	}
	if cmd.Args == nil && isSystemCommandPath(cmd) && len(positional) > 0 {
		return "", fmt.Errorf("unexpected argument %q", positional[0])
	}
	help, _ := scratch.Flags().GetBool("help")
	if help {
		return "", nil
	}
	if cmd == root || !cmd.Runnable() {
		return "", fmt.Errorf("missing command under %s", cmd.CommandPath())
	}
	if err := checkInvocationFlags(scratch); err != nil {
		return "", err
	}
	if cmd.Name() != "help" && scratch.Flags().Changed("body-schema") {
		return "", fmt.Errorf("--body-schema requires --help")
	}
	if err := checkExampleBody(scratch); err != nil {
		return "", err
	}
	if repo != nil && cmd.CommandPath() == "bk-cli skills read" {
		name, file, err := parseSkillReadTarget(positional)
		if err != nil {
			return "", err
		}
		if file == "" {
			file = "SKILL.md"
		}
		if info, err := fs.Stat(repo, path.Join("skills", name, file)); err != nil || info.IsDir() {
			return "", fmt.Errorf("unknown skill file %s/%s", name, file)
		}
	}
	return cmd.CommandPath(), nil
}

// Copy the actual flags and Cobra group annotations. pflag values are
// mutable, so give the parser its own destinations for each example.
func newExampleFlagParser(cmd *cobra.Command) *cobra.Command {
	cmd.InitDefaultHelpFlag()
	cmd.InheritedFlags()
	scratch := &cobra.Command{Use: cmd.Name()}
	scratch.SetOut(io.Discard)
	scratch.SetErr(io.Discard)
	definitions := pflag.NewFlagSet(cmd.Name(), pflag.ContinueOnError)
	cmd.Flags().VisitAll(func(flag *pflag.Flag) {
		local := *flag
		name := flag.Name
		switch flag.Value.Type() {
		case "bool":
			definitions.Bool(name, false, "")
		case "int":
			definitions.Int(name, 0, "")
		case "int64":
			definitions.Int64(name, 0, "")
		case "duration":
			definitions.Duration(name, 0, "")
		case "stringArray":
			definitions.StringArray(name, nil, "")
		case "stringSlice":
			definitions.StringSlice(name, nil, "")
		case "uint":
			definitions.Uint(name, 0, "")
		case "uint64":
			definitions.Uint64(name, 0, "")
		case "float64":
			definitions.Float64(name, 0, "")
		case "intSlice":
			definitions.IntSlice(name, nil, "")
		case "expression":
			jq := &cobra.Command{}
			output.AddJQFlag(jq)
			local.Value = jq.Flags().Lookup("jq").Value
		case "string", "func":
			// The production func value can mutate command options.
			definitions.String(name, flag.DefValue, "")
		default:
			local.Value = unsupportedExampleFlag{kind: flag.Value.Type()}
		}
		if definition := definitions.Lookup(name); definition != nil {
			local.Value = definition.Value
		}
		local.Changed = false
		scratch.Flags().AddFlag(&local)
	})
	return scratch
}

type unsupportedExampleFlag struct{ kind string }

func (v unsupportedExampleFlag) Type() string   { return v.kind }
func (v unsupportedExampleFlag) String() string { return "" }
func (v unsupportedExampleFlag) Set(string) error {
	return fmt.Errorf("example checker does not support flag type %s", v.kind)
}

// A quoted Skill placeholder is checked only in a resolved value position.
// Keep concrete surrounding text and use a sample matching the flag type.
func replaceExamplePlaceholders(cmd *cobra.Command, args []string, skill bool) error {
	var valueFlag *pflag.Flag
	for i, arg := range args {
		current := valueFlag
		valueFlag = nil
		prefix, value := "", arg
		if current == nil && strings.HasPrefix(arg, "--") {
			name, option, assigned := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
			if assigned {
				current, prefix, value = cmd.Flag(name), "--"+name+"=", option
			} else if f := cmd.Flag(name); f != nil && f.NoOptDefVal == "" {
				valueFlag = f
			}
		}
		if !examplePlaceholder.MatchString(value) {
			continue
		}
		if !skill || (current == nil && strings.HasPrefix(arg, "-")) ||
			strings.Contains(value, "...") || strings.ContainsAny(value, "|;&") {
			return fmt.Errorf("invalid placeholder %q in example", value)
		}
		sample := "sample"
		if current != nil {
			switch current.Value.Type() {
			case "bool":
				sample = "true"
			case "duration":
				sample = "1s"
			case "int", "int64", "uint", "uint64", "float64", "intSlice":
				sample = "1"
			}
			if current.Name == "body" && examplePlaceholder.FindString(value) == value {
				sample = "{}"
			}
		}
		args[i] = prefix + examplePlaceholder.ReplaceAllString(value, sample)
	}
	return nil
}

func checkInvocationFlags(cmd *cobra.Command) error {
	if err := cmd.ValidateRequiredFlags(); err != nil {
		return err
	}
	// Cobra checks presence only. The YAML runner also rejects --name ''.
	var empty error
	cmd.Flags().Visit(func(f *pflag.Flag) {
		required := f.Annotations[cobra.BashCompOneRequiredFlag]
		if len(required) > 0 && required[0] == "true" && f.Value.Type() == "string" && f.Value.String() == "" {
			empty = fmt.Errorf("required flag --%s cannot be empty", f.Name)
		}
	})
	if empty != nil {
		return empty
	}
	return cmd.ValidateFlagGroups()
}

func checkExampleBody(cmd *cobra.Command) error {
	flag := cmd.Flag("body")
	if flag == nil {
		return nil
	}
	body, _ := cmd.Flags().GetString("body")
	if strings.HasPrefix(flag.Usage, "[Required]") && strings.TrimSpace(body) == "" {
		return fmt.Errorf("missing required flag --body")
	}
	if flag.Changed && body != "-" &&
		!(strings.HasPrefix(body, "@") && len(strings.TrimSpace(body[1:])) > 0) &&
		!json.Valid([]byte(body)) {
		return fmt.Errorf("--body requires valid JSON, @file with a path, or -")
	}
	return nil
}

// The tokenizer accepts literal shell words, quotes and continuations.
// It recognizes separators, but never tries to interpret their shell effect.
type cliExample struct {
	args    []string
	line    int
	err     string
	dynamic bool
	shell   bool
}

var (
	shellAssignment     = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*=`)
	unquotedPlaceholder = regexp.MustCompile(`^<[^<>\s]+>`)
)

func parseCLIExamples(source string, line int) []cliExample {
	var out []cliExample
	var words []string
	var word strings.Builder
	var quote byte
	var wordStarted, dynamic, shell, redirect bool
	var problem string
	start := line
	pushWord := func() {
		if wordStarted && !redirect {
			words = append(words, word.String())
		}
		word.Reset()
		wordStarted = false
	}
	pushCommand := func(syntaxError string) {
		if syntaxError != "" {
			problem = syntaxError
		}
		pushWord()
		for len(words) > 0 && shellAssignment.MatchString(words[0]) {
			words = words[1:]
		}
		if len(words) > 0 && words[0] == "bk-cli" {
			out = append(
				out,
				cliExample{args: words[1:], line: start, err: problem, dynamic: dynamic, shell: shell},
			)
		}
		words, dynamic, shell, redirect, problem = nil, false, false, false, ""
	}

	for i := 0; i < len(source); i++ {
		b := source[i]
		if b == '\\' && quote != '\'' {
			if i+1 == len(source) {
				pushCommand("unfinished shell escape")
				return out
			}
			next := source[i+1]
			if next == '\n' {
				line++
				i++
				continue
			}
			if quote == 0 || strings.ContainsRune("\\\"`$", rune(next)) {
				word.WriteByte(next)
				wordStarted = true
				i++
				continue
			}
		}
		if b == '\n' {
			line++
		}
		if quote != 0 {
			if b == quote {
				quote = 0
			} else {
				if quote == '"' && (b == '$' || b == '`') {
					dynamic = true
				}
				word.WriteByte(b)
			}
			continue
		}
		switch b {
		case '\'', '"':
			quote, wordStarted = b, true
		case ' ', '\t', '\r':
			pushWord()
		case '#':
			if wordStarted {
				word.WriteByte(b)
				continue
			}
			i += strings.IndexByte(source[i:]+"\n", '\n') - 1
		case '\n', ';', '|', '&':
			shell = shell || b != '\n'
			pushCommand("")
			start = line
		case '<', '>':
			if b == '<' && unquotedPlaceholder.MatchString(source[i:]) {
				problem = "quote placeholder values to avoid shell redirection"
			}
			// In 2>file, the unquoted digits are a file descriptor, not argv.
			if word.Len() > 0 && source[i-word.Len():i] == word.String() &&
				strings.Trim(word.String(), "0123456789") == "" {
				word.Reset()
				wordStarted = false
			}
			pushWord()
			shell, redirect = true, true
		default:
			if b == '$' || b == '`' || b == '*' || b == '?' || b == '(' || b == '[' {
				dynamic = true
			}
			wordStarted = true
			word.WriteByte(b)
		}
	}
	if quote != 0 {
		pushCommand("unclosed shell quote")
	} else {
		pushCommand("")
	}
	return out
}

func TestExampleValidation(t *testing.T) {
	root := newRootCmd()
	repo := os.DirFS("..")
	const command = "bk-cli paas create_module --app_code demo "
	const task = "bk-cli devops codecc get_task_detail "
	cases := []struct {
		name, source, problem string
		skill                 bool
	}{
		{"continued JSON", command + "--body \\\n'{\n\"name\":\"demo --not-a-flag\"\n}'", "", false},
		{"required flags isolated", command + "--body '{}'\n" + command, "missing required flag --body", false},
		{
			"empty required string",
			"bk-cli devops pipeline get_build_list --projectId '' --pipelineId pipe-1",
			"projectId",
			false,
		},
		{"stderr redirection", task + "--taskId 123 2>/dev/null", "", true},
		{"required flag", task, "taskId", false},
		{"unknown flag", task + "--taskId 123 --renamed 2", "unknown flag", false},
		{"flag type", task + "--taskId invalid", "invalid argument", false},
		{"extra positional", task + "--taskId 123 extra", "unknown command", false},
		{"bad second path", task + "--taskId 123; bk-cli devops cc get_task_detail", "unknown command", false},
		{"unclosed quote", command + "--body '{", "unclosed shell quote", false},
		{"invalid body", command + "--body '{'", "--body requires valid JSON", false},
		{"empty file path", command + "--body @", "--body requires valid JSON", false},
		{"file and stdin inputs", command + "--body @does-not-exist\n" + command + "--body -", "", false},
		{"unsafe help placeholder", task + "--taskId '<id>'", "invalid placeholder", false},
		{"safe Skill placeholder", task + "--taskId '<id>'", "", true},
		{"unquoted placeholder", task + "--taskId <id>", "quote placeholder", true},
		{
			"unknown Skill reference",
			"bk-cli skills read bk-cli-shared/references/missing.md",
			"unknown skill file",
			true,
		},
		{"Skill reference", "bk-cli skills read bk-cli-shared references/setup.md --raw", "", true},
		{
			"exclusive flags",
			"bk-cli cmdb search_business --bk_biz_id 1 --bk_biz_ids 2",
			"none of the others",
			true,
		},
		{"static invocation in pipeline", task + "--taskId 123 --renamed 2 | cat", "unknown flag", true},
		{"dynamic argument", task + "--taskId \"$TASK_ID\"", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			examples := parseCLIExamples(tc.source, 1)
			if len(examples) == 0 {
				t.Fatal("expected at least one invocation")
			}
			var problems []string
			for _, example := range examples {
				if _, err := checkCLIExample(t, root, tc.name, example, tc.skill, repo); err != nil {
					problems = append(problems, err.Error())
				}
			}
			if tc.problem == "" && len(problems) != 0 {
				t.Fatalf("unexpected errors: %v", problems)
			}
			if tc.problem != "" && !strings.Contains(strings.Join(problems, "\n"), tc.problem) {
				t.Fatalf("expected error containing %q, got %v", tc.problem, problems)
			}
		})
	}
}
