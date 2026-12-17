package evals_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func skillScript(t *testing.T, skill, name string) string {
	t.Helper()
	return filepath.Join(repoRoot(t), "skills", skill, "scripts", name)
}

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}
}

// A file target is read with its whole package: the package comment in doc.go
// counts, and an implementation in another file makes the interface the same
// finding the directory target reports.
func TestScriptFileTargetReadsWholePackage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod":        "module filetarget\n\ngo 1.27\n",
		"pay/doc.go":    "// Package pay charges cards.\npackage pay\n",
		"pay/charge.go": "package pay\n\n// Store keeps charges.\ntype Store interface{ Get() int }\n\nfunc Refund() {}\n",
		"pay/mem.go":    "package pay\n\ntype memStore struct{}\n\nfunc (memStore) Get() int { return 1 }\n",
	})
	names := func(t *testing.T, out []byte) []string {
		t.Helper()
		var result struct {
			Missing []jsonFinding `json:"missing"`
		}
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatalf("parse JSON: %v\n%s", err, out)
		}
		var got []string
		for _, m := range result.Missing {
			got = append(got, m.Name)
		}
		return got
	}

	out := runCommandInDir(t, dir, 1, "bash", skillScript(t, "go-documentation", "check-docs.sh"), "--json", "pay/charge.go")
	if got := names(t, out); !slices.Equal(got, []string{"Refund"}) {
		t.Errorf("check-docs.sh pay/charge.go missing = %q, want only Refund: the package comment is in pay/doc.go", got)
	}
	for _, target := range []string{"./pay", "pay/charge.go"} {
		out := runCommandInDir(t, dir, 1, "bash", skillScript(t, "go-interfaces", "check-interface-compliance.sh"), "--json", target)
		if got := names(t, out); !slices.Equal(got, []string{"Store"}) {
			t.Errorf("check-interface-compliance.sh %s missing = %q, want Store: pay/mem.go implements it", target, got)
		}
	}
}

