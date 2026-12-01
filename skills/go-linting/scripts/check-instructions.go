package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const version = "1.0.0"

// maxLines is the per-file size Claude Code's memory documentation targets.
const maxLines = 200

type finding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type options struct {
	json, help, version bool
	limit               int
	target              string
}

func usage() {
	fmt.Printf(`check-instructions.sh v%s - Check agent instruction files against the project

USAGE
    bash check-instructions.sh [options] [dir]

DESCRIPTION
    Reads CLAUDE.md, CLAUDE.local.md, AGENTS.md (at any depth, .claude/
    included) and .claude/rules/**/*.md under dir (default .), skipping .git,
    vendor, node_modules, testdata, and other dot directories, and reports
    lines that are stale or that a tool already enforces:

    go-version          the file names Go versions and none is the go directive
                        of the nearest go.mod
    missing-make-target a "make <target>" in code that the Makefile does not
                        define (skipped when the Makefile includes others)
    missing-path        a backticked relative path holding a "/" and ending in
                        a file extension or "/", or an @import, that does not
                        exist
    lint-leakage        a style rule that gofmt, goimports, gci, lll, golines,
                        errcheck, godot, or revive enforces where the
                        golangci-lint config, Makefile, or CI enables it
    deny-rule           a written prohibition on an agent action (rm -rf, git
                        push, --force, --no-verify, reset --hard, .env,
                        terraform apply, kubectl) with no matching deny entry
                        in .claude/settings.json or settings.local.json
    size                a file over %d lines
    directory-tree      a directory tree of five or more lines
    agents-md-unread    an AGENTS.md beside a CLAUDE.md that neither imports
                        nor names it: Claude Code reads only CLAUDE.md

    Exits 0 when nothing is found or no instruction file exists
    ("status":"no_instruction_files" in --json), 1 on findings, 2 on a usage
    error or when the helper does not build.

OPTIONS
    -h, --help       Show this help message
    -v, --version    Show version
    --json           Output results as JSON
    --limit N        Show at most N results (default: all)
`, version, maxLines)
}

func parseArgs(args []string) (options, error) {
	opts := options{target: "."}
	var paths []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			opts.help = true
		case arg == "-v" || arg == "--version":
			opts.version = true
		case arg == "--json":
			opts.json = true
		case arg == "--limit" || strings.HasPrefix(arg, "--limit="):
			value, ok := strings.CutPrefix(arg, "--limit=")
			if !ok {
				i++
				if i == len(args) {
					return opts, errors.New("--limit needs a value")
				}
				value = args[i]
			}
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 {
				return opts, fmt.Errorf("--limit %q: want a non-negative integer", value)
			}
			opts.limit = n
		case strings.HasPrefix(arg, "-"):
			return opts, fmt.Errorf("unknown option %s", arg)
		default:
			paths = append(paths, arg)
		}
	}
	if len(paths) > 1 {
		return opts, errors.New("at most one directory")
	}
	if len(paths) == 1 {
		opts.target = paths[0]
	}
	return opts, nil
}

func main() {
	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	if opts.help {
		usage()
		return
	}
	if opts.version {
		fmt.Printf("check-instructions.sh v%s\n", version)
		return
	}
	root, err := filepath.Abs(opts.target)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		fmt.Fprintf(os.Stderr, "error: %s is not a directory\n", opts.target)
		os.Exit(2)
	}
	files, tree, err := walk(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}

	enf := readEnforcement(root)
	var findings []finding
	for _, f := range files {
		findings = append(findings, checkFile(root, f, enf, tree)...)
	}
	slices.SortFunc(findings, func(a, b finding) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule))
	})
	total := len(findings)
	truncated := opts.limit > 0 && total > opts.limit
	if truncated {
		findings = findings[:opts.limit]
	}

	if opts.json {
		out := struct {
			Findings  []finding `json:"findings"`
			Total     int       `json:"total"`
			Truncated bool      `json:"truncated"`
			Status    string    `json:"status,omitempty"`
		}{Findings: findings, Total: total, Truncated: truncated}
		if out.Findings == nil {
			out.Findings = []finding{}
		}
		if len(files) == 0 {
			out.Status = "no_instruction_files"
		}
		data, err := json.Marshal(out)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(2)
		}
		fmt.Println(string(data))
	} else {
		if len(files) == 0 {
			fmt.Println("No instruction files found.")
		}
		for _, f := range findings {
			fmt.Printf("%s:%d: [%s] %s\n", f.File, f.Line, f.Rule, f.Message)
		}
		if truncated {
			fmt.Printf("... %d more (raise --limit)\n", total-len(findings))
		}
		if len(files) > 0 {
			fmt.Printf("%d finding(s) in %d file(s)\n", total, len(files))
		}
	}
	if total > 0 {
		os.Exit(1)
	}
}

