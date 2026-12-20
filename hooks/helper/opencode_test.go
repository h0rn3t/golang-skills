package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOpencodePayload(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		in        event
		wantEvent string
		wantTool  string
		wantInput event
		scripts   []string
	}{
		{name: "start", in: event{"event": "start"}, wantEvent: "SessionStart", scripts: []string{"go-restraint-ladder.sh", "go-subagent-routing.sh"}},
		{name: "prompt", in: event{"event": "prompt", "prompt": "refactor"}, wantEvent: "UserPromptSubmit", scripts: []string{"go-prompt-routing.sh", "go-restraint-ladder.sh"}},
		{
			name:      "edit before",
			in:        event{"event": "before", "tool": "edit", "tool_input": map[string]any{"path": "a.go", "oldString": "x", "newString": "y"}},
			wantEvent: "PreToolUse", wantTool: "Edit",
			wantInput: event{"file_path": "a.go", "old_string": "x", "new_string": "y"},
			scripts:   []string{"go-code-routing.sh"},
		},
		{
			name:      "write after",
			in:        event{"event": "after", "tool": "write", "tool_input": map[string]any{"path": "a.go", "content": "package a"}},
			wantEvent: "PostToolUse", wantTool: "Write",
			wantInput: event{"file_path": "a.go", "content": "package a"},
			scripts:   []string{"go-vet-on-edit.sh"},
		},
		{
			name:      "skill after",
			in:        event{"event": "after", "tool": "skill", "tool_input": map[string]any{"id": "go-style-core"}},
			wantEvent: "PostToolUse", wantTool: "Skill",
			wantInput: event{"skill": "go-style-core"},
			scripts:   []string{"go-code-routing.sh"},
		},
		{
			name:      "shell before",
			in:        event{"event": "before", "tool": "shell", "tool_input": map[string]any{"command": "go test ./..."}},
			wantEvent: "PreToolUse", wantTool: "Bash",
			wantInput: event{"command": "go test ./..."},
			scripts:   []string{"go-verification-routing.sh"},
		},
		{name: "shell after reaches no hook", in: event{"event": "after", "tool": "shell", "tool_input": map[string]any{"command": "ls"}}},
		{name: "read before reaches no hook", in: event{"event": "before", "tool": "read", "tool_input": map[string]any{"path": "a.go"}}},
		{name: "unknown tool", in: event{"event": "before", "tool": "websearch"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, scripts := opencodePayload(tt.in)
			var names []string
			for _, s := range scripts {
				names = append(names, s.name)
			}
			if !slices.Equal(names, tt.scripts) {
				t.Fatalf("scripts = %q, want %q", names, tt.scripts)
			}
			if tt.scripts == nil {
				return
			}
			if got := p.str("hook_event_name"); got != tt.wantEvent {
				t.Errorf("hook_event_name = %q, want %q", got, tt.wantEvent)
			}
			if got := p.str("tool_name"); got != tt.wantTool {
				t.Errorf("tool_name = %q, want %q", got, tt.wantTool)
			}
			for k, want := range tt.wantInput {
				if got := p.toolInput().str(k); got != want {
					t.Errorf("tool_input.%s = %q, want %q", k, got, want)
				}
			}
		})
	}
}

// TestRunOpencodeScript pins how hook answers become block and context: the
// same reading Claude Code gives them.
func TestRunOpencodeScript(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOLANG_SKILLS_HOOK_ROOT", root)
	for _, tt := range []struct {
		name, script string
		pre          bool
		block, ctx   string
	}{
		{name: "exit 2 blocks a PreToolUse", script: "echo no >&2; exit 2", pre: true, block: "no"},
		{name: "exit 2 elsewhere is context", script: "echo findings >&2; exit 2", ctx: "findings"},
		{name: "plain stdout is context", script: "echo note", ctx: "note"},
		{name: "additionalContext", script: `echo '{"hookSpecificOutput":{"additionalContext":"receipts"}}'`, ctx: "receipts"},
		{name: "systemMessage", script: `echo '{"systemMessage":"notice"}'`, ctx: "notice"},
		{name: "stop answer blocks", script: `echo '{"continue":false,"stopReason":"stalled"}'`, pre: true, block: "stalled"},
		{name: "other failure is silent", script: "echo broken; exit 1"},
		{name: "project dir and host reach the hook", script: `echo "$CLAUDE_PROJECT_DIR $GOLANG_SKILLS_HOST"`, ctx: "/work opencode"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			name := filepath.Base(t.Name()) + ".sh"
			if err := os.WriteFile(filepath.Join(root, "hooks", name), []byte(tt.script+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			block, ctx := runOpencodeScript(opencodeScript{name, ladderPrompt.timeout}, []byte("{}"), "/work", tt.pre)
			if block != tt.block || ctx != tt.ctx {
				t.Errorf("runOpencodeScript = (%q, %q), want (%q, %q)", block, ctx, tt.block, tt.ctx)
			}
		})
	}
}
