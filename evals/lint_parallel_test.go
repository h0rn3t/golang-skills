package evals_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestLintScriptsRunBesideAnotherLinter тримає блокування, яке бере інший
// запуск golangci-lint (хук правок або сусідня сесія): скрипти мають
// відпрацювати поруч із ним, а не впасти з "parallel golangci-lint is running".
func TestLintScriptsRunBesideAnotherLinter(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("golangci-lint"); err != nil {
		t.Fatal("golangci-lint not installed; the scripts are checked against it")
	}
	for _, tc := range []struct {
		name, skill, script, want string
		args                      []string
	}{
		{"setup-lint", "go-linting", "setup-lint.sh", `"lint_issues":false`, []string{"--json"}},
		{"pre-review", "go-code-review", "pre-review.sh", `"golangci_lint":{"status":"pass"`, []string{"--json", "./..."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, tmp := t.TempDir(), t.TempDir()
			for name, src := range map[string]string{
				"go.mod":  "module lintlock\n\ngo 1.27\n",
				"lock.go": "// Package lintlock is a clean fixture.\npackage lintlock\n\n// Good returns a stable value.\nfunc Good() int { return 1 }\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			lock, err := os.Create(filepath.Join(tmp, "golangci-lint.lock"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = lock.Close() }) // закриття лише знімає блокування
			if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
				t.Fatalf("lock %s: %v", lock.Name(), err)
			}
			cmd := exec.CommandContext(t.Context(), "bash", append([]string{filepath.Join(repoRoot(t), "skills", tc.skill, "scripts", tc.script)}, tc.args...)...)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "TMPDIR="+tmp)
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), tc.want) {
				t.Errorf("%s beside a running golangci-lint: %v, want exit 0 and %s\n%s", tc.script, err, tc.want, out)
			}
		})
	}
}
