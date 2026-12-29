// Command skill-lint reports wording in skills, agents and rules that makes a
// capable model repeat work, read too much or ask without need.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// exception allows one phrase that a rule would report. An exception without
// a matching finding is an error, so the list cannot outlive the text.
type exception struct {
	file, rule, phrase, reason string
}

// defaultPaths are relative to evals/, where go -C evals run starts.
var defaultPaths = []string{"../skills", "../agents", "../rules"}

var repoExceptions []exception

func main() {
	os.Exit(run(os.Args[1:], defaultPaths, repoExceptions, os.Stdout, os.Stderr))
}

// run returns 0 without exact Error or Warning findings, 1 with one and 2 on
// a usage, read or exception error. Candidates never change the exit code.
func run(args, defaults []string, exceptions []exception, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("skill-lint", flag.ContinueOnError)
	flags.SetOutput(stderr)
	asJSON := flags.Bool("json", false, "print one JSON object")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	paths := flags.Args()
	whole := len(paths) == 0
	if whole {
		paths = defaults
	}
	found, err := lintPaths(paths, exceptions, whole)
	if err == nil {
		err = write(stdout, found, *asJSON)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "skill-lint:", err) // exit code 2 reports the failure if stderr is closed
		return 2
	}
	if slices.ContainsFunc(found, func(f finding) bool { return !f.Candidate && f.Severity != "Info" }) {
		return 1
	}
	return 0
}

func write(w io.Writer, found []finding, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(w).Encode(struct {
			Findings []finding `json:"findings"`
			Total    int       `json:"total"`
		}{found, len(found)})
	}
	for _, f := range found {
		candidate := ""
		if f.Candidate {
			candidate = " candidate"
		}
		if _, err := fmt.Fprintf(w, "%s:%d: %s %s%s: %s\n", f.File, f.Line, f.Rule, f.Severity, candidate, f.Message); err != nil {
			return err
		}
	}
	return nil
}

// lintPaths checks the Markdown files under paths. Set whole for a run over
// the complete tree: only then is an exception for an absent file stale.
func lintPaths(paths []string, exceptions []exception, whole bool) ([]finding, error) {
	for _, e := range exceptions {
		if e.reason == "" {
			return nil, fmt.Errorf("exception %s %s %q has no reason", e.file, e.rule, e.phrase)
		}
	}
	files, err := markdownFiles(paths)
	if err != nil {
		return nil, err
	}
	used := make([]bool, len(exceptions))
	seen := make([]bool, len(exceptions))
	found := []finding{} // encodes as [] without findings
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(file)
		if err != nil {
			return nil, err
		}
		slash := filepath.ToSlash(abs)
		for i, e := range exceptions {
			seen[i] = seen[i] || strings.HasSuffix(slash, "/"+e.file)
		}
		for _, f := range lintText(file, string(data)) {
			allowed := false
			for i, e := range exceptions {
				if strings.HasSuffix(slash, "/"+e.file) && e.rule == f.Rule && strings.EqualFold(e.phrase, f.phrase) {
					used[i], allowed = true, true
				}
			}
			if !allowed {
				found = append(found, f)
			}
		}
	}
	for i, e := range exceptions {
		if !used[i] && (seen[i] || whole) {
			return nil, fmt.Errorf("stale exception: %s has no %s %q", e.file, e.rule, e.phrase)
		}
	}
	// A reader compares the repeat rules with each other, so list them together.
	slices.SortStableFunc(found, func(a, b finding) int {
		switch {
		case a.Rule == repeatRule && b.Rule != repeatRule:
			return 1
		case a.Rule != repeatRule && b.Rule == repeatRule:
			return -1
		}
		return 0
	})
	return found, nil
}

// markdownFiles returns each named file and every .md and .mdc file under
// each named directory, without duplicates.
func markdownFiles(paths []string) ([]string, error) {
	var files []string
	for _, root := range paths {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			ext := filepath.Ext(path)
			if !d.IsDir() && (path == root || ext == ".md" || ext == ".mdc") && !slices.Contains(files, path) {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}
