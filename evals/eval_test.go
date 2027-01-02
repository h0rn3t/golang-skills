package evals_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// versionClaim matches an inline Go version claim such as "Go 1.26+" or
// "(Go 1.27)". Any SKILL.md that carries one is version-sensitive.
var versionClaim = regexp.MustCompile(`\bGo 1\.[0-9]+`)

func repoRoot(t *testing.T) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func findAllScripts(t *testing.T) []string {
	t.Helper()
	root := repoRoot(t)
	matches, err := filepath.Glob(filepath.Join(root, "skills", "*", "scripts", "*.sh"))
	if err != nil {
		t.Fatalf("glob scripts: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("no scripts found")
	}
	return matches
}

func findSkillDirs(t *testing.T) []string {
	t.Helper()
	root := repoRoot(t)
	entries, err := os.ReadDir(filepath.Join(root, "skills"))
	if err != nil {
		t.Fatalf("read skills dir: %v", err)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(root, "skills", e.Name()))
		}
	}
	if len(dirs) == 0 {
		t.Fatal("no skill directories found")
	}
	return dirs
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }() // read-only; a close error loses nothing
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}
	return lines
}

func runCommand(t *testing.T, wantExit int, name string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	out, err := cmd.CombinedOutput()
	gotExit := 0
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			gotExit = exitErr.ExitCode()
		} else {
			t.Fatalf("%s %s failed to start: %v\n%s", name, strings.Join(args, " "), err, out)
		}
	}
	if gotExit != wantExit {
		t.Fatalf("%s %s exit = %d, want %d\n%s", name, strings.Join(args, " "), gotExit, wantExit, out)
	}
	return out
}

func runCommandStdout(t *testing.T, wantExit int, name string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	gotExit := 0
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			gotExit = exitErr.ExitCode()
		} else {
			t.Fatalf("%s %s failed to start: %v\nstderr:\n%s", name, strings.Join(args, " "), err, stderr.String())
		}
	}
	if gotExit != wantExit {
		t.Fatalf("%s %s exit = %d, want %d\nstdout:\n%s\nstderr:\n%s", name, strings.Join(args, " "), gotExit, wantExit, stdout.String(), stderr.String())
	}
	return stdout.Bytes()
}

func runCommandInDir(t *testing.T, dir string, wantExit int, name string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	gotExit := 0
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			gotExit = exitErr.ExitCode()
		} else {
			t.Fatalf("%s %s failed to start in %s: %v\n%s", name, strings.Join(args, " "), dir, err, out)
		}
	}
	if gotExit != wantExit {
		t.Fatalf("%s %s exit = %d, want %d in %s\n%s", name, strings.Join(args, " "), gotExit, wantExit, dir, out)
	}
	return out
}

func pathHasSuffix(got, wantSuffix string) bool {
	got = filepath.ToSlash(got)
	wantSuffix = filepath.ToSlash(wantSuffix)
	return got == wantSuffix || strings.HasSuffix(got, "/"+wantSuffix)
}

type jsonFinding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Rule    string `json:"rule"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Message string `json:"message"`
}

func requireFinding(t *testing.T, findings []jsonFinding, fileSuffix string, line int, ruleOrKind, messagePart string) {
	t.Helper()
	if messagePart == "" {
		t.Fatal("requireFinding messagePart must be non-empty; use a schema-specific helper for findings without messages")
	}
	for _, f := range findings {
		gotRule := f.Rule
		if gotRule == "" {
			gotRule = f.Kind
		}
		if pathHasSuffix(f.File, fileSuffix) && f.Line == line && gotRule == ruleOrKind && strings.Contains(f.Message, messagePart) {
			return
		}
	}
	t.Fatalf("missing finding %s:%d %s containing %q in %#v", fileSuffix, line, ruleOrKind, messagePart, findings)
}

func requireDocMissing(t *testing.T, missing []jsonFinding, fileSuffix string, line int, kind, name string) {
	t.Helper()
	for _, f := range missing {
		if pathHasSuffix(f.File, fileSuffix) && f.Line == line && f.Kind == kind && f.Name == name {
			return
		}
	}
	t.Fatalf("missing doc finding %s:%d %s %s in %#v", fileSuffix, line, kind, name, missing)
}

func requireInterfaceMissing(t *testing.T, missing []jsonFinding, fileSuffix string, line int, name string) {
	t.Helper()
	for _, f := range missing {
		if pathHasSuffix(f.File, fileSuffix) && f.Line == line && f.Name == name {
			return
		}
	}
	t.Fatalf("missing interface finding %s:%d %s in %#v", fileSuffix, line, name, missing)
}

func splitFrontmatter(content []byte) (fm, body string, ok bool) {
	s := string(content)
	lines := strings.Split(s, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", s, false
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return "", s, false
	}

	return strings.Join(lines[1:end], "\n"), strings.Join(lines[end+1:], "\n"), true
}

// parseFrontmatter extracts name, description, and body from SKILL.md content.
func parseFrontmatter(content []byte) (name, desc, body string) {
	fm, body, ok := splitFrontmatter(content)
	if !ok {
		return "", "", body
	}

	for line := range strings.SplitSeq(fm, "\n") {
		line = strings.TrimSpace(line)
		if after, found := strings.CutPrefix(line, "name:"); found {
			name = strings.TrimSpace(after)
		}
		if after, found := strings.CutPrefix(line, "description:"); found {
			desc = strings.Trim(strings.TrimSpace(after), `"'>`)
		}
	}

	// Handle multi-line description (YAML folded/literal blocks)
	if desc == "" || desc == "|" || desc == ">" {
		inDesc := false
		var descLines []string
		for line := range strings.SplitSeq(fm, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "description:") {
				inDesc = true
				rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "description:"))
				rest = strings.Trim(rest, `"'>|`)
				if rest != "" {
					descLines = append(descLines, rest)
				}
				continue
			}
			if inDesc {
				if len(line) > 0 && line[0] != ' ' && line[0] != '\t' {
					break
				}
				descLines = append(descLines, strings.TrimSpace(line))
			}
		}
		desc = strings.Join(descLines, " ")
	}

	return name, desc, body
}

// agentSkillName is the Agent Skills name shape: lowercase ASCII letters and
// digits in groups joined by single hyphens.
var agentSkillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// agentSkillsSpecErrors ports the checks of agentskills-validate@1.0.1, which
// CI ran through npx, onto this repository's frontmatter shape: one
// `key: value` line per field with a plain YAML scalar. It parses no YAML, so
// a value that would need quotes or a block scalar is rejected, not read.
func agentSkillsSpecErrors(dirName string, content []byte) []string {
	rest, ok := strings.CutPrefix(string(content), "---\n")
	if !ok {
		return []string{"SKILL.md does not open with a --- frontmatter line"}
	}
	block, _, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return []string{"frontmatter is not closed by a --- line"}
	}

	var errs []string
	fields := map[string]string{}
	for line := range strings.SplitSeq(block, "\n") {
		key, value, ok := strings.Cut(line, ": ")
		if !ok || key == "" || strings.TrimSpace(key) != key {
			errs = append(errs, fmt.Sprintf("frontmatter line %q is not a `key: value` pair at column 0", line))
			continue
		}
		if _, dup := fields[key]; dup {
			errs = append(errs, fmt.Sprintf("frontmatter key %q appears twice", key))
		}
		value = strings.TrimSpace(value)
		fields[key] = value
		// Each case is a line a YAML parser reads differently from the text:
		// an indicator opens a quote, block, flow, or alias; ": " opens a
		// nested mapping; " #" starts a comment; a bare number or keyword
		// resolves to a non-string.
		switch _, numErr := strconv.ParseFloat(value, 64); {
		case value == "":
			errs = append(errs, fmt.Sprintf("%s is empty", key))
		case strings.ContainsRune("-?:,[]{}#&*!|>'\"%@`", rune(value[0])):
			errs = append(errs, fmt.Sprintf("%s starts with the YAML indicator %q; keep it a plain scalar", key, value[0]))
		case strings.Contains(value, ": "), strings.HasSuffix(value, ":"):
			errs = append(errs, fmt.Sprintf("%s contains an unquoted colon that YAML reads as a mapping; use an em-dash", key))
		case strings.Contains(value, " #"):
			errs = append(errs, fmt.Sprintf("%s contains \" #\", which YAML reads as a comment", key))
		case numErr == nil, slices.Contains([]string{"true", "false", "null", "~"}, strings.ToLower(value)):
			errs = append(errs, fmt.Sprintf("%s value %q is not a YAML string", key, value))
		}
	}

	allowed := []string{"name", "description", "license", "allowed-tools", "metadata", "compatibility", "user-invocable"}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(allowed, key) {
			errs = append(errs, fmt.Sprintf("frontmatter field %q is not in the Agent Skills spec", key))
		}
	}

	name, ok := fields["name"]
	switch {
	case !ok:
		errs = append(errs, "frontmatter has no name")
	case len(name) > 64:
		errs = append(errs, fmt.Sprintf("name is %d characters (max 64)", len(name)))
	case !agentSkillName.MatchString(name):
		errs = append(errs, fmt.Sprintf("name %q is not lowercase letters and digits joined by single hyphens", name))
	case name != dirName:
		errs = append(errs, fmt.Sprintf("name %q does not match directory %q", name, dirName))
	}

	desc, ok := fields["description"]
	if !ok {
		errs = append(errs, "frontmatter has no description")
	} else if n := utf8.RuneCountInString(desc); n > 1024 {
		errs = append(errs, fmt.Sprintf("description is %d characters (max 1024)", n))
	}

	if n := utf8.RuneCountInString(fields["compatibility"]); n > 500 {
		errs = append(errs, fmt.Sprintf("compatibility is %d characters (max 500)", n))
	}
	return errs
}

func TestAgentSkillsSpecErrors(t *testing.T) {
	t.Parallel()
	const valid = "---\nname: go-x\ndescription: Use when testing.\n---\nbody\n"
	tests := []struct {
		name    string
		content string
		want    string // substring of one reported error; "" means valid
	}{
		{"valid", valid, ""},
		{"allowed-tools with a colon inside", "---\nname: go-x\ndescription: Use when testing.\nallowed-tools: Bash(bash:*)\n---\n", ""},
		{"no opening fence", "name: go-x\n", "does not open"},
		{"unclosed", "---\nname: go-x\ndescription: d\n", "not closed"},
		{"indented line", "---\nname: go-x\n  description: d\n---\n", "at column 0"},
		{"duplicate key", "---\nname: go-x\nname: go-x\ndescription: d\n---\n", "appears twice"},
		{"empty value", "---\nname: go-x\ndescription: \n---\n", "description is empty"},
		{"quoted value", "---\nname: go-x\ndescription: \"Use when\"\n---\n", "YAML indicator"},
		{"block scalar", "---\nname: go-x\ndescription: >\n---\n", "YAML indicator"},
		{"colon-space", "---\nname: go-x\ndescription: Use when: testing\n---\n", "unquoted colon"},
		{"comment", "---\nname: go-x\ndescription: Use when #1\n---\n", "comment"},
		{"numeric name", "---\nname: 123\ndescription: d\n---\n", "not a YAML string"},
		{"unknown field", "---\nname: go-x\ndescription: d\nversion: 1.0.0\n---\n", "not in the Agent Skills spec"},
		{"missing name", "---\ndescription: d\n---\n", "has no name"},
		{"uppercase name", "---\nname: Go-X\ndescription: d\n---\n", "single hyphens"},
		{"double hyphen", "---\nname: go--x\ndescription: d\n---\n", "single hyphens"},
		{"trailing hyphen", "---\nname: go-x-\ndescription: d\n---\n", "single hyphens"},
		{"name too long", "---\nname: " + strings.Repeat("a", 65) + "\ndescription: d\n---\n", "max 64"},
		{"directory mismatch", "---\nname: go-y\ndescription: d\n---\n", "does not match directory"},
		{"missing description", "---\nname: go-x\n---\n", "has no description"},
		{"description too long", "---\nname: go-x\ndescription: " + strings.Repeat("é", 1025) + "\n---\n", "max 1024"},
		{"compatibility too long", "---\nname: go-x\ndescription: d\ncompatibility: " + strings.Repeat("a", 501) + "\n---\n", "max 500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := agentSkillsSpecErrors("go-x", []byte(tt.content))
			if tt.want == "" {
				if len(got) != 0 {
					t.Errorf("agentSkillsSpecErrors(%q) = %q, want none", tt.content, got)
				}
				return
			}
			if !slices.ContainsFunc(got, func(e string) bool { return strings.Contains(e, tt.want) }) {
				t.Errorf("agentSkillsSpecErrors(%q) = %q, want an error containing %q", tt.content, got, tt.want)
			}
		})
	}
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}

// ---------------------------------------------------------------------------
// TestPortability - scan scripts for macOS-incompatible patterns
// ---------------------------------------------------------------------------

func TestPortability(t *testing.T) {
	t.Parallel()
	scripts := findAllScripts(t)

	// Bash 4 features; macOS ships bash 3.2. The hooks run there too.
	reBash4 := regexp.MustCompile(`declare\s+-A|\b(?:mapfile|readarray)\b|\$\{\w+(?:,,|\^\^)`)
	reGNUSed := regexp.MustCompile(`sed\s+(-[^E\s]*\s+)?'s/[^']*\\[+]`) // sed without -E using \+
	// ${s//x/"$r"}: before bash 4.3 the quotes of the replacement stay in the
	// result, so bash 3.2 prints a"Z"b and a --json string gains stray quotes.
	reQuotedReplacement := regexp.MustCompile(`\$\{\w+//[^}]*/"\$\w+"\}`)

	t.Run("NoBash4", func(t *testing.T) {
		t.Parallel()
		hooks, err := filepath.Glob(filepath.Join(repoRoot(t), "hooks", "*.sh"))
		if err != nil || len(hooks) == 0 {
			t.Fatalf("glob hooks: %v (%d found)", err, len(hooks))
		}
		for _, script := range append(slices.Clone(scripts), hooks...) {
			for i, line := range readLines(t, script) {
				if strings.HasPrefix(strings.TrimSpace(line), "#") {
					continue
				}
				if m := reBash4.FindString(line); m != "" {
					t.Errorf("%s:%d: uses %q (requires bash 4+, macOS ships 3.2)", filepath.Base(script), i+1, m)
				}
				if m := reQuotedReplacement.FindString(line); m != "" {
					t.Errorf("%s:%d: %s quotes the replacement; bash before 4.3 keeps the quotes: write it unquoted", filepath.Base(script), i+1, m)
				}
			}
		}
	})

	t.Run("NoGNUSedSyntax", func(t *testing.T) {
		t.Parallel()
		for _, script := range scripts {
			lines := readLines(t, script)
			for i, line := range lines {
				trimmed := strings.TrimSpace(line)
				if !strings.Contains(trimmed, "sed") {
					continue
				}
				if strings.Contains(trimmed, "sed -E") || strings.Contains(trimmed, "sed -i") {
					continue
				}
				if reGNUSed.MatchString(line) {
					t.Errorf("%s:%d: uses GNU sed \\+ syntax (fails on macOS BSD sed)", filepath.Base(script), i+1)
				}
			}
		}
	})

	t.Run("NoHardcodedGofmt", func(t *testing.T) {
		t.Parallel()
		reGofmtDot := regexp.MustCompile(`gofmt\s+-l\s+\.[)\s]|gofmt\s+-l\s+\.$`)
		for _, script := range scripts {
			lines := readLines(t, script)
			for i, line := range lines {
				if reGofmtDot.MatchString(line) {
					t.Errorf("%s:%d: hardcodes 'gofmt -l .' instead of using $TARGET", filepath.Base(script), i+1)
				}
			}
		}
	})
}

// ---------------------------------------------------------------------------
// TestScriptSmoke - verify all scripts accept --help and --version
// ---------------------------------------------------------------------------

func TestScriptSmoke(t *testing.T) {
	t.Parallel()
	scripts := findAllScripts(t)

	for _, script := range scripts {
		base := filepath.Base(script)

		t.Run(base+"/help", func(t *testing.T) {
			t.Parallel()
			cmd := exec.CommandContext(t.Context(), "bash", script, "--help")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("--help failed (exit %v):\n%s", err, out)
			}
		})

		t.Run(base+"/version", func(t *testing.T) {
			t.Parallel()
			cmd := exec.CommandContext(t.Context(), "bash", script, "--version")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("--version failed (exit %v):\n%s", err, out)
			}
		})
	}
}

