package main

import (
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

// No paths or test names enter the benchmark log. Keep identities inside
// the adapter so it can spot a deleted test even in a nonempty test file.
func packageTests(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var ids []string
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") && fn.Name.Name != "TestMain" {
				ids = append(ids, digest([]byte(f.Name.Name+"."+fn.Name.Name)))
			}
		}
	}
	return nonNil(ids)
}

type packageState struct {
	Dir      string   `json:"dir"`
	Run      string   `json:"run"`
	Tests    []string `json:"tests"`
	Pending  []string `json:"pending"`
	Verified bool     `json:"verified"`
}

func editState(session, file string) packageState {
	dir := filepath.Dir(resolve(file))
	p := packageState{Dir: dir, Tests: packageTests(dir), Pending: opencodePending(session, file)}
	var latest generation
	state := filepath.Join(stateBase(), "verification", digest([]byte(session)))
	if readJSON(filepath.Join(state, "latest"), &latest) == nil && latest.Package == dir {
		if r, err := readReceipt(filepath.Join(latest.RunDir, "vet.json")); err == nil && resolve(r.File) == resolve(file) {
			p.Run = latest.RunDir
		}
	}
	return p
}

// Revisit the same receipt generation. Do not execute commands supplied
// by the caller or read arbitrary receipt directories from tool results.
func packageStatus(d event) packageState {
	dir, run := resolve(d.str("dir")), resolve(d.str("run"))
	p := packageState{Dir: dir, Run: run}
	var g generation
	if filepath.Dir(run) != resolve(filepath.Join(stateBase(), "checks")) ||
		readJSON(filepath.Join(run, ".session"), &g) != nil || g.RunDir != run || g.Package != dir ||
		g.State != filepath.Join(resolve(stateBase()), "verification", digest([]byte(d.sessionID()))) {
		return p
	}
	p.Tests = packageTests(dir)
	var stamp string
	if readJSON(filepath.Join(run, "finished.json"), &stamp) == nil && stamp != "" {
		sum, err := finishSnapshot(dir, run)
		p.Verified = err == nil && sum == stamp
	}
	return p
}

// Bind the package confirmation to the inputs of all three toolchains.
func finishSnapshot(dir, run string) (string, error) {
	file := filepath.Join(dir, ".golang-skills-snapshot")
	var parts []string
	for _, check := range []string{"vet", "gofmt", "lint"} {
		config := ""
		if check == "lint" {
			config = filepath.Join(os.Getenv("GOLANG_SKILLS_HOOK_ROOT"), "skills/go-linting/assets/golangci.yml")
		}
		sum, problems, _, _ := snapshot(file, check, config, "all", run)
		if len(problems) > 0 {
			return "", fmt.Errorf("%s: %s", check, strings.Join(problems, ", "))
		}
		parts = append(parts, sum)
	}
	return digest([]byte(strings.Join(parts, "/"))), nil
}

// finishPackage is explicitly invoked by the agent. It confirms a fixed
// baseline only. Repository-wide gates remain the project's responsibility.
func finishPackage(run, dir string) (int, error) {
	run, dir = resolve(run), resolve(dir)
	var g generation
	if filepath.Dir(run) != resolve(filepath.Join(stateBase(), "checks")) || readJSON(filepath.Join(run, ".session"), &g) != nil || g.Package != dir || g.RunDir != run {
		return 1, errors.New("receipt generation does not match the target")
	}
	stamp := filepath.Join(run, "finished.json")
	if err := atomicJSON(stamp, ""); err != nil {
		return 1, err
	}
	before, err := finishSnapshot(dir, run)
	if err != nil {
		return 1, err
	}
	config := filepath.Join(os.Getenv("GOLANG_SKILLS_HOOK_ROOT"), "skills/go-linting/assets/golangci.yml")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 1, err
	}
	format := []string{"gofmt", "-l"}
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".go") {
			format = append(format, "./"+e.Name())
		}
	}
	if len(format) == 2 {
		return 1, errors.New("no Go source files in package")
	}
	checks := [][]string{
		format,
		{"go", "build", "-o", os.DevNull, "."},
		{"go", "vet", "."},
		{"go", "test", "-race", "-count=1", "-json", "."},
		{"golangci-lint", "run", "--allow-parallel-runners", "--path-mode=abs", "--output.text.print-issued-lines=false", "--show-stats=false", ".", "--config", config},
	}
	for _, argv := range checks {
		name := argv[0]
		if name == "go" {
			name = argv[1]
		}
		if name == "golangci-lint" {
			name = "lint"
		}
		if reusablePackageCheck(run, dir, name, config, argv) {
			fmt.Println(name, "current receipt")
			continue
		}
		code, raw, _, err := runCapped(argv, dir, false, 2*time.Minute)
		text := string(raw)
		ran := true
		if name == "test" {
			text, ran = renderTestJSON(text)
		}
		if err != nil || statusFor(name, code, text) != "pass" || !ran {
			return 1, fmt.Errorf("%s incomplete (exit %d, ran=%t): %s", name, code, ran, text)
		}
		fmt.Println(name, "pass")
	}
	after, err := finishSnapshot(dir, run)
	if err != nil {
		return 1, err
	}
	if after != before {
		return 1, errors.New("inputs changed during checks")
	}
	return 0, atomicJSON(stamp, after)
}

func reusablePackageCheck(run, dir, name, config string, argv []string) bool {
	if name != "vet" && name != "lint" {
		return false
	}
	r, err := readReceipt(filepath.Join(run, name+".json"))
	if err != nil || r.Check != name || r.Cwd != dir || r.Scope != (scope{"package", dir}) || r.Filter != "all" || !slices.Equal(argv, r.Command) {
		return false
	}
	if name == "lint" && r.Config != config {
		return false
	}
	ok, _ := current(r, run)
	return ok
}
