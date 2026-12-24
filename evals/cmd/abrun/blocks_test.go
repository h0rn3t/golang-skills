package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func bashRequest(id, command, description string) string {
	in, _ := json.Marshal(map[string]string{"command": command, "description": description}) // strings always encode
	return `{"type":"assistant","message":{"id":"m-` + id + `","content":[{"type":"tool_use","id":"` + id + `","name":"Bash","input":` + string(in) + `}]}}`
}

func blockedResult(id, tool, gate string) string {
	return toolResult(id, `"is_error":true,"content":"PreToolUse:`+tool+` hook error: [bash x.sh]: golang-skills `+gate+` gate: load or verify first"`)
}

func hookBlock(gate string) string {
	return `{"type":"system","subtype":"hook_response","hook_event":"PreToolUse","stderr":"golang-skills ` + gate + ` gate: x","exit_code":2,"uuid":"h1"}`
}

const okResult = `"content":"ok"`

func TestClaudeBlocks(t *testing.T) {
	vet := "go vet ./..."
	for _, tt := range []struct {
		name  string
		lines []string
		want  *blockStats
	}{
		{"no trace", nil, nil},
		{"text only", []string{`{"type":"assistant","message":{"content":[{"type":"text","text":"hi"}]}}`}, nil},
		{"clean session", []string{`{"type":"system","subtype":"status","message":"compacting"}`, bashRequest("a", vet, ""), toolResult("a", okResult)}, &blockStats{Evidence: "observed"}},
		{
			"blocked and repeated",
			[]string{
				hookBlock("verification"), bashRequest("a", vet, "first"), blockedResult("a", "Bash", "verification"),
				bashRequest("b", "bash go-check-receipt.sh --gate r p", ""), toolResult("b", okResult),
				bashRequest("c", vet, "again"), toolResult("c", okResult),
				bashRequest("d", vet, "third"), toolResult("d", okResult), // a normal rerun, not a second retry
			},
			&blockStats{Evidence: "observed", Verification: 1, Retried: 1, CauseUnknown: 1},
		},
		{
			"changed action is no retry",
			[]string{
				bashRequest("a", vet, ""), blockedResult("a", "Bash", "verification"), bashRequest("b", "go vet .", ""), toolResult("b", okResult),
				editRequest("e", "Edit", "/x/a.go"), blockedResult("e", "Edit", "routing"), editRequest("f", "Edit", "/x/b.go"), toolResult("f", okResult),
			},
			&blockStats{Evidence: "observed", Routing: 1, Verification: 1, CauseUnknown: 2},
		},
		{
			"same path through another tool is no retry",
			[]string{editRequest("e", "Edit", "/x/a.go"), blockedResult("e", "Edit", "routing"), editRequest("f", "Write", "/x/a.go"), toolResult("f", okResult)},
			&blockStats{Evidence: "observed", Routing: 1, CauseUnknown: 1},
		},
		{
			"repeated emission counts once",
			[]string{
				bashRequest("a", vet, ""), bashRequest("a", vet, ""), hookBlock("verification"), hookBlock("verification"),
				blockedResult("a", "Bash", "verification"), blockedResult("a", "Bash", "verification"),
			},
			&blockStats{Evidence: "observed", Verification: 1, CauseUnknown: 1},
		},
		{
			"failed command that prints the marker",
			[]string{bashRequest("a", "grep -r gate .", ""), toolResult("a", `"is_error":true,"content":"Exit code 1\ngolang-skills routing gate: text"`)},
			&blockStats{Evidence: "observed"},
		},
		{
			"block without a call",
			[]string{hookBlock("routing"), bashRequest("a", "ls", ""), toolResult("a", okResult)},
			&blockStats{Evidence: "partial", Unlinked: 1},
		},
		{
			"cut trace",
			[]string{bashRequest("a", vet, ""), blockedResult("a", "Bash", "verification"), bashRequest("b", vet, ""), `{"type":"us`},
			&blockStats{Evidence: "partial", Verification: 1, Retried: 1, CauseUnknown: 1},
		},
	} {
		got := claudeRouting([]byte(strings.Join(tt.lines, "\n"))).Confirmed.Blocks
		if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
			t.Errorf("%s: blocks = %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

// Старий звіт не має поля: це відсутні дані, а не нуль блокувань.
func TestBlocksInOldAndNewReports(t *testing.T) {
	var old report
	if err := json.Unmarshal([]byte(`{"results":[{"arm":"baseline","routing":{"gate_blocks":3,"confirmed":{"version":1,"attributed_gate_blocks":3}}}]}`), &old); err != nil {
		t.Fatal(err)
	}
	if got := blocksLine(old, "baseline"); got != "gate blocks: unmeasured in 1 session(s)" {
		t.Errorf("blocksLine(old report) = %q, want unmeasured", got)
	}
	session := func(s *blockStats) result {
		return result{Arm: "baseline", Routing: &routingStats{Confirmed: &routingEvidence{Blocks: s}}}
	}
	data, err := json.Marshal(session(&blockStats{Evidence: "observed"}))
	if err != nil || !strings.Contains(string(data), `"blocks":{"evidence":"observed","routing":0,"verification":0,"retried":0,"unlinked":0,"cause_unknown":0}`) {
		t.Errorf("measured zero = %s, %v, want explicit zeroes", data, err)
	}
	rep := report{Results: []result{
		session(&blockStats{Evidence: "observed"}),
		session(&blockStats{Evidence: "observed", Verification: 1, Retried: 1, CauseUnknown: 1}),
		session(&blockStats{Evidence: "partial", Routing: 4, Unlinked: 2}),
		session(nil),
	}}
	want := "gate blocks: 0.50/session over 2 session(s): routing 0, verification 1, repeated calls 1, cause unknown 1; partial traces 1: at least routing 4, verification 0, unlinked 2; unmeasured 1"
	if got := blocksLine(rep, "baseline"); got != want {
		t.Errorf("blocksLine() = %q\nwant %q", got, want)
	}
}

func TestAddBlocks(t *testing.T) {
	one := &blockStats{Evidence: "observed", Verification: 1, Retried: 1, CauseUnknown: 1}
	if got := addBlocks(nil, nil); got != nil {
		t.Errorf("addBlocks(nil, nil) = %+v, want nil", got)
	}
	if got := addBlocks(one, one); *got != (blockStats{Evidence: "observed", Verification: 2, Retried: 2, CauseUnknown: 2}) {
		t.Errorf("addBlocks(one, one) = %+v, want doubled counts", got)
	}
	if got := addBlocks(one, nil); got.Evidence != "partial" || got.Verification != 1 {
		t.Errorf("addBlocks(one, nil) = %+v, want a partial lower bound", got)
	}
}
