package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The quality protocol compares the plugin before a change (reference) with
// the plugin after it (baseline) on the whole implementation corpus. It is
// separate from the medium-effort price matrix of `abrun cost`. Neither runs a
// model: `abrun protocol` prints the arguments or judges a saved report.
const (
	protocolModel   = "claude-opus-5-6"
	protocolEffort  = "low"
	protocolReps    = 3
	protocolMutants = 20
)

// protocolArgs is the one paid run: every task, three arms, three repetitions.
func protocolArgs(referenceRoot, out string) []string {
	return []string{
		"-runner", runnerClaude, "-corpus", corpusImplement, "-model", protocolModel, "-effort", protocolEffort, "-shell", shellGo,
		"-reference-root", referenceRoot, "-arms", controlArm + "," + referenceArm + ",baseline",
		"-n", strconv.Itoa(protocolReps), "-seed", "1", "-prove-tests", "-race-tests", "-cross-tests", "-mutants", strconv.Itoa(protocolMutants),
		"-keep", "-out", out,
	}
}

// criterion is one target of the protocol. Status is met, missed or
// unconfirmed; an unconfirmed one carries no change.
type criterion struct {
	Name      string   `json:"name"`
	Target    string   `json:"target"`
	Reference *float64 `json:"reference,omitempty"`
	Baseline  *float64 `json:"baseline,omitempty"`
	Change    *float64 `json:"relative_change,omitempty"`
	Status    string   `json:"status"`
	Reason    string   `json:"reason,omitempty"`
}

type protocolArm struct {
	Runs          int         `json:"runs"`
	Errors        int         `json:"cli_errors"`
	Golden        int         `json:"golden"`
	USDPerSession *float64    `json:"usd_per_session,omitempty"`
	USDPerSuccess *float64    `json:"usd_per_success,omitempty"`
	OutputTokens  *float64    `json:"output_tokens_per_session,omitempty"`
	Blocks        *blockStats `json:"blocks,omitempty"`
	BlocksRead    int         `json:"blocks_fully_read"`
	Tested        int         `json:"retained_and_executed"`
	NewLint       int         `json:"new_lint"`
	LintRead      int         `json:"new_lint_read"`
	Mutants       int         `json:"mutants"`
	Caught        int         `json:"mutants_caught"`
	MutationRead  int         `json:"mutation_read"`
}

type protocolVerdict struct {
	Problems []string               `json:"problems,omitempty"` // any entry leaves every criterion unconfirmed
	Arms     map[string]protocolArm `json:"arms"`
	Criteria []criterion            `json:"criteria"`
	Accepted bool                   `json:"accepted"`
}

func protocolSummary(rep report, name string) protocolArm {
	var a protocolArm
	var usd, tokens float64
	priced, metered := 0, 0
	for _, r := range rep.Results {
		if r.Arm != name {
			continue
		}
		a.Runs++
		if r.Cost > 0 {
			usd += r.Cost
			priced++
		}
		if r.Steps != nil && r.Steps.OutputTokens > 0 {
			tokens += float64(r.Steps.OutputTokens)
			metered++
		}
		if r.Routing != nil && r.Routing.Confirmed != nil {
			if s := r.Routing.Confirmed.Blocks; s != nil {
				if a.Blocks == nil {
					a.Blocks = &blockStats{Evidence: "observed"}
				}
				a.Blocks = addBlocks(a.Blocks, s)
				if s.Evidence == "observed" {
					a.BlocksRead++
				}
			}
		}
		if r.Err != "" {
			a.Errors++
			continue
		}
		if r.Golden {
			a.Golden++
		}
		if r.ModelTests == "pass" && r.Contracts != nil && r.Contracts.Executed > 0 {
			a.Tested++
		}
		if r.NewLint != nil {
			a.LintRead++
			a.NewLint += *r.NewLint
		}
		if r.Mutation != nil {
			if r.Mutation.Evidence == mutationComplete {
				a.MutationRead++
			}
			a.Mutants += r.Mutation.Total
			a.Caught += r.Mutation.Caught
		}
	}
	if a.Runs > 0 && priced == a.Runs {
		a.USDPerSession = new(usd / float64(a.Runs))
		if a.Golden > 0 {
			a.USDPerSuccess = new(usd / float64(a.Golden))
		}
	}
	if a.Runs > 0 && metered == a.Runs {
		a.OutputTokens = new(tokens / float64(a.Runs))
	}
	return a
}

// reduction judges a target like "20% less than reference". Without both
// means, or with nothing to reduce, it claims no percentage.
func reduction(name string, reference, baseline *float64, share float64) criterion {
	c := criterion{Name: name, Target: fmt.Sprintf("at least %.0f%% below reference", 100*share), Reference: reference, Baseline: baseline, Status: "unconfirmed"}
	switch {
	case reference == nil || baseline == nil:
		c.Reason = "some sessions have no reading"
	case *reference == 0:
		c.Reason = "the reference value is zero"
	default:
		c.Change = new((*baseline - *reference) / *reference)
		c.Status = "missed"
		if *c.Change <= -share+1e-9 {
			c.Status = "met"
		}
	}
	return c
}

// judgeCriterion turns a complete reading into met or missed.
func judgeCriterion(name, target string, complete, met bool, reason string) criterion {
	c := criterion{Name: name, Target: target, Status: "unconfirmed", Reason: "some sessions have no reading"}
	if complete {
		c.Status, c.Reason = "missed", reason
		if met {
			c.Status, c.Reason = "met", ""
		}
	}
	return c
}

