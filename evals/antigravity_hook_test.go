package evals_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The payload shape is the one agy 1.5.30 sends; the hook runs through the
// command in hooks.json, from the plugin root, as agy runs it.
func TestAntigravityEditHook(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	var config map[string]struct {
		PostToolUse []struct{ Hooks []struct{ Command string } }
	}
	readJSON(t, filepath.Join(root, "hooks.json"), &config)
	command := config["golang-skills"].PostToolUse[0].Hooks[0].Command

	const clean, unformatted = "package p\n\nfunc F() {}\n", "package p\n\nfunc F() {\n  println(1)\n}\n"
	for _, tt := range []struct {
		name, tool, file, src, toolError string
		relative                         bool
		want                             string // "" means the result stays untouched
	}{
		{name: "finding", tool: "edit_file", file: "main.go", src: unformatted, want: "gofmt: "},
		{name: "clean write", tool: "write_file", file: "main.go", src: clean, want: "go-check-receipt.sh"},
		{name: "relative path", tool: "write_file", file: "main.go", src: unformatted, relative: true, want: "gofmt: "},
		{name: "path passed without shell evaluation", tool: "write_file", file: "odd ' $(touch injected).go", src: unformatted, want: "gofmt: "},
		{name: "failed edit", tool: "edit_file", file: "main.go", src: unformatted, toolError: "target not found"},
		{name: "other tool", tool: "read_file", file: "main.go", src: unformatted},
		{name: "not Go", tool: "write_file", file: "README.md", src: "hello"},
		{name: "missing file", tool: "edit_file", file: "gone.go"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cwd := t.TempDir()
			path := filepath.Join(cwd, tt.file)
			if err := os.WriteFile(filepath.Join(cwd, "go.mod"), []byte("module scratch\n\ngo 1.27\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if tt.src != "" {
				if err := os.WriteFile(path, []byte(tt.src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tt.relative {
				path = tt.file
			}
			body, err := json.Marshal(map[string]any{
				"hookEventName": "PostToolUse", "conversationId": "agy-edit", "rootConversationId": "agy-edit",
				"cwd": cwd, "error": tt.toolError, "result": "original result",
				"toolCall": map[string]any{"id": "call_1", "name": tt.tool, "args": map[string]any{"Path": path}},
			})
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), "sh", "-c", command)
			cmd.Dir = root
			cmd.Stdin = strings.NewReader(string(body))
			cmd.Env = append(os.Environ(), "PLUGIN_ROOT="+root, "PLUGIN_DATA="+t.TempDir(), "CLAUDE_PLUGIN_ROOT=", "GOLANG_SKILLS_EDIT_LINT=off", "GOLANG_SKILLS_EDIT_TESTS=off")
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("hook error = %v, want exit 0: agy ignores the answer of a failed hook", err)
			}
			var reply map[string]string
			if err := json.Unmarshal(out, &reply); err != nil {
				t.Fatalf("stdout = %q, want one JSON object: %v", out, err)
			}
			got, replaced := reply["overwriteResult"]
			if tt.want == "" {
				if len(reply) != 0 {
					t.Errorf("reply = %q, want {}", reply)
				}
				return
			}
			if !replaced || len(reply) != 1 {
				t.Fatalf("reply = %q, want only overwriteResult", reply)
			}
			if !strings.HasPrefix(got, "original result\n") || !strings.Contains(got, tt.want) {
				t.Errorf("overwriteResult = %q, want the original result, then %q", got, tt.want)
			}
			if _, err := os.Stat(filepath.Join(root, "injected")); !os.IsNotExist(err) {
				t.Errorf("path was evaluated by a shell: %v", err)
			}
		})
	}
}
