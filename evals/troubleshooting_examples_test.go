package evals_test

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestBisectProbe runs the probe from go-troubleshooting on every way a test
// can end. git bisect reads 0 as good, 1 as bad and 125 as skip.
func TestBisectProbe(t *testing.T) {
	section := guidanceRaw(t, "skills/go-troubleshooting/SKILL.md", "Use this probe for an authorized bisect.")
	_, probe, _ := strings.Cut(section, "```bash\n")
	probe, _, ok := strings.Cut(probe, "```")
	if !ok {
		t.Fatal("go-troubleshooting/SKILL.md has no bisect probe")
	}
	probe = replaceOnce(t, probe, "-timeout=2m", "-timeout=3s")
	module := func(body string) string {
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{
			"go.mod":           "module example\n\ngo 1.27\n",
			"pkg/case_test.go": "package pkg\n\nimport (\n\t\"os\"\n\t\"testing\"\n\t\"time\"\n)\n\nvar _, _ = os.Exit, time.Sleep\n\n" + body,
		})
		return dir
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	for name, tt := range map[string]struct {
		body string
		want int
	}{
		"pass":            {"func TestName(t *testing.T) {}", 0},
		"error":           {"func TestName(t *testing.T) { t.Error(\"bad\") }", 1},
		"panic":           {"func TestName(t *testing.T) { panic(\"bad\") }", 1},
		"goroutine panic": {"func TestName(t *testing.T) { go panic(\"bad\"); time.Sleep(time.Minute) }", 1},
		"hang":            {"func TestName(t *testing.T) { select {} }", 1},
		"timeout":         {"func TestName(t *testing.T) { time.Sleep(time.Minute) }", 1},
		"exit":            {"func TestName(t *testing.T) { os.Exit(3) }", 1},
		"skip":            {"func TestName(t *testing.T) { t.Skip() }", 125},
		"missing":         {"func TestOther(t *testing.T) {}", 125},
		"longer name":     {"func TestNameLonger(t *testing.T) { t.Error(\"bad\") }", 125},
		"build failure":   {"func TestName(t *testing.T) { undefined() }", 125},
	} {
		dir := module(tt.body)
		wg.Go(func() {
			cmd := exec.CommandContext(t.Context(), "bash", "-c", probe)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			got := 0
			if exit, ok := errors.AsType[*exec.ExitError](err); ok {
				got = exit.ExitCode()
			} else if err != nil {
				t.Errorf("%s: run probe: %v", name, err)
				return
			}
			if got != tt.want {
				t.Errorf("%s: probe exit = %d, want %d\n%s", name, got, tt.want, out)
			}
		})
	}
}

// guidanceRaw returns the text after marker with its line breaks.
func guidanceRaw(t *testing.T, path, marker string) string {
	t.Helper()
	_, section, ok := strings.Cut(readFile(t, filepath.Join(repoRoot(t), path)), marker)
	if !ok {
		t.Fatalf("%s missing %q", path, marker)
	}
	return section
}
