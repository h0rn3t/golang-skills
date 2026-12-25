package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The -mutants score asks what the tests a session wrote are worth: small bugs
// are injected into the production code it left, one at a time, and its own
// tests run against each. Compilation failures earn no detection credit.
var (
	// flipped negates a comparison.
	flipped = map[token.Token]token.Token{
		token.EQL: token.NEQ, token.NEQ: token.EQL,
		token.LSS: token.GEQ, token.GEQ: token.LSS,
		token.GTR: token.LEQ, token.LEQ: token.GTR,
	}
	// boundary moves a relational comparison's edge by one.
	boundary = map[token.Token]token.Token{
		token.LSS: token.LEQ, token.LEQ: token.LSS,
		token.GTR: token.GEQ, token.GEQ: token.GTR,
	}
)

// mutant is one injected bug.
type mutant struct {
	file string // relative to the package directory
	line int
	col  int
	kind string
	src  []byte // the whole file with the bug in place
}

// Outcomes of one mutant. Only caught and survived ones are in the rate.
const (
	mutantCaught    = "caught"
	mutantSurvived  = "survived"
	mutantExcluded  = "excluded"  // not a defect: it does not build, or it is proven equivalent
	mutantUncertain = "uncertain" // the run failed, but no test did
	mutantNotRun    = "not_run"
)

// Reasons of the outcomes that are not self-explanatory.
const (
	reasonBuild       = "build_failure"
	reasonEquivalent  = "equivalent"
	reasonNoTests     = "no_tests"
	reasonTimeout     = "timeout"
	reasonPanic       = "panic"
	reasonNoEvidence  = "no_test_failure"
	reasonInterrupted = "interrupted"
)

// Evidence of a mutationScore. Older reports carry none, which proves nothing.
const (
	mutationComplete = "complete"
	mutationPartial  = "partial"
)

