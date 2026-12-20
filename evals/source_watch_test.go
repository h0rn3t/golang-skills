package evals_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceWatch(t *testing.T) {
	root := repoRoot(t)
	workflow := guidanceText(t, ".github/workflows/source-watch.yml")
	requireGuidance(t, workflow, "cron:", "workflow_dispatch:", "contents: read", "shell: bash", "bash scripts/check-source-versions.sh", "GITHUB_STEP_SUMMARY")
	var pins []struct {
		Repo, Ref, Path string
		Skills          []string
	}
	readJSON(t, filepath.Join(root, "scripts/source-versions.json"), &pins)
	for _, p := range pins {
		for _, skill := range p.Skills {
			if _, err := os.Stat(filepath.Join(root, "skills", skill, "SKILL.md")); err != nil {
				t.Error(err)
			}
		}
	}
	dir := t.TempDir()
	const fake = `#!/bin/bash
set -eu
case "$2" in
  */commits/HEAD) printf '%040d\n' 1 ;;
  */contents/*)
    case "$MODE:$2" in
      mixed:*/go/guide.md*) exit 1 ;;
      invalid:*) echo null ;;
      changed:*ref=*000000000001|mixed:*ref=*000000000001) printf '%040d\n' 2 ;;
      *) printf '%040d\n' 3 ;;
    esac ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode   string
		status int
		want   []string
	}{
		{"same", 0, []string{"OK google/styleguide/go/guide.md", "OK JetBrains/go-modern-guidelines", "OK Djarvur/go-ultimate"}},
		{"changed", 1, []string{"CHANGED [google/styleguide/go/guide.md]", "/compare/", "[reviewed](", "[current](", "/blob/", "go-style-core"}},
		{"mixed", 2, []string{"UNAVAILABLE google/styleguide/go/guide.md", "CHANGED [uber-go/guide/style.md]"}},
		{"invalid", 2, []string{"UNAVAILABLE JetBrains/go-modern-guidelines"}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), "bash", filepath.Join(root, "scripts/check-source-versions.sh"))
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "MODE="+tc.mode)
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) {
				t.Fatal(err)
			}
			if cmd.ProcessState.ExitCode() != tc.status || strings.Count("\n"+string(out), "\n- ") != len(pins) {
				t.Fatalf("exit %v, want %d and one result per source: %s", err, tc.status, out)
			}
			requireGuidance(t, string(out), tc.want...)
		})
	}
}
