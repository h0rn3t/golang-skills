package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const costModel = "claude-haiku-5-5"
const requireTests = " Write or extend package tests for the contract and keep them in the final diff."
const costTasks = "account,catalog,feed,fetch,gateway,ledger,lintfix,pool,profile,purge,roster,signup"

type counter struct{ Sum, Observed, Expected int }

func (c *counter) record(v *int) {
	c.Expected++
	if v != nil {
		c.Observed++
		c.Sum += *v
	}
}

type usageTotals struct {
	Input, CacheRead, CacheWrite, Output, Thinking counter
	Sessions, Priced                               int
	USD                                            float64
}

func (u *usageTotals) add(r result) bool {
	var sessions []claudeUsage
	if r.Steps != nil {
		sessions = r.Steps.Claude
	}
	if len(sessions) == 0 {
		// Old reports give only a run total. Never infer a measured zero.
		if r.Cost > 0 {
			u.USD += r.Cost
		}
		sessions = []claudeUsage{{}}
	}
	confirmed := true
	for _, s := range sessions {
		u.Sessions++
		if s.Cost != nil && *s.Cost >= 0 {
			u.Priced++
			u.USD += *s.Cost
		}
		if len(s.Models) != 1 {
			confirmed = false
		}
		if len(s.Models) == 0 {
			s.Models = map[string]modelUsage{"": {}}
		}
		for name, m := range s.Models {
			confirmed = confirmed && name == costModel
			u.Input.record(m.Input)
			u.CacheRead.record(m.Read)
			u.CacheWrite.record(m.Write)
			u.Output.record(m.Output)
			u.Thinking.record(m.Thinking)
		}
	}
	return confirmed
}

type costGroup struct {
	Arm, Effort, Prompt, Model, CLI, Digest, Fixtures, Tools string
	Runs, Failed, PassedWithTests, Lines, Blocks, Turns      int
	Usage                                                    usageTotals
	PerSuccess, Mean, MeanLines                              *float64
	ByTask                                                   map[string][]float64
	Reasons                                                  []string
}

func costSummary(rep report, name string) costGroup {
	g := costGroup{Arm: name, Effort: rep.Effort, Prompt: rep.Prompt, Model: rep.Model, CLI: rep.CLI, Fixtures: rep.Fixtures, Tools: rep.Tools[name], ByTask: map[string][]float64{}}
	reject := func(reason string) {
		if !slices.Contains(g.Reasons, reason) {
			g.Reasons = append(g.Reasons, reason)
		}
	}
	for _, a := range rep.Arms {
		if a.Name == name {
			g.Digest = a.Digest
		}
	}
	if rep.Runner != runnerClaude || rep.Corpus != corpusImplement || rep.Reps != 3 || rep.Seed != 1 {
		reject("runner, corpus, repeats or seed mismatch")
	}
	if rep.Model != costModel || rep.CLI == "" || rep.Fixtures == "" || (name != controlArm && g.Digest == "") {
		reject("missing model, CLI or snapshot evidence")
	}
	if rep.Shell != "" || rep.Gopls != "" || rep.Repair || rep.RaceTests || rep.ProveTests || rep.CrossTests || rep.MutantLimit != 0 || g.Tools != sessionTools(corpusImplement, name != controlArm, false) {
		reject("tool or harness mismatch")
	}
	if (rep.Effort != "medium" && rep.Effort != "low") || (rep.Prompt != implementPrompt && rep.Prompt != implementPrompt+requireTests) {
		reject("effort or prompt mismatch")
	}
	pricesMatch := true
	expected := buildJobs([]arm{{Name: name}}, strings.Split(costTasks, ","), 3, 1)
	for _, r := range rep.Results {
		if r.Arm != name {
			reject("unexpected arm")
			continue
		}
		if g.Runs >= len(expected) || expected[g.Runs].task != r.Task || expected[g.Runs].rep != r.Rep {
			reject("task, repeat or order mismatch")
		}
		g.Runs++
		if !g.Usage.add(r) {
			reject("model unconfirmed")
		}
		if r.Steps != nil {
			g.Turns += r.Steps.Turns
		}
		if r.Routing != nil {
			g.Blocks += r.Routing.GateBlocks
		}
		g.Lines += r.Delta.Lines
		if resultStatus(r) != "ok " || !r.Golden || r.RepairFired || r.Review != nil || r.Remediation != nil {
			g.Failed++
		} else if r.ModelTests == "pass" && r.Contracts != nil && r.Contracts.Executed > 0 && r.Contracts.Added+r.Contracts.Changed > 0 {
			g.PassedWithTests++
		}
		if name == "baseline" && (r.NewLint == nil || *r.NewLint != 0) {
			reject("new or unmeasured lint")
		}
		if r.Steps != nil && len(r.Steps.Claude) > 0 {
			var price float64
			complete := true
			for _, s := range r.Steps.Claude {
				if s.Cost == nil {
					complete = false
					break
				}
				price += *s.Cost
			}
			if complete && math.Abs(price-r.Cost) < 1e-9 {
				g.ByTask[r.Task] = append(g.ByTask[r.Task], price)
			} else {
				pricesMatch = false
			}
		}
	}
	if g.Runs != len(expected) {
		reject("missing or extra runs")
	}
	if g.Runs > 0 {
		g.MeanLines = new(float64(g.Lines) / float64(g.Runs))
	}
	if g.Usage.Priced != g.Usage.Sessions || !pricesMatch {
		reject("missing or inconsistent price")
	} else if g.Runs > 0 {
		g.Mean = new(g.Usage.USD / float64(g.Runs))
		if g.PassedWithTests > 0 {
			g.PerSuccess = new(g.Usage.USD / float64(g.PassedWithTests))
		}
	}
	return g
}

