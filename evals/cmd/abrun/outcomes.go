package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Preserve discovery, hooks and executable resources. Only the selected
// skill body changes, in the materialized copy.
func maskSkill(dir, name string) error {
	if filepath.Base(name) != name || !strings.HasPrefix(name, "go-") {
		return errors.New("expected one Go skill ID")
	}
	root, err := os.OpenRoot(filepath.Join(dir, "skills"))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() /* read and write errors are reported directly */ }()
	path := filepath.Join(name, "SKILL.md")
	data, err := root.ReadFile(path)
	if err != nil {
		return err
	}
	header, _, ok := strings.Cut(string(data), "\n---\n")
	if !ok {
		return fmt.Errorf("missing frontmatter in %s", name)
	}
	return root.WriteFile(path, []byte(header+"\n---\n# "+name+"\n"), 0o600)
}

type efficiency struct {
	Runs      int      `json:"runs"`
	Valid     int      `json:"valid"`
	FirstPass int      `json:"first_pass"`
	Tested    int      `json:"retained_and_executed"`
	USD       *float64 `json:"usd_per_valid,omitempty"`
	Tokens    *float64 `json:"input_output_tokens_per_valid,omitempty"`
	Millis    *float64 `json:"session_ms_per_valid,omitempty"`
}

func outcomes(results []result, name string) efficiency {
	var m efficiency
	var usd, tokens, ms float64
	var priced, metered, timed int
	for _, r := range results {
		if r.Arm != name {
			continue
		}
		m.Runs++
		if resultStatus(r) == "ok " {
			m.Valid++
			if !r.RepairFired {
				m.FirstPass++
			}
		}
		if r.Contracts != nil && r.Contracts.Executed > 0 && r.ModelTests == "pass" {
			m.Tested++
		}
		if r.Cost > 0 {
			usd += r.Cost
			priced++
		}
		if s := r.Steps; s != nil {
			if s.MeteredTurns > 0 && s.MeteredTurns == s.Turns {
				tokens += float64(s.InputTokens + s.OutputTokens)
				metered++
			}
			if s.SessionMillis > 0 {
				ms += float64(s.SessionMillis)
				timed++
			}
		}
	}
	perValid := func(total float64, n int) *float64 {
		if m.Valid == 0 || n != m.Runs {
			return nil
		}
		return new(total / float64(m.Valid))
	}
	m.USD = perValid(usd, priced)
	m.Tokens = perValid(tokens, metered)
	m.Millis = perValid(ms, timed)
	return m
}

type contractStats struct {
	Existing         int      `json:"existing"`
	Added            int      `json:"added"`
	Changed          int      `json:"changed"`
	Removed          int      `json:"removed"`
	AssertionChanges []string `json:"assertion_changes,omitempty"`
	Executed         int      `json:"executed"`
	Proven           *bool    `json:"regression_proven,omitempty"`
	Unmeasured       string   `json:"unmeasured,omitempty"`
}

// Count named top-level tests in the target package. A body difference
// flags possible assertion changes for review, without inferring intent.
func testBodies(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		if !entry.Type().IsRegular() {
			return nil, fmt.Errorf("irregular test file %s", entry.Name())
		}
		if files[entry.Name()], err = os.ReadFile(filepath.Join(dir, entry.Name())); err != nil {
			return nil, err
		}
	}
	return testBodiesOf(files)
}

// testBodiesOf is testBodies for files already read, by path in the package.
// Tests in a subdirectory belong to another package and are left out.
func testBodiesOf(files map[string][]byte) (map[string]string, error) {
	bodies := map[string]string{}
	for name, src := range files {
		if !strings.HasSuffix(name, "_test.go") || strings.Contains(name, "/") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && isTestFunc(fn) {
				name := fn.Name.Name
				if _, dup := bodies[name]; dup {
					return nil, fmt.Errorf("ambiguous test %s", name)
				}
				bodies[name] = string(src[fn.Body.Pos()-1 : fn.Body.End()-1])
			}
		}
	}
	return bodies, nil
}

// testOutput joins the text of a go test -json run and keeps lines that are
// not events, such as a linker error.
func testOutput(output []byte) string {
	var b strings.Builder
	for line := range bytes.Lines(output) {
		var e struct{ Action, Output string }
		if json.Unmarshal(line, &e) != nil {
			b.Write(line)
			continue
		}
		b.WriteString(e.Output)
	}
	return b.String()
}

func testNames(output []byte, task, action string) map[string]bool {
	names := map[string]bool{}
	for line := range bytes.Lines(output) {
		var e struct{ Action, Package, Test string }
		if json.Unmarshal(line, &e) == nil && e.Package == "abeval/"+task && e.Action == action && e.Test != "" && !strings.Contains(e.Test, "/") {
			names[e.Test] = true
		}
	}
	return names
}

