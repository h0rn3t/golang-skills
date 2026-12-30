package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// protocolReport — синтетичний звіт, що виконує всі цілі протоколу.
func protocolReport(t *testing.T) report {
	t.Helper()
	_, corpus := corpusRoots()
	tasks, err := findTasks(corpus, "")
	if err != nil {
		t.Fatal(err)
	}
	rep := report{
		Runner: runnerClaude, Corpus: corpusImplement, Model: protocolModel, Effort: protocolEffort, Shell: shellGo, Prompt: implementPrompt,
		Reps: protocolReps, ProveTests: true, RaceTests: true, CrossTests: true, MutantLimit: protocolMutants, Fixtures: "f",
		Arms: []arm{{Name: controlArm}, {Name: referenceArm, Digest: "before"}, {Name: "baseline", Digest: "after"}},
	}
	for _, a := range rep.Arms {
		price, blocks, caught := 1.0, 2, 6
		if a.Name == "baseline" {
			price, blocks, caught = 0.8, 1, 7
		}
		for _, task := range tasks {
			for n := range protocolReps {
				rep.Results = append(rep.Results, result{
					Arm: a.Name, Task: task, Rep: n, Cost: price, Build: true, Golden: true, Edited: true, ModelTests: "pass",
					Contracts: &contractStats{Added: 1, Executed: 1}, NewLint: new(0), Mutation: &mutationScore{Total: 10, Caught: caught, Tests: true, Evidence: mutationComplete},
					Steps:   &stepStats{OutputTokens: 100},
					Routing: &routingStats{Confirmed: &routingEvidence{Blocks: &blockStats{Evidence: "observed", Verification: blocks}}},
				})
			}
		}
	}
	return rep
}

func TestProtocolSize(t *testing.T) {
	if got := len(protocolReport(t).Results); got != 234 {
		t.Errorf("the protocol is %d sessions, want the documented 234", got)
	}
}