func judgeProtocol(rep report) protocolVerdict {
	v := protocolVerdict{Arms: map[string]protocolArm{}, Problems: protocolProblems(rep)}
	for _, name := range []string{controlArm, referenceArm, "baseline"} {
		v.Arms[name] = protocolSummary(rep, name)
	}
	ref, base := v.Arms[referenceArm], v.Arms["baseline"]

	blocks := func(a protocolArm) *float64 {
		if a.Runs == 0 || a.BlocksRead != a.Runs {
			return nil
		}
		return new(float64(a.Blocks.Routing+a.Blocks.Verification) / float64(a.Runs))
	}
	completed := base.Runs - base.Errors
	worse := worseTasks(rep)
	v.Criteria = []criterion{
		reduction("mean session price", ref.USDPerSession, base.USDPerSession, 0.20),
		reduction("confirmed blocks per session", blocks(ref), blocks(base), 0.50),
		judgeCriterion("retained and executed tests", "every completed baseline run", completed > 0, base.Tested == completed,
			fmt.Sprintf("%d of %d runs", base.Tested, completed)),
		judgeCriterion("new lint findings", "none in baseline", completed > 0 && base.LintRead == completed, base.NewLint == 0,
			fmt.Sprintf("%d findings", base.NewLint)),
		judgeCriterion("hidden contract, security and concurrency tests", "no task passes less often than in reference", base.Errors+ref.Errors == 0, len(worse) == 0,
			"worse: "+strings.Join(worse, ", ")),
	}
	mutation := criterion{Name: "caught mutants", Target: "not below reference", Status: "unconfirmed", Reason: "some sessions have no complete reading"}
	switch {
	case ref.MutationRead != ref.Runs || base.MutationRead != base.Runs || base.Runs == 0:
	case ref.Mutants == 0 || base.Mutants == 0:
		mutation.Reason = "an arm has no applicable mutant"
	default:
		r, b := float64(ref.Caught)/float64(ref.Mutants), float64(base.Caught)/float64(base.Mutants)
		mutation.Reference, mutation.Baseline, mutation.Reason, mutation.Status = &r, &b, "", "missed"
		if b >= r-1e-9 {
			mutation.Status = "met"
		}
	}
	v.Criteria = append(v.Criteria, mutation)

	v.Accepted = true
	for i := range v.Criteria {
		c := &v.Criteria[i]
		if len(v.Problems) > 0 {
			c.Status, c.Change, c.Reason = "unconfirmed", nil, "the report does not follow the protocol"
		}
		v.Accepted = v.Accepted && c.Status == "met"
	}
	return v
}

// protocolProblems lists why the arms of a report cannot be compared.
func protocolProblems(rep report) []string {
	var out []string
	check := func(ok bool, problem string) {
		if !ok {
			out = append(out, problem)
		}
	}
	check(!rep.Delegate, "the protocol requires direct sessions")
	check(rep.Runner == runnerClaude && rep.Corpus == corpusImplement && rep.Model == protocolModel && rep.Effort == protocolEffort && rep.Shell == shellGo, "runner, corpus, model, effort or shell differs from the protocol")
	check(rep.Reps == protocolReps && rep.Prompt == implementPrompt && !rep.Repair && rep.Gopls == "", "repetitions, prompt, repair or gopls differs from the protocol")
	check(rep.ProveTests && rep.RaceTests && rep.CrossTests && rep.MutantLimit == protocolMutants, "-prove-tests, -race-tests, -cross-tests or -mutants differs from the protocol")
	check(rep.Fixtures != "", "no fixture digest")
	digests := map[string]string{}
	for _, a := range rep.Arms {
		digests[a.Name] = a.Digest
	}
	check(digests[referenceArm] != "" && digests["baseline"] != "" && digests[referenceArm] != digests["baseline"], "reference and baseline need two different plugin digests")
	sessions := map[string][]string{}
	for _, r := range rep.Results {
		sessions[r.Arm] = append(sessions[r.Arm], fmt.Sprintf("%s#%d", r.Task, r.Rep))
	}
	for _, s := range sessions {
		slices.Sort(s)
	}
	complete := len(sessions["baseline"]) > 0 && len(slices.Compact(slices.Clone(sessions["baseline"]))) == len(sessions["baseline"])
	check(complete && len(sessions["baseline"])%protocolReps == 0 && slices.Equal(sessions[controlArm], sessions["baseline"]) && slices.Equal(sessions[referenceArm], sessions["baseline"]), "the arms do not cover the same tasks and repetitions")
	return out
}

// worseTasks names the tasks whose hidden tests pass in fewer baseline runs.
func worseTasks(rep report) []string {
	balance := map[string]int{}
	for _, r := range rep.Results {
		if !r.Golden {
			continue
		}
		switch r.Arm {
		case "baseline":
			balance[r.Task]++
		case referenceArm:
			balance[r.Task]--
		}
	}
	var out []string
	for task, n := range balance {
		if n < 0 {
			out = append(out, task)
		}
	}
	slices.Sort(out)
	return out
}

func protocolCommand(args []string) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	switch len(args) {
	case 0:
		return enc.Encode(protocolArgs("<reference-root>", "<report.json>"))
	case 1:
		data, err := os.ReadFile(filepath.Clean(args[0]))
		if err != nil {
			return err
		}
		var rep report
		if err := json.Unmarshal(data, &rep); err != nil {
			return err
		}
		return enc.Encode(judgeProtocol(rep))
	}
	return errors.New("protocol expects no argument or one report path")
}
