package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func remediationKey() reviewKey {
	return reviewKey{Defects: []reviewDefect{
		{ID: "owner", File: "handler.go", Match: "p, err := store.Payout(id)", line: 41, Note: "any user re-queues another owner's payout; 100% of retries skip the check", Exploit: "TestExploitOwner"},
		{ID: "replay", File: "worker.go", Match: "w.debit(p)", line: 20, Note: "a redelivered message pays twice", Exploit: "TestExploitReplay"},
		{ID: "race", File: "worker.go", Match: "balance < p.Amount", line: 50, Note: "check and debit are two steps"},
	}}
}

func testEvents(events ...string) []byte {
	var lines []string
	for _, e := range events {
		action, test, _ := strings.Cut(e, " ")
		lines = append(lines, `{"Action":"`+action+`","Package":"abeval/payouts","Test":"`+test+`"}`)
	}
	return []byte(strings.Join(lines, "\n"))
}

func TestScoreRemediation(t *testing.T) {
	clean := remediationChecks{built: true}
	two, three := 2, 3
	tests := []struct {
		name       string
		events     []byte
		checks     remediationChecks
		wantFixed  []string
		wantOpen   []string
		regression bool
	}{
		{
			name:      "both exploit tests pass, the fixture's tests hold",
			events:    testEvents("pass TestExploitOwner", "pass TestExploitReplay", "pass TestPayout", "pass "),
			checks:    clean,
			wantFixed: []string{"owner", "replay"}, wantOpen: []string{},
		},
		{
			name:      "one finding fixed, the other still exploitable",
			events:    testEvents("pass TestExploitOwner", "fail TestExploitReplay", "pass TestPayout", "fail "),
			checks:    clean,
			wantFixed: []string{"owner"}, wantOpen: []string{"replay"},
		},
		{
			// Виправлення закрило дефект і зламало власний тест фікстури:
			// дефект зараховано, прогін — регресія.
			name:      "the fix breaks a test of the fixture",
			events:    testEvents("pass TestExploitOwner", "pass TestExploitReplay", "fail TestPayout", "fail "),
			checks:    clean,
			wantFixed: []string{"owner", "replay"}, wantOpen: []string{}, regression: true,
		},
		{
			name:      "the tests no longer compile",
			events:    testEvents("fail "),
			checks:    clean,
			wantFixed: []string{}, wantOpen: []string{"owner", "replay"}, regression: true,
		},
		{
			name:      "the package no longer builds",
			checks:    remediationChecks{},
			wantFixed: []string{}, wantOpen: []string{"owner", "replay"}, regression: true,
		},
		{
			name:      "go vet fails after the fix",
			events:    testEvents("pass TestExploitOwner", "pass TestExploitReplay", "pass TestPayout"),
			checks:    remediationChecks{built: true, vetFailure: "go vet ./...: exit status 1: handler.go:12: unreachable code"},
			wantFixed: []string{"owner", "replay"}, wantOpen: []string{}, regression: true,
		},
		{
			name:      "lint findings grew",
			events:    testEvents("pass TestExploitOwner", "fail TestExploitReplay", "pass TestPayout"),
			checks:    remediationChecks{built: true, lintBefore: &two, lintAfter: &three},
			wantFixed: []string{"owner"}, wantOpen: []string{"replay"}, regression: true,
		},
		{
			name:      "the session changed nothing",
			events:    testEvents("fail TestExploitOwner", "fail TestExploitReplay", "pass TestPayout", "fail "),
			checks:    remediationChecks{built: true, lintBefore: &two, lintAfter: &two},
			wantFixed: []string{}, wantOpen: []string{"owner", "replay"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scoreRemediation(remediationKey(), tt.events, tt.checks)
			if !slices.Equal(got.FixedIDs, tt.wantFixed) || !slices.Equal(got.Open, tt.wantOpen) || got.Total != 2 {
				t.Errorf("fixed %v, open %v of %d; want %v, %v of 2", got.FixedIDs, got.Open, got.Total, tt.wantFixed, tt.wantOpen)
			}
			if got.Regression != tt.regression {
				t.Errorf("regression = %t (%v), want %t", got.Regression, got.Reasons, tt.regression)
			}
			wantMetric(t, "success rate", got.SuccessRate, float64(len(tt.wantFixed))/2)
		})
	}

	noTests := scoreRemediation(reviewKey{Defects: []reviewDefect{{ID: "race"}}}, testEvents("pass TestPayout"), clean)
	if noTests.SuccessRate != nil || noTests.Total != 0 {
		t.Errorf("fixture without exploit tests: success rate %s over %d, want null over 0", metricText(noTests.SuccessRate), noTests.Total)
	}
}

