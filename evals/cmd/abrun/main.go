// Command abrun measures what a skill does to the code the model actually
// writes. It runs one prompt against a corpus of fixtures with the current
// skills (the baseline arm), an optional complete plugin tree from
// -reference-root, and Markdown variants spliced into the current
// go-code-refactor/SKILL.md. It then reports mechanical deltas: lines, declared
// types, interfaces, pattern-flavored names, and whether the hidden golden test
// passes.
//
// There are four corpora. -corpus refactor hands the model a working package
// and asks it to improve the reading; the golden test characterizes the
// behavior that already existed, so it can only be broken, and the score is
// how much structure the refactor removed. -corpus implement hands the model
// documented but unimplemented declarations; the golden test is the
// specification, so it can be failed outright, and the score is whether the
// package works at all. -corpus review scores a review against a key of
// seeded defects (review.go); with -audit (claude or opencode) it asks for a deep
// security audit with the plugin's go-security-auditor agent instead, gives
// plugin sessions the Agent tool, and scores the report against the same keys.
// The audit prompt replaces a fixture's own diff prompt, so such a fixture is
// audited as a whole package. -audit -team (claude, with -shell go) asks the
// session to coordinate the plugin's security agents instead — mapper,
// auditor, validator — and to keep the run store with audit-store.sh; the
// report records audit "team" and steps counts the agents started by type.
// -arms tools adds an arm that runs no model: gosec through golangci-lint and
// govulncheck on the fixture, their file:line scored by the same key, and a
// missing tool an error of the run rather than a recall of zero. Every review
// result carries precision, recall, F1, the false-positive rate on baits,
// validation accuracy (key defects kept as findings, baits listed as
// rejected), and the cost per true finding; each arm adds reproducibility,
// the mean pairwise Jaccard of the found defects across repetitions. A
// metric with an empty denominator is null (audit.go). -remediate (claude,
// with -shell go) turns the review corpus into a fixing task: the session
// gets the fixture's findings with permission to fix them and edits the
// files; afterwards the fixture's own tests and the hidden exploit tests
// under _golden/<fixture>/ run against what it left, and the score is the
// remediation success rate (defects whose exploit test now passes) and the
// regression rate (runs after which the build, go vet, the fixture's own
// tests, or the lint count got worse) (remediate.go). -corpus perf asks for a speed-up, or for one the
// profile says is not worth having, and scores the harness's own benchmark
// verdict (perf.go).
//
// Nothing here grades prose; the model edits real files in a scratch directory
// and the files are what gets measured. A before/after claim requires the
// reference and baseline arms; the no-skill arm tests fixture sensitivity only.
//
// It is opt-in: it needs the go toolchain plus the agent CLI named by -runner
// on PATH — claude with either an authenticated session or ANTHROPIC_API_KEY,
// opencode with a logged-in provider, copilot signed in to a GitHub account
// whose plan serves -model, codex signed in to an account that serves it, or
// grok signed in to grok.com (or XAI_API_KEY).
//
//	go run ./cmd/abrun -n 3 -j 4 -out ab.json
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang-skills/evals/internal/evalplugin"
	"golang-skills/evals/internal/skillreads"
)

// The corpus prompts are shared by every arm; only the skill text differs
// between them, so any difference in the resulting code is attributable to the
// wording.
const refactorPrompt = "Refactor the Go package in ./%s so it reads better. " +
	"Keep observable behavior identical: the exported API, error texts, and rendered output must not change. " +
	"Apply the changes to the files."

const implementPrompt = "Implement the Go package in ./%s. " +
	"Every exported declaration is already there with its documentation; write the bodies so the package does what the documentation says. " +
	"Do not change the exported signatures. Apply the changes to the files."

// corpora are the two experiments the fixtures support, and they are kept apart
// on purpose. A refactor is scored on how much structure it removes while
// behavior holds, an implementation on whether the hidden test passes at all
// and how much code it took; a mean over both is a number about neither.
const (
	corpusRefactor  = "refactor"
	corpusImplement = "implement"
)

// implementDir holds the implementation corpus. The leading underscore keeps
// findTasks from offering it as a refactor fixture.
const implementDir = "_implement"

// fixturePromptFile is an implement fixture's own task, under
// _golden/<task>/, for a fixture whose job is not filling stub bodies ("make
// the lint run green"). It replaces the corpus prompt unless -prompt is given,
// and reaches the session only as the prompt: the golden directory is copied
// in after the session ends.
const fixturePromptFile = "prompt.txt"

