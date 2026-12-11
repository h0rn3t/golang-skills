package evals_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestSecurityAuditorAgent pins the auditor's contract: an explicit trigger,
// no editing tools, and the method left to go-security's AUDIT.md rather
// than restated in the agent.
func TestSecurityAuditorAgent(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	content, err := os.ReadFile(filepath.Join(root, "agents", "go-security-auditor.md"))
	if err != nil {
		t.Fatalf("read agent: %v", err)
	}
	fm, body, ok := splitFrontmatter(content)
	if !ok {
		t.Fatal("agents/go-security-auditor.md has no frontmatter")
	}
	name, desc, _ := parseFrontmatter(content)
	if name != "go-security-auditor" {
		t.Errorf("agent name = %q, want go-security-auditor", name)
	}
	for _, want := range []string{"explicitly requested", "deep", "go-code-review", "does not fix code"} {
		if !strings.Contains(desc, want) {
			t.Errorf("agent description lacks %q: %s", want, desc)
		}
	}

	var tools []string
	for line := range strings.SplitSeq(fm, "\n") {
		if after, found := strings.CutPrefix(strings.TrimSpace(line), "tools:"); found {
			for tool := range strings.SplitSeq(after, ",") {
				tools = append(tools, strings.TrimSpace(tool))
			}
		}
	}
	if len(tools) == 0 {
		t.Error("agent frontmatter has no tools line")
	}
	for _, banned := range []string{"Edit", "Write", "MultiEdit", "NotebookEdit"} {
		if slices.Contains(tools, banned) {
			t.Errorf("agent tools include %s; the auditor is read-only", banned)
		}
	}
	// A subagent cannot start another, so the requesting session coordinates.
	if slices.Contains(tools, "Agent") {
		t.Error("agent tools include Agent; workers are started by the coordinating session")
	}

	if !strings.Contains(body, "](../skills/go-security/references/AUDIT.md)") {
		t.Error("agent body does not link go-security's AUDIT.md")
	}
	// A status row in the agent would be a second owner of AUDIT.md's table.
	statusRow := regexp.MustCompile("(?m)^\\| `(verified|plausible|rejected|not-reachable|hardening|pending|reviewed|partial|blocked)` \\|")
	if m := statusRow.FindString(body); m != "" {
		t.Errorf("agent restates a status table row %q; AUDIT.md owns it", m)
	}
}

// TestSecurityAuditWorkflow фіксує словник, на який спираються звіт і агенти,
// у файлі-власнику кожного значення: ledger, сімейства й вердикт — AUDIT.md,
// голоси, статуси кандидатів і evidence levels — VALIDATION.md.
func TestSecurityAuditWorkflow(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	refs := filepath.Join(root, "skills", "go-security", "references")
	audit := readFile(t, filepath.Join(refs, "AUDIT.md"))
	for _, tc := range []struct {
		file  string
		wants []string
	}{
		{"AUDIT.md", []string{
			"| `pending` |", "| `reviewed` |", "| `partial` |", "| `blocked` |", "| `not-applicable` |",
			"`FINDINGS`", "`NO_FINDINGS_IN_REVIEWED_SCOPE`", "`COMPLETE`", "`INCOMPLETE`",
			"1 vote per candidate", "3 votes per candidate",
			"](VALIDATION.md)", "](ORCHESTRATION.md)",
		}},
		{"VALIDATION.md", []string{
			"| `verified` |", "| `plausible` |", "| `rejected` |", "| `not-reachable` |", "| `hardening` |", "| `pending` |",
			"`source`", "`instrumented-static`", "`local-test`",
			"`independent-contexts`", "`self-review`", "`multi-model`",
			"`confirm`", "`refute`", "`unresolved`",
			"| `reachability` |", "| `impact` |", "| `controls` |", "| `resolve` |", "| `inventory` |",
		}},
		{"ORCHESTRATION.md", []string{
			"## Coverage review", "## The run store", "## One context", "`focus: inventory`",
		}},
	} {
		content := readFile(t, filepath.Join(refs, tc.file))
		for _, want := range tc.wants {
			if !strings.Contains(content, want) {
				t.Errorf("%s lacks %s", tc.file, want)
			}
		}
	}
	for _, family := range []string{"AUTHN", "AUTHZ", "INJECT", "SECRETS", "PROTOCOL", "CONCURRENCY", "LOGIC", "RESOURCES", "SUPPLY"} {
		if !strings.Contains(audit, "| `"+family+"` |") {
			t.Errorf("AUDIT.md family table lacks %s", family)
		}
	}
	// Сімейства без небезпечного виклику мають власний метод discovery; рядок
	// таблиці веде до нього, інакше worker читає лише власників контролів.
	for family, method := range map[string]string{"LOGIC": "BUSINESS-LOGIC.md", "RESOURCES": "RESOURCES.md", "SUPPLY": "SUPPLY-CHAIN.md"} {
		_, row, _ := strings.Cut(audit, "| `"+family+"` |")
		row, _, _ = strings.Cut(row, "\n")
		if !strings.Contains(row, "]("+method+")") {
			t.Errorf("AUDIT.md %s row does not link its discovery method %s", family, method)
		}
	}

	// Правило COMPLETE: пропуск будь-якої з умов знову дозволив би закрити
	// аудит із недослідженим рядком чи неперевіреною інвентаризацією.
	t.Run("CompleteNeedsEveryRowClosed", func(t *testing.T) {
		t.Parallel()
		_, rest, ok := strings.Cut(audit, "- `completion`:")
		if !ok {
			t.Fatal("AUDIT.md Report has no `completion` item")
		}
		rule, _, _ := strings.Cut(rest, "\n\n")
		for _, want := range []string{"`pending`", "`blocked`", "`partial`", "has a decision", "coverage review", "`INCOMPLETE`"} {
			if !strings.Contains(rule, want) {
				t.Errorf("AUDIT.md completion rule lacks %s:\n%s", want, rule)
			}
		}
	})

	report := readFile(t, filepath.Join(root, "skills", "go-security", "assets", "audit-report.md"))
	for _, want := range []string{
		"result:", "completion:", "snapshot:", "## Coverage Ledger", "## Limitations", "Evidence level", "Regression test intent",
		"| Fingerprint |", "attack paths:", "## Attack Paths", "**Coverage review.**",
		"| Baseline state |", "baseline:", "## Compared With The Baseline", "`NOT_RECHECKED`, never `FIXED`",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("audit-report.md lacks %q", want)
		}
	}
}