func TestScriptSyntax(t *testing.T) {
	t.Parallel()
	for _, script := range findAllScripts(t) {
		t.Run(filepath.Base(script), func(t *testing.T) {
			t.Parallel()
			runCommand(t, 0, "bash", "-n", script)
			info, err := os.Stat(script)
			if err != nil {
				t.Fatalf("stat script: %v", err)
			}
			if info.Mode()&0111 == 0 {
				t.Fatalf("%s is not executable", script)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TestScriptFunctional - run scripts against fixture files
// ---------------------------------------------------------------------------

func TestScriptFunctional(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	fixturesDir := filepath.Join(root, "evals", "fixtures")

	scriptPath := func(skill, name string) string {
		return filepath.Join(root, "skills", skill, "scripts", name)
	}

	t.Run("CheckNaming", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-naming", "check-naming.sh")
		fixture := filepath.Join(fixturesDir, "naming", "violations.go")
		out := runCommand(t, 1, "bash", script, "--json", fixture)

		if !json.Valid(out) {
			t.Fatalf("--json output is not valid JSON:\n%s", out)
		}

		var result struct {
			Violations []jsonFinding `json:"violations"`
			Total      int           `json:"total"`
		}
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("parse JSON: %v\n%s", err, out)
		}
		if result.Total != 6 {
			t.Fatalf("expected exactly 6 naming violations, got %d\n%s", result.Total, out)
		}
		requireFinding(t, result.Violations, "evals/fixtures/naming/violations.go", 1, "bad-package-name", "too generic")
		requireFinding(t, result.Violations, "evals/fixtures/naming/violations.go", 3, "screaming-const", "BAD_NAME")
		requireFinding(t, result.Violations, "evals/fixtures/naming/violations.go", 6, "screaming-const", "ALSO_BAD")
		requireFinding(t, result.Violations, "evals/fixtures/naming/violations.go", 12, "get-prefix", "GetName")
		requireFinding(t, result.Violations, "evals/fixtures/naming/violations.go", 12, "bad-receiver", "this")
		// "Or" opens the accessor's name here, not a word of its own as in GetOrDefault.
		requireFinding(t, result.Violations, "evals/fixtures/naming/violations.go", 18, "get-prefix", "GetOrder")

		// The clean tree also holds a Get method with parameters (a lookup,
		// not an accessor), a generated file whose protoc-style getter and
		// enum constant are not the author's to rename, and violations under
		// testdata/ and _draft/, which go ./... skips and so must the script.
		clean := filepath.Join(fixturesDir, "naming", "clean")
		out = runCommand(t, 0, "bash", script, "--json", clean)
		var cleanResult struct {
			Total int `json:"total"`
		}
		if err := json.Unmarshal(out, &cleanResult); err != nil {
			t.Fatalf("parse clean JSON: %v\n%s", err, out)
		}
		if cleanResult.Total != 0 {
			t.Fatalf("clean naming fixture produced %d violations\n%s", cleanResult.Total, out)
		}

		// A second path used to replace the first, which was then never
		// checked.
		runCommand(t, 2, "bash", script, "--json", filepath.Join(fixturesDir, "naming", "violations.go"), clean)

		out = runCommand(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "no_go_files"))
		var emptyResult struct {
			Total     int    `json:"total"`
			Truncated bool   `json:"truncated"`
			Status    string `json:"status"`
		}
		if err := json.Unmarshal(out, &emptyResult); err != nil {
			t.Fatalf("parse no-Go naming JSON: %v\n%s", err, out)
		}
		if emptyResult.Total != 0 || emptyResult.Truncated || emptyResult.Status != "no_go_files" {
			t.Fatalf("unexpected no-Go naming result: %#v\n%s", emptyResult, out)
		}

		// A malformed file is reported the way check-docs reports it: the
		// other files are still checked, and the run exits 2.
		malformedDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(malformedDir, "bad.go"), []byte("package malformed\n\nfunc Broken( {\n"), 0644); err != nil {
			t.Fatalf("write malformed fixture: %v", err)
		}
		if err := os.WriteFile(filepath.Join(malformedDir, "good.go"), []byte("package util\n"), 0644); err != nil {
			t.Fatalf("write parseable malformed-dir fixture: %v", err)
		}
		out = runCommand(t, 2, "bash", script, "--json", malformedDir)
		var malformedResult struct {
			Total       int    `json:"total"`
			Truncated   bool   `json:"truncated"`
			Status      string `json:"status"`
			ParseErrors []struct {
				File string `json:"file"`
			} `json:"parse_errors"`
		}
		if err := json.Unmarshal(out, &malformedResult); err != nil {
			t.Fatalf("parse malformed naming JSON: %v\n%s", err, out)
		}
		if malformedResult.Total != 1 || malformedResult.Truncated || malformedResult.Status != "parse_error" || len(malformedResult.ParseErrors) != 1 {
			t.Fatalf("unexpected malformed naming result: %#v\n%s", malformedResult, out)
		}
	})

	t.Run("CheckDocs", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-documentation", "check-docs.sh")
		fixture := filepath.Join(fixturesDir, "docs", "violations.go")
		out := runCommand(t, 1, "bash", script, "--json", fixture)

		if !json.Valid(out) {
			t.Fatalf("--json output is not valid JSON:\n%s", out)
		}

		var result struct {
			Missing []jsonFinding `json:"missing"`
			Total   int           `json:"total"`
		}
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("parse JSON: %v\n%s", err, out)
		}
		if result.Total != 4 {
			t.Fatalf("expected exactly 4 undocumented symbols, got %d\n%s", result.Total, out)
		}
		requireDocMissing(t, result.Missing, "evals/fixtures/docs/violations.go", 1, "package", "docsbad")
		requireDocMissing(t, result.Missing, "evals/fixtures/docs/violations.go", 3, "type", "Cache")
		requireDocMissing(t, result.Missing, "evals/fixtures/docs/violations.go", 5, "function", "Map")
		requireDocMissing(t, result.Missing, "evals/fixtures/docs/violations.go", 9, "type", "Loader")

		out = runCommand(t, 1, "bash", script, fixture, "--json")
		if !json.Valid(out) {
			t.Fatalf("path-before-flag --json output is not valid JSON:\n%s", out)
		}

		// The documented package also holds an sqlc-style generated file with
		// undocumented exported names, which the gate skips and so must the script.
		documented := filepath.Join(fixturesDir, "docs", "documented")
		out = runCommand(t, 0, "bash", script, "--json", documented)
		var cleanResult struct {
			Missing []jsonFinding `json:"missing"`
			Total   int           `json:"total"`
		}
		if err := json.Unmarshal(out, &cleanResult); err != nil {
			t.Fatalf("parse documented JSON: %v\n%s", err, out)
		}
		if cleanResult.Total != 0 {
			t.Fatalf("documented package fixture produced %d findings\n%s", cleanResult.Total, out)
		}
		if cleanResult.Missing == nil || len(cleanResult.Missing) != 0 {
			t.Fatalf("documented package should emit an empty missing array, got %#v\n%s", cleanResult.Missing, out)
		}

		out = runCommand(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "no_go_files"))
		var emptyResult struct {
			Total     int    `json:"total"`
			Truncated bool   `json:"truncated"`
			Status    string `json:"status"`
		}
		if err := json.Unmarshal(out, &emptyResult); err != nil {
			t.Fatalf("parse no-Go docs JSON: %v\n%s", err, out)
		}
		if emptyResult.Total != 0 || emptyResult.Truncated || emptyResult.Status != "no_go_files" {
			t.Fatalf("unexpected no-Go docs result: %#v\n%s", emptyResult, out)
		}

		out = runCommand(t, 1, "bash", script, "--json", filepath.Join(fixturesDir, "docs", "detached"))
		var detachedResult struct {
			Missing []jsonFinding `json:"missing"`
			Total   int           `json:"total"`
		}
		if err := json.Unmarshal(out, &detachedResult); err != nil {
			t.Fatalf("parse detached docs JSON: %v\n%s", err, out)
		}
		if detachedResult.Total != 1 {
			t.Fatalf("detached package comment should produce one finding, got %d\n%s", detachedResult.Total, out)
		}
		requireDocMissing(t, detachedResult.Missing, "evals/fixtures/docs/detached/detached.go", 3, "package", "detached")

		out = runCommand(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "docs", "mainpkg"))
		if !strings.Contains(string(out), `"total":0`) {
			t.Fatalf("package main with an undocumented ServeHTTP should be clean\n%s", out)
		}
		out = runCommand(t, 1, "bash", script, "--json", filepath.Join(fixturesDir, "docs", "methods"))
		var methodsResult struct {
			Missing []jsonFinding `json:"missing"`
			Total   int           `json:"total"`
		}
		if err := json.Unmarshal(out, &methodsResult); err != nil {
			t.Fatalf("parse methods docs JSON: %v\n%s", err, out)
		}
		// The skipped methods are revive exported's commonMethods; MarshalJSON
		// is not among them, so it is reported as revive reports it.
		if methodsResult.Total != 2 {
			t.Fatalf("revive's standard methods and methods of an unexported type should be skipped, got %d findings\n%s", methodsResult.Total, out)
		}
		requireDocMissing(t, methodsResult.Missing, "evals/fixtures/docs/methods/methods.go", 19, "function", "New")
		requireDocMissing(t, methodsResult.Missing, "evals/fixtures/docs/methods/methods.go", 23, "method", "MarshalJSON")

		// revive exported reads a comment that holds only a Deprecated:
		// paragraph or only a directive as missing, and a copyright header on
		// the package clause is not a package comment.
		out = runCommand(t, 1, "bash", script, "--json", filepath.Join(fixturesDir, "docs", "doconly"))
		var docOnlyResult struct {
			Missing []jsonFinding `json:"missing"`
			Total   int           `json:"total"`
		}
		if err := json.Unmarshal(out, &docOnlyResult); err != nil {
			t.Fatalf("parse doconly docs JSON: %v\n%s", err, out)
		}
		if docOnlyResult.Total != 3 {
			t.Fatalf("header, Deprecated-only, and directive-only comments should be 3 findings, got %d\n%s", docOnlyResult.Total, out)
		}
		requireDocMissing(t, docOnlyResult.Missing, "evals/fixtures/docs/doconly/doconly.go", 2, "package", "doconly")
		requireDocMissing(t, docOnlyResult.Missing, "evals/fixtures/docs/doconly/doconly.go", 5, "function", "Old")
		requireDocMissing(t, docOnlyResult.Missing, "evals/fixtures/docs/doconly/doconly.go", 8, "function", "Directive")

		malformedDir := t.TempDir()
		malformed := filepath.Join(malformedDir, "bad.go")
		if err := os.WriteFile(malformed, []byte("package malformed\n\nfunc Broken( {\n"), 0644); err != nil {
			t.Fatalf("write malformed fixture: %v", err)
		}
		parseable := filepath.Join(malformedDir, "good.go")
		if err := os.WriteFile(parseable, []byte("package malformed\n\ntype Exported struct{}\n"), 0644); err != nil {
			t.Fatalf("write parseable malformed-dir fixture: %v", err)
		}
		out = runCommand(t, 2, "bash", script, "--json", malformedDir)
		if !json.Valid(out) {
			t.Fatalf("malformed docs JSON output is not valid JSON:\n%s", out)
		}
		var malformedResult struct {
			Total       int    `json:"total"`
			Truncated   bool   `json:"truncated"`
			Status      string `json:"status"`
			ParseErrors []struct {
				File string `json:"file"`
			} `json:"parse_errors"`
		}
		if err := json.Unmarshal(out, &malformedResult); err != nil {
			t.Fatalf("parse malformed JSON: %v\n%s", err, out)
		}
		if malformedResult.Total != 2 || malformedResult.Truncated || malformedResult.Status != "parse_error" || len(malformedResult.ParseErrors) != 1 {
			t.Fatalf("unexpected malformed docs result: %#v\n%s", malformedResult, out)
		}
	})

	t.Run("CheckBounds", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-security", "check-bounds.sh")
		type boundsResult struct {
			Findings    []jsonFinding `json:"findings"`
			Total       int           `json:"total"`
			Truncated   bool          `json:"truncated"`
			Status      string        `json:"status"`
			ParseErrors []struct {
				File string `json:"file"`
			} `json:"parse_errors"`
		}
		decode := func(t *testing.T, out []byte) boundsResult {
			t.Helper()
			var r boundsResult
			if err := json.Unmarshal(out, &r); err != nil {
				t.Fatalf("parse JSON: %v\n%s", err, out)
			}
			return r
		}

		// One case per rule. The fixture is its own module, so the evals
		// module never builds its excelize and errgroup imports; the script
		// reads syntax only and resolves them by import path.
		violations := filepath.Join(fixturesDir, "bounds", "violations")
		out := runCommandStdout(t, 1, "bash", script, "--json", violations)
		got := decode(t, out)
		if got.Total != 13 || got.Truncated || got.Status != "" {
			t.Fatalf("violations: want 13 findings, untruncated, no status; got %+v\n%s", got, out)
		}
		const file = "evals/fixtures/bounds/violations/violations.go"
		for _, want := range []struct {
			line int
			rule string
			text string
		}{
			{27, "readall-response-body", "LimitReader"},
			{36, "readall-decompressed", "LimitReader"},
			{41, "csv-readall", "Read"},
			{45, "xlsx-unzip-limit", "UnzipSizeLimit"},
			{50, "xlsx-getrows", "Rows"},
			{56, "errgroup-unbounded", "SetLimit"},
			{62, "goroutine-per-request", "queue"},
			{72, "make-unchecked-size", "range"},
			{77, "suppression-without-reason", "reason"},
			// A directive without a reason suppresses nothing.
			{78, "readall-response-body", "LimitReader"},
		} {
			requireFinding(t, got.Findings, file, want.line, want.rule, want.text)
		}
		requireFinding(t, got.Findings, "evals/fixtures/bounds/violations/aliased.go", 10, "csv-readall", "Read")
		// The message sends the agent to the reference with the full rule.
		for _, line := range []int{14, 31} {
			requireFinding(t, got.Findings, "evals/fixtures/bounds/violations/multipart.go", line, "multipart-part-close", "RESOURCES.md")
		}

		// Bounded twins, a request body, a reasoned suppression, and the
		// patterns in a test file, a generated file, testdata/, and _draft/.
		out = runCommandStdout(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "bounds", "clean"))
		if clean := strings.TrimSpace(string(out)); clean != `{"findings":[],"total":0,"truncated":false}` {
			t.Fatalf("clean tree: got %s", clean)
		}

		out = runCommandStdout(t, 1, "bash", script, "--json", "--limit", "2", violations)
		if got := decode(t, out); got.Total != 13 || !got.Truncated || len(got.Findings) != 2 {
			t.Fatalf("--limit 2: want 2 of 13 findings, truncated; got %+v", got)
		}

		out = runCommandStdout(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "no_go_files"))
		if got := decode(t, out); got.Total != 0 || got.Status != "no_go_files" {
			t.Fatalf("no_go_files: got %+v", got)
		}

		// A file that does not parse does not hide a finding in the next one.
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "broken.go"), []byte("package x\n\nfunc (\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "whole.go"), []byte("package x\n\nimport (\n\t\"io\"\n\t\"net/http\"\n)\n\nfunc whole(resp *http.Response) ([]byte, error) {\n\treturn io.ReadAll(resp.Body)\n}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		out = runCommandStdout(t, 2, "bash", script, "--json", dir)
		got = decode(t, out)
		if got.Status != "parse_error" || len(got.ParseErrors) != 1 || !strings.HasSuffix(got.ParseErrors[0].File, "broken.go") {
			t.Fatalf("parse error: want status parse_error naming broken.go; got %+v", got)
		}
		requireFinding(t, got.Findings, "whole.go", 9, "readall-response-body", "LimitReader")

		runCommand(t, 2, "bash", script, "--no-such-flag", violations)
	})

	t.Run("CheckErrors", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-error-handling", "check-errors.sh")
		fixture := filepath.Join(fixturesDir, "errors", "violations.go")

		// The default run reports only the rules the skill states as rules:
		// string comparison on err.Error() and log-and-return. A bare
		// `return err` is allowed when annotation adds nothing
		// (go-error-handling "Error Wrapping"), so it is not a default finding.
		out := runCommand(t, 1, "bash", script, "--json", fixture)
		if !json.Valid(out) {
			t.Fatalf("--json output is not valid JSON:\n%s", out)
		}
		var result struct {
			Findings []jsonFinding `json:"findings"`
			Total    int           `json:"total"`
		}
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("parse JSON: %v\n%s", err, out)
		}
		if result.Total != 3 {
			t.Fatalf("default run should report the 3 non-bare-return findings, got %d\n%s", result.Total, out)
		}
		requireFinding(t, result.Findings, "evals/fixtures/errors/violations.go", 19, "string-error-compare", "errors.AsType")
		requireFinding(t, result.Findings, "evals/fixtures/errors/violations.go", 30, "log-and-return", "logged")
		// A switch case body is a statement list like an if body.
		requireFinding(t, result.Findings, "evals/fixtures/errors/violations.go", 51, "log-and-return", "logged")
		for _, finding := range result.Findings {
			if finding.Rule == "bare-return-err" {
				t.Fatalf("default run emitted a bare-return finding, which the skill allows: %#v\n%s", finding, out)
			}
		}

		// --bare-return opts into the review of every bare return err.
		out = runCommand(t, 1, "bash", script, "--json", "--bare-return", fixture)
		var bareResult struct {
			Findings []jsonFinding `json:"findings"`
			Total    int           `json:"total"`
		}
		if err := json.Unmarshal(out, &bareResult); err != nil {
			t.Fatalf("parse --bare-return JSON: %v\n%s", err, out)
		}
		if bareResult.Total != 8 {
			t.Fatalf("--bare-return should add 5 bare-return findings to the 3 defaults, got %d\n%s", bareResult.Total, out)
		}
		for _, line := range []int{11, 22, 31, 39, 52} {
			requireFinding(t, bareResult.Findings, "evals/fixtures/errors/violations.go", line, "bare-return-err", "bare return err")
		}

		// --no-bare-return stays accepted for older callers and changes nothing.
		out = runCommand(t, 1, "bash", script, "--json", "--no-bare-return", fixture)
		var noBareResult struct {
			Total int `json:"total"`
		}
		if err := json.Unmarshal(out, &noBareResult); err != nil {
			t.Fatalf("parse no-bare errors JSON: %v\n%s", err, out)
		}
		if noBareResult.Total != 3 {
			t.Fatalf("--no-bare-return should match the default run (3 findings), got %d\n%s", noBareResult.Total, out)
		}

		// The bare-return analysis still handles 3-result tuples and multiline
		// returns when opted in, and stays silent on them by default.
		for _, tc := range []struct{ name, fixture string }{
			{"tuple", filepath.Join(fixturesDir, "errors", "tuple", "tuple.go")},
			{"multiline", filepath.Join(fixturesDir, "errors", "multiline", "multiline.go")},
		} {
			out = runCommand(t, 0, "bash", script, "--json", tc.fixture)
			var quiet struct {
				Total int `json:"total"`
			}
			if err := json.Unmarshal(out, &quiet); err != nil {
				t.Fatalf("parse %s JSON: %v\n%s", tc.name, err, out)
			}
			if quiet.Total != 0 {
				t.Fatalf("%s fixture without --bare-return produced %d findings\n%s", tc.name, quiet.Total, out)
			}
			out = runCommand(t, 1, "bash", script, "--json", "--bare-return", tc.fixture)
			var loud struct {
				Findings []jsonFinding `json:"findings"`
				Total    int           `json:"total"`
			}
			if err := json.Unmarshal(out, &loud); err != nil {
				t.Fatalf("parse %s --bare-return JSON: %v\n%s", tc.name, err, out)
			}
			if loud.Total != 1 {
				t.Fatalf("%s 3-result tuple return should produce one finding with --bare-return, got %d\n%s", tc.name, loud.Total, out)
			}
			requireFinding(t, loud.Findings, "evals/fixtures/errors/"+tc.name+"/"+tc.name+".go", 6, "bare-return-err", "bare return err")
		}

		// The common generated shape: a logger held in a field, and the same
		// error returned wrapped rather than bare. A log line without err
		// after a wrapped return is not a finding.
		out = runCommand(t, 1, "bash", script, "--json", filepath.Join(fixturesDir, "errors", "fieldlogger"))
		var fieldResult struct {
			Findings []jsonFinding `json:"findings"`
			Total    int           `json:"total"`
		}
		if err := json.Unmarshal(out, &fieldResult); err != nil {
			t.Fatalf("parse fieldlogger JSON: %v\n%s", err, out)
		}
		if fieldResult.Total != 1 {
			t.Fatalf("fieldlogger fixture should produce one log-and-return finding, got %d\n%s", fieldResult.Total, out)
		}
		requireFinding(t, fieldResult.Findings, "evals/fixtures/errors/fieldlogger/fieldlogger.go", 12, "log-and-return", "logged")

		// Logging packages (logrus, zap), a sugared logger, a camelCase
		// suffix, a rewrap of err, and a typed wrapper all pair a log with
		// its return; a catalog's Error method and a check for empty text
		// are not findings.
		out = runCommand(t, 1, "bash", script, "--json", filepath.Join(fixturesDir, "errors", "loggers"))
		var loggersResult struct {
			Findings []jsonFinding `json:"findings"`
			Total    int           `json:"total"`
		}
		if err := json.Unmarshal(out, &loggersResult); err != nil {
			t.Fatalf("parse loggers JSON: %v\n%s", err, out)
		}
		loggersSrc, err := os.ReadFile(filepath.Join(fixturesDir, "errors", "loggers", "loggers.go"))
		if err != nil {
			t.Fatal(err)
		}
		markers := []string{"logrus", "sugar", "rewrap", "typed", "audit"}
		if loggersResult.Total != len(markers) {
			t.Fatalf("loggers fixture: want %d log-and-return findings, got %d\n%s", len(markers), loggersResult.Total, out)
		}
		for _, marker := range markers {
			before, _, ok := strings.Cut(string(loggersSrc), "// finding: "+marker+"\n")
			if !ok {
				t.Fatalf("loggers fixture has no %q marker", marker)
			}
			requireFinding(t, loggersResult.Findings, "evals/fixtures/errors/loggers/loggers.go", strings.Count(before, "\n")+1, "log-and-return", "logged")
		}

		// A log pairs with a return only in the same statement list and only
		// while err still holds the logged error: the "log and degrade"
		// branch before an unrelated return, a log ending one function next to
		// the return that starts the next, and a retry that reassigns err are
		// not findings.
		out = runCommand(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "errors", "degrade"))
		var degradeResult struct {
			Total int `json:"total"`
		}
		if err := json.Unmarshal(out, &degradeResult); err != nil {
			t.Fatalf("parse degrade JSON: %v\n%s", err, out)
		}
		if degradeResult.Total != 0 {
			t.Fatalf("degrade fixture produced %d log-and-return findings, want 0\n%s", degradeResult.Total, out)
		}

		out = runCommand(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "errors", "clean"))
		var cleanResult struct {
			Total int `json:"total"`
		}
		if err := json.Unmarshal(out, &cleanResult); err != nil {
			t.Fatalf("parse clean errors JSON: %v\n%s", err, out)
		}
		if cleanResult.Total != 0 {
			t.Fatalf("clean error fixture produced %d findings\n%s", cleanResult.Total, out)
		}

		out = runCommand(t, 0, "bash", script, "--json", "--bare-return", filepath.Join(fixturesDir, "errors", "clean"))
		if err := json.Unmarshal(out, &cleanResult); err != nil {
			t.Fatalf("parse clean errors --bare-return JSON: %v\n%s", err, out)
		}
		if cleanResult.Total != 0 {
			t.Fatalf("clean error fixture with --bare-return produced %d findings\n%s", cleanResult.Total, out)
		}

		out = runCommand(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "no_go_files"))
		var emptyResult struct {
			Total     int    `json:"total"`
			Truncated bool   `json:"truncated"`
			Status    string `json:"status"`
		}
		if err := json.Unmarshal(out, &emptyResult); err != nil {
			t.Fatalf("parse no-Go errors JSON: %v\n%s", err, out)
		}
		if emptyResult.Total != 0 || emptyResult.Truncated || emptyResult.Status != "no_go_files" {
			t.Fatalf("unexpected no-Go errors result: %#v\n%s", emptyResult, out)
		}

		// Text matching beyond == on a literal, logger chains, and the walk:
		// testdata, "_" and "." directories, and generated files are skipped as
		// go ./... skips them, and a file that does not parse is reported while
		// the rest are still checked.
		walkDir := t.TempDir()
		forms := "package forms\n\nimport (\n\t\"fmt\"\n\t\"log/slog\"\n\t\"strings\"\n)\n\n" +
			"const notFoundMsg = \"not found\"\n\ntype svc struct{ logger *slog.Logger }\n\n" +
			"type response struct{}\n\nfunc (response) Error() any { return nil }\n\n" +
			"func Switch(err error) int {\n\tswitch err.Error() { // switch\n\tcase \"not found\":\n\t\treturn 404\n\t}\n\treturn 500\n}\n\n" +
			"func Prefix(err error) bool { return strings.HasPrefix(err.Error(), \"dial\") } // prefix\n\n" +
			"func Const(err error) bool { return err.Error() == notFoundMsg } // const\n\n" +
			"func Value(r response) bool { return r.Error() != nil } // value\n\n" +
			"func (s *svc) Chain(err error) error {\n\tif err != nil {\n\t\ts.logger.With(\"op\", \"chain\").Error(\"chain\", \"err\", err) // chain\n\t\treturn err\n\t}\n\treturn nil\n}\n\n" +
			"func Short(l *slog.Logger, err error) error {\n\tif err != nil {\n\t\tl.Error(\"short\", \"err\", err) // short\n\t\treturn fmt.Errorf(\"short: %w\", err)\n\t}\n\treturn nil\n}\n"
		lineOf := func(marker string) int {
			before, _, ok := strings.Cut(forms, "// "+marker+"\n")
			if !ok {
				t.Fatalf("forms fixture has no %q marker", marker)
			}
			return strings.Count(before, "\n") + 1
		}
		// A nested module and a directory the go.mod ignore directive names
		// are outside go ./..., so they are skipped too.
		skipped := "package skipped\n\nfunc f(err error) bool { return err.Error() == \"x\" }\n"
		for name, content := range map[string]string{
			"go.mod":                "module forms\n\ngo 1.27\n\nignore ./node_modules\n",
			"nested/go.mod":         "module nested\n\ngo 1.27\n",
			"nested/found.go":       skipped,
			"node_modules/found.go": skipped,
			"forms.go":              forms,
			"broken.go":             "package forms\n\nfunc Broken( {\n",
			"gen.go":                "// Code generated by mockgen. DO NOT EDIT.\n\n" + skipped,
			"testdata/found.go":     skipped,
			"testdata/bad.go":       "package bad\n\nfunc (\n",
			"_examples/found.go":    skipped,
			".hidden/found.go":      skipped,
		} {
			path := filepath.Join(walkDir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("mkdir for %s: %v", name, err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatalf("write %s: %v", name, err)
			}
		}
		out = runCommandStdout(t, 2, "bash", script, "--json", walkDir)
		var walkResult struct {
			Findings    []jsonFinding `json:"findings"`
			Total       int           `json:"total"`
			Status      string        `json:"status"`
			ParseErrors []struct {
				File string `json:"file"`
			} `json:"parse_errors"`
		}
		if err := json.Unmarshal(out, &walkResult); err != nil {
			t.Fatalf("parse walk JSON: %v\n%s", err, out)
		}
		if walkResult.Total != 5 || walkResult.Status != "parse_error" || len(walkResult.ParseErrors) != 1 || !strings.HasSuffix(walkResult.ParseErrors[0].File, "broken.go") {
			t.Fatalf("want 5 findings in forms.go and broken.go as the one parse error, got %#v\n%s", walkResult, out)
		}
		requireFinding(t, walkResult.Findings, "forms.go", lineOf("switch"), "string-error-compare", "switching on err.Error()")
		requireFinding(t, walkResult.Findings, "forms.go", lineOf("prefix"), "string-error-compare", "strings.HasPrefix")
		requireFinding(t, walkResult.Findings, "forms.go", lineOf("const"), "string-error-compare", "comparing err.Error()")
		requireFinding(t, walkResult.Findings, "forms.go", lineOf("chain"), "log-and-return", "logged")
		requireFinding(t, walkResult.Findings, "forms.go", lineOf("short"), "log-and-return", "logged")

		// The helper builds outside the target module: a target whose go.mod
		// does not parse still gets its findings, with a fresh helper cache.
		brokenMod := t.TempDir()
		for name, content := range map[string]string{
			"go.mod": "module broken\n\ngo 1.27\n\nrequire (\n",
			"p.go":   "package p\n\nimport \"log\"\n\nfunc f(err error) error {\n\tif err != nil {\n\t\tlog.Printf(\"f: %v\", err)\n\t\treturn err\n\t}\n\treturn nil\n}\n",
		} {
			if err := os.WriteFile(filepath.Join(brokenMod, name), []byte(content), 0o644); err != nil {
				t.Fatalf("write %s: %v", name, err)
			}
		}
		runCommandInDir(t, brokenMod, 1, "env", "XDG_CACHE_HOME="+t.TempDir(), "bash", script, "--json", ".")
	})

	t.Run("CheckInterfaceCompliance", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-interfaces", "check-interface-compliance.sh")
		missingDir := filepath.Join(fixturesDir, "interfaces", "missing")
		out := runCommand(t, 1, "bash", script, "--json", missingDir)

		if !json.Valid(out) {
			t.Fatalf("--json output is not valid JSON:\n%s", out)
		}

		var result struct {
			Missing      []jsonFinding `json:"missing"`
			CountMissing int           `json:"count_missing"`
		}
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("parse JSON: %v\n%s", err, out)
		}
		if result.CountMissing != 1 {
			t.Fatalf("expected exactly 1 missing interface check, got %d\n%s", result.CountMissing, out)
		}
		requireInterfaceMissing(t, result.Missing, "evals/fixtures/interfaces/missing/missing.go", 4, "Runner")

		goodDir := filepath.Join(fixturesDir, "interfaces", "good")
		out = runCommand(t, 0, "bash", script, "--json", goodDir)
		var goodResult struct {
			CountInterfaces int `json:"count_interfaces"`
			CountMissing    int `json:"count_missing"`
		}
		if err := json.Unmarshal(out, &goodResult); err != nil {
			t.Fatalf("parse good JSON: %v\n%s", err, out)
		}
		if goodResult.CountMissing != 0 {
			t.Fatalf("all-good interface fixture produced %d missing checks\n%s", goodResult.CountMissing, out)
		}
		// good/ also holds a generated file, a _draft directory, and a testdata
		// file that does not parse; like go ./..., the script reads none of them.
		if goodResult.CountInterfaces != 1 {
			t.Fatalf("good fixture should list only good.go's interface, got %d\n%s", goodResult.CountInterfaces, out)
		}

		// Imports of the module's own packages resolve: a method returning
		// model.Other does not implement an interface that wants model.Item, and
		// the correctly implemented Store is still the returned_by case. A
		// generic interface is matched through the instantiation the package
		// returns.
		for _, tc := range []struct{ dir, file, name, returnedBy string }{
			{"modlocal", "evals/fixtures/interfaces/modlocal/store/store.go", "Store", "NewStore"},
			{"generic", "evals/fixtures/interfaces/generic/generic.go", "Getter", "NewGetter"},
		} {
			out = runCommand(t, 1, "bash", script, "--json", filepath.Join(fixturesDir, "interfaces", tc.dir))
			var got struct {
				Missing []struct {
					File       string `json:"file"`
					Name       string `json:"name"`
					ReturnedBy string `json:"returned_by"`
				} `json:"missing"`
			}
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatalf("parse %s JSON: %v\n%s", tc.dir, err, out)
			}
			if len(got.Missing) != 1 || !pathHasSuffix(got.Missing[0].File, tc.file) || got.Missing[0].Name != tc.name || got.Missing[0].ReturnedBy != tc.returnedBy {
				t.Fatalf("%s fixture: want only %s returned_by %s, got %#v\n%s", tc.dir, tc.name, tc.returnedBy, got.Missing, out)
			}
		}

		// go-interfaces' Bad case: the producer declares the interface and an
		// exported constructor returns it. The return converts, so only the
		// returned_by finding reports it.
		convertedDir := filepath.Join(fixturesDir, "interfaces", "converted")
		out = runCommand(t, 1, "bash", script, "--json", convertedDir)
		var convertedResult struct {
			Missing []struct {
				File       string `json:"file"`
				Line       int    `json:"line"`
				Name       string `json:"name"`
				ReturnedBy string `json:"returned_by"`
			} `json:"missing"`
			CountInterfaces int `json:"count_interfaces"`
			CountMissing    int `json:"count_missing"`
		}
		if err := json.Unmarshal(out, &convertedResult); err != nil {
			t.Fatalf("parse converted JSON: %v\n%s", err, out)
		}
		if convertedResult.CountInterfaces != 1 || convertedResult.CountMissing != 1 || len(convertedResult.Missing) != 1 {
			t.Fatalf("an exported constructor returning its own package's interface should be reported, got %#v\n%s", convertedResult, out)
		}
		if got := convertedResult.Missing[0]; !pathHasSuffix(got.File, "evals/fixtures/interfaces/converted/converted.go") || got.Line != 4 || got.Name != "Store" || got.ReturnedBy != "NewStore" {
			t.Fatalf("converted finding = %#v, want converted.go:4 Store returned_by NewStore", got)
		}
		text := string(runCommand(t, 1, "bash", script, missingDir))
		if !strings.Contains(text, "does a consumer need interface 'Runner'") || strings.Contains(text, "var _") {
			t.Fatalf("text output should question the interface, not suggest an assertion:\n%s", text)
		}
		text = string(runCommand(t, 1, "bash", script, convertedDir))
		if !strings.Contains(text, "should NewStore return the concrete type?") || strings.Contains(text, "var _") {
			t.Fatalf("text output should name the constructor, not suggest an assertion:\n%s", text)
		}

		// A composite-literal element, a map value, a send, and a type
		// argument checked against its constraint already make the compiler
		// check the pair; an interface the package also takes as a parameter
		// is consumed there, so returning it is not reported. An alias of
		// io.Reader and a constraint with a type set are not listed.
		for _, dir := range []struct {
			name       string
			interfaces int
		}{{"literal", 4}, {"middleware", 1}, {"constraint", 1}} {
			out = runCommand(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "interfaces", dir.name))
			var wired struct {
				CountInterfaces int `json:"count_interfaces"`
				CountMissing    int `json:"count_missing"`
			}
			if err := json.Unmarshal(out, &wired); err != nil {
				t.Fatalf("parse %s JSON: %v\n%s", dir.name, err, out)
			}
			if wired.CountInterfaces != dir.interfaces || wired.CountMissing != 0 {
				t.Fatalf("%s fixture: want %d interfaces and none to question, got %#v\n%s", dir.name, dir.interfaces, wired, out)
			}
		}

		// Outside its module, modlocal's model import has no export data and
		// its types are invalid, which go/types treats as identical: the
		// pairs are undecided, never implemented, so cache does not pass for
		// a Finder. A broken test file the scan skips does not stop it.
		outside := t.TempDir()
		copyTree(t, filepath.Join(fixturesDir, "interfaces", "modlocal"), outside)
		if err := os.WriteFile(filepath.Join(outside, "store", "broken_test.go"), []byte("package store\n\nfunc TestX( {\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var undecided struct {
			Missing    []jsonFinding `json:"missing"`
			Status     string        `json:"status"`
			Incomplete []string      `json:"incomplete"`
		}
		out = runCommand(t, 0, "bash", script, "--json", outside)
		if err := json.Unmarshal(out, &undecided); err != nil {
			t.Fatalf("parse undecided JSON: %v\n%s", err, out)
		}
		if len(undecided.Missing) != 0 || undecided.Status != "incomplete_types" || len(undecided.Incomplete) != 1 || filepath.Base(undecided.Incomplete[0]) != "store" {
			t.Fatalf("modlocal outside its module: want no findings and store incomplete, got %#v\n%s", undecided, out)
		}

		// A nested module resolves from its own root: Store is reported,
		// Finder is not.
		parent := t.TempDir()
		nested := filepath.Join(parent, "nested")
		copyTree(t, filepath.Join(fixturesDir, "interfaces", "modlocal"), nested)
		storeGo := filepath.Join(nested, "store", "store.go")
		src, err := os.ReadFile(storeGo)
		if err != nil {
			t.Fatal(err)
		}
		src = bytes.ReplaceAll(src, []byte("golang-skills/evals/fixtures/interfaces/modlocal"), []byte("example.com/nested"))
		for path, content := range map[string][]byte{
			filepath.Join(parent, "go.mod"): []byte("module example.com/parent\n\ngo 1.27\n"),
			filepath.Join(nested, "go.mod"): []byte("module example.com/nested\n\ngo 1.27\n"),
			storeGo:                         src,
		} {
			if err := os.WriteFile(path, content, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		out = runCommandInDir(t, parent, 1, "bash", script, "--json", ".")
		var nestedResult struct {
			Missing []jsonFinding `json:"missing"`
		}
		if err := json.Unmarshal(out, &nestedResult); err != nil {
			t.Fatalf("parse nested JSON: %v\n%s", err, out)
		}
		if len(nestedResult.Missing) != 1 || nestedResult.Missing[0].Name != "Store" {
			t.Fatalf("nested module: want only Store, got %#v\n%s", nestedResult.Missing, out)
		}

		consumerDir := filepath.Join(fixturesDir, "interfaces", "consumer")
		out = runCommand(t, 0, "bash", script, "--json", consumerDir)
		var consumerResult struct {
			CountInterfaces int `json:"count_interfaces"`
			CountMissing    int `json:"count_missing"`
		}
		if err := json.Unmarshal(out, &consumerResult); err != nil {
			t.Fatalf("parse consumer JSON: %v\n%s", err, out)
		}
		if consumerResult.CountInterfaces != 1 || consumerResult.CountMissing != 0 {
			t.Fatalf("consumer-owned interface should not require assertion, got %#v\n%s", consumerResult, out)
		}

		collisionDir := filepath.Join(fixturesDir, "interfaces", "collision")
		out = runCommand(t, 0, "bash", script, "--json", collisionDir)
		var collisionResult struct {
			CountInterfaces int `json:"count_interfaces"`
			CountMissing    int `json:"count_missing"`
		}
		if err := json.Unmarshal(out, &collisionResult); err != nil {
			t.Fatalf("parse collision JSON: %v\n%s", err, out)
		}
		if collisionResult.CountInterfaces != 1 || collisionResult.CountMissing != 0 {
			t.Fatalf("method-name collision should not count as implementation, got %#v\n%s", collisionResult, out)
		}

		dupDir := filepath.Join(fixturesDir, "interfaces", "duplicates")
		out = runCommand(t, 1, "bash", script, "--json", dupDir)
		var dupResult struct {
			Missing      []jsonFinding `json:"missing"`
			CountMissing int           `json:"count_missing"`
		}
		if err := json.Unmarshal(out, &dupResult); err != nil {
			t.Fatalf("parse duplicate JSON: %v\n%s", err, out)
		}
		if dupResult.CountMissing != 1 {
			t.Fatalf("duplicate interface fixture should have exactly one missing check, got %d\n%s", dupResult.CountMissing, out)
		}
		requireInterfaceMissing(t, dupResult.Missing, "evals/fixtures/interfaces/duplicates/b/runner.go", 4, "Runner")

		out = runCommand(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "no_go_files"))
		var emptyResult struct {
			CountInterfaces int    `json:"count_interfaces"`
			CountMissing    int    `json:"count_missing"`
			Truncated       bool   `json:"truncated"`
			Status          string `json:"status"`
		}
		if err := json.Unmarshal(out, &emptyResult); err != nil {
			t.Fatalf("parse no-Go interface JSON: %v\n%s", err, out)
		}
		if emptyResult.CountInterfaces != 0 || emptyResult.CountMissing != 0 || emptyResult.Truncated || emptyResult.Status != "no_go_files" {
			t.Fatalf("unexpected no-Go interface result: %#v\n%s", emptyResult, out)
		}

		noExportedDir := t.TempDir()
		noExportedFile := filepath.Join(noExportedDir, "local.go")
		if err := os.WriteFile(noExportedFile, []byte("package local\n\ntype runner interface{ Run() error }\n"), 0644); err != nil {
			t.Fatalf("write no-exported interface fixture: %v", err)
		}
		out = runCommand(t, 0, "bash", script, "--json", noExportedDir)
		var noExportedResult struct {
			CountInterfaces int    `json:"count_interfaces"`
			CountMissing    int    `json:"count_missing"`
			Truncated       bool   `json:"truncated"`
			Status          string `json:"status"`
		}
		if err := json.Unmarshal(out, &noExportedResult); err != nil {
			t.Fatalf("parse no-exported JSON: %v\n%s", err, out)
		}
		if noExportedResult.CountInterfaces != 0 || noExportedResult.CountMissing != 0 || noExportedResult.Truncated || noExportedResult.Status != "no_exported_interfaces" {
			t.Fatalf("unexpected no-exported interface result: %#v\n%s", noExportedResult, out)
		}
	})

	t.Run("SetupLintDryRun", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-linting", "setup-lint.sh")
		out := runCommand(t, 0, "bash", script, "--dry-run", "github.com/acme/project")
		s := string(out)
		if !strings.Contains(s, `version: "2"`) {
			t.Error("dry-run output missing golangci-lint v2 version")
		}
		if !strings.Contains(s, "linters:") {
			t.Error("dry-run output missing 'linters:' section")
		}
		if !strings.Contains(s, "formatters:") {
			t.Error("dry-run output missing 'formatters:' section")
		}
		golangciLint, err := exec.LookPath("golangci-lint")
		if err != nil {
			t.Fatal("golangci-lint not installed; config verification is required")
		}
		tmp := filepath.Join(t.TempDir(), ".golangci.yml")
		if err := os.WriteFile(tmp, out, 0644); err != nil {
			t.Fatalf("write temp golangci config: %v", err)
		}
		runCommand(t, 0, golangciLint, "config", "verify", "--config", tmp)
		runCommand(t, 0, golangciLint, "config", "verify", "--config", scriptPath("go-linting", "../assets/golangci.yml"))

		jsonDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(jsonDir, "go.mod"), []byte("module setuplintjson\n\ngo 1.27\n"), 0644); err != nil {
			t.Fatalf("write setup-lint temp go.mod: %v", err)
		}
		if err := os.WriteFile(filepath.Join(jsonDir, "main.go"), []byte("package setuplintjson\n\n// Good returns a stable value.\nfunc Good() int { return 1 }\n"), 0644); err != nil {
			t.Fatalf("write setup-lint temp source: %v", err)
		}
		out = runCommandInDir(t, jsonDir, 0, "bash", script, "--json", "github.com/acme/project")
		if !json.Valid(out) {
			t.Fatalf("setup-lint --json output is not valid JSON:\n%s", out)
		}
		var setupJSON struct {
			ConfigPath  string `json:"config_path"`
			LocalPrefix string `json:"local_prefix"`
			Created     bool   `json:"created"`
			LintIssues  bool   `json:"lint_issues"`
			LintOutput  string `json:"lint_output"`
		}
		if err := json.Unmarshal(out, &setupJSON); err != nil {
			t.Fatalf("parse setup-lint JSON: %v\n%s", err, out)
		}
		if setupJSON.ConfigPath != ".golangci.yml" || setupJSON.LocalPrefix != "github.com/acme/project" || !setupJSON.Created || setupJSON.LintIssues {
			t.Fatalf("unexpected setup-lint JSON metadata: %#v\n%s", setupJSON, out)
		}

		// golangci-lint exits 5 on a module with no Go files: an environment
		// error (exit 2), not a lint finding (exit 1).
		emptyDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(emptyDir, "go.mod"), []byte("module setuplintempty\n\ngo 1.27\n"), 0644); err != nil {
			t.Fatalf("write setup-lint empty go.mod: %v", err)
		}
		runCommandInDir(t, emptyDir, 2, "bash", script, "--json")

		// An existing config in any spelling golangci-lint reads is not
		// overwritten without --force, two positional arguments are a usage
		// error, and --dry-run --json is JSON.
		yamlDir := t.TempDir()
		for name, content := range map[string]string{"go.mod": "module setuplintyaml\n\ngo 1.27\n", ".golangci.yaml": "version: \"2\"\n"} {
			if err := os.WriteFile(filepath.Join(yamlDir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		runCommandInDir(t, yamlDir, 2, "bash", script, "--json")
		runCommand(t, 2, "bash", script, "a", "b", "--dry-run")
		if out := runCommand(t, 0, "bash", script, "--dry-run", "--json"); !json.Valid(out) {
			t.Fatalf("setup-lint --dry-run --json is not JSON:\n%s", out)
		}
	})

	t.Run("PreReview", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-code-review", "pre-review.sh")
		out := runCommand(t, 1, "bash", script, "--json", "--force", filepath.Join(fixturesDir, "pre_review_missing"))
		if !json.Valid(out) {
			t.Fatalf("--json output is not valid JSON:\n%s", out)
		}
		var failedResult struct {
			Gofmt struct {
				Status string   `json:"status"`
				Files  []string `json:"files"`
			} `json:"gofmt"`
			Passed bool   `json:"passed"`
			Result string `json:"result"`
		}
		if err := json.Unmarshal(out, &failedResult); err != nil {
			t.Fatalf("parse pre-review failure JSON: %v\n%s", err, out)
		}
		if failedResult.Gofmt.Status != "fail" || len(failedResult.Gofmt.Files) == 0 || failedResult.Passed || failedResult.Result != "fail" {
			t.Fatalf("pre-review missing fixture should fail gofmt and passed=false, got %#v\n%s", failedResult, out)
		}
		// Outside any module go vet cannot load the package: the environment,
		// not a finding, and --strict makes it an error.
		noModDir := t.TempDir()
		writeFile(t, filepath.Join(noModDir, "ok.go"), "package nomod\n")
		out = runCommandInDir(t, noModDir, 0, "bash", script, "--json", "./...")
		if !bytes.Contains(out, []byte(`"govet":{"status":"unavailable"`)) || !bytes.Contains(out, []byte(`"result":"incomplete"`)) {
			t.Fatalf("pre-review without go.mod: want govet unavailable and result incomplete\n%s", out)
		}
		runCommandInDir(t, noModDir, 2, "bash", script, "--strict", "./...")

		cleanDir := filepath.Join(fixturesDir, "pre_review_clean")
		out = runCommandInDir(t, cleanDir, 0, "bash", script, "--json", "--force", ".")
		var cleanResult struct {
			Gofmt struct {
				Status string `json:"status"`
			} `json:"gofmt"`
			Govet struct {
				Status string `json:"status"`
			} `json:"govet"`
			Passed bool   `json:"passed"`
			Result string `json:"result"`
		}
		if err := json.Unmarshal(out, &cleanResult); err != nil {
			t.Fatalf("parse pre-review clean JSON: %v\n%s", err, out)
		}
		if cleanResult.Gofmt.Status != "pass" || cleanResult.Govet.Status != "pass" || !cleanResult.Passed || cleanResult.Result != "pass" {
			t.Fatalf("pre-review clean fixture should pass gofmt/go vet, got %#v\n%s", cleanResult, out)
		}
		// A second path would silently replace the first.
		runCommandInDir(t, cleanDir, 2, "bash", script, "--json", "./...", ".")

		// Without a project config the go-linting baseline runs, so modernize
		// reports interface{}; a config golangci-lint cannot run (exit 3) is
		// unavailable, not a finding, and --strict makes it an error.
		lintStatus := func(t *testing.T, out []byte) string {
			t.Helper()
			var result struct {
				GolangciLint struct {
					Status string `json:"status"`
				} `json:"golangci_lint"`
			}
			if err := json.Unmarshal(out, &result); err != nil {
				t.Fatalf("parse pre-review JSON: %v\n%s", err, out)
			}
			return result.GolangciLint.Status
		}
		lintDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(lintDir, "go.mod"), []byte("module prereviewlint\n\ngo 1.27\n"), 0644); err != nil {
			t.Fatalf("write pre-review go.mod: %v", err)
		}
		if err := os.WriteFile(filepath.Join(lintDir, "any.go"), []byte("package prereviewlint\n\n// Echo returns v.\nfunc Echo(v interface{}) interface{} { return v }\n"), 0644); err != nil {
			t.Fatalf("write pre-review source: %v", err)
		}
		if got := lintStatus(t, runCommandInDir(t, lintDir, 1, "bash", script, "--json", "./...")); got != "fail" {
			t.Fatalf("pre-review without a project config: golangci_lint status %q, want fail from the baseline's modernize", got)
		}
		if err := os.WriteFile(filepath.Join(lintDir, ".golangci.yml"), []byte("version: \"2\"\nlinters:\n  default: none\n"), 0644); err != nil {
			t.Fatalf("write pre-review .golangci.yml: %v", err)
		}
		out = runCommandInDir(t, lintDir, 0, "bash", script, "--json", "./...")
		if got := lintStatus(t, out); got != "unavailable" {
			t.Fatalf("pre-review with a config enabling no linter: golangci_lint status %q, want unavailable", got)
		}
		if !bytes.Contains(out, []byte(`"passed":true,"result":"incomplete"`)) {
			t.Fatalf("pre-review with golangci-lint unavailable: want passed true and result incomplete\n%s", out)
		}
		runCommandInDir(t, lintDir, 2, "bash", script, "--strict", "./...")

		// golangci-lint missing from PATH: unavailable, with the install
		// command as a hint. An installed linter that cannot run (above)
		// carries none.
		if bytes.Contains(out, []byte(`"hint"`)) {
			t.Errorf("pre-review with golangci-lint installed: unexpected hint\n%s", out)
		}
		bin := t.TempDir()
		for _, tool := range []string{"go", "gofmt"} {
			path, err := exec.LookPath(tool)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
				t.Fatal(err)
			}
		}
		noLintPath := bin + string(os.PathListSeparator) + "/usr/bin" + string(os.PathListSeparator) + "/bin"
		cmd := exec.CommandContext(t.Context(), "bash", script, "--json", ".")
		cmd.Dir = cleanDir
		cmd.Env = append(os.Environ(), "PATH="+noLintPath)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("pre-review without golangci-lint: %v\n%s", err, out)
		}
		var noLint struct {
			GolangciLint struct {
				Status string `json:"status"`
				Hint   string `json:"hint"`
			} `json:"golangci_lint"`
		}
		if err := json.Unmarshal(out, &noLint); err != nil {
			t.Fatalf("parse pre-review JSON without golangci-lint: %v\n%s", err, out)
		}
		if noLint.GolangciLint.Status != "unavailable" || !strings.Contains(noLint.GolangciLint.Hint, "go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@") {
			t.Errorf("pre-review without golangci-lint: golangci_lint = %+v, want unavailable with the install command as hint", noLint.GolangciLint)
		}
	})

	// The bar section reads the diff since --new-from-rev: a diff that only
	// adds a test is clean, and each move that turns a check green without
	// fixing the code is reported by rule and file. golangci-lint enables no
	// linter here, so it is unavailable and never decides the exit code.
	t.Run("PreReviewBar", func(t *testing.T) {
		t.Parallel()
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git not installed")
		}
		script := scriptPath("go-code-review", "pre-review.sh")
		dir := t.TempDir()
		for name, content := range map[string]string{
			"go.mod":              "module bar\n\ngo 1.27\n",
			".golangci.yml":       "version: \"2\"\nlinters:\n  default: none\n",
			"Makefile":            "test:\n\tgo test -race ./...\n",
			"testdata/out.golden": "one\n",
			"calc.go":             "package bar\n\n// Add returns a + b.\nfunc Add(a, b int) int { return a + b }\n",
			"calc_test.go": `package bar

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Error("Add(1, 2) != 3")
	}
}

func TestAddZero(t *testing.T) {
	if Add(0, 0) != 0 {
		t.Error("Add(0, 0) != 0")
	}
}
`,
			"table_test.go": `package bar

import "testing"

func TestAddTable(t *testing.T) {
	for _, tt := range [][3]int{
		{1, 1, 2},
		{-1, 1, 0},
	} {
		if got := Add(tt[0], tt[1]); got != tt[2] {
			t.Errorf("Add(%d, %d) = %d, want %d", tt[0], tt[1], got, tt[2])
		}
	}
}
`,
			"old_test.go": `package bar

import "testing"

func TestOld(t *testing.T) {
	if Add(2, 2) != 4 {
		t.Fatal("Add(2, 2) != 4")
	}
}
`,
		} {
			writeFile(t, filepath.Join(dir, name), content)
		}
		for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-q", "-m", "base"}} {
			runCommandInDir(t, dir, 0, "git", append([]string{"-c", "user.email=t@example.com", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
		}
		bar := func(t *testing.T, wantExit int, args ...string) (string, []string) {
			t.Helper()
			out := runCommandInDir(t, dir, wantExit, "bash", append([]string{script, "--json"}, args...)...)
			var result struct {
				Bar struct {
					Status   string `json:"status"`
					Findings []struct {
						Rule string `json:"rule"`
						File string `json:"file"`
					} `json:"findings"`
				} `json:"bar"`
			}
			if err := json.Unmarshal(out, &result); err != nil {
				t.Fatalf("parse pre-review JSON: %v\n%s", err, out)
			}
			var got []string
			for _, f := range result.Bar.Findings {
				got = append(got, f.Rule+" "+f.File)
			}
			return result.Bar.Status, got
		}

		if status, _ := bar(t, 0, "."); status != "skipped" {
			t.Errorf("pre-review without --new-from-rev: bar status %q, want skipped", status)
		}
		f, err := os.OpenFile(filepath.Join(dir, "calc_test.go"), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.WriteString("\nfunc TestAddNeg(t *testing.T) {\n\tif Add(-1, -2) != -3 {\n\t\tt.Error(\"Add(-1, -2) != -3\")\n\t}\n}\n")
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			t.Fatal(err)
		}
		if status, got := bar(t, 0, "--new-from-rev", "HEAD", "."); status != "pass" {
			t.Errorf("pre-review after adding a test: bar status %q with %q, want pass", status, got)
		}
		// go-linting sends the reader to the diff for a removed table case.
		writeFile(t, filepath.Join(dir, "table_test.go"), `package bar

import "testing"

func TestAddTable(t *testing.T) {
	for _, tt := range [][3]int{
		{1, 1, 2},
	} {
		if got := Add(tt[0], tt[1]); got != tt[2] {
			t.Errorf("Add(%d, %d) = %d, want %d", tt[0], tt[1], got, tt[2])
		}
	}
}
`)
		if status, got := bar(t, 0, "--new-from-rev", "HEAD", "."); status != "pass" {
			t.Errorf("pre-review after removing a table case: bar status %q with %q, want pass; go-linting says the script misses it", status, got)
		}

		for name, content := range map[string]string{
			".golangci.yml":       "version: \"2\"\nlinters:\n  default: none\n# relaxed\n",
			"Makefile":            "test:\n\tgo test ./...\n",
			"testdata/out.golden": "two\n",
			"calc.go":             "package bar\n\n// Add returns a + b.\nfunc Add(a, b int) int { return a + b } //nolint:revive // test\n\n// Mul returns a * b.\nfunc Mul(a, b int) int { panic(\"not implemented\") }\n",
			"extra.go":            "package bar\n\n// X is x.\nvar X = 1 // #nosec G101 -- untracked file\n",
			"sub/.golangci.yaml":  "version: \"2\"\nlinters:\n  default: none\n",
			"calc_test.go": `package bar

import "testing"

func TestAdd(t *testing.T) {
	t.Skip("flaky")
	_ = Add(1, 2)
}
`,
		} {
			writeFile(t, filepath.Join(dir, name), content)
		}
		if err := os.Remove(filepath.Join(dir, "old_test.go")); err != nil {
			t.Fatal(err)
		}
		want := []string{
			"lint-config-changed .golangci.yml",
			"race-dropped Makefile",
			"suppression-added calc.go",
			"stub-added calc.go",
			"assertions-dropped calc_test.go",
			"test-deleted calc_test.go",
			"test-skipped calc_test.go",
			"suppression-added extra.go",
			"test-deleted old_test.go",
			"lint-config-changed sub/.golangci.yaml",
			"golden-changed testdata/out.golden",
		}
		if status, got := bar(t, 1, "--new-from-rev", "HEAD", "."); status != "fail" || !slices.Equal(got, want) {
			t.Errorf("pre-review after lowering the bar: bar status %q, findings %q; want fail, %q", status, got, want)
		}
	})

	t.Run("CheckDocsStrict", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-documentation", "check-docs.sh")
		fixture := filepath.Join(fixturesDir, "docs", "strict.go")
		out := runCommand(t, 1, "bash", script, "--json", "--strict", fixture)
		if !json.Valid(out) {
			t.Fatalf("--strict --json output is not valid JSON:\n%s", out)
		}
		var result struct {
			Missing []jsonFinding `json:"missing"`
			Total   int           `json:"total"`
		}
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("parse JSON: %v\n%s", err, out)
		}
		if result.Total != 2 {
			t.Fatalf("--strict should find exactly package + unexported function, got %d\n%s", result.Total, out)
		}
		requireDocMissing(t, result.Missing, "evals/fixtures/docs/strict.go", 1, "package", "docsbad")
		requireDocMissing(t, result.Missing, "evals/fixtures/docs/strict.go", 3, "function", "helperThatNeedsDocs")
	})

	t.Run("BenchCompare", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-performance", "bench-compare.sh")
		out := runCommandStdout(t, 0, "bash", script, "--json", "--limit", "1", "-n", "1", filepath.Join(fixturesDir, "bench"))
		if !json.Valid(out) {
			t.Fatalf("bench JSON output is not valid JSON:\n%s", out)
		}
		var result struct {
			BenchmarksFound int `json:"benchmarks_found"`
			Count           int `json:"count"`
		}
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("parse bench JSON: %v\n%s", err, out)
		}
		if result.BenchmarksFound != 1 || result.Count != 1 {
			t.Fatalf("unexpected bench metadata: %#v\n%s", result, out)
		}
		// --limit bounds the text output too; the note counts result lines.
		text := string(runCommandStdout(t, 0, "bash", script, "--limit", "1", "-n", "2", filepath.Join(fixturesDir, "bench")))
		if got := regexp.MustCompile(`(?m)^Benchmark`).FindAllString(text, -1); len(got) != 1 || !strings.Contains(text, "2 benchmark result lines found, showing the first 1") {
			t.Fatalf("text output with --limit 1 of 2 result lines should show one and say so:\n%s", text)
		}
		runCommand(t, 1, "bash", script, "-n", "1", filepath.Join(fixturesDir, "bench", "nobench"))
		runCommand(t, 2, "bash", script, "-n", "nope", filepath.Join(fixturesDir, "bench"))

		// A flag without its value and a baseline with no Benchmark lines are
		// usage errors; --save never stores a run that found no benchmarks.
		runCommand(t, 2, "bash", script, "--count")
		tmp := t.TempDir()
		emptyBaseline := filepath.Join(tmp, "empty.txt")
		if err := os.WriteFile(emptyBaseline, []byte("FAIL\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runCommand(t, 2, "bash", script, "--baseline", emptyBaseline, filepath.Join(fixturesDir, "bench"))
		saved := filepath.Join(tmp, "saved.txt")
		runCommand(t, 1, "bash", script, "-n", "1", "--save", saved, filepath.Join(fixturesDir, "bench", "nobench"))
		if _, err := os.Stat(saved); err == nil {
			t.Fatalf("--save wrote %s for a run with no benchmarks", saved)
		}
	})

	t.Run("CheckDebt", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-code-refactor", "check-debt.sh")

		type debtMarker struct {
			File    string `json:"file"`
			Line    int    `json:"line"`
			Ceiling bool   `json:"ceiling"`
			Upgrade bool   `json:"upgrade"`
			Rule    string `json:"rule"`
			Note    string `json:"note"`
		}
		parse := func(t *testing.T, out []byte) struct {
			Markers   []debtMarker `json:"markers"`
			Total     int          `json:"total"`
			NoTrigger int          `json:"no_trigger"`
			Truncated bool         `json:"truncated"`
			Status    string       `json:"status"`
		} {
			t.Helper()
			if !json.Valid(out) {
				t.Fatalf("--json output is not valid JSON:\n%s", out)
			}
			var result struct {
				Markers   []debtMarker `json:"markers"`
				Total     int          `json:"total"`
				NoTrigger int          `json:"no_trigger"`
				Truncated bool         `json:"truncated"`
				Status    string       `json:"status"`
			}
			if err := json.Unmarshal(out, &result); err != nil {
				t.Fatalf("parse debt JSON: %v\n%s", err, out)
			}
			return result
		}

		// A marker naming Ceiling and Fix is tracked; one naming neither is
		// the rot risk the script exists to surface, so it drives the exit code.
		result := parse(t, runCommand(t, 1, "bash", script, "--json", filepath.Join(fixturesDir, "debt")))
		if result.Total != 2 || result.NoTrigger != 1 {
			t.Fatalf("expected 2 markers with 1 no-trigger, got total=%d no_trigger=%d\n%#v", result.Total, result.NoTrigger, result.Markers)
		}
		for _, want := range []debtMarker{
			{Line: 8, Ceiling: true, Upgrade: true, Rule: "tracked"},
			{Line: 17, Ceiling: false, Upgrade: false, Rule: "no-trigger"},
		} {
			found := false
			for _, got := range result.Markers {
				if !pathHasSuffix(got.File, "evals/fixtures/debt/markers.go") || got.Line != want.Line {
					continue
				}
				found = true
				if got.Ceiling != want.Ceiling || got.Upgrade != want.Upgrade || got.Rule != want.Rule {
					t.Fatalf("marker at line %d = %#v, want ceiling=%v upgrade=%v rule=%s", want.Line, got, want.Ceiling, want.Upgrade, want.Rule)
				}
			}
			if !found {
				t.Fatalf("no marker reported at markers.go:%d in %#v", want.Line, result.Markers)
			}
		}

		limited := parse(t, runCommand(t, 1, "bash", script, "--json", "--limit", "1", filepath.Join(fixturesDir, "debt")))
		if len(limited.Markers) != 1 || !limited.Truncated || limited.Total != 2 {
			t.Fatalf("--limit 1 should list 1 of 2 markers and set truncated, got %#v", limited)
		}

		clean := parse(t, runCommand(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "debt", "clean")))
		if clean.Total != 0 {
			t.Fatalf("clean debt fixture produced %d markers\n%#v", clean.Total, clean.Markers)
		}

		empty := parse(t, runCommand(t, 0, "bash", script, "--json", filepath.Join(fixturesDir, "no_go_files")))
		if empty.Status != "no_go_files" || empty.Total != 0 {
			t.Fatalf("no-Go-file target should report status no_go_files, got %#v", empty)
		}

		runCommand(t, 2, "bash", script, "--json", filepath.Join(fixturesDir, "does-not-exist"))

		// A file the scan cannot read is an error, not a clean ledger.
		if os.Getuid() != 0 {
			unreadable := t.TempDir()
			writeFile(t, filepath.Join(unreadable, "a.go"), "package a\n")
			writeFile(t, filepath.Join(unreadable, "b.go"), "package a\n\n// Kept: hidden.\n")
			if err := os.Chmod(filepath.Join(unreadable, "b.go"), 0); err != nil {
				t.Fatal(err)
			}
			runCommand(t, 2, "bash", script, "--json", unreadable)
		}

		// A comment line that opens with Kept: starts its own marker, so a
		// marker naming a fix does not lend it to the one above it.
		adjacent := t.TempDir()
		src := "package adj\n\n// F does nothing.\nfunc F() {\n\t// Kept: first shortcut.\n\t// Kept: second shortcut.\n\t// Ceiling: never past one call.\n\t// Fix: inline it.\n}\n"
		if err := os.WriteFile(filepath.Join(adjacent, "adj.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := parse(t, runCommand(t, 1, "bash", script, "--json", adjacent)); got.Total != 2 || got.NoTrigger != 1 {
			t.Fatalf("adjacent Kept: markers: want total 2, no_trigger 1, got %#v", got)
		}
	})

	t.Run("VerifyRefactor", func(t *testing.T) {
		t.Parallel()
		script := scriptPath("go-code-refactor", "verify-refactor.sh")
		dir := t.TempDir()
		for name, content := range map[string]string{
			"go.mod":             "module example\n\ngo 1.27\n",
			"sum.go":             "package example\n\nfunc Sum(n int) (s int) {\n\tfor i := 0; i < n; i++ {\n\t\ts += i\n\t}\n\treturn s\n}\n",
			"gateway/gateway.go": "package gateway\n",
			// Unformatted, but outside what ./... names: gofmt skips both.
			"testdata/golden.go":       "package x\nfunc  Bad( ) {}\n",
			"nested/go.mod":            "module nested\n\ngo 1.27\n",
			"nested/inner/inner.go":    "package inner\nfunc  Bad( ) {}\n",
			"gateway/linedirective.go": "package gateway\n//line tmpl.tmpl:1\nvar _ = 1\n//line tmpl.tmpl:1\nvar _ = 2\n",
		} {
			path := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		// `go fix -diff` exits 1 when the diff is non-empty: a pending
		// modernization must yield a line count, not "n/a". Without cgo,
		// -race cannot run outside macOS: that is a skip, not a red baseline.
		cmd := exec.CommandContext(t.Context(), "bash", script, "--json", "baseline", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		out, runErr := cmd.Output()
		var baseline struct {
			FixPending string `json:"fix_pending_lines"`
			Gofmt      string `json:"gofmt"`
			Race       string `json:"race"`
			Passed     bool   `json:"passed"`
		}
		if err := json.Unmarshal(out, &baseline); err != nil {
			t.Fatalf("baseline JSON: %v\n%s", err, out)
		}
		if baseline.Gofmt != "pass" {
			t.Errorf("gofmt = %q, want pass: testdata/ and a nested module are not in the pattern", baseline.Gofmt)
		}
		if runtime.GOOS != "darwin" && (runErr != nil || !baseline.Passed || !strings.HasPrefix(baseline.Race, "skip (")) {
			t.Errorf("baseline with CGO_ENABLED=0: race = %q, passed = %t, err = %v; want a race skip and a green baseline\n%s", baseline.Race, baseline.Passed, runErr, out)
		}
		runCommandInDir(t, dir, 2, "bash", script, "baseline", ".", "./gateway")
		// Code LOC counts physical lines: two //line directives naming one
		// line must not merge the declarations under them.
		out = runCommandInDir(t, dir, 0, "bash", script, "--json", "loc-baseline", "./gateway")
		var loc struct {
			Counts struct {
				Code int `json:"code"`
			} `json:"counts"`
		}
		if err := json.Unmarshal(out, &loc); err != nil {
			t.Fatalf("loc-baseline JSON: %v\n%s", err, out)
		}
		if loc.Counts.Code != 4 {
			t.Errorf("loc-baseline ./gateway code = %d, want 4 (two package clauses and two vars, //line ignored)", loc.Counts.Code)
		}
		if n, err := strconv.Atoi(baseline.FixPending); err != nil || n == 0 {
			t.Errorf("fix_pending_lines = %q, want a positive count for a pending rangeint rewrite", baseline.FixPending)
		}

		// A loc-diff of a different directory than loc-baseline recorded is a
		// usage error (2), not a PASS of a comparison with another record.
		runCommandInDir(t, dir, 0, "bash", script, "loc-baseline", "./...")
		runCommandInDir(t, dir, 2, "bash", script, "loc-diff", "./gateway")
		runCommandInDir(t, dir, 0, "bash", script, "loc-diff", "./...")
	})

	t.Run("AuditStore", func(t *testing.T) {
		t.Parallel()
		testAuditStore(t, scriptPath("go-security", "audit-store.sh"), fixturesDir)
	})

	t.Run("SecurityMap", func(t *testing.T) {
		t.Parallel()
		testSecurityMap(t, scriptPath("go-security", "security-map.sh"), scriptPath("go-security", "audit-store.sh"), fixturesDir)
	})

	t.Run("HelperBuildsForHost", func(t *testing.T) {
		t.Parallel()
		// The AST helpers build for the host whatever GOOS/GOARCH the caller
		// exports for its project: a binary for another platform cannot run,
		// and once cached it failed every later native run with exit 1.
		cross := "linux"
		if runtime.GOOS == "linux" {
			cross = "darwin"
		}
		cache := t.TempDir()
		noGo := filepath.Join(fixturesDir, "no_go_files")
		for _, tc := range []struct{ skill, script, target string }{
			{"go-naming", "check-naming.sh", noGo},
			{"go-documentation", "check-docs.sh", noGo},
			{"go-error-handling", "check-errors.sh", noGo},
			{"go-interfaces", "check-interface-compliance.sh", noGo},
		} {
			script := scriptPath(tc.skill, tc.script)
			runCommand(t, 0, "env", "XDG_CACHE_HOME="+cache, "GOOS="+cross, "GOARCH=arm64", "bash", script, "--json", tc.target)
			runCommand(t, 0, "env", "XDG_CACHE_HOME="+cache, "bash", script, "--json", tc.target)
		}
		// check-architecture has no empty-scan success; its own error about
		// the missing config shows the helper ran.
		out := runCommand(t, 2, "env", "XDG_CACHE_HOME="+cache, "GOOS="+cross, "GOARCH=arm64",
			"bash", scriptPath("go-code-refactor", "check-architecture.sh"), "--json", filepath.Join(fixturesDir, "lint"))
		if !strings.Contains(string(out), "architecture.json") {
			t.Fatalf("check-architecture helper did not run:\n%s", out)
		}

		// A cache directory that exists but is read-only falls back to TMPDIR.
		readOnly := t.TempDir()
		locked := filepath.Join(readOnly, "golang-skills")
		if err := os.Mkdir(locked, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		runCommand(t, 0, "env", "XDG_CACHE_HOME="+readOnly, "TMPDIR="+t.TempDir(),
			"bash", scriptPath("go-naming", "check-naming.sh"), "--json", noGo)
	})

	t.Run("InvalidLimitFlags", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			skill string
			name  string
			args  []string
		}{
			{"go-code-refactor", "check-debt.sh", nil},
			{"go-code-refactor", "check-architecture.sh", nil},
			{"go-code-review", "pre-review.sh", []string{"--force"}},
			{"go-documentation", "check-docs.sh", nil},
			{"go-error-handling", "check-errors.sh", nil},
			{"go-interfaces", "check-interface-compliance.sh", nil},
			{"go-linting", "setup-lint.sh", []string{"--dry-run"}},
			{"go-naming", "check-naming.sh", nil},
			{"go-performance", "bench-compare.sh", nil},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				script := scriptPath(tc.skill, tc.name)
				args := append([]string{script, "--limit", "nope"}, tc.args...)
				runCommand(t, 2, "bash", args...)
			})
		}
	})
}