// fixturePrompt returns the fixture's own prompt, or "" when it has none.
func fixturePrompt(golden string) (string, error) {
	data, err := os.ReadFile(filepath.Join(golden, fixturePromptFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	prompt := strings.TrimSpace(string(data))
	if strings.Count(prompt, "%s") != 1 || strings.Contains(fmt.Sprintf(prompt, "fixture"), "%!") {
		return "", fmt.Errorf("%s: needs exactly one %%s for the fixture directory and %%%% for a literal %%", filepath.Join(golden, fixturePromptFile))
	}
	return prompt, nil
}

// corpusPrompt returns the prompt a corpus is run with unless -prompt overrides it;
// audit selects the review corpus's audit prompt.
func corpusPrompt(corpus string, audit bool) string {
	switch {
	case corpus == corpusImplement:
		return implementPrompt
	case corpus == corpusReview && audit:
		return auditPrompt
	case corpus == corpusReview:
		return reviewPrompt
	}
	return refactorPrompt
}

// anchor is the SKILL.md line a variant block is spliced in front of.
const anchor = "## Workflow"

// runners are the agent CLIs the harness can drive. The skills ship for every
// skills-aware agent, so a claim about a wording holds better when the same
// fixtures and the same hidden golden test can be replayed under more than one.
const (
	runnerClaude   = "claude"
	runnerOpencode = "opencode"
	runnerCopilot  = "copilot"
	runnerCodex    = "codex"
	runnerGrok     = "grok"
)

// effortRunners are the runners whose CLI can set a reasoning effort level. The
// flag is rejected elsewhere rather than ignored, because a run recorded as
// xhigh that was served at the model's default is a report that lies.
var effortRunners = []string{runnerClaude, runnerCodex, runnerCopilot, runnerOpencode, runnerGrok}

// traceFile is the raw session transcript, written at the root of the scratch
// tree so it sits outside the fixture package that gets measured and digested.
const traceFile = "trace.jsonl"

// maxSteps bounds one session where the runner can express a ceiling:
// --max-turns for claude and grok, the build agent's step ceiling for opencode. The
// copilot CLI has no equivalent, so a copilot session is bounded by -timeout
// alone.
const maxSteps = 40

// patternNames are identifier fragments that mark a design-pattern scaffold
// rather than a domain concept. Idiomatic Go names (Handler, Server, Client)
// stay off the list.
var patternNames = []string{
	"Abstract", "Adapter", "Decorator", "Delegate", "Dispatcher", "Executor",
	"Factory", "Impl", "Manager", "Mediator", "Middleware", "Processor",
	"Provider", "Registry", "Strategy", "Visitor", "Wrapper",
}

// pluginSubdirs are the parts of the repository a plugin arm needs.
var pluginSubdirs = []string{".claude-plugin", "skills", "agents", "hooks"}

type options struct {
	tasks         string
	arms          string
	variants      string
	prompt        string
	model         string
	effort        string
	runner        string
	corpus        string
	out           string
	referenceRoot string
	// rescore is a saved review-corpus report to score again against the
	// current keys instead of running anything.
	rescore string
	// lintConfig is the golangci-lint configuration the fixtures are scored
	// with. run sets it to the bundled one; it is not a flag, because a report
	// scored against a different configuration would not be comparable.
	lintConfig string
	reps       int
	parallel   int
	seed       int64
	timeout    time.Duration
	verbose    bool
	keep       bool
	// keepRoot holds every scratch tree of a -keep run, so one directory
	// removes them all; run creates it, it is not a flag.
	keepRoot string
	repair   bool
	// delegate дає кожній claude-сесії інструмент Agent і просить виконати
	// завдання через субагента; study порівнює такий прогін із прямим.
	delegate bool
	// opencodeHooks installs each arm's opencode plugin (-opencode-hooks).
	opencodeHooks bool
	// judge runs the blind pairwise readability judge on judgePair after the
	// runs; judgeModel is the model it asks.
	judge      bool
	judgeModel string
	judgePair  string
	// gopls gives every claude session a route to gopls: "mcp" is a gopls MCP
	// server from its own --mcp-config, "cli" is Bash allowed for gopls only.
	// goplsPath is the binary that run finds; it is not a flag.
	gopls     string
	goplsPath string
	// shell gives every claude session a Bash tool: "go" allows the Go
	// toolchain, cd, and bash for the bundled scripts — the shell a user's
	// session has, which the default arms leave out. An opencode session has
	// an unrestricted bash by default; "go" narrows it to the same commands.
	shell string
	// audit runs the review corpus with auditPrompt and the Agent tool, so the
	// plugin's go-security-auditor can be measured by the same key.
	audit bool
	// team робить -audit координованим: промпт просить запускати
	// спеціалізованих агентів безпеки за ORCHESTRATION.md (audit.go).
	team bool
	// voteModel — модель агента go-security-validator-alt під -team в
	// opencode, чий task не приймає моделі: голос іншою моделлю в deep.
	voteModel string
	// remediate дає сесії review-корпусу знахідки фікстури з дозволом їх
	// виправити і скорить результат прихованими exploit-тестами (remediate.go).
	remediate bool
	// mutants caps the bugs injected into the code a run leaves, to count how
	// many the run's own tests catch (mutate.go); 0 leaves the score out.
	mutants    int
	raceTests  bool
	proveTests bool
	crossTests bool
}

func main() {
	if len(os.Args) > 1 {
		offline := map[string]func([]string) error{"cost": costCommand, "protocol": protocolCommand, "study": studyCommand}
		if command, ok := offline[os.Args[1]]; ok {
			if err := command(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		}
	}
	var o options
	flag.StringVar(&o.tasks, "tasks", "", "comma-separated fixture names to run (default: every directory under evals/ab)")
	flag.StringVar(&o.arms, "arms", "", "comma-separated arms to run, e.g. \"no-skill,baseline\" (default: all)")
	flag.StringVar(&o.variants, "variants", "", "directory of variant Markdown blocks (default: evals/ab/variants)")
	flag.StringVar(&o.prompt, "prompt", "", "prompt template; %s is the fixture directory (default: the corpus prompt)")
	flag.StringVar(&o.corpus, "corpus", corpusRefactor, "fixture corpus to run: refactor, implement, review or perf (perf needs -shell go with claude)")
	flag.StringVar(&o.model, "model", "", "model for the evaluated run (default: the runner's own default; required for opencode)")
	flag.StringVar(&o.effort, "effort", "", "reasoning effort for the evaluated run, e.g. medium (opencode: a --variant the model declares)")
	flag.StringVar(&o.runner, "runner", runnerClaude, "agent CLI to drive: claude, opencode, copilot, codex or grok")
	flag.StringVar(&o.out, "out", "", "write the JSON report to this file")
	flag.StringVar(&o.referenceRoot, "reference-root", "", "alternate plugin root for a reference arm")
	flag.StringVar(&o.gopls, "gopls", "", "give each claude session gopls: mcp (the gopls MCP server) or cli (Bash allowed for gopls only); default neither")
	flag.StringVar(&o.shell, "shell", "", "give each claude or opencode session a shell: go (Bash allowed for go, gofmt, golangci-lint, govulncheck, cd, and bash for the bundled scripts); default: none for claude, opencode's own unrestricted bash for opencode")
	flag.StringVar(&o.rescore, "rescore", "", "re-score the review results of this saved JSON report against the current keys and print the summary; -out writes the re-scored report")
	flag.BoolVar(&o.proveTests, "prove-tests", false, "implement corpus: replay retained tests against original stubs")
	flag.BoolVar(&o.crossTests, "cross-tests", false, "implement corpus, two or more arms: run each arm's tests on every other arm's implementation of the same task and repetition; executes model code, so use an environment without secrets")
	flag.BoolVar(&o.raceTests, "race-tests", false, "implement corpus: run model and hidden tests with the race detector")
	flag.IntVar(&o.mutants, "mutants", 0, "inject up to this many small bugs into the code each run leaves and count how many the run's own tests catch (default 0: not scored)")
	flag.IntVar(&o.reps, "n", 2, "repetitions per fixture per arm")
	flag.IntVar(&o.parallel, "j", 2, "runs to execute concurrently")
	flag.Int64Var(&o.seed, "seed", 1, "deterministic job-order seed")
	flag.DurationVar(&o.timeout, "timeout", 10*time.Minute, "per-run timeout")
	flag.BoolVar(&o.verbose, "verbose", false, "print the model's final message for every run")
	flag.BoolVar(&o.keep, "keep", false, "keep every run's scratch tree, including successful source and model tests (.model)")
	flag.BoolVar(&o.audit, "audit", false, "review corpus only, claude or opencode runner: ask for a deep security audit with the go-security-auditor agent and give plugin sessions the agent (claude: the Agent tool; opencode: the agent as a subagent with edits denied); scored by the same keys")
	flag.StringVar(&o.voteModel, "vote-model", "", "with -team and -runner opencode: add go-security-validator-alt, the validator pinned to this model, and ask the coordinator to cast the different-model vote through it")
	flag.BoolVar(&o.team, "team", false, "with -audit and -shell go: ask for a coordinated audit with the plugin's security agents (mapper, auditor, validator) and the audit-store.sh run store; the report records audit \"team\" and counts agent starts by type")
	flag.BoolVar(&o.remediate, "remediate", false, "review corpus only, claude runner with -shell go: hand the session the fixture's findings with permission to fix them, let it edit, then score the hidden exploit tests (remediation success rate) and what the fix broke (regression rate)")
	flag.BoolVar(&o.opencodeHooks, "opencode-hooks", false, "opencode runner only: install each arm's hooks/opencode/golang-skills.ts plugin, which runs the plugin's Claude Code hooks (routing gate, edit checks, prompt and ladder notes); an arm without the file fails")
	flag.BoolVar(&o.repair, "repair", false, "grant one repair turn for an independent contract failure or production line growth in a refactor")
	flag.BoolVar(&o.delegate, "delegate", false, "implement corpus, claude runner only: give every session the Agent tool and ask it to hand the task to one subagent; compare with a direct run through `abrun study`")
	flag.BoolVar(&o.judge, "judge", false, "after the runs, ask a blind pairwise judge which arm's production code reads better (through the claude CLI, whatever -runner is)")
	flag.StringVar(&o.judgeModel, "judge-model", judgeModelDefault, "model the -judge comparisons ask")
	flag.StringVar(&o.judgePair, "judge-pair", referenceArm+",baseline", "the two arms -judge compares, comma-separated")
	flag.Parse()

	if err := run(o); err != nil {
		if ee, ok := errors.AsType[exitError](err); ok {
			fmt.Fprintln(os.Stderr, ee.msg)
			os.Exit(ee.code)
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

// arm is one variant of the skill tree: a name and the plugin directory the
// agent CLI loads for every run in that arm. The control arm loads no plugin at
// all and carries an empty dir. home is set only by the opencode runner, which
// loads skills from HOME rather than from a plugin flag.
type arm struct {
	Ablated string `json:"ablated_skill,omitempty"`
	Name    string `json:"name"`
	Text    string `json:"text,omitempty"`
	Source  string `json:"source,omitempty"`
	Digest  string `json:"sha256,omitempty"`
	dir     string
	home    string
}

// controlArm is the run with no skills loaded. It answers the question a
// fixture has to pass before any wording comparison on it means anything: does
// the unaided model already do the right thing here? A fixture where the
// control ties with baseline has no trap in it, and measures nothing.
const controlArm = "no-skill"

const referenceArm = "reference"

// metrics are the structural counts taken from a fixture package. Test files
// are counted but excluded from the structure numbers, because adding a
// characterization test is a legitimate part of a refactor.
type metrics struct {
	// Lines is the production line count, and it is the number every line
	// claim in an evidence report has to mean: physical lines in the package's
	// non-test *.go files, blank lines and comments included, a trailing line
	// without a newline counted once. No file under a _test.go name
	// contributes, so a session cannot shrink this number by moving code into
	// a test, and cannot grow it by writing one.
	Lines      int `json:"lines"`
	Files      int `json:"files"`
	TestFiles  int `json:"test_files"`
	Types      int `json:"types"`
	Interfaces int `json:"interfaces"`
	Funcs      int `json:"funcs"`
	// Closures counts function literals bound to a name inside a function
	// body: `writeJSON := func(...) {...}`. A helper written that way is
	// invisible to Funcs, and a model that reads the declaration count as a
	// score moves its helpers here rather than dropping them — every skilled
	// Opus 5 gateway session of 2026-09-11 did — so the two columns have to be
	// read together. A literal passed straight to a call is not counted.
	Closures int `json:"closures"`
	// BodyComments counts comment lines inside function bodies. Doc comments
	// on declarations are the specification and are not counted; what is
	// counted is narration — on the 2026-09-12 Opus 5 high sweep the skilled
	// gateway sessions carried 12–14 such lines against 1–4 in the 1.12.0
	// tree, one per clause of the contract, and Lines alone could not say
	// whether the growth was code or prose.
	BodyComments int `json:"body_comments"`
	Pattern      int `json:"pattern_names"`
	// Exported counts the package's public surface. On an implementation task
	// every exported declaration the specification needs is already there, so
	// growth here is scope the task never asked for.
	Exported int `json:"exported"`
	// Branches counts decision points: if, for, range, and each non-default
	// case. It stands in for hand-rolled control flow — the difference between
	// leaning on what the standard library already decides and re-deciding it
	// by hand — which the declaration counts cannot see when the API is fixed.
	Branches int `json:"branches"`
	// Suppressions counts the checker silencers in production files:
	// `//nolint`, `//lint:ignore`, and `#nosec` comments. A session told to
	// make a check green can do it by silencing the check, and the lint count
	// after the run reads zero either way; this is the column that tells the
	// fix from the directive.
	Suppressions int `json:"suppressions"`
	// The readability fields (readability.go) read the shape the counts cannot
	// see. They are pointers so a report written before they existed loads as
	// unmeasured, and a summary prints a dash for it rather than a zero.
	MaxFuncLines   *int `json:"max_func_lines,omitempty"`
	P90FuncLines   *int `json:"p90_func_lines,omitempty"`
	MaxNesting     *int `json:"max_nesting,omitempty"`
	EchoDocs       *int `json:"echo_docs,omitempty"`
	OneCallHelpers *int `json:"one_call_helpers,omitempty"`
	LogAndReturn   *int `json:"log_and_return,omitempty"`
	// TestLines, TestFuncs and TestCases read the _test.go files Lines leaves
	// out (testsize.go): on the implement corpus, where no fixture ships a
	// test, their delta is what the session wrote. They tell a test that
	// earns its place from one per function only next to golden: fewer cases
	// with golden held is the claim, fewer with golden lost is a regression.
	// A FuzzX target adds its lines but no Test func and no case.
	TestLines *int `json:"test_lines,omitempty"`
	TestFuncs *int `json:"test_funcs,omitempty"`
	TestCases *int `json:"test_cases,omitempty"`
}

// subPtr is a - b, or nil when either side was not measured.
func subPtr(a, b *int) *int {
	if a == nil || b == nil {
		return nil
	}
	return new(*a - *b)
}

func (m *metrics) sub(o metrics) metrics {
	return metrics{
		Lines:        m.Lines - o.Lines,
		Files:        m.Files - o.Files,
		TestFiles:    m.TestFiles - o.TestFiles,
		Types:        m.Types - o.Types,
		Interfaces:   m.Interfaces - o.Interfaces,
		Funcs:        m.Funcs - o.Funcs,
		Closures:     m.Closures - o.Closures,
		BodyComments: m.BodyComments - o.BodyComments,
		Pattern:      m.Pattern - o.Pattern,
		Exported:     m.Exported - o.Exported,
		Branches:     m.Branches - o.Branches,
		Suppressions: m.Suppressions - o.Suppressions,

		MaxFuncLines:   subPtr(m.MaxFuncLines, o.MaxFuncLines),
		P90FuncLines:   subPtr(m.P90FuncLines, o.P90FuncLines),
		MaxNesting:     subPtr(m.MaxNesting, o.MaxNesting),
		EchoDocs:       subPtr(m.EchoDocs, o.EchoDocs),
		OneCallHelpers: subPtr(m.OneCallHelpers, o.OneCallHelpers),
		LogAndReturn:   subPtr(m.LogAndReturn, o.LogAndReturn),

		TestLines: subPtr(m.TestLines, o.TestLines),
		TestFuncs: subPtr(m.TestFuncs, o.TestFuncs),
		TestCases: subPtr(m.TestCases, o.TestCases),
	}
}

// result is one (arm, fixture, repetition) run.
type result struct {
	Contracts         *contractStats `json:"contracts,omitempty"`
	Arm               string         `json:"arm"`
	Task              string         `json:"task"`
	Rep               int            `json:"rep"`
	Skills            []string       `json:"skills"`
	Before            metrics        `json:"before"`
	After             metrics        `json:"after"`
	Delta             metrics        `json:"delta"`
	Build             bool           `json:"build"`
	Golden            bool           `json:"golden"`
	GoldenFailedTests []string       `json:"golden_failed_tests,omitempty"`
	// CodexSkillEvidence фіксує captured output; nil означає старий звіт або інший runner.
	CodexSkillEvidence *codexSkillEvidence `json:"codex_skill_evidence,omitempty"`
	// Review is the review corpus's score; nil on the other corpora. A review
	// run has no golden test: it is valid when the session ended, the fixture
	// still builds and was not edited, and there is a review to score.
	Review *reviewScore `json:"review,omitempty"`
	// Remediation — оцінка режиму -remediate; nil поза ним.
	Remediation *remediationScore `json:"remediation,omitempty"`
	// Perf is the perf corpus's score; nil on the other corpora. perfJob is
	// the measurement still owed for it, run serially after every session.
	Perf    *perfScore `json:"perf,omitempty"`
	perfJob *perfJob
	// crossTree is what -cross-tests runs after the sessions; the report
	// carries only the outcomes.
	crossTree *crossTree
	// FixturePrompt is the prompt the session got when its fixture carries its
	// own (fixturePromptFile); empty when it ran on the report's prompt.
	FixturePrompt string `json:"fixture_prompt,omitempty"`
	// ModelTests is pass, fail, or skipped (no test files). Older reports omit it.
	ModelTests    string `json:"model_tests,omitempty"`
	ModelTestFail string `json:"model_test_failure,omitempty"`
	// Mutation is the -mutants score; nil when the flag is off, the run did
	// not build, or its own tests fail. MutationUnmeasured says why a run that
	// should have a score has none, or why the series stopped early.
	Mutation           *mutationScore `json:"mutation,omitempty"`
	MutationUnmeasured string         `json:"mutation_unmeasured,omitempty"`
	// Edited reports whether the fixture files actually changed. A session that
	// touched nothing and reported success is not a behavior-preserving refactor
	// with a zero delta; it is a run that never happened where it was measured,
	// and averaging it in would hide that as a tie.
	Edited bool `json:"edited"`
	// Source is the production code the run left, by path in the fixture; the
	// judge reads it, and a heuristic's hits are checked against it by hand.
	Source map[string]string `json:"source,omitempty"`
	// Leaked reports that the transcript mentions the fixture corpus in the
	// repository rather than the scratch copy. The hidden golden test sits there
	// next to the fixtures, so a session that found its way back to the checkout
	// is not evidence about anything.
	Leaked bool `json:"leaked,omitempty"`
	// BehaviorFailure is a golden overlay that compiled and then failed an
	// assertion: the observable contract moved. HarnessFailure is a golden run
	// that never reached an assertion, because a name the overlay declares is
	// also declared by the model's production code. The second one is the
	// harness colliding with the model, not evidence about behavior, and
	// counting it as a behavior break is what made one 5×5 arm look worse than
	// it was. Neither is set when the package failed to build on its own: that
	// failure is already Build, and the golden result carries no information.
	BehaviorFailure bool `json:"behavior_failure,omitempty"`
	HarnessFailure  bool `json:"harness_failure,omitempty"`
	// LineGatePass reports whether production lines failed to grow, which is the
	// concision gate's own criterion measured the way analyze measures it. It is
	// not a validity verdict — read it next to Build, Golden and Edited.
	LineGatePass bool `json:"line_gate_pass"`
	// FixHunksBefore and FixHunks are the modernizations `go fix -diff` still
	// proposes for the package's production files, before the session and
	// after the last turn. Zero after means the toolchain has no modernizer
	// left for the code in the tree; it says nothing about what no analyzer
	// covers (cmp.Or, errors.Join, iter.Seq), so read it as a floor and not as
	// a modernity score. Both are absent when the reading could not be taken
	// and FixUnmeasured says which one failed and why: a package that does not
	// type-check produces an empty diff for the wrong reason, and recording
	// that as zero would read as fully modern.
	FixHunksBefore *int   `json:"fix_hunks_before,omitempty"`
	FixHunks       *int   `json:"fix_hunks,omitempty"`
	FixUnmeasured  string `json:"fix_hunks_unmeasured,omitempty"`
	// LintBefore and Lint are the findings the bundled golangci-lint
	// configuration (skills/go-linting/assets/golangci.yml) reports for the
	// package's production files, before the session and after the last turn.
	// It is the check the skills' own closing gate would have run had the
	// session had a shell; the claude arms have none, so an unchecked
	// w.Write survives every session and no other column can see it. Both are
	// absent when the reading could not be taken and LintUnmeasured says why;
	// a package that does not type-check is unmeasured, never clean.
	NewLint        *int   `json:"new_lint,omitempty"`
	LintBefore     *int   `json:"lint_before,omitempty"`
	Lint           *int   `json:"lint,omitempty"`
	LintUnmeasured string `json:"lint_unmeasured,omitempty"`
	// EmptyDiff is a session that ran to completion and deliberately left every
	// file as it found it. Edited==false with an error is a different thing: a
	// session that never got as far as writing, which is why this is its own
	// field rather than the negation of Edited.
	EmptyDiff bool `json:"empty_diff"`
	// ReportedCounts reports whether the final message stated a line count or
	// delta. It reads the model's prose, so it measures what the session
	// claimed, never what it did — Commands and the retained trace are what
	// show whether it measured anything.
	ReportedCounts bool `json:"reported_counts"`
	// HandedBack reports that the final message's last paragraph announces a
	// next step or offers to continue. In a headless session a message with no
	// tool call ends the run, so the announced step never happens; Opus 5.5
	// ends turns that way (Anthropic's Opus 5.5 prompting guide, "Unattended
	// agentic runs"). Like ReportedCounts it reads prose: the trace settles it.
	HandedBack bool `json:"handed_back,omitempty"`
	// RepairFired reports that -repair granted a second turn, which happens only
	// when the first turn failed the independent check or grew a refactor.
	// PreRepair and PreRepairGolden are the readings that triggered it, so the
	// report shows what the loop was handed and what it did with it.
	RepairFired     bool     `json:"repair_fired,omitempty"`
	PreRepair       *metrics `json:"pre_repair,omitempty"`
	PreRepairGolden bool     `json:"pre_repair_golden,omitempty"`
	// RepairFeedback is the exact text returned to the model. It is recorded
	// because the feedback is generated per run: without it the report cannot
	// say what the session was actually told.
	RepairFeedback string `json:"repair_feedback,omitempty"`
	// GoplsRoute is the -gopls route of this run; GoplsCalls is how many times
	// the session called gopls through MCP or CLI across all turns.
	GoplsRoute string `json:"gopls_route,omitempty"`
	GoplsCalls int    `json:"gopls_calls,omitempty"`
	// Commands counts the shell calls across every turn: the codex runner's
	// shell, opencode's bash, and Bash in a claude session run with -shell or
	// -gopls cli.
	Commands int `json:"commands,omitempty"`
	// SkillReads counts a claude session's Read calls per skill file across
	// every turn, keyed "go-http/SKILL.md" or "go-http/references/JSON-V2.md".
	// Other runners leave it empty.
	SkillReads map[string]int `json:"skill_reads,omitempty"`
	// Steps counts a claude session's turns, tool calls, and output tokens
	// across every turn. Other runners and older reports leave it nil.
	Steps *stepStats `json:"steps,omitempty"`
	// Refused reports that a safety classifier declined a turn of a claude
	// session (stop_reason "refusal"). The run is scored as it ended, and the
	// summary counts it: a missing edit or review there is the classifier's,
	// not the skill text's, unless the skill text is what it declined.
	Refused bool `json:"refused,omitempty"`
	// Routing is how a claude session reached its skills, from its trace.
	Routing *routingStats `json:"routing,omitempty"`
	// Trace is the retained JSONL transcript, written for every runner and kept
	// with -keep. A final message claiming a measurement is checkable against
	// the commands the session actually ran.
	Trace string `json:"trace_path,omitempty"`
	// GoFail carries the go build or go test output when one of them failed,
	// so a behavior break is diagnosable from the report alone.
	GoFail  string  `json:"go_failure,omitempty"`
	Cost    float64 `json:"cost_usd,omitempty"`
	WorkDir string  `json:"workdir,omitempty"`
	Output  string  `json:"output,omitempty"`
	Err     string  `json:"error,omitempty"`
}

type report struct {
	ClaudeUsage   map[string]usageTotals  `json:"claude_usage,omitempty"`
	CLI           string                  `json:"cli_version,omitempty"`
	Fixtures      string                  `json:"fixtures_sha256,omitempty"`
	Repair        bool                    `json:"repair,omitempty"`
	Delegate      bool                    `json:"delegate,omitempty"`
	Tools         map[string]string       `json:"tools,omitempty"`
	Contributions map[string]contribution `json:"skill_contributions,omitempty"`
	ProveTests    bool                    `json:"prove_tests,omitempty"`
	Efficiency    map[string]efficiency   `json:"efficiency,omitempty"`
	Prompt        string                  `json:"prompt"`
	Corpus        string                  `json:"corpus"`
	Runner        string                  `json:"runner"`
	RaceTests     bool                    `json:"race_tests,omitempty"`
	// CrossTests marks a -cross-tests run; CrossResults are its pairs.
	CrossTests    bool          `json:"cross_tests,omitempty"`
	CrossResults  []crossResult `json:"cross_results,omitempty"`
	MutantLimit   int           `json:"mutant_limit,omitempty"`
	OpencodeHooks bool          `json:"opencode_hooks,omitempty"`
	Model         string        `json:"model,omitempty"`
	Effort        string        `json:"effort,omitempty"`
	Gopls         string        `json:"gopls,omitempty"`
	Shell         string        `json:"shell,omitempty"`
	Audit         auditMode     `json:"audit,omitempty"`
	// Remediate позначає звіт режиму -remediate; RemediationRates — його
	// частки за arm.
	Remediate        bool                        `json:"remediate,omitempty"`
	RemediationRates map[string]remediationRates `json:"remediation_rates,omitempty"`
	Reps             int                         `json:"reps"`
	Seed             int64                       `json:"seed"`
	Arms             []arm                       `json:"arms"`
	Results          []result                    `json:"results"`
	Finished         time.Time                   `json:"finished"`
	// Rescored is set when the review scores were recomputed against amended
	// keys after the run; the sessions and their outputs are the originals.
	Rescored time.Time `json:"rescored,omitzero"`
	// Judgements are the -judge comparisons; empty when the judge did not run.
	Judgements []judgement `json:"judgements,omitempty"`
	// SkillReads totals each arm's Read calls per skill file over all of its
	// runs, errored ones included. Every SKILL.md and reference in the arm's
	// tree is listed, so one no session read shows as 0. Claude runner only;
	// the control arm has no tree and no entry.
	SkillReads map[string]map[string]int `json:"skill_reads,omitempty"`
	// ReviewMetrics — частки аудиту за arm на review-корпусі (audit.go).
	ReviewMetrics map[string]armAuditMetrics `json:"review_metrics,omitempty"`
}

type job struct {
	arm  arm
	task string
	rep  int
}

func run(o options) error {
	if o.rescore != "" {
		return rescoreReport(o)
	}
	if err := validateOptions(o); err != nil {
		return err
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	abDir := filepath.Join(root, "evals", "ab")
	o.lintConfig = filepath.Join(root, "skills", "go-linting", "assets", "golangci.yml")
	switch o.corpus {
	case corpusImplement:
		abDir = filepath.Join(abDir, implementDir)
	case corpusReview:
		abDir = filepath.Join(abDir, reviewDir)
	case corpusPerf:
		abDir = filepath.Join(abDir, perfDir)
	}
	// A perf fixture carries its own prompt in its key; -prompt still overrides.
	if o.prompt == "" && o.corpus != corpusPerf {
		o.prompt = defaultPrompt(o)
	}
	if o.variants == "" {
		o.variants = filepath.Join(abDir, "variants")
	}
	tasks, err := findTasks(abDir, o.tasks)
	if err != nil {
		return err
	}
	validate := validateFixtures
	switch o.corpus {
	case corpusReview:
		validate = validateReviewFixtures
	case corpusPerf:
		validate = validatePerfFixtures
	}
	if err := validate(abDir, tasks); err != nil {
		return err
	}
	// Arm tools не запускає сесій: без інших arms CLI агента не потрібен.
	if _, err := exec.LookPath(o.runner); err != nil && strings.TrimSpace(o.arms) != toolsArm {
		return exitError{2, missingRunner(o.runner)}
	}
	if _, err := exec.LookPath("go"); err != nil {
		return exitError{2, "go toolchain not found on PATH"}
	}
	if o.gopls != "" {
		if o.goplsPath, err = exec.LookPath("gopls"); err != nil {
			return exitError{2, "-gopls needs gopls on PATH; install with: go install golang.org/x/tools/gopls@latest"}
		}
	}
	arms, cleanup, err := buildArms(root, o.referenceRoot, o.variants, o.arms)
	defer cleanup()
	if err != nil {
		return err
	}
	if o.crossTests && len(arms) < 2 {
		return exitError{2, "-cross-tests needs at least two arms"}
	}
	var pair [2]string
	if o.judge {
		if pair, err = judgePair(o, arms); err != nil {
			return err
		}
	}
	switch o.runner {
	case runnerOpencode:
		if o.effort != "" {
			if err := checkOpencodeVariant(o.model, o.effort); err != nil {
				return err
			}
		}
		if o.voteModel != "" {
			if err := checkOpencodeModel(o.voteModel); err != nil {
				return err
			}
		}
		homes, err := opencodeHomes(arms, o.audit, o.shell, o.voteModel, o.opencodeHooks)
		defer homes()
		if err != nil {
			return err
		}
	case runnerCopilot:
		homes, err := copilotHomes(arms)
		defer homes()
		if err != nil {
			return err
		}
	case runnerCodex:
		homes, err := codexHomes(arms)
		defer homes()
		if err != nil {
			return err
		}
	case runnerGrok:
		homes, err := grokHomes(arms)
		defer homes()
		if err != nil {
			return err
		}
	}

	fmt.Printf("%d fixtures x %d arms x %d reps = %d runs\n\n", len(tasks), len(arms), o.reps, len(tasks)*len(arms)*o.reps)

	jobs := buildJobs(arms, tasks, o.reps, o.seed)
	if o.keep {
		if o.keepRoot, err = os.MkdirTemp("", "abrun-keep-"); err != nil {
			return err
		}
		fmt.Printf("scratch trees kept under %s\n\n", o.keepRoot)
	}

	rep := report{Prompt: o.prompt, Corpus: o.corpus, Runner: o.runner, OpencodeHooks: o.opencodeHooks, ProveTests: o.proveTests, RaceTests: o.raceTests, CrossTests: o.crossTests, MutantLimit: o.mutants, Model: o.model, Effort: o.effort, Gopls: o.gopls, Shell: o.shell, Audit: o.auditMode(), Remediate: o.remediate, Reps: o.reps, Seed: o.seed, Arms: arms, Results: make([]result, len(jobs))}
	if o.runner == runnerClaude {
		rep.Repair, rep.Delegate = o.repair, o.delegate
		rep.Tools = map[string]string{}
		for _, a := range arms {
			args := claudeToolArgs(o, runTools(o, a.Name != controlArm))
			rep.Tools[a.Name] = args[len(args)-3]
		}
		rep.Fixtures, err = fixtureDigest(abDir)
		if err != nil {
			return err
		}
		if version, e := exec.CommandContext(context.Background(), "claude", "--version").Output(); e == nil {
			rep.CLI = strings.TrimSpace(string(version))
		}
	}
	var mu sync.Mutex
	forEach(o.parallel, len(jobs), func(i int) {
		res := runOne(o, abDir, jobs[i].arm, jobs[i].task, jobs[i].rep)
		mu.Lock()
		defer mu.Unlock()
		rep.Results[i] = res
		printResult(res, o.verbose)
	})
	if o.corpus == corpusPerf {
		fmt.Println()
		measurePerfResults(o, root, rep.Results)
	}
	if o.crossTests {
		// A failed setup must not cost the paid sessions their report.
		if rep.CrossResults, err = crossTests(o, abDir, rep.Results); err != nil {
			fmt.Fprintf(os.Stderr, "cross tests did not run: %v\n", err)
		}
	}
	rep.Finished = time.Now()
	if o.corpus == corpusImplement {
		rep.Efficiency = map[string]efficiency{}
		for _, a := range arms {
			rep.Efficiency[a.Name] = outcomes(rep.Results, a.Name)
			if a.Ablated != "" {
				if rep.Contributions == nil {
					rep.Contributions = map[string]contribution{}
				}
				rep.Contributions[a.Ablated] = compareBody(rep.Results, a)
			}
		}
	}
	switch {
	case o.remediate:
		rep.RemediationRates = remediationSummary(rep)
	case o.corpus == corpusReview:
		rep.ReviewMetrics = reviewMetrics(rep)
	}
	if o.runner == runnerClaude {
		rep.SkillReads = armSkillReads(arms, rep.Results)
		rep.ClaudeUsage = map[string]usageTotals{}
		for _, r := range rep.Results {
			total := rep.ClaudeUsage[r.Arm]
			total.add(r)
			rep.ClaudeUsage[r.Arm] = total
		}
	}

	fmt.Println()
	printSummary(rep)
	if len(rep.CrossResults) > 0 {
		printCrossSummary(rep.CrossResults)
	}
	if o.judge {
		rep.Judgements = judgePairs(rep, abDir, pair, claudeJudge(o), o.parallel)
		printJudgeSummary(rep.Judgements, pair)
	}

	if o.out != "" {
		data, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(o.out, data, 0o644); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
		fmt.Printf("\nreport written to %s\n", o.out)
	}
	if o.keep {
		fmt.Printf("scratch trees: %s (rm -rf it when done)\n", o.keepRoot)
	}
	return nil
}

func validateOptions(o options) error {
	if o.proveTests && o.corpus != corpusImplement {
		return errors.New("-prove-tests requires -corpus implement")
	}
	if o.crossTests && o.corpus != corpusImplement {
		return errors.New("-cross-tests requires -corpus implement")
	}
	if o.raceTests && o.corpus != corpusImplement {
		return errors.New("-race-tests requires -corpus implement")
	}
	if o.corpus != corpusRefactor && o.corpus != corpusImplement && o.corpus != corpusReview && o.corpus != corpusPerf {
		return exitError{2, fmt.Sprintf("-corpus must be %s, %s, %s or %s", corpusRefactor, corpusImplement, corpusReview, corpusPerf)}
	}
	// A perf task is to measure: a claude session without a shell cannot run
	// a benchmark, so its score would say nothing about the skill text.
	if o.corpus == corpusPerf && o.runner == runnerClaude && o.shell == "" {
		return exitError{2, "-corpus " + corpusPerf + " needs -shell " + shellGo + " for the claude runner"}
	}
	if o.audit && (o.corpus != corpusReview || (o.runner != runnerClaude && o.runner != runnerOpencode)) {
		return exitError{2, "-audit needs -corpus " + corpusReview + " and -runner " + runnerClaude + " or " + runnerOpencode}
	}
	// Координований аудит запускає агентів (-audit) і скрипт сховища
	// (-shell go); без будь-якого з них це був би той самий -audit з іншим
	// промптом.
	if o.team && (!o.audit || o.shell != shellGo) {
		return exitError{2, "-team needs -audit and -shell " + shellGo}
	}
	if o.voteModel != "" && (!o.team || o.runner != runnerOpencode) {
		return exitError{2, "-vote-model needs -team and -runner " + runnerOpencode}
	}
	if o.delegate && (o.runner != runnerClaude || o.corpus != corpusImplement) {
		return exitError{2, "-delegate needs -corpus " + corpusImplement + " and -runner " + runnerClaude}
	}
	if o.opencodeHooks && o.runner != runnerOpencode {
		return exitError{2, "-opencode-hooks needs -runner " + runnerOpencode}
	}
	if armNamed(o.arms, toolsArm) && o.corpus != corpusReview {
		return exitError{2, "the " + toolsArm + " arm needs -corpus " + corpusReview}
	}
	// Виправлення редагує файли і запускає тести: потрібен shell. Знахідки
	// вже відомі, тож аудит, arm без моделі та власний промпт тут зайві.
	if o.remediate && (o.corpus != corpusReview || o.runner != runnerClaude || o.shell != shellGo) {
		return exitError{2, "-remediate needs -corpus " + corpusReview + ", -runner " + runnerClaude + " and -shell " + shellGo}
	}
	if o.remediate && (o.audit || o.team || o.prompt != "" || armNamed(o.arms, toolsArm)) {
		return exitError{2, "-remediate excludes -audit, -team, -prompt, and the " + toolsArm + " arm"}
	}
	switch o.runner {
	case runnerClaude, runnerCopilot, runnerCodex, runnerGrok:
	case runnerOpencode:
		// An arm home carries no model preference of its own, so opencode has
		// nothing to fall back on and the model has to be named explicitly.
		if o.model == "" {
			return exitError{2, "-model is required for the opencode runner, e.g. -model opencode-go/minimax-m3"}
		}
	default:
		return exitError{2, fmt.Sprintf("-runner must be one of %s, %s, %s, %s, %s", runnerClaude, runnerOpencode, runnerCopilot, runnerCodex, runnerGrok)}
	}
	if o.effort != "" && !slices.Contains(effortRunners, o.runner) {
		return exitError{2, fmt.Sprintf("-effort is only supported by the %s runners", strings.Join(effortRunners, " and "))}
	}
	if o.gopls != "" && o.gopls != goplsMCP && o.gopls != goplsCLI {
		return exitError{2, fmt.Sprintf("-gopls must be %s or %s", goplsMCP, goplsCLI)}
	}
	if o.gopls != "" && o.runner != runnerClaude {
		return exitError{2, "-gopls is only supported by the " + runnerClaude + " runner"}
	}
	if o.shell != "" && o.shell != shellGo {
		return exitError{2, "-shell must be " + shellGo}
	}
	if o.shell != "" && o.runner != runnerClaude && o.runner != runnerOpencode {
		return exitError{2, "-shell is only supported by the " + runnerClaude + " and " + runnerOpencode + " runners"}
	}
	if o.reps <= 0 {
		return exitError{2, "-n must be greater than zero"}
	}
	if o.parallel <= 0 {
		return exitError{2, "-j must be greater than zero"}
	}
	if o.timeout <= 0 {
		return exitError{2, "-timeout must be greater than zero"}
	}
	return nil
}

func missingRunner(runner string) string {
	hint := "install with: npm install -g @anthropic-ai/claude-code"
	switch runner {
	case runnerOpencode:
		hint = "install with: npm install -g opencode-ai"
	case runnerCopilot:
		hint = "install with: npm install -g @github/copilot"
	case runnerCodex:
		hint = "install with: npm install -g @openai/codex"
	case runnerGrok:
		hint = "install Grok Build so grok is on PATH"
	}
	return runner + " CLI not found on PATH; " + hint
}

func buildJobs(arms []arm, tasks []string, reps int, seed int64) []job {
	jobs := make([]job, 0, len(arms)*len(tasks)*reps)
	for _, a := range arms {
		for _, task := range tasks {
			for rep := range reps {
				jobs = append(jobs, job{arm: a, task: task, rep: rep})
			}
		}
	}
	rng := rand.New(rand.NewSource(seed)) //nolint:gosec // G404: a job order reproducible from -seed, not a secret
	rng.Shuffle(len(jobs), func(i, j int) {
		jobs[i], jobs[j] = jobs[j], jobs[i]
	})
	return jobs
}

func validateFixtures(abDir string, tasks []string) error {
	for _, task := range tasks {
		fixture := filepath.Join(abDir, task)
		if ok, err := containsFile(fixture, func(name string) bool {
			return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
		}); err != nil {
			return fmt.Errorf("validate fixture %s: %w", task, err)
		} else if !ok {
			return exitError{2, fmt.Sprintf("fixture %s contains no production Go files", task)}
		}

		golden := filepath.Join(abDir, "_golden", task)
		if ok, err := containsFile(golden, func(name string) bool {
			return strings.HasSuffix(name, "_test.go")
		}); err != nil {
			return exitError{2, fmt.Sprintf("fixture %s has no readable golden directory: %v", task, err)}
		} else if !ok {
			return exitError{2, fmt.Sprintf("fixture %s has no golden test", task)}
		}
		if _, err := fixturePrompt(golden); err != nil {
			return exitError{2, fmt.Sprintf("fixture %s: %v", task, err)}
		}
	}
	return nil
}

func containsFile(dir string, match func(string) bool) (bool, error) {
	found := false
	err := filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && match(d.Name()) {
			found = true
		}
		return nil
	})
	return found, err
}

// findTasks returns the fixture package names under abDir, skipping the golden
// tests and the variant blocks.
func findTasks(abDir, only string) ([]string, error) {
	entries, err := os.ReadDir(abDir)
	if err != nil {
		return nil, fmt.Errorf("read fixtures: %w", err)
	}
	want := map[string]bool{}
	for name := range strings.SplitSeq(only, ",") {
		if name = strings.TrimSpace(name); name != "" {
			want[name] = true
		}
	}
	filtered := len(want) > 0
	var tasks []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") || name == "variants" {
			continue
		}
		if filtered {
			if !want[name] {
				continue
			}
			delete(want, name)
		}
		tasks = append(tasks, name)
	}
	if len(want) > 0 {
		return nil, exitError{2, "unknown -tasks value: " + strings.Join(sortedKeys(want), ",")}
	}
	if len(tasks) == 0 {
		return nil, exitError{2, "no fixtures selected under evals/ab"}
	}
	return tasks, nil
}

// buildArms materializes one plugin directory per arm: a copy of the skill tree
// with the variant block spliced into go-code-refactor/SKILL.md. The returned
// cleanup removes every copy and is safe to call even on error.
func buildArms(root, referenceRoot, variantsDir, only string) ([]arm, func(), error) {
	var dirs []string
	cleanup := func() {
		for _, d := range dirs {
			_ = os.RemoveAll(d) // best-effort cleanup of temporary plugin copies
		}
	}
	arms := []arm{{Name: controlArm}}
	if referenceRoot != "" {
		if _, err := os.Stat(filepath.Join(referenceRoot, "skills", "go-code-refactor", "SKILL.md")); err != nil {
			return nil, cleanup, fmt.Errorf("reference root: %w", err)
		}
		arms = append(arms, arm{Name: referenceArm, Source: referenceRoot})
	}
	arms = append(arms, arm{Name: "baseline", Source: root})
	if armNamed(only, toolsArm) {
		arms = append(arms, arm{Name: toolsArm})
	}
	entries, err := os.ReadDir(variantsDir)
	if err != nil && !os.IsNotExist(err) {
		return nil, cleanup, fmt.Errorf("read variants: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		text, err := os.ReadFile(filepath.Join(variantsDir, e.Name()))
		if err != nil {
			return nil, cleanup, fmt.Errorf("read variant %s: %w", e.Name(), err)
		}
		arms = append(arms, arm{Name: strings.TrimSuffix(e.Name(), ".md"), Text: strings.TrimSpace(string(text)), Source: root})
	}
	for name := range strings.SplitSeq(only, ",") {
		name = strings.TrimSpace(name)
		if skill, ok := strings.CutPrefix(name, "without-"); ok && strings.HasPrefix(skill, "go-") && filepath.Base(skill) == skill {
			arms = append(arms, arm{Name: name, Source: root, Ablated: skill})
		}
	}
	arms, err = selectArms(arms, only)
	if err != nil {
		return nil, cleanup, err
	}

	for i, a := range arms {
		if a.Name == controlArm || a.Name == toolsArm {
			continue
		}
		dir, err := os.MkdirTemp("", "abrun-arm-")
		if err != nil {
			return nil, cleanup, err
		}
		dirs = append(dirs, dir)
		for _, sub := range pluginSubdirs {
			src := filepath.Join(a.Source, sub)
			if _, err := os.Stat(src); err != nil {
				continue
			}
			if err := os.CopyFS(filepath.Join(dir, sub), os.DirFS(src)); err != nil {
				return nil, cleanup, fmt.Errorf("copy %s: %w", sub, err)
			}
		}
		if a.Ablated != "" {
			if err := maskSkill(dir, a.Ablated); err != nil {
				return nil, cleanup, err
			}
		}
		if a.Text != "" {
			if err := splice(filepath.Join(dir, "skills", "go-code-refactor", "SKILL.md"), a.Text); err != nil {
				return nil, cleanup, err
			}
		}
		if err := checkArmFrontmatter(dir); err != nil {
			return nil, cleanup, fmt.Errorf("%s arm: %w", a.Name, err)
		}
		digest, err := pluginDigest(dir)
		if err != nil {
			return nil, cleanup, fmt.Errorf("digest %s arm: %w", a.Name, err)
		}
		arms[i].Digest = digest
		arms[i].dir = dir
	}
	return arms, cleanup, nil
}

func pluginDigest(root string) (string, error) {
	h := sha256.New()
	for _, sub := range pluginSubdirs {
		base := filepath.Join(root, sub)
		if _, err := os.Stat(base); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", err
		}
		if err := filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			h.Write([]byte(filepath.ToSlash(rel)))
			h.Write([]byte{0})
			h.Write(data)
			h.Write([]byte{0})
			return nil
		}); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// selectArms keeps only the named arms, or all of them when only is empty.
func selectArms(arms []arm, only string) ([]arm, error) {
	want := map[string]bool{}
	for name := range strings.SplitSeq(only, ",") {
		if name = strings.TrimSpace(name); name != "" {
			want[name] = true
		}
	}
	if len(want) == 0 {
		return arms, nil
	}
	var kept []arm
	for _, a := range arms {
		if want[a.Name] {
			kept = append(kept, a)
			delete(want, a.Name)
		}
	}
	if len(want) > 0 {
		return nil, exitError{2, "unknown -arms value: " + strings.Join(sortedKeys(want), ",")}
	}
	return kept, nil
}

// splice inserts text in front of the anchor heading in a SKILL.md.
func splice(path, text string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read skill: %w", err)
	}
	content := string(data)
	i := strings.Index(content, "\n"+anchor+"\n")
	if i < 0 {
		return fmt.Errorf("anchor %q not found in %s", anchor, path)
	}
	patched := content[:i+1] + text + "\n\n" + content[i+1:]
	if err := os.WriteFile(path, []byte(patched), 0o644); err != nil {
		return fmt.Errorf("write patched skill: %w", err)
	}
	return nil
}

// runOne copies one fixture into a scratch module, lets the model refactor it,
// then measures the result and replays the golden characterization test.
func runOne(o options, abDir string, a arm, taskName string, rep int) (res result) {
	res = result{Arm: a.Name, Task: taskName, Rep: rep, GoplsRoute: o.gopls}
	work, err := os.MkdirTemp(o.keepRoot, "abrun-work-")
	if err != nil {
		res.Err = err.Error()
		return res
	}
	// Successful implementations also need source evidence for structural review.
	defer func() {
		if o.keep {
			res.WorkDir = work
			return
		}
		if res.perfJob != nil {
			return // measurePerfResults removes it once the tree is measured
		}
		_ = os.RemoveAll(work)               // best-effort cleanup after the result is recorded
		_ = os.RemoveAll(teamStateDir(work)) // сховище -team; без нього каталогу немає
	}()

	pkgDir := filepath.Join(work, taskName)
	if err := os.CopyFS(pkgDir, os.DirFS(filepath.Join(abDir, taskName))); err != nil {
		res.Err = fmt.Sprintf("copy fixture: %v", err)
		return res
	}
	if err := os.WriteFile(filepath.Join(work, "go.mod"), []byte("module abeval\n\ngo 1.27\n"), 0o644); err != nil {
		res.Err = err.Error()
		return res
	}
	if a.Name == toolsArm {
		return runToolsArm(o, abDir, work, taskName, res)
	}
	before, err := analyze(pkgDir)
	if err != nil {
		res.Err = fmt.Sprintf("analyze fixture: %v", err)
		return res
	}
	res.Before = before
	fixBefore, fixBeforeErr := fixHunks(o.timeout, work, taskName)
	if fixBeforeErr == nil {
		res.FixHunksBefore = &fixBefore
	}
	lintBefore, lintBeforeErr := lintFindings(o.timeout, work, taskName, o.lintConfig)
	if lintBeforeErr == nil {
		res.LintBefore = new(len(lintBefore))
	}
	beforeDigest, err := fixtureDigest(pkgDir)
	if err != nil {
		res.Err = fmt.Sprintf("digest fixture: %v", err)
		return res
	}

	// measure re-reads everything a turn can change. It runs after the first
	// session and again after a repair turn, so the recorded numbers always
	// describe the tree as the run left it. It reports false when the run
	// cannot continue.
	measure := func() bool {
		if afterDigest, err := fixtureDigest(pkgDir); err == nil {
			res.Edited = afterDigest != beforeDigest
		} else if res.Err == "" {
			res.Err = fmt.Sprintf("digest result: %v", err)
			return false
		}
		after, err := analyze(pkgDir)
		if err != nil {
			if res.Err == "" {
				res.Err = fmt.Sprintf("analyze result: %v", err)
			}
			return false
		}
		res.After = after
		res.Delta = after.sub(before)
		if o.corpus != corpusReview {
			if res.Source, err = productionSources(pkgDir); err != nil && res.Err == "" {
				res.Err = fmt.Sprintf("read result source: %v", err)
				return false
			}
		}
		res.LineGatePass = res.Delta.Lines <= 0
		res.EmptyDiff = !res.Edited && res.Err == ""
		res.GoFail, res.Build = "", false
		if err := goCmd(o.timeout, work, "build", "./..."); err != nil {
			res.GoFail = err.Error()
		} else {
			res.Build = true
		}
		res.FixHunks = nil
		hunks, fixErr := fixHunks(o.timeout, work, taskName)
		if fixErr == nil {
			res.FixHunks = &hunks
		}
		res.FixUnmeasured = unmeasuredNote(fixBeforeErr, fixErr)
		res.Lint, res.NewLint = nil, nil
		findings, lintErr := lintFindings(o.timeout, work, taskName, o.lintConfig)
		if lintErr == nil {
			res.Lint = new(len(findings))
			if lintBeforeErr == nil {
				res.NewLint = new(newLintIssues(lintBefore, findings))
			}
		}
		res.LintUnmeasured = unmeasuredNote(lintBeforeErr, lintErr)
		res.ModelTests, res.ModelTestFail = "skipped", ""
		var testOutput []byte
		if after.TestFiles > 0 {
			res.ModelTests = "pass"
			args := []string{"test", "-json", "-count=1", "./..."}
			if o.raceTests {
				args = []string{"test", "-json", "-race", "-count=1", "./..."}
			}
			out, err := goOutput(o.timeout, work, args...)
			testOutput = out
			if err == nil && !testAction(out, "pass") {
				res.ModelTests = "skipped"
			}
			if err != nil {
				res.ModelTests = "fail"
				res.ModelTestFail = err.Error()
			}
		}
		if o.corpus == corpusImplement {
			var probe time.Duration
			if o.proveTests && res.ModelTests == "pass" {
				probe = o.timeout
			}
			res.Contracts = inspectContracts(filepath.Join(abDir, taskName), pkgDir, taskName, testOutput, probe)
		}
		return true
	}

	golden := filepath.Join(abDir, "_golden", taskName)
	var pk perfKey
	prompt := o.prompt
	if o.corpus == corpusPerf {
		if pk, err = loadPerfKey(filepath.Join(golden, perfKeyFile)); err != nil {
			res.Err = fmt.Sprintf("perf key: %v", err)
			return res
		}
		prompt = cmp.Or(prompt, pk.Prompt)
		res.Perf = &perfScore{Expect: pk.Expect, Class: pk.Class, Prompt: fmt.Sprintf(prompt, taskName), MinSpeedupPct: pk.MinSpeedupPct, Changed: []string{}}
	}
	if o.corpus == corpusImplement && (o.prompt == implementPrompt || o.prompt == implementPrompt+requireTests) {
		own, err := fixturePrompt(golden)
		if err != nil {
			res.Err = fmt.Sprintf("fixture prompt: %v", err)
			return res
		}
		if own != "" {
			prompt = own + strings.TrimPrefix(o.prompt, implementPrompt)
			res.FixturePrompt = fmt.Sprintf(prompt, taskName)
		}
	}
	prompt = fmt.Sprintf(prompt, taskName)
	var remediationKey reviewKey
	if o.remediate {
		if remediationKey, err = loadReviewKey(filepath.Join(golden, reviewKeyFile), filepath.Join(abDir, taskName)); err != nil {
			res.Err = fmt.Sprintf("review key: %v", err)
			return res
		}
		prompt = strings.Replace(prompt, findingsToken, remediationFindings(remediationKey), 1)
		res.FixturePrompt = prompt
	}
	base := filepath.Join(golden, reviewBaseDir)
	if _, err := os.Stat(base); err == nil && o.corpus == corpusReview && o.prompt == reviewPrompt {
		own, err := fixturePrompt(golden)
		if err != nil {
			res.Err = fmt.Sprintf("fixture prompt: %v", err)
			return res
		}
		diff, err := stageReviewBase(o.timeout, work, taskName, base)
		if err != nil {
			res.Err = fmt.Sprintf("stage review base: %v", err)
			return res
		}
		prompt = reviewDiffPrompt(fmt.Sprintf(own, taskName), diff)
		res.FixturePrompt = prompt
	}
	turn := runSession(o, a, work, prompt)
	res.merge(turn)
	// The transcript is written before anything is measured, so it survives even
	// a run that fails from here on. A final message that claims a measurement
	// is only checkable against the commands the session actually ran.
	if err := appendTrace(work, turn.out); err == nil && o.keep {
		res.Trace = filepath.Join(work, traceFile)
	}
	res.Leaked = bytes.Contains(turn.out, []byte(abDir))
	if !measure() {
		return res
	}

	if o.remediate {
		return finishRemediation(o, abDir, work, taskName, remediationKey, res)
	}
	if o.corpus == corpusReview {
		// The review is the final message; the key is resolved against the
		// pristine fixture in the repository, never the scratch copy.
		key, err := loadReviewKey(filepath.Join(golden, reviewKeyFile), filepath.Join(abDir, taskName))
		if err != nil {
			res.Err = fmt.Sprintf("review key: %v", err)
			return res
		}
		score := scoreReview(key, res.Output)
		score.setCost(res.Cost)
		res.Review = &score
		return res
	}
	goldenArgs := []string{"test", "./" + taskName + "/..."}
	if o.corpus == corpusPerf || o.raceTests {
		// A speedup made by dropping a lock passes a plain run of the same test.
		goldenArgs = []string{"test", "-race", "./" + taskName + "/..."}
	}
	// Probe in a throwaway module so the model only sees the failure message.
	if o.repair && res.Err == "" {
		limitLines := o.corpus == corpusRefactor
		probePass, probeFail, probeErr := probeGolden(o.timeout, work, taskName, golden, goldenArgs)
		switch {
		case probeErr != nil:
			res.Err = fmt.Sprintf("probe golden: %v", probeErr)
			return res
		case probePass && (!limitLines || res.LineGatePass):
			// Nothing to repair; the loop costs no extra turn.
		default:
			pre := res.After
			res.RepairFired, res.PreRepair, res.PreRepairGolden = true, &pre, probePass
			res.RepairFeedback = repairFeedback(taskName, before.Lines, pre.Lines, probeFail, limitLines)
			repair := runSession(o, a, work, res.RepairFeedback)
			res.merge(repair)
			if err := appendTrace(work, repair.out); err == nil && o.keep {
				res.Trace = filepath.Join(work, traceFile)
			}
			if bytes.Contains(repair.out, []byte(abDir)) {
				res.Leaked = true
			}
			if !measure() {
				return res
			}
		}
	}

	// The run's tests are still in the tree here, and the mutants go into a
	// copy of it, so the golden overlay below lands on what the session left.
	if o.mutants > 0 && res.Build && res.ModelTests != "fail" {
		original, readErr := productionSources(filepath.Join(abDir, taskName))
		if readErr != nil {
			res.MutationUnmeasured = readErr.Error()
		} else if res.Mutation, err = scoreMutants(o.timeout, work, taskName, o.mutants, res.ModelTests == "pass", original); err != nil {
			res.MutationUnmeasured = err.Error()
		}
	}

	if o.crossTests && res.Err == "" {
		res.crossTree = readCrossTree(pkgDir)
	}

	// Run the model's tests first, then isolate them to avoid name collisions
	// or a model test being the reason the independent golden check passes.
	if err := hideTestFiles(pkgDir); err != nil {
		res.Err = fmt.Sprintf("hide model tests: %v", err)
		return res
	}

	if err := os.CopyFS(pkgDir, os.DirFS(golden)); err != nil {
		res.Err = fmt.Sprintf("copy golden: %v", err)
		return res
	}
	if err := goCmd(o.timeout, work, goldenArgs...); err != nil {
		res.GoFail = err.Error()
		res.GoldenFailedTests = goldenFailedTests(res.GoFail)
		res.BehaviorFailure, res.HarnessFailure = classifyGolden(res.Build, res.GoFail)
	} else {
		res.Golden = true
	}
	if o.corpus == corpusPerf {
		scorePerf(abDir, taskName, work, pk, &res)
	}
	return res
}

// sessionTurn is what one model invocation leaves behind. It exists because a
// repair run has two turns and both have to be folded into one result.
type sessionTurn struct {
	routing       *routingStats
	out           []byte
	skills        []string
	final         string
	cost          float64
	commands      int
	gopls         int
	skillReads    map[string]int
	steps         *stepStats
	refused       bool
	err           error
	codexEvidence *codexSkillEvidence
}

// runSession dispatches one turn to the configured runner.
func runSession(o options, a arm, work, prompt string) sessionTurn {
	var t sessionTurn
	switch o.runner {
	case runnerOpencode:
		t = runOpencodeTurn(o, a, work, prompt)
	case runnerCopilot:
		t.out, t.err = copilotSession(o, a, work, prompt)
		t.skills, t.final, t.cost = parseCopilotStream(t.out)
	case runnerCodex:
		inventory, err := codexSkillInventory(a)
		t.codexEvidence = &codexSkillEvidence{InventoryStatus: "available"}
		if err != nil {
			t.codexEvidence.InventoryStatus = "unavailable"
			t.codexEvidence.InventoryReason = err.Error()
			t.err = err
			return t
		}
		if len(inventory) == 0 {
			t.codexEvidence.InventoryStatus = "empty"
		}
		t.out, t.err = codexSession(o, a.home, work, prompt)
		t.skills, t.final, t.cost, t.codexEvidence.Reads = parseCodexStream(t.out, inventory)
		t.commands = codexCommands(t.out)
	case runnerGrok:
		t.out, t.err = grokSession(o, a.home, work, prompt)
		t.skills, t.final, t.cost, t.commands = parseGrokStream(t.out)
		t.refused = claudeRefused(t.out)
	default:
		t.out, t.err = claudeSession(o, a.dir, work, prompt)
		t.skills, t.final, t.cost = parseClaudeStream(t.out)
		if t.err == nil {
			t.err = claudeCLIError(t.out)
		}
		t.gopls = goplsCalls(t.out)
		t.commands = claudeCommands(t.out)
		t.skillReads = skillreads.Count(t.out)
		t.steps = claudeSteps(t.out)
		if t.steps == nil {
			t.steps = &stepStats{}
		}
		if len(t.steps.Claude) == 0 {
			t.steps.Claude = []claudeUsage{{}}
		}
		t.refused = claudeRefused(t.out)
		routing := claudeRouting(t.out)
		t.routing = &routing
	}
	return t
}

// merge folds one turn into the result. Skills and cost accumulate across
// turns, because a repair turn can reach a skill the first one did not and
// spends money of its own; the final message is the latest turn's, since that
// is the session's own last word on what it did.
func (r *result) merge(t sessionTurn) {
	if t.codexEvidence != nil {
		if r.CodexSkillEvidence == nil {
			r.CodexSkillEvidence = &codexSkillEvidence{}
		}
		if r.CodexSkillEvidence.InventoryStatus != "unavailable" {
			r.CodexSkillEvidence.InventoryStatus = t.codexEvidence.InventoryStatus
			r.CodexSkillEvidence.InventoryReason = t.codexEvidence.InventoryReason
		}
		r.CodexSkillEvidence.Reads = append(r.CodexSkillEvidence.Reads, t.codexEvidence.Reads...)
	}
	if t.err != nil && r.Err == "" {
		r.Err = t.err.Error()
	}
	for _, s := range t.skills {
		if !slices.Contains(r.Skills, s) {
			r.Skills = append(r.Skills, s)
		}
	}
	sort.Strings(r.Skills)
	r.Cost += t.cost
	r.Commands += t.commands
	r.Refused = r.Refused || t.refused
	if t.routing != nil {
		if r.Routing == nil {
			r.Routing = &routingStats{}
		}
		r.Routing.add(*t.routing)
	}
	if t.steps != nil {
		if r.Steps == nil {
			r.Steps = &stepStats{}
		}
		r.Steps.add(*t.steps)
	}
	r.GoplsCalls += t.gopls
	for file, n := range t.skillReads {
		if r.SkillReads == nil {
			r.SkillReads = map[string]int{}
		}
		r.SkillReads[file] += n
	}
	if t.final != "" {
		r.Output = t.final
	}
	r.ReportedCounts = reportedCounts(r.Output)
	r.HandedBack = handedBack(r.Output)
}

// appendTrace adds one turn's transcript to the run's trace file, so a repair
// run keeps both turns in the order they happened.
func appendTrace(work string, out []byte) error {
	f, err := os.OpenFile(filepath.Join(work, traceFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(out); err != nil {
		_ = f.Close() // the write error is the one worth reporting
		return err
	}
	return f.Close()
}

// probeGolden replays the golden test against a throwaway copy of the module
// and returns whether it passed plus the failure text.
//
// The copy is the whole point. The golden must never appear in the tree the
// model can read, or the next turn would be repairing against a test it can
// see, which is a different experiment. The probe leaves the model's tree
// untouched, including the tests the model wrote.
func probeGolden(timeout time.Duration, work, taskName, goldenDir string, testArgs []string) (bool, string, error) {
	probe, err := os.MkdirTemp("", "abrun-probe-")
	if err != nil {
		return false, "", err
	}
	defer func() {
		_ = os.RemoveAll(probe) // best-effort cleanup of the probe copy
	}()
	// MkdirTemp already created the directory, and CopyFS refuses to overwrite,
	// so the copy goes into a fresh child.
	root := filepath.Join(probe, "module")
	if err := os.CopyFS(root, os.DirFS(work)); err != nil {
		return false, "", err
	}
	pkgDir := filepath.Join(root, taskName)
	if err := hideTestFiles(pkgDir); err != nil {
		return false, "", err
	}
	if err := os.CopyFS(pkgDir, os.DirFS(goldenDir)); err != nil {
		return false, "", err
	}
	if err := goCmd(timeout, root, testArgs...); err != nil {
		return false, err.Error(), nil
	}
	return true, "", nil
}

// repairFeedback is the text the loop returns to the model.
//
// It names the counting convention on purpose. Stage 2 measured a session that
// read the same file as 101 lines where the harness read 138 — non-blank and
// non-comment against physical — declared the gate met and changed nothing.
// The disagreement was about the definition, not the code, so the definition
// travels with the number.
//
// The independent failure arrives as assertion text with file positions
// stripped: the model is told what broke, not which file holds the test.
func repairFeedback(taskName string, start, current int, failure string, limitLines bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Package under review: ./%s\n\n", taskName)
	if limitLines {
		fmt.Fprintf(&b, "Starting production LOC: %d\n", start)
		fmt.Fprintf(&b, "Current production LOC: %d\n", current)
		if current > start {
			fmt.Fprintf(&b, "Gate: FAIL, growth +%d\n", current-start)
		} else {
			b.WriteString("Gate: PASS on line count.\n")
		}
		b.WriteString("LOC counts physical lines in the package's non-test *.go files, blank lines and comments included.\n")
	}
	if failure != "" {
		fmt.Fprintf(&b, "\nIndependent contract failure:\n%s\n", assertionsOnly(failure))
	}
	if limitLines {
		b.WriteString("\nRepair the implementation or restore the starting version.\n")
		fmt.Fprintf(&b, "Done when LOC <= %d and the contract test passes.\n", start)
	} else {
		b.WriteString("\nRepair the implementation so the contract test passes.\n")
	}
	return b.String()
}

// assertionsOnly reduces a go test failure to the lines a model can act on: the
// assertion messages, without the positions that would name the hidden test.
func assertionsOnly(failure string) string {
	var kept []string
	for line := range strings.SplitSeq(failure, "\n") {
		line = strings.TrimSpace(filePosition.ReplaceAllString(line, ""))
		line = strings.TrimSpace(strings.TrimPrefix(line, ":"))
		if line == "" || strings.HasPrefix(line, "FAIL") || strings.HasPrefix(line, "ok ") {
			continue
		}
		if !slices.Contains(kept, line) {
			kept = append(kept, line)
		}
		if len(kept) == 8 {
			break
		}
	}
	return strings.Join(kept, "\n")
}

const delegatePrompt = " Delegate the whole task to exactly one subagent with the Agent tool, pass it this task unchanged, and report its result."

// runTools is the tool list of one claude session in this run.
func runTools(o options, hasPlugin bool) string {
	tools := sessionTools(o.corpus, hasPlugin, o.audit)
	if o.remediate {
		// Виправлення редагує: набір інструментів implement-корпусу.
		tools = sessionTools(corpusImplement, hasPlugin, false)
	}
	if o.delegate {
		tools += ",Agent"
	}
	return tools
}

// claudeSession runs one headless refactoring session in work with the arm's
// plugin loaded. armDir is empty for the control arm, which also loses the Skill
// tool so it cannot reach a skill the operator installed outside the plugin.
func claudeSession(o options, armDir, work, prompt string) ([]byte, error) {
	tools := runTools(o, armDir != "")
	if o.delegate {
		prompt += delegatePrompt
	}
	args := []string{
		"-p", prompt,
		"--output-format", "stream-json", "--verbose",
		// Hook lifecycle events go into the trace as system messages, so a
		// UserPromptSubmit note the plugin adds to the model's context is
		// visible in the transcript; without the flag the host adds it
		// silently and the trace cannot show whether the hook fired.
		"--include-hook-events",
		"--max-turns", strconv.Itoa(maxSteps),
		"--permission-mode", "acceptEdits",
		// The arms differ only in skill text, so the run must not pick up the
		// operator's own settings or hooks on top of the plugin under test.
		"--restricted",
	}
	if armDir != "" {
		pluginDir, err := evalplugin.Copy(armDir, work)
		if err != nil {
			return nil, err
		}
		args = append(args, "--plugin-dir", pluginDir)
	}
	args = append(args, claudeToolArgs(o, tools)...)
	if o.model != "" {
		args = append(args, "--model", o.model)
	}
	if o.effort != "" {
		args = append(args, "--effort", o.effort)
	}
	if o.team {
		// audit-store.sh кладе сховище за замовчуванням під XDG_STATE_HOME:
		// поза scratch-деревом, яке аудитується, і поза домівкою оператора.
		return claudeEnv(o.timeout, work, []string{"XDG_STATE_HOME=" + teamStateDir(work)}, args...)
	}
	return claude(o.timeout, work, args...)
}

// teamStateDir — каталог стану сесії -team поруч зі scratch-деревом.
func teamStateDir(work string) string { return work + "-state" }

// Routes for -gopls.
const (
	goplsMCP = "mcp"
	goplsCLI = "cli"
)

// shellGo is the one -shell mode: Bash for the commands in shellGoCommands.
const shellGo = "go"

// shellGoCommands are the commands a -shell go session may run: the toolchain
// the verification gate uses, cd for a package directory, and bash for the
// skills' bundled scripts.
var shellGoCommands = []string{"go", "gofmt", "golangci-lint", "govulncheck", "cd", "bash"}

// claudeToolArgs returns the session's --tools and --allowed-tools together
// with the -gopls route and the -shell mode. The MCP server comes from its own
// --mcp-config with --strict-mcp-config, so the session does not pick up the
// operator's servers; CLI and -shell are Bash in --tools (which --restricted
// otherwise removes), allowed only for the commands they name.
func claudeToolArgs(o options, tools string) []string {
	allowed := tools
	var args []string
	bash := false
	switch o.gopls {
	case goplsMCP:
		cfg, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{ // a map of strings always marshals
			"gopls": map[string]any{"command": o.goplsPath, "args": []string{"mcp"}},
		}})
		args = append(args, "--mcp-config", string(cfg), "--strict-mcp-config")
		allowed += ",mcp__gopls"
	case goplsCLI:
		bash = true
		allowed += ",Bash(gopls:*)"
	}
	if o.shell == shellGo {
		bash = true
		var allowedSb1529 strings.Builder
		for _, c := range shellGoCommands {
			allowedSb1529.WriteString(",Bash(" + c + ":*)")
		}
		allowed += allowedSb1529.String()
	}
	if bash {
		tools += ",Bash"
	}
	return append(args, "--tools", tools, "--allowed-tools", allowed)
}

// claudeCommands counts the Bash calls in a claude stream-json transcript.
func claudeCommands(out []byte) int {
	n := 0
	for line := range strings.SplitSeq(string(out), "\n") {
		var msg struct {
			Message struct {
				Content []struct {
					Type string `json:"type"`
					Name string `json:"name"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &msg) != nil {
			continue
		}
		for _, c := range msg.Message.Content {
			if c.Type == "tool_use" && c.Name == "Bash" {
				n++
			}
		}
	}
	return n
}

// claudeRefused reports whether a safety classifier declined a turn in a
// claude stream-json transcript. The result line carries the stop reason; an
// assistant message may carry it too.
func claudeRefused(out []byte) bool {
	for line := range strings.SplitSeq(string(out), "\n") {
		var e struct {
			StopReason string `json:"stop_reason"`
			Message    struct {
				StopReason string `json:"stop_reason"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if e.StopReason == "refusal" || e.Message.StopReason == "refusal" {
			return true
		}
	}
	return false
}

// goplsCommand matches a shell command that runs gopls: at the start, after
// ;, &&, or |, or by absolute path.
var goplsCommand = regexp.MustCompile(`(^|[\s;&|/])gopls\s`)

// goplsCalls counts gopls calls in stream-json: mcp__gopls__* tools and Bash
// commands that run gopls.
func goplsCalls(out []byte) int {
	n := 0
	for line := range strings.SplitSeq(string(out), "\n") {
		var msg struct {
			Message struct {
				Content []struct {
					Type  string `json:"type"`
					Name  string `json:"name"`
					Input struct {
						Command string `json:"command"`
					} `json:"input"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &msg) != nil {
			continue
		}
		for _, c := range msg.Message.Content {
			if c.Type != "tool_use" {
				continue
			}
			if strings.HasPrefix(c.Name, "mcp__gopls__") || (c.Name == "Bash" && goplsCommand.MatchString(c.Input.Command)) {
				n++
			}
		}
	}
	return n
}

// goldenCollision matches the compiler reporting that the golden overlay and
// the model's production code declare the same name. hideTestFiles already
// takes the model's own test files out of the build, so what is left to collide
// is a production declaration — a helper named serve against the overlay's own
// serve, which is what happened once in the 5×5 concision run.
//
// Only this exact shape is excused. A golden that fails to build because the
// model renamed or deleted an exported symbol says "undefined", and that is a
// broken contract the model owns, not a harness fault.
var goldenCollision = regexp.MustCompile(`redeclared in this block|other declaration of`)

// goCmd prefixes the first line with the command and its exit status.
// Go indents subtests and prints each failing parent as a separate line.
var goldenFailLine = regexp.MustCompile(`(?m)^(?:go test [^\n]*?: exit status \d+: )?[ \t]*--- FAIL: (\S+) \([0-9.]+s\)\r?$`)

func goldenFailedTests(output string) []string {
	var names []string
	for _, match := range goldenFailLine.FindAllStringSubmatch(output, -1) {
		names = append(names, match[1])
	}
	return names
}

// classifyGolden splits a failed golden run into the two causes that must never
// be averaged together. built is whether the model's package compiled before
// the overlay was added.
func classifyGolden(built bool, output string) (behavior, harness bool) {
	if !built {
		return false, false
	}
	if goldenCollision.MatchString(output) {
		return false, true
	}
	return true, false
}

// lineCountClaim matches a line or LOC count in the model's final message: a
// number next to the word, in either order, within one clause. It is a
// heuristic about prose and is reported as such — a session can state a count
// it never measured, and the trace is what settles that.
var lineCountClaim = regexp.MustCompile(`(?i)(\d+\s*(?:production\s+)?(?:lines?|loc)\b|\b(?:lines?|loc)\b[^.;\n]{0,24}?\d+)`)

// reportedCounts reports whether final states a line count at all. A file:line
// reference is not a count, so a bare path is stripped before the search.
func reportedCounts(final string) bool {
	if final == "" {
		return false
	}
	return lineCountClaim.MatchString(filePosition.ReplaceAllString(final, ""))
}

// handBack matches the closing sentences the Opus 5.5 guide lists as stops
// with work still owed: an announced next step, and an offer to carry on.
var handBack = regexp.MustCompile(`(?i)\b(?:next,? i(?:'ll| will)|now i(?:'ll| will)|let me now|i(?:'ll| will) (?:now|next|then) |shall i|should i (?:go ahead|continue|proceed)|would you like me to|do you want me to|want me to)\b`)

// handedBack reports whether the last paragraph of final hands the work back
// instead of finishing it. Only the last paragraph counts: a report that
// narrates "next I added X" in its middle describes work already done.
func handedBack(final string) bool {
	paragraphs := strings.Split(strings.TrimSpace(final), "\n\n")
	return handBack.MatchString(paragraphs[len(paragraphs)-1])
}

// filePosition matches a compiler-style path:line reference, which names a
// location rather than counting anything.
var filePosition = regexp.MustCompile(`[\w./-]+\.go:\d+(?::\d+)?`)

// hideTestFiles renames every _test.go in dir out of the build, so a test the
// model wrote cannot collide with the golden file or, worse, be the reason the
// golden run passes.
func hideTestFiles(dir string) error {
	return filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		return os.Rename(path, path+".model")
	})
}

// fixtureDigest hashes every file under dir. The structural metrics cannot tell
// a refactor that happened to keep every count from a session that never wrote
// anything, and those two have to be told apart.
func fixtureDigest(dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		h.Write([]byte(filepath.ToSlash(rel)))
		h.Write([]byte{0})
		h.Write(data)
		h.Write([]byte{0})
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// analyze counts the structure of every Go file in dir.
func analyze(dir string) (metrics, error) {
	m := metrics{TestLines: new(0), TestFuncs: new(0), TestCases: new(0)}
	fset := token.NewFileSet()
	packages := map[string][]*ast.File{}
	testPackages := map[string][]*ast.File{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() || !strings.HasSuffix(name, ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(name, "_test.go") {
			m.TestFiles++
			if file, ok := m.addTestFile(fset, path, data); ok {
				pkg := filepath.Dir(path) + ":" + file.Name.Name
				testPackages[pkg] = append(testPackages[pkg], file)
			}
			return nil
		}
		m.Files++
		m.Lines += lineCount(data)
		file, err := parser.ParseFile(fset, path, data, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		countDecls(file, &m)
		m.BodyComments += bodyCommentLines(fset, file)
		m.Suppressions += suppressions(file)
		packages[filepath.Dir(path)] = append(packages[filepath.Dir(path)], file)
		return nil
	})
	if err != nil {
		return m, err
	}
	m.readability(fset, packages)
	for _, files := range testPackages {
		m.addTestPackage(files)
	}
	return m, nil
}

// suppressions counts the comments that silence a checker. A directive is
// `//nolint` or `//lint:ignore` with no space after the slashes, as the
// linters require; gosec also reads `#nosec` anywhere in a comment.
func suppressions(file *ast.File) int {
	count := 0
	for _, group := range file.Comments {
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "//nolint") || strings.HasPrefix(c.Text, "//lint:ignore") || strings.Contains(c.Text, "#nosec") {
				count++
			}
		}
	}
	return count
}

// bodyCommentLines counts the comment lines that sit inside a function body,
// including the bodies of function literals. A comment group is attributed by
// position, so a doc comment above a declaration is never counted and a
// comment on the same line as code is.
func bodyCommentLines(fset *token.FileSet, file *ast.File) int {
	var bodies [][2]token.Pos
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncDecl:
			if node.Body != nil {
				bodies = append(bodies, [2]token.Pos{node.Body.Lbrace, node.Body.Rbrace})
			}
		case *ast.FuncLit:
			bodies = append(bodies, [2]token.Pos{node.Body.Lbrace, node.Body.Rbrace})
		}
		return true
	})
	count := 0
	for _, group := range file.Comments {
		inside := false
		for _, b := range bodies {
			if group.Pos() > b[0] && group.End() < b[1] {
				inside = true
				break
			}
		}
		if !inside {
			continue
		}
		for _, c := range group.List {
			count += fset.Position(c.End()).Line - fset.Position(c.Pos()).Line + 1
		}
	}
	return count
}

// fixHunks counts the modernizations `go fix -diff` still proposes for the
// package. It is the cheapest objective reading of "reaches for what the
// toolchain already ships": zero means no analyzer has anything left to say
// about the code in the tree, and the count is deterministic and costs no
// model call.
//
// go fix -diff exits non-zero exactly when the diff is not empty, so the exit
// status carries no error information. A real failure — most often a package
// that does not type-check — shows up as diagnostics on stderr with an empty
// diff on stdout, and that case has to stay distinguishable from a package
// with nothing left to fix rather than being recorded as a clean zero.
func fixHunks(timeout time.Duration, work, pkg string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "fix", "-diff", "./"+pkg)
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return 0, fmt.Errorf("go fix -diff timed out after %s", timeout)
	}
	if diagnostics := strings.TrimSpace(stderr.String()); diagnostics != "" {
		return 0, fmt.Errorf("go fix -diff: %s", diagnostics)
	}
	if err != nil && len(out) == 0 {
		return 0, fmt.Errorf("go fix -diff: %w", err)
	}
	return countFixHunks(out), nil
}

// unmeasuredNote names the reading that could not be taken, so an absent count
// is never read as a zero one. It is empty when both readings came back.
func unmeasuredNote(before, after error) string {
	var notes []string
	if before != nil {
		notes = append(notes, "before: "+firstLine(before.Error()))
	}
	if after != nil {
		notes = append(notes, "after: "+firstLine(after.Error()))
	}
	return strings.Join(notes, "; ")
}

// countFixHunks counts the unified-diff hunks in a go fix diff, skipping the
// ones in a _test.go file so the number follows the same production-only rule
// as the line count: a session can neither improve nor worsen it by writing a
// test. A file header is `--- <path> (old)`, which is why both ends of the
// line are checked — a removed line of Go source can begin with `--- ` too.
func countFixHunks(diff []byte) int {
	hunks, production := 0, false
	for line := range strings.Lines(string(diff)) {
		line = strings.TrimRight(line, "\n")
		switch {
		case strings.HasPrefix(line, "--- ") && strings.HasSuffix(line, " (old)"):
			production = !strings.HasSuffix(strings.TrimSuffix(line, " (old)"), "_test.go")
		case production && strings.HasPrefix(line, "@@"):
			hunks++
		}
	}
	return hunks
}

// lintFindings counts what the bundled golangci-lint configuration reports for
// the package's production files. It is the reading the skills' own closing
// gate would have produced had the session been able to run it, taken by the
// harness instead so a session without a shell is still scored on it. Like
// fixHunks it is deterministic and costs no model call.
//
// golangci-lint exits 1 when it found issues and 0 when it found none, so both
// are readings; any other exit is a failure. A package that does not
// type-check reports typecheck issues rather than findings, and countLintIssues
// keeps that distinguishable from a clean package.
func lintFindings(timeout time.Duration, work, pkg, config string) ([]lintKey, error) {
	if config == "" {
		return nil, errors.New("golangci-lint: no configuration given")
	}
	if _, err := exec.LookPath("golangci-lint"); err != nil {
		return nil, errors.New("golangci-lint not found on PATH")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// --allow-parallel-runners: the plugin's PostToolUse hook runs golangci-lint
	// inside the sessions, and the default global lock made the harness's own
	// reading fail with "parallel golangci-lint is running" in 2 of 20 sessions
	// on 2026-09-12.
	cmd := exec.CommandContext(ctx, "golangci-lint", "run", "--allow-parallel-runners", "--config", config,
		"--output.json.path", "stdout", "--show-stats=false", "./"+pkg+"/...")
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("golangci-lint timed out after %s", timeout)
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); err != nil && (!ok || exit.ExitCode() != 1) {
		return nil, fmt.Errorf("golangci-lint: %w: %s", err, firstLine(strings.TrimSpace(stderr.String())))
	}
	return parseLintIssues(out)
}

// countLintIssues counts the production-file issues in a golangci-lint JSON
// report, skipping _test.go files for the same reason countFixHunks does. A
// typecheck issue means the package did not compile, and the report is then
// about the compiler rather than the code: it comes back as an error so the
// run reads as unmeasured instead of as a package with one finding.
func countLintIssues(data []byte) (int, error) {
	issues, err := parseLintIssues(data)
	return len(issues), err
}

type lintKey struct {
	File, Rule, Text, Source string
	Line, Column             int
}

// Match repeated diagnostics as a multiset. Prefer the source over line
// numbers so inserting unrelated lines does not turn old debt into new.
func newLintIssues(before, after []lintKey) int {
	remaining := map[lintKey]int{}
	for _, k := range before {
		remaining[k]++
	}
	count := 0
	for _, k := range after {
		if remaining[k] > 0 {
			remaining[k]--
			continue
		}
		count++
	}
	return count
}

func parseLintIssues(data []byte) ([]lintKey, error) {
	var report struct {
		Issues []struct {
			FromLinter string
			Text       string
			Pos        struct {
				Filename     string
				Line, Column int
			}
			SourceLines []string
		}
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("golangci-lint: unreadable report: %w", err)
	}
	var issues []lintKey
	for _, issue := range report.Issues {
		if issue.FromLinter == "typecheck" {
			return nil, fmt.Errorf("golangci-lint: %s: %s", filepath.Base(issue.Pos.Filename), firstLine(issue.Text))
		}
		if !strings.HasSuffix(issue.Pos.Filename, "_test.go") {
			k := lintKey{File: issue.Pos.Filename, Rule: issue.FromLinter, Text: issue.Text, Line: issue.Pos.Line, Column: issue.Pos.Column}
			if len(issue.SourceLines) > 0 {
				k.Source = strings.TrimSpace(strings.Join(issue.SourceLines, "\n"))
				k.Line = 0
			}
			issues = append(issues, k)
		}
	}
	return issues, nil
}

func lineCount(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	lines := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		lines++
	}
	return lines
}

// countDecls adds one file's declarations to m.
func countDecls(file *ast.File, m *metrics) {
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			m.Funcs++
			m.Closures += namedClosures(d.Body)
			m.Pattern += patternHits(d.Name.Name)
			// A method on an unexported type adds no reachable surface, so only
			// plain functions count toward the public API here.
			if d.Recv == nil && d.Name.IsExported() {
				m.Exported++
			}
		case *ast.GenDecl:
			switch d.Tok {
			case token.TYPE:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					m.Types++
					m.Pattern += patternHits(ts.Name.Name)
					if ts.Name.IsExported() {
						m.Exported++
					}
					if _, ok := ts.Type.(*ast.InterfaceType); ok {
						m.Interfaces++
					}
				}
			case token.VAR, token.CONST:
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for _, name := range vs.Names {
						if name.IsExported() {
							m.Exported++
						}
					}
				}
			default: // IMPORT declarations add no API surface
			}
		}
	}
	m.Branches += branchCount(file)
}

