package main

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// -cross-tests runs the tests one arm wrote against the implementation another
// arm wrote for the same task and repetition, in both directions. A difference
// between two expectations does not say which one is right, so the outcome
// stays out of golden, first_pass and regression_proven.
//
// The code comes from a model. The throwaway copy, the cleared environment and
// the time limit keep runs apart, but they are no sandbox.

type crossStatus string

const (
	crossPass       crossStatus = "pass"
	crossFail       crossStatus = "fail" // the target behaves differently from what a test expects
	crossNoTests    crossStatus = "no_tests"
	crossSelfFailed crossStatus = "self_check_failed" // the suite does not pass on its own implementation
	crossBuild      crossStatus = "build_failed"
	crossTimeout    crossStatus = "timeout"
	crossIncomplete crossStatus = "incomplete"  // the run ended without evidence for every test
	crossRejected   crossStatus = "rejected"    // a file that must not be copied
	crossMissing    crossStatus = "unavailable" // a session left no tree to use
)

// crossResult is one ordered pair of arms.
type crossResult struct {
	Task   string      `json:"task"`
	Rep    int         `json:"rep"`
	Source string      `json:"source"` // the arm whose tests ran
	Target string      `json:"target"` // the arm whose implementation they ran on
	Status crossStatus `json:"status"`
	// Tests counts the source's own tests that passed the self-check.
	Tests  int      `json:"tests"`
	Failed []string `json:"failed,omitempty"`
	Detail string   `json:"detail,omitempty"`
}

// crossTree is the package a session left, split before the hidden tests are
// added and the scratch directory is removed.
type crossTree struct {
	code  map[string][]byte // the implementation, by slash path in the package
	tests map[string][]byte // _test.go files and testdata
	err   error             // why the tree must not be copied
}

// maxCrossBytes bounds the tree kept in memory for each run.
const maxCrossBytes = 8 << 20

// readCrossTree reads a package without following links.
func readCrossTree(dir string) *crossTree {
	tree := &crossTree{code: map[string][]byte{}, tests: map[string][]byte{}}
	total := 0
	tree.err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", name)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if total += int(info.Size()); total > maxCrossBytes {
			return fmt.Errorf("the package is larger than %d bytes", maxCrossBytes)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(name, "_test.go") || slices.Contains(strings.Split(name, "/"), "testdata") {
			tree.tests[name] = data
		} else {
			tree.code[name] = data
		}
		return checkCrossName(name)
	})
	return tree
}

// checkCrossName accepts a path that stays in the package and does not change
// which module the copy belongs to.
func checkCrossName(name string) error {
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return fmt.Errorf("%q leaves the package", name)
	}
	if base := filepath.Base(name); base == "go.mod" || base == "go.work" {
		return fmt.Errorf("%s would change the module", name)
	}
	return nil
}