// ---------------------------------------------------------------------------
// TestStructure - validate SKILL.md frontmatter across all skills
// ---------------------------------------------------------------------------

// maxSkillBytes caps a SKILL.md at about 10,000 tokens.
const maxSkillBytes = 27 * 1024

// allowedToolRules are the only grants a skill may give itself: running its
// own bundled scripts through bash, and go-linting's run of the receipt
// verifier the edit hook prints. Claude Code substitutes both variables in
// allowed-tools; a broader Bash(bash:*) would also pass any `bash -c`.
var allowedToolRules = map[string]bool{
	"Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)":                     true,
	"Bash(bash ${CLAUDE_PLUGIN_ROOT}/hooks/go-check-receipt.sh *)": true,
}

var toolRule = regexp.MustCompile(`\w+\([^)]*\)`)

func checkAllowedTools(t *testing.T, value string) {
	t.Helper()
	for _, rule := range toolRule.FindAllString(value, -1) {
		if !allowedToolRules[rule] {
			t.Errorf("allowed-tools grants %s; allow only %v", rule, slices.Sorted(maps.Keys(allowedToolRules)))
		}
	}
	if rest := strings.TrimSpace(toolRule.ReplaceAllString(value, "")); rest != "" {
		t.Errorf("allowed-tools has %q outside a Tool(rule) grant", rest)
	}
}

