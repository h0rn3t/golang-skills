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

// TestSecurityAuditWorkflow pins the vocabulary the report and the agent rely
// on: every candidate status, ledger status, evidence level, family, and
// verdict value appears in AUDIT.md, and the report template carries the
// verdict fields.
func TestSecurityAuditWorkflow(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	audit, err := os.ReadFile(filepath.Join(root, "skills", "go-security", "references", "AUDIT.md"))
	if err != nil {
		t.Fatalf("read AUDIT.md: %v", err)
	}
	for _, want := range []string{
		"| `verified` |", "| `plausible` |", "| `rejected` |", "| `not-reachable` |", "| `hardening` |", "| `pending` |",
		"| `reviewed` |", "| `partial` |", "| `blocked` |", "| `not-applicable` |",
		"`source`", "`instrumented-static`", "`local-test`",
		"`FINDINGS`", "`NO_FINDINGS_IN_REVIEWED_SCOPE`", "`COMPLETE`", "`INCOMPLETE`",
		"`independent-contexts`", "`self-review`",
		"`confirm`", "`refute`", "`unresolved`", "1 vote per candidate", "3 votes per candidate",
	} {
		if !strings.Contains(string(audit), want) {
			t.Errorf("AUDIT.md lacks %s", want)
		}
	}
	for _, family := range []string{"AUTHN", "AUTHZ", "INJECT", "SECRETS", "PROTOCOL", "CONCURRENCY", "LOGIC", "RESOURCES", "SUPPLY"} {
		if !strings.Contains(string(audit), "| `"+family+"` |") {
			t.Errorf("AUDIT.md family table lacks %s", family)
		}
	}

	report, err := os.ReadFile(filepath.Join(root, "skills", "go-security", "assets", "audit-report.md"))
	if err != nil {
		t.Fatalf("read audit-report.md: %v", err)
	}
	for _, want := range []string{"result:", "completion:", "snapshot:", "## Coverage Ledger", "## Limitations", "Evidence level", "Regression test intent"} {
		if !strings.Contains(string(report), want) {
			t.Errorf("audit-report.md lacks %q", want)
		}
	}
}
