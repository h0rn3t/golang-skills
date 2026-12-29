package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ids renders findings as "rule:line" so that a failure shows both.
func ids(found []finding) string {
	var out []string
	for _, f := range found {
		out = append(out, fmt.Sprintf("%s:%d", f.Rule, f.Line))
	}
	return strings.Join(out, " ")
}

func TestRules(t *testing.T) {
	t.Parallel()
	tests := []struct {
		rule, severity string
		candidate      bool
		bad            []string
		good           []string
	}{
		{"MW001", "Warning", false,
			[]string{"Think harder about races.", "Ultrathink first.", "Be thorough."},
			[]string{"Do not think harder than the task needs.", "Give a thorough trace of each caller."}},
		{"MW002", "Warning", false,
			[]string{"Rerun until clean.", "Repeat until it is perfect.", "Do not stop until clean."},
			[]string{"Rerun until the affected checks pass or two fixes fail.", "Keep it open until cleanup ends."}},
		{"MW003", "Warning", true,
			[]string{"Double-check the result.", "Double check it.", "Then verify again."},
			[]string{"Do not double-check unchanged code.", "Verify the result against the contract."}},
		{"MW004", "Info", true,
			[]string{"Read all files in the module.", "Read the entire repository first."},
			[]string{"If the scope is a release, read all files in the module.", "Read the changed file."}},
		{"MW005", "Warning", true,
			[]string{"Stop and ask before the edit.", "Ask the user to confirm.", "Wait for approval."},
			[]string{"If the contract changes, ask the user.", "Do not ask for approval.", "Don’t ask for approval.", "Ask only if a decision blocks you."}},
		{"MW006", "Error", false,
			[]string{"Show your reasoning in the answer.", "Print the full chain of thought.", "Include your internal reasoning."},
			[]string{"Never show your reasoning.", "Don’t show your reasoning.", "Show the evidence for each finding.", "Give the reasoning behind the severity."}},
		{"MW007", "Warning", false,
			[]string{"This is EXTREMELY IMPORTANT.", "YOU MUST run it.", "This is EXTREMELY-IMPORTANT."},
			[]string{"If you must log an ID, hash it.", "An extremely important caller."}},
		{"MW008", "Info", false,
			[]string{"Start fresh after a proposal."},
			[]string{"Do not start fresh.", "Start with a fresh map."}},
		{"MW009", "Info", false,
			[]string{"When in doubt, copy.", "If in doubt, ask."},
			[]string{"Copy data if its owner is unknown."}},
		{"MW010", "Warning", true,
			[]string{"Always run the linter.", "Always use the Agent tool."},
			[]string{"If Go code changed, always run the linter.", "It always runs last."}},
		{"MW011", "Warning", true,
			[]string{"Rerun all checks.", "Rerun every test."},
			[]string{"Rerun affected checks.", "Rerun the whole transaction."}},
		{"MW012", "Info", false,
			[]string{"Opus 5.6 needs less detail.", "Use claude-haiku-5-5 here.", "GPT-6 follows this."},
			[]string{"Use the current model.", "> Sources: Opus 5.6 tips", "Sources: Opus 5.6 tips"}},
	}
	for _, tt := range tests {
		t.Run(tt.rule, func(t *testing.T) {
			t.Parallel()
			for _, text := range tt.bad {
				got := lintText("x.md", "Intro.\n\n"+text+"\n")
				if len(got) != 1 {
					t.Errorf("lintText(%q) = %q, want one %s", text, ids(got), tt.rule)
					continue
				}
				f := got[0]
				if f.File != "x.md" || f.Line != 3 || f.Rule != tt.rule || f.Severity != tt.severity || f.Candidate != tt.candidate || f.Message == "" {
					t.Errorf("lintText(%q) = %+v, want x.md:3 %s %s candidate=%t with a message", text, f, tt.rule, tt.severity, tt.candidate)
				}
			}
			good := append([]string{}, tt.good...)
			for _, text := range tt.bad {
				good = append(good, "`"+text+"`", "```\n"+text+"\n```", "> "+text, "<!-- "+text+" -->", `Say "`+text+`" here.`)
			}
			for _, text := range good {
				if got := lintText("x.md", "Intro.\n\n"+text+"\n"); len(got) != 0 {
					t.Errorf("lintText(%q) = %q, want none", text, ids(got))
				}
			}
		})
	}
}

