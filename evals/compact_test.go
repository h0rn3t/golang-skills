package evals_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const compactStart = "<!-- compact-go-v1 -->"
const compactEnd = "<!-- /compact-go -->"

func renderCompact(owners map[string]string) (string, error) {
	parts := []string{compactStart}
	for _, name := range []string{"style-core", "testing", "linting"} {
		text := owners[name]
		if strings.Count(text, "<!-- compact-owner -->") != 1 || strings.Count(text, compactEnd) != 1 {
			return "", fmt.Errorf("missing or duplicate %s excerpt", name)
		}
		_, body, _ := strings.Cut(text, "<!-- compact-owner -->")
		body, _, ok := strings.Cut(body, compactEnd)
		if !ok || strings.TrimSpace(body) == "" {
			return "", fmt.Errorf("invalid %s excerpt", name)
		}
		parts = append(parts, strings.TrimSpace(body))
	}
	return strings.Join(parts, "\n\n") + "\n" + compactEnd, nil
}

func TestCompactOwners(t *testing.T) {
	root := filepath.Join(repoRoot(t), "skills")
	owners := map[string]string{}
	for _, name := range []string{"style-core", "testing", "linting"} {
		owners[name] = readFile(t, filepath.Join(root, "go-"+name, "SKILL.md"))
	}
	block, err := renderCompact(owners)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "go-code/SKILL.md")
	original := readFile(t, path)
	before, tail, ok := strings.Cut(original, compactStart)
	_, after, end := strings.Cut(tail, compactEnd)
	if !ok || !end || strings.Contains(after, compactStart) {
		t.Fatal("invalid compact markers")
	}
	if want := before + block + after; original != want {
		if os.Getenv("UPDATE_COMPACT") != "1" {
			t.Fatal("stale go-code block, regenerate per RULE_OWNERSHIP.md")
		}
		if err := os.WriteFile(path, []byte(want), 0644); err != nil {
			t.Fatal(err)
		}
	}
	owners["testing"] = strings.Replace(owners["testing"], compactEnd, "changed"+compactEnd, 1)
	if changed, err := renderCompact(owners); err != nil || changed == block {
		t.Fatal("stale copy undetected")
	}
	owners["testing"] += owners["testing"]
	if _, err := renderCompact(owners); err == nil {
		t.Fatal("duplicate owner accepted")
	}
}

type delivery struct{ name, text string }

func checkCompact(items ...delivery) error {
	total := 0
	var details strings.Builder
	for _, item := range items {
		total += len(item.text)
		fmt.Fprintf(&details, "%s=%d ", item.name, len(item.text))
	}
	if total > 20000 {
		return fmt.Errorf("compact route %d bytes exceeds 20000: %s", total, details.String())
	}
	return nil
}
func TestCompactBudget(t *testing.T) {
	a := delivery{"router", strings.Repeat("x", 10000)}
	if checkCompact(a, a) != nil || checkCompact(a, a, delivery{"reference", "x"}) == nil {
		t.Fatal("delivery accounting")
	}
	root, state, dir := repoRoot(t), t.TempDir(), t.TempDir()
	script := func(name string) string { return filepath.Join(root, "hooks", name+".sh") }
	file := filepath.Join(dir, "value.go")
	for path, content := range map[string]string{file: "package value\n// Double returns twice n.\nfunc Double(n int) int { panic(\"not implemented\") }\n", filepath.Join(dir, "go.mod"): "module value\n\ngo 1.27\n"} {
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	const prompt = "Implement the documented Go function in value.go."
	var items []delivery
	add := func(name, body string) {
		t.Helper()
		items = append(items, delivery{name, body})
		t.Log(name, len(body))
	}
	for _, name := range []string{"go-code/SKILL.md", "go-code/references/NEW-CODE.md"} {
		add(name, readFile(t, filepath.Join(root, "skills", name)))
	}
	start := map[string]any{"hook_event_name": "SessionStart", "source": "startup", "session_id": "local", "cwd": dir}
	_, ladder := ladderEvent(t, state, start)
	if !strings.Contains(ladder, "## The Restraint Ladder") {
		t.Fatal(ladder)
	}
	add("ladder", strings.ReplaceAll(ladder, root, "/opt/golang-skills"))
	_, level := ladderEvent(t, state, map[string]any{"hook_event_name": "UserPromptSubmit", "session_id": "local", "cwd": dir, "prompt": prompt})
	add("level", level)
	_, note, _ := hookOutput(t, script("go-subagent-routing"), state, start)
	if note == "" {
		t.Fatal("missing startup")
	}
	add("startup", note)
	_, note = promptEvent(t, state, "local", dir, prompt)
	if !strings.Contains(note, "embedded rules") || strings.Contains(note, "go-testing") {
		t.Fatal(note)
	}
	add("prompt", note)
	gate := script("go-code-routing")
	call := func(event, tool string, input map[string]any) (int, string) {
		code, out, err := hookOutput(t, gate, state, routingPayload(event, "local", tool, input))
		return code, out + err
	}
	_, note = call("PostToolUse", "Read", map[string]any{"file_path": file})
	if note == "" {
		t.Fatal("missing reminder")
	}
	add("contract", note)
	_, note = call("PostToolUse", "Skill", map[string]any{"skill": "golang-skills:go-code"})
	if !strings.Contains(note, "embedded compact-go-v1") {
		t.Fatal(note)
	}
	add("load", note)
	if err := checkCompact(items...); err != nil {
		t.Error(err)
	}
	edit := func(path, content string) (int, string) {
		return call("PreToolUse", "Write", map[string]any{"file_path": path, "content": content})
	}
	if code, msg := edit(filepath.Join(dir, "value_test.go"), "package value\nimport \"testing\"\nfunc TestDouble(t *testing.T){}"); code != 0 {
		t.Fatal(msg)
	}
	if code, msg := edit(file, "return 2*n"); code != 0 {
		t.Fatal(msg)
	}
	handler := filepath.Join(dir, "handler.go")
	if err := os.WriteFile(handler, []byte("package value\nfunc serve(w http.ResponseWriter, r *http.Request) {}"), 0644); err != nil {
		t.Fatal(err)
	}
	call("PostToolUse", "Read", map[string]any{"file_path": handler})
	if code, msg := edit(file, "return 3*n"); code != 2 || !strings.Contains(msg, "go-http") || !strings.Contains(msg, "go-security") {
		t.Fatal("read did not expand route", msg)
	}
	for body, owner := range map[string]string{"func handle(w http.ResponseWriter,r *http.Request){}": "go-security", "go func(){}()": "go-concurrency", "var db *sql.DB": "go-database"} {
		for range 2 {
			code, msg := edit(file, body)
			if code != 2 || !strings.Contains(msg, owner) || !strings.Contains(msg, "go-style-core") || !strings.Contains(msg, "go-testing") {
				t.Fatal(body, msg)
			}
		}
	}
}