// stageCross writes a clean module: the given files and nothing else.
func stageCross(module, task string, parts ...map[string][]byte) error {
	if err := os.WriteFile(filepath.Join(module, "go.mod"), []byte("module abeval\n\ngo 1.27\n"), 0o600); err != nil {
		return err
	}
	dir := filepath.Join(module, task)
	if err := os.Mkdir(dir, 0o750); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() /* write errors are reported directly */ }()
	for _, files := range parts {
		for name, data := range files {
			if err := checkCrossName(name); err != nil {
				return err
			}
			path := filepath.FromSlash(name)
			if err := root.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				return err
			}
			if err := root.WriteFile(path, data, 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

// crossRunner holds what every cross run shares.
type crossRunner struct {
	fixtures string // the corpus directory, for the tests a fixture ships
	timeout  time.Duration
	race     bool
	goEnv    []string
}

func newCrossRunner(o options, fixtures string) (*crossRunner, error) {
	out, err := exec.CommandContext(context.Background(), "go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		return nil, fmt.Errorf("go env returned %d lines, want 2", len(lines))
	}
	return &crossRunner{fixtures: fixtures, timeout: o.timeout, race: o.raceTests, goEnv: []string{
		"PATH=" + os.Getenv("PATH"),
		"GOCACHE=" + strings.TrimSpace(lines[0]), "GOMODCACHE=" + strings.TrimSpace(lines[1]),
		"GOFLAGS=-mod=mod", "GOPROXY=off", "GOTOOLCHAIN=local", "GOWORK=off",
	}}, nil
}

// run tests one staged combination in a directory of its own and removes it.
// limit is go test's own timeout; r.timeout also covers the build.
func (r *crossRunner) run(task string, limit time.Duration, parts ...map[string][]byte) (out []byte, timedOut bool, err error) {
	base, err := os.MkdirTemp("", "abrun-cross-")
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = os.RemoveAll(base) /* disposable copy */ }()
	module, home := filepath.Join(base, "module"), filepath.Join(base, "home")
	for _, dir := range []string{module, home} {
		if err := os.Mkdir(dir, 0o750); err != nil {
			return nil, false, err
		}
	}
	if err := stageCross(module, task, parts...); err != nil {
		return nil, false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	args := []string{"test", "-json", "-count=1", "-vet=off", "-timeout=" + limit.String()}
	if r.race {
		args = append(args, "-race")
	}
	cmd := exec.CommandContext(ctx, "go", append(args, "./"+task)...)
	cmd.Dir = module
	// The operator's variables can hold credentials, so none is passed on.
	cmd.Env = append(slices.Clone(r.goEnv), "HOME="+home, "TMPDIR="+home)
	out, err = groupOutput(cmd)
	timedOut = ctx.Err() != nil || bytes.Contains(out, []byte("panic: test timed out after"))
	return out, timedOut, err
}

// groupOutput runs cmd in its own process group and returns its output once
// the whole group has ended.
func groupOutput(cmd *exec.Cmd) ([]byte, error) {
	ownGroup(cmd)
	cmd.Cancel = func() error { return killGroup(cmd) }
	cmd.WaitDelay = 5 * time.Second // a child that kept the pipe cannot hold the run
	out, err := cmd.CombinedOutput()
	if cmd.Process != nil {
		_ = killGroup(cmd) // children a finished test left; usually none exist
	}
	return out, err
}

// crossSuite is one session's tests after the check on their own code.
type crossSuite struct {
	status crossStatus // "" when the suite can run elsewhere
	detail string
	names  map[string]bool // the session's own tests that passed
	limit  time.Duration
}

// selfCheck runs a session's tests on its own implementation. Tests the
// fixture shipped stay in the suite, but only new or changed ones count.
func (r *crossRunner) selfCheck(task string, tree *crossTree) crossSuite {
	switch {
	case tree == nil:
		return crossSuite{status: crossMissing, detail: "the source session left no tree"}
	case tree.err != nil:
		return crossSuite{status: crossRejected, detail: tree.err.Error()}
	}
	shipped, err := testBodies(filepath.Join(r.fixtures, task))
	if err != nil {
		return crossSuite{status: crossSelfFailed, detail: err.Error()}
	}
	bodies, err := testBodiesOf(tree.tests)
	if err != nil {
		return crossSuite{status: crossSelfFailed, detail: err.Error()}
	}
	maps.DeleteFunc(bodies, func(name, body string) bool { return shipped[name] == body })
	if len(bodies) == 0 {
		return crossSuite{status: crossNoTests}
	}
	start := time.Now()
	out, timedOut, err := r.run(task, r.timeout, tree.code, tree.tests)
	names := testNames(out, task, "pass")
	maps.DeleteFunc(names, func(name string, _ bool) bool { _, own := bodies[name]; return !own })
	switch {
	case timedOut:
		return crossSuite{status: crossSelfFailed, detail: "timed out on its own implementation"}
	case err != nil:
		return crossSuite{status: crossSelfFailed, detail: crossDetail(out, err)}
	case len(names) == 0:
		return crossSuite{status: crossSelfFailed, detail: "no test of the session passed on its own implementation"}
	}
	// A suite that needs far longer on other code hangs there.
	limit := min(3*time.Since(start)+10*time.Second, r.timeout)
	return crossSuite{names: names, limit: limit.Round(time.Millisecond)}
}

// pair runs a checked suite on another session's implementation.
func (r *crossRunner) pair(task string, suite crossSuite, tests map[string][]byte, target *crossTree) crossResult {
	if suite.status != "" {
		return crossResult{Status: suite.status, Detail: suite.detail}
	}
	res := crossResult{Tests: len(suite.names)}
	switch {
	case target == nil:
		res.Status, res.Detail = crossMissing, "the target session left no tree"
		return res
	case target.err != nil:
		res.Status, res.Detail = crossRejected, target.err.Error()
		return res
	}
	out, timedOut, err := r.run(task, suite.limit, target.code, tests)
	passed := testNames(out, task, "pass")
	failed := testNames(out, task, "fail")
	switch {
	case timedOut:
		res.Status, res.Detail = crossTimeout, fmt.Sprintf("no end within %s", suite.limit)
	case err != nil && bytes.Contains(out, []byte(`"Action":"build-fail"`)):
		res.Status, res.Detail = crossBuild, crossDetail(out, err)
	case err != nil && len(failed) > 0:
		res.Status, res.Failed, res.Detail = crossFail, sortedKeys(failed), crossDetail(out, err)
	case err != nil:
		res.Status, res.Detail = crossIncomplete, crossDetail(out, err)
	default:
		for name := range suite.names {
			if !passed[name] {
				res.Failed = append(res.Failed, name)
			}
		}
		if len(res.Failed) > 0 {
			slices.Sort(res.Failed)
			res.Status, res.Detail = crossIncomplete, "no passing event for "+strings.Join(res.Failed, ", ")
			res.Failed = nil
			return res
		}
		res.Status = crossPass
	}
	return res
}

// crossPairs lists every ordered pair of results that share task and
// repetition, as indexes of source and target.
func crossPairs(results []result) [][2]int {
	var pairs [][2]int
	for i, source := range results {
		for j, target := range results {
			if source.Task == target.Task && source.Rep == target.Rep && source.Arm != target.Arm {
				pairs = append(pairs, [2]int{i, j})
			}
		}
	}
	return pairs
}

// crossTests runs every pair. One bad suite or target costs only its pairs.
func crossTests(o options, fixtures string, results []result) ([]crossResult, error) {
	r, err := newCrossRunner(o, fixtures)
	if err != nil {
		return nil, err
	}
	suites := make([]crossSuite, len(results))
	forEach(o.parallel, len(results), func(i int) {
		suites[i] = r.selfCheck(results[i].Task, results[i].crossTree)
	})
	pairs := crossPairs(results)
	out := make([]crossResult, len(pairs))
	forEach(o.parallel, len(pairs), func(i int) {
		source, target := results[pairs[i][0]], results[pairs[i][1]]
		var tests map[string][]byte
		if source.crossTree != nil {
			tests = source.crossTree.tests
		}
		res := r.pair(source.Task, suites[pairs[i][0]], tests, target.crossTree)
		res.Task, res.Rep, res.Source, res.Target = source.Task, source.Rep, source.Arm, target.Arm
		out[i] = res
	})
	slices.SortFunc(out, func(a, b crossResult) int {
		return cmp.Or(cmp.Compare(a.Task, b.Task), cmp.Compare(a.Rep, b.Rep), cmp.Compare(a.Source, b.Source), cmp.Compare(a.Target, b.Target))
	})
	return out, nil
}

// crossDetail is the readable part of a go test -json run, capped for the report.
func crossDetail(out []byte, err error) string {
	const limit = 2000
	var kept []string
	for line := range strings.Lines(testOutput(out)) {
		if trimmed := strings.TrimSpace(line); !strings.HasPrefix(trimmed, "=== ") && !strings.HasPrefix(trimmed, "--- PASS") {
			kept = append(kept, line)
		}
	}
	text := strings.TrimSpace(strings.Join(kept, ""))
	if text == "" {
		text = err.Error()
	}
	if len(text) > limit {
		text = strings.ToValidUTF8(text[:limit], "") + "…"
	}
	return text
}

// printCrossSummary counts the outcomes of each direction. Only pass and fail
// say something about behavior; the rest names why there is no answer.
func printCrossSummary(results []crossResult) {
	fmt.Println("\ncross tests (source tests on target code; not part of golden or first-pass):")
	type direction struct{ source, target string }
	counts := map[direction]map[crossStatus]int{}
	var order []direction
	for _, r := range results {
		d := direction{r.Source, r.Target}
		if counts[d] == nil {
			counts[d] = map[crossStatus]int{}
			order = append(order, d)
		}
		counts[d][r.Status]++
	}
	for _, d := range order {
		c := counts[d]
		fmt.Printf("  %s -> %s: passed %d/%d compared", d.source, d.target, c[crossPass], c[crossPass]+c[crossFail])
		for _, s := range []crossStatus{crossNoTests, crossSelfFailed, crossBuild, crossTimeout, crossIncomplete, crossRejected, crossMissing} {
			if c[s] > 0 {
				fmt.Printf(", %s %d", s, c[s])
			}
		}
		fmt.Println()
	}
	for _, r := range results {
		if r.Status == crossFail {
			fmt.Printf("  differs: %s #%d %s -> %s: %s (check the contract before blaming either side)\n", r.Task, r.Rep, r.Source, r.Target, strings.Join(r.Failed, ", "))
		}
	}
}
