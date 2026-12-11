package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testFinding(resource string, line int) map[string]any {
	return map[string]any{
		"module": "example.com/app", "affected_symbol": "billing.(*Handler).Get",
		"vulnerability_mechanism": "missing-object-authorization", "violated_control": "object-authorization",
		"protected_resource": resource,
		"anchor":             map[string]any{"file": "billing/handler.go", "line": line},
		"title":              "the handler reads any " + resource + " by id",
	}
}

func TestFingerprint(t *testing.T) {
	base := fingerprint("example.com/app", "billing.(*Handler).Get", "missing-object-authorization", "object-authorization", "invoice")
	if len(base) != 16 || strings.Trim(base, "0123456789abcdef") != "" {
		t.Fatalf("fingerprint() = %q, want 16 hex digits", base)
	}
	if got := fingerprint(" Example.com/App", "billing.(*Handler).Get ", "Missing-Object-Authorization", "object-authorization", "  invoice"); got != base {
		t.Errorf("fingerprint(different case and spacing) = %q, want %q", got, base)
	}
	for name, got := range map[string]string{
		"another resource":  fingerprint("example.com/app", "billing.(*Handler).Get", "missing-object-authorization", "object-authorization", "refund"),
		"another symbol":    fingerprint("example.com/app", "billing.(*Handler).List", "missing-object-authorization", "object-authorization", "invoice"),
		"another mechanism": fingerprint("example.com/app", "billing.(*Handler).Get", "tenant-from-client", "object-authorization", "invoice"),
		// Поля з'єднано роздільником, тож межа між ними є частиною відбитка.
		"a shifted field boundary": fingerprint("example.com/app", "billing.(*Handler).Get", "missing-object", "authorization object-authorization", "invoice"),
	} {
		if got == base {
			t.Errorf("fingerprint(%s) = %q, the same as the base finding", name, got)
		}
	}
}

// Номер рядка і формулювання не входять у відбиток: код над уразливою
// функцією зсунувся, а finding лишився тим самим.
func TestFindingFingerprintIgnoresLinesAndWording(t *testing.T) {
	before, after := testFinding("invoice", 41), testFinding("invoice", 61)
	after["title"] = "Get returns another customer's invoice"
	other := testFinding("refund", 41)
	for _, rec := range []map[string]any{before, after, other} {
		if errs := semanticErrors("finding", rec); len(errs) != 0 {
			t.Fatalf("semanticErrors(finding) = %v, want none", errs)
		}
	}
	if before["fingerprint"] != after["fingerprint"] {
		t.Errorf("fingerprint changed with the line and the title: %v, then %v", before["fingerprint"], after["fingerprint"])
	}
	if before["fingerprint"] == other["fingerprint"] {
		t.Errorf("two resources share the fingerprint %v", other["fingerprint"])
	}

	claimed := testFinding("invoice", 41)
	claimed["fingerprint"] = "0000000000000000"
	if errs := semanticErrors("finding", claimed); len(errs) != 1 || errs[0].Field != "/fingerprint" {
		t.Errorf("semanticErrors(finding with a wrong fingerprint) = %v, want one error on /fingerprint", errs)
	}
}