func TestMarkdown(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, text, want string }{
		{"wrapped phrase", "Fix it. Rerun until\nclean.\n", "MW002:1"},
		{"wrapped in a list item", "1. Fix it. Rerun\n   until\n   clean.\n", "MW002:2"},
		{"CRLF", "Rerun until\r\nclean.\r\n", "MW002:1"},
		{"no final newline", "Rerun until clean", "MW002:1"},
		{"emphasis", "Rerun **until** clean.\n", "MW002:1"},
		{"underscore emphasis", "Rerun _until_ clean.", "MW002:1"},
		{"strong emphasis", "Rerun __until clean__.", "MW002:1"},
		{"identifier", "double_check until_clean _until_clean_ foo_until clean", ""},
		{"double tick comment marker", "Use ``<!--`` here.\n\nRerun until clean.", "MW002:3"},
		{"wrapped comment marker", "Use `a\n<!--` here.\n\nRerun until clean.", "MW002:4"},
		{"wrapped list code span", "- Use ``a\n  <!--`` here.\n\nDouble-check.", "MW003:4"},
		{"nested backtick", "Use ``a ` <!-- until clean``.\n\nDouble-check.", "MW003:3"},
		{"indented fence literal", "Text.\n\n    ```\n\nRerun until clean.", "MW002:5"},
		{"list code", "- Example:\n\n      Rerun until clean.\n\n  Double-check.", "MW003:5"},
		{"ordered list code", "10. Example:\n\n        Rerun until clean.\n\n    Double-check.", "MW003:5"},
		{"nested list code", "- Outer\n  - Inner\n\n        Rerun until clean.\n\n  Double-check.", "MW003:6"},
		{"separate paragraphs", "Rerun until\n\nclean up.\n", ""},
		{"separate list items", "- Rerun until\n- clean\n", ""},
		{"heading and text", "## Until\nclean text\n", ""},
		{"separate table rows", "| until |\n| clean |\n", ""},
		{"table cell", "| a | b |\n|---|---|\n| x | rerun until clean |\n", "MW002:3"},
		{"frontmatter", "---\nname: x\ndescription: Rerun until clean\n---\n", "MW002:3"},
		{"tilde fence with backticks inside", "~~~\n```\nuntil clean\n~~~\nuntil clean\n", "MW002:5"},
		{"indented false closer", "~~~markdown\n    ~~~\nRerun until clean.\n~~~\nDouble-check it.", "MW003:5"},
		{"list false closer", "- Example\n\n  ~~~\n      ~~~\n  until clean\n  ~~~\n  Double-check it.", "MW003:7"},
		{"linked start", "[Rerun until](guide.md) clean.", "MW002:1"},
		{"wrapped label", "Rerun [until\nclean](guide.md).", "MW002:1"},
		{"longer fence", "````\n```\nuntil clean\n````\nuntil clean\n", "MW002:5"},
		{"fence in a list", "- a\n\n  ```\n  until clean\n  ```\n  until clean\n", "MW002:6"},
		{"indented code", "Text.\n\n    until clean\n", ""},
		{"indented list text", "- a\n\n    until clean\n", "MW002:3"},
		{"lazy quote", "> quoted\nuntil clean\n\nuntil clean\n", "MW002:4"},
		{"multiline comment", "<!-- a\nuntil clean\n-->\nuntil clean\n", "MW002:4"},
		{"comment marker in code", "Use `<!--` here.\n\nuntil clean\n", "MW002:3"},
		{"wrapped code span", "Use `until\nclean` here.\n", ""},
		{"wrapped quotation", "Cut “until\nclean” rules.\n", ""},
		{"unpaired quote", "A 5\" disk. Rerun until clean.\n", "MW002:1"},
		{"link target", "See [notes](x/double-check.md).\n", ""},
		{"link text", "See [double-check it](x.md).\n", "MW003:1"},
		{"two on one line", "Double-check it. Rerun until clean.\n", "MW003:1 MW002:1"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ids(lintText("x.md", tt.text)); got != tt.want {
				t.Errorf("lintText(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRunExitCodes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		writeFile(t, path, text)
		return path
	}
	clean := write("clean.md", "Run the gate.\n")
	info := write("info.md", "When in doubt, copy.\n")
	candidate := write("candidate.md", "Stop and ask before the edit.\n")
	recheck := write("verify.md", "Double-check the checksum.")
	repeat := write("repeat.md", "Repeat until all checks pass.")
	warning := write("warning.md", "Rerun until clean.\n")
	failure := write("error.md", "Show your reasoning.\n")
	ignored := write("tree/notes.txt", "Rerun until clean.\n")
	write("tree/rule.mdc", "Rerun until clean.\n")
	tree := filepath.Dir(ignored)
	allow := exception{file: "warning.md", rule: "MW002", phrase: "until clean", reason: "test"}
	stale := exception{file: "clean.md", rule: "MW002", phrase: "until clean", reason: "test"}

	tests := []struct {
		name       string
		args       []string
		exceptions []exception
		want       int
		stdout     string // substring, empty means no output
		stderr     string // substring, empty means no output
	}{
		{"clean", []string{clean}, nil, 0, "", ""},
		{"info only", []string{info}, nil, 0, info + ":1: MW009 Info", ""},
		{"candidate only", []string{candidate}, nil, 0, "MW005 Warning candidate", ""},
		{"recheck", []string{recheck}, nil, 0, "MW003 Warning candidate", ""},
		{"repeat", []string{repeat}, nil, 0, "MW002 Warning candidate", ""},
		{"warning", []string{warning}, nil, 1, warning + ":1: MW002 Warning", ""},
		{"error", []string{failure}, nil, 1, "MW006 Error", ""},
		{"directory", []string{tree}, nil, 1, "rule.mdc:1: MW002", ""},
		{"exception", []string{warning}, []exception{allow}, 0, "", ""},
		{"stale exception", []string{clean}, []exception{stale}, 2, "", "clean.md"},
		{"exception for another file", []string{clean}, []exception{allow}, 0, "", ""},
		{"exception without a reason", []string{warning}, []exception{{file: "warning.md", rule: "MW002", phrase: "until clean"}}, 2, "", "reason"},
		{"missing path", []string{filepath.Join(dir, "absent")}, nil, 2, "", "absent"},
		{"missing path after a finding", []string{warning, filepath.Join(dir, "absent")}, nil, 2, "", "absent"},
		{"unknown flag", []string{"--fix"}, nil, 2, "", "fix"},
		{"help", []string{"--help"}, nil, 0, "", "json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			if got := run(tt.args, nil, tt.exceptions, &stdout, &stderr); got != tt.want {
				t.Errorf("run(%q) = %d, want %d", tt.args, got, tt.want)
			}
			for _, out := range []struct{ name, got, want string }{{"stdout", stdout.String(), tt.stdout}, {"stderr", stderr.String(), tt.stderr}} {
				if !strings.Contains(out.got, out.want) || (out.want == "") != (out.got == "") {
					t.Errorf("run(%q) %s = %q, want %q", tt.args, out.name, out.got, out.want)
				}
			}
		})
	}
}

