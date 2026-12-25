package main

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func bashRequest(id, command, description string) string {
	in, _ := json.Marshal(map[string]string{"command": command, "description": description}) // strings always encode
	return `{"type":"assistant","message":{"id":"m-` + id + `","content":[{"type":"tool_use","id":"` + id + `","name":"Bash","input":` + string(in) + `}]}}`
}

// Очищені тексти справжніх повідомлень: шляхи замінено.
var gateTexts = map[string]string{
	"routing":      "golang-skills routing gate: this session loaded go-code but not: `golang-skills:go-style-core`, `golang-skills:go-testing`.\nThis edit was not applied",
	"verification": "golang-skills verification gate: before repeating checks for the last Go edit, run this verifier once, alone in its own Bash call:\nbash /p/hooks/go-check-receipt.sh --gate /r /d",
}

func jsonText(s string) string {
	b, _ := json.Marshal(s) // strings always encode
	return string(b)
}

func blockedResult(id, tool, gate string) string {
	return toolResult(id, `"is_error":true,"content":`+jsonText("PreToolUse:"+tool+` hook error: [[ -f "/p/x.sh" ] || exit 0; exec bash "/p/x.sh"]: `+gateTexts[gate]))
}

// hookEvent є подією PreToolUse з кодом 2; fields додає uuid чи tool_use_id.
func hookEvent(text, fields string) string {
	return `{"type":"system","subtype":"hook_response","hook_event":"PreToolUse","exit_code":2,"stderr":` + jsonText(text) + fields + `}`
}

func hookBlockLine(gate string) string { return hookEvent(gateTexts[gate], `,"uuid":"h1"`) }