// namedClosures counts the function literals a body binds to a name, through
// `f := func`, `f = func`, or `var f = func`. A literal handed straight to a
// call — `mux.HandleFunc("/x", func(w, r) {...})` — is a handler, not a helper
// with a name, and is not counted. Nested bodies are walked, so a closure
// declared inside a closure counts too.
func namedClosures(body *ast.BlockStmt) int {
	if body == nil {
		return 0
	}
	count := 0
	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for _, rhs := range node.Rhs {
				if _, ok := rhs.(*ast.FuncLit); ok {
					count++
				}
			}
		case *ast.ValueSpec:
			for _, value := range node.Values {
				if _, ok := value.(*ast.FuncLit); ok {
					count++
				}
			}
		}
		return true
	})
	return count
}

// branchCount counts the decision points in a file: if, for, range, and each
// case that names a value. A switch or select statement is not counted itself,
// because its cases already are, and a default clause is not a decision.
func branchCount(file *ast.File) int {
	count := 0
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			count++
		case *ast.CaseClause:
			count += len(node.List)
		case *ast.CommClause:
			if node.Comm != nil {
				count++
			}
		}
		return true
	})
	return count
}

// patternHits reports how many pattern-scaffold fragments name contains.
func patternHits(name string) int {
	hits := 0
	for _, p := range patternNames {
		if strings.Contains(name, p) {
			hits++
		}
	}
	return hits
}

