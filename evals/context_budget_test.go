package evals_test

import (
	"os"
	"path/filepath"
	"testing"
)

// The four mandatory files occupied 69,010 bytes at 46d5bcc, including frontmatter.
const mandatoryBytes = 50932

func withinBudget(n int) bool { return n <= mandatoryBytes }

func TestContextBudget(t *testing.T) {
	if !withinBudget(mandatoryBytes) || withinBudget(mandatoryBytes+1) {
		t.Fatal("budget must include its endpoint only")
	}
	size := func(paths ...string) int {
		sum := 0
		for _, name := range paths {
			path := name + "/SKILL.md"
			if filepath.Ext(name) == ".md" {
				path = name
			}
			b, err := os.ReadFile(filepath.Join(repoRoot(t), "skills", path))
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s: %d bytes", path, len(b))
			sum += len(b)
		}
		return sum
	}
	common := size("go-style-core", "go-testing", "go-linting")
	edit := common + size("go-code")
	if !withinBudget(edit) {
		t.Errorf("mandatory edit context %d bytes exceeds %d", edit, mandatoryBytes)
	}
	t.Logf("edit=%d with ladder=%d refactor=%d review=%d HTTP=%d", edit,
		edit+size("go-code-refactor/references/LADDER.md"), common+size("go-code-refactor"),
		size("go-code-review", "go-style-core"), edit+size("go-http", "go-security"))
}
