package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	if d.str("event") == "status" {
		if _, err := os.Stdout.WriteString(encode(object{{"handled", true}, {"packages", []packageState{packageStatus(d)}}}) + "\n"); err != nil {
			return 1
		}
		return 0
	}
	var packages []packageState
	var block, ctx []string
	var goEdit bool
	var routeBlock bool
	var pending []string
	for _, item := range opencodeEdits(d) {
		payload, scripts := opencodePayload(item)
		if scripts == nil {
			continue
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return 0
		}
		if d.str("event") == "after" && scripts[0] == vetOnEdit && strings.HasSuffix(payload.toolInput().str("file_path"), ".go") {
			goEdit = true
		}
		if payload.str("tool_name") == "Edit" || payload.str("tool_name") == "Write" {
			if path := payload.toolInput().str("file_path"); d.str("event") == "before" && strings.HasSuffix(path, ".go") {
				dir := filepath.Dir(resolve(path))
				packages = append(packages, packageState{Dir: dir, Tests: packageTests(dir)})
			}
		}
		pre := payload.str("hook_event_name") == "PreToolUse"
		for _, s := range scripts {
			b, c := runOpencodeScript(s, body, d.str("cwd"), pre, item.str("patch_files"), item["file_only"] == true)
			if b != "" && s == codeRouting {
				routeBlock = true
			}
			block = appendNonEmpty(block, b)
			ctx = appendNonEmpty(ctx, c)
		}
		if goEdit && scripts[0] == vetOnEdit && item["file_only"] != true {
			pkg := editState(d.sessionID(), payload.toolInput().str("file_path"))
			packages = append(packages, pkg)
			pending = append(pending, pkg.Pending...)
			if pkg.Run != "" {
				recipe := shellJoin([]string{"bash", filepath.Join(os.Getenv("GOLANG_SKILLS_HOOK_ROOT"), "hooks/go-check-receipt.sh"), "--finish", pkg.Run, pkg.Dir})
				ctx = append(ctx, "After --gate, confirm package formatting, build, vet, race tests and bundled lint with "+recipe+". Run additional project checks separately.")
			}
		}
		if len(block) > 0 {
			break
		}
	}
	reply := object{{"packages", packages}, {"handled", true}, {"goEdit", goEdit}, {"routeBlock", routeBlock}, {"pending", dedupe(pending)}}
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
	"multiedit": "Edit", "execute": "Bash", "edit": "Edit", "write": "Write", "read": "Read", "skill": "Skill", "shell": "Bash", "bash": "Bash",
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
	if path := in.str("file_path"); path != "" && !filepath.IsAbs(path) && filepath.IsAbs(d.str("cwd")) {
		in["file_path"] = filepath.Join(d.str("cwd"), path)
	}
	if edits, ok := in["edits"].([]any); ok {
		for _, raw := range edits {
			if edit, ok := raw.(map[string]any); ok && edit["newString"] != nil {
				edit["new_string"] = edit["newString"]
			}
		}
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
func runOpencodeScript(s opencodeScript, body []byte, cwd string, pre bool, patchFiles string, fileOnly bool) (block, ctx string) {
	c, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()
	cmd := exec.CommandContext(c, "bash", filepath.Join("hooks", s.name))
	cmd.Dir = os.Getenv("GOLANG_SKILLS_HOOK_ROOT")
	cmd.Env = append(os.Environ(), "CLAUDE_PROJECT_DIR="+cwd, "GOLANG_SKILLS_HOST=opencode")
	cmd.Env = append(cmd.Env, "GOLANG_SKILLS_PATCH_FILE_ONLY=0", "GOLANG_SKILLS_PATCH_FILES="+patchFiles)
	if fileOnly {
		cmd.Env = append(cmd.Env, "GOLANG_SKILLS_PATCH_FILE_ONLY=1")
	}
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

// Recognize literal cat heredocs only. Never evaluate command text or
// infer success from a redirect. Other shell operations stay opaque.
var goHeredoc = regexp.MustCompile(`^\s*cat\s+(?:(?:<<-?\s*['"]?\w+['"]?\s+)?>>?\s*['"]?([./A-Za-z0-9_-]+\.go)['"]?(?:\s+<<-?\s*['"]?\w+['"]?)?)\s*$`)

// Expand only patch destinations under the workspace. A patch header is
// model input, so never use it to run package checks outside that root.
func opencodeEdits(d event) []event {
	var paths []string
	var edits []event
	in := d.toolInput()
	patch := in.str("patchText")
	switch d.str("tool") {
	case "shell", "bash", "execute":
		if d.str("event") == "before" {
			edits = append(edits, d)
		}
		line, body, ok := strings.Cut(in.str("command"), "\n")
		match := goHeredoc.FindStringSubmatch(line)
		if !ok || !strings.Contains(line, "<<") || match == nil {
			return edits
		}
		paths = []string{match[1]}
		patch = body
	case "go_batch":
		if d.str("event") != "after" {
			return nil
		}
		list, _ := in["paths"].([]any)
		for _, v := range list {
			if path, ok := v.(string); ok && !strings.ContainsAny(path, "\r\n\x00") {
				paths = append(paths, path)
			}
		}
		paths = dedupe(paths)
	case "apply_patch":
		if patch == "" {
			patch = in.str("patch")
		}
		paths = patchFiles(patch)
	default:
		return []event{d}
	}
	root := d.str("cwd")
	if !filepath.IsAbs(root) {
		return edits
	}
	last := map[string]event{}
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		path = filepath.Clean(path)
		rel, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsLocal(rel) || filepath.Ext(path) != ".go" {
			continue
		}
		item := event{"cwd": root, "session_id": d.sessionID(), "event": d.str("event"), "tool": "edit", "tool_input": map[string]any{"path": path}}
		if d.str("event") == "after" {
			physical, err := filepath.EvalSymlinks(path)
			if err != nil || !isFile(physical) {
				continue
			}
			base, err := filepath.EvalSymlinks(root)
			if err != nil || !strings.HasPrefix(physical, base+string(filepath.Separator)) {
				continue
			}
			dir := filepath.Dir(physical)
			if prev := last[dir]; prev != nil {
				prev["file_only"] = true
				item["patch_files"] = prev.str("patch_files") + prev.toolInput().str("path") + ":\n"
			}
			last[dir] = item
		} else {
			item.toolInput()["new_string"] = patch
		}
		edits = append(edits, item)
	}
	return edits
}

// Report only gaps. A passing edit receipt still needs the normal verifier
// before an agent can reuse it, even if the latest snapshot looks clean.
func opencodePending(session, file string) []string {
	var latest generation
	state := filepath.Join(stateBase(), "verification", digest([]byte(session)))
	if readJSON(filepath.Join(state, "latest"), &latest) != nil || latest.Package != filepath.Dir(resolve(file)) {
		return []string{"unverified package"}
	}
	var missing []string
	for _, check := range []string{"gofmt", "vet", "test", "lint"} {
		r, err := readReceipt(filepath.Join(latest.RunDir, check+".json"))
		if err != nil || r.Check != check || resolve(r.File) != resolve(file) || r.Status != "pass" {
			missing = append(missing, check)
		}
	}
	if sessionName.MatchString(session) && isFile(filepath.Join(stateBase(), "routing", session, "contract-requested")) && !hasTests([]string{file}) {
		missing = append(missing, "contract tests unless excluded")
	}
	return missing
}