func TestClassify(t *testing.T) {
	entry := func(fp, state string) baselineEntry {
		return baselineEntry{Fingerprint: fp, State: state, Module: "example.com/app", Symbol: "pkg.F" + fp, Family: "AUTHZ"}
	}
	accepted := entry("dddd", "ACCEPTED_RISK")
	accepted.Reason, accepted.Date = "internal tool, one tenant", "2026-11-02"
	renamed := entry("ffff", "")
	renamed.Symbol = "pkg.Feeee" // той самий символ, що в записі eeee, інший відбиток

	tests := []struct {
		name      string
		findings  []baselineEntry
		prior     []baselineEntry
		rechecked bool
		want      []string // fingerprint=state у порядку виводу
	}{
		{name: "first audit", findings: []baselineEntry{entry("aaaa", "")}, want: []string{"aaaa=NEW"}},
		{name: "still there", findings: []baselineEntry{entry("aaaa", "")}, prior: []baselineEntry{entry("aaaa", "NEW")}, want: []string{"aaaa=EXISTING"}},
		{name: "gone and its place reviewed", prior: []baselineEntry{entry("aaaa", "EXISTING")}, rechecked: true, want: []string{"aaaa=FIXED"}},
		{name: "gone and its row still pending", prior: []baselineEntry{entry("aaaa", "EXISTING")}, want: []string{"aaaa=NOT_RECHECKED"}},
		{name: "fixed, then confirmed again", findings: []baselineEntry{entry("aaaa", "")}, prior: []baselineEntry{entry("aaaa", "FIXED")}, want: []string{"aaaa=REGRESSED"}},
		{name: "fixed stays fixed without a recheck", prior: []baselineEntry{entry("aaaa", "FIXED")}, want: []string{"aaaa=FIXED"}},
		{name: "accepted risk confirmed again", findings: []baselineEntry{entry("dddd", "")}, prior: []baselineEntry{accepted}, want: []string{"dddd=ACCEPTED_RISK"}},
		{name: "accepted risk not rechecked", prior: []baselineEntry{accepted}, want: []string{"dddd=ACCEPTED_RISK"}},
		{name: "accepted risk gone after a review", prior: []baselineEntry{accepted}, rechecked: true, want: []string{"dddd=FIXED"}},
		{name: "same symbol, another fingerprint", findings: []baselineEntry{renamed}, prior: []baselineEntry{entry("eeee", "EXISTING")}, rechecked: true, want: []string{"ffff=NEW", "eeee=FIXED"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classify(tt.findings, tt.prior, func(baselineEntry) bool { return tt.rechecked })
			states := make([]string, 0, len(got))
			for _, e := range got {
				states = append(states, e.Fingerprint+"="+e.State)
			}
			if !slices.Equal(states, tt.want) {
				t.Errorf("classify() = %v, want %v", states, tt.want)
			}
		})
	}

	kept := classify([]baselineEntry{entry("dddd", "")}, []baselineEntry{accepted}, func(baselineEntry) bool { return true })[0]
	if kept.Reason != accepted.Reason || kept.Date != accepted.Date {
		t.Errorf("accepted risk confirmed again: reason %q, date %q; want the original %q, %q", kept.Reason, kept.Date, accepted.Reason, accepted.Date)
	}
	hinted := classify([]baselineEntry{renamed}, []baselineEntry{entry("eeee", "EXISTING")}, func(baselineEntry) bool { return false })[0]
	if hinted.State != "NEW" || hinted.SimilarTo != "eeee" {
		t.Errorf("same symbol with another fingerprint: state %q, similar_to %q; want NEW with a hint at eeee", hinted.State, hinted.SimilarTo)
	}
}

