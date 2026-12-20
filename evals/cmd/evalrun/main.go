// Command evalrun runs the trigger and quality evals in evals.json against
// Claude Code in headless mode. Trigger evals check which go-* skills the model
// invokes for a prompt; quality evals run the prompt to completion and have a
// second model grade the answer against the eval's assertions.
//
// It is opt-in: it needs the claude CLI on PATH and either an authenticated
// session or ANTHROPIC_API_KEY. Skills are loaded from the repository with
// --plugin-dir, so the checked-out tree is what gets measured. -no-skill runs
// the quality evals without the plugin, the control a new case is checked
// against: a case the control already passes tests nothing.
//
//	go run ./cmd/evalrun -set validation -kind all -j 2 -out results.json
//	go run ./cmd/evalrun -kind quality -ids 65,66 -n 3 -no-skill -out control.json
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang-skills/evals/internal/evalplugin"
	"golang-skills/evals/internal/skillreads"
)

// triggerEval is one trigger case. ShouldNotTrigger names the neighbors that
// must stay quiet on a positive case: firing one fails the case even when
// every expected skill fired too.
type triggerEval struct {
	Notes            string   `json:"notes"`
	Query            string   `json:"query"`
	ShouldTrigger    []string `json:"should_trigger"`
	ShouldNotTrigger []string `json:"should_not_trigger"`
	Set              string   `json:"set"`
}

type qualityEval struct {
	ID         int      `json:"id"`
	Prompt     string   `json:"prompt"`
	Files      []string `json:"files"`
	Assertions []string `json:"assertions"`
	Set        string   `json:"set"`
	Trap       string   `json:"trap"`
}

type evalsFile struct {
	TriggerEvals []triggerEval `json:"trigger_evals"`
	QualityEvals []qualityEval `json:"quality_evals"`
}

type triggerResult struct {
	Query string   `json:"query"`
	Want  []string `json:"want"`
	Got   []string `json:"got"`
	// NotWant is the case's should_not_trigger list and Unwanted the part of
	// it that fired.
	NotWant  []string `json:"not_want,omitempty"`
	Unwanted []string `json:"unwanted,omitempty"`
	// Precision is the share of the go-* skills that fired which the case
	// expected; nil when none fired.
	Precision *float64 `json:"precision,omitempty"`
	Pass      bool     `json:"pass"`
	Err       string   `json:"error,omitempty"`
}

type assertionResult struct {
	Assertion string `json:"assertion"`
	Pass      bool   `json:"pass"`
	Evidence  string `json:"evidence"`
}

type qualityResult struct {
	ID           int               `json:"id"`
	Rep          int               `json:"rep"`
	Pass         bool              `json:"pass"`
	Trap         string            `json:"trap,omitempty"`
	Assertions   []assertionResult `json:"assertions"`
	CostUSD      float64           `json:"cost_usd"`
	JudgeCostUSD float64           `json:"judge_cost_usd"`
	// SkillReads counts the session's Read calls per skill file, keyed
	// "go-http/SKILL.md" or "go-http/references/JSON-V2.md".
	SkillReads map[string]int `json:"skill_reads,omitempty"`
	Output     string         `json:"output,omitempty"`
	Err        string         `json:"error,omitempty"`
}

type report struct {
	Model      string          `json:"model,omitempty"`
	JudgeModel string          `json:"judge_model,omitempty"`
	Effort     string          `json:"effort,omitempty"`
	PluginRoot string          `json:"plugin_root,omitempty"`
	Set        string          `json:"set"`
	NoSkill    bool            `json:"no_skill,omitempty"`
	GoDoc      bool            `json:"go_doc,omitempty"`
	Trigger    []triggerResult `json:"trigger"`
	Quality    []qualityResult `json:"quality"`
	CostUSD    float64         `json:"cost_usd"`
	// TriggerPrecision pools precision over the trigger cases that ran
	// without an error: expected skills fired over all go-* skills fired.
	TriggerPrecision *float64 `json:"trigger_precision,omitempty"`
	// SkillReads totals the quality sessions' Read calls per skill file; every
	// file in the plugin is listed, so one no session read shows as 0.
	SkillReads map[string]int `json:"skill_reads,omitempty"`
	Summary    string         `json:"summary"`
	Finished   time.Time      `json:"finished"`
}