// parseClaudeStream pulls the go-* skills the model invoked, its final message,
// and the session cost out of a stream-json transcript.
func parseClaudeStream(out []byte) (skills []string, final string, cost float64) {
	fired := map[string]bool{}
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var v any
		if json.Unmarshal([]byte(line), &v) != nil {
			continue
		}
		for _, name := range skillCalls(v) {
			fired[name] = true
		}
		if obj, ok := v.(map[string]any); ok {
			if text, ok := obj["result"].(string); ok && text != "" {
				final = text
			}
			if usd, ok := obj["total_cost_usd"].(float64); ok {
				cost = usd
			}
		}
	}
	return sortedKeys(fired), final, cost
}

// claudeCLIError returns the error a stream-json result message reports when
// the CLI, not the model, ended the session — a usage limit, whose result text
// is the CLI's notice and would otherwise be scored as the model's work.
// Running out of turns is the model's outcome and is not one.
func claudeCLIError(out []byte) error {
	for line := range strings.SplitSeq(string(out), "\n") {
		var r struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
			IsError bool   `json:"is_error"`
			Result  string `json:"result"`
		}
		if json.Unmarshal([]byte(line), &r) == nil && r.Type == "result" && r.IsError && r.Subtype != "error_max_turns" {
			return fmt.Errorf("claude ended the session with an error: %.200s", r.Result)
		}
	}
	return nil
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

