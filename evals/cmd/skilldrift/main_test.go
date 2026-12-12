package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCompare(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	put := func(root, name, body string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{a, b} {
		put(dir, "go-one/SKILL.md", "same")
	}
	put(b, "go-other/SKILL.md", "unrelated")
	if got, err := compare(a, b); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	put(a, "go-two/SKILL.md", "new")
	put(a, "go-one/wanted", "new")
	put(b, "go-one/old", "old")
	put(b, "go-one/SKILL.md", "local")
	snapshot, err := inventory(b)
	if err != nil {
		t.Fatal(err)
	}
	got, err := compare(a, b)
	if err != nil || !slices.Equal(got, []string{"changed go-one/SKILL.md", "extra go-one/old", "missing go-one/wanted", "missing go-two"}) {
		t.Fatal(got, err)
	}
	after, err := inventory(b)
	if err != nil || !maps.Equal(after, snapshot) {
		t.Fatal("installation changed", err)
	}
	if _, err := compare(a, filepath.Join(b, "absent")); err == nil {
		t.Fatal("missing directory accepted")
	}
}