type options struct {
	effort, pluginRoot, triggerFilter      string
	set, kind, model, judgeModel, out, ids string
	limit, parallel, reps                  int
	timeout                                time.Duration
	verbose, noSkill, goDoc                bool
	restricted                             bool // claude supports --restricted: no built-in tools beyond --tools, no user/project settings or hooks
}

func main() {
	var o options
	flag.StringVar(&o.effort, "effort", "", "Claude effort for both answers and grading")
	flag.StringVar(&o.pluginRoot, "plugin-root", "", "trusted plugin directory to compare using this checkout's cases")
	flag.StringVar(&o.triggerFilter, "trigger-filter", "", "select triggers containing this text in the query or notes")
	flag.StringVar(&o.set, "set", "validation", "eval set: train, validation, or all")
	flag.StringVar(&o.kind, "kind", "all", "which evals: trigger, quality, or all")
	flag.IntVar(&o.limit, "limit", 0, "run at most N evals of each kind (0 = all)")
	flag.StringVar(&o.ids, "ids", "", "comma-separated quality eval ids to run, whatever their set (default: the -set selection)")
	flag.IntVar(&o.reps, "n", 1, "runs of each quality eval")
	flag.BoolVar(&o.noSkill, "no-skill", false, "run the quality evals without the plugin: the control arm (needs -kind quality and claude --restricted)")
	flag.BoolVar(&o.goDoc, "go-doc", false, "let quality sessions run go doc through Bash, so an answer can check an API against the installed toolchain (needs -kind quality)")
	flag.IntVar(&o.parallel, "j", 2, "evals to run concurrently")
	flag.StringVar(&o.model, "model", "", "model for the evaluated run (default: claude's default)")
	flag.StringVar(&o.judgeModel, "judge-model", "", "model for grading quality evals (default: claude's default)")
	flag.DurationVar(&o.timeout, "timeout", 10*time.Minute, "per-eval timeout")
	flag.StringVar(&o.out, "out", "", "write the JSON report to this file")
	flag.BoolVar(&o.verbose, "verbose", false, "print the model's full output for failed quality evals")
	flag.Parse()

	if err := run(o); err != nil {
		if ef, ok := errors.AsType[exitError](err); ok {
			fmt.Fprintln(os.Stderr, ef.msg)
			os.Exit(ef.code)
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
}

type exitError struct {
	code int
	msg  string
}

func (e exitError) Error() string { return e.msg }

func run(o options) error {
	if _, err := exec.LookPath("claude"); err != nil {
		return exitError{2, "claude CLI not found on PATH; install with: npm install -g @anthropic-ai/claude-code"}
	}
	if help, err := exec.CommandContext(context.Background(), "claude", "--help").CombinedOutput(); err == nil {
		o.restricted = strings.Contains(string(help), "--restricted")
	}
	if o.noSkill && o.kind != "quality" {
		return exitError{2, "-no-skill applies to quality evals only; pass -kind quality"}
	}
	if o.goDoc && o.kind != "quality" {
		return exitError{2, "-go-doc applies to quality evals only; pass -kind quality"}
	}
	// Without --restricted, claude loads the plugins the user's settings
	// enable, and the control arm would see the skills anyway.
	if o.noSkill && !o.restricted {
		return exitError{2, "-no-skill needs a claude CLI with --restricted, which skips user settings and their plugins"}
	}
	if o.reps < 1 {
		return exitError{2, fmt.Sprintf("-n %d: want at least 1", o.reps)}
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	var evals evalsFile
	raw, err := os.ReadFile(filepath.Join(root, "evals", "evals.json"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &evals); err != nil {
		return fmt.Errorf("parse evals.json: %w", err)
	}

	if o.pluginRoot != "" && o.noSkill {
		return exitError{2, "-plugin-root conflicts with -no-skill"}
	}
	if !o.noSkill {
		if o.pluginRoot == "" {
			o.pluginRoot = root
		}
		o.pluginRoot, err = filepath.Abs(o.pluginRoot)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(o.pluginRoot, ".claude-plugin", "plugin.json")); err != nil {
			return err
		}
	}
	rep := report{Set: o.set, NoSkill: o.noSkill, GoDoc: o.goDoc, Model: o.model, JudgeModel: o.judgeModel, Effort: o.effort, PluginRoot: o.pluginRoot}
	if o.kind == "trigger" || o.kind == "all" {
		var selected []triggerEval
		for _, ev := range evals.TriggerEvals {
			if !strings.Contains(ev.Query, o.triggerFilter) && !strings.Contains(ev.Notes, o.triggerFilter) {
				continue
			}
			if o.set == "all" || ev.Set == o.set {
				selected = append(selected, ev)
			}
		}
		if len(selected) == 0 && o.triggerFilter != "" {
			return exitError{2, "no matching trigger cases"}
		}
		selected = capN(selected, o.limit)
		rep.Trigger = make([]triggerResult, len(selected))
		forEach(o.parallel, len(selected), func(i int) {
			rep.Trigger[i] = runTrigger(o, o.pluginRoot, selected[i])
			printTrigger(rep.Trigger[i])
		})
	}
	if o.kind == "quality" || o.kind == "all" {
		selected, err := selectQuality(evals.QualityEvals, o.set, o.ids)
		if err != nil {
			return exitError{2, err.Error()}
		}
		selected = capN(selected, o.limit)
		rep.Quality = make([]qualityResult, len(selected)*o.reps)
		forEach(o.parallel, len(rep.Quality), func(i int) {
			r := runQuality(o, root, selected[i%len(selected)])
			r.Rep = i / len(selected)
			rep.Quality[i] = r
			printQuality(r, o.verbose)
		})
		for _, r := range rep.Quality {
			rep.CostUSD += r.CostUSD + r.JudgeCostUSD
		}
		if !o.noSkill {
			rep.SkillReads = map[string]int{}
			for _, f := range skillreads.Files(o.pluginRoot) {
				rep.SkillReads[f] = 0
			}
			for _, r := range rep.Quality {
				for f, n := range r.SkillReads {
					rep.SkillReads[f] += n
				}
			}
		}
	}

	tp, tn := count(rep.Trigger, func(r triggerResult) bool { return r.Pass })
	qp, qn := count(rep.Quality, func(r qualityResult) bool { return r.Pass })
	rep.TriggerPrecision = triggerPrecision(rep.Trigger)
	rep.Summary = fmt.Sprintf("trigger %d/%d, quality %d/%d, quality cost $%.2f", tp, tn, qp, qn, rep.CostUSD)
	// Appended rather than inserted, so a reader of the older summary still
	// finds its fields where they were.
	if rep.TriggerPrecision != nil {
		rep.Summary += fmt.Sprintf(", trigger precision %.2f", *rep.TriggerPrecision)
	}
	rep.Finished = time.Now()
	fmt.Println()
	if rep.SkillReads != nil {
		fmt.Println(skillreads.Summary(rep.SkillReads))
	}
	fmt.Println(rep.Summary)

	if o.out != "" {
		data, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(o.out, data, 0o644); err != nil {
			return err
		}
	}
	if tp != tn || qp != qn {
		return exitError{1, "evals failed"}
	}
	return nil
}

// selectQuality returns the quality evals named by ids, a comma-separated
// list that ignores the set, or every eval of set when ids is empty. An id
// with no eval is an error, so a typo does not quietly run fewer cases.
func selectQuality(evals []qualityEval, set, ids string) ([]qualityEval, error) {
	if ids == "" {
		var selected []qualityEval
		for _, ev := range evals {
			if set == "all" || ev.Set == set {
				selected = append(selected, ev)
			}
		}
		return selected, nil
	}
	byID := make(map[int]qualityEval, len(evals))
	for _, ev := range evals {
		byID[ev.ID] = ev
	}
	var selected []qualityEval
	for field := range strings.SplitSeq(ids, ",") {
		id, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil {
			return nil, fmt.Errorf("-ids: %q is not an eval id", field)
		}
		ev, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("-ids: no quality eval has id %d", id)
		}
		selected = append(selected, ev)
	}
	return selected, nil
}

func capN[T any](s []T, n int) []T {
	if n > 0 && len(s) > n {
		return s[:n]
	}
	return s
}

func count[T any](s []T, ok func(T) bool) (pass, total int) {
	for _, v := range s {
		if ok(v) {
			pass++
		}
	}
	return pass, len(s)
}

// forEach runs f(i) for i in [0, n) with at most parallel goroutines at once.
func forEach(parallel, n int, f func(int)) {
	sem := make(chan struct{}, max(parallel, 1))
	var wg sync.WaitGroup
	for i := range n {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			f(i)
		})
	}
	wg.Wait()
}

