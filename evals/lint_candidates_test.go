package evals_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestLintCandidates runs the experimental profile in
// fixtures/lintcandidates over its control examples and asserts, for every
// candidate linter docs/RULE_COVERAGE.md decides on, which example it reports
// and which it leaves alone. A decision in that file rests on these rows: a
// linter upgrade that changes one fails here before the decision goes stale.
// The profile is not the bundled config; TestBundledLintConfig covers that.
func TestLintCandidates(t *testing.T) {
	golangciLint, err := exec.LookPath("golangci-lint")
	if err != nil {
		t.Fatal("golangci-lint not installed; the candidate profile is checked against it")
	}
	root := repoRoot(t)
	fixture := filepath.Join(root, "evals", "fixtures", "lintcandidates")
	config := filepath.Join(fixture, ".golangci.yml")
	jsonPath := filepath.Join(t.TempDir(), "report.json")
	cmd := exec.CommandContext(t.Context(), golangciLint, "run", "--config", config, "--output.json.path", jsonPath, "./...")
	cmd.Dir = fixture
	if out, err := cmd.CombinedOutput(); err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); !ok || exitErr.ExitCode() != 1 {
			t.Fatalf("golangci-lint run: %v, want exit 1 (findings)\n%s", err, out)
		}
	}
	out, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read golangci-lint JSON: %v", err)
	}
	var report struct {
		Issues []struct {
			FromLinter string
			Text       string
			Pos        struct {
				Filename string
				Line     int
			}
		}
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("decode golangci-lint JSON: %v\n%s", err, out)
	}

	tests := []struct {
		id, file, linter, text string
		line                   int // 0: any line in the file
		want                   bool
	}{
		// Complexity: a tangled decision against a flat chain of error checks.
		{"LC-01", "complexity/route.go", "gocyclo", "", 0, false},
		{"LC-01", "flatchain/setup.go", "gocyclo", "", 0, false},
		{"LC-02", "complexity/route.go", "cyclop", "function Fee", 0, true},
		{"LC-02", "flatchain/setup.go", "cyclop", "function Setup", 0, true},
		{"LC-02", "flatchain/setup.go", "cyclop", "average complexity", 0, true},
		{"LC-03", "complexity/route.go", "gocognit", "Fee", 0, true},
		{"LC-03", "flatchain/setup.go", "gocognit", "Setup", 0, true},
		{"LC-04", "complexity/route.go", "nestif", "", 0, true},
		{"LC-04", "nesting/nested.go", "nestif", "if u != nil", 0, true},
		{"LC-04", "flatchain/setup.go", "nestif", "", 0, false},
		{"LC-04", "nesting/nested.go", "nestif", "if u == nil", 0, false},
		// Correctness.
		{"LC-05", "ctxprop/ctx.go", "contextcheck", "lookupDetached", 26, true},
		{"LC-05", "ctxprop/ctx.go", "contextcheck", "", 31, false},
		{"LC-05", "ctxprop/ctx.go", "contextcheck", "", 36, false},
		{"LC-06", "wasted/assign.go", "wastedassign", "", 8, true},
		{"LC-06", "wasted/assign.go", "staticcheck", "SA4006", 8, true},
		{"LC-06", "wasted/assign.go", "wastedassign", "", 15, false},
		{"LC-07", "partest/par_test.go", "tparallel", "TestTopOnly", 0, true},
		{"LC-07", "partest/par_test.go", "tparallel", "TestBoth", 0, false},
		{"LC-07", "partest/par_test.go", "tparallel", "TestSerial", 0, false},
		// Additional checks.
		{"LC-08", "jsonerr/json.go", "errchkjson", "unsafe type `any`", 18, true},
		{"LC-08", "jsonerr/json.go", "errchkjson", "", 24, false},
		{"LC-08", "jsonerr/json.go", "staticcheck", "SA9005", 0, true},
		{"LC-09", "helpers/helpers_test.go", "thelper", "t.Helper()", 5, true},
		{"LC-09", "helpers/helpers_test.go", "thelper", "", 12, false},
		{"LC-10", "examples/example_test.go", "testableexamples", "missing output", 9, true},
		{"LC-10", "examples/example_test.go", "testableexamples", "", 13, false},
		{"LC-11", "critic/critic.go", "gocritic", "ifElseChain", 6, true},
		{"LC-11", "critic/critic.go", "staticcheck", "QF1003", 6, true},
		{"LC-11", "critic/critic.go", "gocritic", "assignOp", 18, true},
		{"LC-11", "critic/critic.go", "gocritic", "appendAssign", 24, true},
		// Architecture.
		{"LC-12", "banned/print.go", "forbidigo", "fmt.Println", 11, true},
		{"LC-12", "banned/print.go", "forbidigo", "", 17, false},
		{"LC-13", "ifaces/store.go", "ireturn", "NewStore", 0, true},
		{"LC-13", "ifaces/store.go", "iface", "NewStore", 0, true},
		{"LC-13", "ifaces/store.go", "ireturn", "NewConcrete", 0, false},
		{"LC-14", "ifaces/store.go", "interfacebloat", "11", 0, true},
		{"LC-14", "ifaces/store.go", "interfacebloat", "", 9, false},
		{"LC-15", "globals/globals.go", "gochecknoglobals", "counter", 0, true},
		{"LC-15", "globals/globals.go", "gochecknoglobals", "defaultLimits", 0, true},
		{"LC-15", "globals/globals.go", "gochecknoglobals", "ErrMissing", 0, false},
		{"LC-15", "globals/globals.go", "gochecknoglobals", "slugRE", 0, false},
		// Recommendations only.
		{"LC-16", "funclen/long.go", "funlen", "Codes", 0, true},
		{"LC-17", "funclen/long.go", "maintidx", "", 0, false},
		{"LC-18", "funclen/long.go", "dupl", "", 0, false},
	}
	covered := map[string]bool{}
	for _, tt := range tests {
		covered[tt.linter] = true
		got := false
		for _, issue := range report.Issues {
			if issue.FromLinter == tt.linter && pathHasSuffix(issue.Pos.Filename, tt.file) &&
				strings.Contains(issue.Text, tt.text) && (tt.line == 0 || issue.Pos.Line == tt.line) {
				got = true
			}
		}
		if got != tt.want {
			t.Errorf("%s: %s %s:%d finding %q = %t, want %t", tt.id, tt.linter, tt.file, tt.line, tt.text, got, tt.want)
		}
	}

	profile, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	enabled := profileCandidates(string(profile))
	if len(enabled) == 0 {
		t.Fatal("no linters parsed under \"# Candidates\" in the candidate profile's linters.enable list")
	}
	coverage, err := os.ReadFile(filepath.Join(root, "docs", "RULE_COVERAGE.md"))
	if err != nil {
		t.Fatal(err)
	}
	decided := candidateDecisions(string(coverage))
	for _, linter := range enabled {
		if !covered[linter] {
			t.Errorf("profile enables %s, but no control row tests it", linter)
		}
		if !decided[linter] {
			t.Errorf("profile enables %s, but docs/RULE_COVERAGE.md \"Candidate Decisions\" has no row for it", linter)
		}
	}
	for linter := range decided {
		if !strings.Contains(string(profile), "\n    - "+linter+"\n") {
			t.Errorf("docs/RULE_COVERAGE.md decides on %s, which the candidate profile does not run", linter)
		}
	}
}