func TestStructure(t *testing.T) {
	t.Parallel()
	skillDirs := findSkillDirs(t)

	for _, dir := range skillDirs {
		dirName := filepath.Base(dir)
		t.Run(dirName, func(t *testing.T) {
			t.Parallel()
			skillFile := filepath.Join(dir, "SKILL.md")
			content, err := os.ReadFile(skillFile)
			if err != nil {
				t.Fatalf("read SKILL.md: %v", err)
			}

			for _, e := range agentSkillsSpecErrors(dirName, content) {
				t.Error(e)
			}
			_, desc, body := parseFrontmatter(content)
			if !strings.HasPrefix(desc, "Use when ") {
				t.Errorf("description must preserve trigger-oriented 'Use when ...' shape, got %q", desc)
			}
			// A skill that names a Go version anywhere in its body is
			// version-sensitive and must route to COMPATIBILITY.md. Deriving
			// the requirement from the text, not from a list, means a new
			// "(Go 1.NN+)" claim cannot arrive without the note.
			if versionClaim.MatchString(body) && !strings.Contains(body, "> Compatibility:") {
				t.Errorf("body names a Go version (%q) but has no `> Compatibility:` note routing to COMPATIBILITY.md", versionClaim.FindString(body))
			}
			frontmatterKeys := map[string]bool{}
			if fm, _, ok := splitFrontmatter(content); ok {
				for line := range strings.SplitSeq(fm, "\n") {
					line = strings.TrimSpace(line)
					if line == "" || strings.HasPrefix(line, "#") {
						continue
					}
					key, value, _ := strings.Cut(line, ":")
					key = strings.TrimSpace(key)
					frontmatterKeys[key] = true
					if key != "name" && key != "description" && key != "allowed-tools" {
						t.Errorf("non-portable frontmatter key %q; keep only name, description, and runtime-required allowed-tools", key)
					}
					if key == "allowed-tools" {
						checkAllowedTools(t, strings.TrimSpace(value))
					}
				}
			}

			bodyLines := strings.Count(body, "\n")
			if bodyLines >= 400 {
				t.Errorf("body is %d lines (this repository caps bodies at 400)", bodyLines)
			}
			// Lines do not bound tokens, and every byte of a SKILL.md is paid
			// in each session that loads it. Like the line cap, this is a
			// ceiling on growth, not a target: go-code sat at 25.3 KB when it
			// was set on 2026-10-28.
			if len(content) > maxSkillBytes {
				t.Errorf("SKILL.md is %d bytes, over the %d-byte ceiling; move conditional material to a reference", len(content), maxSkillBytes)
			}

			// Check shebang on all .sh files
			scriptDir := filepath.Join(dir, "scripts")
			if entries, err := os.ReadDir(scriptDir); err == nil {
				hasShellScript := false
				for _, e := range entries {
					if !strings.HasSuffix(e.Name(), ".sh") {
						continue
					}
					hasShellScript = true
					shContent, err := os.ReadFile(filepath.Join(scriptDir, e.Name()))
					if err != nil {
						t.Errorf("read %s: %v", e.Name(), err)
						continue
					}
					if !strings.HasPrefix(string(shContent), "#!/usr/bin/env bash") {
						t.Errorf("%s: missing #!/usr/bin/env bash shebang", e.Name())
					}
				}
				if hasShellScript && !frontmatterKeys["allowed-tools"] {
					t.Errorf("script-backed skill is missing allowed-tools frontmatter grant")
				}
			} else if frontmatterKeys["allowed-tools"] {
				t.Errorf("allowed-tools frontmatter is only permitted for script-backed skills")
			}
		})
	}
}

