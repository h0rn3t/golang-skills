package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestClaudeRunsWithoutOperatorContext pins that a session and the judge get
// neither the operator's CLAUDE.md files nor auto memory: both would reach
// every arm, the control included, on top of the plugin under test.
func TestClaudeRunsWithoutOperatorContext(t *testing.T) {
	bin := t.TempDir()
	cli := filepath.Join(bin, "claude")
	writeTestFile(t, cli, "#!/bin/sh\nprintf '%s %s' \"$CLAUDE_CODE_DISABLE_CLAUDE_MDS\" \"$CLAUDE_CODE_DISABLE_AUTO_MEMORY\"\n")
	if err := os.Chmod(cli, 0o700); err != nil { // the fake CLI has to be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	got, err := claude(time.Minute, t.TempDir())

	if err != nil || string(got) != "1 1" {
		t.Errorf("claude() saw CLAUDE_CODE_DISABLE_CLAUDE_MDS and CLAUDE_CODE_DISABLE_AUTO_MEMORY as %q, err = %v; want \"1 1\"", got, err)
	}
}

// TestGoldenStaysOutOfTheSession фіксує, що сесія review-корпусу бачить лише
// каталог фікстури: ключ, exploit-тести та еталонне виправлення лежать поруч
// у _golden/, який у scratch-дерево потрапляє тільки після сесії, а плагін,
// що копіюється в це дерево, не містить evals/.
func TestGoldenStaysOutOfTheSession(t *testing.T) {
	root := reviewRoot()
	tasks, err := findTasks(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tasks {
		work := t.TempDir()
		// Те саме копіювання, яким runOne готує дерево сесії.
		if err := os.CopyFS(filepath.Join(work, task), os.DirFS(filepath.Join(root, task))); err != nil {
			t.Fatal(err)
		}
		err := filepath.WalkDir(work, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if name == reviewKeyFile || name == reviewFixedDir || name == reviewBaseDir || name == "_golden" {
				t.Errorf("%s: the session tree holds %s", task, path)
			}
			if d.IsDir() {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(data), exploitPrefix) {
				t.Errorf("%s: %s mentions an exploit test", task, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if slices.Contains(pluginSubdirs, "evals") {
		t.Error("the plugin copy a session gets includes evals/, and with it every key")
	}
}