// profileCandidates returns the names under linters.enable that follow the
// "# Candidates" comment in a golangci-lint v2 YAML file, read by
// indentation: the list ends at the next key. The bundled linters above that
// comment run only to show overlap and get no decision row.
func profileCandidates(yaml string) []string {
	var names []string
	in, candidates := false, false
	for line := range strings.SplitSeq(yaml, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case line == "  enable:":
			in = true
		case !in || trimmed == "":
		case trimmed == "# Candidates":
			candidates = true
		case strings.HasPrefix(trimmed, "#"):
		case strings.HasPrefix(trimmed, "- "):
			if candidates {
				name, _, _ := strings.Cut(strings.TrimPrefix(trimmed, "- "), " ")
				names = append(names, name)
			}
		default:
			in = false
		}
	}
	return names
}

var decisionRow = regexp.MustCompile("^\\| LC-\\d+ \\| `([a-z]+)`")

// candidateDecisions returns the linters named in the first cell after the ID
// of the "Candidate Decisions" table rows.
func candidateDecisions(doc string) map[string]bool {
	_, section, ok := strings.Cut(doc, "\n## Candidate Decisions\n")
	if !ok {
		return nil
	}
	section, _, _ = strings.Cut(section, "\n## ")
	decided := map[string]bool{}
	for line := range strings.SplitSeq(section, "\n") {
		if m := decisionRow.FindStringSubmatch(line); m != nil {
			decided[m[1]] = true
		}
	}
	return decided
}
