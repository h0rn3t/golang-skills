package helpers

import "testing"

func mustParse(t *testing.T, s string) int {
	if s == "" {
		t.Fatal("empty input")
	}
	return len(s)
}

func mustParseMarked(t *testing.T, s string) int {
	t.Helper()
	if s == "" {
		t.Fatal("empty input")
	}
	return len(s)
}

func TestParse(t *testing.T) {
	if mustParse(t, "ab")+mustParseMarked(t, "c") != 3 {
		t.Error("wrong length")
	}
}
