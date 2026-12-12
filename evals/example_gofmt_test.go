package evals_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Each block has a reviewed category, content digest and test or rationale.
// Ordinals are local to the document. A changed or new block needs review.
type exampleEntry struct {
	digest, kind, evidence string
}

func exampleInventory(t *testing.T, root string) map[string]exampleEntry {
	t.Helper()
	tests := map[string]bool{}
	paths, err := filepath.Glob(filepath.Join(root, "evals", "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range paths {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				tests[fn.Name.Name] = true
			}
		}
	}
	entries := map[string]exampleEntry{}
	for _, line := range strings.Split(strings.TrimSpace(readFile(t, filepath.Join(root, "evals/testdata/go-blocks.tsv"))), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 5 || fields[4] == "" {
			t.Fatalf("invalid inventory row %q", line)
		}
		key := fields[0] + "#" + fields[1]
		if _, exists := entries[key]; exists {
			t.Fatalf("duplicate %s", key)
		}
		entry := exampleEntry{fields[2], fields[3], fields[4]}
		switch entry.kind {
		case "executable", "wrapped-fragment":
			if !tests[entry.evidence] {
				t.Errorf("%s missing compilation test %s", key, entry.evidence)
			}
		case "illustrative", "intentionally-invalid":
		default:
			t.Fatalf("%s unknown category %s", key, entry.kind)
		}
		entries[key] = entry
	}
	return entries
}

func TestFileExamplesAreGofmtClean(t *testing.T) {
	root := repoRoot(t)
	entries := exampleInventory(t, root)
	var files []string
	for _, pattern := range []string{"skills/*/SKILL.md", "skills/*/references/*.md"} {
		matches, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatalf("glob %s: %v", pattern, err)
		}
		files = append(files, matches...)
	}

	for _, path := range files {
		rel, _ := filepath.Rel(root, path)
		ordinal := 0
		lines := strings.Split(readFile(t, path), "\n")
		for i := 0; i < len(lines); i++ {
			indent, ok := strings.CutSuffix(lines[i], "```go")
			if !ok || strings.TrimSpace(indent) != "" {
				continue
			}
			start := i + 1
			var block strings.Builder
			for i++; i < len(lines) && strings.TrimSpace(lines[i]) != "```"; i++ {
				block.WriteString(strings.TrimPrefix(lines[i], indent))
				block.WriteByte('\n')
			}
			src := []byte(block.String())
			ordinal++
			key := fmt.Sprintf("%s#%d", filepath.ToSlash(rel), ordinal)
			e, ok := entries[key]
			if !ok || i >= len(lines) {
				t.Errorf("%s:%d unknown or unclosed example %s", rel, start, key)
				continue
			}
			delete(entries, key)
			digest := fmt.Sprintf("%x", sha256.Sum256(src))[:16]
			if digest != e.digest {
				t.Errorf("%s:%d review %s digest %s", rel, start, key, digest)
			}
			if err := validateExampleSyntax(e, src); err != nil {
				t.Errorf("%s:%d %s: %v", rel, start, key, err)
			}
		}
	}
	for key := range entries {
		t.Errorf("stale example %s", key)
	}
}

func validateExampleSyntax(e exampleEntry, src []byte) error {
	if e.kind == "" {
		return fmt.Errorf("unclassified example")
	}
	whole := bytes.HasPrefix(src, []byte("package ")) || bytes.Contains(src, []byte("\npackage "))
	// These two recipes show package declarations followed by calls.
	// Put the calls in a function, matching the compilation fixtures.
	if e.kind == "wrapped-fragment" {
		for _, marker := range []string{"\nmux.HandleFunc(", "\nn, ok := store.Get["} {
			if i := bytes.Index(src, []byte(marker)); i >= 0 && bytes.Contains(src[:i], []byte("\nfunc ")) {
				src = []byte("package example\n" + string(src[:i]) + "\nfunc usage(){" + string(src[i:]) + "\n}")
				break
			}
		}
	}

	got, err := format.Source(src)
	if e.kind == "intentionally-invalid" {
		if err == nil || !strings.Contains(err.Error(), e.evidence) {
			return fmt.Errorf("expected %q, got %v", e.evidence, err)
		}
		return nil
	}
	if err != nil {
		if e.kind == "illustrative" {
			return nil
		}
		return err
	}
	if whole && !bytes.Equal(got, src) {
		return fmt.Errorf("file example is not gofmt-clean; gofmt writes:\n%s", got)
	}
	return nil
}

func TestExampleInventoryRejectsInvalidBlocks(t *testing.T) {
	for _, kind := range []string{"", "executable", "wrapped-fragment"} {
		src := []byte("func broken( {")
		if kind == "" {
			src = []byte("package valid\n")
		}
		if err := validateExampleSyntax(exampleEntry{kind: kind}, src); err == nil {
			t.Errorf("accepted %q example", kind)
		}
	}
}