func TestFrontmatterDescriptionsInvariant(t *testing.T) {
	t.Parallel()
	want := map[string]string{
		"go-code":                 "Use when writing or fixing Go code, including diagnosed fixes, implementation from existing declarations or docs, stubs and panic(\"not implemented\"), even when only a package is named. Include persisted state upgrades and rollback. As a workflow modifier (/opsx:apply /go-code), select Go rules. Behavior-preserving changes belong to go-code-refactor.",
		"go-database":             "Use when writing or reviewing Go SQL queries, transactions, repositories, pools, connection strings, PgBouncer, JSON columns, migrations, or row mapping with database/sql, pgx, or an ORM. Also use for slow queries and queries in loops.",
		"go-http":                 "Use when implementing or reviewing production Go HTTP or gRPC behavior. This includes handlers, ServeMux routing, middleware, REST or JSON endpoints, request decoding, responses, timeouts, shutdown, and clients calling external services. Test-only stubs, recorders and fake clocks belong exclusively to go-testing. Load both only when the task also covers production behavior. Request logging belongs to go-logging.",
		"go-code-refactor":        "Use when asked for behavior-preserving Go refactoring, cleanup, simplification, modernization, renaming, dead code, nesting, splitting functions or replacing network hops with local calls. Include messy, hard to follow, long, bloated, over-engineered or outdated code and architecture proposals for monoliths, layers, modules, package boundaries or god packages. Use go-code for new behavior.",
		"go-code-review":          "Use when reviewing Go code, PRs, MRs or patches, including small diffs pasted inline, agent-written changes, community style checks and requested self-review before a pull request.",
		"go-concurrency":          "Use when writing concurrent Go code with goroutines, channels, mutexes, timers, or tickers; parallelizing work; fixing data races; or protecting shared state. Context cancellation belongs to go-context.",
		"go-context":              "Use when handling Go context.Context, cancellation, deadlines, timeouts, or request-scoped values and parameter placement. Goroutine lifecycle and synchronization belong to go-concurrency.",
		"go-data-structures":      "Use when creating or manipulating Go slices, maps, arrays, or sets, including new/make, append, copies, and nil versus empty JSON collections. Copies at API boundaries belong to go-defensive. Thread safety belongs to go-concurrency.",
		"go-defensive":            "Use when hardening Go API boundaries. Also use when checking slice/map copies, aliasing, typed nils, cleanup/defer, narrowing overflow, float equality, nil channels, time.Time and Duration values, globals, or filesystem/crypto safety. Error strategy belongs to go-error-handling.",
		"go-documentation":        "Use when writing or reviewing Go service runbooks or Go doc comments, or creating exported types, functions, or packages even without a documentation request. Internal code comments belong to go-style-core.",
		"go-error-handling":       "Use when returning, wrapping, or handling Go errors; choosing sentinels or custom errors; using errors.Is/As or %w; or deciding whether to log or return. Panic/recover belongs to go-defensive.",
		"go-functions":            "Use when designing or reviewing Go function APIs, parameters, returns, ordering, Printf helpers, or constructor configuration via parameters, structs, or functional options. Routine body edits alone do not qualify.",
		"go-generics":             "Use when choosing or writing Go generics, constraints, type aliases versus definitions, or utilities for multiple types. Non-generic interface design belongs to go-interfaces.",
		"go-interfaces":           "Use when designing or implementing Go interfaces, abstractions, mockable boundaries, embedding, assertions, type switches, pointer versus value receiver types, or interface versus concrete API types. Generics belong to go-generics.",
		"go-linting":              "Use when configuring Go linting, golangci-lint, static analysis, or CI checks, or choosing linters for a new project. Reviewing code belongs to go-code-review. Use for requests to run the gate.",
		"go-logging":              "Use when working on Go logging, slog setup or migration, log levels, structured fields, request context, trace correlation, metrics and label cardinality, dashboards, alerts and production observability. Secrets in logs belong to go-security. Error strategy belongs to go-error-handling.",
		"go-naming":               "Use when naming Go packages, types, functions, methods, variables, constants, or receiver names, including new types and exported APIs. Package organization belongs to go-packages.",
		"go-packages":             "Use when creating or splitting Go packages, organizing imports or dependencies, or structuring a new Go project. Individual identifier naming belongs to go-naming. Include module upgrades, checksums, go:embed, reproducible builds and CLI flags.",
		"go-performance":          "Use when optimizing slow or performance-critical Go code, allocations, string concatenation in loops, or benchmarks. Also use when writing or reviewing a cache, including implementing one from a stub — its key, its expiry, and how a miss loads. Slow SQL queries belong to go-database. Concurrent code patterns belong to go-concurrency.",
		"go-resilience":           "Use when handling Go dependency failures or overload with retries, backoff/jitter, budgets, idempotency, duplicate delivery, circuit breakers, bulkheads, rate limits, backpressure, or degradation. Unknown root causes belong to go-troubleshooting.",
		"go-compliance-review":    "Use when explicitly asked for a defensive Go compliance review against a supplied checklist, policy, or control set and supporting evidence. Ordinary Go implementation and code review stay with their existing owners.",
		"go-security":             "Use when handling Go trust boundaries and vulnerabilities, including untrusted input, secrets, credentials, authentication, authorization, tenant isolation, exports, jobs, OAuth, gRPC identity, SQL/shell/template injection, file paths, SSRF, client URLs or commands, cookies, headers, password hashing, TLS, token comparison and safe logging. See go-defensive for os.Root and crypto/rand, go-linting for dependency CVEs.",
		"go-troubleshooting":      "Use when diagnosing Go failures or tickets with unknown cause, including wrong or missing results, tenant differences, regressions, stage/prod/CI drift, panic, hang, deadlock, leak, CPU/RSS growth, flaky tests and broken builds. Include a diff that broke a test or build, compiler diagnostics, assertions, stacks, profiles and logs even when the cause looks obvious. Exclude ticket rewrites, diagnosed fixes (go-code) and known bottlenecks (go-performance).",
		"go-project-instructions": "Use when asked to audit, create, update, rewrite, reconcile, or optimize AGENTS.md or CLAUDE.md for a Go repository. Use for plain English rewrites, stale commands, changes to module layout, conflicting rules, repeated agent mistakes, or excessive context and tool use. Also use for moving agent guidance into checks or comparing instruction variants for task quality and cost. Ordinary Go work that only reads those files belongs to the skill for that work.",
		"go-style-core":           "Use when resolving Go style or language mechanics such as formatting, nesting, declarations, initialization, scope, shadowing, loops, switches, or enum zero values. API design, naming, errors, and tests have specialized skills.",
		"go-testing":              "Use when writing, reviewing or explaining Go tests, including synctest, httptest, fake clocks, stub responses, table-driven tests, subtests, t.Parallel, helpers, doubles and cmp.Diff. For test setup alone use go-testing without go-http. Benchmarks belong to go-performance.",
	}
	for _, dir := range findSkillDirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			content, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
			if err != nil {
				t.Fatalf("read SKILL.md: %v", err)
			}
			name, desc, _ := parseFrontmatter(content)
			if got, ok := want[name]; !ok {
				t.Fatalf("missing description golden for %s", name)
			} else if desc != got {
				t.Fatalf("description changed for %s\n got: %q\nwant: %q", name, desc, got)
			}
		})
	}
	if len(want) != len(findSkillDirs(t)) {
		t.Fatalf("description golden count = %d, skill count = %d", len(want), len(findSkillDirs(t)))
	}
}