// check-docs marks the findings the lint gate excludes, and skips Len, Less,
// and Swap only on a type that declares all three, as revive does.
func TestCheckDocsAdvisoryAndSortMethods(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod":                  "module docsadvisory\n\ngo 1.27\n",
		"internal/store/store.go": "// Package store keeps rows.\npackage store\n\nfunc Open() {}\n",
		"api/api.go": `// Package api is the public surface.
package api

func Serve() {}

// ByLen sorts by length.
type ByLen []string

func (s ByLen) Len() int           { return len(s) }
func (s ByLen) Less(i, j int) bool { return len(s[i]) < len(s[j]) }
func (s ByLen) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

// Half declares one of the three.
type Half []int

func (h Half) Len() int { return len(h) }
`,
	})
	out := runCommandInDir(t, dir, 1, "bash", skillScript(t, "go-documentation", "check-docs.sh"), "--json", "./...")
	var result struct {
		Missing []struct {
			File     string `json:"file"`
			Line     int    `json:"line"`
			Name     string `json:"name"`
			Advisory bool   `json:"advisory"`
		} `json:"missing"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("parse JSON: %v\n%s", err, out)
	}
	type finding struct {
		file     string
		line     int
		name     string
		advisory bool
	}
	var got []finding
	for _, m := range result.Missing {
		got = append(got, finding{m.File, m.Line, m.Name, m.Advisory})
	}
	want := []finding{
		{"api/api.go", 4, "Serve", false},
		{"api/api.go", 16, "Len", false},
		{"internal/store/store.go", 4, "Open", true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("check-docs.sh ./... missing = %+v, want %+v", got, want)
	}
}

// A call through a value of a named func type converts its argument to the
// interface, as a call through a plain func does.
func TestInterfaceComplianceCallThroughNamedFuncType(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod": "module namedfunc\n\ngo 1.27\n",
		"sink.go": `package namedfunc

// Sink takes bytes.
type Sink interface{ Put([]byte) }

type buf struct{}

func (buf) Put([]byte) {}

type handler func(Sink)

func run(h handler) { h(buf{}) }
`,
	})
	out := runCommandInDir(t, dir, 0, "bash", skillScript(t, "go-interfaces", "check-interface-compliance.sh"), "--json", ".")
	if !strings.Contains(string(out), `"count_missing":0`) {
		t.Errorf("check-interface-compliance.sh: h(buf{}) through type handler func(Sink) is a conversion to Sink, got\n%s", out)
	}
}

// A branch behind its base is compared with the branch point: the test the
// base gained after it is not the branch's deletion.
func TestPreReviewComparesWithMergeBase(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		runCommandInDir(t, dir, 0, "git", append([]string{"-c", "user.email=t@example.com", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	}
	const calcTest = "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Error(\"Add(1, 2) != 3\")\n\t}\n}\n"
	writeTree(t, dir, map[string]string{
		"go.mod":            "module mergebase\n\ngo 1.27\n",
		".golangci.yml":     "version: \"2\"\nlinters:\n  default: none\n",
		"calc/calc.go":      "package calc\n\n// Add returns a + b.\nfunc Add(a, b int) int { return a + b }\n",
		"calc/calc_test.go": calcTest,
	})
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "base")
	git("branch", "-M", "base")
	git("checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(dir, "calc", "sub.go"), "package calc\n\n// Sub returns a - b.\nfunc Sub(a, b int) int { return a - b }\n")
	git("add", ".")
	git("commit", "-q", "-m", "sub")
	git("checkout", "-q", "base")
	writeFile(t, filepath.Join(dir, "calc", "calc_test.go"), calcTest+"\nfunc TestAddZero(t *testing.T) {\n\tif Add(0, 0) != 0 {\n\t\tt.Error(\"Add(0, 0) != 0\")\n\t}\n}\n")
	git("commit", "-q", "-am", "zero")
	git("checkout", "-q", "feature")

	// An import path target resolves to its directory for gofmt and the diff.
	for _, target := range []string{"./...", "mergebase/..."} {
		out := runCommandInDir(t, dir, 0, "bash", skillScript(t, "go-code-review", "pre-review.sh"), "--json", "--new-from-rev", "base", target)
		if !strings.Contains(string(out), `"bar":{"status":"pass","findings":[]}`) {
			t.Errorf("pre-review.sh --new-from-rev base %s on a branch behind base: want bar pass with no findings, got\n%s", target, out)
		}
	}
}

// The bar reads the lint config the run used, not only the target's subtree:
// a root .golangci.yml that drops a linter is a finding when the review
// target is ./internal/....
func TestPreReviewBarSeesConfigOutsideTarget(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		runCommandInDir(t, dir, 0, "git", append([]string{"-c", "user.email=t@example.com", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	}
	writeTree(t, dir, map[string]string{
		"go.mod":        "module rootcfg\n\ngo 1.27\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [gosec]\n",
		"internal/a.go": "package internal\n\n// A returns one.\nfunc A() int { return 1 }\n",
	})
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "base")
	writeFile(t, filepath.Join(dir, ".golangci.yml"), "version: \"2\"\nlinters:\n  default: none\n")
	out := runCommandInDir(t, dir, 1, "bash", skillScript(t, "go-code-review", "pre-review.sh"), "--json", "--new-from-rev", "HEAD", "./internal/...")
	if !strings.Contains(string(out), `"rule":"lint-config-changed","file":".golangci.yml"`) {
		t.Errorf("pre-review.sh --new-from-rev HEAD ./internal/... after the root config dropped gosec: want a lint-config-changed finding, got\n%s", out)
	}
}

// pre-review reports what each check finds whatever the project configures:
// a lint config with issues-exit-code 0 still fails, a changed file named
// outside ASCII is still formatted, and gofmt reads only the selected
// packages, not testdata/ or a nested module.
func TestPreReviewFindingsSurvive(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	script := skillScript(t, "go-code-review", "pre-review.sh")
	type result struct {
		Gofmt struct {
			Status string   `json:"status"`
			Files  []string `json:"files"`
		} `json:"gofmt"`
		GolangciLint struct {
			Status string `json:"status"`
		} `json:"golangci_lint"`
		Result string `json:"result"`
	}
	parse := func(t *testing.T, out []byte) result {
		t.Helper()
		var r result
		if err := json.Unmarshal(out, &r); err != nil {
			t.Fatalf("parse JSON: %v\n%s", err, out)
		}
		return r
	}

	t.Run("IssuesExitCodeZero", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{
			"go.mod":        "module exitzero\n\ngo 1.27\n",
			".golangci.yml": "version: \"2\"\nrun:\n  issues-exit-code: 0\nlinters:\n  default: none\n  enable: [revive]\n",
			"a.go":          "package exitzero\n\nfunc Echo(v int) int { return v }\n",
		})
		r := parse(t, runCommandInDir(t, dir, 1, "bash", script, "--json", "./..."))
		if r.GolangciLint.Status != "fail" || r.Result != "fail" {
			t.Errorf("pre-review.sh with run.issues-exit-code 0 and revive findings: golangci_lint %q, result %q; want fail, fail", r.GolangciLint.Status, r.Result)
		}
	})

	t.Run("NonASCIIFileName", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{
			"go.mod":        "module nonascii\n\ngo 1.27\n",
			".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n",
			"ok.go":         "package nonascii\n",
		})
		git := func(args ...string) {
			t.Helper()
			runCommandInDir(t, dir, 0, "git", append([]string{"-c", "user.email=t@example.com", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
		}
		git("init", "-q")
		git("add", ".")
		git("commit", "-q", "-m", "base")
		writeFile(t, filepath.Join(dir, "дані.go"), "package nonascii\nvar  x=1\n")
		r := parse(t, runCommandInDir(t, dir, 1, "bash", script, "--json", "--new-from-rev", "HEAD", "./..."))
		if !slices.Equal(r.Gofmt.Files, []string{"дані.go"}) {
			t.Errorf("pre-review.sh --new-from-rev HEAD with an unformatted дані.go: gofmt files %q, want [дані.go]", r.Gofmt.Files)
		}
	})

	t.Run("SelectedPackagesOnly", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		const unformatted = "package x\nvar  x=1\n"
		writeTree(t, dir, map[string]string{
			"go.mod":         "module scoped\n\ngo 1.27\n",
			".golangci.yml":  "version: \"2\"\nlinters:\n  default: none\n",
			"ok.go":          "package scoped\n",
			"bad/bad.go":     "package bad\nvar  x=1\n",
			"testdata/x.go":  unformatted,
			"sub/go.mod":     "module sub\n\ngo 1.27\n",
			"sub/s.go":       unformatted,
			"vendor/v/v.go":  unformatted,
			"other/other.go": "package other\n",
		})
		r := parse(t, runCommandInDir(t, dir, 1, "bash", script, "--json", "./..."))
		if !slices.Equal(r.Gofmt.Files, []string{"bad/bad.go"}) {
			t.Errorf("pre-review.sh ./... with unformatted files in bad/, testdata/, a nested module, and vendor/: gofmt files %q, want [bad/bad.go]", r.Gofmt.Files)
		}
	})
}

// check-debt scans what ./... scans, counts a marker only in a comment, and
// takes one path.
func TestCheckDebtScanScope(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const stray = "package x\n\n// Kept: never read by the go command.\n"
	writeTree(t, dir, map[string]string{
		"pkg/a.go":      "package a\n\nconst usage = \"// Kept: text in a string\"\n\n// Kept: linear scan. Fix: index it when the list grows.\nvar n = 1\n",
		"testdata/x.go": stray,
		"_gen/x.go":     stray,
		".cache/x.go":   stray,
		"pkg/_skip.go":  stray,
		"pkg/raw.go":    "package a\n\nconst payload = `first\n// Kept: this is payload\n`\n",
	})
	script := skillScript(t, "go-code-refactor", "check-debt.sh")
	out := runCommandInDir(t, dir, 0, "bash", script, "--json", ".")
	var result struct {
		Markers []struct {
			File string `json:"file"`
			Line int    `json:"line"`
		} `json:"markers"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("parse JSON: %v\n%s", err, out)
	}
	if len(result.Markers) != 1 || !pathHasSuffix(result.Markers[0].File, "pkg/a.go") || result.Markers[0].Line != 5 {
		t.Errorf("check-debt.sh . markers = %+v, want the one comment marker at pkg/a.go:5", result.Markers)
	}
	runCommandInDir(t, dir, 2, "bash", script, ".", "pkg")
}

// The logged and returned error is matched by name, whatever the name: cerr
// logged and cerr returned is a finding, cerr logged and err returned is not.
func TestCheckErrorsNamedErrorVariables(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod": "module namederr\n\ngo 1.27\n",
		"close.go": `package namederr

import (
	"fmt"
	"io"
	"log/slog"
)

func closeBoth(a, b io.Closer) error {
	if cerr := a.Close(); cerr != nil {
		slog.Error("close a", "err", cerr)
		return cerr
	}
	if closeErr := b.Close(); closeErr != nil {
		slog.Error("close b", "err", closeErr)
		return fmt.Errorf("close b: %w", closeErr)
	}
	return nil
}

func degrade(a io.Closer) error {
	err := a.Close()
	if cerr := a.Close(); cerr != nil {
		slog.Warn("second close", "err", cerr)
		return err
	}
	return nil
}
`,
	})
	out := runCommandInDir(t, dir, 1, "bash", skillScript(t, "go-error-handling", "check-errors.sh"), "--json", "./...")
	var result struct {
		Findings []jsonFinding `json:"findings"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("parse JSON: %v\n%s", err, out)
	}
	var lines []int
	for _, f := range result.Findings {
		lines = append(lines, f.Line)
	}
	if want := []int{11, 15}; !slices.Equal(lines, want) {
		t.Errorf("check-errors.sh log-and-return lines = %v, want %v (cerr and closeErr; not degrade)", lines, want)
	}
}

