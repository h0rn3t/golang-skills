package evals_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
)

func TestComplianceReport(t *testing.T) {
	t.Parallel()
	path := filepath.Join(repoRoot(t), "skills", "go-compliance-review", "assets", "report.schema.json")
	var schema struct {
		Properties map[string]json.RawMessage
		Required   []string
		Examples   []struct {
			Rows []struct{ ID, Status, Change, Question, Reason, Previous string }
		}
	}
	if err := json.Unmarshal([]byte(readFile(t, path)), &schema); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"revision", "policy", "scope", "baseline", "rows", "model", "effort", "skill_version", "started_at", "exclusions"} {
		if schema.Properties[key] == nil || !slices.Contains(schema.Required, key) {
			t.Errorf("missing required property %q", key)
		}
	}
	if len(schema.Examples) != 1 {
		t.Fatalf("got %d release examples, want 1", len(schema.Examples))
	}
	want := map[string][3]string{
		"CI":    {"met", "unknown", "stale"},
		"DOC":   {"met", "unmet", "regressed"},
		"TRN":   {"met", "not-reviewed", "not-reviewed"},
		"BUILD": {"unmet", "met", "resolved"},
		"NEW":   {"absent", "met", "new"},
		"SIGN":  {"met", "met", "unchanged"},
		"APP":   {"unknown", "met", "changed"},
		"RET":   {"incomparable", "unknown", "uncompared"},
	}
	for _, row := range schema.Examples[0].Rows {
		got := [3]string{row.Previous, row.Status, row.Change}
		if w, ok := want[row.ID]; !ok || w != got {
			t.Errorf("row %q = %v, want %v once", row.ID, got, w)
		}
		delete(want, row.ID)
		if row.Status == "unknown" && row.Question == "" {
			t.Errorf("%s missing owner question", row.ID)
		}
		if row.Status != "met" && row.Reason == "" {
			t.Errorf("%s missing reason", row.ID)
		}
	}
	if len(want) > 0 {
		t.Errorf("missing rows %v", want)
	}
}
