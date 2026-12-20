package evals_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	fspath "path"
	"testing"
	"testing/fstest"
)

const mandatoryBytes = 50932

type contextSize struct{ words, bytes int }

func (s contextSize) withinBudget(limit int) bool { return s.bytes <= limit }

func measureContext(t *testing.T, files fs.FS, core, extra []string) (contextSize, contextSize, error) {
	t.Helper()
	seen := map[string]bool{}
	var main, total contextSize
	for i, group := range [][]string{core, extra} {
		for _, name := range group {
			if fspath.Ext(name) == "" {
				name = fspath.Join("go-"+name, "SKILL.md")
			}
			name = fspath.Clean(name)
			if seen[name] {
				continue
			}
			b, err := fs.ReadFile(files, name)
			if err != nil {
				return main, total, err
			}
			seen[name] = true
			words := len(bytes.Fields(b))
			total.words += words
			total.bytes += len(b)
			t.Logf("%s words=%d bytes=%d", name, words, len(b))
		}
		if i == 0 {
			main = total
		}
	}
	t.Logf("core=%d/%d extra=%d/%d total=%d/%d", main.words, main.bytes, total.words-main.words, total.bytes-main.bytes, total.words, total.bytes)
	return main, total, nil
}

func TestContextBudget(t *testing.T) {
	t.Run("accounting", func(t *testing.T) {
		files := fstest.MapFS{"go-a/SKILL.md": {Data: []byte("a b")}, "r.md": {Data: []byte("є")}}
		core, total, err := measureContext(t, files, []string{"a"}, []string{"go-a/SKILL.md", "r.md", "./r.md"})
		if err != nil || core != (contextSize{2, 3}) || total != (contextSize{3, 5}) {
			t.Fatal(core, total, err)
		}
		if _, _, err := measureContext(t, files, nil, []string{"missing.md"}); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		if !(contextSize{bytes: 50932}).withinBudget(mandatoryBytes) || (contextSize{bytes: 50933}).withinBudget(mandatoryBytes) {
			t.Fatal("budget must include its endpoint only")
		}
	})
	const (
		handlers    = "go-http/references/HANDLERS.md"
		controls    = "go-security/references/CONTROLS.md"
		ladder      = "go-code-refactor/references/LADDER.md"
		newCode     = "go-code/references/NEW-CODE.md"
		reporting   = "go-style-core/references/REPORTING.md"
		boundary    = "go-security/references/REVIEW.md"
		integration = "go-testing/references/INTEGRATION.md"
	)
	// Charge unconditional extracts to mandatory and all edit scenarios.
	// Limits below include required references and templates at 02f7677.
	edit := []string{"style-core", "testing", "linting", "code"}
	files := os.DirFS(repoRoot(t) + "/skills")
	t.Run("eight", func(t *testing.T) {
		_, total, err := measureContext(t, files, []string{"code-refactor", "code-review", "project-instructions", "security", "http", "performance", "code", "testing"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if total.words >= 20646 {
			t.Errorf("eight skills: %d words, want fewer than 20646", total.words)
		}
	})
	for _, tc := range []struct {
		name        string
		core, extra []string
		limit       int
	}{
		{"mandatory", edit, nil, mandatoryBytes},
		{"function", edit, []string{newCode, ladder, reporting}, 69811},
		{"handler", append(edit, "http", "security"), []string{newCode, ladder, reporting, "defensive", boundary, integration, handlers, controls}, 130707},
		{"refactor", []string{"style-core", "testing", "linting", "code-refactor"}, []string{ladder, reporting, "go-code-refactor/references/BEHAVIOR-TRAPS.md", "go-code-refactor/assets/refactor-report.md"}, 76673},
		{"review", []string{"code-review", "style-core", "http", "testing", "security"}, []string{reporting, boundary, integration, "linting", "go-code-review/assets/review-template.md", handlers, controls}, 110440},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, total, err := measureContext(t, files, tc.core, tc.extra)
			if err != nil {
				t.Fatal(err)
			}
			if !total.withinBudget(tc.limit) {
				t.Errorf("context %d bytes exceeds %d", total.bytes, tc.limit)
			}
		})
	}
}
