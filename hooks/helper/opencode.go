package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// opencodeHook adapts one event of the opencode v2 plugin
// (hooks/opencode/golang-skills.ts) to the Claude Code hooks that
// hooks/hooks.json wires, and prints {"block": ..., "context": ...}.
// The plugin throws block from tool.execute.before and appends context to
// the tool result or the system prompt. Stop has no opencode counterpart.
func opencodeHook() int {
	d, ok := readEvent()
	if !ok {
		return 0
	}
	payload, scripts := opencodePayload(d)
	if scripts == nil {
		return 0
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0
	}
	pre := payload.str("hook_event_name") == "PreToolUse"
	var block, ctx []string
	for _, s := range scripts {
		b, c := runOpencodeScript(s, body, d.str("cwd"), pre)
		block = appendNonEmpty(block, b)
		ctx = appendNonEmpty(ctx, c)
	}
	reply := object{}
	if len(block) > 0 {
		reply = append(reply, field{"block", strings.Join(block, "\n")})
	}
	if len(ctx) > 0 {
		reply = append(reply, field{"context", strings.Join(ctx, "\n")})
	}
	os.Stdout.WriteString(encode(reply) + "\n")
	return 0
}

// opencodeScript is one hooks.json entry: the script and its timeout.
type opencodeScript struct {
	name    string
	timeout time.Duration
}

var (
	ladderStart   = opencodeScript{"go-restraint-ladder.sh", 90 * time.Second}
	subagentStart = opencodeScript{"go-subagent-routing.sh", 90 * time.Second}
	promptRouting = opencodeScript{"go-prompt-routing.sh", 10 * time.Second}
	ladderPrompt  = opencodeScript{"go-restraint-ladder.sh", 10 * time.Second}
	codeRouting   = opencodeScript{"go-code-routing.sh", 10 * time.Second}
	verifyRouting = opencodeScript{"go-verification-routing.sh", 10 * time.Second}
	vetOnEdit     = opencodeScript{"go-vet-on-edit.sh", 150 * time.Second}
)

// opencodeTools maps opencode v2 tool ids to the Claude Code names the
// hooks match on; other tools reach no hook.
var opencodeTools = map[string]string{
	"edit": "Edit", "write": "Write", "read": "Read", "skill": "Skill", "shell": "Bash", "bash": "Bash",
}

// opencodeInputKeys renames opencode v2 tool arguments to Claude Code's.
var opencodeInputKeys = map[string]string{
	"path": "file_path", "filePath": "file_path", "oldString": "old_string", "newString": "new_string", "id": "skill",
}

// opencodePayload is the Claude Code hook input for an opencode event and
// the hooks.json scripts that receive it, in hooks.json order.
func opencodePayload(d event) (event, []opencodeScript) {
	p := event{"session_id": d.str("session_id"), "cwd": d.str("cwd")}
	switch d.str("event") {
	case "start":
		p["hook_event_name"], p["source"] = "SessionStart", "startup"
		return p, []opencodeScript{ladderStart, subagentStart}
	case "prompt":
		p["hook_event_name"], p["prompt"] = "UserPromptSubmit", d.str("prompt")
		return p, []opencodeScript{promptRouting, ladderPrompt}
	}
	tool := opencodeTools[d.str("tool")]
	if tool == "" {
		return nil, nil
	}
	in := event{}
	for k, v := range d.toolInput() {
		if to, ok := opencodeInputKeys[k]; ok {
			k = to
		}
		in[k] = v
	}
	p["tool_name"], p["tool_input"] = tool, map[string]any(in)
	switch {
	case d.str("event") == "before" && tool == "Bash":
		p["hook_event_name"] = "PreToolUse"
		return p, []opencodeScript{verifyRouting}
	case d.str("event") == "before" && (tool == "Edit" || tool == "Write"):
		p["hook_event_name"] = "PreToolUse"
		return p, []opencodeScript{codeRouting}
	case d.str("event") == "after" && (tool == "Skill" || tool == "Read"):
		p["hook_event_name"] = "PostToolUse"
		return p, []opencodeScript{codeRouting}
	case d.str("event") == "after" && (tool == "Edit" || tool == "Write"):
		p["hook_event_name"] = "PostToolUse"
		return p, []opencodeScript{vetOnEdit}
	}
	return nil, nil
}

// runOpencodeScript runs one hook as Claude Code would and reads its answer
// the same way: exit 2 blocks a PreToolUse with stderr and hands stderr to
// the model elsewhere, a JSON stop answer blocks with its reason, and
// additionalContext, systemMessage or plain stdout is context. A hook that
// fails otherwise or times out says nothing, as in Claude Code.
// CLAUDE_PROJECT_DIR arms the routing gate, which stays off on hosts that
// send no Skill|Read events; this adapter sends them.
func runOpencodeScript(s opencodeScript, body []byte, cwd string, pre bool) (block, ctx string) {
	c, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	cmd := exec.CommandContext(c, "bash", filepath.Join("hooks", s.name))
	cmd.Dir = os.Getenv("GOLANG_SKILLS_HOOK_ROOT")
	cmd.Env = append(os.Environ(), "CLAUDE_PROJECT_DIR="+cwd, "GOLANG_SKILLS_HOST=opencode")
	cmd.Stdin = bytes.NewReader(body)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 2 {
			if pre {
				return strings.TrimSpace(stderr.String()), ""
			}
			return "", strings.TrimSpace(stderr.String())
		}
		return "", ""
	}
	out := strings.TrimSpace(stdout.String())
	var answer struct {
		Continue      *bool  `json:"continue"`
		StopReason    string `json:"stopReason"`
		SystemMessage string `json:"systemMessage"`
		Hook          struct {
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if !strings.HasPrefix(out, "{") || json.Unmarshal([]byte(out), &answer) != nil {
		return "", out
	}
	if answer.Continue != nil && !*answer.Continue {
		return answer.StopReason, ""
	}
	return "", strings.TrimSpace(answer.Hook.AdditionalContext + "\n" + answer.SystemMessage)
}

func appendNonEmpty(list []string, s string) []string {
	if s == "" {
		return list
	}
	return append(list, s)
}