// A go command that cannot answer go env is the environment (exit 2 with a
// message), not exit 1, which the contract reads as findings.
func TestWrappersExitTwoWhenGoEnvFails(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	fakeGo := filepath.Join(bin, "go")
	writeFile(t, fakeGo, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(fakeGo, 0o755); err != nil {
		t.Fatal(err)
	}
	path := strings.Join([]string{bin, "/usr/bin", "/bin"}, string(os.PathListSeparator))
	for _, s := range []struct{ skill, name string }{
		{"go-naming", "check-naming.sh"},
		{"go-documentation", "check-docs.sh"},
		{"go-error-handling", "check-errors.sh"},
		{"go-interfaces", "check-interface-compliance.sh"},
	} {
		cmd := exec.CommandContext(t.Context(), "bash", skillScript(t, s.skill, s.name), ".")
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), "PATH="+path, "XDG_CACHE_HOME="+t.TempDir())
		out, err := cmd.CombinedOutput()
		exitErr, ok := errors.AsType[*exec.ExitError](err)
		if !ok || exitErr.ExitCode() != 2 || !strings.Contains(string(out), "go env") {
			t.Errorf("%s with a failing go env: err = %v, output %q; want exit 2 naming go env", s.name, err, out)
		}
	}
}

// The default linters miss the literal fmt.Errorf. Only the bundled config
// enables perfsprint here, and a broken project config must stay visible.
func TestVerifyRefactorLintConfig(t *testing.T) {
	script := skillScript(t, "go-code-refactor", "verify-refactor.sh")
	const project = "version: \"2\"\nlinters:\n  default: none\n  enable: [govet]\n"
	for _, tc := range []struct {
		name, path, config, want string
	}{
		{"bundled", "", "", "fail"},
		{"repository", ".golangci.yml", project, "pass"},
		{"package", "pkg/.golangci.yaml", project, "pass"},
		{"broken", ".golangci.yml", "linters: [", "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, map[string]string{
				"go.mod": "module example\n\ngo 1.27\n",
				"pkg/msg.go": `// Package pkg reports errors.
package pkg

import "fmt"

// Message returns an error.
func Message() error { return fmt.Errorf("empty message") }
`,
			})
			if tc.path != "" {
				writeFile(t, filepath.Join(dir, tc.path), tc.config)
			}
			for _, mode := range []string{"baseline", "after"} {
				out := runCommandInDir(t, dir, 0, "bash", script, "--json", mode, "./pkg/...")
				var got struct {
					Status string `json:"lint_status"`
					Log    string `json:"lint_log_path"`
				}
				if err := json.Unmarshal(out, &got); err != nil {
					t.Fatal(err)
				}
				log := readFile(t, filepath.Join(dir, got.Log))
				if got.Status != tc.want || (tc.want == "fail" && !strings.Contains(log, "perfsprint")) {
					t.Errorf("%s lint = %s, want %s\n%s", mode, got.Status, tc.want, log)
				}
			}
		})
	}
}