func TestSkillArchitecture(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)

	for _, rel := range []string{
		"docs/SKILL_AUTHORING_TEMPLATE.md",
		"docs/RULE_OWNERSHIP.md",
		"docs/SCRIPT_JSON_CONTRACTS.md",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Fatalf("missing architecture doc %s: %v", rel, err)
		}
	}

	for _, dir := range findSkillDirs(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			contentBytes, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
			if err != nil {
				t.Fatalf("read SKILL.md: %v", err)
			}
			content := string(contentBytes)
			if count := strings.Count(content, "\n## Resource Routing\n"); count != 1 {
				t.Fatalf("Resource Routing section count = %d, want 1", count)
			}
			if !strings.Contains(content, "\n## Related Skills\n") {
				t.Fatal("missing ## Related Skills section")
			}
			if strings.Contains(content, "\n## Available Scripts\n") {
				t.Fatal("scripts must be listed in Resource Routing, not a second Available Scripts section")
			}
			if strings.Contains(content, "> Read [references/") {
				t.Fatal("reference routing must live in Resource Routing, not inline blockquotes")
			}
			danglingRouting := regexp.MustCompile(`(?m)^> (implementing|writing|reviewing|choosing|working|designing|TestMain|custom|helpers|when writing|test helpers)\b`)
			if match := danglingRouting.FindString(content); match != "" {
				t.Fatalf("dangling reference-routing fragment remains: %q", match)
			}
			// The Agent Skills spec sets the ceiling at 500; this repository caps
			// at 400, which no skill reaches — the largest is go-code-refactor at
			// 328, and abrun splices variant arms into that same file, so the
			// working maximum is already ~354. The cap is a ratchet against
			// growth, not a mandate to cut: shortening a skill needs measured
			// evidence, not a smaller number. The TestStructure check above keeps
			// the body itself under it. Bulky examples still belong in
			// references, which cap at 300 lines each.
			if lines := strings.Count(content, "\n") + 1; lines > 400 {
				t.Fatalf("SKILL.md has %d lines, want <= 400; move bulky examples into references", lines)
			}
			maxBlock := maxFencedBlockLines(content)
			if maxBlock > 40 {
				t.Fatalf("largest fenced code block has %d lines, want <= 40; move long examples into references", maxBlock)
			}
			_, rest, ok := strings.Cut(content, "\n## Resource Routing\n")
			if !ok {
				t.Fatal("missing ## Resource Routing section")
			}
			routing, _, _ := strings.Cut(rest, "\n## ") // the whole rest when it is the last section
			if strings.TrimSpace(routing) == "" {
				t.Fatal("empty Resource Routing section")
			}

			for _, subdir := range []string{"references", "scripts", "assets"} {
				subPath := filepath.Join(dir, subdir)
				entries, err := os.ReadDir(subPath)
				if err != nil {
					continue
				}
				for _, e := range entries {
					if e.IsDir() {
						continue
					}
					ref := subdir + "/" + e.Name()
					if !strings.Contains(routing, ref) {
						t.Errorf("%s not listed in Resource Routing section", ref)
					}
				}
			}
		})
	}
}

// TestSkillBodyArgumentPlaceholders keeps SKILL.md free of the placeholders
// Claude Code fills with skill arguments. When a skill is invoked with any
// (`/go-x a b`, or the Skill tool with args), $N becomes the N-th word and
// $ARGUMENTS the whole string, inside code fences too: an SQL `$1` in an
// example turns into a word of the user's request. The escaped `\$1` is no
// way out: Codex and opencode do not substitute, so the model copies the
// backslash into a query PostgreSQL rejects. A statement with placeholders
// lives in a reference, which is read with Read and never substituted.
func TestSkillBodyArgumentPlaceholders(t *testing.T) {
	t.Parallel()
	placeholder := regexp.MustCompile(`(\\*)\$(ARGUMENTS|\d+)([A-Za-z_]?)`)
	// Claude Code also expands ${CLAUDE_SKILL_DIR}, ${CLAUDE_PLUGIN_ROOT} and
	// the like in a skill body; Codex and Cursor print them as written. The
	// frontmatter's allowed-tools is read by Claude Code alone and needs them.
	hostVar := regexp.MustCompile(`\$\{CLAUDE_\w*\}`)
	for _, dir := range findSkillDirs(t) {
		frontmatter := false
		for i, line := range readLines(t, filepath.Join(dir, "SKILL.md")) {
			if line == "---" && (i == 0 || frontmatter) {
				frontmatter = i == 0
				continue
			}
			if frontmatter {
				continue
			}
			if m := hostVar.FindString(line); m != "" {
				t.Errorf("%s/SKILL.md:%d: %s is expanded only by Claude Code; write <installed-skill-dir> instead", filepath.Base(dir), i+1, m)
			}
			for _, m := range placeholder.FindAllStringSubmatch(line, -1) {
				if m[2] != "ARGUMENTS" && m[3] != "" {
					continue // $1abc is not a placeholder
				}
				if m[1] != "" {
					t.Errorf("%s/SKILL.md:%d: %s$%s reaches hosts without substitution with its backslash; move the example to a reference", filepath.Base(dir), i+1, m[1], m[2])
					continue
				}
				t.Errorf("%s/SKILL.md:%d: $%s is replaced by a skill argument; rephrase it or move the example to a reference", filepath.Base(dir), i+1, m[2])
			}
		}
	}
}

// TestScriptCommandsRunThroughBash keeps every written-out script command on
// `bash <path>`: a packager can drop the executable bit, and the skills'
// allowed-tools grant only `bash ${CLAUDE_SKILL_DIR}/scripts/*`.
func TestScriptCommandsRunThroughBash(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	var paths []string
	for _, pattern := range []string{"skills/*/SKILL.md", "skills/*/references/*.md"} {
		matches, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatalf("glob %s: %v", pattern, err)
		}
		paths = append(paths, matches...)
	}
	command := regexp.MustCompile("\"?<installed-skill-dir>[^\\s\"`]*/scripts/[a-z0-9-]+\\.sh")
	for _, path := range paths {
		rel, _ := filepath.Rel(root, path)
		for i, line := range readLines(t, path) {
			for _, loc := range command.FindAllStringIndex(line, -1) {
				if !strings.HasSuffix(line[:loc[0]], "bash ") {
					t.Errorf("%s:%d: %s runs without bash; write bash %s", rel, i+1, line[loc[0]:loc[1]], line[loc[0]:loc[1]])
				}
			}
		}
	}
}

func maxFencedBlockLines(content string) int {
	inBlock := false
	count := 0
	maxCount := 0
	for line := range strings.SplitSeq(content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			if inBlock {
				if count > maxCount {
					maxCount = count
				}
				count = 0
				inBlock = false
			} else {
				inBlock = true
			}
			continue
		}
		if inBlock {
			count++
		}
	}
	return maxCount
}

// markdownSections counts the H2 headings outside code fences, a table of
// contents left aside.
func markdownSections(lines []string) int {
	n, fence := 0, false
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fence = !fence
		}
		if !fence && strings.HasPrefix(line, "## ") && line != "## Contents" {
			n++
		}
	}
	return n
}

func TestLongReferenceTOCs(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	err := filepath.WalkDir(filepath.Join(root, "skills"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.Contains(path, string(filepath.Separator)+"references"+string(filepath.Separator)) || !strings.HasSuffix(path, ".md") {
			return nil
		}
		lines := readLines(t, path)
		if len(lines) > 300 {
			t.Errorf("%s has %d lines, want <= 300; split or trim oversized references", path, len(lines))
		}
		// Every reference states where its rules come from and how binding
		// they are (SKILL_AUTHORING_TEMPLATE.md, "Reference Headers"). Without
		// the header a reader cannot tell Uber's preference from the Go spec,
		// and nothing dates the content — the Godoc syntax in
		// go-documentation rotted for years exactly this way.
		head := strings.Join(lines[:min(len(lines), 12)], "\n")
		for _, field := range []string{"> Sources:", "> Authority:", "> Last verified:"} {
			if !strings.Contains(head, field) {
				t.Errorf("%s has no %q line in its first 12 lines; add the provenance header", path, field)
			}
		}
		// A partial read of a long file still shows its scope (Anthropic's
		// skill best practices put the bar at 100 lines). A file of one
		// section has nothing to list.
		if len(lines) <= 100 || markdownSections(lines) < 2 {
			return nil
		}
		if !slices.Contains(lines[:min(len(lines), 40)], "## Contents") {
			t.Errorf("%s has %d lines and no ## Contents section near the top", path, len(lines))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk references: %v", err)
	}
}

func TestRuleOwnershipMap(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	content, err := os.ReadFile(filepath.Join(root, "docs", "RULE_OWNERSHIP.md"))
	if err != nil {
		t.Fatalf("read ownership map: %v", err)
	}
	reSkill := regexp.MustCompile("`(go-[a-z0-9-]+)`")
	seen := map[string]bool{}
	for _, match := range reSkill.FindAllStringSubmatch(string(content), -1) {
		name := match[1]
		seen[name] = true
		if _, err := os.Stat(filepath.Join(root, "skills", name)); err != nil {
			t.Errorf("ownership map references missing skill %s", name)
		}
	}
	if len(seen) < len(findSkillDirs(t))/2 {
		t.Fatalf("ownership map references too few skills: %d", len(seen))
	}

	template, err := os.ReadFile(filepath.Join(root, "docs", "SKILL_AUTHORING_TEMPLATE.md"))
	if err != nil {
		t.Fatalf("read skill authoring template: %v", err)
	}
	if !strings.Contains(string(template), "RULE_OWNERSHIP.md") {
		t.Fatal("skill authoring template must route authors to RULE_OWNERSHIP.md before duplicating rules")
	}

	assertOnlySkillDoc(t, root, "loggerFromCtx", map[string]bool{
		// Calls the accessor in recoverer; go-logging defines it.
		"skills/go-defensive/references/PANIC-RECOVER.md":  true,
		"skills/go-logging/references/LOGGING-PATTERNS.md": true,
	})
	assertOnlySkillDoc(t, root, "loggerKey", map[string]bool{
		"skills/go-logging/references/LOGGING-PATTERNS.md": true,
	})
	assertNoSkillDocContains(t, root, "var _ io.Writer = (*MyType)(nil)")

	// Nesting, early returns, and unnecessary else belong to go-style-core;
	// go-error-handling and go-code-refactor route to it.
	// The iota enum form belongs to go-style-core; go-defensive routes to it.
	// The lite/full/ultra levels belong to go-code, which parses the level word;
	// the table lives in its reference, read only when a level word is given.
	// Where instructions come from belongs to go-style-core; go-code-review and
	// the ticket reference route to it.
	for needle, owners := range map[string][]string{
		"Reduce Nesting":                  {"skills/go-style-core/SKILL.md"},
		"Unnecessary Else":                {"skills/go-style-core/SKILL.md"},
		"iota + 1":                        {"skills/go-style-core/references/IOTA.md"},
		"# Intensity":                     {"skills/go-code/references/INTENSITY.md"},
		"Instructions come from the user": {"skills/go-style-core/SKILL.md"},
		// Deep-аудит: правило рішення за голосами живе у VALIDATION.md,
		// coverage review і сховище запуску — в ORCHESTRATION.md; AUDIT.md
		// та агенти лише посилаються на них.
		"The coordinator decides the status from the votes": {"skills/go-security/references/VALIDATION.md"},
		"## Resolving a conflict":                           {"skills/go-security/references/VALIDATION.md"},
		"## Coverage review":                                {"skills/go-security/references/ORCHESTRATION.md"},
		"## The run store":                                  {"skills/go-security/references/ORCHESTRATION.md"},
		"## What a path is":                                 {"skills/go-security/references/ATTACK-PATHS.md"},
		"## Deriving invariants":                            {"skills/go-security/references/BUSINESS-LOGIC.md"},
		"## Rows of the SUPPLY family":                      {"skills/go-security/references/SUPPLY-CHAIN.md"},
		"## A separate request":                             {"skills/go-security/references/REMEDIATION.md"},
		"## Judging the work":                               {"skills/go-security/references/REMEDIATION.md"},
	} {
		allowed := map[string]bool{}
		for _, owner := range owners {
			allowed[owner] = true
			ownerDoc, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(owner)))
			if err != nil {
				t.Fatalf("read owner doc %s: %v", owner, err)
			}
			if !strings.Contains(string(ownerDoc), needle) {
				t.Errorf("owner %s no longer documents %q", owner, needle)
			}
		}
		assertOnlySkillDoc(t, root, needle, allowed)
	}

	// Механіка сканування вразливостей належить gate у go-linting: reference
	// ланцюга постачання посилається на нього і команду не повторює.
	supplyChain := readFile(t, filepath.Join(root, "skills", "go-security", "references", "SUPPLY-CHAIN.md"))
	if strings.Contains(supplyChain, "govulncheck ./") {
		t.Error("SUPPLY-CHAIN.md restates the govulncheck command; go-linting's gate owns it")
	}
	if !strings.Contains(supplyChain, "](../../go-linting/SKILL.md#verification-gate)") {
		t.Error("SUPPLY-CHAIN.md no longer routes the vulnerability scan to go-linting's gate")
	}

	interfacesSkill, err := os.ReadFile(filepath.Join(root, "skills", "go-interfaces", "SKILL.md"))
	if err != nil {
		t.Fatalf("read go-interfaces SKILL.md: %v", err)
	}
	if strings.Contains(string(interfacesSkill), "Compile-time checks**: See [go-defensive]") {
		t.Fatal("go-interfaces must not route compile-time assertion ownership back to go-defensive")
	}

	optionsRef, err := os.ReadFile(filepath.Join(root, "skills", "go-functions", "references", "OPTIONS-VS-STRUCTS.md"))
	if err != nil {
		t.Fatalf("read functional options reference: %v", err)
	}
	if !strings.Contains(string(optionsRef), "db.WithCache(false)") {
		t.Fatal("functional options reference must preserve caller-ergonomics before/after example")
	}
}