func TestJudgeProtocol(t *testing.T) {
	statuses := func(v protocolVerdict) string {
		var s []string
		for _, c := range v.Criteria {
			s = append(s, c.Status[:3])
		}
		return strings.Join(s, " ")
	}
	each := func(armName string, change func(*result)) func(*report) {
		return func(r *report) {
			for i := range r.Results {
				if r.Results[i].Arm == armName {
					change(&r.Results[i])
				}
			}
		}
	}
	first := func(armName string, change func(*result)) func(*report) {
		done := false
		return each(armName, func(r *result) {
			if !done {
				change(r)
				done = true
			}
		})
	}
	const all = "met met met met met met"
	const none = "unc unc unc unc unc unc"
	// Порядок: ціна, блокування, тести, лінтер, приховані тести, мутації.
	for _, tt := range []struct {
		name   string
		change func(*report)
		want   string
	}{
		{"all targets", func(*report) {}, all},
		{"price falls 19%", each("baseline", func(r *result) { r.Cost = 0.81 }), "mis met met met met met"},
		{"one price missing", first("baseline", func(r *result) { r.Cost = 0 }), "unc met met met met met"},
		{"blocks fall 40%", func(r *report) {
			each(referenceArm, func(r *result) { r.Routing.Confirmed.Blocks.Verification = 5 })(r)
			each("baseline", func(r *result) { r.Routing.Confirmed.Blocks.Verification = 3 })(r)
		}, "met mis met met met met"},
		{"no reference blocks", each(referenceArm, func(r *result) { r.Routing.Confirmed.Blocks.Verification = 0 }), "met unc met met met met"},
		{"one partial trace", first(referenceArm, func(r *result) { r.Routing.Confirmed.Blocks.Evidence = "partial" }), "met unc met met met met"},
		{"old block data", each(referenceArm, func(r *result) { r.Routing.Confirmed.Blocks = nil }), "met unc met met met met"},
		{"one run without tests", first("baseline", func(r *result) { r.Contracts.Executed = 0 }), "met met mis met met met"},
		{"a lint finding", first("baseline", func(r *result) { r.NewLint = new(1) }), "met met met mis met met"},
		{"lint not read", first("baseline", func(r *result) { r.NewLint = nil }), "met met met unc met met"},
		{"one task regresses", first("baseline", func(r *result) { r.Golden = false }), "met met met met mis met"},
		{"both arms fail alike", func(r *report) {
			first("baseline", func(r *result) { r.Golden = false })(r)
			first(referenceArm, func(r *result) { r.Golden = false })(r)
		}, all},
		{"fewer mutants caught", each("baseline", func(r *result) { r.Mutation.Caught = 5 }), "met met met met met mis"},
		{"no applicable mutant", each(referenceArm, func(r *result) { *r.Mutation = mutationScore{Evidence: mutationComplete} }), "met met met met met unc"},
		{"partly measured mutants", each("baseline", func(r *result) { r.Mutation.Evidence = mutationPartial }), "met met met met met unc"},
		{"other mutant budget", func(r *report) { r.MutantLimit = 5 }, none},
		{"no race detector", func(r *report) { r.RaceTests = false }, none},
		{"same plugin twice", func(r *report) { r.Arms[2].Digest = "before" }, none},
		{"delegated sessions", func(r *report) { r.Delegate = true }, none},
		{"no fixture digest", func(r *report) { r.Fixtures = "" }, none},
		{"a missing session", func(r *report) { r.Results = r.Results[1:] }, none},
		{"empty report", func(r *report) { *r = report{} }, none},
	} {
		rep := protocolReport(t)
		tt.change(&rep)
		v := judgeProtocol(rep)
		if got := statuses(v); got != tt.want || v.Accepted != (tt.want == all) {
			t.Errorf("%s: criteria = %s, accepted %t, want %s", tt.name, got, v.Accepted, tt.want)
		}
		for _, c := range v.Criteria {
			if c.Status == "unconfirmed" && (c.Change != nil || c.Reason == "") {
				t.Errorf("%s: %+v claims a change without evidence", tt.name, c)
			}
		}
	}
}

// Документовані параметри мають збігатися з командою і проходити перевірку.
func TestProtocolArgs(t *testing.T) {
	args := protocolArgs("../../golang-skills-before", "$results/quality.json")
	guide, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "MAINTAINER_GUIDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	flat := strings.Join(strings.Fields(strings.ReplaceAll(string(guide), "\\\n", " ")), " ")
	want := "go run ./cmd/abrun " + strings.ReplaceAll(strings.Join(args, " "), "$results/quality.json", `"$results/quality.json"`)
	if !strings.Contains(flat, want) {
		t.Errorf("MAINTAINER_GUIDE.md lacks the protocol command:\n%s", want)
	}
	for _, flag := range []string{"-prove-tests", "-race-tests", "-cross-tests"} {
		if !slices.Contains(args, flag) {
			t.Errorf("protocol arguments lack %s", flag)
		}
	}
	o := options{runner: runnerClaude, corpus: corpusImplement, model: protocolModel, effort: protocolEffort, shell: shellGo, reps: protocolReps, parallel: 1, timeout: 1, proveTests: true, raceTests: true, crossTests: true, mutants: protocolMutants}
	if err := validateOptions(o); err != nil {
		t.Errorf("validateOptions(protocol) error = %v", err)
	}
	if err := protocolCommand([]string{"a", "b"}); err == nil {
		t.Error("protocolCommand(two paths) error = nil, want a usage error")
	}
	path := filepath.Join(t.TempDir(), "old.json")
	data, err := json.Marshal(map[string]any{"corpus": corpusImplement, "results": []any{map[string]any{"arm": "baseline", "task": "zoning"}}})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, path, string(data))
	if err := protocolCommand([]string{path}); err != nil {
		t.Errorf("protocolCommand(old report) error = %v, want an unconfirmed verdict", err)
	}
}