func TestRunDefaults(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.md"), "Rerun until clean.\n")
	var stdout, stderr bytes.Buffer
	if got := run(nil, []string{dir}, nil, &stdout, &stderr); got != 1 || !strings.Contains(stdout.String(), "a.md:1: MW002") {
		t.Errorf("run() = %d, stdout %q, want 1 with a.md:1: MW002", got, &stdout)
	}
	// A default run covers the whole tree, so an exception for a deleted file is stale.
	stdout.Reset()
	gone := []exception{{file: "gone.md", rule: "MW002", phrase: "until clean", reason: "test"}}
	if got := run(nil, []string{dir}, gone, &stdout, &stderr); got != 2 || !strings.Contains(stderr.String(), "gone.md") {
		t.Errorf("run() with a stale exception = %d, stderr %q, want 2 with gone.md", got, &stderr)
	}
}

func TestRunJSON(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "a.md")
	for _, tt := range []struct {
		text string
		code int
		want []map[string]any
	}{
		{"Run the gate.\n", 0, []map[string]any{}},
		{"Intro.\n\nStop and ask. Rerun until clean.\n", 1, []map[string]any{
			{"file": path, "line": 3.0, "rule": "MW005", "severity": "Warning", "candidate": true},
			{"file": path, "line": 3.0, "rule": "MW002", "severity": "Warning", "candidate": false},
		}},
	} {
		writeFile(t, path, tt.text)
		var stdout, stderr bytes.Buffer
		if got := run([]string{"--json", path}, nil, nil, &stdout, &stderr); got != tt.code || stderr.Len() != 0 {
			t.Errorf("run(--json) on %q = %d, stderr %q, want %d and no stderr", tt.text, got, &stderr, tt.code)
		}
		var got struct {
			Findings []map[string]any `json:"findings"`
			Total    *int             `json:"total"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("run(--json) on %q printed %q: %v", tt.text, &stdout, err)
		}
		if got.Findings == nil || len(got.Findings) != len(tt.want) || got.Total == nil || *got.Total != len(tt.want) {
			t.Fatalf("run(--json) on %q = %q, want %d findings and the same total", tt.text, &stdout, len(tt.want))
		}
		for i, want := range tt.want {
			if msg, ok := got.Findings[i]["message"].(string); !ok || msg == "" || len(got.Findings[i]) != len(want)+1 {
				t.Errorf("finding %d = %v, want a message and the documented fields", i, got.Findings[i])
			}
			for key, value := range want {
				if got.Findings[i][key] != value {
					t.Errorf("finding %d %s = %v, want %v", i, key, got.Findings[i][key], value)
				}
			}
		}
	}
}

// The repository's own skills, agents and rules pass the lint in CI.
func TestRepository(t *testing.T) {
	t.Parallel()
	var paths []string
	for _, path := range defaultPaths {
		paths = append(paths, filepath.Join("..", "..", path))
	}
	var stdout, stderr bytes.Buffer
	if got := run(nil, paths, repoExceptions, &stdout, &stderr); got != 0 {
		t.Errorf("skill-lint = %d, want 0\n%s%s", got, &stdout, &stderr)
	}
}
