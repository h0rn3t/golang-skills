package evals_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// hookEvent runs one plugin hook with a Claude Code hook payload on stdin and
// returns its exit code and stderr. state is the CLAUDE_PLUGIN_DATA directory,
// which the routing hook uses to remember what a session has loaded.
func hookEvent(t *testing.T, script, state string, payload map[string]any) (int, string) {
	t.Helper()
	code, _, stderr := hookOutput(t, script, state, payload)
	return code, stderr
}

// hookOutput runs a hook the way Claude Code runs a plugin hook:
// CLAUDE_PLUGIN_ROOT points at the checkout, CLAUDE_PROJECT_DIR marks the host
// (the routing gate stays off without it), CLAUDE_PLUGIN_DATA is state, and
// env is appended last and overrides all of them. PLUGIN_ROOT is cleared so an
// inherited Codex variable does not silence the gate. It returns the exit code,
// stdout, and stderr: the gate reports a session stop as JSON on stdout.
func hookOutput(t *testing.T, script, state string, payload map[string]any, env ...string) (int, string, string) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), "bash", script)
	cmd.Stdin = strings.NewReader(string(body))
	// Receipts hash only build variables, so the empty PLUGIN_ROOT changes no
	// digest; the gate reads an empty one as unset, that is, as Claude. The
	// empty usage-log switch keeps a developer's own "off" out of the hooks.
	cmd.Env = append(append(os.Environ(),
		"CLAUDE_PLUGIN_ROOT="+repoRoot(t),
		"CLAUDE_PLUGIN_DATA="+state,
		"CLAUDE_PROJECT_DIR="+repoRoot(t),
		"PLUGIN_ROOT=",
		"GOLANG_SKILLS_USAGE_LOG="), env...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err == nil {
		return 0, stdout.String(), stderr.String()
	}
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("run %s: %v", script, err)
	}
	return exitErr.ExitCode(), stdout.String(), stderr.String()
}

func routingPayload(event, session, tool string, input map[string]any) map[string]any {
	return map[string]any{
		"hook_event_name": event,
		"session_id":      session,
		"tool_name":       tool,
		"tool_input":      input,
	}
}

func TestHookScriptsSyntax(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "hooks", "hooks.json"))
	if err != nil {
		t.Fatalf("read hooks.json: %v", err)
	}
	var manifest struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("hooks.json is not valid JSON: %v", err)
	}
	if len(manifest.Hooks["PreToolUse"]) == 0 || len(manifest.Hooks["PostToolUse"]) == 0 {
		t.Fatalf("hooks.json must register PreToolUse and PostToolUse hooks, got %v", manifest.Hooks)
	}
	seen := map[string]bool{}
	for event, entries := range manifest.Hooks {
		for _, entry := range entries {
			for _, h := range entry.Hooks {
				// Команда: [ -f "${CLAUDE_PLUGIN_ROOT}/hooks/<name>.sh" ] || exit 0; exec bash .../<name>.sh
				start := strings.Index(h.Command, "/hooks/")
				end := strings.Index(h.Command, ".sh")
				if start < 0 || end < 0 {
					t.Fatalf("%s hook command does not name a hooks/*.sh script: %q", event, h.Command)
				}
				script := filepath.Join(root, h.Command[start+1:end+3])
				seen[script] = true
				if _, err := os.Stat(script); err != nil {
					t.Errorf("%s hook points at a missing script: %s", event, script)
				}
				if !strings.Contains(h.Command, `[ -f "`) || !strings.Contains(h.Command, `] || exit 0; exec bash `) {
					t.Errorf("%s hook must exit 0 when the plugin script is absent: %q", event, h.Command)
				}
			}
		}
	}
	for script := range seen {
		if out, err := exec.CommandContext(t.Context(), "bash", "-n", script).CombinedOutput(); err != nil {
			t.Errorf("bash -n %s: %v\n%s", script, err, out)
		}
	}
}