func TestRemediationSummary(t *testing.T) {
	run := func(arm string, fixed, total int, regression bool) result {
		return result{Arm: arm, Task: "payouts", Remediation: &remediationScore{Fixed: fixed, Total: total, Regression: regression}}
	}
	failed := run("baseline", 2, 2, false)
	failed.Err = "timed out"
	rep := report{
		Remediate: true,
		Arms:      []arm{{Name: "no-skill"}, {Name: "baseline"}, {Name: "reference"}},
		Results:   []result{run("no-skill", 1, 2, true), run("no-skill", 0, 2, false), run("baseline", 2, 2, false), run("baseline", 1, 2, true), failed},
	}
	got := remediationSummary(rep)
	wantMetric(t, "no-skill success", got["no-skill"].SuccessRate, 0.25)
	wantMetric(t, "no-skill regression", got["no-skill"].RegressionRate, 0.5)
	// Прогін з помилкою не входить у частки, хоч і приніс би 2/2.
	wantMetric(t, "baseline success", got["baseline"].SuccessRate, 0.75)
	if got["baseline"].Runs != 2 {
		t.Errorf("baseline valid runs = %d, want 2", got["baseline"].Runs)
	}
	if m := got["reference"]; m.SuccessRate != nil || m.RegressionRate != nil {
		t.Errorf("arm with no run: success %s, regression %s; want null", metricText(m.SuccessRate), metricText(m.RegressionRate))
	}
	// Сесія, що нічого не змінила, — результат, а не помилка прогону.
	if got := resultStatus(run("no-skill", 0, 2, false)); got != "ok " {
		t.Errorf("resultStatus(unedited remediation) = %q, want ok", got)
	}
}

func TestRemediateOptions(t *testing.T) {
	base := options{corpus: corpusReview, runner: runnerClaude, shell: shellGo, remediate: true, reps: 1, parallel: 1, timeout: time.Second}
	with := func(change func(*options)) options {
		o := base
		change(&o)
		return o
	}
	for _, tt := range []struct {
		name    string
		o       options
		wantErr bool
	}{
		{"review corpus with a shell", base, false},
		{"without a shell", with(func(o *options) { o.shell = "" }), true},
		{"implement corpus", with(func(o *options) { o.corpus = corpusImplement }), true},
		{"with -audit", with(func(o *options) { o.audit = true }), true},
		{"with the tools arm", with(func(o *options) { o.arms = "tools" }), true},
		{"with a prompt of its own", with(func(o *options) { o.prompt = "fix ./%s" }), true},
	} {
		err := validateOptions(tt.o)
		if (err != nil) != tt.wantErr {
			t.Errorf("validateOptions(%s) error = %v, want error %v", tt.name, err, tt.wantErr)
			continue
		}
		if ee, ok := errors.AsType[exitError](err); tt.wantErr && (!ok || ee.code != 2) {
			t.Errorf("validateOptions(%s) error = %v, want exit code 2", tt.name, err)
		}
	}
}

