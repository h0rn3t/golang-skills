package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestSkillAdvice(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, file, text string
		want             []string
	}{
		{"vague description and advice", "go-x/SKILL.md",
			"---\nname: go-x\ndescription: Helps with Go.\n---\n\nWrite clean code.\n", []string{"SK001:3", "SK002:5"}},
		{"concrete condition and check without a command", "go-x/SKILL.md",
			"---\nname: go-x\ndescription: Use when you change an HTTP handler.\n---\n\nCheck the response code with a test.\n", nil},
		{"folded description", "go-x/SKILL.md",
			"---\nname: go-x\ndescription: >\n  Use when you change\n  a handler.\n---\nRun it.\n", nil},
		{"not a skill file", "go-x/references/a.md", "Write clean code.\n", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, f := range lintText(tt.file, tt.text) {
				got = append(got, fmt.Sprintf("%s:%d", f.Rule, f.Line))
				if f.File != tt.file || !f.Candidate || !strings.Contains(f.Message, ": ") {
					t.Errorf("finding %+v must be a candidate with its file and a fix", f)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("lintText(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}