type comparison struct {
	Left, Right                costGroup
	Difference, RelativeChange *float64
	Axis                       string
	Accepted                   bool
	Reason                     string
}

func compareCosts(a, b report) comparison {
	var c comparison
	c.Reason = "unconfirmed: need two single-arm reports"
	if len(a.Arms) != 1 || len(b.Arms) != 1 {
		return c
	}
	x, y := costSummary(a, a.Arms[0].Name), costSummary(b, b.Arms[0].Name)
	if x.Arm == "baseline" && y.Arm == referenceArm {
		x, y = y, x
		a, b = b, a
	}
	c.Left, c.Right = x, y
	c.Reason = "unconfirmed: incompatible parameters"
	if x.CLI != y.CLI || x.Fixtures != y.Fixtures || x.Prompt != y.Prompt || len(a.Results) != len(b.Results) {
		return c
	}
	for i, r := range a.Results {
		if r.FixturePrompt != b.Results[i].FixturePrompt {
			return c
		}
	}
	switch {
	case x.Arm != y.Arm && x.Effort == y.Effort:
		c.Axis = "profile"
	case x.Arm == y.Arm && x.Digest == y.Digest && x.Effort != y.Effort:
		c.Axis = "effort"
	default:
		return c
	}
	if len(x.Reasons)+len(y.Reasons) > 0 {
		c.Reason = "unconfirmed: see group reasons"
		return c
	}
	if x.Mean == nil || y.Mean == nil {
		return c
	}
	c.Difference = new(*y.Mean - *x.Mean)
	if *x.Mean > 0 {
		c.RelativeChange = new(*c.Difference / *x.Mean)
	}
	if x.Arm != referenceArm || y.Arm != "baseline" || x.Effort != "medium" || x.Prompt != implementPrompt || x.Digest == y.Digest {
		c.Reason = "diagnostic pair only"
		return c
	}
	c.Accepted = *y.Mean <= 0.10+1e-15 && *y.Mean < *x.Mean && y.PassedWithTests == 36 && *y.MeanLines <= 55
	c.Reason = "medium cost or quality target missed"
	if c.Accepted {
		c.Reason = "medium target met"
	}
	return c
}

// The matrix prints arguments only. Each single-arm invocation has identical job order.
func costMatrix() [][]string {
	var rows [][]string
	for _, pair := range []struct{ effort, suffix, arms string }{
		{"medium", "", "no-skill,reference,baseline"}, {"low", "", "reference,baseline"}, {"medium", requireTests, "no-skill,baseline"},
	} {
		for name := range strings.SplitSeq(pair.arms, ",") {
			rows = append(rows, []string{"-runner", "claude", "-corpus", "implement", "-tasks", costTasks, "-n", "3", "-seed", "1", "-j", "1", "-model", costModel, "-effort", pair.effort, "-arms", name, "-prompt", implementPrompt + pair.suffix})
		}
	}
	return rows
}

func costCommand(args []string) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if len(args) == 0 {
		return enc.Encode(costMatrix())
	}
	if len(args) != 2 {
		return fmt.Errorf("cost expects zero or two report paths")
	}
	var reports [2]report
	for i, path := range args {
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return err
		}
		if err = json.Unmarshal(data, &reports[i]); err != nil {
			return err
		}
	}
	return enc.Encode(compareCosts(reports[0], reports[1]))
}