func inspectContracts(base, dir, task string, output []byte, timeout time.Duration) *contractStats {
	c := &contractStats{}
	before, err := testBodies(base)
	if err != nil {
		c.Unmeasured = err.Error()
		return c
	}
	after, err := testBodies(dir)
	if err != nil {
		c.Unmeasured = err.Error()
		return c
	}
	c.Existing = len(before)
	for name := range before {
		if _, ok := after[name]; !ok {
			c.Removed++
		}
	}
	passed := testNames(output, task, "pass")
	for name, body := range after {
		old, exists := before[name]
		if exists && old == body {
			delete(passed, name)
			continue
		}
		if exists {
			c.Changed++
			if assertionCalls(old) != assertionCalls(body) {
				c.AssertionChanges = append(c.AssertionChanges, name)
			}
		} else {
			c.Added++
		}
		if passed[name] {
			c.Executed++
		}
	}
	slices.Sort(c.AssertionChanges)
	if timeout > 0 && c.Executed > 0 {
		c.Proven, err = probeOriginalTests(base, dir, task, timeout, passed)
		if err != nil {
			c.Unmeasured = err.Error()
		}
	}
	return c
}

// Replay the same retained test files against the original source. A build
// failure cannot establish red-to-green evidence.
func probeOriginalTests(base, dir, task string, timeout time.Duration, passed map[string]bool) (*bool, error) {
	root, err := os.MkdirTemp("", "abrun-original-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(root) /* disposable test module */ }()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module abeval\n\ngo 1.27\n"), 0o600); err != nil {
		return nil, err
	}
	dst := filepath.Join(root, task)
	if err := os.CopyFS(dst, os.DirFS(base)); err != nil {
		return nil, err
	}
	previousTests, err := filepath.Glob(filepath.Join(dst, "*_test.go"))
	if err != nil {
		return nil, err
	}
	for _, path := range previousTests {
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	target, err := os.OpenRoot(dst)
	if err != nil {
		return nil, err
	}
	defer func() { _ = target.Close() /* read and write errors are reported directly */ }()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		if err := target.WriteFile(e.Name(), data, 0o600); err != nil {
			return nil, err
		}
	}
	out, err := goOutput(timeout, root, "test", "-json", "-count=1", "./"+task)
	if err == nil {
		for name := range testNames(out, task, "pass") {
			if passed[name] {
				return new(false), nil
			}
		}
	} else {
		for name := range testNames(out, task, "fail") {
			if passed[name] {
				return new(true), nil
			}
		}
	}
	return nil, errors.New("no matching test outcome on original code")
}

// A change is a review hint. Project-specific helpers can also assert.
func assertionCalls(body string) string {
	src := "package p\nfunc test()" + body
	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
	if err != nil {
		return ""
	}
	var b strings.Builder
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, _ := sel.X.(*ast.Ident)
		switch sel.Sel.Name {
		case "Error", "Errorf", "Fail", "FailNow", "Fatal", "Fatalf":
		default:
			if id == nil || (id.Name != "require" && id.Name != "assert") {
				return true
			}
		}
		b.WriteString(src[call.Pos()-1 : call.End()-1])
		b.WriteByte('\n')
		return true
	})
	return b.String()
}

type contribution struct {
	Pairs       int      `json:"pairs"`
	Loaded      int      `json:"baseline_loaded"`
	ValidDelta  int      `json:"valid_delta"`
	TestedDelta int      `json:"tested_delta"`
	Measured    int      `json:"step_pairs"`
	TurnsDelta  *float64 `json:"mean_turns_delta,omitempty"`
}

// Positive deltas mean more successes, tests or turns with the body present.
func compareBody(results []result, arm arm) contribution {
	type key struct {
		task string
		rep  int
	}
	base := map[key]*result{}
	for i, r := range results {
		if r.Arm == "baseline" {
			base[key{r.Task, r.Rep}] = &results[i]
		}
	}
	var c contribution
	var turns int
	for _, r := range results {
		if r.Arm != arm.Name {
			continue
		}
		b := base[key{r.Task, r.Rep}]
		if b == nil || b.Err != "" || r.Err != "" {
			continue
		}
		c.Pairs++
		if slices.Contains(b.Skills, arm.Ablated) {
			c.Loaded++
		}
		if resultStatus(*b) == "ok " {
			c.ValidDelta++
		}
		if resultStatus(r) == "ok " {
			c.ValidDelta--
		}
		if b.Contracts != nil && b.Contracts.Executed > 0 && b.ModelTests == "pass" {
			c.TestedDelta++
		}
		if r.Contracts != nil && r.Contracts.Executed > 0 && r.ModelTests == "pass" {
			c.TestedDelta--
		}
		if b.Steps != nil && r.Steps != nil {
			c.Measured++
			turns += b.Steps.Turns - r.Steps.Turns
		}
	}
	if c.Measured > 0 {
		c.TurnsDelta = new(float64(turns) / float64(c.Measured))
	}
	return c
}