func event(kind string, linked bool) blockEvent {
	if kind == "routing" {
		return blockEvent{Kind: kind, Cause: causeMissingSkill, Skills: []string{"go-style-core", "go-testing"}, Linked: linked}
	}
	return blockEvent{Kind: kind, Cause: causeVerifierFirst, Linked: linked}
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
				hookBlockLine("verification"), bashRequest("a", vet, "first"), blockedResult("a", "Bash", "verification"),
				bashRequest("b", "bash go-check-receipt.sh --gate r p", ""), toolResult("b", okResult),
				bashRequest("c", vet, "again"), toolResult("c", okResult),
				bashRequest("d", vet, "third"), toolResult("d", okResult), // a normal rerun, not a second retry
			},
			&blockStats{Evidence: "observed", Verification: 1, Retried: 1, Events: []blockEvent{event("verification", true)}},
		},
		{
			"changed action is no retry",
			[]string{
				bashRequest("a", vet, ""), blockedResult("a", "Bash", "verification"), bashRequest("b", "go vet .", ""), toolResult("b", okResult),
				editRequest("e", "Edit", "/x/a.go"), blockedResult("e", "Edit", "routing"), editRequest("f", "Edit", "/x/b.go"), toolResult("f", okResult),
			},
			&blockStats{Evidence: "observed", Routing: 1, Verification: 1, Events: []blockEvent{event("verification", true), event("routing", true)}},
		},
		{
			"same path through another tool is no retry",
			[]string{editRequest("e", "Edit", "/x/a.go"), blockedResult("e", "Edit", "routing"), editRequest("f", "Write", "/x/a.go"), toolResult("f", okResult)},
			&blockStats{Evidence: "observed", Routing: 1, Events: []blockEvent{event("routing", true)}},
		},
		{
			"repeated emission counts once",
			[]string{
				bashRequest("a", vet, ""), bashRequest("a", vet, ""), hookBlockLine("verification"), hookBlockLine("verification"),
				blockedResult("a", "Bash", "verification"), blockedResult("a", "Bash", "verification"),
			},
			&blockStats{Evidence: "observed", Verification: 1, Events: []blockEvent{event("verification", true)}},
		},
		{
			"failed command that prints the marker",
			[]string{bashRequest("a", "grep -r gate .", ""), toolResult("a", `"is_error":true,"content":"Exit code 1\ngolang-skills routing gate: text"`)},
			&blockStats{Evidence: "observed"},
		},
		{
			"block without a call",
			[]string{hookBlockLine("routing"), bashRequest("a", "ls", ""), toolResult("a", okResult)},
			&blockStats{Evidence: "partial", Unlinked: 1, Events: []blockEvent{event("routing", false)}},
		},
		{
			"cut trace",
			[]string{bashRequest("a", vet, ""), blockedResult("a", "Bash", "verification"), bashRequest("b", vet, ""), `{"type":"us`},
			&blockStats{Evidence: "partial", Verification: 1, Retried: 1, Events: []blockEvent{event("verification", true)}},
		},
		{
			"hook event with the call ID",
			[]string{hookEvent(gateTexts["verification"], `,"uuid":"h1","tool_use_id":"a"`), bashRequest("a", vet, ""), blockedResult("a", "Bash", "verification")},
			&blockStats{Evidence: "observed", Verification: 1, Events: []blockEvent{event("verification", true)}},
		},
		{
			"two blocked attempts of one action",
			[]string{
				hookEvent(gateTexts["verification"], `,"uuid":"h1"`), bashRequest("a", vet, ""), blockedResult("a", "Bash", "verification"),
				hookEvent(gateTexts["verification"], `,"uuid":"h2"`), bashRequest("b", vet, ""), blockedResult("b", "Bash", "verification"),
			},
			&blockStats{Evidence: "observed", Verification: 2, Retried: 1, Events: []blockEvent{event("verification", true), event("verification", true)}},
		},
		{
			"result without a call ID beside its hook event",
			[]string{hookBlockLine("routing"), bashRequest("a", "ls", ""), toolResult("a", okResult), blockedResult("", "Edit", "routing")},
			&blockStats{Evidence: "partial", Unlinked: 1, Events: []blockEvent{event("routing", false)}},
		},
		{
			"one gate confirmed, the other unlinked",
			[]string{hookBlockLine("routing"), bashRequest("a", vet, ""), blockedResult("a", "Bash", "verification")},
			&blockStats{Evidence: "partial", Verification: 1, Unlinked: 1, Events: []blockEvent{event("verification", true), event("routing", false)}},
		},
		{
			"exit code alone",
			[]string{hookEvent("", `,"uuid":"h1"`), bashRequest("a", "ls", ""), toolResult("a", okResult)},
			&blockStats{Evidence: "partial", Unlinked: 1, Events: []blockEvent{{Kind: causeUnknown, Cause: causeUnknown}}},
		},
		{
			"another plugin quotes the marker",
			[]string{
				hookEvent("held back: grep '"+gateTexts["routing"]+"'", `,"uuid":"h1"`), bashRequest("a", "ls", ""),
				toolResult("a", `"is_error":true,"content":`+jsonText("PreToolUse:Bash hook error: [other]: held back: grep '"+gateTexts["routing"]+"'")),
			},
			&blockStats{Evidence: "observed"},
		},
		{
			"output that imitates a hook error",
			[]string{bashRequest("a", "cat log", ""), toolResult("a", `"content":`+jsonText("PreToolUse:Bash hook error: [x]: "+gateTexts["routing"]))},
			&blockStats{Evidence: "observed"},
		},
	} {
		got := claudeRouting([]byte(strings.Join(tt.lines, "\n"))).Confirmed.Blocks
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: blocks = %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestGateBlockCauses(t *testing.T) {
	for _, tt := range []struct {
		text string
		want blockEvent
	}{
		{"golang-skills routing gate: this session loaded no router skill, and a .go edit\nneeds one first. Missing: `golang-skills:go-code`, `golang-skills:go-style-core`.\nFor a behavior-preserving refactor, load `golang-skills:go-code-refactor`", blockEvent{Kind: gateRouting, Cause: causeMissingSkill, Skills: []string{"go-code", "go-style-core"}}},
		{"golang-skills routing gate: this edit was blocked before, and no load has been\nrecorded since. Still missing: `go-testing`.\nA reminder", blockEvent{Kind: gateRouting, Cause: causeMissingSkill, Skills: []string{"go-testing"}}},
		{"golang-skills routing gate: this session was compacted, and compaction keeps at\nmost the start of each skill loaded before it, so these must be invoked again\nbefore a .go edit. Missing: `go-code`.\n", blockEvent{Kind: gateRouting, Cause: causeCompacted, Skills: []string{"go-code"}}},
		{"golang-skills verification gate: before verifying Go work, load the `golang-skills:go-linting` skill (Skill tool, name `golang-skills:go-linting`; else", blockEvent{Kind: gateVerification, Cause: causeMissingSkill, Skills: []string{"go-linting"}}},
		{"golang-skills verification gate: some later wording", blockEvent{Kind: gateVerification, Cause: causeUnknown}},
	} {
		if got, ok := gateBlock(tt.text); !ok || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("gateBlock(%.60q) = %+v, %t, want %+v", tt.text, got, ok, tt.want)
		}
	}
	// Фрази, за якими впізнано причину, мають лишатися в повідомленнях хуків.
	for file, phrases := range map[string][]string{
		"../../../hooks/helper/verification.go": {verificationMarker + " before verifying Go work, load the ", verificationMarker + " before repeating checks for the last Go edit"},
		"../../../hooks/go-code-routing.sh":     {routingMarker + " this session was compacted", "Still missing: ", "Missing: ", "but not: "},
	} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, phrase := range phrases {
			if !strings.Contains(string(src), phrase) {
				t.Errorf("%s no longer says %q: update gateBlock", file, phrase)
			}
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
	if err != nil || !strings.Contains(string(data), `"blocks":{"evidence":"observed","routing":0,"verification":0,"retried":0,"unlinked":0}`) {
		t.Errorf("measured zero = %s, %v, want explicit zeroes", data, err)
	}
	rep := report{Results: []result{
		session(&blockStats{Evidence: "observed"}),
		session(&blockStats{Evidence: "observed", Verification: 1, Retried: 1, Events: []blockEvent{event("verification", true)}}),
		session(&blockStats{Evidence: "partial", Routing: 1, Unlinked: 1, Events: []blockEvent{event("routing", true), event("routing", false)}}),
		session(nil),
	}}
	want := "gate blocks: 0.50/session over 2 session(s): routing 0, verification 1, repeated calls 1; partial traces 1: at least routing 1, verification 0, unlinked 1; unmeasured 1" +
		"; causes: routing missing_skill (go-style-core, go-testing): 1 confirmed, 1 unlinked; verification verifier_first: 1 confirmed, 0 unlinked"
	if got := blocksLine(rep, "baseline"); got != want {
		t.Errorf("blocksLine() = %q\nwant %q", got, want)
	}

	// Відома причина без виклику: JSON і текст називають її, частка лишається нулем.
	unlinked := &blockStats{Evidence: "partial", Unlinked: 1, Events: []blockEvent{event("verification", false)}}
	data, err = json.Marshal(unlinked)
	if want := `{"evidence":"partial","routing":0,"verification":0,"retried":0,"unlinked":1,"events":[{"kind":"verification","cause":"verifier_first","linked":false}]}`; err != nil || string(data) != want {
		t.Errorf("unlinked block = %s, %v\nwant %s", data, err, want)
	}
	want = "gate blocks: no fully read session; partial traces 1: at least routing 0, verification 0, unlinked 1; causes: verification verifier_first: 0 confirmed, 1 unlinked"
	if got := blocksLine(report{Results: []result{session(unlinked)}}, "baseline"); got != want {
		t.Errorf("blocksLine(unlinked) = %q\nwant %q", got, want)
	}

	// Звіт 1.76 рахує блокування без подій.
	if err := json.Unmarshal([]byte(`{"evidence":"observed","routing":2,"verification":0,"retried":0,"unlinked":0,"cause_unknown":2}`), &unlinked); err != nil {
		t.Fatal(err)
	}
	unlinked.Events = nil
	if got := blocksLine(report{Results: []result{session(unlinked)}}, "baseline"); !strings.HasSuffix(got, "; causes: not recorded: 2 confirmed") {
		t.Errorf("blocksLine(1.76 report) = %q, want the missing causes named", got)
	}
}

func TestAddBlocks(t *testing.T) {
	one := &blockStats{Evidence: "observed", Verification: 1, Retried: 1, Events: []blockEvent{event("verification", true)}}
	if got := addBlocks(nil, nil); got != nil {
		t.Errorf("addBlocks(nil, nil) = %+v, want nil", got)
	}
	if got := addBlocks(one, one); !reflect.DeepEqual(got, &blockStats{Evidence: "observed", Verification: 2, Retried: 2, Events: []blockEvent{event("verification", true), event("verification", true)}}) {
		t.Errorf("addBlocks(one, one) = %+v, want doubled counts", got)
	}
	if got := addBlocks(one, nil); got.Evidence != "partial" || got.Verification != 1 {
		t.Errorf("addBlocks(one, nil) = %+v, want a partial lower bound", got)
	}
}