// A run whose only test calls t.Skip exercised nothing: test and race are
// recorded as skipped, and diff exits 1 although the summaries match.
func TestVerifyRefactorAllSkipped(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod":    "module skipped\n\ngo 1.27\n",
		"a.go":      "package skipped\n\nfunc A() int { return 1 }\n",
		"a_test.go": "package skipped\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { t.Skip(\"later\") }\n",
	})
	script := skillScript(t, "go-code-refactor", "verify-refactor.sh")
	runCommandInDir(t, dir, 0, "bash", script, "baseline", "./...")
	runCommandInDir(t, dir, 0, "bash", script, "after", "./...")
	summary, err := os.ReadFile(filepath.Join(dir, ".refactor-verify", "after.summary"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"test: skip (no test passed)", "race: skip (no test passed)"} {
		if !strings.Contains(string(summary), want) {
			t.Errorf("after.summary lacks %q:\n%s", want, summary)
		}
	}
	out := runCommandInDir(t, dir, 1, "bash", script, "--json", "diff")
	if !strings.Contains(string(out), `"identical":true,"tests_passed":0`) {
		t.Errorf("diff of two skip-only runs = %s; want identical true, tests_passed 0, exit 1", out)
	}
}

// verify-refactor's diff fails on a go fix hunk the refactor wrote but not on
// a pre-existing one it only shifted, and keys tests by package: a test that
// moved to another package is a difference. The LOC counter builds for the
// host whatever GOOS/GOARCH the caller exported.
func TestVerifyRefactorDiff(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const loop = "(n int) (s int) {\n\tfor i := 0; i < n; i++ {\n\t\ts += i\n\t}\n\treturn s\n}\n"
	writeTree(t, dir, map[string]string{
		"go.mod":      "module ex\n\ngo 1.27\n",
		"a/old.go":    "package a\n\nfunc Old" + loop,
		"a/a.go":      "package a\n\nfunc New() int { return 1 }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestContract(t *testing.T) {}\n",
		"b/b.go":      "package b\n",
	})
	script := skillScript(t, "go-code-refactor", "verify-refactor.sh")
	cross := "linux"
	if runtime.GOOS == "linux" {
		cross = "darwin"
	}
	runCommandInDir(t, dir, 0, "env", "GOOS="+cross, "GOARCH=arm64", "bash", script, "loc-baseline", "./a")
	runCommandInDir(t, dir, 0, "bash", script, "baseline", "./...")

	writeTree(t, dir, map[string]string{
		"a/old.go":    "package a\n\n// Old sums.\nfunc Old" + loop,
		"a/a.go":      "package a\n\nfunc New" + loop,
		"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestContract(t *testing.T) {}\n",
	})
	if err := os.Remove(filepath.Join(dir, "a/a_test.go")); err != nil {
		t.Fatal(err)
	}
	runCommandInDir(t, dir, 0, "bash", script, "after", "./...")
	out := runCommandInDir(t, dir, 1, "bash", script, "--json", "diff")
	var got struct {
		Identical   bool   `json:"identical"`
		Diff        string `json:"diff"`
		Fix         string `json:"fix"`
		FixNewHunks int    `json:"fix_new_hunks"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("diff JSON: %v\n%s", err, out)
	}
	if got.Identical || got.Fix != "fail" || got.FixNewHunks != 1 {
		t.Errorf("diff = identical %t, fix %q, fix_new_hunks %d; want false, fail, 1 (the loop in a/a.go, not the shifted one in a/old.go)\n%s",
			got.Identical, got.Fix, got.FixNewHunks, got.Diff)
	}
	for _, want := range []string{"-test ex/a TestContract: pass", "+test ex/b TestContract: pass", "a/a.go (old)"} {
		if !strings.Contains(got.Diff, want) {
			t.Errorf("diff lacks %q:\n%s", want, got.Diff)
		}
	}
	if strings.Contains(got.Diff, "old.go") {
		t.Errorf("diff reports the pre-existing hunk in a/old.go:\n%s", got.Diff)
	}
}

func TestRefactorIndependentRace(t *testing.T) {
	t.Parallel()
	const skip = "skip (no test passed)"
	for _, tc := range []struct {
		tag, body, normal, race string
		exit                    int
	}{
		{"!race", "", "pass", skip, 0},
		{"race", "", skip, "pass", 0},
		{"", "", skip, skip, 0},
		{"race", "t.Fail()", skip, "fail", 1},
	} {
		t.Run(tc.tag+tc.body, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{"go.mod": "module sample\n\ngo 1.27\n", "a.go": "package sample\n"}
			if tc.tag != "" {
				files["a_test.go"] = "//go:build " + tc.tag + "\n\npackage sample\n\nimport \"testing\"\n\nfunc TestSample(t *testing.T) {" + tc.body + "}\n"
			}
			writeTree(t, dir, files)
			runCommandInDir(t, dir, tc.exit, "bash", skillScript(t, "go-code-refactor", "verify-refactor.sh"), "baseline", "./...")
			data, err := os.ReadFile(filepath.Join(dir, ".refactor-verify", "baseline.summary"))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"test: " + tc.normal, "race: " + tc.race} {
				if !strings.Contains("\n"+string(data)+"\n", "\n"+want+"\n") {
					t.Errorf("missing %q in %s", want, data)
				}
			}
		})
	}
}