// walk lists the files a coding agent loads as instructions, and every path
// under root as "/rel/path", with a trailing "/" on a directory.
func walk(root string) (files, tree []string, err error) {
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if path != root && (name == "vendor" || name == "node_modules" || name == "testdata" ||
				(strings.HasPrefix(name, ".") && name != ".claude")) {
				return filepath.SkipDir
			}
			tree = append(tree, "/"+filepath.ToSlash(rel)+"/")
			return nil
		}
		tree = append(tree, "/"+filepath.ToSlash(rel))
		switch {
		case name == "CLAUDE.md" || name == "CLAUDE.local.md" || name == "AGENTS.md":
			files = append(files, path)
		case strings.HasSuffix(name, ".md") && strings.Contains(filepath.ToSlash(path), "/.claude/rules/"):
			files = append(files, path)
		}
		return nil
	})
	return files, tree, err
}

// projectDir is the directory a file's relative paths and make targets refer
// to: the parent of its .claude directory, or its own directory.
func projectDir(file string) string {
	slashed := filepath.ToSlash(file)
	if before, _, ok := strings.CutLast(slashed, "/.claude/"); ok {
		return filepath.FromSlash(before)
	}
	return filepath.Dir(file)
}

// nearest returns the first of names found in dir or a parent up to root.
func nearest(dir, root string, names ...string) string {
	for {
		for _, name := range names {
			if p := filepath.Join(dir, name); isFile(p) {
				return p
			}
		}
		if dir == root || !strings.HasPrefix(dir, root) {
			return ""
		}
		dir = filepath.Dir(dir)
	}
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func readText(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func display(path string) string {
	if cwd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(cwd, path); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(path)
}

var (
	fenceRe     = regexp.MustCompile("^\\s*(```|~~~)")
	spanRe      = regexp.MustCompile("`([^`]+)`")
	goVersionRe = regexp.MustCompile(`(?i)\bgo ?1\.\d+\b`)
	minorRe     = regexp.MustCompile(`\b1\.(\d{2})\b`) // in a line that names Go: "Go 1.26 and 1.27"
	directiveRe = regexp.MustCompile(`(?m)^go\s+1\.(\d+)`)
	makeRe      = regexp.MustCompile(`(?:^|[\s;&|(])make\s+([A-Za-z0-9_][A-Za-z0-9_.-]*)`)
	targetRe    = regexp.MustCompile(`(?m)^([A-Za-z0-9_.%/ -]+?)\s*::?(?:[^=]|$)`)
	includeRe   = regexp.MustCompile(`(?m)^-?include\s`)
	pathRe      = regexp.MustCompile(`^(\./)?[A-Za-z0-9_][A-Za-z0-9_.-]*(/[A-Za-z0-9_.-]+)*(\.(go|md|ya?ml|json|sh|mod|sum|toml|txt|sql|proto)|/)$`)
	importRe    = regexp.MustCompile(`(?:^|\s)@([A-Za-z0-9_.~][A-Za-z0-9_./-]*)`)
	denyRe      = regexp.MustCompile(`(?i)\b(?:never|do not|don't|must not)\s+(?:\w+\s+){0,2}?(?:run|use|execute|commit|push|read|open|cat|edit|modify|touch|delete|remove|apply)\b[^.;]*?(rm -rf|git push|force[- ]push|--force|--no-verify|reset --hard|\.env\b|terraform apply|kubectl)`)
)

// leak is a style statement that a formatter or linter enforces.
type leak struct {
	re    *regexp.Regexp
	tools []string
}

var leaks = []leak{
	{regexp.MustCompile(`(?i)tabs for indentation|indent(?:ed|ation)? with tabs|gofmt[- ]formatted|formatted (?:with|by) gofmt`), []string{"gofmt", "gofumpt", "goimports"}},
	{regexp.MustCompile(`(?i)imports? (?:are |must be |should be )?(?:grouped|sorted|ordered)|group(?:ed)? (?:the )?imports|standard[- ]library imports first`), []string{"gci", "goimports"}},
	{regexp.MustCompile(`(?i)line length|lines? (?:shorter than|under|at most|no longer than|<=?) ?\d+|max(?:imum)? line`), []string{"lll", "golines"}},
	{regexp.MustCompile(`(?i)(?:never|don't|do not) ignore (?:returned )?errors|always check (?:returned )?errors|check (?:every|all) errors?`), []string{"errcheck"}},
	{regexp.MustCompile(`(?i)comments? (?:must |should )?end with a period`), []string{"godot"}},
	{regexp.MustCompile(`(?i)document (?:every|all) exported|exported (?:functions|symbols|identifiers|types|names) (?:must|should) (?:have|be documented)`), []string{"revive"}},
}

// standardLinters are golangci-lint v2's default set.
var standardLinters = []string{"errcheck", "govet", "ineffassign", "staticcheck", "unused"}

// enforcement records which tools the project runs.
type enforcement struct {
	other      string // Makefile and CI text
	golangci   string // the golangci-lint config, "" when absent
	disabled   map[string]bool
	defaultOff bool   // default: none
	settings   string // .claude settings, lower-cased
}

func readEnforcement(root string) enforcement {
	enf := enforcement{disabled: map[string]bool{}}
	for _, name := range []string{".golangci.yml", ".golangci.yaml", ".golangci.toml", ".golangci.json"} {
		if text := readText(filepath.Join(root, name)); text != "" {
			enf.golangci = text
			break
		}
	}
	parts := []string{readText(filepath.Join(root, "Makefile")), readText(filepath.Join(root, "makefile")),
		readText(filepath.Join(root, "GNUmakefile")), readText(filepath.Join(root, ".gitlab-ci.yml"))}
	workflows, _ := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.y*ml"))
	for _, w := range workflows {
		parts = append(parts, readText(w))
	}
	enf.other = strings.Join(parts, "\n")
	enf.settings = strings.ToLower(readText(filepath.Join(root, ".claude", "settings.json")) +
		readText(filepath.Join(root, ".claude", "settings.local.json")))

	// A disable: key lists names inline or one per "- " line deeper than the key.
	disableIndent := -1
	for line := range strings.Lines(enf.golangci) {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if disableIndent >= 0 {
			if name, ok := strings.CutPrefix(trimmed, "- "); ok && indent > disableIndent {
				enf.disabled[strings.Trim(name, `"' `)] = true
				continue
			}
			if trimmed != "" {
				disableIndent = -1
			}
		}
		if value, ok := strings.CutPrefix(trimmed, "disable:"); ok {
			value = strings.TrimSpace(value)
			if value == "" {
				disableIndent = indent
			}
			for name := range strings.SplitSeq(strings.Trim(value, "[]"), ",") {
				if name = strings.Trim(name, `"' `); name != "" {
					enf.disabled[name] = true
				}
			}
		}
		if strings.HasPrefix(trimmed, "default:") && strings.Contains(trimmed, "none") {
			enf.defaultOff = true
		}
	}
	return enf
}

func wordIn(text, word string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`).MatchString(text)
}

// enforcer names where tool runs, or returns "".
func (e enforcement) enforcer(tool string) string {
	if e.golangci != "" && !e.disabled[tool] &&
		(wordIn(e.golangci, tool) || (!e.defaultOff && slices.Contains(standardLinters, tool))) {
		return "the golangci-lint config"
	}
	if wordIn(e.other, tool) {
		return "the Makefile or CI"
	}
	return ""
}

// fileCheck holds what the per-line checks of one instruction file read.
type fileCheck struct {
	root, file, dir string
	enf             enforcement
	tree            []string
	makefile        string
	makeKnown       bool // the Makefile includes no other file
	targets         map[string]bool
	out             []finding
}

func (c *fileCheck) add(line int, rule, format string, args ...any) {
	c.out = append(c.out, finding{File: display(c.file), Line: line, Rule: rule, Message: fmt.Sprintf(format, args...)})
}

func checkFile(root, file string, enf enforcement, tree []string) []finding {
	lines := strings.Split(strings.TrimSuffix(readText(file), "\n"), "\n")
	c := &fileCheck{root: root, file: file, dir: projectDir(file), enf: enf, tree: tree, targets: map[string]bool{}}
	if len(lines) > maxLines {
		c.add(maxLines+1, "size", "%d lines; Claude Code's guidance targets under %d per file: move rules for part of the tree to .claude/rules/ with paths:, procedures to a skill", len(lines), maxLines)
	}
	directive := ""
	if gomod := nearest(c.dir, root, "go.mod"); gomod != "" {
		if m := directiveRe.FindStringSubmatch(readText(gomod)); m != nil {
			directive = m[1]
		}
	}
	c.makefile = nearest(c.dir, root, "GNUmakefile", "makefile", "Makefile")
	c.makeKnown = c.makefile != "" && !includeRe.MatchString(readText(c.makefile))
	if c.makeKnown {
		for _, m := range targetRe.FindAllStringSubmatch(readText(c.makefile), -1) {
			for t := range strings.FieldsSeq(m[1]) {
				c.targets[t] = true
			}
		}
	}

	versionLine, versions, matched := 0, []string{}, false
	treeLine, treeLines := 0, 0
	inFence := false
	for i, line := range lines {
		n := i + 1
		if fenceRe.MatchString(line) {
			inFence = !inFence
			continue
		}
		if goVersionRe.MatchString(line) {
			if versionLine == 0 {
				versionLine = n
			}
			for _, m := range minorRe.FindAllStringSubmatch(line, -1) {
				if !slices.Contains(versions, "1."+m[1]) {
					versions = append(versions, "1."+m[1])
				}
				matched = matched || m[1] == directive
			}
		}
		if inFence {
			c.makeTargets(n, line)
		} else {
			for _, m := range spanRe.FindAllStringSubmatch(line, -1) {
				c.makeTargets(n, m[1])
			}
			c.prose(n, line)
		}
		if strings.Contains(line, "├──") || strings.Contains(line, "└──") {
			if treeLine == 0 {
				treeLine = n
			}
			treeLines++
		}
	}
	if directive != "" && versionLine > 0 && !matched {
		c.add(versionLine, "go-version", "names Go %s; the go directive in go.mod is 1.%s", strings.Join(versions, ", "), directive)
	}
	if treeLines >= 5 {
		c.add(treeLine, "directory-tree", "a %d-line directory tree: the agent lists the tree itself, and this copy goes stale", treeLines)
	}
	if filepath.Base(file) == "AGENTS.md" && !strings.Contains(filepath.ToSlash(file), "/.claude/") {
		c.agentsMD()
	}
	return c.out
}

// makeTargets checks each "make <target>" in a piece of code.
func (c *fileCheck) makeTargets(n int, code string) {
	for _, m := range makeRe.FindAllStringSubmatch(code, -1) {
		switch {
		case c.makefile == "":
			c.add(n, "missing-make-target", "make %s, but no Makefile is in %s or above it", m[1], display(c.dir))
		case c.makeKnown && !c.targets[m[1]]:
			c.add(n, "missing-make-target", "make %s: %s defines no %s target", m[1], display(c.makefile), m[1])
		}
	}
}

// prose runs the checks that read a line outside a code block.
func (c *fileCheck) prose(n int, line string) {
	for _, m := range spanRe.FindAllStringSubmatch(line, -1) {
		p := m[1]
		// A shorthand path names the tail of a real one: service/x.go for internal/service/x.go.
		tail := "/" + strings.TrimPrefix(p, "./")
		if strings.Contains(strings.TrimSuffix(p, "/"), "/") && pathRe.MatchString(p) &&
			!exists(filepath.Join(c.dir, p)) && !exists(filepath.Join(filepath.Dir(c.file), p)) &&
			!slices.ContainsFunc(c.tree, func(t string) bool { return strings.HasSuffix(t, tail) }) {
			c.add(n, "missing-path", "%s does not exist", p)
		}
	}
	plain := spanRe.ReplaceAllString(line, "")
	for _, m := range importRe.FindAllStringSubmatch(plain, -1) {
		p := strings.TrimRight(m[1], ".,;:")
		if !strings.HasPrefix(p, "~") && strings.ContainsAny(p, "./") && !exists(filepath.Join(filepath.Dir(c.file), p)) {
			c.add(n, "missing-path", "@%s imports a file that does not exist", p)
		}
	}
	for _, l := range leaks {
		if !l.re.MatchString(plain) {
			continue
		}
		for _, tool := range l.tools {
			if where := c.enf.enforcer(tool); where != "" {
				c.add(n, "lint-leakage", "%s enforces this and %s runs it: delete the line", tool, where)
				break
			}
		}
	}
	if m := denyRe.FindStringSubmatch(line); m != nil {
		if !strings.Contains(c.enf.settings, `"deny"`) || !strings.Contains(c.enf.settings, strings.ToLower(m[1])) {
			c.add(n, "deny-rule", "only the model reads this ban on %s: enforce it with permissions.deny in .claude/settings.json or a PreToolUse hook", m[1])
		}
	}
}

// agentsMD reports an AGENTS.md that a CLAUDE.md beside it hides from Claude Code.
func (c *fileCheck) agentsMD() {
	for _, sibling := range []string{"CLAUDE.md", "CLAUDE.local.md", filepath.Join(".claude", "CLAUDE.md")} {
		p := filepath.Join(filepath.Dir(c.file), sibling)
		info, err := os.Lstat(p)
		if err != nil || info.Mode()&fs.ModeSymlink != 0 || strings.Contains(readText(p), "AGENTS.md") {
			continue
		}
		c.add(1, "agents-md-unread", "Claude Code reads %s instead of this file: import it there with @AGENTS.md or merge the two", sibling)
		return
	}
}