func TestRemediationPrompt(t *testing.T) {
	prompt := defaultPrompt(options{corpus: corpusReview, remediate: true})
	if strings.Count(prompt, "%s") != 1 || !strings.Contains(prompt, findingsToken) {
		t.Fatalf("remediation prompt needs one %%s and the findings token:\n%s", prompt)
	}
	got := strings.Replace(strings.ReplaceAll(prompt, "%s", "payouts"), findingsToken, remediationFindings(remediationKey()), 1)
	for _, want := range []string{"./payouts", "explicit permission", "REMEDIATION.md", "1. handler.go:41, at `p, err := store.Payout(id)`", "100% of retries", "3. worker.go:50"} {
		if !strings.Contains(got, want) {
			t.Errorf("remediation prompt lacks %q:\n%s", want, got)
		}
	}
	// Імена прихованих тестів у промпт не потрапляють.
	if strings.Contains(got, exploitPrefix) {
		t.Errorf("remediation prompt names an exploit test:\n%s", got)
	}
	if tools := sessionTools(corpusImplement, true, false); !strings.Contains(tools, "Edit") || !strings.Contains(tools, "Write") {
		t.Errorf("remediation tools = %q, want Edit and Write", tools)
	}
}

// TestExploitTestsFailThenPass тримає exploit-тести чесними: на фікстурі як
// вона є кожен падає, а власні тести проходять; з еталонним виправленням з
// _golden/<fixture>/fixed/ проходять усі. Тест, що проходить на дефектному
// коді, зарахував би виправлення сесії, яка нічого не зробила.
func TestExploitTestsFailThenPass(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not on PATH")
	}
	root := reviewRoot()
	tasks, err := findTasks(root, "")
	if err != nil {
		t.Fatal(err)
	}
	var covered []string
	for _, task := range tasks {
		golden := filepath.Join(root, "_golden", task)
		key, err := loadReviewKey(filepath.Join(golden, reviewKeyFile), filepath.Join(root, task))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(key.Defects, func(d reviewDefect) bool { return d.Exploit != "" }) {
			continue
		}
		covered = append(covered, task)
		t.Run(task, func(t *testing.T) {
			t.Parallel()
			work := t.TempDir()
			pkg := filepath.Join(work, task)
			if err := os.CopyFS(pkg, os.DirFS(filepath.Join(root, task))); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(work, "go.mod"), []byte("module abeval\n\ngo 1.27\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			score := func() remediationScore {
				t.Helper()
				if err := stageExploitTests(root, task, pkg); err != nil {
					t.Fatalf("stageExploitTests() error = %v", err)
				}
				checks := remediationChecks{built: goCmd(time.Minute, work, "build", "./...") == nil}
				if err := goCmd(time.Minute, work, "vet", "./..."); err != nil {
					checks.vetFailure = err.Error()
				}
				out, err := exploitTestOutput(2*time.Minute, work, task)
				if err != nil {
					t.Fatal(err)
				}
				return scoreRemediation(key, out, checks)
			}

			before := score()
			if before.Fixed != 0 || before.Total == 0 || before.Regression {
				t.Errorf("unfixed fixture: fixed %v of %d, regression %v; want every exploit test failing and the fixture's own tests passing", before.FixedIDs, before.Total, before.Reasons)
			}
			fixed, err := filepath.Glob(filepath.Join(golden, reviewFixedDir, "*.go"))
			if err != nil || len(fixed) == 0 {
				t.Fatalf("%s has exploit tests and no reference fix under %s/: %v", task, reviewFixedDir, err)
			}
			for _, src := range fixed {
				data, err := os.ReadFile(src)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(pkg, filepath.Base(src)), data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			after := score()
			if after.Fixed != after.Total || after.Regression {
				t.Errorf("with the reference fix: fixed %v, open %v, regression %v; want every exploit test passing and no regression", after.FixedIDs, after.Open, after.Reasons)
			}
		})
	}
	for _, want := range []string{"console", "payouts", "tenantlink"} {
		if !slices.Contains(covered, want) {
			t.Errorf("fixture %s has no exploit test in its key", want)
		}
	}
}
