package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestHistoricalEditOwners(t *testing.T) {
	for _, tc := range []struct {
		file, body string
		want       []string
	}{
		{"feed.go", `return nil,errors.New("empty")`, []string{"go-error-handling"}},
		{"pool.go", "defer func(){ <-sem }()", []string{"go-defensive"}},
		{"account.go", "var mu sync.Mutex", []string{"go-concurrency"}},
		{"account.go", "slog.ErrorContext(ctx,msg)", []string{"go-logging"}},
		{"profile.go", "errors.New(msg);var mu sync.Mutex;defer func(){}()", []string{"go-error-handling", "go-concurrency", "go-defensive"}},
		{"sync_test.go", "func TestSync(t *testing.T){}", []string{"go-testing"}},
		{"sync.go", `import "crypto/rand"`, []string{"go-security"}},
		{"sync.go", "// crypto/rand.Read", []string{"go-security"}},
	} {
		if got := hints(tc.file, tc.body); !slices.Equal(got, tc.want) {
			t.Errorf("%s %q: %v", tc.file, tc.body, got)
		}
	}
}

func TestCompactEvidence(t *testing.T) {
	root, state := t.TempDir(), t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"style-core", "testing", "linting"} {
		write(filepath.Join(root, "skills/go-"+name+"/SKILL.md"), "<!-- compact-owner -->"+name+"<!-- /compact-go -->")
	}
	code := filepath.Join(root, "skills/go-code/SKILL.md")
	write(code, "<!-- compact-go-v1 -->style-core\n\ntesting\n\nlinting<!-- /compact-go -->")
	write(filepath.Join(state, "local-package"), root)
	if compactCurrent(root, state) {
		t.Fatal("unobserved")
	}
	write(filepath.Join(state, "embedded"), compactVersion(root))
	if !compactCurrent(root, state) || compactCurrent(root, t.TempDir()) {
		t.Fatal("session scope")
	}
	write(filepath.Join(root, ".claude-plugin/plugin.json"), `{"version":"2"}`)
	if compactCurrent(root, state) {
		t.Fatal("changed plugin")
	}
	write(code, "<!-- compact-go-v1 -->partial<!-- /compact-go -->")
	if compactVersion(root) != "" {
		t.Fatal("partial block")
	}
}