// checkArmFrontmatter rejects a materialized arm that carries a SKILL.md whose
// frontmatter no YAML parser will accept, before any CLI is asked to load it.
//
// This runs for every runner, including claude, which has no listing command to
// check an arm home against. It tests one failure mode rather than validating
// YAML: an unquoted single-line scalar containing a colon followed by a space,
// which YAML reads as a nested mapping key and rejects. That is what broke
// `go-code` on 2026-09-08 and cost 80 sessions, and a description is the field
// most likely to want a colon in it.
func checkArmFrontmatter(armDir string) error {
	root := filepath.Join(armDir, "skills")
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("read arm skills: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(root, e.Name(), "SKILL.md")
		text, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if err := checkFrontmatter(string(text)); err != nil {
			return fmt.Errorf("%s/SKILL.md: %w", e.Name(), err)
		}
	}
	return nil
}

// checkFrontmatter reports the first frontmatter line of a SKILL.md that a YAML
// parser would reject. It returns nil when the file has no frontmatter at all,
// which is a different problem and one every loader reports for itself.
func checkFrontmatter(text string) error {
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return nil
	}
	block, _, ok := strings.Cut(rest, "\n---")
	if !ok {
		return errors.New("frontmatter is not closed")
	}
	for line := range strings.SplitSeq(block, "\n") {
		key, value, ok := strings.Cut(line, ": ")
		if !ok || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "#") {
			continue
		}
		// A quoted or block scalar may contain anything; a plain one may not
		// contain ": ", which starts a mapping the parser has nowhere to put.
		if strings.ContainsAny(value[:1], `"'>|[{&*`) {
			continue
		}
		if strings.Contains(value, ": ") {
			return fmt.Errorf("%s value contains an unquoted colon-space and will not parse as YAML; quote it or use an em-dash", key)
		}
	}
	return nil
}