// mutationAttempt is the outcome of one sampled mutant. Index is its one-based
// place in the sample, so two mutants of one position stay apart.
type mutationAttempt struct {
	Index   int    `json:"index"`
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Kind    string `json:"kind"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
}

// mutationScore is how many injected bugs one run's own tests caught. A run
// that left no tests catches none, and lists no survivors.
type mutationScore struct {
	Total    int      `json:"total"` // caught and survived mutants only
	Caught   int      `json:"caught"`
	Tests    bool     `json:"tests"`
	Excluded []string `json:"excluded,omitempty"`
	Survived []string `json:"survived,omitempty"` // file:line kind
	// Evidence is mutationPartial when a sampled mutant is uncertain or not run.
	Evidence string `json:"evidence,omitempty"`
	// Sites counts the mutants the changed lines allow; Attempts is the sample.
	Sites    int               `json:"sites,omitempty"`
	Attempts []mutationAttempt `json:"attempts,omitempty"`
}

// record sets the outcome of attempt i and updates the totals.
func (s *mutationScore) record(i int, outcome, reason string) {
	a := &s.Attempts[i]
	a.Outcome, a.Reason = outcome, reason
	name := fmt.Sprintf("%s:%d %s", a.File, a.Line, a.Kind)
	switch outcome {
	case mutantCaught:
		s.Total++
		s.Caught++
	case mutantSurvived:
		s.Total++
		if s.Tests {
			s.Survived = append(s.Survived, name)
		}
	case mutantExcluded:
		s.Excluded = append(s.Excluded, name+" "+strings.ReplaceAll(reason, "_", " "))
	case mutantUncertain:
		s.Evidence = mutationPartial
	}
}

// mutants returns every bug the operators can inject into one production
// file, in the order ast.Inspect reaches the sites.
func mutants(name string, src []byte) ([]mutant, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	tf := fset.File(file.Pos())
	var out []mutant
	add := func(kind string, pos, end token.Pos, text string) {
		mutated := slices.Concat(src[:tf.Offset(pos)], []byte(text), src[tf.Offset(end):])
		out = append(out, mutant{file: name, line: tf.Line(pos), col: tf.Position(pos).Column, kind: kind, src: mutated})
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			end := n.OpPos + token.Pos(len(n.Op.String()))
			if op, ok := flipped[n.Op]; ok {
				add("flip", n.OpPos, end, op.String())
			}
			if op, ok := boundary[n.Op]; ok {
				add("boundary", n.OpPos, end, op.String())
			}
		case *ast.ReturnStmt:
			for _, value := range n.Results {
				if id, ok := value.(*ast.Ident); ok {
					switch id.Name {
					case "true", "false":
						add("flip-return", id.Pos(), id.End(), "!"+id.Name)
					case "err":
						add("drop-error", id.Pos(), id.End(), "nil")
					}
				}
			}
		case *ast.ExprStmt:
			if _, ok := n.X.(*ast.CallExpr); ok {
				text := string(src[tf.Offset(n.Pos()):tf.Offset(n.End())])
				add("drop-call", n.Pos(), n.End(), "if false { "+text+" }")
			}
		case *ast.IfStmt:
			// For an empty then branch without else, forcing the condition to
			// false preserves evaluation and all effects. Exclude that no-op.
			if len(n.Body.List) == 0 && n.Else == nil {
				return true
			}
			// The condition is still evaluated, so what it declares and calls
			// stays used; only the body stops running.
			cond := src[tf.Offset(n.Cond.Pos()):tf.Offset(n.Cond.End())]
			add("drop-if", n.Cond.Pos(), n.Cond.End(), "("+string(cond)+") && false")
		}
		return true
	})
	return out, nil
}

func changedMutants(name, before, after string) ([]mutant, error) {
	if before == after {
		return nil, nil
	}
	if before == "" {
		return mutants(name, []byte(after))
	}
	a, b := splitLines(before), splitLines(after)
	if len(a) > 0 && len(b) > 4_000_000/len(a) {
		return nil, fmt.Errorf("diff budget exceeded for %s", name)
	}
	changed := map[int]bool{}
	line := 0
	for _, row := range lineDiff(a, b) {
		if row[0] != '-' {
			line++
		}
		if row[0] == '+' {
			changed[line] = true
		}
	}
	ms, err := mutants(name, []byte(after))
	return slices.DeleteFunc(ms, func(m mutant) bool { return !changed[m.line] }), err
}

// pickMutants returns at most limit of ms, evenly spaced, so a cap samples the
// whole package and not its first file.
func pickMutants(ms []mutant, limit int) []mutant {
	if len(ms) <= limit {
		return ms
	}
	picked := make([]mutant, limit)
	for i := range picked {
		picked[i] = ms[i*len(ms)/limit]
	}
	return picked
}

// noImports makes every import unresolved. The equivalence proof needs only
// local variables and constants, and a type it cannot resolve proves nothing.
type noImports struct{}

func (noImports) Import(string) (*types.Package, error) {
	return nil, errors.New("imports are not loaded")
}

// equivalentBoundaries finds the comparisons whose boundary mutation cannot
// change behavior: `if x > max { x = max }` assigns x its own value when both
// are equal. The proof holds for a local integer or string, a body that is only
// that assignment, and a condition without effects. A float is left out,
// because -0 and 0 are equal and differ.
func equivalentBoundaries(sources map[string]string) map[token.Position]bool {
	fset := token.NewFileSet()
	packages := map[string][]*ast.File{}
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		file, err := parser.ParseFile(fset, name, sources[name], parser.SkipObjectResolution)
		if err != nil {
			continue // changedMutants reports it
		}
		packages[path.Dir(name)] = append(packages[path.Dir(name)], file)
	}
	found := map[token.Position]bool{}
	for dir, files := range packages {
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
		conf := types.Config{Importer: noImports{}, Error: func(error) { /* unresolved imports are expected */ }}
		pkg, _ := conf.Check(dir, fset, files, info) // the same errors; info keeps what resolved
		for _, file := range files {
			ast.Inspect(file, func(n ast.Node) bool {
				if stmt, ok := n.(*ast.IfStmt); ok {
					for _, op := range clampEdges(info, pkg, stmt) {
						at := fset.Position(op)
						at.Offset = 0 // callers know the line and column only
						found[at] = true
					}
				}
				return true
			})
		}
	}
	return found
}

// clampEdges returns the operators in stmt's condition that compare the
// assigned variable with the value that stmt assigns to it.
func clampEdges(info *types.Info, pkg *types.Package, stmt *ast.IfStmt) []token.Pos {
	if stmt.Else != nil || len(stmt.Body.List) != 1 {
		return nil
	}
	assign, ok := stmt.Body.List[0].(*ast.AssignStmt)
	if !ok || assign.Tok != token.ASSIGN || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return nil
	}
	same := func(a, b ast.Expr) bool {
		if x, y := info.Types[a].Value, info.Types[b].Value; x != nil && y != nil {
			return x.Kind() == y.Kind() && constant.Compare(x, token.EQL, y)
		}
		v := localVar(info, pkg, a)
		return v != nil && v == localVar(info, pkg, b)
	}
	if localVar(info, pkg, assign.Lhs[0]) == nil || !same(assign.Rhs[0], assign.Rhs[0]) {
		return nil
	}
	var edges []token.Pos
	var pure func(e ast.Expr) bool
	pure = func(e ast.Expr) bool {
		e = ast.Unparen(e)
		if info.Types[e].Value != nil || localVar(info, pkg, e) != nil {
			return true
		}
		n, ok := e.(*ast.BinaryExpr)
		if !ok || !pure(n.X) || !pure(n.Y) {
			return false
		}
		if _, relational := boundary[n.Op]; relational {
			x, limit := assign.Lhs[0], assign.Rhs[0]
			if same(n.X, x) && same(n.Y, limit) || same(n.Y, x) && same(n.X, limit) {
				edges = append(edges, n.OpPos)
			}
			return true
		}
		return n.Op == token.LAND || n.Op == token.LOR || n.Op == token.EQL || n.Op == token.NEQ
	}
	if !pure(stmt.Cond) {
		return nil
	}
	return edges
}

// localVar is the local integer or string variable that e names, or nil: two
// reads of anything else can differ.
func localVar(info *types.Info, pkg *types.Package, e ast.Expr) types.Object {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := info.Uses[id].(*types.Var)
	if !ok || v.Parent() == nil || v.Parent() == pkg.Scope() {
		return nil
	}
	if b, ok := v.Type().Underlying().(*types.Basic); !ok || b.Info()&(types.IsInteger|types.IsString) == 0 {
		return nil
	}
	return v
}

// scoreMutants injects up to limit bugs into the package the run left in
// work/taskName and runs the run's own tests against each. The tests run in a
// throwaway copy of the module, so work stays as the session left it. hasTests
// is whether the run left any test: without one every mutant is missed and
// nothing is executed. Tests that fail before any bug is injected are an
// error, since a red suite catches every mutant for no reason. An error during
// the series comes with the score so far; the other mutants are not run.
func scoreMutants(timeout time.Duration, work, taskName string, limit int, hasTests bool, original map[string]string) (*mutationScore, error) {
	sources, err := productionSources(filepath.Join(work, taskName))
	if err != nil {
		return nil, err
	}
	var all []mutant
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		ms, err := changedMutants(name, original[name], sources[name])
		if err != nil {
			return nil, err
		}
		all = append(all, ms...)
	}
	score := &mutationScore{Tests: hasTests, Evidence: mutationComplete, Sites: len(all)}
	all = pickMutants(all, limit)
	equivalent := equivalentBoundaries(sources)
	runnable := 0
	for i, m := range all {
		score.Attempts = append(score.Attempts, mutationAttempt{Index: i + 1, File: m.file, Line: m.line, Column: m.col, Kind: m.kind, Outcome: mutantNotRun, Reason: reasonInterrupted})
		at := token.Position{Filename: m.file, Line: m.line, Column: m.col}
		switch {
		case m.kind == "boundary" && equivalent[at]:
			score.record(i, mutantExcluded, reasonEquivalent)
		case !hasTests:
			score.record(i, mutantSurvived, reasonNoTests)
		default:
			runnable++
		}
	}
	if runnable == 0 {
		return score, nil
	}

	probe, err := os.MkdirTemp("", "abrun-mutate-")
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = os.RemoveAll(probe) // best-effort cleanup of the mutation copy
	}()
	// MkdirTemp already created the directory, and CopyFS refuses to overwrite,
	// so the copy goes into a fresh child.
	root := filepath.Join(probe, "module")
	if err := os.CopyFS(root, os.DirFS(work)); err != nil {
		return nil, err
	}
	// The mutated condition `(c) && false` is what vet's bool check is for.
	args := []string{"test", "-count=1", "-vet=off", "./" + taskName + "/..."}
	start := time.Now()
	if err := goCmd(timeout, root, args...); err != nil {
		return nil, fmt.Errorf("tests fail before any mutant: %w", err)
	}
	// A dropped break condition loops forever. go test's own timeout names the
	// cause; timeout also covers the build and ends the whole process group.
	args = append(args, "-json", "-timeout="+(3*time.Since(start)+10*time.Second).Round(time.Second).String())
	for i, m := range all {
		if score.Attempts[i].Outcome != mutantNotRun {
			continue
		}
		file := filepath.Join(root, taskName, m.file)
		if err := os.WriteFile(file, m.src, 0o600); err != nil {
			score.Evidence = mutationPartial
			return score, fmt.Errorf("inject mutant %s:%d: %w", m.file, m.line, err)
		}
		outcome, reason := mutantOutcome(timeout, root, args)
		score.record(i, outcome, reason)
		if err := restoreSources(filepath.Join(root, taskName), m.file, sources); err != nil {
			// The last mutant leaves nothing to run, so its series is whole.
			if slices.ContainsFunc(score.Attempts, func(a mutationAttempt) bool { return a.Outcome == mutantNotRun }) {
				score.Evidence = mutationPartial
			}
			return score, fmt.Errorf("restore after mutant %s:%d: %w", m.file, m.line, err)
		}
	}
	return score, nil
}

// mutantOutcome runs the tests on the mutant in place. Only a failing test
// proves a detection: a package can also fail before or outside its tests.
func mutantOutcome(timeout time.Duration, root string, args []string) (outcome, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	out, err := groupOutput(cmd)
	text := testOutput(out)
	switch {
	case err == nil:
		return mutantSurvived, ""
	case testAction(out, "fail"):
		return mutantCaught, ""
	case bytes.Contains(out, []byte(`"Action":"build-fail"`)):
		return mutantExcluded, reasonBuild
	case ctx.Err() != nil || strings.Contains(text, "panic: test timed out after"):
		return mutantUncertain, reasonTimeout
	case strings.HasPrefix(text, "panic: ") || strings.Contains(text, "\npanic: "):
		return mutantUncertain, reasonPanic
	}
	return mutantUncertain, reasonNoEvidence
}

// restoreSources puts the mutated file back and checks that the tests left
// every production file as the session wrote it.
func restoreSources(dir, name string, sources map[string]string) error {
	if err := os.WriteFile(filepath.Join(dir, name), []byte(sources[name]), 0o600); err != nil {
		return err
	}
	left, err := productionSources(dir)
	if err != nil {
		return err
	}
	if !maps.Equal(left, sources) {
		return errors.New("the tests changed the production files")
	}
	return nil
}

// mutationSum totals the mutation scores of an arm's valid runs. Over every
// run the rate falls when a session writes no test; over the runs that left
// tests it says how sharp those tests are.
type mutationSum struct {
	Runs, Total, Caught     int
	Excluded                int
	TestedRuns, TestedTotal int
	// Runs whose sample was not fully measured, whose older report does not
	// say, and those without any score.
	Partial, Unknown, Unmeasured int
	// Reasons counts the attempts outside the rate by "outcome reason".
	Reasons map[string]int
}

func (s *mutationSum) add(m *mutationScore) {
	if m == nil {
		return
	}
	s.Runs++
	s.Total += m.Total
	s.Caught += m.Caught
	s.Excluded += len(m.Excluded)
	if m.Tests {
		s.TestedRuns++
		s.TestedTotal += m.Total
	}
	switch m.Evidence {
	case mutationComplete:
	case mutationPartial:
		s.Partial++
	default:
		s.Unknown++
	}
	for _, a := range m.Attempts {
		if a.Outcome == mutantCaught || a.Outcome == mutantSurvived {
			continue
		}
		if s.Reasons == nil {
			s.Reasons = map[string]int{}
		}
		s.Reasons[a.Outcome+" "+a.Reason]++
	}
}

// addRun counts one valid run. An interrupted series keeps its score, so only
// a run without one is unmeasured.
func (s *mutationSum) addRun(r result) {
	s.add(r.Mutation)
	if r.Mutation == nil && r.MutationUnmeasured != "" {
		s.Unmeasured++
	}
}

// line renders both rates, or "" when -mutants was off.
func (s *mutationSum) line() string {
	if s.Runs+s.Unmeasured == 0 {
		return ""
	}
	line := fmt.Sprintf("mutants caught: %s over %d run(s); where the run left tests: %s over %d",
		caughtRate(s.Caught, s.Total), s.Runs, caughtRate(s.Caught, s.TestedTotal), s.TestedRuns)
	var skipped []string
	for _, reason := range slices.Sorted(maps.Keys(s.Reasons)) {
		skipped = append(skipped, fmt.Sprintf("%s %d", reason, s.Reasons[reason]))
	}
	if len(skipped) == 0 && s.Excluded > 0 { // an older report has no attempts
		skipped = []string{fmt.Sprintf("excluded %d", s.Excluded)}
	}
	if len(skipped) > 0 {
		line += "; mutants not counted: " + strings.Join(skipped, ", ")
	}
	if s.Partial+s.Unknown+s.Unmeasured > 0 {
		line += fmt.Sprintf("; coverage: complete %d run(s), partial %d, unknown %d, unmeasured %d",
			s.Runs-s.Partial-s.Unknown, s.Partial, s.Unknown, s.Unmeasured)
	}
	return line
}

// mutationTasksLine renders the rate of each task; the parts add up to the
// arm's line.
func mutationTasksLine(tasks map[string]*mutationSum) string {
	var parts []string
	for _, task := range slices.Sorted(maps.Keys(tasks)) {
		s := tasks[task]
		if s.Runs+s.Unmeasured == 0 {
			continue
		}
		part := fmt.Sprintf("%s %d/%d", task, s.Caught, s.Total)
		if s.Total == 0 {
			part = task + " —"
		}
		if s.Partial+s.Unknown+s.Unmeasured > 0 {
			part += " (incomplete)"
		}
		parts = append(parts, part)
	}
	return "mutants by task: " + strings.Join(parts, ", ")
}

// caughtRate renders caught of total as "50% (3/6)".
func caughtRate(caught, total int) string {
	if total == 0 {
		return "— (0/0)"
	}
	return fmt.Sprintf("%d%% (%d/%d)", 100*caught/total, caught, total)
}