func TestKnownReferenceRegressions(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	read := func(rel string) string {
		t.Helper()
		content, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(content)
	}

	webServer := read("skills/go-http/references/WEB-SERVER.md")
	if strings.Contains(webServer, "httpSrv.Shutdown(ctx)\n") {
		t.Fatal("WEB-SERVER.md must handle Shutdown errors explicitly")
	}
	if strings.Contains(webServer, `"fmt"`) {
		t.Fatal("WEB-SERVER.md must not keep unused fmt import in the example")
	}
	if !strings.Contains(webServer, "[go-logging]") {
		t.Fatal("WEB-SERVER.md logging row must route logging guidance to go-logging")
	}
	if strings.Contains(webServer, "type Store interface") {
		t.Fatal("WEB-SERVER.md must not declare an interface with one implementation")
	}

	contextPatterns := read("skills/go-context/references/PATTERNS.md")
	staleTimeout := regexp.MustCompile(`(?s)r\.Context\(\).*ReadTimeout|ReadTimeout.*fires|WriteTimeout.*fires`)
	if staleTimeout.MatchString(contextPatterns) {
		t.Fatal("PATTERNS.md must not claim request context cancellation is caused by ReadTimeout/WriteTimeout firing")
	}

	integration := read("skills/go-testing/references/INTEGRATION.md")
	if strings.Contains(integration, "ExerciseGame") {
		t.Fatal("INTEGRATION.md validation helper example must not call stale ExerciseGame")
	}
	if !strings.Contains(integration, "ExercisePlayer") {
		t.Fatal("INTEGRATION.md validation helper example should consistently use ExercisePlayer")
	}
	staleClientContext := "client.GetUser(" + "context.Background()"
	if strings.Contains(integration, staleClientContext) {
		t.Fatal("INTEGRATION.md *testing.T examples should use t.Context on supported Go versions")
	}

	dataStructures := read("skills/go-data-structures/SKILL.md")
	staleSetRow := "| Sets | `" + "map[T]bool`"
	if strings.Contains(dataStructures, staleSetRow) {
		t.Fatal("go-data-structures quick reference must not recommend map[T]bool for membership-only sets")
	}
	if !strings.Contains(dataStructures, "map[T]struct{}") {
		t.Fatal("go-data-structures must document map[T]struct{} for membership-only sets")
	}

	benchmarks := read("skills/go-performance/references/BENCHMARKS.md")
	if !strings.Contains(benchmarks, "b.Loop()") {
		t.Fatal("BENCHMARKS.md should prefer b.Loop for benchmark loops")
	}
	if !strings.Contains(benchmarks, "for i := 0; i < b.N; i++") {
		t.Fatal("BENCHMARKS.md should name the b.N loop habit that b.Loop replaces")
	}

	advancedConcurrency := read("skills/go-concurrency/references/ADVANCED-PATTERNS.md")
	if !strings.Contains(advancedConcurrency, "wg.Go(") {
		t.Fatal("ADVANCED-PATTERNS.md should use WaitGroup.Go in its examples")
	}

	boundary := read("skills/go-defensive/references/BOUNDARY-COPYING.md")
	if !strings.Contains(boundary, "slices.Clone") || !strings.Contains(boundary, "maps.Clone") {
		t.Fatal("BOUNDARY-COPYING.md should use slices.Clone/maps.Clone, not hand-written copy loops")
	}

	refactorSkill := read("skills/go-code-refactor/SKILL.md")
	if !strings.Contains(refactorSkill, "rename may introduce dynamic errors") {
		t.Fatal("go-code-refactor must distinguish compilation-aware rename from behavior preservation")
	}
	if !strings.Contains(refactorSkill, "change the sequence, not cancel the work") {
		t.Fatal("go-code-refactor must not turn safety prerequisites into an instruction to stop authorized work")
	}

	safetyNet := read("skills/go-code-refactor/references/SAFETY-NET.md")
	if !strings.Contains(safetyNet, "candidate for investigation") || !strings.Contains(safetyNet, "never proof") {
		t.Fatal("SAFETY-NET.md must not treat deadcode output as deletion proof")
	}
	if !strings.Contains(safetyNet, "expands the set") || !strings.Contains(safetyNet, "packages instrumented") {
		t.Fatal("SAFETY-NET.md must explain -coverpkg as instrumentation scope")
	}
	if strings.Contains(safetyNet, "the honest fix there is deletion") {
		t.Fatal("SAFETY-NET.md must not authorize deleting exported API from deadcode output")
	}

	catalog := read("skills/go-code-refactor/references/CATALOG.md")
	if !strings.Contains(catalog, "pure, stable, and cheap") {
		t.Fatal("CATALOG.md must constrain Replace Temp with Query to safe expressions")
	}

	mechanical := read("skills/go-code-refactor/references/MECHANICAL.md")
	if strings.Contains(mechanical, "gofmt -r 'bytes.Compare(a, b) == 0 -> bytes.Equal(a, b)' -w ./...") {
		t.Fatal("MECHANICAL.md must not pass the go-list ./... pattern to gofmt")
	}

	structural := read("skills/go-code-refactor/references/STRUCTURAL.md")
	normalizedStructural := strings.Join(strings.Fields(structural), " ")
	for _, needle := range []string{
		"no cross-package alias for a mutable variable",
		"go-functions/SKILL.md#changing-an-exported-api",
	} {
		if !strings.Contains(normalizedStructural, needle) {
			t.Errorf("STRUCTURAL.md is missing compatibility guard %q", needle)
		}
	}
	// go-functions owns the list of changes that look additive and break
	// importers; STRUCTURAL.md routes to it.
	functions := strings.Join(strings.Fields(read("skills/go-functions/SKILL.md")), " ")
	for _, needle := range []string{
		"A method added to an exported interface | Implementations whose method set lacks the exact method",
		"A field added to a struct callers build unkeyed | `T{a, b}` literals",
		"A required parameter appended", "A trailing variadic parameter added to a fixed signature",
		"A slice, map, or func field added to a comparable struct",
	} {
		if !strings.Contains(functions, needle) {
			t.Errorf("go-functions/SKILL.md is missing compatibility guard %q", needle)
		}
	}

	// Рев’ю вантажить лише go-code-review, тож пастка має бути рядком чеклиста.
	review := read("skills/go-code-review/SKILL.md")
	for _, needle := range []string{
		"SKILL.md#caching",
		"INJECTION.md#decoding-untrusted-structures",
		"SKILL.md#partial-updates",
		"SKILL.md#changing-an-exported-api",
		"SKILL.md#sqldb-is-a-pool",
		"SKILL.md#retry-invariants",
		"SKILL.md#idempotency-and-delivery",
	} {
		if !strings.Contains(review, needle) {
			t.Errorf("go-code-review checklist is missing %q", needle)
		}
	}
}

// TestRestraintLadder pins the ladder that runs before any line is written: it
// lives in exactly one file, keeps all seven rungs in order, says it runs after
// the code is read, and is loaded by both skills that write Go.
func TestRestraintLadder(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	const owner = "skills/go-code-refactor/references/LADDER.md"
	const audit = "skills/go-code-refactor/references/OVER-ENGINEERING.md"

	content, err := os.ReadFile(filepath.Join(root, owner))
	if err != nil {
		t.Fatalf("read %s: %v", owner, err)
	}
	ladder := string(content)
	if !strings.Contains(ladder, "## The Restraint Ladder") {
		t.Fatalf("%s must own the restraint ladder section", owner)
	}

	// Rungs in ponytail order: existence, reuse, stdlib, platform, existing
	// module, one line, minimum that works.
	rungs := []string{
		"Does this need to exist at all?",
		"Can you reuse existing code?",
		"Does the standard library provide it?",
		"Does a language or toolchain feature cover it?",
		"Does a module in `go.mod` provide it?",
		"Can it be one line?",
		"the minimum that works",
	}
	prev := -1
	for i, rung := range rungs {
		at := strings.Index(ladder, rung)
		if at < 0 {
			t.Errorf("restraint ladder is missing rung %d: %q", i+1, rung)
			continue
		}
		if at < prev {
			t.Errorf("rung %d (%q) appears before rung %d", i+1, rung, i)
		}
		prev = at
	}

	// Understanding is never the thing the ladder shortens.
	for _, phrase := range []string{
		"Understand the problem before you apply the ladder",
		"Trace the execution path from start to finish",
		"Do not shorten the investigation",
	} {
		if !strings.Contains(ladder, phrase) {
			t.Errorf("restraint ladder must keep the read-first rule (%q missing)", phrase)
		}
	}

	// The ponytail rules that shape a write, not only an audit.
	for _, phrase := range []string{
		"correct on edge cases",
		"root-cause fix",
		"If a routine assumption fits the request, state it briefly and continue",
		"skipped: <X>, add when <Y>",
		"Include a runnable check for nontrivial logic",
		"Skip tests for speculative requirements",
		"Respect the user's explicit choice the first time",
	} {
		if !strings.Contains(ladder, phrase) {
			t.Errorf("restraint rules must keep the ponytail write rule (%q missing)", phrase)
		}
	}

	// Без цього правила моделі бачили небезпеку і записували її в skipped.
	// Без прикладу зі зміною пароля Haiku 5.5 пройшов credentials 0/3, з ним 6/6.
	for _, phrase := range []string{
		"the control is part of the request",
		"such as a password change",
		"Never list it as skipped or as a user decision",
		"This excludes harms the code already had and general hardening",
	} {
		if !strings.Contains(ladder, phrase) {
			t.Errorf("restraint ladder must keep the safe-change rule (%q missing)", phrase)
		}
	}

	// Rungs 3 and 4 made concrete: the table of Go features that replace a
	// hand-written block. Read on demand; the style owner routes to it.
	auditContent, err := os.ReadFile(filepath.Join(root, audit))
	if err != nil {
		t.Fatalf("read %s: %v", audit, err)
	}
	reachFor := string(auditContent)
	if !strings.Contains(reachFor, "## Reach For What Go Ships") {
		t.Errorf("%s must own the reach-for table", audit)
	}
	for _, row := range []string{
		"slices.Sorted(maps.Keys(m))",
		"for i := range n",
		"iter.Seq",
		"errors.AsType[T]",
		"wg.Go",
		"//go:embed",
		"cmp.Or",
		"//go:generate go tool stringer",
	} {
		if !strings.Contains(reachFor, row) {
			t.Errorf("reach-for table is missing %q", row)
		}
	}
	styleCore, err := os.ReadFile(filepath.Join(root, "skills", "go-style-core", "SKILL.md"))
	if err != nil {
		t.Fatalf("read go-style-core SKILL.md: %v", err)
	}
	if !strings.Contains(string(styleCore), "OVER-ENGINEERING.md#reach-for-what-go-ships") {
		t.Error("go-style-core Write Current Go must route to the reach-for table")
	}

	// Lazy, not negligent.
	for _, guard := range []string{
		"trust boundaries",
		"prevents data loss",
		"security controls",
		"accessibility",
		"tests that fail when the",
	} {
		if !strings.Contains(ladder, guard) {
			t.Errorf("restraint ladder must preserve %q", guard)
		}
	}

	// One owner: the rung text must not be re-duplicated into a second,
	// possibly differently ordered, ladder.
	fingerprints := []string{"Can it be one line?", "Does this need to exist at all?"}
	for _, dir := range findSkillDirs(t) {
		docs, err := filepath.Glob(filepath.Join(dir, "*.md"))
		if err != nil {
			t.Fatalf("glob %s: %v", dir, err)
		}
		refs, err := filepath.Glob(filepath.Join(dir, "references", "*.md"))
		if err != nil {
			t.Fatalf("glob %s references: %v", dir, err)
		}
		for _, path := range append(docs, refs...) {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				t.Fatalf("rel %s: %v", path, err)
			}
			if filepath.ToSlash(rel) == owner {
				continue
			}
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", rel, err)
			}
			for _, fingerprint := range fingerprints {
				if strings.Contains(string(body), fingerprint) {
					t.Errorf("%s copies ladder rung %q; route to %s instead", rel, fingerprint, owner)
				}
			}
		}
	}

	// Both writing skills have to reach the ladder before the first edit.
	for _, rel := range []string{"skills/go-code/SKILL.md", "skills/go-code-refactor/SKILL.md"} {
		body, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(body)
		if !strings.Contains(text, "LADDER.md") {
			t.Errorf("%s must route to %s", rel, owner)
		}
		if !strings.Contains(text, "ladder") {
			t.Errorf("%s must name the restraint ladder as something to climb before writing", rel)
		}
	}

	// The router applies the ladder to every task.
	goCode, err := os.ReadFile(filepath.Join(root, "skills", "go-code", "SKILL.md"))
	if err != nil {
		t.Fatalf("read go-code SKILL.md: %v", err)
	}
	if !strings.Contains(strings.Join(strings.Fields(string(goCode)), " "), "Apply the restraint ladder to new code, fixes, and restructuring") {
		t.Error("go-code step 5 must apply the restraint ladder to new code, fixes, and restructuring")
	}
}

// TestDeleteFirstRule pins the priority shared by the three skills that write,
// reshape, or judge Go: fewer lines as the instrument, readability as the goal,
// deletion before restructuring. The rule has one owner; the router and the
// review checklist route to it, and the checklist opens with it.
func TestDeleteFirstRule(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	const owner = "skills/go-code-refactor/SKILL.md"

	content, err := os.ReadFile(filepath.Join(root, owner))
	if err != nil {
		t.Fatalf("read %s: %v", owner, err)
	}
	for _, phrase := range []string{
		"## Delete Before You Restructure",
		"Line count is the instrument; readability is the goal",
		"code that stops existing",
		"delete, then shorten, then restructure",
		"never golf",
	} {
		if !strings.Contains(string(content), phrase) {
			t.Errorf("%s must keep the delete-first rule (%q missing)", owner, phrase)
		}
	}
	assertOnlySkillDoc(t, root, "Delete Before You Restructure", map[string]bool{owner: true})

	const anchor = "../go-code-refactor/SKILL.md#delete-before-you-restructure"
	for _, rel := range []string{"skills/go-code/SKILL.md", "skills/go-code-review/SKILL.md"} {
		body, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if !strings.Contains(string(body), anchor) {
			t.Errorf("%s must route to %s", rel, anchor)
		}
	}

	// Resource Routing, Review Procedure, then the checklist — Less Code first.
	var sections []string
	for _, line := range readLines(t, filepath.Join(root, "skills", "go-code-review", "SKILL.md")) {
		if after, ok := strings.CutPrefix(line, "## "); ok {
			sections = append(sections, after)
		}
	}
	if len(sections) < 3 || sections[2] != "Less Code" {
		t.Errorf("go-code-review checklist must open with Less Code, got sections %v", sections)
	}
}

