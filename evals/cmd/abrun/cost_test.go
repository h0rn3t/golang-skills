package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func sampleCost(t *testing.T, name string, price float64) report {
	t.Helper()
	rep := report{Runner: runnerClaude, Corpus: corpusImplement, Model: costModel, Seed: 1, Reps: 3, Effort: "medium", CLI: "v1", Fixtures: "fixtures", Prompt: implementPrompt, Arms: []arm{{Name: name, Digest: name}}, Tools: map[string]string{name: sessionTools(corpusImplement, true, false)}}
	for _, j := range buildJobs(rep.Arms, strings.Split(costTasks, ","), 3, 1) {
		rep.Results = append(rep.Results, result{Task: j.task, Rep: j.rep, Arm: name, Cost: price, Edited: true, Build: true, Golden: true, ModelTests: "pass", Contracts: &contractStats{Executed: 1, Added: 1}, Delta: metrics{Lines: 55}, NewLint: new(int), Steps: &stepStats{Claude: []claudeUsage{{Cost: &price, Models: map[string]modelUsage{costModel: {}}}}}})
	}
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var got report
	if err = json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestCostPairs(t *testing.T) {
	a := sampleCost(t, referenceArm, .2)
	b := sampleCost(t, "baseline", .1)
	if c := compareCosts(a, b); !c.Accepted {
		t.Fatal(c)
	}
	for name, change := range map[string]func(*report){
		"hidden": func(r *report) { r.Results[0].Golden = false },
		"own":    func(r *report) { r.Results[0].Contracts.Executed = 0 },
		"lint":   func(r *report) { r.Results[0].NewLint = new(1) },
		"lines":  func(r *report) { r.Results[0].Delta.Lines++ },
		"price":  func(r *report) { r.Results[0].Steps.Claude[0].Cost = nil },
		"model":  func(r *report) { r.Results[0].Steps.Claude[0].Models = nil },
		"cli":    func(r *report) { r.CLI = "v2" },
		"prompt": func(r *report) { r.Prompt += requireTests },
		"repeat": func(r *report) { r.Results = r.Results[1:] },
	} {
		t.Run(name, func(t *testing.T) {
			b := sampleCost(t, "baseline", .1)
			change(&b)
			if compareCosts(a, b).Accepted {
				t.Fatal("accepted")
			}
		})
	}
	if compareCosts(a, sampleCost(t, "baseline", .100001)).Accepted || compareCosts(sampleCost(t, referenceArm, .1), b).Accepted {
		t.Fatal("price")
	}
	b.Results[0].Golden = false
	if g := costSummary(b, "baseline"); g.Failed != 1 || g.PerSuccess == nil || *g.PerSuccess <= .1 {
		t.Fatal(g)
	}
	for i := range b.Results {
		b.Results[i].ModelTests = "skipped"
	}
	if costSummary(b, "baseline").PerSuccess != nil {
		t.Fatal("zero successes")
	}
	var old report
	if err := json.Unmarshal([]byte(`{"arms":[{"name":"baseline"}],"results":[{"arm":"baseline","cost_usd":1}]}`), &old); err != nil {
		t.Fatal(err)
	}
	if g := costSummary(old, "baseline"); g.Mean != nil || g.Usage.USD != 1 || g.Usage.Input.Observed != 0 {
		t.Fatal(g)
	}
}
func TestDiagnosticPairs(t *testing.T) {
	a, b := sampleCost(t, referenceArm, .2), sampleCost(t, "baseline", .1)
	b.Effort = "low"
	if c := compareCosts(a, b); c.Difference != nil || c.Accepted {
		t.Fatal(c)
	}
	medium := sampleCost(t, "baseline", .2)
	if c := compareCosts(medium, b); c.Axis != "effort" || c.Difference == nil || c.Accepted {
		t.Fatal(c)
	}
	a.Effort = "low"
	if c := compareCosts(a, b); c.Axis != "profile" || c.Difference == nil || c.Accepted {
		t.Fatal(c)
	}
	b.Effort = "medium"
	b.Prompt += requireTests
	if c := compareCosts(medium, b); c.Difference != nil || c.Accepted {
		t.Fatal(c)
	}
}
func TestCostMatrix(t *testing.T) {
	rows := costMatrix()
	if len(rows) != 7 {
		t.Fatal(rows)
	}
	var groups []map[string]string
	for _, args := range rows {
		params := map[string]string{}
		for i := 0; i < len(args); i += 2 {
			params[args[i]] = args[i+1]
		}
		groups = append(groups, params)
		if params["-model"] != costModel || params["-n"] != "3" || params["-seed"] != "1" || len(buildJobs([]arm{{}}, strings.Split(params["-tasks"], ","), 3, 1)) != 36 {
			t.Fatal(args)
		}
	}
	for _, pair := range []struct {
		left, right int
		axis        string
	}{
		{0, 1, "-arms"}, {1, 2, "-arms"}, {3, 4, "-arms"}, {5, 6, "-arms"},
		{1, 3, "-effort"}, {2, 4, "-effort"}, {0, 5, "-prompt"}, {2, 6, "-prompt"},
	} {
		a, b := groups[pair.left], groups[pair.right]
		for key, value := range a {
			if (value != b[key]) != (key == pair.axis) {
				t.Fatalf("pair %+v differs at %s: %v %v", pair, key, a, b)
			}
		}
	}
}
