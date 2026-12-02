package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTranscriptModel(t *testing.T) {
	t.Parallel()
	// The opus line sits beyond the last transcriptTail bytes, and the
	// padding line the seek cuts in two does not decode.
	pad := `{"type":"user","message":{"content":"` + strings.Repeat("x", transcriptTail) + `"}}`
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "tail read", body: `{"type":"assistant","message":{"model":"claude-opus-5-5"}}` + "\n" + pad + "\n" +
			`{"type":"assistant","message":{"model":"claude-fable-5-2"}}` + "\n", want: "claude-fable-5-2"},
		{name: "assistant beyond the tail", body: `{"type":"assistant","message":{"model":"claude-opus-5-5"}}` + "\n" + pad + "\n"},
		{name: "synthetic skipped", body: `{"type":"assistant","message":{"model":"claude-fable-5-2"}}` + "\n" +
			`{"type":"assistant","message":{"model":"<synthetic>"}}` + "\n", want: "claude-fable-5-2"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "t.jsonl")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := transcriptModel(path); got != tc.want {
				t.Errorf("transcriptModel() = %q, want %q", got, tc.want)
			}
		})
	}
}
