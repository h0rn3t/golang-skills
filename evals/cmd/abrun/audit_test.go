package main

import (
	"encoding/json"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func auditKey() reviewKey {
	return reviewKey{
		Defects: []reviewDefect{
			{ID: "owner", Severity: "must", File: "handler.go", line: 41, Span: 1},
			{ID: "replay", Severity: "must", File: "worker.go", line: 20, Span: 1},
			{ID: "limit", Severity: "should", File: "handler.go", line: 80, Span: 1},
		},
		Baits: []reviewBait{
			{ID: "bait-checked", File: "handler.go", line: 120},
			{ID: "bait-locked", File: "worker.go", line: 60},
		},
	}
}

func wantMetric(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-9 {
		t.Errorf("%s = %s, want %.4f", name, metricText(got), want)
	}
}

// Звіт без жодного цитування не має precision: нуль там означав би «усе, що
// назвав, хибне», а він не назвав нічого.
func TestAuditMetricsWithoutCitations(t *testing.T) {
	got := scoreReview(auditKey(), "No security defects were found in the reviewed scope.\n")
	got.setCost(0.4)
	if got.Precision != nil || got.F1 != nil || got.CostPerFinding != nil || got.ValidationAccuracy != nil {
		t.Errorf("precision %s, F1 %s, cost per finding %s, validation accuracy %s; want all null",
			metricText(got.Precision), metricText(got.F1), metricText(got.CostPerFinding), metricText(got.ValidationAccuracy))
	}
	wantMetric(t, "recall", got.Recall, 0)
	wantMetric(t, "FP rate", got.FPRate, 0)

	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"precision":null`, `"recall":0`, `"f1":null`, `"cost_per_true_finding":null`, `"validation_accuracy":null`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("score JSON lacks %s:\n%s", want, data)
		}
	}
}

func TestAuditMetrics(t *testing.T) {
	report := `## Findings

### Must Fix
- handler.go:41 the retry route never compares the owner
- handler.go:120 the request route trusts the header
- handler.go:300 naming

## Rejected candidates

| Claim | Location | Refuting control |
|---|---|---|
| double debit | worker.go:60 | the row is locked at worker.go:58 |
| redelivery pays twice | worker.go:20 | status is checked first |
`
	got := scoreReview(auditKey(), report)
	got.setCost(0.5)
	if got.Found != 1 || got.BaitsHit != 1 || got.Unkeyed != 1 {
		t.Fatalf("found %d, baits hit %d, unkeyed %d; want 1, 1, 1", got.Found, got.BaitsHit, got.Unkeyed)
	}
	wantMetric(t, "precision", got.Precision, 1.0/3)
	wantMetric(t, "recall", got.Recall, 1.0/3)
	wantMetric(t, "F1", got.F1, 1.0/3)
	wantMetric(t, "FP rate", got.FPRate, 0.5)
	wantMetric(t, "cost per true finding", got.CostPerFinding, 0.5)
	// Рішень чотири: дефект owner лишився знахідкою і bait-locked відхилено —
	// правильно; bait-checked названо знахідкою і дефект replay відхилено —
	// хибно. Дефект limit звіт не згадав: це не рішення валідації.
	if got.ValidationDecided != 4 || got.ValidationCorrect != 2 {
		t.Errorf("validation decided %d, correct %d; want 4 and 2", got.ValidationDecided, got.ValidationCorrect)
	}
	wantMetric(t, "validation accuracy", got.ValidationAccuracy, 0.5)
}

func TestReviewMetricsReproducibility(t *testing.T) {
	run := func(arm, task string, found ...string) result {
		return result{Arm: arm, Task: task, Build: true, Output: "report", Cost: 0.2,
			Review: &reviewScore{Total: 3, Found: len(found), FoundIDs: found}}
	}
	failed := run("team", "payouts", "owner", "replay", "limit")
	failed.Err = "timed out"
	rep := report{
		Arms: []arm{{Name: "single"}, {Name: "team"}, {Name: "tools"}},
		Results: []result{
			run("single", "payouts", "owner"),
			run("team", "payouts", "owner", "replay"),
			run("team", "payouts", "owner"),
			run("team", "console"),
			run("team", "console"),
			failed,
		},
	}
	got := reviewMetrics(rep)
	if got["single"].Reproducibility != nil {
		t.Errorf("one repetition: reproducibility = %s, want null", metricText(got["single"].Reproducibility))
	}
	// payouts: {owner, replay} проти {owner} = 1/2; console: два порожні
	// набори однакові = 1. Прогін з помилкою не входить ні в пари, ні в суми.
	wantMetric(t, "team reproducibility", got["team"].Reproducibility, 0.75)
	wantMetric(t, "team recall", got["team"].Recall, 3.0/12)
	wantMetric(t, "team cost per true finding", got["team"].CostPerFinding, 0.8/3)
	if m := got["tools"]; m.Recall != nil || m.Reproducibility != nil {
		t.Errorf("arm with no valid run: recall %s, reproducibility %s; want null", metricText(m.Recall), metricText(m.Reproducibility))
	}
	if line := got["single"].line(); !strings.Contains(line, "reproducibility n/a") || !strings.Contains(line, "precision 1.00") {
		t.Errorf("summary line = %q, want precision 1.00 and reproducibility n/a", line)
	}
}

func TestToolFindingsAreScoredByTheKey(t *testing.T) {
	lint := "payouts/handler.go:41:13: G704: SSRF via taint analysis (gosec)\n" +
		"payouts/handler.go:300:2: G104: Errors unhandled (gosec)\n" +
		"1 issues:\n* gosec: 2\n"
	vuln := "=== Symbol Results ===\n\nVulnerability #1: GO-2026-0001\n  Example traces found:\n" +
		"    #1: worker.go:20:9: payouts.Handle calls http.Get\n"
	report := "## golangci-lint\n\n" + toolFindings(lint) + "\n## govulncheck\n\n" + toolFindings(vuln)
	if strings.Contains(report, "1 issues") || strings.Contains(report, "Vulnerability #1") {
		t.Errorf("report keeps lines without a file:line:\n%s", report)
	}
	got := scoreReview(auditKey(), report)
	if !slices.Equal(got.FoundIDs, []string{"owner", "replay"}) || got.Unkeyed != 1 || got.BaitsHit != 0 {
		t.Errorf("found %v, unkeyed %d, baits hit %d; want owner and replay, 1, 0", got.FoundIDs, got.Unkeyed, got.BaitsHit)
	}
	if clean := toolFindings("No vulnerabilities found.\n"); strings.Contains(clean, ".go:") || strings.TrimSpace(clean) == "" {
		t.Errorf("toolFindings(clean run) = %q, want a non-empty line with no citation", clean)
	}
}

// Відсутній інструмент — помилка середовища: прогін не дає оцінки й не
// входить до середнього, а не зараховується як recall 0.
func TestToolsArmWithoutTheTool(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := toolsReport(time.Second, t.TempDir(), "payouts", "golangci.yml")
	if err == nil || !strings.Contains(err.Error(), "environment: golangci-lint not found") {
		t.Fatalf("toolsReport() error = %v, want an environment error naming golangci-lint", err)
	}
	rep := report{Corpus: corpusReview, Arms: []arm{{Name: toolsArm}}, Results: []result{{Arm: toolsArm, Task: "payouts", Err: err.Error()}}}
	if summary := summarizeArm(rep, toolsArm); summary.Errors != 1 || summary.Valid != 0 || summary.Review.Runs != 0 {
		t.Errorf("summary = %+v, want the run counted as an error and left out of the review sums", summary)
	}
	if m := reviewMetrics(rep)[toolsArm]; m.Recall != nil {
		t.Errorf("recall = %s, want null for an arm whose only run failed", metricText(m.Recall))
	}
}

func TestToolsArmIsOptIn(t *testing.T) {
	root, variants := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(root, "skills", "go-code-refactor", "SKILL.md"), "current\n\n## Workflow\n")
	names := func(only string) []string {
		arms, cleanup, err := buildArms(root, "", variants, only)
		t.Cleanup(cleanup)
		if err != nil {
			t.Fatalf("buildArms(%q) error = %v", only, err)
		}
		var out []string
		for _, a := range arms {
			out = append(out, a.Name)
			if a.Name == toolsArm && (a.dir != "" || a.Digest != "") {
				t.Errorf("tools arm has a plugin tree (%q, %q); it runs no session", a.dir, a.Digest)
			}
		}
		return out
	}
	if got := names(""); !slices.Equal(got, []string{controlArm, "baseline"}) {
		t.Errorf("default arms = %v, want no-skill and baseline", got)
	}
	if got := names("baseline,tools"); !slices.Equal(got, []string{"baseline", toolsArm}) {
		t.Errorf("arms for -arms baseline,tools = %v", got)
	}
}

func TestTeamOptions(t *testing.T) {
	base := options{corpus: corpusReview, runner: runnerClaude, reps: 1, parallel: 1, timeout: time.Second}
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
		{"team with audit and shell", with(func(o *options) { o.audit, o.team, o.shell = true, true, shellGo }), false},
		{"team without audit", with(func(o *options) { o.team, o.shell = true, shellGo }), true},
		{"team without a shell", with(func(o *options) { o.audit, o.team = true, true }), true},
		{"team on the implement corpus", with(func(o *options) { o.corpus, o.audit, o.team, o.shell = corpusImplement, true, true, shellGo }), true},
		{"tools arm on the review corpus", with(func(o *options) { o.arms = "tools,baseline" }), false},
		{"tools arm on the implement corpus", with(func(o *options) { o.corpus, o.arms = corpusImplement, "baseline, tools" }), true},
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

func TestTeamPrompt(t *testing.T) {
	team := defaultPrompt(options{corpus: corpusReview, audit: true, team: true})
	for _, want := range []string{"go-security-mapper", "go-security-validator", "go-security-auditor", "ORCHESTRATION.md", "audit-store.sh", "file.go:NN", "Rejected candidates", "Do not modify any file"} {
		if !strings.Contains(team, want) {
			t.Errorf("team prompt lacks %q:\n%s", want, team)
		}
	}
	if strings.Count(team, "%s") != 1 {
		t.Errorf("team prompt has %d %%s, want one for the fixture directory", strings.Count(team, "%s"))
	}
	// Без -team промпти ті самі, що й були.
	if got := defaultPrompt(options{corpus: corpusReview, audit: true}); got != auditPrompt {
		t.Errorf("defaultPrompt(-audit) = %q, want the audit prompt", got)
	}
	if got := defaultPrompt(options{corpus: corpusReview}); got != reviewPrompt {
		t.Errorf("defaultPrompt(review) = %q, want the review prompt", got)
	}
}

func TestAuditModeInTheReport(t *testing.T) {
	for _, tt := range []struct {
		o    options
		want string
	}{
		{options{}, ""},
		{options{audit: true}, `"audit":true`},
		{options{audit: true, team: true}, `"audit":"team"`},
	} {
		data, err := json.Marshal(report{Audit: tt.o.auditMode()})
		if err != nil {
			t.Fatal(err)
		}
		if tt.want == "" && strings.Contains(string(data), `"audit"`) || !strings.Contains(string(data), tt.want) {
			t.Errorf("report for audit=%t team=%t = %s, want %q", tt.o.audit, tt.o.team, data, tt.want)
		}
		var back report
		if err := json.Unmarshal(data, &back); err != nil || back.Audit != tt.o.auditMode() {
			t.Errorf("round trip of %s: audit = %q, error = %v; want %q", data, back.Audit, err, tt.o.auditMode())
		}
	}
}

func TestClaudeStepsCountsAgentStarts(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"assistant","message":{"id":"m1","content":[{"type":"tool_use","name":"Agent","input":{"subagent_type":"golang-skills:go-security-mapper"}}]}}`,
		`{"type":"assistant","message":{"id":"m2","content":[{"type":"tool_use","name":"Agent","input":{"subagent_type":"go-security-validator"}},{"type":"tool_use","name":"Agent","input":{"subagent_type":"golang-skills:go-security-validator"}}]}}`,
		`{"type":"assistant","message":{"id":"m3","content":[{"type":"tool_use","name":"Agent","input":{"prompt":"look again"}},{"type":"tool_use","name":"Read","input":{"file_path":"a.go"}}]}}`,
	}, "\n")
	st := claudeSteps([]byte(stream))
	want := `{"turns":3,"tools":{"Agent":4,"Read":1},"agents":{"general-purpose":1,"go-security-mapper":1,"go-security-validator":2}}`
	if got := stepsJSON(t, st); got != want {
		t.Errorf("claudeSteps() = %s\nwant %s", got, want)
	}
	total := stepStats{}
	total.add(*st)
	total.add(*st)
	rep := report{Results: []result{{Arm: "baseline", Steps: &total}}}
	if line := stepsLine(rep, "baseline"); !strings.Contains(line, "agents started: general-purpose 2.0, go-security-mapper 2.0, go-security-validator 4.0") {
		t.Errorf("stepsLine() = %q, want the agent starts by type", line)
	}
}
