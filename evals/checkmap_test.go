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

// TestCheckMapFires runs golangci-lint over fixtures/instructions/checkmap and
// requires every linter and gosec rule in CHECK-MAP.md's Check column to
// report there.
// go-project-instructions deletes a guide's rule once a named check covers it,
// so a linter or ID that does not exist in the pinned golangci-lint, or that
// the fixture's configuration never runs, would delete a rule for nothing.
// Commands with arguments (`govulncheck ./...`, `go mod verify`) are gate
// steps outside golangci-lint and are not run here.
func TestCheckMapFires(t *testing.T) {
	golangciLint, err := exec.LookPath("golangci-lint")
	if err != nil {
		t.Fatal("golangci-lint not installed; the check map is verified against it")
	}
	root := repoRoot(t)
	mapText, err := os.ReadFile(filepath.Join(root, "skills", "go-project-instructions", "references", "CHECK-MAP.md"))
	if err != nil {
		t.Fatal(err)
	}
	wantLinters, wantRules := checkMapChecks(string(mapText))
	if len(wantLinters) == 0 || len(wantRules) == 0 {
		t.Fatalf("CHECK-MAP.md names %d linters and %d gosec rules; the table parser found none", len(wantLinters), len(wantRules))
	}

	fixture := filepath.Join(root, "evals", "fixtures", "instructions", "checkmap")
	jsonPath := filepath.Join(t.TempDir(), "report.json")
	cmd := exec.CommandContext(t.Context(), golangciLint, "run",
		"--config", filepath.Join(fixture, ".golangci.yml"), "--output.json.path", jsonPath, "./...")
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
		}
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("decode golangci-lint JSON: %v\n%s", err, out)
	}
	gotLinters := map[string]bool{}
	gotRules := map[string]bool{}
	// One diagnostic from a linter cannot establish coverage of its other rules.
	wantSignals := map[string][]string{
		"revive":    {"stutters", "context-as-argument:", "var-naming:", "ExportedNoDoc"},
		"errorlint": {"errors.Is", "%w"},
		"sloglint":  {"snake_case", "message should"},
	}
	for _, issue := range report.Issues {
		gotLinters[issue.FromLinter] = true
		for i, signal := range wantSignals[issue.FromLinter] {
			if strings.Contains(issue.Text, signal) {
				wantSignals[issue.FromLinter][i] = ""
			}
		}
		if id, _, ok := strings.Cut(issue.Text, ":"); ok && gosecID.MatchString(id) {
			gotRules[id] = true
		}
	}
	for linter, signals := range wantSignals {
		for _, signal := range signals {
			if signal != "" {
				t.Errorf("%s missed check-map diagnostic containing %q", linter, signal)
			}
		}
	}
	for linter := range wantLinters {
		if !gotLinters[linter] {
			t.Errorf("CHECK-MAP.md checks with linter %q; it reported nothing on the fixture (missing from the fixture's .golangci.yml, renamed, or no violation in the fixture)", linter)
		}
	}
	for id := range wantRules {
		if !gotRules[id] {
			t.Errorf("CHECK-MAP.md checks with gosec %s; it reported nothing on the fixture (not in the pinned gosec, or no violation in the fixture)", id)
		}
	}
}

// TestCheckMapMissedForms keeps a rule in the guide while its check misses an
// ordinary violation. The fixture holds those violations, so silence proves
// each "partial" label. A finding means the pinned linter improved: review the
// row, then move the violation to the checkmap fixture.
func TestCheckMapMissedForms(t *testing.T) {
	golangciLint, err := exec.LookPath("golangci-lint")
	if err != nil {
		t.Fatal("golangci-lint not installed; the check map is verified against it")
	}
	fixtures := filepath.Join(repoRoot(t), "evals", "fixtures", "instructions")
	cmd := exec.CommandContext(t.Context(), golangciLint, "run",
		"--config", filepath.Join(fixtures, "checkmap", ".golangci.yml"),
		"--enable-only", "errcheck,gosec,nolintlint", "./...")
	cmd.Dir = filepath.Join(fixtures, "checkmap_missed")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("a check now reports a form CHECK-MAP.md calls missed: %v\n%s", err, out)
	}

	rows := map[string]string{}
	for line := range strings.Lines(readFile(t, filepath.Join(repoRoot(t), "skills/go-project-instructions/references/CHECK-MAP.md"))) {
		if cells := strings.Split(line, "|"); len(cells) == 5 {
			rows[strings.TrimSpace(cells[1])] = strings.TrimSpace(cells[3])
		}
	}
	for rule, form := range map[string]string{
		"Never listen on all interfaces":                      "http.Server",
		"Never expose pprof":                                  "pprof.Index",
		"Servers set timeouts; no bare `http.ListenAndServe`": "ReadHeaderTimeout",
		"Never build SQL with `Sprintf` or `+`":               "PrepareContext",
		"Files 0600, directories 0750":                        "os.Create",
		"Handle every error":                                  "_",
		"Every suppression names its linter and reason":       "#nosec",
	} {
		if got := rows[rule]; !strings.HasPrefix(got, "partial:") || !strings.Contains(got, form) {
			t.Errorf("CHECK-MAP.md %q coverage = %q, want partial and the missed form %q", rule, got, form)
		}
	}
}

var (
	gosecID     = regexp.MustCompile(`^G\d{3}$`)
	gosecIDText = regexp.MustCompile(`\bG\d{3}\b`)
	backticked  = regexp.MustCompile("`([^`]+)`")
)

// checkMapChecks returns the linters and gosec rule IDs in the Check column of
// CHECK-MAP.md's tables. Prose may name an ID the pinned gosec lacks (a rule
// whose meaning changed between releases); a Check cell may not.
func checkMapChecks(text string) (linters, rules map[string]bool) {
	linters = map[string]bool{}
	rules = map[string]bool{}
	for line := range strings.Lines(text) {
		cells := strings.Split(line, "|")
		// "| Guide says | Check | Coverage |" splits into five cells.
		if len(cells) != 5 || strings.TrimSpace(cells[2]) == "Check" {
			continue
		}
		for _, id := range gosecIDText.FindAllString(cells[2], -1) {
			rules[id] = true
		}
		for _, m := range backticked.FindAllStringSubmatch(cells[2], -1) {
			if !strings.Contains(m[1], " ") {
				linters[m[1]] = true
			}
		}
	}
	return linters, rules
}
