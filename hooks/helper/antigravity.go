package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
)

// antigravityEdit adapts a PostToolUse event of the Antigravity CLI (agy) to
// the existing file checker. agy has no additional context for a finished
// tool: overwriteResult replaces what the model reads, so the answer repeats
// the original result before the findings. An empty object leaves it untouched.
func antigravityEdit() int {
	reply := object{}
	if result := antigravityResult(); result != "" {
		reply = object{{"overwriteResult", result}}
	}
	fmt.Println(encode(reply))
	return 0
}

// antigravityResult is the tool result with the check report appended, or ""
// when the event edited no Go file or the checker had nothing to say.
func antigravityResult() string {
	d, ok := readEvent()
	if !ok || d.str("error") != "" {
		return ""
	}
	call, _ := d["toolCall"].(map[string]any)
	tool := event(call).str("name")
	args, _ := call["args"].(map[string]any)
	path := event(args).str("Path")
	if (tool != "edit_file" && tool != "write_file") || filepath.Ext(path) != ".go" {
		return ""
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(d.str("cwd"), path)
	}
	payload := event{
		"hook_event_name": "PostToolUse", "session_id": d.str("rootConversationId"), "cwd": d.str("cwd"),
		"tool_name": "Write", "tool_input": map[string]any{"file_path": path},
	}
	// A subagent has its own conversation under the root one.
	if id := d.str("conversationId"); id != d.str("rootConversationId") {
		payload["agent_id"] = id
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	// Like opencode, agy registers skills by bare name.
	_, report := runOpencodeScript(vetOnEdit, body, d.str("cwd"), false, "", false)
	if report == "" {
		return ""
	}
	return d.str("result") + "\n\n" + report
}