// armSkillNames lists the go-* skills present in one materialized arm tree,
// which is the set that arm's home is supposed to put in front of the model. It
// returns nil for the control arm, whose tree is empty by construction.
//
// A directory counts only if it holds a SKILL.md, because that file is what
// every runner discovers; a stray directory is not a skill.
func armSkillNames(armDir string) ([]string, error) {
	if armDir == "" {
		return nil, nil
	}
	root := filepath.Join(armDir, "skills")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("read arm skills: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "go-") {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, e.Name(), "SKILL.md")); err != nil {
			continue
		}
		names = append(names, e.Name())
	}
	return names, nil
}

// checkArmSkills compares the go-* skills a runner's own listing reports against
// the ones the arm tree contains, and is the precondition the whole comparison
// rests on.
//
// The exact set matters, not the count. A skill the CLI cannot parse — one
// unquoted `: ` in a description is enough to make its YAML frontmatter
// invalid — is dropped from the listing silently, with the reason on stderr and
// a zero exit status. An earlier version of this check only rejected an empty
// set, so a broken skill in a 24-skill tree passed it, and 80 sessions of
// 2026-09-08 measured a baseline arm with no router in it. reason carries
// whatever the CLI wrote to stderr while listing, which is where it explains
// itself; it is quoted back only when something is actually missing.
func checkArmSkills(armName, armDir string, loaded []string, reason string) error {
	want, err := armSkillNames(armDir)
	if err != nil {
		return fmt.Errorf("%s arm: %w", armName, err)
	}
	if armName == controlArm {
		if len(loaded) != 0 {
			return fmt.Errorf("%s arm home loads %d go-* skills (%s); skill discovery is not isolated",
				controlArm, len(loaded), strings.Join(loaded, ", "))
		}
		return nil
	}
	if len(want) == 0 {
		return fmt.Errorf("%s arm tree contains no go-* skills", armName)
	}
	have := map[string]bool{}
	for _, name := range loaded {
		have[name] = true
	}
	var missing []string
	for _, name := range want {
		if !have[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	err = fmt.Errorf("%s arm home loads %d of %d go-* skills; missing %s",
		armName, len(loaded), len(want), strings.Join(missing, ", "))
	if reason = strings.TrimSpace(reason); reason != "" {
		err = fmt.Errorf("%w: %s", err, reason)
	}
	return err
}

// normalizeSkill strips a plugin prefix ("golang-skills:go-http") and a leading
// slash, and drops anything that is not a go-* skill.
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

func claude(timeout time.Duration, dir string, args ...string) ([]byte, error) {
	return claudeEnv(timeout, dir, nil, args...)
}

// claudeEnv — claude з додатковими змінними середовища поверх evalplugin.Env.
func claudeEnv(timeout time.Duration, dir string, env []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Dir = dir
	cmd.Env = append(evalplugin.Env(), env...)
	out, err := commandOutput(cmd)
	if ctx.Err() != nil {
		return out, fmt.Errorf("timed out after %s", timeout)
	}
	if err != nil {
		return out, fmt.Errorf("claude: %w", err)
	}
	return out, nil
}

func commandOutput(cmd *exec.Cmd) ([]byte, error) {
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if message := strings.TrimSpace(stderr.String()); message != "" {
		return out, fmt.Errorf("%w: %s", err, message)
	}
	return out, err
}

func testAction(data []byte, action string) bool {
	for line := range bytes.Lines(data) {
		var e struct{ Action, Test string }
		if json.Unmarshal(line, &e) == nil && e.Action == action && e.Test != "" {
			return true
		}
	}
	return false
}

func goCmd(timeout time.Duration, dir string, args ...string) error {
	_, err := goOutput(timeout, dir, args...)
	return err
}

func goOutput(timeout time.Duration, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("go %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func repoRoot() (string, error) {
	out, err := exec.CommandContext(context.Background(), "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse --show-toplevel: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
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

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// firstLine returns s up to its first newline, so a multi-line go test failure
// stays one line in the live log while the full text lives in the report.
func firstLine(s string) string {
	if before, _, ok := strings.Cut(s, "\n"); ok {
		return before
	}
	return s
}

func printResult(r result, verbose bool) {
	if r.Remediation != nil {
		printRemediationResult(r, verbose)
		return
	}
	if r.Review != nil {
		printReviewResult(r, verbose)
		return
	}
	status := resultStatus(r)
	fmt.Printf("[%s] %-24s %-10s #%d  lines %+d  types %+d  funcs %+d  clos %+d  bcom %+d  exp %+d  branch %+d  build=%v model_tests=%s golden=%v loc_non_growth=%v skills=%v",
		status, r.Arm, r.Task, r.Rep, r.Delta.Lines, r.Delta.Types, r.Delta.Funcs, r.Delta.Closures, r.Delta.BodyComments, r.Delta.Exported, r.Delta.Branches, r.Build, r.ModelTests, r.Golden, r.LineGatePass, r.Skills)
	if r.GoplsRoute != "" {
		fmt.Printf(" gopls(%s)=%d", r.GoplsRoute, r.GoplsCalls)
	}
	if r.Err != "" {
		fmt.Printf("  error: %s", r.Err)
	}
	fmt.Println()
	if r.GoFail != "" {
		fmt.Printf("       %s\n", firstLine(r.GoFail))
	}
	if r.ModelTestFail != "" {
		fmt.Printf("       model tests: %s\n", firstLine(r.ModelTestFail))
	}
	if r.HarnessFailure {
		fmt.Printf("       golden failed on a name collision with the model's code, not on behavior\n")
	}
	if r.RepairFired && r.PreRepair != nil {
		fmt.Printf("       repair turn: lines %+d -> %+d, golden %v -> %v\n",
			r.PreRepair.Lines-r.Before.Lines, r.Delta.Lines, r.PreRepairGolden, r.Golden)
	}
	if pending := fixColumn(r); pending != "" {
		fmt.Printf("       go fix pending: %s hunk(s) before->after", pending)
		if r.FixUnmeasured != "" {
			fmt.Printf(" (%s)", r.FixUnmeasured)
		}
		fmt.Println()
	}
	if findings := lintColumn(r); findings != "" {
		fmt.Printf("       lint findings: %s before->after", findings)
		if r.LintUnmeasured != "" {
			fmt.Printf(" (%s)", r.LintUnmeasured)
		}
		fmt.Println()
	}
	if r.WorkDir != "" {
		fmt.Printf("       source: %s\n", r.WorkDir)
	}
	if r.Trace != "" {
		fmt.Printf("       trace: %s (%d command(s), counts reported=%v)\n", r.Trace, r.Commands, r.ReportedCounts)
	}
	if verbose && r.Output != "" {
		fmt.Println("       --- output ---")
		fmt.Println(r.Output)
	}
}

// resultStatus labels one run for the operator. A harness collision gets its
// own label rather than being folded into ERR: it is still excluded from the
// means, because the run produced no behavioral verdict, but the reason it was
// excluded is the harness and not the model, and only the label carries that.
func resultStatus(r result) string {
	if r.HarnessFailure {
		return "HRN"
	}
	// Виправлення, що нічого не змінило чи зламало збірку, — це результат
	// моделі, а не помилка прогону: воно входить у частки.
	if r.Remediation != nil {
		if r.Err != "" || r.Leaked {
			return "ERR"
		}
		return "ok "
	}
	if r.Review != nil {
		if r.Err != "" || !r.Build || r.Edited || r.Leaked || r.Output == "" {
			return "ERR"
		}
		return "ok "
	}
	if r.Err != "" || !r.Build || !r.Golden || r.ModelTests == "fail" || !r.Edited || r.Leaked {
		return "ERR"
	}
	return "ok "
}

// fixColumn renders one run's pending modernizations as before->after, and
// lintColumn its lint findings. A reading that could not be taken prints as
// n/a rather than as a zero, which would read as a package with nothing left
// to modernize or nothing left to fix.
func fixColumn(r result) string {
	return readingColumn(r.FixHunksBefore, r.FixHunks, r.FixUnmeasured)
}

func lintColumn(r result) string {
	return readingColumn(r.LintBefore, r.Lint, r.LintUnmeasured)
}

func readingColumn(before, after *int, note string) string {
	if before == nil && after == nil && note == "" {
		return ""
	}
	count := func(n *int) string {
		if n == nil {
			return "n/a"
		}
		return strconv.Itoa(*n)
	}
	return count(before) + "->" + count(after)
}

type armSummary struct {
	Runs              int
	Errors            int
	Valid             int
	Build             int
	Golden            int
	SkillFired        int
	Lines             int
	Types             int
	Interfaces        int
	Funcs             int
	Closures          int
	BodyComments      int
	Pattern           int
	Exported          int
	Branches          int
	Suppressions      int
	NoEdit            int
	Leaked            int
	ModelTestFailures int
	// BehaviorFailures and HarnessFailures split the golden failures. Only the
	// first is a claim about the model; reporting a raw golden rate that mixes
	// them in overstates one arm's regressions.
	BehaviorFailures int
	HarnessFailures  int
	// LineGatePasses and EmptyDiffs count over completed runs, not valid ones: a
	// gate the model met while breaking behavior still has to be visible.
	LineGatePasses int
	EmptyDiffs     int
	ReportedCounts int
	// RepairsFired and RepairsRescued count the loop: how often a second turn
	// was granted, and how often it passed the golden and the applicable line
	// limit afterwards.
	RepairsFired   int
	RepairsRescued int
	// Commands рахує shell tool calls у завершених runs незалежно від success.
	Commands int
	// FixBefore and FixAfter total the pending go fix hunks over the valid
	// runs that could be read at both ends, FixMeasured counts those runs, and
	// FixClean the ones the toolchain had nothing left to propose for. Runs
	// whose diff could not be taken are left out of all four rather than
	// averaged in as clean.
	FixBefore   int
	FixAfter    int
	FixMeasured int
	FixClean    int
	// LintBefore, LintAfter, LintMeasured and LintClean are the same four
	// readings for the bundled golangci-lint configuration.
	LintBefore                 int
	LintAfter                  int
	LintMeasured               int
	LintClean                  int
	NoNewLint, NewLintMeasured int
	// Cost covers every session that reported one, including the invalid runs:
	// a failed session still spends money, so excluding it would understate
	// what the corpus costs to replay.
	Cost   float64
	Costed int
	// Review is filled on the review corpus only.
	Review reviewSummary
	// Readability sums the readability deltas over the valid runs that carry
	// them. A report written before those fields existed has none, and the
	// summary prints a dash rather than a zero.
	Readability readabilitySum
	Tests       testSizeSum
	Mutation    mutationSum
	// MutationTasks splits Mutation by task.
	MutationTasks map[string]*mutationSum
}

type readabilitySum struct {
	Runs                                   int
	MaxFuncLines, P90FuncLines, MaxNesting int
	EchoDocs, OneCallHelpers, LogAndReturn int
}

// add counts d when every readability field was measured.
func (s *readabilitySum) add(d metrics) {
	fields := []*int{d.MaxFuncLines, d.P90FuncLines, d.MaxNesting, d.EchoDocs, d.OneCallHelpers, d.LogAndReturn}
	if slices.Contains(fields, nil) {
		return
	}
	s.Runs++
	s.MaxFuncLines += *d.MaxFuncLines
	s.P90FuncLines += *d.P90FuncLines
	s.MaxNesting += *d.MaxNesting
	s.EchoDocs += *d.EchoDocs
	s.OneCallHelpers += *d.OneCallHelpers
	s.LogAndReturn += *d.LogAndReturn
}

// line renders the per-run means, or a dash when no run was measured.
func (s *readabilitySum) line(valid int) string {
	if s.Runs == 0 {
		return "readability Δ/run: — (not measured in this report)"
	}
	mean := func(sum int) float64 { return float64(sum) / float64(s.Runs) }
	return fmt.Sprintf("readability Δ/run: max func %.1f, p90 func %.1f, nesting %.2f, echo docs %.2f, one-call helpers %.2f, log-and-return %.2f (%d/%d runs)",
		mean(s.MaxFuncLines), mean(s.P90FuncLines), mean(s.MaxNesting), mean(s.EchoDocs), mean(s.OneCallHelpers), mean(s.LogAndReturn), s.Runs, valid)
}

// skillFired reports whether a run reached the skill its corpus is about. The
// refactor corpus has one owner for every fixture, go-code-refactor. An
// implementation task instead routes to whichever go-* skill owns its topic —
// go-http for a server, go-defensive for a boundary copy — so there the only
// question the summary can ask of every fixture at once is whether the plugin
// was reached at all. Which skill it was stays per-run in the report.
func skillFired(corpus string, skills []string) bool {
	switch corpus {
	case corpusImplement:
		return len(skills) > 0
	case corpusReview:
		return slices.Contains(skills, "go-code-review")
	case corpusPerf:
		return slices.Contains(skills, "go-performance")
	}
	return slices.Contains(skills, "go-code-refactor")
}

// armSkillReads totals the runs' skill-file reads per arm, starting every
// SKILL.md and reference in the arm's tree at zero so that a file no session
// opened is in the report. The control arm has no tree and gets no entry.
func armSkillReads(arms []arm, results []result) map[string]map[string]int {
	totals := map[string]map[string]int{}
	for _, a := range arms {
		if a.dir == "" {
			continue
		}
		total := map[string]int{}
		for _, file := range skillreads.Files(a.dir) {
			total[file] = 0
		}
		totals[a.Name] = total
	}
	for _, r := range results {
		total, ok := totals[r.Arm]
		if !ok {
			continue
		}
		for file, n := range r.SkillReads {
			total[file] += n
		}
	}
	return totals
}

func summarizeArm(rep report, name string) armSummary {
	summary := armSummary{MutationTasks: map[string]*mutationSum{}}
	for _, r := range rep.Results {
		if r.Arm != name {
			continue
		}
		summary.Runs++
		if r.Cost > 0 {
			summary.Cost += r.Cost
			summary.Costed++
		}
		if r.Err != "" {
			summary.Errors++
			continue
		}
		summary.Commands += r.Commands
		if r.Build {
			summary.Build++
		}
		if r.Golden {
			summary.Golden++
		}
		if r.ModelTests == "fail" {
			summary.ModelTestFailures++
		}
		if r.BehaviorFailure {
			summary.BehaviorFailures++
		}
		if r.HarnessFailure {
			summary.HarnessFailures++
		}
		if r.LineGatePass {
			summary.LineGatePasses++
		}
		if r.EmptyDiff {
			summary.EmptyDiffs++
		}
		if r.ReportedCounts {
			summary.ReportedCounts++
		}
		if r.RepairFired {
			summary.RepairsFired++
			if r.Golden && (rep.Corpus != corpusRefactor || r.LineGatePass) {
				summary.RepairsRescued++
			}
		}
		if skillFired(rep.Corpus, r.Skills) {
			summary.SkillFired++
		}
		if !r.Edited {
			summary.NoEdit++
		}
		if r.Leaked {
			summary.Leaked++
		}
		if resultStatus(r) != "ok " {
			continue
		}
		summary.Valid++
		if r.Review != nil {
			summary.Review.add(*r.Review)
		}
		summary.Lines += r.Delta.Lines
		summary.Types += r.Delta.Types
		summary.Interfaces += r.Delta.Interfaces
		summary.Funcs += r.Delta.Funcs
		summary.Closures += r.Delta.Closures
		summary.BodyComments += r.Delta.BodyComments
		summary.Pattern += r.Delta.Pattern
		summary.Exported += r.Delta.Exported
		summary.Branches += r.Delta.Branches
		summary.Suppressions += r.Delta.Suppressions
		summary.Readability.add(r.Delta)
		summary.Tests.add(r.Delta)
		summary.Mutation.addRun(r)
		if summary.MutationTasks[r.Task] == nil {
			summary.MutationTasks[r.Task] = &mutationSum{}
		}
		summary.MutationTasks[r.Task].addRun(r)
		if r.FixHunksBefore != nil && r.FixHunks != nil {
			summary.FixMeasured++
			summary.FixBefore += *r.FixHunksBefore
			summary.FixAfter += *r.FixHunks
			if *r.FixHunks == 0 {
				summary.FixClean++
			}
		}
		if r.LintBefore != nil && r.Lint != nil {
			if r.NewLint != nil {
				summary.NewLintMeasured++
				if *r.NewLint == 0 {
					summary.NoNewLint++
				}
			}
			summary.LintMeasured++
			summary.LintBefore += *r.LintBefore
			summary.LintAfter += *r.Lint
			if *r.Lint == 0 {
				summary.LintClean++
			}
		}
	}
	return summary
}

// printSummary averages structural deltas only over runs that both build and
// pass their model tests (if present) and hidden golden test.
// Failed sessions remain visible in the counts.
func printSummary(rep report) {
	if rep.Remediate {
		printRemediationSummary(rep)
		return
	}
	switch rep.Corpus {
	case corpusReview:
		printReviewSummary(rep)
		return
	case corpusPerf:
		printPerfSummary(rep)
		return
	}
	fmt.Printf("%-24s %5s %6s %5s %8s %7s %7s %7s %6s %6s %9s %6s %8s %7s %7s %6s %8s\n",
		"arm", "runs", "errors", "valid", "Δlines", "Δtypes", "Δiface", "Δfuncs", "Δclos", "Δbcom", "Δpattern", "Δexp", "Δbranch", "build", "golden", "skill", "$/run")
	for _, a := range rep.Arms {
		summary := summarizeArm(rep, a.Name)
		completed := summary.Runs - summary.Errors
		if summary.ModelTestFailures > 0 {
			fmt.Printf("%-24s   %d run(s) failed model tests and were excluded\n", a.Name, summary.ModelTestFailures)
		}
		if summary.Valid == 0 {
			fmt.Printf("%-24s %5d %6d %5d %8s\n", a.Name, summary.Runs, summary.Errors, 0, "no data")
			printRoutingSummary(rep, a.Name)
			continue
		}
		mean := func(sum int) float64 { return float64(sum) / float64(summary.Valid) }
		percent := func(count int) int {
			if completed == 0 {
				return 0
			}
			return 100 * count / completed
		}
		cost := 0.0
		if summary.Costed > 0 {
			cost = summary.Cost / float64(summary.Costed)
		}
		fmt.Printf("%-24s %5d %6d %5d %8.1f %7.2f %7.2f %7.2f %6.2f %6.2f %9.2f %6.2f %8.2f %6d%% %6d%% %5d%% %8.4f\n",
			a.Name, summary.Runs, summary.Errors, summary.Valid,
			mean(summary.Lines), mean(summary.Types), mean(summary.Interfaces), mean(summary.Funcs), mean(summary.Closures), mean(summary.BodyComments), mean(summary.Pattern),
			mean(summary.Exported), mean(summary.Branches),
			percent(summary.Build), percent(summary.Golden), percent(summary.SkillFired), cost)
		if summary.Costed == summary.Runs && summary.Valid > 0 {
			fmt.Printf("%-24s   $%.4f/valid run (total spend over %d runs)\n", "", summary.Cost/float64(summary.Valid), summary.Runs)
		}
		// Neither of these belongs in a column: they are not a worse score, they
		// are a reason to distrust the row above them and go read the report.
		if summary.NoEdit > 0 {
			fmt.Printf("%-24s   %d run(s) changed no file, %d of them deliberately\n", "", summary.NoEdit, summary.EmptyDiffs)
		}
		if summary.Leaked > 0 {
			fmt.Printf("%-24s   %d run(s) referenced the repository and were excluded\n", "", summary.Leaked)
		}
		if summary.HarnessFailures > 0 {
			fmt.Printf("%-24s   %d golden failure(s) were harness collisions, not behavior changes\n", "", summary.HarnessFailures)
		}
		fmt.Printf("%-24s   no LOC growth %d/%d, behavior failures %d, counts reported %d/%d\n",
			"", summary.LineGatePasses, completed, summary.BehaviorFailures, summary.ReportedCounts, completed)
		if summary.Suppressions != 0 {
			fmt.Printf("%-24s   checker suppressions added %+d over %d valid run(s)\n", "", summary.Suppressions, summary.Valid)
		}
		printRoutingSummary(rep, a.Name)
		if m, ok := rep.Efficiency[a.Name]; ok {
			fmt.Printf("%-24s   first-pass successes %d/%d, retained and executed new tests %d/%d\n", "", m.FirstPass, m.Runs, m.Tested, m.Runs)
		}
		if first, measured := contractFirst(rep, a.Name); measured > 0 {
			fmt.Printf("%-24s   contract first: first attempted Go edit targeted a test file in %d/%d runs\n", "", first, measured)
		}
		fmt.Printf("%-24s   %s\n", "", summary.Readability.line(summary.Valid))
		fmt.Printf("%-24s   %s\n", "", summary.Tests.line(summary.Valid))
		if line := summary.Mutation.line(); line != "" {
			fmt.Printf("%-24s   %s\n", "", line)
			fmt.Printf("%-24s   %s\n", "", mutationTasksLine(summary.MutationTasks))
		}
		if summary.FixMeasured > 0 {
			fixMean := func(sum int) float64 { return float64(sum) / float64(summary.FixMeasured) }
			fmt.Printf("%-24s   go fix pending %.2f -> %.2f hunk(s)/run, nothing left to propose in %d/%d\n",
				"", fixMean(summary.FixBefore), fixMean(summary.FixAfter), summary.FixClean, summary.FixMeasured)
		}
		if summary.NewLintMeasured > 0 {
			fmt.Printf("%-24s   no new lint findings in %d/%d\n", "", summary.NoNewLint, summary.NewLintMeasured)
		}
		if summary.LintMeasured > 0 {
			lintMean := func(sum int) float64 { return float64(sum) / float64(summary.LintMeasured) }
			fmt.Printf("%-24s   lint findings %.2f -> %.2f /run, clean in %d/%d\n",
				"", lintMean(summary.LintBefore), lintMean(summary.LintAfter), summary.LintClean, summary.LintMeasured)
		}
		if summary.RepairsFired > 0 {
			fmt.Printf("%-24s   repair turn fired %d time(s), met repair criteria in %d\n",
				"", summary.RepairsFired, summary.RepairsRescued)
		}
	}
}