// TestRoutingGate drives the routing hook through one session: a block without
// a router that names the entry skill, a block that names exactly the missing
// owners after any of the three routers, a pass once they are loaded, a block
// again on a retry that loaded nothing, and a JSON stop instead of a third
// block.
func TestRoutingGate(t *testing.T) {
	t.Parallel()
	script := filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh")
	handler := "package api\n\nfunc (s *Server) handle(w http.ResponseWriter, r *http.Request) {\n\tif err := s.store.Save(r.Context(), u); err != nil {\n\t\thttp.Error(w, fmt.Errorf(\"save: %w\", err).Error(), 500)\n\t}\n}\n"

	// A session without a router used to pass silently, and the loads depended
	// on the model's choice alone. Now the first .go edit is blocked and names
	// the entry skill, go-style-core, the owners, and the card by their exact
	// plugin names.
	t.Run("blocks without a router and names the entry skill", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "s1", "Write",
			map[string]any{"file_path": "/repo/api/handler.go", "content": handler}))
		if code != 2 {
			t.Fatalf("edit without a router loaded: exit %d, stderr %q; want 2", code, msg)
		}
		for _, want := range []string{"loaded no router skill", "`golang-skills:go-code`", "`golang-skills:go-code-refactor`",
			"`golang-skills:go-style-core`", "`golang-skills:go-http`", "`golang-skills:go-error-handling`",
			filepath.Join(repoRoot(t), "skills") + "/<name>/SKILL.md"} {
			if !strings.Contains(msg, want) {
				t.Errorf("block without a router must name %s:\n%s", want, msg)
			}
		}
	})

	// A subagent shares the session_id but not the context: its records are its
	// own, so neither side's loads lift the other's requirement. A fork starts
	// from its parent's context and keeps the parent's record.
	t.Run("each subagent keeps its own loads", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		as := func(p map[string]any, agent, agentType string) map[string]any {
			if agent != "" {
				p["agent_id"], p["agent_type"] = agent, agentType
			}
			return p
		}
		load := func(session, agent, agentType, skill string) {
			t.Helper()
			hookEvent(t, script, state, as(routingPayload("PostToolUse", session, "Skill", map[string]any{"skill": skill}), agent, agentType))
		}
		edit := func(session, agent, agentType string) int {
			t.Helper()
			code, _ := hookEvent(t, script, state, as(routingPayload("PreToolUse", session, "Write",
				map[string]any{"file_path": "/repo/api/plain.go", "content": "package api\n"}), agent, agentType))
			return code
		}
		load("s30", "", "", "golang-skills:go-code")
		load("s30", "", "", "golang-skills:go-style-core")
		if code := edit("s30", "", ""); code != 0 {
			t.Fatalf("main thread after its loads: exit %d, want 0", code)
		}
		if code := edit("s30", "a1", "general-purpose"); code != 2 {
			t.Errorf("subagent with no loads of its own: exit %d, want 2", code)
		}
		if code := edit("s30", "f1", "fork"); code != 0 {
			t.Errorf("fork of the main thread: exit %d, want 0 on its parent's loads", code)
		}
		load("s30", "a1", "general-purpose", "golang-skills:go-code")
		load("s30", "a1", "general-purpose", "golang-skills:go-style-core")
		if code := edit("s30", "a1", "general-purpose"); code != 0 {
			t.Errorf("subagent after its own loads: exit %d, want 0", code)
		}
		if code := edit("s30", "a2", "general-purpose"); code != 2 {
			t.Errorf("second subagent: exit %d, want 2; a sibling's loads are not its own", code)
		}
		load("s31", "a1", "general-purpose", "golang-skills:go-code")
		load("s31", "a1", "general-purpose", "golang-skills:go-style-core")
		if code := edit("s31", "", ""); code != 2 {
			t.Errorf("main thread after a subagent's loads: exit %d, want 2", code)
		}
	})

	// The entry skill is the one the prompt hook picked: a refactor prompt leads
	// to go-code-refactor, not to go-code.
	t.Run("entry skill is the router the prompt picked", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		if _, out := promptEvent(t, state, "s13", t.TempDir(), "Refactor the Go package in ./dispatch so it reads better."); !strings.Contains(out, "go-code-refactor") {
			t.Fatalf("refactor prompt: stdout %q; want go-code-refactor", out)
		}
		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "s13", "Write",
			map[string]any{"file_path": "/repo/dispatch/run.go", "content": "package dispatch\n"}))
		if code != 2 || !strings.Contains(msg, "`golang-skills:go-code-refactor`") {
			t.Fatalf("edit after a refactor prompt: exit %d, stderr %q; want 2 naming go-code-refactor", code, msg)
		}
		if strings.Contains(msg, "`golang-skills:go-code`") {
			t.Errorf("the prompt picked go-code-refactor; the block must not ask for go-code:\n%s", msg)
		}
	})

	// A reminder is not a load: reminded is only a log. A retry without a load
	// is blocked again, the third one stops the session with JSON instead of
	// endless blocks, and after the loads the edit passes.
	t.Run("a retry without loading is blocked, then the session stops", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		edit := routingPayload("PreToolUse", "s14", "Write",
			map[string]any{"file_path": "/repo/api/handler.go", "content": handler})
		if code, msg := hookEvent(t, script, state, edit); code != 2 {
			t.Fatalf("first edit: exit %d, stderr %q; want 2", code, msg)
		}
		reminded, err := os.ReadFile(filepath.Join(state, "routing", "s14", "reminded"))
		if err != nil || !strings.Contains(string(reminded), "go-style-core") {
			t.Fatalf("reminded after the first block = %q, %v; want go-style-core in it", reminded, err)
		}
		if _, err := os.Stat(filepath.Join(state, "routing", "s14", "loaded")); !os.IsNotExist(err) {
			t.Fatalf("a block must not write loaded: stat error = %v, want not exist", err)
		}

		code, msg := hookEvent(t, script, state, edit)
		if code != 2 || !strings.Contains(msg, "A reminder is not a load") || !strings.Contains(msg, "`golang-skills:go-code`") {
			t.Fatalf("retry without loading: exit %d, stderr %q; want 2 naming what is still missing", code, msg)
		}

		code, out, msg := hookOutput(t, script, state, edit)
		if code != 0 || msg != "" {
			t.Fatalf("third stalled retry: exit %d, stderr %q; want 0 with a JSON stop", code, msg)
		}
		var stop struct {
			Continue   *bool  `json:"continue"`
			StopReason string `json:"stopReason"`
			Hook       struct {
				Decision string `json:"permissionDecision"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(out), &stop); err != nil {
			t.Fatalf("third stalled retry: stdout %q is not JSON: %v", out, err)
		}
		if stop.Continue == nil || *stop.Continue || stop.Hook.Decision != "deny" ||
			!strings.Contains(stop.StopReason, "GOLANG_SKILLS_ROUTING_GATE=off") || !strings.Contains(stop.StopReason, "golang-skills:go-code") {
			t.Fatalf("third stalled retry = %+v; want continue false, deny, and a reason naming the skills and the off switch", stop)
		}

		for _, skill := range []string{"golang-skills:go-code", "golang-skills:go-style-core", "golang-skills:go-http", "golang-skills:go-error-handling"} {
			hookEvent(t, script, state, routingPayload("PostToolUse", "s14", "Skill", map[string]any{"skill": skill}))
		}
		if code, out, msg := hookOutput(t, script, state, edit); code != 0 || out != "" || msg != "" {
			t.Fatalf("edit after the loads: exit %d, stdout %q, stderr %q; want silent 0", code, out, msg)
		}
	})

	// Progress (any new load) resets the counter, and parallel edits of
	// different files in one message are not retries.
	t.Run("progress and parallel edits do not count as stalled retries", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		edit := func(path string) map[string]any {
			return routingPayload("PreToolUse", "s15", "Write", map[string]any{"file_path": path, "content": handler})
		}
		for _, path := range []string{"/repo/api/a.go", "/repo/api/b.go", "/repo/api/c.go"} {
			if code, msg := hookEvent(t, script, state, edit(path)); code != 2 {
				t.Fatalf("parallel edit %s: exit %d, stderr %q; want 2", path, code, msg)
			}
		}
		hookEvent(t, script, state, edit("/repo/api/a.go"))
		hookEvent(t, script, state, routingPayload("PostToolUse", "s15", "Skill", map[string]any{"skill": "golang-skills:go-code"}))
		code, out, msg := hookOutput(t, script, state, edit("/repo/api/a.go"))
		if code != 2 || out != "" || strings.Contains(msg, "`golang-skills:go-code`,") {
			t.Fatalf("retry after loading go-code: exit %d, stdout %q, stderr %q; want 2, no stop, go-code no longer missing", code, out, msg)
		}
	})

	// A skill missing from this copy of the plugin is not required: the gate
	// names it as missing instead of raising blocks the model cannot satisfy.
	t.Run("a skill missing from the plugin copy is reported, not required", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		src := repoRoot(t)
		helper, err := filepath.Glob(filepath.Join(src, "hooks", "helper", "*"))
		if err != nil || len(helper) == 0 {
			t.Fatalf("helper sources: %v %v", helper, err)
		}
		files := []string{"hooks/go-code-routing.sh", "hooks/go-hook-helper.sh", "skills/go-code/SKILL.md", "skills/go-style-core/SKILL.md",
			"skills/go-error-handling/SKILL.md"}
		for _, h := range helper {
			files = append(files, filepath.Join("hooks", "helper", filepath.Base(h)))
		}
		for _, rel := range files {
			data, err := os.ReadFile(filepath.Join(src, rel))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, rel), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		copied := filepath.Join(root, "hooks", "go-code-routing.sh")
		state := t.TempDir()
		edit := routingPayload("PreToolUse", "s16", "Write",
			map[string]any{"file_path": "/repo/api/handler.go", "content": handler})
		code, msg := hookEvent(t, copied, state, edit)
		if code != 2 || !strings.Contains(msg, "Not installed in this plugin copy, so not required: `golang-skills:go-http`") {
			t.Fatalf("edit with go-http missing from the copy: exit %d, stderr %q; want 2 reporting go-http as not installed", code, msg)
		}
		if strings.Contains(msg, "but not: `golang-skills:go-http`") || strings.Contains(msg, "Missing: `golang-skills:go-code`, `golang-skills:go-style-core`, `golang-skills:go-http`") {
			t.Errorf("go-http is not installed and must not be required:\n%s", msg)
		}
		for _, skill := range []string{"go-code", "go-style-core", "go-error-handling"} {
			hookEvent(t, copied, state, routingPayload("PostToolUse", "s16", "Skill", map[string]any{"skill": skill}))
		}
		if code, out, msg := hookOutput(t, copied, state, edit); code != 0 || out != "" || msg != "" {
			t.Fatalf("edit with every installed skill loaded: exit %d, stdout %q, stderr %q; want silent 0", code, out, msg)
		}
	})

	// A compaction keeps at most the first 5,000 tokens of each skill, so the
	// loads recorded before it no longer lift the requirement: the router and
	// go-style-core are invoked again before the next .go edit. loaded stays
	// whole for the verification gate; startup, resume, and a subagent's own
	// loads are left alone.
	t.Run("a compaction requires the router and go-style-core again", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		as := func(p map[string]any, agent string) map[string]any {
			if agent != "" {
				p["agent_id"], p["agent_type"] = agent, "general-purpose"
			}
			return p
		}
		load := func(agent, skill string) {
			t.Helper()
			hookEvent(t, script, state, as(routingPayload("PostToolUse", "c1", "Skill", map[string]any{"skill": skill}), agent))
		}
		edit := as(routingPayload("PreToolUse", "c1", "Write",
			map[string]any{"file_path": "/repo/api/plain.go", "content": "package api\n"}), "")
		subEdit := as(routingPayload("PreToolUse", "c1", "Write",
			map[string]any{"file_path": "/repo/api/plain.go", "content": "package api\n"}), "a1")
		for _, agent := range []string{"", "a1"} {
			load(agent, "golang-skills:go-code")
			load(agent, "golang-skills:go-style-core")
		}
		for _, source := range []string{"startup", "resume"} {
			sessionStart(t, state, "c1", t.TempDir(), source)
			if code, msg := hookEvent(t, script, state, edit); code != 0 {
				t.Fatalf("edit after SessionStart %s: exit %d, stderr %q; want 0", source, code, msg)
			}
		}

		// Outside a Go directory the note stays silent; the marker is written.
		if out := sessionStart(t, state, "c1", t.TempDir(), "compact"); out != "" {
			t.Errorf("compaction outside Go: stdout %q; want silent", out)
		}
		code, msg := hookEvent(t, script, state, edit)
		if code != 2 {
			t.Fatalf("first edit after a compaction: exit %d, stderr %q; want 2", code, msg)
		}
		for _, want := range []string{"compacted", "invoked again", "`golang-skills:go-code`", "`golang-skills:go-style-core`"} {
			if !strings.Contains(msg, want) {
				t.Errorf("block after a compaction must mention %s:\n%s", want, msg)
			}
		}
		if raw, err := os.ReadFile(filepath.Join(state, "routing", "c1", "loaded")); err != nil || string(raw) != "go-code\ngo-style-core\n" {
			t.Errorf("loaded after a compaction = %q, %v; want it unchanged for the verification gate", raw, err)
		}
		if code, msg := hookEvent(t, script, state, subEdit); code != 0 {
			t.Errorf("subagent edit after the main thread's compaction: exit %d, stderr %q; want 0 on its own loads", code, msg)
		}
		if code, msg := hookEventEnv(t, script, state, edit, "GOLANG_SKILLS_ROUTING_GATE=off"); code != 0 || msg != "" {
			t.Errorf("gate off after a compaction: exit %d, stderr %q; want silent 0", code, msg)
		}

		load("", "golang-skills:go-code")
		code, msg = hookEvent(t, script, state, edit)
		if code != 2 || !strings.Contains(msg, "`golang-skills:go-style-core`") || strings.Contains(msg, "`golang-skills:go-code`") {
			t.Fatalf("edit after reloading go-code only: exit %d, stderr %q; want 2 naming go-style-core alone", code, msg)
		}
		load("", "golang-skills:go-style-core")
		if code, msg := hookEvent(t, script, state, edit); code != 0 {
			t.Fatalf("edit after reloading both: exit %d, stderr %q; want 0", code, msg)
		}

		// A second compaction moves the marker past the reloads.
		sessionStart(t, state, "c1", t.TempDir(), "compact")
		if code, msg := hookEvent(t, script, state, edit); code != 2 {
			t.Fatalf("edit after a second compaction: exit %d, stderr %q; want 2", code, msg)
		}
	})

	// With no router since the compaction, the entry skill is the router the
	// session loaded before it, not the go-code default.
	t.Run("after a compaction the entry is the router loaded before it", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		for _, skill := range []string{"golang-skills:go-code-refactor", "golang-skills:go-style-core"} {
			hookEvent(t, script, state, routingPayload("PostToolUse", "c2", "Skill", map[string]any{"skill": skill}))
		}
		sessionStart(t, state, "c2", t.TempDir(), "compact")
		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "c2", "Write",
			map[string]any{"file_path": "/repo/api/plain.go", "content": "package api\n"}))
		if code != 2 || !strings.Contains(msg, "`golang-skills:go-code-refactor`") || strings.Contains(msg, "`golang-skills:go-code`") {
			t.Fatalf("edit after compacting a refactor session: exit %d, stderr %q; want 2 naming go-code-refactor, not go-code", code, msg)
		}
	})

	t.Run("GOLANG_SKILLS_ROUTING_GATE=off turns the gate off", func(t *testing.T) {
		t.Parallel()
		code, msg := hookEventEnv(t, script, t.TempDir(), routingPayload("PreToolUse", "s17", "Write",
			map[string]any{"file_path": "/repo/api/handler.go", "content": handler}), "GOLANG_SKILLS_ROUTING_GATE=off")
		if code != 0 || msg != "" {
			t.Fatalf("gate off: exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	// Without CLAUDE_PLUGIN_ROOT the hook is not wired as a plugin: the skills
	// are registered under bare names, and the gate names them the same way.
	t.Run("bare names outside a plugin", func(t *testing.T) {
		t.Parallel()
		code, msg := hookEventEnv(t, script, t.TempDir(), routingPayload("PreToolUse", "s18", "Write",
			map[string]any{"file_path": "/repo/api/handler.go", "content": handler}), "CLAUDE_PLUGIN_ROOT=")
		if code != 2 || !strings.Contains(msg, "`go-code`") || strings.Contains(msg, "golang-skills:go-") {
			t.Fatalf("gate outside a plugin: exit %d, stderr %q; want 2 naming `go-code` without a namespace", code, msg)
		}
	})

	// A refactor prompt reaches go-code-refactor alone, and a review that turns
	// into edits reaches go-code-review alone; in the 2026-09-10 and 2026-09-13
	// refactor runs such sessions loaded go-style-core in 2/20 and 6/20. The
	// gate keyed on go-code alone stayed silent for all of them.
	t.Run("blocks after go-code-refactor or go-code-review", func(t *testing.T) {
		t.Parallel()
		for _, router := range []string{"go-code-refactor", "go-code-review"} {
			state := t.TempDir()
			edit := routingPayload("PreToolUse", router, "Write",
				map[string]any{"file_path": "/repo/api/handler.go", "content": handler})
			hookEvent(t, script, state, routingPayload("PostToolUse", router, "Skill",
				map[string]any{"skill": "golang-skills:" + router}))
			code, msg := hookEvent(t, script, state, edit)
			if code != 2 {
				t.Fatalf("first Go edit after %s: exit %d, stderr %q; want 2", router, code, msg)
			}
			for _, want := range []string{router, "go-style-core", "go-http", "go-error-handling"} {
				if !strings.Contains(msg, want) {
					t.Errorf("block after %s must name %s:\n%s", router, want, msg)
				}
			}
			if code, msg := hookEvent(t, script, state, edit); code != 2 {
				t.Fatalf("retry after the %s reminder without loading: exit %d, stderr %q; want 2", router, code, msg)
			}
		}
	})

	t.Run("blocks until loaded", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		edit := routingPayload("PreToolUse", "s2", "Write",
			map[string]any{"file_path": "/repo/api/handler.go", "content": handler})

		// A plugin install names the skill "golang-skills:go-code"; the gate must
		// see through the prefix, or it never learns that go-code was loaded.
		if code, _ := hookEvent(t, script, state, routingPayload("PostToolUse", "s2", "Skill",
			map[string]any{"skill": "golang-skills:go-code"})); code != 0 {
			t.Fatalf("recording Skill go-code: exit %d, want 0", code)
		}

		code, msg := hookEvent(t, script, state, edit)
		if code != 2 {
			t.Fatalf("first Go edit after go-code: exit %d, stderr %q; want 2", code, msg)
		}
		for _, want := range []string{"`golang-skills:go-style-core`", "`golang-skills:go-http`", "`golang-skills:go-error-handling`"} {
			if !strings.Contains(msg, want) {
				t.Errorf("block message must name %s:\n%s", want, msg)
			}
		}
		// r.Context() is HTTP plumbing, not a context.* decision; the gate must not
		// demand go-context for it.
		for _, unwanted := range []string{"go-context", "go-concurrency", "go-testing", "go-database"} {
			if strings.Contains(msg, unwanted) {
				t.Errorf("block message names %s, which the edit does not touch:\n%s", unwanted, msg)
			}
		}

		// A reminder is not a load: a retry without a load is blocked.
		if code, msg := hookEvent(t, script, state, edit); code != 2 {
			t.Fatalf("retry after one reminder without loading: exit %d, stderr %q; want 2", code, msg)
		}
	})

	// --hints runs the same owner table over whole files for the prompt hook:
	// a handler that wraps errors names go-http and go-error-handling, a test
	// file go-testing, a missing file nothing, and a query with no error code
	// go-database alone: neither the HTTP nor the SQL row loads
	// go-error-handling by itself.
	t.Run("hints mode names owners for files", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		src := filepath.Join(dir, "handler.go")
		if err := os.WriteFile(src, []byte(handler), 0o644); err != nil {
			t.Fatal(err)
		}
		tf := filepath.Join(dir, "handler_test.go")
		if err := os.WriteFile(tf, []byte("package api\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.CommandContext(t.Context(), "bash", script, "--hints", src, tf, filepath.Join(dir, "missing.go")).Output()
		if err != nil {
			t.Fatalf("--hints: %v", err)
		}
		if got, want := strings.TrimSpace(string(out)), "go-http go-error-handling go-testing"; got != want {
			t.Fatalf("--hints = %q, want %q", got, want)
		}
		db := filepath.Join(dir, "store.go")
		if err := os.WriteFile(db, []byte("package store\n\nimport \"database/sql\"\n\nfunc count(db *sql.DB) {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err = exec.CommandContext(t.Context(), "bash", script, "--hints", db).Output()
		if err != nil {
			t.Fatalf("--hints %s: %v", db, err)
		}
		if got, want := strings.TrimSpace(string(out)), "go-database"; got != want {
			t.Fatalf("--hints on a database/sql file = %q, want %q", got, want)
		}
	})

	t.Run("passes when owners are loaded", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		for _, skill := range []string{"go-code", "go-style-core", "go-error-handling"} {
			hookEvent(t, script, state, routingPayload("PostToolUse", "s3", "Skill", map[string]any{"skill": skill}))
		}
		// go-http arrives through a direct read of its SKILL.md, the Codex path.
		hookEvent(t, script, state, routingPayload("PostToolUse", "s3", "Read",
			map[string]any{"file_path": "/home/u/.claude/skills/go-http/SKILL.md"}))

		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "s3", "Write",
			map[string]any{"file_path": "/repo/api/handler.go", "content": handler}))
		if code != 0 || msg != "" {
			t.Fatalf("edit with every owner loaded: exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	t.Run("partial read of SKILL.md is not a load", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		skillPath := filepath.Join(repoRoot(t), "skills", "go-code", "SKILL.md")
		hookEvent(t, script, state, routingPayload("PostToolUse", "s3p", "Skill", map[string]any{"skill": "go-style-core"}))
		for _, peek := range []map[string]any{{"limit": 1}, {"offset": 50}} {
			peek["file_path"] = skillPath
			hookEvent(t, script, state, routingPayload("PostToolUse", "s3p", "Read", peek))
		}
		edit := routingPayload("PreToolUse", "s3p", "Write", map[string]any{"file_path": "/repo/a/a.go", "content": "package a\n"})
		if code, msg := hookEvent(t, script, state, edit); code != 2 || !strings.Contains(msg, "go-code") {
			t.Fatalf("after partial reads: exit %d, stderr %q; want 2 naming go-code", code, msg)
		}
		hookEvent(t, script, state, routingPayload("PostToolUse", "s3p", "Read", map[string]any{"file_path": skillPath, "limit": 2000}))
		if code, msg := hookEvent(t, script, state, edit); code != 0 || msg != "" {
			t.Fatalf("after a whole read: exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	t.Run("test file requires go-testing", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		hookEvent(t, script, state, routingPayload("PostToolUse", "s4", "Skill", map[string]any{"skill": "go-code"}))
		hookEvent(t, script, state, routingPayload("PostToolUse", "s4", "Skill", map[string]any{"skill": "go-style-core"}))
		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "s4", "Edit",
			map[string]any{"file_path": "/repo/api/handler_test.go", "old_string": "a", "new_string": "func TestX(t *testing.T) {}"}))
		if code != 2 || !strings.Contains(msg, "go-testing") {
			t.Fatalf("_test.go edit: exit %d, stderr %q; want 2 naming go-testing", code, msg)
		}
		if strings.Contains(msg, "go-style-core") {
			t.Fatalf("go-style-core is loaded and must not be named:\n%s", msg)
		}
	})

	// Test plumbing (recorder, request construction, cleanup and sentinel
	// checks) must name no owner beyond go-testing.
	t.Run("test file body names go-testing only", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		for _, skill := range []string{"go-code", "go-style-core"} {
			hookEvent(t, script, state, routingPayload("PostToolUse", "s11", "Skill", map[string]any{"skill": skill}))
		}
		body := `package api

func TestGet(t *testing.T) {
	srv := NewServer(":0", nil)
	defer srv.Close()
	rec := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, "/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.handleGet(rec, req); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
`
		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "s11", "Write",
			map[string]any{"file_path": "/repo/api/contract_test.go", "content": body}))
		if code != 2 || !strings.Contains(msg, "go-testing") {
			t.Fatalf("_test.go write: exit %d, stderr %q; want 2 naming go-testing", code, msg)
		}
		for _, unwanted := range []string{"go-defensive", "go-http", "go-error-handling"} {
			if strings.Contains(msg, unwanted) {
				t.Errorf("test body must not name %s:\n%s", unwanted, msg)
			}
		}
	})

	t.Run("ignores non-Go files; sessions are separate", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		hookEvent(t, script, state, routingPayload("PostToolUse", "s5", "Skill", map[string]any{"skill": "go-code"}))
		if code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "s5", "Write",
			map[string]any{"file_path": "/repo/README.md", "content": "http."})); code != 0 || msg != "" {
			t.Fatalf("Markdown edit: exit %d, stderr %q; want silent 0", code, msg)
		}
		// Another session does not inherit go-code from s5: it has no router loaded.
		if code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "other", "Write",
			map[string]any{"file_path": "/repo/main.go", "content": "package main"})); code != 2 || !strings.Contains(msg, "loaded no router skill") {
			t.Fatalf("another session's Go edit: exit %d, stderr %q; want 2 without a router", code, msg)
		}
	})

	// The hints are heuristics for decision-bearing forms. Routine syntax that
	// go-code's router says does not trigger a load — fmt.Errorf with %v, an
	// http constant in a comment, the empty interface{} spelling, a sha256
	// content hash, unsafe.Sizeof (go-defensive has no unsafe rule) — must
	// leave the gate silent.
	t.Run("routine syntax names no owner", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		for _, skill := range []string{"go-code", "go-style-core"} {
			hookEvent(t, script, state, routingPayload("PostToolUse", "s6", "Skill", map[string]any{"skill": skill}))
		}
		routine := "package store\n\nimport (\n\t\"crypto/sha256\"\n\t\"unsafe\"\n)\n\n// Save maps a miss to http.StatusOK.\n" +
			"func (s *Store) Save(m map[string]interface{}) error {\n\ts.etag = sha256.Sum256(s.body)\n\tn := unsafe.Sizeof(s.etag)\n" +
			"\treturn fmt.Errorf(\"x: %v (%d)\", err, n)\n}\n"
		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "s6", "Write",
			map[string]any{"file_path": "/repo/store/save.go", "content": routine}))
		if code != 0 || msg != "" {
			t.Fatalf("fmt.Errorf(%%v), http.StatusOK in a comment, interface{}, sha256, unsafe.Sizeof: exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	// make and append appear in nearly every Go body; a forced
	// go-data-structures load was what started the make+copy -> slices.Clone
	// rewrite in the 2026-09-10 sessions that returned null for a nil list.
	t.Run("collections are routine syntax", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		for _, skill := range []string{"go-code", "go-style-core"} {
			hookEvent(t, script, state, routingPayload("PostToolUse", "s10", "Skill", map[string]any{"skill": skill}))
		}
		collections := "package store\n\nfunc (s *Store) IDs() []string {\n\tids := make([]string, 0, len(s.m))\n\tseen := make(map[string]struct{})\n\tfor id := range s.m {\n\t\tids = append(ids, id)\n\t}\n\treturn ids\n}\n"
		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "s10", "Write",
			map[string]any{"file_path": "/repo/store/ids.go", "content": collections}))
		if code != 0 || msg != "" {
			t.Fatalf("make/append/make(map): exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	// A plain defer and a ctx parameter passed on appear in nearly every body;
	// the 1.7.0 hints for them named go-defensive in 16 of 73 implement gate
	// blocks on 2026-09-30.
	t.Run("plain defer and a ctx parameter are routine syntax", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		for _, skill := range []string{"go-code", "go-style-core"} {
			hookEvent(t, script, state, routingPayload("PostToolUse", "s12", "Skill", map[string]any{"skill": skill}))
		}
		routine := "package store\n\nfunc (s *Store) Read(ctx context.Context, f *os.File) error {\n\ts.mu.Lock()\n\tdefer s.mu.Unlock()\n\tdefer f.Close()\n\treturn s.load(ctx, f)\n}\n"
		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "s12", "Write",
			map[string]any{"file_path": "/repo/store/read.go", "content": routine}))
		if code != 0 || msg != "" {
			t.Fatalf("defer Unlock/Close and a ctx parameter: exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	t.Run("decision-bearing forms name their owner", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name, session, path, content, owner string
		}{
			{"type parameter list", "s7", "/repo/x/map.go",
				"package x\n\nfunc Map[T any](xs []T) []T { return xs }\n", "go-generics"},
			{"pgxpool", "s8", "/repo/x/db.go",
				"package x\n\nfunc open(dsn string) (*pgxpool.Pool, error) {\n\treturn pgxpool.New(ctx, dsn)\n}\n", "go-database"},
			{"deferred closure with recover", "s9", "/repo/x/run.go",
				"package x\n\nfunc run() (err error) {\n\tdefer func() {\n\t\tif r := recover(); r != nil {\n\t\t\terr = fmt.Errorf(\"panic: %v\", r)\n\t\t}\n\t}()\n\treturn work()\n}\n", "go-defensive"},
			{"context stored in a struct", "s11", "/repo/x/worker.go",
				"package x\n\ntype Worker struct {\n\tctx  context.Context\n\tjobs []Job\n}\n", "go-context"},
			{"interface with methods", "s13", "/repo/x/store.go",
				"package x\n\ntype Store interface {\n\tGet(id string) (string, error)\n}\n", "go-interfaces"},
			{"recipient list", "mail", "/repo/x/send.go",
				"package x\n\nfunc send(to []string) { deliver(Message{To: to}) }\n", "go-security"},
			{"provider email", "provider", "/repo/x/send.go",
				"package x\n\nfunc send() { client.SendEmail(nil, addresses, body) }\n", "go-security"},
			{"multipart reader", "parts", "/repo/x/import.go",
				"package x\n\nfunc decode(src *multipart.Reader) {}\n", "go-security"},
			{"patch map", "patchmap", "/repo/x/save.go",
				"package x\n\nfunc save(patch map[string]any) {}\n", "go-security"},
			{"CSV reader", "import", "/repo/x/import.go",
				"package x\n\nfunc decode(src io.Reader) { rows := csv.NewReader(src) }\n", "go-security"},
			{"constant-time compare", "s14", "/repo/x/token.go",
				"package x\n\nimport \"crypto/subtle\"\n\nfunc eq(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }\n", "go-security"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				state := t.TempDir()
				hookEvent(t, script, state, routingPayload("PostToolUse", tc.session, "Skill", map[string]any{"skill": "go-code"}))
				code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", tc.session, "Write",
					map[string]any{"file_path": tc.path, "content": tc.content}))
				if code != 2 || !strings.Contains(msg, tc.owner) {
					t.Fatalf("%s edit: exit %d, stderr %q; want 2 naming %s", tc.name, code, msg, tc.owner)
				}
			})
		}
	})
}

// TestVetHook drives the PostToolUse vet hook against throwaway modules:
// gofmt, go vet, and go fix -diff findings reach stderr with exit 2; a clean
// file and a non-Go path stay silent with exit 0.
func TestVetHook(t *testing.T) {
	t.Parallel()
	script := filepath.Join(repoRoot(t), "hooks", "go-vet-on-edit.sh")

	// module writes a one-file module in a fresh temp dir and returns the
	// absolute path of main.go, the file the payload names.
	module := func(t *testing.T, src string) string {
		t.Helper()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module scratch\n\ngo 1.27\n"), 0o644); err != nil {
			t.Fatalf("write go.mod: %v", err)
		}
		path := filepath.Join(dir, "main.go")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatalf("write main.go: %v", err)
		}
		return path
	}
	edited := func(path string) map[string]any {
		return routingPayload("PostToolUse", "v1", "Write", map[string]any{"file_path": path})
	}
	clean := "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n"

	t.Run("unformatted file", func(t *testing.T) {
		t.Parallel()
		path := module(t, "package main\n\nfunc main() {\n  x := 1\n_ = x\n}\n")
		code, msg := hookEvent(t, script, t.TempDir(), edited(path))
		if code != 2 || !strings.Contains(msg, "gofmt:") {
			t.Fatalf("unformatted file: exit %d, stderr %q; want 2 naming gofmt:", code, msg)
		}
	})

	t.Run("clean file", func(t *testing.T) {
		t.Parallel()
		path := module(t, clean)
		if code, msg := hookEvent(t, script, t.TempDir(), edited(path)); code != 0 || msg != "" {
			t.Fatalf("clean file: exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	t.Run("non-Go path", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "README.md")
		if err := os.WriteFile(path, []byte("  not gofmt material\n"), 0o644); err != nil {
			t.Fatalf("write README.md: %v", err)
		}
		if code, msg := hookEvent(t, script, t.TempDir(), edited(path)); code != 0 || msg != "" {
			t.Fatalf("Markdown edit: exit %d, stderr %q; want silent 0", code, msg)
		}
		missing := filepath.Join(t.TempDir(), "gone.go")
		if code, msg := hookEvent(t, script, t.TempDir(), edited(missing)); code != 0 || msg != "" {
			t.Fatalf("deleted .go file: exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	// go fix -diff on go1.27 rewrites a counted loop to range-over-int; the
	// file is gofmt-clean and vets clean, so the diff is the only finding.
	t.Run("modernizable loop", func(t *testing.T) {
		t.Parallel()
		path := module(t, "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tn := 3\n\tfor i := 0; i < n; i++ {\n\t\tfmt.Println(i)\n\t}\n}\n")
		code, msg := hookEvent(t, script, t.TempDir(), edited(path))
		if code != 2 || !strings.Contains(msg, "go fix -diff") || !strings.Contains(msg, "range n") {
			t.Fatalf("pre-1.22 loop: exit %d, stderr %q; want 2 with a go fix -diff section rewriting to range n", code, msg)
		}
		for _, unwanted := range []string{"gofmt: fail", "go vet " + "./" + filepath.Base(filepath.Dir(path)) + ":"} {
			if strings.Contains(msg, unwanted) {
				t.Errorf("clean-but-modernizable file must not report %s:\n%s", unwanted, msg)
			}
		}
	})

	// A count from files the edit did not touch is context: exit 0 with the
	// count in additionalContext, since the host labels any exit 2 a
	// blocking error.
	t.Run("go fix hunks elsewhere in the package are one count", func(t *testing.T) {
		t.Parallel()
		path := module(t, clean)
		loop := "package main\n\nimport \"fmt\"\n\nfunc count() {\n\tn := 3\n\tfor i := 0; i < n; i++ {\n\t\tfmt.Println(i)\n\t}\n}\n"
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), "other.go"), []byte(loop), 0o644); err != nil {
			t.Fatalf("write other.go: %v", err)
		}
		code, out, msg := hookOutput(t, script, t.TempDir(), edited(path), "GOLANG_SKILLS_EDIT_LINT=off")
		if code != 0 || !strings.Contains(out, "1 hunk(s) in other files") || !strings.Contains(out, "additionalContext") || strings.Contains(out, "range n") {
			t.Fatalf("modernizable other.go: exit %d, stdout %q, stderr %q; want 0 with a hunk count in additionalContext and no hunk text", code, out, msg)
		}
	})

	t.Run("vet failure", func(t *testing.T) {
		t.Parallel()
		path := module(t, "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Printf(\"%d\\n\", \"s\")\n}\n")
		code, msg := hookEvent(t, script, t.TempDir(), edited(path))
		if code != 2 || !strings.Contains(msg, "go vet") {
			t.Fatalf("printf misuse: exit %d, stderr %q; want 2 naming go vet", code, msg)
		}
	})

	// A compile error is reported once, by go vet; go fix would restate it.
	t.Run("compile error reported once", func(t *testing.T) {
		t.Parallel()
		path := module(t, "package main\n\nfunc main() {\n\tx := undefined\n}\n")
		code, msg := hookEvent(t, script, t.TempDir(), edited(path))
		if code != 2 || !strings.Contains(msg, "go vet") {
			t.Fatalf("compile error: exit %d, stderr %q; want 2 naming go vet", code, msg)
		}
		if strings.Contains(msg, "go fix -diff") {
			t.Errorf("go fix must not restate a compile error go vet already reported:\n%s", msg)
		}
	})

	// The payload is JSON: a "file_path" string inside the written content
	// must not redirect the hook away from tool_input.file_path.
	t.Run("parses the payload as JSON", func(t *testing.T) {
		t.Parallel()
		path := module(t, "package main\n\nfunc main() {\n  x := 1\n_ = x\n}\n")
		payload := edited(path)
		payload["tool_input"].(map[string]any)["content"] = "// {\"file_path\": \"/decoy/other.go\"}\n"
		code, msg := hookEvent(t, script, t.TempDir(), payload)
		if code != 2 || !strings.Contains(msg, "gofmt: "+path) {
			t.Fatalf("payload with a decoy path in content: exit %d, stderr %q; want 2 naming %s", code, msg, path)
		}
	})

	// The tests and the linter run only for a package that type-checks, so a
	// session without a shell still sees what the gate would have said.
	withTest := func(t *testing.T, src, test string) string {
		t.Helper()
		path := module(t, src)
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), "main_test.go"), []byte(test), 0o644); err != nil {
			t.Fatalf("write main_test.go: %v", err)
		}
		return path
	}
	failing := "package main\n\nimport \"testing\"\n\nfunc TestMain2(t *testing.T) {\n\tt.Errorf(\"main() = 1, want 2\")\n}\n"

	t.Run("failing package test", func(t *testing.T) {
		t.Parallel()
		path := withTest(t, clean, failing)
		code, msg := hookEvent(t, script, t.TempDir(), edited(path))
		if code != 2 || !strings.Contains(msg, "go test") || !strings.Contains(msg, "main() = 1, want 2") {
			t.Fatalf("failing test: exit %d, stderr %q; want 2 with the go test failure", code, msg)
		}
	})

	t.Run("a test timeout prints the running tests, not the goroutine dump", func(t *testing.T) {
		t.Parallel()
		slow := "package main\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestSlow(t *testing.T) {\n\ttime.Sleep(5 * time.Second)\n}\n"
		path := withTest(t, clean, slow)
		code, msg := hookEventEnv(t, script, t.TempDir(), edited(path), "GOLANG_SKILLS_EDIT_LINT=off", "GOLANG_SKILLS_EDIT_TEST_TIMEOUT=1")
		if code != 2 || !strings.Contains(msg, "panic: test timed out after 1s") || !strings.Contains(msg, "TestSlow") || !strings.Contains(msg, "goroutine dump cut") {
			t.Fatalf("slow test: exit %d, stderr %q; want 2 naming the timeout and the running test", code, msg)
		}
		if strings.Contains(msg, "testing.tRunner") || strings.Contains(msg, "goroutine 1 [") {
			t.Errorf("a timeout must not print the goroutine dump:\n%s", msg)
		}
	})

	t.Run("package tests can be switched off", func(t *testing.T) {
		t.Parallel()
		path := withTest(t, clean, failing)
		code, msg := hookEventEnv(t, script, t.TempDir(), edited(path), "GOLANG_SKILLS_EDIT_TESTS=off", "GOLANG_SKILLS_EDIT_LINT=off")
		if code != 0 || msg != "" {
			t.Fatalf("tests off: exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	t.Run("passing package test stays silent", func(t *testing.T) {
		t.Parallel()
		path := withTest(t, clean, "package main\n\nimport \"testing\"\n\nfunc TestMain2(t *testing.T) {}\n")
		if code, msg := hookEventEnv(t, script, t.TempDir(), edited(path), "GOLANG_SKILLS_EDIT_LINT=off"); code != 0 || msg != "" {
			t.Fatalf("passing test: exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	bareWrite := "package main\n\nimport \"net/http\"\n\nfunc handle(w http.ResponseWriter, r *http.Request) {\n\tw.Write([]byte(\"ok\"))\n}\n\nfunc main() { http.HandleFunc(\"/\", handle) }\n"
	needLint := func(t *testing.T) {
		t.Helper()
		if _, err := exec.LookPath("golangci-lint"); err != nil {
			t.Skip("golangci-lint not installed")
		}
	}

	t.Run("lint finding in the edited file", func(t *testing.T) {
		t.Parallel()
		needLint(t)
		path := module(t, bareWrite)
		code, msg := hookEvent(t, script, t.TempDir(), edited(path))
		if code != 2 || !strings.Contains(msg, "golangci-lint") || !strings.Contains(msg, "errcheck") || !strings.Contains(msg, path+":6:") {
			t.Fatalf("bare w.Write: exit %d, stderr %q; want 2 with an errcheck finding at %s:6", code, msg, path)
		}
	})

	t.Run("lint findings elsewhere in the package are one count", func(t *testing.T) {
		t.Parallel()
		needLint(t)
		path := module(t, "package main\n\nfunc main() {}\n")
		other := strings.Replace(bareWrite, "func main() { http.HandleFunc(\"/\", handle) }\n", "func init() { http.HandleFunc(\"/\", handle) }\n", 1)
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), "other.go"), []byte(other), 0o644); err != nil {
			t.Fatalf("write other.go: %v", err)
		}
		alias := filepath.Join(t.TempDir(), "linked package")
		if err := os.Symlink(filepath.Dir(path), alias); err != nil {
			t.Fatalf("symlink package directory: %v", err)
		}
		// Two findings on the one line, errcheck and gosec G104: the bundled
		// config sets uniq-by-line false, so neither linter hides the other.
		for _, editedPath := range []string{path, filepath.Join(alias, "main.go")} {
			code, out, msg := hookOutput(t, script, t.TempDir(), edited(editedPath))
			if code != 0 || !strings.Contains(out, "2 finding(s) in other files") || strings.Contains(out, "errcheck") {
				t.Errorf("finding in other.go through %s: exit %d, stdout %q, stderr %q; want 0 with a count in additionalContext and no finding text", editedPath, code, out, msg)
			}
		}
	})

	t.Run("in a git checkout only lint issues new since HEAD count", func(t *testing.T) {
		t.Parallel()
		needLint(t)
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git not installed")
		}
		path := module(t, bareWrite)
		git := func(args ...string) {
			t.Helper()
			cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.email=t@example.com", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
			cmd.Dir = filepath.Dir(path)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		git("init", "-q")
		git("add", ".")
		git("commit", "-q", "-m", "older debt")
		src := bareWrite + "\nfunc handle2(w http.ResponseWriter, _ *http.Request) {\n\tw.Write([]byte(\"two\"))\n}\n"
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatalf("write main.go: %v", err)
		}
		physical, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatalf("resolve main.go: %v", err)
		}
		alias := filepath.Join(t.TempDir(), "linked package")
		if err := os.Symlink(filepath.Dir(physical), alias); err != nil {
			t.Fatalf("symlink package directory: %v", err)
		}
		for _, tt := range []struct {
			name string
			path string
		}{
			{name: "physical directory", path: physical},
			{name: "symlinked directory", path: filepath.Join(alias, "main.go")},
		} {
			t.Run(tt.name, func(t *testing.T) {
				code, msg := hookEvent(t, script, t.TempDir(), edited(tt.path))
				if code != 2 || !strings.Contains(msg, "errcheck") || !strings.Contains(msg, physical+":12:") {
					t.Errorf("new bare write through %s: exit %d, stderr %q; want 2 with an errcheck finding at %s:12", tt.path, code, msg, physical)
				}
				if strings.Contains(msg, physical+":6:") {
					t.Errorf("the committed finding at line 6 predates the session and must not print:\n%s", msg)
				}
			})
		}
	})

	// Growth past cyclomatic 10 since HEAD is advice in additionalContext,
	// never an exit 2; GOLANG_SKILLS_EDIT_COMPLEXITY=off drops it.
	t.Run("complexity growth since HEAD is a note", func(t *testing.T) {
		t.Parallel()
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git not installed")
		}
		path := module(t, "package main\n\nfunc grade(n int) int {\n\tif n > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n\nfunc main() { _ = grade(1) }\n")
		cmd := exec.CommandContext(t.Context(), "sh", "-c",
			"git init -q && git add -A && git -c user.email=t@example.com -c user.name=t -c commit.gpgsign=false commit -q -m base")
		cmd.Dir = filepath.Dir(path)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git init and commit: %v\n%s", err, out)
		}
		var body strings.Builder
		for i := range 11 {
			fmt.Fprintf(&body, "\tif n == %d {\n\t\treturn %d\n\t}\n", i, i)
		}
		src := "package main\n\nfunc grade(n int) int {\n" + body.String() + "\treturn 0\n}\n\nfunc main() { _ = grade(1) }\n"
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatalf("write main.go: %v", err)
		}
		off := []string{"GOLANG_SKILLS_EDIT_LINT=off", "GOLANG_SKILLS_EDIT_TESTS=off"}
		code, out, msg := hookOutput(t, script, t.TempDir(), edited(path), off...)
		if code != 0 || !strings.Contains(out, "grade: cyclomatic 2 -> 12") {
			t.Fatalf("grade grown to 12: exit %d, stdout %q, stderr %q; want 0 with grade: cyclomatic 2 -> 12 in additionalContext", code, out, msg)
		}
		code, out, msg = hookOutput(t, script, t.TempDir(), edited(path), append(off, "GOLANG_SKILLS_EDIT_COMPLEXITY=off")...)
		if code != 0 || strings.Contains(out, "cyclomatic") {
			t.Fatalf("complexity off: exit %d, stdout %q, stderr %q; want 0 without a complexity note", code, out, msg)
		}

		// The baseline is the package: committed, then moved to another file,
		// grade is not new. A test file is never noted.
		cmd = exec.CommandContext(t.Context(), "sh", "-c",
			"git add -A && git -c user.email=t@example.com -c user.name=t -c commit.gpgsign=false commit -q -m grown")
		cmd.Dir = filepath.Dir(path)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git commit: %v\n%s", err, out)
		}
		other := filepath.Join(filepath.Dir(path), "other.go")
		test := filepath.Join(filepath.Dir(path), "main_test.go")
		var checks strings.Builder
		for i := range 11 {
			fmt.Fprintf(&checks, "\tif n == %d {\n\t\tt.Log(n)\n\t}\n", i)
		}
		for name, src := range map[string]string{
			path:  "package main\n\nfunc main() { _ = grade(1) }\n",
			other: "package main\n\nfunc grade(n int) int {\n" + body.String() + "\treturn 0\n}\n",
			test:  "package main\n\nimport \"testing\"\n\nfunc TestGrade(t *testing.T) {\n\tn := grade(1)\n" + checks.String() + "}\n",
		} {
			if err := os.WriteFile(name, []byte(src), 0o644); err != nil {
				t.Fatalf("write %s: %v", name, err)
			}
		}
		for _, edit := range []string{other, test} {
			code, out, msg = hookOutput(t, script, t.TempDir(), edited(edit), off...)
			if code != 0 || strings.Contains(out, "cyclomatic") {
				t.Errorf("edit of %s: exit %d, stdout %q, stderr %q; want 0 without a complexity note", filepath.Base(edit), code, out, msg)
			}
		}
	})

	t.Run("lint infrastructure failures are visible", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct {
			name   string
			status string
			output string
			stream string
		}{
			{name: "stderr", status: "3", output: "cannot load packages", stream: "2"},
			{name: "stdout", status: "3", output: "cannot load packages", stream: "1"},
			{name: "empty failure", status: "3", stream: "2"},
			{name: "empty exit one", status: "1", stream: "2"},
			{name: "timeout", status: "124", stream: "2"},
			{name: "diagnostic with exit one", status: "1", output: "invalid configuration", stream: "2"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				path := module(t, clean)
				bin := t.TempDir()
				stub := "#!/usr/bin/env bash\nif [[ \"$1\" == config ]]; then exit 1; fi\nprintf '%s\\n' \"$LINT_OUTPUT\" >&" + tt.stream + "\nexit \"$LINT_STATUS\"\n"
				if err := os.WriteFile(filepath.Join(bin, "golangci-lint"), []byte(stub), 0o755); err != nil {
					t.Fatalf("write golangci-lint stub: %v", err)
				}
				code, msg := hookEventEnv(t, script, t.TempDir(), edited(path), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "LINT_STATUS="+tt.status, "LINT_OUTPUT="+tt.output)
				if code != 2 || !strings.Contains(msg, "golangci-lint") || !strings.Contains(msg, "exit "+tt.status) || (tt.output != "" && !strings.Contains(msg, tt.output)) {
					t.Errorf("lint failure %s: exit %d, stderr %q; want 2 with lint exit %s and diagnostic %q", tt.name, code, msg, tt.status, tt.output)
				}
			})
		}
	})

	t.Run("repository lint configuration wins", func(t *testing.T) {
		t.Parallel()
		needLint(t)
		path := module(t, bareWrite)
		cfg := "version: \"2\"\nlinters:\n  default: none\n  enable:\n    - govet\n"
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), ".golangci.yml"), []byte(cfg), 0o644); err != nil {
			t.Fatalf("write .golangci.yml: %v", err)
		}
		if code, msg := hookEvent(t, script, t.TempDir(), edited(path)); code != 0 || msg != "" {
			t.Fatalf("repository config without errcheck: exit %d, stderr %q; want silent 0", code, msg)
		}
	})

	t.Run("repository lint configuration above a symlink wins", func(t *testing.T) {
		t.Parallel()
		needLint(t)
		path := module(t, bareWrite)
		logical := filepath.Join(t.TempDir(), "logical config")
		if err := os.Mkdir(logical, 0o755); err != nil {
			t.Fatalf("create logical directory: %v", err)
		}
		alias := filepath.Join(logical, "linked package")
		if err := os.Symlink(filepath.Dir(path), alias); err != nil {
			t.Fatalf("symlink package directory: %v", err)
		}
		cfg := "version: \"2\"\nlinters:\n  default: none\n  enable:\n    - govet\n"
		if err := os.WriteFile(filepath.Join(logical, ".golangci.yml"), []byte(cfg), 0o644); err != nil {
			t.Fatalf("write logical .golangci.yml: %v", err)
		}
		if code, msg := hookEvent(t, script, t.TempDir(), edited(filepath.Join(alias, "main.go"))); code != 0 || msg != "" {
			t.Errorf("repository config above %s without errcheck: exit %d, stderr %q; want silent 0", alias, code, msg)
		}
	})
}

// hookEventEnv is hookEvent with extra environment variables for the hook.
func hookEventEnv(t *testing.T, script, state string, payload map[string]any, env ...string) (int, string) {
	t.Helper()
	code, _, stderr := hookOutput(t, script, state, payload, env...)
	return code, stderr
}

// promptEvent runs the UserPromptSubmit hook and returns its exit code and
// stdout, which is what the host adds to the model's context. Like hookOutput
// it marks the host as Claude Code; env comes last.
func promptEvent(t *testing.T, state, session, cwd, prompt string, env ...string) (int, string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"hook_event_name": "UserPromptSubmit",
		"session_id":      session,
		"cwd":             cwd,
		"prompt":          prompt,
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), "bash", filepath.Join(repoRoot(t), "hooks", "go-prompt-routing.sh"))
	cmd.Stdin = strings.NewReader(string(body))
	cmd.Env = append(append(os.Environ(),
		"CLAUDE_PLUGIN_ROOT="+repoRoot(t),
		"CLAUDE_PLUGIN_DATA="+state,
		"CLAUDE_PROJECT_DIR="+repoRoot(t),
		"PLUGIN_ROOT=",
		"GOLANG_SKILLS_USAGE_LOG="), env...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if stderr.Len() > 0 {
		t.Errorf("prompt hook wrote to stderr, which a UserPromptSubmit hook must not:\n%s", stderr.String())
	}
	if err == nil {
		return 0, stdout.String()
	}
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("run prompt hook: %v", err)
	}
	return exitErr.ExitCode(), stdout.String()
}

// TestPromptRouting drives the UserPromptSubmit hook: the two corpus prompts
// name their router, a prompt without Go and a read-only Go question stay
// silent, a router named in the prompt is selected rather than silenced,
// Ukrainian and Russian wording route like English, the note is printed once
// per skill per session with the plugin's exact skill names, and a session
// that already loaded the skill is left alone.
func TestPromptRouting(t *testing.T) {
	t.Parallel()
	const implement = "Implement the Go package in ./feed. Every exported declaration is already there with its documentation; write the bodies so the package does what the documentation says. Do not change the exported signatures. Apply the changes to the files."
	const refactor = "Refactor the Go package in ./dispatch so it reads better. Keep observable behavior identical: the exported API, error texts, and rendered output must not change. Apply the changes to the files."

	// goRepo is a directory holding a Go module two levels down, for prompts
	// that do not name Go themselves.
	goRepo := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		pkg := filepath.Join(dir, "internal", "feed")
		if err := os.MkdirAll(pkg, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pkg, "feed.go"), []byte("package feed\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	t.Run("project instructions audit", func(t *testing.T) {
		code, out := promptEvent(t, t.TempDir(), "audit-docs", t.TempDir(), "Audit AGENTS.md and CLAUDE.md for this Go monorepo. Do the documented commands still match CI? Show me the issues before editing.")
		if code != 0 || !strings.Contains(out, "golang-skills:go-project-instructions") || strings.Contains(out, "go-code-review") {
			t.Fatalf("unexpected routing %d: %s", code, out)
		}
		_, mixed := promptEvent(t, t.TempDir(), "mixed", t.TempDir(), "Review Go changes in main.go against AGENTS.md")
		if !strings.Contains(mixed, "go-code-review") {
			t.Fatalf("lost code review: %s", mixed)
		}
	})
	t.Run("implement prompt names go-code", func(t *testing.T) {
		t.Parallel()
		code, out := promptEvent(t, t.TempDir(), "p1", t.TempDir(), implement)
		if code != 0 || !strings.Contains(out, "`golang-skills:go-code`") {
			t.Fatalf("implement prompt: exit %d, stdout %q; want 0 naming go-code", code, out)
		}
		if strings.Contains(out, "go-code-refactor") {
			t.Fatalf("implement prompt must not name go-code-refactor:\n%s", out)
		}
		// The router line names go-style-core the way it names the router: on
		// a line of its own, Opus 5.5 low skipped it in 13 of 14 sessions.
		if !strings.Contains(out, "load the `golang-skills:go-code` skill (Skill tool, name `golang-skills:go-code`) and the `golang-skills:go-style-core` skill (Skill tool, name `golang-skills:go-style-core`)") {
			t.Fatalf("the router line must load go-code and go-style-core alike:\n%s", out)
		}
		// The idiom card is part of go-style-core's SKILL.md: the note asks for
		// no separate Read of it.
		if !strings.Contains(out, "`golang-skills:go-style-core`") || strings.Contains(out, "CURRENT-GO.md") || strings.Contains(out, "idiom card") {
			t.Fatalf("note must name go-style-core and no separate card Read:\n%s", out)
		}
	})

	t.Run("new code names go-testing without a condition", func(t *testing.T) {
		t.Parallel()
		_, out := promptEvent(t, t.TempDir(), "p21", t.TempDir(), implement)
		if !strings.Contains(out, "`golang-skills:go-testing` (Skill tool, name `golang-skills:go-testing`) too, since new code starts with its contract test") || strings.Contains(out, "if you write or edit a test") {
			t.Fatalf("implement prompt must name go-testing unconditionally:\n%s", out)
		}
		_, out = promptEvent(t, t.TempDir(), "p22", t.TempDir(), "Fix the Go bug in ./feed where the totals come out wrong")
		if !strings.Contains(out, "`golang-skills:go-testing` (Skill tool, name `golang-skills:go-testing`) if you write or edit a test") {
			t.Fatalf("fix prompt keeps the condition on go-testing:\n%s", out)
		}
	})

	// With no Go file to point at owners, Haiku 5.5 loaded the four skills the
	// note named and never go-generics or go-security (plugin eval,
	// 2026-10-12): the note asks for the owners by description instead.
	const byDescription = "and the owners the task touches, picked by their skill descriptions"
	t.Run("no owner hints names owners by description", func(t *testing.T) {
		t.Parallel()
		_, out := promptEvent(t, t.TempDir(), "p26", t.TempDir(), "Write a generic Map function in Go that transforms a slice of any type into another type")
		if !strings.Contains(out, byDescription) || !strings.Contains(out, "`golang-skills:go-generics` for type parameters") {
			t.Fatalf("prompt without owner hints must ask for owners by description:\n%s", out)
		}
		dir := t.TempDir()
		pkg := filepath.Join(dir, "store")
		if err := os.MkdirAll(pkg, 0o750); err != nil {
			t.Fatal(err)
		}
		src := "package store\n\nimport \"database/sql\"\n\nvar db *sql.DB\n"
		if err := os.WriteFile(filepath.Join(pkg, "store.go"), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		_, out = promptEvent(t, t.TempDir(), "p27", dir, "Implement the Go package in ./store")
		if !strings.Contains(out, "points at: `golang-skills:go-database`") || strings.Contains(out, byDescription) {
			t.Fatalf("owner hints replace the description line:\n%s", out)
		}
		_, out = promptEvent(t, t.TempDir(), "p28", t.TempDir(), refactor)
		if strings.Contains(out, byDescription) {
			t.Fatalf("a refactor note keeps its own owner rule:\n%s", out)
		}
	})

	t.Run("refactor prompt names go-code-refactor", func(t *testing.T) {
		t.Parallel()
		code, out := promptEvent(t, t.TempDir(), "p2", t.TempDir(), refactor)
		if code != 0 || !strings.Contains(out, "`golang-skills:go-code-refactor`") {
			t.Fatalf("refactor prompt: exit %d, stdout %q; want 0 naming go-code-refactor", code, out)
		}
		if !strings.Contains(out, "`golang-skills:go-testing` (Skill tool, name `golang-skills:go-testing`) too, since a refactor often edits tests") || strings.Contains(out, "if you write or edit a test") {
			t.Fatalf("refactor prompt must name go-testing unconditionally:\n%s", out)
		}
	})

	t.Run("inline diff review", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			request, path string
			want          bool
		}{
			{"Review this patch", "calc.go", true},
			{"Посмотри этот diff", "calc.go", true},
			{"Можно мержить?", "calc.go", true},
			{"Тут всё нормально?", "calc.go", true},
			{"Проверь исправление", "calc.go", true},
			{"Перевір виправлення", "calc.go", true},
			{"Можно мержить?", "calc.py", false},
			{"Apply this patch", "calc.go", false},
		} {
			prompt := tc.request + "\n+++ b/" + tc.path + "\n@@ -1 +1 @@\n-// old\n+// new"
			code, out := promptEvent(t, t.TempDir(), "inline", t.TempDir(), prompt)
			if code != 0 || strings.Contains(out, "`golang-skills:go-code-review`") != tc.want {
				t.Errorf("%s %s: want review %t, exit %d, output %q", tc.request, tc.path, tc.want, code, out)
			}
		}
	})

	// The review corpus prompt says "what is wrong, and the fix": `fix` used to
	// send it to go-code with the condition "before the first edit", which a
	// review never reaches. The review note names go-code-review alone, with no
	// card and no owner list.
	t.Run("review prompt names go-code-review alone", func(t *testing.T) {
		t.Parallel()
		prompt := "Review the Go package in ./orders as a pull request reviewer would. Report every defect you find " +
			"with its file and line, its severity, what is wrong, and the fix. Do not modify any file."
		code, out := promptEvent(t, t.TempDir(), "p20", t.TempDir(), prompt)
		if code != 0 || !strings.Contains(out, "`golang-skills:go-code-review`") || !strings.Contains(out, "Before the first finding") {
			t.Fatalf("review prompt: exit %d, stdout %q; want 0 naming go-code-review before the first finding", code, out)
		}
		for _, unwanted := range []string{"`golang-skills:go-code`", "before the first edit", "CURRENT-GO.md", "go-style-core"} {
			if strings.Contains(out, unwanted) {
				t.Errorf("review note names %q:\n%s", unwanted, out)
			}
		}
	})

	// A review of code that serves or calls HTTP names go-security in the same
	// line as go-code-review; a review of other code names neither it nor any
	// other owner.
	t.Run("review of HTTP code names go-security", func(t *testing.T) {
		t.Parallel()
		prompt := "Review the Go package in ./svc as a pull request reviewer would."
		for _, tt := range []struct {
			name, src string
			want      bool
		}{
			{name: "handler", src: "package svc\n\nimport \"net/http\"\n\nfunc H(w http.ResponseWriter, r *http.Request) {}\n", want: true},
			{name: "pure", src: "package svc\n\nfunc Add(a, b int) int { return a + b }\n"},
		} {
			cwd := t.TempDir()
			if err := os.MkdirAll(filepath.Join(cwd, "svc"), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(cwd, "svc", "svc.go"), []byte(tt.src), 0o600); err != nil {
				t.Fatal(err)
			}
			_, out := promptEvent(t, t.TempDir(), "p21-"+tt.name, cwd, prompt)
			_, rest, ok := strings.Cut(out, "Before the first finding")
			if !ok {
				t.Fatalf("review of %s code: no router line in:\n%s", tt.name, out)
			}
			line, _, _ := strings.Cut(rest, "\n")
			if got := strings.Contains(line, "(Skill tool, name `golang-skills:go-security`)"); got != tt.want {
				t.Errorf("review of %s code: go-security in the router line = %t, want %t:\n%s", tt.name, got, tt.want, out)
			}
			for _, unwanted := range []string{"go-http", "go-style-core", "before the first edit"} {
				if strings.Contains(out, unwanted) {
					t.Errorf("review of %s code names %q:\n%s", tt.name, unwanted, out)
				}
			}
		}
	})

	// A review of tests names go-testing beside go-code-review: with
	// go-code-review alone Haiku 5.5 left go-testing out in 7 of 12 runs
	// (trigger set, 2026-12-20). A review of other code names neither.
	t.Run("review of tests names go-testing", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct {
			prompt string
			want   bool
		}{
			{"Review a Go test that passes even if the purge does nothing.", true},
			{"Audit the assertions and overlapping cases in our Go test suite read-only.", true},
			{"Review a Go diff that changes the checkpoint format and breaks old workers.", false},
		} {
			_, out := promptEvent(t, t.TempDir(), "p24", t.TempDir(), tt.prompt)
			_, rest, ok := strings.Cut(out, "Before the first finding")
			if !ok {
				t.Fatalf("%q: no review line in:\n%s", tt.prompt, out)
			}
			line, _, _ := strings.Cut(rest, "\n")
			if got := strings.Contains(line, "(Skill tool, name `golang-skills:go-testing`"); got != tt.want {
				t.Errorf("%q: go-testing in the review line = %t, want %t:\n%s", tt.prompt, got, tt.want, out)
			}
		}
	})

	// A question about Go itself, or a document written beside the code, asks
	// for the skill that owns its topic: without the line Haiku 5.5 loaded no
	// skill for questions in 30 of 30 runs and for a runbook in 3 of 6
	// (trigger set, 2026-12-20). A question about the repository's code stays
	// silent, and a doc comment is Go code to write.
	t.Run("question or document names the topic owner", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct {
			prompt string
			want   bool
		}{
			{"Which Go context should a long-lived worker keep after its startup probe?", true},
			{"Explain cleanup of partially acquired Go resources after listener binding fails.", true},
			{"How do I establish reproducibility of a Go binary with missing build metadata?", true},
			{"Explain what this Go function does and why it uses a mutex", false},
			{"Where is CreateUser implemented in Go?", false},
			{"Draft a Go service recovery runbook with deployment rollback steps.", true},
			{"Напиши README для Go-сервісу", true},
			{"Write doc comments for the exported Go API", false},
			// Запитання з дієсловом правки, яке правки не просить.
			{"What's the best way to implement a set in Go using maps?", true},
			{"I need to preallocate a large Go map — should I use make with a size hint, and how do I estimate capacity?", true},
			{"Choose a built-in Go slice or array for a fixed-size buffer.", true},
			{"This Go hot path must reach 0 allocs/op. go build -gcflags=-m says the make([]byte, len(s)) buffer does not escape, but the benchmark still shows 1 allocs/op. Why, and how do I get it to zero?", true},
			// Порада про власний код лишається запитанням про Go.
			{"How do I prevent callers from mutating a slice returned from my Go API?", true},
			{"Should I use log.Printf or slog in this new Go project?", true},
			{"Can this generic Go method use a type constraint instead of reflection?", true},
			{"How do I preserve attributes across slog.WithGroup calls?", true},
			{"This Go function is slow when concatenating strings in a loop", true},
			// Прохання змінити код лишаються за go-code.
			{"How do I implement this Go handler?", false},
			{"What's the best way to implement a set in Go? Add it to the store package.", false},
			{"Fix the Go handler. Should I use slog?", false},
			{"Make a fixed-size Go buffer", false},
			{"Refactor our Go package, should we split it?", false},
		} {
			_, out := promptEvent(t, t.TempDir(), "p25", t.TempDir(), tt.prompt)
			if got := strings.Contains(out, "owns its topic"); got != tt.want {
				t.Errorf("%q: question note = %t, want %t:\n%s", tt.prompt, got, tt.want, out)
			}
		}
	})

	t.Run("race report names go-troubleshooting", func(t *testing.T) {
		t.Parallel()
		const prompt = "This test passes locally but fails about one run in twenty on CI with -race. Here is the output: WARNING: DATA RACE ..."
		if _, out := promptEvent(t, t.TempDir(), "p29", t.TempDir(), prompt); !strings.Contains(out, "`golang-skills:go-troubleshooting`") {
			t.Errorf("%q: stdout %q; want go-troubleshooting", prompt, out)
		}
	})

	// A review asked for in bare words names neither Go nor a code element,
	// so the facts say whether its subject is Go: a Go module around the
	// session, or a changed .go file when the prompt speaks of changes. In
	// real sessions of 2026-10-18..11-13 the model loaded go-code-review after
	// 3 of 3 such prompts that got the note and after 0 of 3 that did not.
	t.Run("bare review request routes by fact", func(t *testing.T) {
		t.Parallel()
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git not installed")
		}
		// worktree is a git working tree with committed files and files
		// changed since.
		worktree := func(t *testing.T, committed, changed []string) string {
			t.Helper()
			dir := t.TempDir()
			write := func(names []string) {
				t.Helper()
				for _, name := range names {
					path := filepath.Join(dir, name)
					if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte("package feed\n"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			write(committed)
			cmd := exec.CommandContext(t.Context(), "bash", "-c",
				"git init -q && git add -A && git -c user.email=t@example.com -c user.name=t -c commit.gpgsign=false commit -q -m base")
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git init and commit: %v\n%s", err, out)
			}
			write(changed)
			return dir
		}
		const productionReview = "сделай код-ревью изменений которые еще не попали в production"
		for _, tc := range []struct {
			ref, file, prompt string
			want              bool
		}{
			{"refs/heads/production", "svc/feed.go", productionReview, true},
			{"refs/remotes/origin/production", "svc/feed.go", "зроби код-ревʼю змін, які ще не потрапили в production", true},
			{"refs/heads/production", "README.md", productionReview, false},
			{"refs/heads/production", "svc/feed.go", "review changes against production", true},
		} {
			dir := worktree(t, []string{"svc/go.mod"}, []string{tc.file})
			cmd := exec.CommandContext(t.Context(), "bash", "-c",
				`git update-ref "$1" HEAD && git add -A && git -c user.email=t@example.com -c user.name=t -c commit.gpgsign=false commit -q -m change`, "bash", tc.ref)
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("commit ahead of production: %v\n%s", err, out)
			}
			code, out := promptEvent(t, t.TempDir(), "production-review", dir, tc.prompt)
			if code != 0 || strings.Contains(out, "`golang-skills:go-code-review`") != tc.want || (!tc.want && out != "") {
				t.Errorf("%q (%s, %s): exit %d, stdout %q, want review = %t", tc.prompt, tc.ref, tc.file, code, out, tc.want)
			}
		}
		for _, tt := range []struct {
			name, prompt       string
			committed, changed []string
			want               bool
		}{
			{
				name: "production-in-a-module", prompt: productionReview,
				committed: []string{"go.mod", "feed.go"}, want: true,
			},
			{
				name: "project-in-a-module", prompt: "сделай ревью всего проекта поищи проблемы",
				committed: []string{"go.mod", "feed.go"}, want: true,
			},
			{
				name: "modules-below-the-root", prompt: "зроби ревью",
				committed: []string{"README.md", "services/feed/go.mod", "services/feed/feed.go"}, want: true,
			},
			{
				name: "skill-review-beside-module", prompt: "сделай ревью скила",
				committed: []string{"evals/go.mod", "evals/eval_test.go", "skills/go-code-review/SKILL.md"},
			},
			{
				name: "markdown-review-beside-module", prompt: "сделай ревью README.md",
				committed: []string{"README.md", "services/feed/go.mod", "services/feed/feed.go"},
			},
			{
				name: "review-markdown-changes-beside-module", prompt: "review the changes",
				committed: []string{"README.md", "services/feed/go.mod", "services/feed/feed.go"},
				changed:   []string{"README.md"},
			},
			{
				name: "go-file-review-beside-module", prompt: "review services/feed/feed.go",
				committed: []string{"README.md", "services/feed/go.mod", "services/feed/feed.go"}, want: true,
			},
			{
				name: "changed-go-outside-a-module", prompt: "зроби рев'ю змін",
				committed: []string{"README.md"}, changed: []string{"internal/feed/feed.go"}, want: true,
			},
			{
				name: "only-markdown-changed", prompt: "сделай ревью изменений",
				committed: []string{"internal/feed/feed.go"}, changed: []string{"README.md"},
			},
			{
				name: "other-subject-beside-changed-go", prompt: "сделай ревью всех скилов учитывая рекомендации антропик",
				committed: []string{"README.md"}, changed: []string{"internal/feed/feed.go"},
			},
			{
				name: "review-mentioned", prompt: "review-2026-10-22.md давай исправим оставшиеся пункты ревью",
				committed: []string{"go.mod", "feed.go"}, changed: []string{"feed.go"},
			},
		} {
			code, out := promptEvent(t, t.TempDir(), "p26-"+tt.name, worktree(t, tt.committed, tt.changed), tt.prompt)
			if got := strings.Contains(out, "`golang-skills:go-code-review`") && strings.Contains(out, "Before the first finding"); code != 0 || got != tt.want || (!tt.want && out != "") {
				t.Errorf("%s: %q: exit %d, stdout %q; want 0 and go-code-review named = %t", tt.name, tt.prompt, code, out, tt.want)
			}
		}
	})

	t.Run("clean-up wording is a refactor", func(t *testing.T) {
		t.Parallel()
		_, out := promptEvent(t, t.TempDir(), "p3", t.TempDir(), "This Go file is messy, clean it up")
		if !strings.Contains(out, "`golang-skills:go-code-refactor`") {
			t.Fatalf("messy/clean up: stdout %q; want go-code-refactor", out)
		}
	})

	t.Run("monolith wording is a refactor", func(t *testing.T) {
		t.Parallel()
		_, out := promptEvent(t, t.TempDir(), "p13", t.TempDir(), "Our Go monolith has one models package that every other package imports — propose how to modularize it")
		if !strings.Contains(out, "`golang-skills:go-code-refactor`") {
			t.Fatalf("monolith/modularize: stdout %q; want go-code-refactor", out)
		}
	})

	// Trigger evals that expect go-code-refactor: "a mess" and "make it
	// readable" used to reach go-code through `make`, "split" named no router,
	// the over-engineering audit matched the review word "audit" first, and
	// "one implementation" counted as new code.
	t.Run("refactor wording from the trigger evals", func(t *testing.T) {
		t.Parallel()
		for _, prompt := range []string{
			"This handler is a mess — can you make it readable?",
			"Split this 200-line function into smaller ones",
			"Audit this Go repo for over-engineering — what can we delete?",
			"We have a UserRepository interface with one implementation and a util package — is this over-abstracted?",
		} {
			_, out := promptEvent(t, t.TempDir(), "p23", goRepo(t), prompt)
			if !strings.Contains(out, "`golang-skills:go-code-refactor`") {
				t.Errorf("%q: stdout %q; want go-code-refactor", prompt, out)
			}
			if strings.Contains(out, "go-code-review") || strings.Contains(out, "new code starts with its contract test") {
				t.Errorf("%q names a review or new code:\n%s", prompt, out)
			}
		}
	})

	// A ```go block pasted into the prompt is Go even in an empty directory:
	// `claude plugin eval` starts every run in one, and the pasted refactor
	// prompt got no note there.
	t.Run("pasted go block names Go", func(t *testing.T) {
		t.Parallel()
		const code = "\n\n```go\nfunc HandleImport(w http.ResponseWriter, r *http.Request) {}\n```\n"
		_, out := promptEvent(t, t.TempDir(), "p25", t.TempDir(), "Split this function into smaller ones:"+code)
		if !strings.Contains(out, "`golang-skills:go-code-refactor`") {
			t.Errorf("pasted go block: stdout %q; want go-code-refactor", out)
		}
		python := "Split this function into smaller ones:\n\n```python\ndef handle_import(request):\n    pass\n```\n"
		if code, out := promptEvent(t, t.TempDir(), "p25", t.TempDir(), python); code != 0 || out != "" {
			t.Errorf("pasted python block: exit %d, stdout %q; want silent 0", code, out)
		}
	})

	// Prose that mentions Go is not Go work; `bug` in "bug report" used to
	// send a translation request to go-code.
	t.Run("translation and copy editing stay silent", func(t *testing.T) {
		t.Parallel()
		for _, prompt := range []string{
			`Translate this bug report into Ukrainian only: "The Go service drops invoice rows on stage".`,
			`Improve the grammar of this sentence only: "our Go service need retry with backoff".`,
		} {
			if code, out := promptEvent(t, t.TempDir(), "p24", goRepo(t), prompt); code != 0 || out != "" {
				t.Errorf("%q: exit %d, stdout %q; want silent 0", prompt, code, out)
			}
		}
		// Words that only look like refactor or prose wording keep their router.
		for _, prompt := range []string{
			"Write a Go function that splits a string on commas",
			"Add a Go helper that formats byte counts in a human-readable form",
		} {
			if _, out := promptEvent(t, t.TempDir(), "p24", t.TempDir(), prompt); !strings.Contains(out, "`golang-skills:go-code`") || strings.Contains(out, "go-code-refactor") {
				t.Errorf("%q: stdout %q; want go-code", prompt, out)
			}
		}
	})

	t.Run("silent without Go", func(t *testing.T) {
		t.Parallel()
		code, out := promptEvent(t, t.TempDir(), "p4", t.TempDir(), "Write a Python script that parses this CSV and prints the totals")
		if code != 0 || out != "" {
			t.Fatalf("non-Go prompt in a non-Go directory: exit %d, stdout %q; want silent 0", code, out)
		}
	})

	t.Run("read-only describes the requested API", func(t *testing.T) {
		code, out := promptEvent(t, t.TempDir(), "read-api", t.TempDir(), "Implement a read-only Go HTTP handler")
		if code != 0 || !strings.Contains(out, "golang-skills:go-code") {
			t.Fatalf("lost implementation route: %d %q", code, out)
		}
	})

	t.Run("read-only Go question stays silent", func(t *testing.T) {
		t.Parallel()
		state, cwd := t.TempDir(), goRepo(t)
		for _, prompt := range []string{
			"Explain what this Go function does and why it uses a mutex",
			"Where is CreateUser implemented in Go?",
			"<task-notification>Implement the Go package in ./feed</task-notification>",
			"Read-only: explain how to implement a Go package without editing files",
		} {
			if code, out := promptEvent(t, state, "p5", cwd, prompt); code != 0 || out != "" {
				t.Fatalf("question %q: exit %d, stdout %q; want silent 0", prompt, code, out)
			}
		}
	})

	t.Run("directory with Go and a code noun fires", func(t *testing.T) {
		t.Parallel()
		_, out := promptEvent(t, t.TempDir(), "p6", goRepo(t), "Add a handler that returns the account balance as JSON")
		if !strings.Contains(out, "`golang-skills:go-code`") {
			t.Fatalf("handler in a Go directory: stdout %q; want go-code", out)
		}
	})

	t.Run("directory with Go but no code noun stays silent", func(t *testing.T) {
		t.Parallel()
		code, out := promptEvent(t, t.TempDir(), "p7", goRepo(t), "Add a line to the README about the release schedule")
		if code != 0 || out != "" {
			t.Fatalf("README edit in a Go directory: exit %d, stdout %q; want silent 0", code, out)
		}
	})

	t.Run("Go ahead is not the language", func(t *testing.T) {
		t.Parallel()
		code, out := promptEvent(t, t.TempDir(), "p7a", t.TempDir(), "Go ahead and add a changelog entry to CHANGELOG.md")
		if code != 0 || out != "" {
			t.Fatalf("Go ahead outside a Go directory: exit %d, stdout %q; want silent 0", code, out)
		}
		if _, out := promptEvent(t, t.TempDir(), "p7b", t.TempDir(), "Go ahead and add a Go function that parses the header"); !strings.Contains(out, "`golang-skills:go-code`") {
			t.Fatalf("Go ahead with a Go function: stdout %q; want go-code", out)
		}
	})
	// "Go to", "Go through", "Go over", and "Go on" are the verb only where a
	// sentence starts; after a word they name the language.
	t.Run("Go before to or on names the language mid-sentence", func(t *testing.T) {
		t.Parallel()
		for i, prompt := range []string{"Rewrite this Python service in Go to cut latency", "Write the CLI in Go on Linux first"} {
			if _, out := promptEvent(t, t.TempDir(), fmt.Sprintf("p7c%d", i), t.TempDir(), prompt); !strings.Contains(out, "`golang-skills:go-code`") {
				t.Errorf("%q: stdout %q; want go-code", prompt, out)
			}
		}
		if code, out := promptEvent(t, t.TempDir(), "p7d", t.TempDir(), "Go through the README and fix the typos"); code != 0 || out != "" {
			t.Errorf("Go through outside a Go directory: exit %d, stdout %q; want silent 0", code, out)
		}
	})

	// A request for speed often carries no work verb and no code noun; the
	// digest perf fixture prompt loaded go-performance in 27 of 57 Sonnet 5.5
	// sessions (2026-10-22) and rewrote the function it named in half of the
	// rest. The path to the package names the code.
	const speedOwner = "`golang-skills:go-performance` (Skill tool, name `golang-skills:go-performance`) too, since the request asks for speed"
	t.Run("a request for speed names go-performance", func(t *testing.T) {
		t.Parallel()
		cwd := t.TempDir()
		if err := os.MkdirAll(filepath.Join(cwd, "digest"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cwd, "digest", "digest.go"), []byte("package digest\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, prompt := range []string{
			"Name in ./digest feels slow: uploads of a few megabytes wait on it before they are stored. Please speed it up without changing the names it returns.",
			"Make Export in ./digest faster without changing its output",
			"Optimize the Go JSON encoder in ./digest; it allocates on every event",
			"Прискор функцію Name у ./digest",
			"Ускорь Name в ./digest",
		} {
			code, out := promptEvent(t, t.TempDir(), "p-speed", cwd, prompt)
			if code != 0 || !strings.Contains(out, "`golang-skills:go-code`") || !strings.Contains(out, speedOwner) {
				t.Errorf("speed request %q: exit %d, stdout %q; want go-code and go-performance", prompt, code, out)
			}
		}
		if _, out := promptEvent(t, t.TempDir(), "slow", cwd, "Why is ./digest slow?"); !strings.Contains(out, "go-troubleshooting") || strings.Contains(out, "go-performance") {
			t.Errorf("unexplained slowness needs diagnosis first: %q", out)
		}
		const compare = "Compare Go and Rust for building a high-performance network proxy"
		if code, out := promptEvent(t, t.TempDir(), "p-nospeed", cwd, compare); code != 0 || out != "" {
			t.Errorf("prompt %q: exit %d, stdout %q; want silent 0", compare, code, out)
		}
		_, out := promptEvent(t, t.TempDir(), "p-optimistic", cwd, "Add optimistic locking to the Go store in ./digest")
		if !strings.Contains(out, "`golang-skills:go-code`") || strings.Contains(out, "go-performance") {
			t.Errorf("optimistic locking is not a speed request: stdout %q; want go-code without go-performance", out)
		}
	})

	// The VS Code extension prepends its context to the prompt. On 2026-10-11
	// the opened path below routed a request to study a paper as a refactor:
	// `golang` named Go and `MODERNIZATION` matched the refactor wording. A
	// subagent's report arrives the same way; on 2026-10-12 one was routed as
	// a refactor by "go test" and "unreadable".
	t.Run("IDE context is not the prompt", func(t *testing.T) {
		t.Parallel()
		const opened = "<ide_opened_file>The user opened the file /home/u/golang-skills/skills/go-code-refactor/references/MODERNIZATION.md in the IDE. This may or may not be related to the current task.</ide_opened_file>"
		const selected = "<ide_selection>The user selected the lines 1 to 1 from /repo/feed/feed.go:\nrefactor this Go handler\n\nThis may or may not be related to the current task.</ide_selection>"
		const handback = "Another Claude session sent a message:\n<agent-message from=\"a4c4d4fd71a463589\">\n[Subagent hand-back] The report follows:\n  There are no custom-code graders, so go test cannot be a grader. The eval dir is unreadable to the agent.\n</agent-message>\n\nThat \"other Claude session\" is an agent working inside this same session."
		for _, prompt := range []string{
			opened + "вивчи статтю https://arxiv.org/html/2607.25032v1 як можно покращити скіли ще",
			selected + "what does this paper say about skill descriptions",
			handback,
		} {
			if code, out := promptEvent(t, t.TempDir(), "p25", goRepo(t), prompt); code != 0 || out != "" {
				t.Errorf("%q: exit %d, stdout %q; want silent 0", prompt, code, out)
			}
		}
		if _, out := promptEvent(t, t.TempDir(), "p26", t.TempDir(), opened+implement); !strings.Contains(out, "`golang-skills:go-code`") || strings.Contains(out, "go-code-refactor") {
			t.Errorf("implement prompt after IDE context: stdout %q; want go-code", out)
		}
	})

	// A pasted trace with no work verb is a diagnosis: Sonnet 5.5 answered it
	// without go-troubleshooting in 7 of 7 plugin-eval runs. A fix request
	// with the same trace stays with go-code.
	t.Run("a pasted trace names go-troubleshooting", func(t *testing.T) {
		t.Parallel()
		const trace = "panic: runtime error: invalid memory address or nil pointer dereference — goroutine 42 [running]: main.(*Server).handle(0xc000010000, {0x0, 0x0})"
		code, out := promptEvent(t, t.TempDir(), "p29", t.TempDir(), trace+" — what does this mean?")
		if code != 0 || !strings.Contains(out, "Skill tool, name `golang-skills:go-troubleshooting`") || strings.Contains(out, "go-code") {
			t.Errorf("trace question: exit %d, stdout %q; want a go-troubleshooting note alone", code, out)
		}
		if _, out := promptEvent(t, t.TempDir(), "p30", t.TempDir(), "Fix this: "+trace); !strings.Contains(out, "`golang-skills:go-code`") || strings.Contains(out, "go-troubleshooting") {
			t.Errorf("fix request with a trace: stdout %q; want go-code", out)
		}
	})

	t.Run("diagnostic routing", func(t *testing.T) {
		t.Parallel()
		const compiler = "./worker.go:18:9: undefined: parse"
		const failure = "--- FAIL: TestParse (0.00s)\n    parse_test.go:21: got 2, want 1"
		for _, tc := range []struct{ prompt, want string }{
			{compiler, "go-troubleshooting"},
			{failure, "go-troubleshooting"},
			{"--- FAIL: TestParse (0.02s)", "go-troubleshooting"},
			{"parse_test.go:21: got 2, want 1", "go-troubleshooting"},
			{"Why did this Go diff break TestEmpty?", "go-troubleshooting"},
			{"Why did go build fail after this diff?", "go-troubleshooting"},
			{"Чому впав тест у parse.go після зміни?", "go-troubleshooting"},
			{"Почему этот Go тест падает после diff?", "go-troubleshooting"},
			{"Explain why this Go function broke after the diff", "go-troubleshooting"},
			{"Fix this: " + compiler, "go-code"},
			{"Review this Go diff\n" + failure, "go-code-review"},
			{"Refactor parse.go\n" + compiler, "go-code-refactor"},
			{"Run go test ./...", ""},
			{"Where is parse.go:18:9: used?", ""},
			{"Why did npm test fail?", ""},
			{"Translate into English: " + compiler, ""},
		} {
			code, out := promptEvent(t, t.TempDir(), "diag", t.TempDir(), tc.prompt)
			if code != 0 || (tc.want == "" && out != "") || (tc.want != "" && !strings.Contains(out, "golang-skills:"+tc.want+"`")) {
				t.Errorf("%q: exit %d, stdout %q, want %q", tc.prompt, code, out, tc.want)
			}
		}
	})

	// A router named in the text is selected: such a prompt used to turn the
	// note off, and the loads were left to the model's choice. A modifier in a
	// host command (/opsx:apply add-auth /go-code) loads nothing by itself either.
	t.Run("a router named in the prompt is selected, not silenced", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct{ prompt, want string }{
			{"$go-code-refactor " + refactor, "`golang-skills:go-code-refactor`"},
			{"use the go-code skill: " + implement, "`golang-skills:go-code`"},
			{"/opsx:apply add-auth /go-code", "`golang-skills:go-code`"},
			{"Используй golang-skills:go-code-refactor для пакета dispatch", "`golang-skills:go-code-refactor`"},
		} {
			code, out := promptEvent(t, t.TempDir(), "p8", t.TempDir(), tc.prompt)
			if code != 0 || !strings.Contains(out, "names the "+tc.want+" skill") || !strings.Contains(out, "Skill tool, name "+tc.want) {
				t.Errorf("prompt %q: exit %d, stdout %q; want a note selecting %s", tc.prompt, code, out, tc.want)
			}
		}
		// A path to a skill file is not a mention: a prompt about Markdown
		// stays silent.
		if code, out := promptEvent(t, t.TempDir(), "p8", t.TempDir(), "Fix the routing table in skills/go-code/SKILL.md"); code != 0 || out != "" {
			t.Errorf("a skill path in the prompt: exit %d, stdout %q; want silent 0", code, out)
		}

		// A mention alone loads nothing: the gate blocks the first edit and asks
		// for exactly the named router.
		state := t.TempDir()
		promptEvent(t, state, "p17", t.TempDir(), "$go-code-refactor "+refactor)
		gate := filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh")
		code, msg := hookEvent(t, gate, state, routingPayload("PreToolUse", "p17", "Write",
			map[string]any{"file_path": "/repo/dispatch/run.go", "content": "package dispatch\n"}))
		if code != 2 || !strings.Contains(msg, "`golang-skills:go-code-refactor`") {
			t.Fatalf("edit after a prompt that only names the router: exit %d, stderr %q; want 2 naming go-code-refactor", code, msg)
		}
	})

	// A slash command is expanded by the host: it inserts the router SKILL.md
	// and calls no tool, so PostToolUse never fires and go-code-routing.sh
	// records no load — the edit gate, which needs a router in `loaded`, would
	// stay silent for the whole session. UserPromptSubmit is the only event a
	// slash invocation raises, so this hook records the router itself.
	t.Run("slash command records the router and arms the gate", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		cwd := t.TempDir()
		pkg := filepath.Join(cwd, "dispatch")
		if err := os.MkdirAll(pkg, 0o755); err != nil {
			t.Fatal(err)
		}
		src := "package dispatch\n\nfunc Run(ctx context.Context) error {\n\tctx, cancel := context.WithTimeout(ctx, time.Second)\n\tdefer cancel()\n\treturn fmt.Errorf(\"run: %w\", run(ctx))\n}\n"
		if err := os.WriteFile(filepath.Join(pkg, "dispatch.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}

		code, out := promptEvent(t, state, "p16", cwd, "/golang-skills:go-code Реалізуй пакет ./dispatch")
		if code != 0 {
			t.Fatalf("slash invocation: exit %d; want 0", code)
		}
		for _, want := range []string{"`/go-code`", "`golang-skills:go-style-core`", "`golang-skills:go-context`", "`golang-skills:go-error-handling`", "in one message"} {
			if !strings.Contains(out, want) {
				t.Errorf("slash note must name %s:\n%s", want, out)
			}
		}
		if strings.Contains(out, "Skill tool, name `golang-skills:go-code`") {
			t.Errorf("the router is already in context; the note must not ask for it again:\n%s", out)
		}

		// The gate now sees a router for this session and blocks the first edit.
		gate := filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh")
		edit := routingPayload("PreToolUse", "p16", "Edit", map[string]any{
			"file_path":  filepath.Join(pkg, "dispatch.go"),
			"new_string": "func run(ctx context.Context) error { return ctx.Err() }",
		})
		blockCode, msg := hookEvent(t, gate, state, edit)
		if blockCode != 2 || !strings.Contains(msg, "go-style-core") {
			t.Fatalf("edit after a slash invocation: exit %d, stderr %q; want 2 naming go-style-core", blockCode, msg)
		}

		// The router is recorded, so a second slash in the same session is silent.
		if _, out := promptEvent(t, state, "p16", cwd, "/go-code ще раз"); out != "" {
			t.Errorf("second slash invocation in the same session: stdout %q; want silent", out)
		}
	})

	// A load from before a compaction does not silence the slash command: the
	// host inserts the router again, the hook records it past the marker, and
	// the gate then asks only for go-style-core.
	t.Run("slash command after a compaction records the router again", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		gate := filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh")
		if _, out := promptEvent(t, state, "p31", t.TempDir(), "/go-code implement ./dispatch"); out == "" {
			t.Fatal("first slash invocation: want the note")
		}
		hookEvent(t, gate, state, routingPayload("PostToolUse", "p31", "Skill", map[string]any{"skill": "golang-skills:go-style-core"}))
		sessionStart(t, state, "p31", t.TempDir(), "compact")
		if _, out := promptEvent(t, state, "p31", t.TempDir(), "/go-code implement ./dispatch"); !strings.Contains(out, "`/go-code`") {
			t.Fatalf("slash invocation after a compaction: stdout %q; want the slash note again", out)
		}
		code, msg := hookEvent(t, gate, state, routingPayload("PreToolUse", "p31", "Write",
			map[string]any{"file_path": "/repo/dispatch/run.go", "content": "package dispatch\n"}))
		if code != 2 || !strings.Contains(msg, "`golang-skills:go-style-core`") || strings.Contains(msg, "`golang-skills:go-code`") {
			t.Fatalf("edit after the slash reload: exit %d, stderr %q; want 2 naming go-style-core alone", code, msg)
		}
	})

	t.Run("slash command for the other routers", func(t *testing.T) {
		t.Parallel()
		for _, router := range []string{"go-code-refactor", "go-code-review"} {
			state := t.TempDir()
			_, out := promptEvent(t, state, router, t.TempDir(), "/"+router+" ./dispatch")
			if !strings.Contains(out, "`/"+router+"`") || !strings.Contains(out, "`golang-skills:go-style-core`") {
				t.Fatalf("slash %s: stdout %q; want the note naming the command and go-style-core", router, out)
			}
			// The card rides in go-style-core; no note names a file of its own.
			if strings.Contains(out, "CURRENT-GO.md") {
				t.Errorf("slash %s names CURRENT-GO.md, which no longer exists:\n%s", router, out)
			}
			gate := filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh")
			code, msg := hookEvent(t, gate, state, routingPayload("PreToolUse", router, "Write",
				map[string]any{"file_path": "/repo/api/handler.go", "content": "package api\n"}))
			if code != 2 {
				t.Fatalf("edit after slash %s: exit %d, stderr %q; want 2", router, code, msg)
			}
		}
	})

	t.Run("once per skill per session", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		if _, out := promptEvent(t, state, "p9", t.TempDir(), implement); out == "" {
			t.Fatal("first prompt: want the note")
		}
		if _, out := promptEvent(t, state, "p9", t.TempDir(), implement); out != "" {
			t.Fatalf("second prompt in the same session: stdout %q; want silent", out)
		}
		// A refactor later in the same session still gets its own note once.
		if _, out := promptEvent(t, state, "p9", t.TempDir(), refactor); !strings.Contains(out, "`golang-skills:go-code-refactor`") {
			t.Fatalf("refactor after implement: stdout %q; want go-code-refactor", out)
		}
		if _, out := promptEvent(t, state, "other", t.TempDir(), implement); out == "" {
			t.Fatal("another session: want its own note")
		}
	})

	t.Run("silent when the session already loaded the skill", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		hookEvent(t, filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh"), state,
			routingPayload("PostToolUse", "p10", "Skill", map[string]any{"skill": "golang-skills:go-code"}))
		if code, out := promptEvent(t, state, "p10", t.TempDir(), implement); code != 0 || out != "" {
			t.Fatalf("go-code already loaded: exit %d, stdout %q; want silent 0", code, out)
		}
	})

	// The owners come from the gate's own table, read off the files the prompt
	// names, so a session can load everything before its first edit instead of
	// meeting the gate once per owner (five blocks in three sessions on
	// 2026-09-13). go-style-core is always named; test files stay out of the
	// scan; routine code names no owner.
	t.Run("names go-style-core and the owners the target's code points at", func(t *testing.T) {
		t.Parallel()
		cwd := t.TempDir()
		pkg := filepath.Join(cwd, "dispatch")
		if err := os.MkdirAll(pkg, 0o755); err != nil {
			t.Fatal(err)
		}
		src := "package dispatch\n\nfunc Run(ctx context.Context) error {\n\tctx, cancel := context.WithTimeout(ctx, time.Second)\n\tdefer cancel()\n\treturn fmt.Errorf(\"run: %w\", run(ctx))\n}\n"
		if err := os.WriteFile(filepath.Join(pkg, "dispatch.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pkg, "dispatch_test.go"), []byte("package dispatch\n\nimport \"net/http\"\n\nvar _ = http.StatusOK\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, out := promptEvent(t, t.TempDir(), "p13", cwd, refactor)
		for _, want := range []string{"`golang-skills:go-code-refactor`", "`golang-skills:go-style-core`", "`golang-skills:go-error-handling`", "`golang-skills:go-context`", "Before the first edit"} {
			if !strings.Contains(out, want) {
				t.Errorf("note must name %s:\n%s", want, out)
			}
		}
		if strings.Contains(out, "`golang-skills:go-http`") {
			t.Errorf("a test file's imports must not name an owner:\n%s", out)
		}
		if strings.Contains(out, "`golang-skills:go-defensive`") {
			t.Errorf("defer cancel() is routine; it must not name go-defensive:\n%s", out)
		}
		// A bare package name in the prompt resolves against cwd too.
		if _, out := promptEvent(t, t.TempDir(), "p14", cwd, "Спрости Go-пакет dispatch, не змінюючи поведінки"); !strings.Contains(out, "`golang-skills:go-context`") {
			t.Errorf("bare package name: stdout %q; want go-context", out)
		}
		plain := filepath.Join(cwd, "plain")
		if err := os.MkdirAll(plain, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(plain, "plain.go"), []byte("package plain\n\nfunc Add(a, b int) int { return a + b }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, out = promptEvent(t, t.TempDir(), "p15", cwd, "Refactor the Go package in ./plain so it reads better.")
		if strings.Contains(out, "owners its code points at") || !strings.Contains(out, "`golang-skills:go-style-core`") {
			t.Errorf("routine code must name go-style-core and no owner:\n%s", out)
		}
	})

	// A refactor rewrites declarations; other work fills or changes bodies,
	// and the gate names go-interfaces at an edit that declares one.
	t.Run("a declared interface names go-interfaces for a refactor only", func(t *testing.T) {
		t.Parallel()
		cwd := t.TempDir()
		pkg := filepath.Join(cwd, "dispatch")
		if err := os.MkdirAll(pkg, 0o755); err != nil {
			t.Fatal(err)
		}
		src := "package dispatch\n\ntype Store interface {\n\tGet(id string) (string, error)\n}\n\nfunc Run(s Store) error {\n\t_, err := s.Get(\"a\")\n\treturn fmt.Errorf(\"run: %w\", err)\n}\n"
		if err := os.WriteFile(filepath.Join(pkg, "dispatch.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, out := promptEvent(t, t.TempDir(), "p32", cwd, refactor); !strings.Contains(out, "`golang-skills:go-interfaces`") {
			t.Errorf("refactor note must name go-interfaces:\n%s", out)
		}
		_, out := promptEvent(t, t.TempDir(), "p33", cwd, "Fix the bug in the Go package in ./dispatch.")
		if strings.Contains(out, "`golang-skills:go-interfaces`") || !strings.Contains(out, "`golang-skills:go-error-handling`") {
			t.Errorf("a fix must name go-error-handling and not go-interfaces:\n%s", out)
		}
	})

	// The hook settles "if you write or edit a test" by fact: a change to a
	// package that has tests edits them, one to a package without tests
	// keeps the condition.
	t.Run("a package with tests names go-testing without a condition", func(t *testing.T) {
		t.Parallel()
		cwd := t.TempDir()
		for _, name := range []string{"tested/tested.go", "tested/tested_test.go", "bare/bare.go"} {
			path := filepath.Join(cwd, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("package "+filepath.Base(filepath.Dir(path))+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		const unconditional, conditional = "too, since this package has tests", "if you write or edit a test"
		if _, out := promptEvent(t, t.TempDir(), "p34", cwd, "Fix the bug in the Go package in ./tested."); !strings.Contains(out, unconditional) || strings.Contains(out, conditional) {
			t.Errorf("a package with a test file: want %q and no condition:\n%s", unconditional, out)
		}
		if _, out := promptEvent(t, t.TempDir(), "p35", cwd, "Fix the bug in the Go package in ./bare."); !strings.Contains(out, conditional) || strings.Contains(out, unconditional) {
			t.Errorf("a package without a test file: want %q:\n%s", conditional, out)
		}
	})

	t.Run("ukrainian wording", func(t *testing.T) {
		t.Parallel()
		if _, out := promptEvent(t, t.TempDir(), "p11", t.TempDir(), "Реалізуй Go-пакет у ./catalog за документацією"); !strings.Contains(out, "`golang-skills:go-code`") {
			t.Fatalf("Ukrainian implement: stdout %q; want go-code", out)
		}
		if _, out := promptEvent(t, t.TempDir(), "p12", t.TempDir(), "Спрости цей Go-пакет, не змінюючи поведінки"); !strings.Contains(out, "`golang-skills:go-code-refactor`") {
			t.Fatalf("Ukrainian simplify: stdout %q; want go-code-refactor", out)
		}
	})

	t.Run("russian wording", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			prompt, cwd, want string
		}{
			{"Реализуй пакет на Go в ./catalog по документации", t.TempDir(), "`golang-skills:go-code`"},
			{"Упрости этот Go-пакет, не меняя поведения", t.TempDir(), "`golang-skills:go-code-refactor`"},
			{"Используй go-code и почини обработчик заказов", t.TempDir(), "`golang-skills:go-code`"},
			// Without the word Go: a directory of Go code and a Russian code noun.
			{"Добавь обработчик, который возвращает баланс счёта в JSON", goRepo(t), "`golang-skills:go-code`"},
			{"Почини баг в функции ParseConfig", goRepo(t), "`golang-skills:go-code`"},
		}
		for _, tc := range cases {
			if _, out := promptEvent(t, t.TempDir(), "p18", tc.cwd, tc.prompt); !strings.Contains(out, tc.want) {
				t.Errorf("Russian prompt %q: stdout %q; want %s", tc.prompt, out, tc.want)
			}
		}
		// A question does not start the edit router.
		if _, out := promptEvent(t, t.TempDir(), "p19", goRepo(t), "Объясни, как работает эта функция на Go?"); out != "" {
			t.Errorf("Russian question: stdout %q; want silent", out)
		}
	})

	// Without CLAUDE_PLUGIN_ROOT the hook is not wired as a plugin, and the note
	// names the skills by bare names, as such a host registers them.
	t.Run("bare names outside a plugin", func(t *testing.T) {
		t.Parallel()
		_, out := promptEvent(t, t.TempDir(), "p20", t.TempDir(), implement, "CLAUDE_PLUGIN_ROOT=")
		if !strings.Contains(out, "Skill tool, name `go-code`") || strings.Contains(out, "golang-skills:go-") {
			t.Fatalf("note outside a plugin: stdout %q; want bare `go-code`", out)
		}
	})
}

// subagentStdout returns what the host adds to the context from a hook's
// stdout: plain text for SessionStart, and for SubagentStart only the
// additionalContext of a JSON reply — the host drops plain stdout there, so a
// non-JSON SubagentStart reply fails the test.
func subagentStdout(t *testing.T, event, out string) string {
	t.Helper()
	if event != "SubagentStart" || out == "" {
		return out
	}
	var reply struct {
		Hook struct {
			Event   string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil || reply.Hook.Event != "SubagentStart" {
		t.Fatalf("SubagentStart stdout = %q (%v), want JSON hookSpecificOutput.additionalContext: a subagent never sees plain stdout", out, err)
	}
	return reply.Hook.Context
}

// subagentEvent runs the SubagentStart hook and returns its exit code and
// what the host adds to the subagent's context.
func subagentEvent(t *testing.T, event, cwd, agentType string, env ...string) (int, string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"hook_event_name": event,
		"session_id":      "sub1",
		"cwd":             cwd,
		"agent_id":        "a1",
		"agent_type":      agentType,
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), "bash", filepath.Join(repoRoot(t), "hooks", "go-subagent-routing.sh"))
	cmd.Stdin = strings.NewReader(string(body))
	cmd.Env = append(append(os.Environ(),
		"CLAUDE_PLUGIN_ROOT="+repoRoot(t),
		"CLAUDE_PROJECT_DIR="+repoRoot(t),
		"PLUGIN_ROOT="), env...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if stderr.Len() > 0 {
		t.Errorf("subagent hook wrote to stderr, which a SubagentStart hook must not:\n%s", stderr.String())
	}
	if err == nil {
		return 0, subagentStdout(t, event, stdout.String())
	}
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("run subagent hook: %v", err)
	}
	return exitErr.ExitCode(), subagentStdout(t, event, stdout.String())
}

// sessionStart runs go-subagent-routing.sh on SessionStart with source and
// CLAUDE_PLUGIN_DATA=state, and returns its stdout, which the host adds to the
// context as it is.
func sessionStart(t *testing.T, state, session, cwd, source string) string {
	t.Helper()
	script := filepath.Join(repoRoot(t), "hooks", "go-subagent-routing.sh")
	code, out, stderr := hookOutput(t, script, state, map[string]any{
		"hook_event_name": "SessionStart",
		"session_id":      session,
		"cwd":             cwd,
		"source":          source,
	})
	if code != 0 || stderr != "" {
		t.Fatalf("SessionStart %s: exit %d, stderr %q; want 0 and no stderr", source, code, stderr)
	}
	return out
}

// TestSubagentRouting drives the SubagentStart hook: a subagent started in a
// Go project is told which router to load, and so is the next one, since
// each subagent starts with an empty context; a subagent started outside Go,
// or as the plugin's own go-verify or a read-only security agent, hears nothing.
func TestSubagentRouting(t *testing.T) {
	t.Parallel()
	goDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(goDir, "go.mod"), []byte("module scratch\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}

	t.Run("Go project names the routers", func(t *testing.T) {
		t.Parallel()
		for i := range 2 {
			code, out := subagentEvent(t, "SubagentStart", goDir, "general-purpose")
			if code != 0 {
				t.Fatalf("subagent %d in a Go directory: exit %d, want 0", i, code)
			}
			for _, want := range []string{
				"name `golang-skills:go-code`",
				"name `golang-skills:go-style-core`",
				"`golang-skills:go-code-refactor`",
				"name `golang-skills:go-testing`) too, since a refactor often edits tests",
				"Before the first edit",
				"one message",
				"do not put Edit, Write or MultiEdit",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("subagent %d note must mention %q:\n%s", i, want, out)
				}
			}
		}
	})

	t.Run("silent outside Go", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("docs\n"), 0o644); err != nil {
			t.Fatalf("write README.md: %v", err)
		}
		if code, out := subagentEvent(t, "SubagentStart", dir, "general-purpose"); code != 0 || out != "" {
			t.Fatalf("subagent outside Go: exit %d, stdout %q; want silent 0", code, out)
		}
	})

	t.Run("silent for go-verify and agents that write no Go", func(t *testing.T) {
		t.Parallel()
		for _, agent := range silentAgents() {
			if code, out := subagentEvent(t, "SubagentStart", goDir, agent); code != 0 || out != "" {
				t.Fatalf("%s subagent: exit %d, stdout %q; want silent 0", agent, code, out)
			}
		}
	})

	t.Run("agents that write code still hear the note", func(t *testing.T) {
		t.Parallel()
		for _, agent := range notedAgents() {
			if code, out := subagentEvent(t, "SubagentStart", goDir, agent); code != 0 || !strings.Contains(out, "`golang-skills:go-code`") {
				t.Errorf("%s subagent: exit %d, stdout %q; want the router note", agent, code, out)
			}
		}
	})

	t.Run("session start in Go names both skills", func(t *testing.T) {
		t.Parallel()
		code, out := subagentEvent(t, "SessionStart", goDir, "")
		if code != 0 {
			t.Fatalf("session start in a Go directory: exit %d, want 0", code)
		}
		for _, want := range []string{"name `golang-skills:go-code`", "name `golang-skills:go-style-core`", "Before the first edit", "one message"} {
			if !strings.Contains(out, want) {
				t.Errorf("session start note must mention %q:\n%s", want, out)
			}
		}
	})

	t.Run("session start silent outside Go", func(t *testing.T) {
		t.Parallel()
		if code, out := subagentEvent(t, "SessionStart", t.TempDir(), ""); code != 0 || out != "" {
			t.Fatalf("session start outside Go: exit %d, stdout %q; want silent 0", code, out)
		}
	})

	// After a compaction the first edit is behind the session: the note asks
	// for the skills before the next one and says why, in the same sentence
	// shape. Only the compact source leaves a marker for the gate.
	t.Run("compaction names the next edit; startup is unchanged", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		hookEvent(t, filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh"), state,
			routingPayload("PostToolUse", "c3", "Skill", map[string]any{"skill": "golang-skills:go-code"}))
		marker := filepath.Join(state, "routing", "c3", "compacted")

		out := sessionStart(t, state, "c3", goDir, "startup")
		if !strings.Contains(out, "Before the first edit, load the `golang-skills:go-code` skill") || strings.Contains(out, "compaction") {
			t.Errorf("startup note changed:\n%s", out)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Errorf("startup wrote %s; only a compaction does", marker)
		}

		out = sessionStart(t, state, "c3", goDir, "compact")
		for _, want := range []string{"compaction keeps at most the start of each loaded skill",
			"Before the next edit, load the `golang-skills:go-code` skill", "name `golang-skills:go-style-core`", "one message"} {
			if !strings.Contains(out, want) {
				t.Errorf("compaction note must mention %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, "Before the first edit") {
			t.Errorf("compaction note still says the first edit:\n%s", out)
		}
		if raw, err := os.ReadFile(marker); err != nil || string(raw) != "1\n" {
			t.Errorf("marker after compacting one load = %q, %v; want the line count of loaded, 1", raw, err)
		}
	})
}

// ladderEvent runs the restraint ladder hook with payload on stdin and returns
// its exit code and stdout, which the host adds to the context.
func ladderEvent(t *testing.T, state string, payload map[string]any, env ...string) (int, string) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), "bash", filepath.Join(repoRoot(t), "hooks", "go-restraint-ladder.sh"))
	cmd.Stdin = strings.NewReader(string(body))
	cmd.Env = append(append(os.Environ(), "CLAUDE_PLUGIN_DATA="+state, "GOLANG_SKILLS_LADDER="), env...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if stderr.Len() > 0 {
		t.Errorf("ladder hook wrote to stderr:\n%s", stderr.String())
	}
	event, _ := payload["hook_event_name"].(string)
	if err == nil {
		return 0, subagentStdout(t, event, stdout.String())
	}
	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("run ladder hook: %v", err)
	}
	return exitErr.ExitCode(), subagentStdout(t, event, stdout.String())
}

// TestLadderHook drives the restraint ladder hook: a session or subagent
// started in a Go project gets the ladder from LADDER.md and the
// level line from go-code's Intensity table; a level word in a prompt sets the
// level for the rest of the session; GOLANG_SKILLS_LADDER sets the starting
// level or turns the hook off.
func TestLadderHook(t *testing.T) {
	t.Parallel()
	goDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(goDir, "go.mod"), []byte("module scratch\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	start := func(session, cwd string) map[string]any {
		return map[string]any{"hook_event_name": "SessionStart", "source": "startup", "session_id": session, "cwd": cwd}
	}
	prompt := func(session, text string) map[string]any {
		return map[string]any{"hook_event_name": "UserPromptSubmit", "session_id": session, "cwd": goDir, "prompt": text}
	}
	subagent := func(session, agent string) map[string]any {
		return map[string]any{"hook_event_name": "SubagentStart", "session_id": session, "cwd": goDir, "agent_type": agent}
	}

	t.Run("session start in Go prints the ladder at full", func(t *testing.T) {
		t.Parallel()
		code, out := ladderEvent(t, t.TempDir(), start("l1", goDir))
		if code != 0 {
			t.Fatalf("exit %d, want 0", code)
		}
		owner := filepath.Join(repoRoot(t), "skills", "go-code-refactor", "references", "LADDER.md")
		// The file from the ladder to its end, so no model needs to Read it.
		for _, want := range []string{owner, "do not Read that file", "## The Restraint Ladder", "Does this need to exist at all?", "Can it be one line?", "**What to preserve**", "## When to ask the user", "`skipped: <X>, add when <Y>`", "Restraint level `full`", "as written. The default."} {
			if !strings.Contains(out, want) {
				t.Errorf("session start must print %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, "> Sources:") {
			t.Errorf("the file's header is not printed:\n%s", out)
		}
	})

	t.Run("silent outside Go", func(t *testing.T) {
		t.Parallel()
		if code, out := ladderEvent(t, t.TempDir(), start("l2", t.TempDir())); code != 0 || out != "" {
			t.Fatalf("session outside Go: exit %d, stdout %q; want silent 0", code, out)
		}
	})

	t.Run("a level word holds for the session", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		_, out := ladderEvent(t, state, prompt("l3", "/golang-skills:go-code ultra ./feed"))
		if !strings.Contains(out, "restraint level `ultra`") || !strings.Contains(out, "`Need <X>? <Y> covers it.`") {
			t.Fatalf("/go-code ultra: stdout %q; want the ultra line", out)
		}
		if _, out := ladderEvent(t, state, start("l3", goDir)); !strings.Contains(out, "Restraint level `ultra`") {
			t.Errorf("compact after ultra: stdout %q; want level ultra", out)
		}
		if _, out := ladderEvent(t, state, subagent("l3", "general-purpose")); !strings.Contains(out, "Restraint level `ultra`") {
			t.Errorf("subagent after ultra: stdout %q; want level ultra", out)
		}
		if _, out := ladderEvent(t, state, prompt("l3", "Lite mode: add a handler that returns the balance")); !strings.Contains(out, "`lazier: <X>`") {
			t.Errorf("lite mode: stdout %q; want the lite line", out)
		}
		if _, out := ladderEvent(t, state, prompt("l4", "режим ultra, додай хендлер")); !strings.Contains(out, "`ultra`") {
			t.Errorf("режим ultra: stdout %q; want the ultra line", out)
		}
	})

	t.Run("prompts without a level word stay silent", func(t *testing.T) {
		t.Parallel()
		// A refactor runs at full, so its command sets no level.
		for _, p := range []string{"Implement the Go package in ./feed", "/go-code-refactor ultra ./dispatch", "/go-code ./feed"} {
			if code, out := ladderEvent(t, t.TempDir(), prompt("l5", p)); code != 0 || out != "" {
				t.Errorf("prompt %q: exit %d, stdout %q; want silent 0", p, code, out)
			}
		}
	})

	t.Run("IDE context sets no level and hides no command", func(t *testing.T) {
		t.Parallel()
		const selected = "<ide_selection>The user selected the lines 3 to 3 from /repo/README.md:\nRun the linter in lite mode first.\n\nThis may or may not be related to the current task.</ide_selection>"
		if code, out := ladderEvent(t, t.TempDir(), prompt("l10", selected+"Implement the Go package in ./feed")); code != 0 || out != "" {
			t.Errorf("level word inside the selection: exit %d, stdout %q; want silent 0", code, out)
		}
		const opened = "<ide_opened_file>The user opened the file /repo/feed/feed.go in the IDE. This may or may not be related to the current task.</ide_opened_file>"
		if _, out := ladderEvent(t, t.TempDir(), prompt("l11", opened+"/go-code ultra ./feed")); !strings.Contains(out, "restraint level `ultra`") {
			t.Errorf("/go-code ultra after IDE context: stdout %q; want the ultra line", out)
		}
	})

	t.Run("GOLANG_SKILLS_LADDER sets the start level or turns the hook off", func(t *testing.T) {
		t.Parallel()
		if _, out := ladderEvent(t, t.TempDir(), start("l6", goDir), "GOLANG_SKILLS_LADDER=lite"); !strings.Contains(out, "Restraint level `lite`") {
			t.Errorf("GOLANG_SKILLS_LADDER=lite: stdout %q; want level lite", out)
		}
		for _, payload := range []map[string]any{start("l7", goDir), prompt("l7", "/go-code ultra ./feed"), subagent("l7", "general-purpose")} {
			if code, out := ladderEvent(t, t.TempDir(), payload, "GOLANG_SKILLS_LADDER=off"); code != 0 || out != "" {
				t.Errorf("GOLANG_SKILLS_LADDER=off, %v: exit %d, stdout %q; want silent 0", payload["hook_event_name"], code, out)
			}
		}
	})

	t.Run("silent for go-verify and agents that write no Go", func(t *testing.T) {
		t.Parallel()
		for _, agent := range silentAgents() {
			if code, out := ladderEvent(t, t.TempDir(), subagent("l8", agent)); code != 0 || out != "" {
				t.Errorf("%s subagent: exit %d, stdout %q; want silent 0", agent, code, out)
			}
		}
	})

	t.Run("agents that write code still get the ladder", func(t *testing.T) {
		t.Parallel()
		for _, agent := range notedAgents() {
			if code, out := ladderEvent(t, t.TempDir(), subagent("l9", agent)); code != 0 || !strings.Contains(out, "## The Restraint Ladder") {
				t.Errorf("%s subagent: exit %d, stdout %q; want the ladder", agent, code, out)
			}
		}
	})
}

// TestForeignHostHooks перевіряє доставку хуків поза Claude Code.
// Codex шле apply_patch (matcher Edit|Write його все одно запускає).
// Copilot без CLAUDE_PLUGIN_ROOT не повинен отримувати ненульовий код.
// Хост із Edit, але без подій Skill|Read, не блокує правку.
func TestForeignHostHooks(t *testing.T) {
	t.Parallel()
	script := filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh")
	handler := map[string]any{"file_path": "/repo/api/handler.go", "content": "package api\n"}

	t.Run("apply_patch exits 0", func(t *testing.T) {
		t.Parallel()
		payload := routingPayload("PreToolUse", "codex", "apply_patch", map[string]any{
			"command":   "*** Begin Patch\n*** Update File: /repo/api/handler.go\n+package api\n",
			"file_path": "/repo/api/handler.go",
		})
		if code, _, msg := hookOutput(t, script, t.TempDir(), payload); code != 0 || msg != "" {
			t.Fatalf("apply_patch: exit %d, stderr %q; want 0", code, msg)
		}
	})

	t.Run("edit without Claude skill events exits 0", func(t *testing.T) {
		t.Parallel()
		for _, env := range []string{"CLAUDE_PROJECT_DIR=", "PLUGIN_ROOT=" + t.TempDir()} {
			code, msg := hookEventEnv(t, script, t.TempDir(), routingPayload("PreToolUse", "other", "Write", handler), env)
			if code != 0 || msg != "" {
				t.Fatalf("edit with %s: exit %d, stderr %q; want 0", env, code, msg)
			}
		}
	})

	t.Run("hooks.json exits 0 without CLAUDE_PLUGIN_ROOT", func(t *testing.T) {
		t.Parallel()
		raw, err := os.ReadFile(filepath.Join(repoRoot(t), "hooks", "hooks.json"))
		if err != nil {
			t.Fatalf("read hooks.json: %v", err)
		}
		var manifest struct {
			Hooks map[string][]struct {
				Hooks []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"hooks"`
		}
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatalf("hooks.json: %v", err)
		}
		body := `{"hook_event_name":"PreToolUse","session_id":"copilot","tool_name":"Write","tool_input":{"file_path":"/repo/api/handler.go","content":"package api\n"}}`
		var ran int
		for _, entries := range manifest.Hooks {
			for _, entry := range entries {
				for _, h := range entry.Hooks {
					ran++
					cmd := exec.CommandContext(t.Context(), "bash", "-c", h.Command)
					cmd.Stdin = strings.NewReader(body)
					cmd.Env = append(os.Environ(), "CLAUDE_PLUGIN_ROOT=", "CLAUDE_PROJECT_DIR=", "PLUGIN_ROOT=")
					out, err := cmd.CombinedOutput()
					if err == nil {
						continue
					}
					exitErr, ok := errors.AsType[*exec.ExitError](err)
					if !ok || exitErr.ExitCode() != 0 {
						code := -1
						if ok {
							code = exitErr.ExitCode()
						}
						t.Errorf("%s: exit %d, output %q; want 0", h.Command, code, out)
					}
				}
			}
		}
		if ran == 0 {
			t.Fatal("hooks.json has no commands")
		}
	})

	t.Run("guard still runs the routing gate on Claude", func(t *testing.T) {
		t.Parallel()
		raw, err := os.ReadFile(filepath.Join(repoRoot(t), "hooks", "hooks.json"))
		if err != nil {
			t.Fatalf("read hooks.json: %v", err)
		}
		var manifest struct {
			Hooks map[string][]struct {
				Hooks []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"hooks"`
		}
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatalf("hooks.json: %v", err)
		}
		var command string
		for _, entry := range manifest.Hooks["PreToolUse"] {
			for _, h := range entry.Hooks {
				if strings.Contains(h.Command, "go-code-routing.sh") {
					command = h.Command
				}
			}
		}
		if command == "" {
			t.Fatal("PreToolUse has no go-code-routing.sh command")
		}
		cmd := exec.CommandContext(t.Context(), "bash", "-c", command)
		cmd.Stdin = strings.NewReader(`{"hook_event_name":"PreToolUse","session_id":"claude","tool_name":"Write","tool_input":{"file_path":"/repo/api/handler.go","content":"package api\n"}}`)
		cmd.Env = append(os.Environ(),
			"CLAUDE_PLUGIN_ROOT="+repoRoot(t),
			"CLAUDE_PLUGIN_DATA="+t.TempDir(),
			"CLAUDE_PROJECT_DIR="+repoRoot(t),
			"PLUGIN_ROOT=")
		out, err := cmd.CombinedOutput()
		exitErr, ok := errors.AsType[*exec.ExitError](err)
		if !ok || exitErr.ExitCode() != 2 || !strings.Contains(string(out), "go-code") {
			code := 0
			if ok {
				code = exitErr.ExitCode()
			}
			t.Fatalf("Claude guard: exit %d, output %q; want 2 naming go-code", code, out)
		}
	})
}

// noteLinesWithSkillTool вимагає, щоб кожен рядок із Skill tool давав шлях до файлу.
func noteLinesWithSkillTool(t *testing.T, out, skillPath string) {
	t.Helper()
	if !strings.Contains(out, "or read "+skillPath+" whole") {
		t.Errorf("note = %q, want %q", out, "or read "+skillPath+" whole")
	}
	var saw bool
	for line := range strings.SplitSeq(out, "\n") {
		if !strings.Contains(line, "Skill tool") {
			continue
		}
		saw = true
		if !strings.Contains(line, "or read ") {
			t.Errorf("line %q has Skill tool and no read path", line)
		}
	}
	if !saw {
		t.Errorf("note = %q, want a Skill tool line", out)
	}
}

func TestNonClaudeNoteGivesSkillPath(t *testing.T) {
	t.Parallel()
	const prompt = "Implement the Go package in ./feed."
	root := repoRoot(t)
	codePath := filepath.Join(root, "skills", "go-code", "SKILL.md")

	t.Run("prompt", func(t *testing.T) {
		t.Parallel()
		code, out := promptEvent(t, t.TempDir(), "foreign-prompt", t.TempDir(), prompt, "CLAUDE_PROJECT_DIR=")
		if code != 0 {
			t.Fatalf("prompt: exit %d, want 0", code)
		}
		noteLinesWithSkillTool(t, out, codePath)
	})

	t.Run("prompt keeps the Claude router line", func(t *testing.T) {
		t.Parallel()
		_, out := promptEvent(t, t.TempDir(), "claude-prompt", t.TempDir(), prompt)
		if strings.Contains(out, "or read ") {
			t.Fatalf("Claude note changed:\n%s", out)
		}
		const want = "load the `golang-skills:go-code` skill (Skill tool, name `golang-skills:go-code`) and the `golang-skills:go-style-core` skill (Skill tool, name `golang-skills:go-style-core`)"
		if !strings.Contains(out, want) {
			t.Fatalf("Claude note = %q, want %q", out, want)
		}
	})

	t.Run("subagent", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module scratch\n\ngo 1.27\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out := subagentEvent(t, "SubagentStart", dir, "general-purpose", "CLAUDE_PROJECT_DIR=")
		if code != 0 {
			t.Fatalf("subagent: exit %d, want 0", code)
		}
		noteLinesWithSkillTool(t, out, codePath)
		style := filepath.Join(root, "skills", "go-style-core", "SKILL.md")
		if !strings.Contains(out, "or read "+style+" whole") {
			t.Errorf("subagent note = %q, want %s", out, style)
		}
	})
}

// TestOwnershipNote drives the ownership sentence go-code-routing.sh hands a
// Claude Fable 5.2 or Mythos 5.2 session when it loads go-code-refactor. The
// model comes from the payload's model field, else from the last assistant
// message in transcript_path, so a /model switch mid-session counts.
func TestOwnershipNote(t *testing.T) {
	t.Parallel()
	script := filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh")
	const sentence = "You are the owner and long-term maintainer of this codebase, and its design is up to you."
	transcript := func(t *testing.T, models ...string) string {
		t.Helper()
		var b strings.Builder
		b.WriteString(`{"type":"user","message":{"role":"user","content":"refactor it"}}` + "\n")
		for _, m := range models {
			fmt.Fprintf(&b, `{"type":"assistant","message":{"model":%q,"role":"assistant"}}`+"\n", m)
		}
		path := filepath.Join(t.TempDir(), "session.jsonl")
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatalf("write transcript: %v", err)
		}
		return path
	}
	tests := []struct {
		name  string
		skill string
		model string   // the payload's model field
		turns []string // assistant models in the transcript, oldest first
		env   []string
		want  bool
	}{
		{name: "fable from the payload", skill: "golang-skills:go-code-refactor", model: "claude-fable-5-2", want: true},
		{name: "mythos from the transcript", skill: "go-code-refactor", turns: []string{"claude-mythos-5-2"}, want: true},
		{name: "switch to fable mid-session", skill: "go-code-refactor", turns: []string{"claude-opus-5-5", "claude-fable-5-2", "<synthetic>"}, want: true},
		{name: "switch away from fable", skill: "go-code-refactor", turns: []string{"claude-fable-5-2", "claude-opus-5-5"}},
		{name: "another model", skill: "go-code-refactor", model: "claude-opus-5-5"},
		{name: "go-code keeps the minimal diff", skill: "go-code", model: "claude-fable-5-2"},
		{name: "switched off", skill: "go-code-refactor", model: "claude-fable-5-2", env: []string{"GOLANG_SKILLS_OWNERSHIP=off"}},
		{name: "no model known", skill: "go-code-refactor"},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			payload := routingPayload("PostToolUse", fmt.Sprintf("own%d", i), "Skill", map[string]any{"skill": tc.skill})
			if tc.model != "" {
				payload["model"] = tc.model
			}
			if tc.turns != nil {
				payload["transcript_path"] = transcript(t, tc.turns...)
			}
			code, out, stderr := hookOutput(t, script, t.TempDir(), payload, tc.env...)
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			if got := strings.Contains(out, sentence); got != tc.want {
				t.Fatalf("ownership sentence in stdout = %v, want %v; stdout %q", got, tc.want, out)
			}
			if !tc.want {
				return
			}
			var answer struct {
				HookSpecificOutput struct {
					HookEventName     string `json:"hookEventName"`
					AdditionalContext string `json:"additionalContext"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal([]byte(out), &answer); err != nil {
				t.Fatalf("stdout is not hook JSON: %v; %q", err, out)
			}
			if answer.HookSpecificOutput.HookEventName != "PostToolUse" {
				t.Errorf("hookEventName = %q, want PostToolUse", answer.HookSpecificOutput.HookEventName)
			}
		})
	}
}

func TestCompoundGoRouting(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ prompt, first, owner string }{
		{"Find the root cause and fix the leak in worker.go", "go-troubleshooting", ""},
		{"Знайди причину і виправ збій у worker.go", "go-troubleshooting", ""},
		{"Найди причину и исправь ошибку в worker.go", "go-troubleshooting", ""},
		{"Почему worker.go медленно работает? Исправь это", "go-troubleshooting", ""},
		{"Почему worker.go падает? Исправь это", "go-troubleshooting", ""},
		{"Почему worker.go медленно работает? Код пока не меняй", "go-troubleshooting", ""},
		{"Разберись, почему worker.go стал работать медленнее", "go-troubleshooting", ""},
		{"Investigate the performance of worker.go, do not change code yet", "go-troubleshooting", ""},
		{"Check the performance of worker.go, do not edit code", "go-troubleshooting", ""},
		{"Исследуй производительность worker.go, код не меняй", "go-troubleshooting", ""},
		{"Досліди продуктивність worker.go, код не змінюй", "go-troubleshooting", ""},
		{"Почему worker.go тормозит? Код пока не меняй", "go-troubleshooting", ""},
		{"З'ясуй, чому зросло споживання пам'яті у worker.go", "go-troubleshooting", ""},
		{"Check Go performance, do not edit code", "go-troubleshooting", ""},
		{"Review worker.go and fix confirmed findings", "go-code-review", ""},
		{"Зроби рев'ю worker.go і виправ усі зауваження", "go-code-review", ""},
		{"Сделай ревью worker.go и исправь замечания", "go-code-review", ""},
		{"Fix the review findings in worker.go", "go-code", ""},
		{"Упрости worker.go, не меняя поведение", "go-code-refactor", ""},
		{"Отрефактори worker.go", "go-code-refactor", ""},
		{"Відрефактори worker.go", "go-code-refactor", ""},
		{"Why does TestFetch in worker_test.go hang?", "go-troubleshooting", ""},
		{"TestFetch in worker_test.go is flaky, why?", "go-troubleshooting", ""},
		{"worker.go leaks goroutines. Fix it", "go-code", ""},
		{"Refactor worker.go, it leaks memory", "go-code-refactor", ""},
		{"Review worker.go, it leaks memory", "go-code-review", ""},
		{"Update dependencies in go.mod and fix incompatibilities", "go-code", "go-packages"},
		{"Онови go.work", "go-code", "go-packages"},
		{"Обнови go.sum", "go-code", "go-packages"},
		{"Optimize the known hot path in worker.go", "go-code", "go-performance"},
	} {
		code, out := promptEvent(t, t.TempDir(), "compound", t.TempDir(), tc.prompt)
		_, tail, _ := strings.Cut(out, "`golang-skills:")
		first, _, _ := strings.Cut(tail, "`")
		if code != 0 || first != tc.first || (tc.owner != "" && !strings.Contains(out, "`golang-skills:"+tc.owner+"`")) {
			t.Errorf("%q: exit %d, first %q, want %q with %q", tc.prompt, code, first, tc.first, tc.owner)
		}
		if tc.first == "go-troubleshooting" || tc.first == "go-code-review" {
			for _, extra := range []string{"go-code", "go-style-core", "go-performance", "go-linting"} {
				if strings.Contains(out, "`golang-skills:"+extra+"`") {
					t.Errorf("%q: premature %s", tc.prompt, extra)
				}
			}
		}
	}
}

func TestImplicitGoRoutingScope(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ prompt, want string }{
		{"Найди и исправь утечку горутин", "go-troubleshooting"},
		{"Find and fix the goroutine leak", "go-troubleshooting"},
		{"Знайди й усунь витік пам’яті", "go-troubleshooting"},
		{"Check the changes and fix any issues", "go-code-review"},
		{"Look at the changes and fix the problems", "go-code-review"},
		{"Check changes", "go-code-review"},
		{"Посмотри изменения и исправь найденные проблемы", "go-code-review"},
		{"Поглянь на зміни та виправ проблеми", "go-code-review"},
		{"Проверь изменения и исправь найденные проблемы", "go-code-review"},
		{"Найди причину и исправь", "go-troubleshooting"},
		{"Разберись, почему выросло потребление памяти", "go-troubleshooting"},
		{"Проверь производительность, код пока не меняй", "go-troubleshooting"},
		{"This service leaks goroutines", "go-troubleshooting"},
		{"The service is leaking memory", "go-troubleshooting"},
		{"Memory grows until OOM, investigate", "go-troubleshooting"},
		{"Memory usage keeps growing", "go-troubleshooting"},
		{"Память растёт до OOM, разберись", "go-troubleshooting"},
		{"Пам’ять постійно росте", "go-troubleshooting"},
		{"Сервис течёт горутинами", "go-troubleshooting"},
		{"Сервіс тече горутинами", "go-troubleshooting"},
		{"Why does this test hang?", "go-troubleshooting"},
		{"Почему этот тест зависает?", "go-troubleshooting"},
		{"Чому цей тест зависає?", "go-troubleshooting"},
		{"What leaks goroutines in Go?", "go-<topic>"},
		{"How do I avoid goroutine leaks in Go?", "go-<topic>"},
		{"The frontend leaks memory", ""},
		{"Why does app.py hang?", ""},
		{"Обнови зависимости и исправь несовместимости", "go-packages"},
		{"Упрости код, не меняя поведение", "go-code-refactor"},
		{"Update npm dependencies in package.json", ""},
		{"Find the root cause in app.py", ""},
		{"Why is the frontend slow?", ""},
		{"Where is go.work?", ""},
		{"Translate into English: обнови go.sum", ""},
	} {
		code, out := promptEvent(t, t.TempDir(), "scope", dir, tc.prompt)
		if code != 0 || (tc.want == "" && out != "") || (tc.want != "" && !strings.Contains(out, "golang-skills:"+tc.want+"`")) {
			t.Errorf("%q: exit %d, note %.90q, want %q", tc.prompt, code, out, tc.want)
		}
	}
}

// The hook can remain silent on advice. Direct skill selection is evaluated
// independently in evals.json, even for the same prompt.
func TestGuidancePromptRouting(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ prompt, first string }{
		{"Find the root cause of the crash in rates.go and fix it.", "go-troubleshooting"},
		{"Fix the diagnosed tax error in rates.go by including the upper bound.", "go-code"},
		{"Propose two architectures for this Go monolith without editing files.", ""},
		{"/go-code-refactor simplify the nested loops in batch.go without changing results.", "go-style-core"},
		{"/opsx:apply fix-rounding /go-code implement the approved Go behavior change.", "go-code"},
	} {
		code, out := promptEvent(t, t.TempDir(), "guidance", t.TempDir(), tc.prompt)
		if strings.HasPrefix(tc.prompt, "/go-code-refactor ") {
			requireGuidance(t, out, "`/go-code-refactor` command inserted", "golang-skills:go-testing")
		}
		_, tail, _ := strings.Cut(out, "`golang-skills:")
		first, _, _ := strings.Cut(tail, "`")
		if code != 0 || first != tc.first || (tc.first == "" && out != "") {
			t.Errorf("%q: exit %d, want first %q, got %q", tc.prompt, code, tc.first, out)
		}
	}
}

func TestOpenCodeAdapter(t *testing.T) {
	_, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("Bun is required for the OpenCode adapter test")
	}
	cmd := exec.CommandContext(t.Context(), "bun", "test", "testdata/opencode-hooks.test.ts")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