// workDir creates a scratch directory for one eval and copies the eval's
// fixture files into it at their repository-relative paths, so prompts that
// name evals/files/... resolve without exposing the rest of the repository.
func workDir(root string, files []string) (string, error) {
	dir, err := os.MkdirTemp("", "evalrun-")
	if err != nil {
		return "", err
	}
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			_ = os.RemoveAll(dir) // best-effort; the copy error is the one to report
			return "", fmt.Errorf("fixture %s: %w", rel, err)
		}
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			_ = os.RemoveAll(dir) // best-effort; the copy error is the one to report
			return "", err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			_ = os.RemoveAll(dir) // best-effort; the copy error is the one to report
			return "", err
		}
	}
	return dir, nil
}

func repoRoot() (string, error) {
	out, err := exec.CommandContext(context.Background(), "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse --show-toplevel: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// claude runs one headless invocation in dir. The repository is passed as a
// plugin so the skills under test load; dir is a scratch directory so the model
// sees only the supplied fixtures and any staged plugin resources.
func claude(o options, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
	defer cancel()
	if o.effort != "" {
		args = append(args, "--effort", o.effort)
	}
	if o.restricted {
		args = append(args, "--restricted")
	}
	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir = dir
	cmd.Env = evalplugin.Env()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return out, fmt.Errorf("timed out after %s", o.timeout)
	}
	if err != nil && len(out) == 0 {
		return out, fmt.Errorf("claude: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// runTrigger asks the model with only the Skill tool available and records
// which go-* skills it invoked in its first turns.
func runTrigger(o options, root string, ev triggerEval) triggerResult {
	res := triggerResult{Query: ev.Query, Want: ev.ShouldTrigger, NotWant: ev.ShouldNotTrigger}
	dir, err := workDir(root, nil)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	defer func() { _ = os.RemoveAll(dir) }() // best-effort scratch cleanup
	args := []string{"-p", ev.Query, "--plugin-dir", root, "--output-format", "stream-json",
		"--verbose", "--max-turns", "3", "--tools", "Skill", "--allowed-tools", "Skill"}
	if o.model != "" {
		args = append(args, "--model", o.model)
	}
	out, err := claude(o, dir, args...)
	if err != nil {
		res.Err = err.Error()
	} else {
		res.Err = streamError(out)
	}
	got := map[string]bool{}
	for line := range strings.SplitSeq(string(out), "\n") {
		if !strings.Contains(line, `"Skill"`) {
			continue
		}
		var v any
		if json.Unmarshal([]byte(line), &v) != nil {
			continue
		}
		for _, name := range skillCalls(v) {
			got[name] = true
		}
	}
	res.Got = sortedKeys(got)
	for _, name := range ev.ShouldNotTrigger {
		if got[name] {
			res.Unwanted = append(res.Unwanted, name)
		}
	}
	if len(res.Got) > 0 {
		res.Precision = new(float64(expectedFired(res.Want, res.Got)) / float64(len(res.Got)))
	}
	res.Pass = res.Err == "" && triggered(ev.ShouldTrigger, ev.ShouldNotTrigger, got)
	return res
}

// skillCalls walks a decoded stream-json message and returns the go-* skill
// names passed to the Skill tool, wherever the tool_use block sits.
func skillCalls(v any) []string {
	var names []string
	switch t := v.(type) {
	case map[string]any:
		if t["type"] == "tool_use" && t["name"] == "Skill" {
			if in, ok := t["input"].(map[string]any); ok {
				if s, ok := in["skill"].(string); ok {
					if name := normalizeSkill(s); name != "" {
						names = append(names, name)
					}
				}
			}
		}
		for _, child := range t {
			names = append(names, skillCalls(child)...)
		}
	case []any:
		for _, child := range t {
			names = append(names, skillCalls(child)...)
		}
	}
	return names
}

// normalizeSkill strips a plugin prefix ("golang-skills:go-http") and a
// leading slash, and drops anything that is not a go-* skill.
func normalizeSkill(s string) string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "/")
	if i := strings.LastIndex(s, ":"); i >= 0 {
		s = s[i+1:]
	}
	if !strings.HasPrefix(s, "go-") {
		return ""
	}
	return s
}

// triggered passes when every expected skill fired and none of notWant did;
// for a negative control (no expected skills) it passes only when no go-*
// skill fired at all.
func triggered(want, notWant []string, got map[string]bool) bool {
	if len(want) == 0 {
		return len(got) == 0
	}
	for _, w := range want {
		if !got[w] {
			return false
		}
	}
	for _, n := range notWant {
		if got[n] {
			return false
		}
	}
	return true
}

// expectedFired counts the skills in got that the case expected.
func expectedFired(want, got []string) int {
	n := 0
	for _, name := range got {
		if slices.Contains(want, name) {
			n++
		}
	}
	return n
}

// triggerPrecision pools precision over the trigger cases that ran without an
// error, so a case that fired five skills weighs five times one that fired
// one; nil when none fired a go-* skill.
func triggerPrecision(results []triggerResult) *float64 {
	var hit, fired int
	for _, r := range results {
		if r.Err != "" {
			continue
		}
		hit += expectedFired(r.Want, r.Got)
		fired += len(r.Got)
	}
	if fired == 0 {
		return nil
	}
	return new(float64(hit) / float64(fired))
}

// judgeSchema is the verdict shape `claude -p --json-schema` enforces; the
// result arrives in the output's structured_output field.
const judgeSchema = `{"type":"object","additionalProperties":false,"required":["results"],` +
	`"properties":{"results":{"type":"array","items":{"type":"object","additionalProperties":false,` +
	`"required":["id","pass","evidence"],"properties":{"id":{"type":"integer"},` +
	`"pass":{"type":"boolean"},"evidence":{"type":"string"}}}}}}`

// qualityToolArgs returns --tools and --allowed-tools for a quality session.
// -go-doc adds Bash to the tools but allows only go doc on it.
func qualityToolArgs(o options, tools string) []string {
	allowed := tools
	if o.goDoc {
		tools += ",Bash"
		allowed += ",Bash(go doc:*)"
	}
	return []string{"--tools", tools, "--allowed-tools", allowed}
}

// runQuality lets the model answer with read-only tools, then has a second,
// plugin-free model grade the answer against the assertions.
func runQuality(o options, root string, ev qualityEval) qualityResult {
	res := qualityResult{ID: ev.ID, Trap: ev.Trap}
	dir, err := workDir(root, ev.Files)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	defer func() { _ = os.RemoveAll(dir) }() // best-effort scratch cleanup
	tools := "Read,Glob,Grep"
	// --verbose turns the json output into the whole message array, which
	// resultText reads like the single result and skillreads counts Reads in.
	args := []string{"-p", ev.Prompt, "--output-format", "json", "--verbose", "--max-turns", "30"}
	if !o.noSkill {
		pluginDir, err := evalplugin.Copy(o.pluginRoot, dir)
		if err != nil {
			res.Err = err.Error()
			return res
		}
		tools = "Skill," + tools
		args = append(args, "--plugin-dir", pluginDir)
	}
	args = append(args, qualityToolArgs(o, tools)...)
	if o.model != "" {
		args = append(args, "--model", o.model)
	}
	out, err := claude(o, dir, args...)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	res.SkillReads = skillreads.Count(out)
	answer, cost, err := resultText(out)
	res.CostUSD = cost
	if err != nil {
		res.Err = err.Error()
		return res
	}
	res.Output = answer

	var checklist strings.Builder
	for i, a := range ev.Assertions {
		fmt.Fprintf(&checklist, "%d. %s\n", i+1, a)
	}
	judgePrompt := fmt.Sprintf(`You are grading a Go coding assistant's answer against a checklist.
Judge only what is present in the answer; do not assume unstated code.

ANSWER:
<<<
%s
>>>

CHECKLIST:
%s
Return each numbered item exactly once in checklist order. Use its number as id. Give a short quote or reason as evidence.`, answer, checklist.String())

	jargs := []string{"-p", judgePrompt, "--output-format", "json", "--json-schema", judgeSchema,
		"--max-turns", "2", "--tools", ""}
	if o.judgeModel != "" {
		jargs = append(jargs, "--model", o.judgeModel)
	}
	jout, err := claude(o, dir, jargs...)
	if err != nil {
		res.Err = "judge: " + err.Error()
		return res
	}
	var graded struct {
		IsError          bool `json:"is_error"`
		StructuredOutput struct {
			Results []struct {
				ID       int    `json:"id"`
				Pass     *bool  `json:"pass"`
				Evidence string `json:"evidence"`
			} `json:"results"`
		} `json:"structured_output"`
		TotalCostUSD float64 `json:"total_cost_usd"`
	}
	if err := json.Unmarshal(jout, &graded); err != nil {
		res.Err = fmt.Sprintf("judge: %v", err)
		return res
	}
	res.JudgeCostUSD = graded.TotalCostUSD
	if graded.IsError {
		res.Err = "judge: CLI reported a failed run"
		return res
	}
	results := graded.StructuredOutput.Results
	if len(results) == 0 || len(results) != len(ev.Assertions) {
		res.Err = fmt.Sprintf("judge: got %d results for %d assertions", len(results), len(ev.Assertions))
		return res
	}
	for i, a := range results {
		if a.ID != i+1 || a.Pass == nil || strings.TrimSpace(a.Evidence) == "" {
			res.Err = fmt.Sprintf("judge: invalid result for item %d (got id %d)", i+1, a.ID)
			return res
		}
	}
	res.Pass = true
	for i, a := range results {
		res.Assertions = append(res.Assertions, assertionResult{Assertion: ev.Assertions[i], Pass: *a.Pass, Evidence: a.Evidence})
		res.Pass = res.Pass && *a.Pass
	}
	return res
}

// claudeResult is the part of a `--output-format json` result message the
// runner reads.
type claudeResult struct {
	Type         string  `json:"type"`
	Subtype      string  `json:"subtype"`
	IsError      bool    `json:"is_error"`
	Result       string  `json:"result"`
	TotalCostUSD float64 `json:"total_cost_usd"`
}

// failed reports a session the CLI ended with an error of its own, such as a
// usage limit, whose result text is the CLI's notice, not the model's answer.
// Running out of turns is the model's outcome and is not one.
func (c claudeResult) failed() bool {
	return c.IsError && c.Subtype != "error_max_turns"
}

// resultText returns the final assistant text and the session cost from
// `--output-format json`, accepting both the single-object and the
// message-array shapes.
func resultText(out []byte) (string, float64, error) {
	var obj claudeResult
	if err := json.Unmarshal(out, &obj); err != nil || obj.Result == "" {
		var arr []claudeResult
		if json.Unmarshal(out, &arr) != nil {
			return "", 0, fmt.Errorf("no result field in claude output: %.200s", out)
		}
		i := -1
		for j, a := range slices.Backward(arr) {
			if a.Result != "" {
				i = j
				break
			}
		}
		if i < 0 {
			return "", 0, fmt.Errorf("no result field in claude output: %.200s", out)
		}
		obj = arr[i]
	}
	if obj.failed() {
		return "", obj.TotalCostUSD, fmt.Errorf("claude ended the session with an error: %.200s", obj.Result)
	}
	return obj.Result, obj.TotalCostUSD, nil
}

// streamError returns the error a stream-json session's result message
// reports, or "" when it has none.
func streamError(out []byte) string {
	for line := range strings.SplitSeq(string(out), "\n") {
		var r claudeResult
		if json.Unmarshal([]byte(line), &r) == nil && r.Type == "result" && r.failed() {
			return fmt.Sprintf("claude ended the session with an error: %.200s", r.Result)
		}
	}
	return ""
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func printTrigger(r triggerResult) {
	status := "PASS"
	if !r.Pass {
		status = "FAIL"
	}
	q := r.Query
	if len(q) > 70 {
		q = q[:67] + "..."
	}
	fmt.Printf("[%s] trigger  want=%v got=%v  %q", status, r.Want, r.Got, q)
	if len(r.Unwanted) > 0 {
		fmt.Printf("  should not trigger: %v", r.Unwanted)
	}
	if r.Precision != nil {
		fmt.Printf("  precision %.2f", *r.Precision)
	}
	if r.Err != "" {
		fmt.Printf("  error: %s", r.Err)
	}
	fmt.Println()
}

func printQuality(r qualityResult, verbose bool) {
	status := "PASS"
	if !r.Pass {
		status = "FAIL"
	}
	fmt.Printf("[%s] quality #%d rep %d", status, r.ID, r.Rep)
	if r.Err != "" {
		fmt.Printf("  error: %s", r.Err)
	}
	fmt.Println()
	if !r.Pass && r.Trap != "" {
		fmt.Printf("       trap: %s\n", r.Trap)
	}
	for _, a := range r.Assertions {
		mark := "ok  "
		if !a.Pass {
			mark = "MISS"
		}
		fmt.Printf("       %s %s — %s\n", mark, a.Assertion, a.Evidence)
	}
	if verbose && !r.Pass && r.Output != "" {
		fmt.Println("       --- output ---")
		fmt.Println(r.Output)
	}
}