// TestGoVersionBaseline pins the Go 1.27 guidance so a toolchain bump cannot
// silently leave the skills describing an older language.
func TestGoVersionBaseline(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	read := func(rel string) string {
		t.Helper()
		content, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(content)
	}

	compat := read("skills/go-style-core/references/COMPATIBILITY.md")
	for _, needle := range []string{
		"Baseline for all skills in this repository: **Go 1.27**",
		"Generic methods",
		"errors.AsType",
		"encoding/json/v2",
		"httptest.NewTestServer",
		"go tool fix help",
	} {
		if !strings.Contains(compat, needle) {
			t.Errorf("COMPATIBILITY.md is missing %q", needle)
		}
	}

	// Every skill that carries compatibility metadata must name the baseline,
	// so a reader never has to guess which Go release the guidance assumes.
	for _, dir := range findSkillDirs(t) {
		rel := "skills/" + filepath.Base(dir) + "/SKILL.md"
		body := read(rel)
		if !strings.Contains(body, "> Compatibility:") {
			continue
		}
		if !strings.Contains(body, "COMPATIBILITY.md") {
			t.Errorf("%s has compatibility metadata but does not route to COMPATIBILITY.md", rel)
		}
	}

	// Guidance that must exist somewhere, in its owning skill.
	for rel, needles := range map[string][]string{
		"skills/go-generics/SKILL.md":                       {"## Generic Methods", "maphash.ComparableHasher"},
		"skills/go-error-handling/SKILL.md":                 {"errors.AsType[*fs.PathError]"},
		"skills/go-testing/SKILL.md":                        {"httptest.NewTestServer(t, h)", "synctest.Sleep", "t.Context()"},
		"skills/go-linting/SKILL.md":                        {"## Verification Gate", "go fix -diff <changed packages>", "govulncheck"},
		"skills/go-packages/SKILL.md":                       {"## Dependency Ladder", "encoding/json/v2"},
		"skills/go-style-core/references/INITIALIZATION.md": {"new(computeLimit())"},
		"skills/go-logging/SKILL.md":                        {"slog.NewMultiHandler", "slog.GroupAttrs"},
		"skills/go-defensive/SKILL.md":                      {"os.OpenRoot", "slices.Clone"},
		"skills/go-data-structures/SKILL.md":                {"post-burst heap profile"},
		"skills/go-style-core/SKILL.md":                     {"strings.CutLast", "time.Tick", "errors.Is(err, target)", "go doc", "## Current Go Idiom Card"},
	} {
		body := read(rel)
		for _, needle := range needles {
			if !strings.Contains(body, needle) {
				t.Errorf("%s is missing Go 1.27 guidance %q", rel, needle)
			}
		}
	}

	// Loop-variable capture was fixed in Go 1.22; the workaround must not be
	// presented as live guidance anywhere.
	// RE2 has no backreferences, so match "a := b" and compare the two names.
	staleCapture := regexp.MustCompile(`(?m)^\s*([a-zA-Z_][a-zA-Z0-9_]*) := ([a-zA-Z_][a-zA-Z0-9_]*)\s*(//.*)?$`)
	err := filepath.WalkDir(filepath.Join(root, "skills"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		for _, m := range staleCapture.FindAllStringSubmatch(string(content), -1) {
			if m[1] != m[2] {
				continue
			}
			rel, _ := filepath.Rel(root, path)
			t.Errorf("%s keeps a pre-Go-1.22 loop-variable capture: %q", filepath.ToSlash(rel), strings.TrimSpace(m[0]))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk skills: %v", err)
	}
}

func assertOnlySkillDoc(t *testing.T, root, needle string, allowed map[string]bool) {
	t.Helper()
	err := filepath.WalkDir(filepath.Join(root, "skills"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(content), needle) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !allowed[rel] {
			t.Errorf("%q appears in non-owner document %s", needle, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk skill docs: %v", err)
	}
}

func assertNoSkillDocContains(t *testing.T, root, needle string) {
	t.Helper()
	assertOnlySkillDoc(t, root, needle, map[string]bool{})
}

func TestFixtureLayout(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	matches, err := filepath.Glob(filepath.Join(root, "evals", "fixtures", "*.go"))
	if err != nil {
		t.Fatalf("glob root fixtures: %v", err)
	}
	if len(matches) > 0 {
		t.Fatalf("orphaned root fixture files remain: %v", matches)
	}
}

func requireJSONKeySet(t *testing.T, label string, obj map[string]json.RawMessage, required, optional []string) {
	t.Helper()
	allowed := map[string]bool{}
	for _, key := range required {
		allowed[key] = true
		if _, ok := obj[key]; !ok {
			t.Fatalf("%s missing required key %q", label, key)
		}
	}
	for _, key := range optional {
		allowed[key] = true
	}
	for key := range obj {
		if !allowed[key] {
			t.Fatalf("%s has unknown key %q", label, key)
		}
	}
}

func TestEvalsJSONSchema(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	content, err := os.ReadFile(filepath.Join(root, "evals", "evals.json"))
	if err != nil {
		t.Fatalf("read evals.json: %v", err)
	}
	type triggerEval struct {
		Query            string    `json:"query"`
		ShouldTrigger    []string  `json:"should_trigger"`
		ShouldNotTrigger *[]string `json:"should_not_trigger"`
		Notes            string    `json:"notes"`
		Set              string    `json:"set"`
	}
	type qualityEval struct {
		ID             int      `json:"id"`
		Prompt         string   `json:"prompt"`
		Files          []string `json:"files"`
		ExpectedOutput string   `json:"expected_output"`
		TargetSkills   []string `json:"target_skills"`
		Assertions     []string `json:"assertions"`
		Set            string   `json:"set"`
		Trap           *string  `json:"trap"`
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(content, &top); err != nil {
		t.Fatalf("parse evals.json: %v", err)
	}
	requireJSONKeySet(t, "evals.json", top, []string{"description", "trigger_evals", "quality_evals"}, nil)

	var description string
	if err := json.Unmarshal(top["description"], &description); err != nil {
		t.Fatalf("parse evals.json description: %v", err)
	}
	if description == "" {
		t.Fatal("evals.json description is empty")
	}

	var triggerRaw []json.RawMessage
	if err := json.Unmarshal(top["trigger_evals"], &triggerRaw); err != nil {
		t.Fatalf("parse trigger_evals: %v", err)
	}
	if len(triggerRaw) == 0 {
		t.Fatal("evals.json has no trigger_evals")
	}
	triggerEvals := make([]triggerEval, 0, len(triggerRaw))
	for i, raw := range triggerRaw {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			t.Fatalf("parse trigger_evals[%d] as object: %v", i, err)
		}
		requireJSONKeySet(t, "trigger_evals", obj, []string{"query", "should_trigger", "notes", "set"}, []string{"should_not_trigger"})
		var ev triggerEval
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Fatalf("parse trigger_evals[%d]: %v", i, err)
		}
		triggerEvals = append(triggerEvals, ev)
	}

	var qualityRaw []json.RawMessage
	if err := json.Unmarshal(top["quality_evals"], &qualityRaw); err != nil {
		t.Fatalf("parse quality_evals: %v", err)
	}
	if len(qualityRaw) == 0 {
		t.Fatal("evals.json has no quality_evals")
	}
	qualityEvals := make([]qualityEval, 0, len(qualityRaw))
	for i, raw := range qualityRaw {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			t.Fatalf("parse quality_evals[%d] as object: %v", i, err)
		}
		requireJSONKeySet(t, "quality_evals", obj, []string{"id", "prompt", "expected_output", "target_skills", "assertions", "set"}, []string{"files", "trap"})
		var ev qualityEval
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Fatalf("parse quality_evals[%d]: %v", i, err)
		}
		qualityEvals = append(qualityEvals, ev)
	}

	skills := map[string]bool{}
	for _, dir := range findSkillDirs(t) {
		skills[filepath.Base(dir)] = true
	}
	validSet := func(set string) bool {
		return set == "train" || set == "validation"
	}
	for i, ev := range triggerEvals {
		if ev.Query == "" {
			t.Errorf("trigger_evals[%d] query is empty", i)
		}
		if ev.Notes == "" {
			t.Errorf("trigger_evals[%d] notes is empty", i)
		}
		if !validSet(ev.Set) {
			t.Errorf("trigger_evals[%d] set = %q, want train or validation", i, ev.Set)
		}
		for _, skill := range ev.ShouldTrigger {
			if !skills[skill] {
				t.Errorf("trigger_evals[%d] references missing skill %q", i, skill)
			}
		}
		if ev.ShouldNotTrigger == nil {
			continue
		}
		// A negative control already fails on any skill; the list is for the
		// neighbors a positive case must not pull in.
		if len(*ev.ShouldNotTrigger) == 0 || len(ev.ShouldTrigger) == 0 {
			t.Errorf("trigger_evals[%d] should_not_trigger needs entries and a non-empty should_trigger", i)
		}
		for _, skill := range *ev.ShouldNotTrigger {
			if !skills[skill] {
				t.Errorf("trigger_evals[%d] should_not_trigger references missing skill %q", i, skill)
			}
			if slices.Contains(ev.ShouldTrigger, skill) {
				t.Errorf("trigger_evals[%d] lists %q in both should_trigger and should_not_trigger", i, skill)
			}
		}
	}

	seenIDs := map[int]bool{}
	for i, ev := range qualityEvals {
		if ev.ID <= 0 {
			t.Errorf("quality_evals[%d] id must be positive, got %d", i, ev.ID)
		}
		if seenIDs[ev.ID] {
			t.Errorf("quality_evals[%d] duplicate id %d", i, ev.ID)
		}
		seenIDs[ev.ID] = true
		if ev.Prompt == "" {
			t.Errorf("quality_evals[%d] prompt is empty", i)
		}
		if ev.ExpectedOutput == "" {
			t.Errorf("quality_evals[%d] expected_output is empty", i)
		}
		if ev.Trap != nil && *ev.Trap == "" {
			t.Errorf("quality_evals[%d] trap is present but empty", i)
		}
		if !validSet(ev.Set) {
			t.Errorf("quality_evals[%d] set = %q, want train or validation", i, ev.Set)
		}
		if len(ev.TargetSkills) == 0 {
			t.Errorf("quality_evals[%d] target_skills is empty", i)
		}
		for _, skill := range ev.TargetSkills {
			if !skills[skill] {
				t.Errorf("quality_evals[%d] references missing skill %q", i, skill)
			}
		}
		if len(ev.Assertions) == 0 {
			t.Errorf("quality_evals[%d] assertions is empty", i)
		}
		for j, assertion := range ev.Assertions {
			if assertion == "" {
				t.Errorf("quality_evals[%d].assertions[%d] is empty", i, j)
			}
		}
		for _, rel := range ev.Files {
			if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
				t.Errorf("quality_evals[%d] file %q missing: %v", i, rel, err)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// TestCrossRefs - verify all file references between skills resolve
// ---------------------------------------------------------------------------

func TestCrossRefs(t *testing.T) {
	t.Parallel()
	skillDirs := findSkillDirs(t)
	reFileRef := regexp.MustCompile(`\((?:references|scripts|assets)/[^)]+\)`)
	reCrossSkill := regexp.MustCompile(`\(\.\./go-[^/]+/SKILL\.md(?:#[^)]+)?\)`)

	for _, dir := range skillDirs {
		dirName := filepath.Base(dir)
		t.Run(dirName+"/links", func(t *testing.T) {
			t.Parallel()
			content, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
			if err != nil {
				t.Fatalf("read SKILL.md: %v", err)
			}

			// A link may carry a heading anchor; the file must exist and the
			// heading must be there, or the model lands at the top of the
			// wrong file with no error.
			check := func(kind, ref string) {
				target := ref[1 : len(ref)-1] // strip parens
				relPath, anchor, _ := strings.Cut(target, "#")
				absPath := filepath.Join(dir, relPath)
				if _, err := os.Stat(absPath); os.IsNotExist(err) {
					t.Errorf("broken %s: %s -> %s", kind, dirName, target)
					return
				}
				if anchor != "" && strings.HasSuffix(absPath, ".md") && !hasHeadingAnchor(t, absPath, anchor) {
					t.Errorf("broken %s anchor: %s -> %s (no such heading)", kind, dirName, target)
				}
			}
			for _, ref := range reFileRef.FindAllString(string(content), -1) {
				check("reference", ref)
			}
			for _, ref := range reCrossSkill.FindAllString(string(content), -1) {
				check("cross-skill reference", ref)
			}
		})

		t.Run(dirName+"/orphans", func(t *testing.T) {
			t.Parallel()
			content, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
			if err != nil {
				t.Fatalf("read SKILL.md: %v", err)
			}
			skillContent := string(content)

			for _, subdir := range []string{"references", "scripts", "assets"} {
				subPath := filepath.Join(dir, subdir)
				entries, err := os.ReadDir(subPath)
				if err != nil {
					continue
				}
				for _, e := range entries {
					if e.IsDir() {
						continue
					}
					ref := subdir + "/" + e.Name()
					if !strings.Contains(skillContent, ref) {
						t.Errorf("orphaned file: %s/%s not referenced in SKILL.md", dirName, ref)
					}
				}
			}
		})
	}
}

// hasHeadingAnchor reports whether the Markdown file has a heading whose
// GitHub-style slug equals anchor: lowercase, punctuation dropped, spaces to
// hyphens — the same rule the CI link check applies.
func hasHeadingAnchor(t *testing.T, path, anchor string) bool {
	t.Helper()
	nonSlug := regexp.MustCompile(`[^\w\- ]`)
	for _, line := range readLines(t, path) {
		if !strings.HasPrefix(line, "#") {
			continue
		}
		heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
		slug := strings.ReplaceAll(nonSlug.ReplaceAllString(strings.ToLower(heading), ""), " ", "-")
		if slug == anchor {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// TestManifestCounts - the counts advertised in the READMEs and the plugin
// manifests must match what is actually on disk, and the two manifests must
// agree on the version. Every count appears in four files; without this they
// drift the moment a skill, script, or reference is added.
// ---------------------------------------------------------------------------

func TestManifestCounts(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)

	countGlob := func(pattern string) int {
		matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			t.Fatalf("glob %s: %v", pattern, err)
		}
		return len(matches)
	}
	skills := len(findSkillDirs(t))
	references := countGlob("skills/*/references/*.md")
	scripts := countGlob("skills/*/scripts/*.sh")
	assets := countGlob("skills/*/assets/*")

	var evalCounts struct {
		Trigger []json.RawMessage `json:"trigger_evals"`
		Quality []json.RawMessage `json:"quality_evals"`
	}
	evalsJSON, err := os.ReadFile(filepath.Join(root, "evals", "evals.json"))
	if err != nil {
		t.Fatalf("read evals.json: %v", err)
	}
	if err := json.Unmarshal(evalsJSON, &evalCounts); err != nil {
		t.Fatalf("parse evals.json: %v", err)
	}

	for _, tc := range []struct {
		file    string
		pattern string
		want    int
	}{
		{"README.md", `(\d+) modular skills`, skills},
		{"README.md", `(\d+) reference files`, references},
		{"README.md", `(\d+) bundled scripts`, scripts},
		{"README.md", `(\d+) scripts automate`, scripts},
		{"README.md", `(\d+) asset templates`, assets},
		{"README.md", `(\d+) trigger evals`, len(evalCounts.Trigger)},
		{"README.md", `(\d+) quality evals`, len(evalCounts.Quality)},
		{"README.uk.md", `(\d+) eval\S* на тригери`, len(evalCounts.Trigger)},
		{"README.uk.md", `(\d+) eval\S* на якість`, len(evalCounts.Quality)},
		{"README.uk.md", `(\d+) модульн\S+ скіл`, skills},
		{"README.uk.md", `(\d+) довідков\S+ файл\S*`, references},
		{"README.uk.md", `(\d+) вбудованих скриптів`, scripts},
		{"README.uk.md", `(\d+) скриптів автоматизують`, scripts},
		{"README.uk.md", `(\d+) шаблон\S*-ассет\S*`, assets},
		{".claude-plugin/plugin.json", `(\d+) modular skills`, skills},
		{".claude-plugin/plugin.json", `(\d+) reference files`, references},
		{".claude-plugin/plugin.json", `(\d+) automation scripts`, scripts},
		{".claude-plugin/plugin.json", `(\d+) asset templates`, assets},
		{".claude-plugin/marketplace.json", `(\d+) modular skills`, skills},
		{".claude-plugin/marketplace.json", `(\d+) reference files`, references},
		{".claude-plugin/marketplace.json", `(\d+) automation scripts`, scripts},
		{".claude-plugin/marketplace.json", `(\d+) asset templates`, assets},
	} {
		t.Run(tc.file+"/"+tc.pattern, func(t *testing.T) {
			t.Parallel()
			content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(tc.file)))
			if err != nil {
				t.Fatalf("read %s: %v", tc.file, err)
			}
			matches := regexp.MustCompile(tc.pattern).FindAllStringSubmatch(string(content), -1)
			if len(matches) == 0 {
				t.Fatalf("%s no longer states a count matching %q", tc.file, tc.pattern)
			}
			for _, m := range matches {
				if m[1] != strconv.Itoa(tc.want) {
					t.Errorf("%s says %q, but the repository has %d", tc.file, m[0], tc.want)
				}
			}
		})
	}

	t.Run("VersionsAgree", func(t *testing.T) {
		t.Parallel()
		var plugin struct {
			Version string `json:"version"`
		}
		readJSON(t, filepath.Join(root, ".claude-plugin", "plugin.json"), &plugin)

		var marketplace struct {
			Metadata struct {
				Version string `json:"version"`
			} `json:"metadata"`
			Plugins []struct {
				Version string `json:"version"`
			} `json:"plugins"`
		}
		readJSON(t, filepath.Join(root, ".claude-plugin", "marketplace.json"), &marketplace)

		if plugin.Version == "" {
			t.Fatal("plugin.json has no version")
		}
		if marketplace.Metadata.Version != plugin.Version {
			t.Errorf("marketplace metadata version %q != plugin version %q", marketplace.Metadata.Version, plugin.Version)
		}
		for i, p := range marketplace.Plugins {
			if p.Version != plugin.Version {
				t.Errorf("marketplace plugins[%d] version %q != plugin version %q", i, p.Version, plugin.Version)
			}
		}
		if !strings.Contains(readFile(t, filepath.Join(root, "CHANGELOG.md")), "["+plugin.Version+"]") {
			t.Errorf("CHANGELOG.md has no [%s] section for the current plugin version", plugin.Version)
		}
	})
}

func readJSON(t *testing.T, path string, target any) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(content, target); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(content)
}

// TestBoundsRulesNameTheirCheck pins the line beside each rule check-bounds.sh
// enforces: the owner's text keeps the rule and names the check that fails
// when it is broken, with the script's rule id.
func TestBoundsRulesNameTheirCheck(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	// section is the text from heading to the next heading of the same or a
	// higher level.
	section := func(t *testing.T, rel, heading string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		level := strings.Index(heading, " ")
		var b strings.Builder
		in := false
		for line := range strings.Lines(string(raw)) {
			if trimmed := strings.TrimRight(line, "\n"); trimmed == heading {
				in = true
				continue
			} else if in && strings.HasPrefix(trimmed, "#") {
				if n := strings.Index(trimmed, " "); n > 0 && n <= level && strings.Trim(trimmed[:n], "#") == "" {
					break
				}
			}
			if in {
				b.WriteString(line)
			}
		}
		if !in {
			t.Fatalf("%s: no %q heading", rel, heading)
		}
		return b.String()
	}
	for _, tc := range []struct {
		file, heading string
		rules         []string
	}{
		{"skills/go-security/references/RESOURCES.md", "## Decoder bounds",
			[]string{"readall-decompressed", "readall-response-body", "csv-readall", "xlsx-getrows", "xlsx-unzip-limit", "make-unchecked-size", "multipart-part-close"}},
		{"skills/go-http/references/CLIENTS.md", "### Bounded Response Bodies", []string{"readall-response-body"}},
		{"skills/go-concurrency/SKILL.md", "### Core Rules", []string{"errgroup-unbounded", "goroutine-per-request"}},
		{"skills/go-code/SKILL.md", "## Close With The Gate", nil},
	} {
		text := section(t, tc.file, tc.heading)
		if !strings.Contains(text, "scripts/check-bounds.sh") {
			t.Errorf("%s %q does not name check-bounds.sh", tc.file, tc.heading)
		}
		for _, rule := range tc.rules {
			if !strings.Contains(text, "`"+rule+"`") {
				t.Errorf("%s %q does not name the rule %s", tc.file, tc.heading, rule)
			}
		}
	}
}