func TestComputeStatus(t *testing.T) {
	closed := []reviewRequest{{Kind: "inventory", Target: "inventory", Closed: true}}
	row := func(status string) ledgerRow {
		return ledgerRow{Module: "m", Entry: "E1", Family: "AUTHZ", Variant: status, Status: status, Remaining: "the batch route"}
	}
	tests := []struct {
		name       string
		rows       []ledgerRow
		candidates []candidate
		reviews    []reviewRequest
		want       string
		wantCodes  []string
	}{
		{name: "every row closed", rows: []ledgerRow{row("reviewed"), row("not-applicable")}, candidates: []candidate{{ID: "C1", Status: "rejected"}}, reviews: closed, want: "COMPLETE"},
		{name: "a partial row", rows: []ledgerRow{row("reviewed"), row("partial")}, reviews: closed, want: "INCOMPLETE", wantCodes: []string{"ledger-partial"}},
		{name: "pending and blocked rows", rows: []ledgerRow{row("pending"), row("blocked")}, reviews: closed, want: "INCOMPLETE", wantCodes: []string{"ledger-pending", "ledger-blocked"}},
		{name: "a candidate without a decision", rows: []ledgerRow{row("reviewed")}, candidates: []candidate{{ID: "C1"}, {ID: "C2", Status: "pending"}}, reviews: closed, want: "INCOMPLETE", wantCodes: []string{"candidate-undecided", "candidate-undecided"}},
		{name: "no coverage review", rows: []ledgerRow{row("reviewed")}, want: "INCOMPLETE", wantCodes: []string{"coverage-review-open"}},
		{name: "an open coverage review", rows: []ledgerRow{row("reviewed")}, reviews: []reviewRequest{{Kind: "inventory", Target: "inventory"}}, want: "INCOMPLETE", wantCodes: []string{"coverage-review-open"}},
		{name: "an empty ledger", reviews: closed, want: "INCOMPLETE", wantCodes: []string{"ledger-empty"}},
		// Відкритий запит judge не входить у правило COMPLETE.
		{name: "an open request of another kind", rows: []ledgerRow{row("reviewed")}, reviews: append(slices.Clone(closed), reviewRequest{Kind: "evidence", Target: "C1"}), want: "COMPLETE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := computeStatus(tt.rows, tt.candidates, tt.reviews)
			var codes []string
			for _, r := range got.Reasons {
				codes = append(codes, r.Code)
			}
			if got.Completion != tt.want || !slices.Equal(codes, tt.wantCodes) {
				t.Errorf("computeStatus() = %s %v, want %s %v", got.Completion, codes, tt.want, tt.wantCodes)
			}
		})
	}

	empty := computeStatus([]ledgerRow{row("not-applicable")}, nil, closed)
	if empty.Coverage.Ratio != nil || empty.Coverage.Denominator != 0 {
		t.Errorf("only not-applicable rows: ratio %v over %d, want null over 0", empty.Coverage.Ratio, empty.Coverage.Denominator)
	}
}

// Ключове слово поза підмножиною — помилка завантаження: інакше правило у
// схемі виглядало б чинним і ніколи не перевірялося б.
func TestSchemaRejectsUnsupportedKeywords(t *testing.T) {
	write := func(body string) string {
		path := filepath.Join(t.TempDir(), "schema.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for name, body := range map[string]string{
		"oneOf":                      `{"$defs":{"vote":{"type":"object","oneOf":[{"required":["rank"]}]}}}`,
		"nested minimum":             `{"$defs":{"row":{"type":"object","properties":{"priority":{"type":"integer","minimum":0}}}}}`,
		"additionalProperties: true": `{"$defs":{"row":{"type":"object","additionalProperties":true}}}`,
		"a $ref to nothing":          `{"$defs":{"row":{"$ref":"#/$defs/missing"}}}`,
	} {
		if _, err := loadSchema(write(body)); err == nil {
			t.Errorf("loadSchema(schema with %s) error = nil, want an error", name)
		}
	}

	sch, err := loadSchema(write(`{"$defs":{"anchor":{"type":"object","required":["file","line"],"additionalProperties":false,"properties":{"file":{"type":"string","minLength":1},"line":{"type":"integer"}}},"row":{"type":"object","required":["at"],"properties":{"at":{"$ref":"#/$defs/anchor"},"status":{"enum":["open","done"]}}}}}`))
	if err != nil {
		t.Fatalf("loadSchema(supported keywords) error = %v", err)
	}
	record, err := readInput(write(`{"at":{"file":"","line":1.5,"col":3},"status":"closed"}`))
	if err != nil {
		t.Fatal(err)
	}
	var errs []fieldError
	sch.validate(sch.defs["row"], record[0], "", &errs)
	var fields []string
	for _, e := range errs {
		fields = append(fields, e.Field)
	}
	slices.Sort(fields)
	if want := []string{"/at/col", "/at/file", "/at/line", "/status"}; !slices.Equal(fields, want) {
		t.Errorf("validate() reported %v, want %v", fields, want)
	}
}
