package evals_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPromptLoadsEverySelectedSkillInPrimaryAction(t *testing.T) {
	t.Parallel()
	cwd := filepath.Join(repoRoot(t), "evals", "ab", "_implement")
	_, out := promptEvent(t, t.TempDir(), "primary", cwd, "Implement the Go package in ./fetch")
	var primary string
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "Before the first edit,") {
			primary = line
			break
		}
	}
	for _, owner := range []string{"go-code", "go-style-core", "go-http", "go-error-handling", "go-context", "go-resilience", "go-testing", "go-linting"} {
		if !strings.Contains(primary, "Skill tool, name `golang-skills:"+owner+"`") {
			t.Errorf("primary action = %q, want explicit Skill action for %s", primary, owner)
		}
	}
}

func TestVerificationRouting(t *testing.T) {
	t.Run("full", func(t *testing.T) { verifyRoute(t, false) })
	t.Run("compact", func(t *testing.T) { verifyRoute(t, true) })
}
func verifyRoute(t *testing.T, compact bool) {
	t.Parallel()
	// Пробіл у шляхах стану й пакета перевіряє екранування підказаної команди.
	root, state, dir := repoRoot(t), filepath.Join(t.TempDir(), "hook state"), filepath.Join(t.TempDir(), "my pkg")
	for _, d := range []string{state, dir} {
		if err := os.Mkdir(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	dir, err := filepath.EvalSymlinks(dir) // підказка називає канонічний шлях
	if err != nil {
		t.Fatal(err)
	}
	if state, err = filepath.EvalSymlinks(state); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "main.go")
	for name, data := range map[string]string{"go.mod": "module verifyroute\n\ngo 1.27\n", "main.go": "package verifyroute\n\nfunc Value() int { return 1 }\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	routing := filepath.Join(root, "hooks", "go-code-routing.sh")
	guard := filepath.Join(root, "hooks", "go-verification-routing.sh")
	load := func(skill string) {
		t.Helper()
		hookEvent(t, routing, state, routingPayload("PostToolUse", "vroute", "Skill", map[string]any{"skill": skill}))
	}
	check := func(command string) (int, string) {
		t.Helper()
		return hookEvent(t, guard, state, routingPayload("PreToolUse", "vroute", "Bash", map[string]any{"command": command}))
	}
	if compact {
		if err := os.WriteFile(file, []byte("package verifyroute\n// Value returns one.\nfunc Value() int { panic(\"not implemented\") }\n"), 0644); err != nil {
			t.Fatal(err)
		}
		_, note := promptEvent(t, state, "vroute", dir, "Implement the documented Go function in main.go.")
		if !strings.Contains(note, "embedded") {
			t.Fatal(note)
		}
	}
	load("go-code")
	if compact {
		if err := os.WriteFile(file, []byte("package verifyroute\n\nfunc Value() int { return 1 }\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if code, msg := check("go vet ./..."); code != 0 {
		t.Fatalf("no edit verification = (%d,%q), want no guard", code, msg)
	}
	code, _, msg := hookOutput(t, filepath.Join(root, "hooks", "go-vet-on-edit.sh"), state, routingPayload("PostToolUse", "vroute", "Write", map[string]any{"file_path": file}), "GOWORK=off", "GOLANG_SKILLS_EDIT_LINT=off")
	if code != 0 {
		t.Fatalf("prepare receipts = (%d,%q), want 0", code, msg)
	}
	if !compact {
		if code, msg := check("gofmt -l .; go vet ./..."); code != 2 || !strings.Contains(msg, "go-linting") {
			t.Fatalf("missing gate owner = (%d,%q), want load block", code, msg)
		}
		load("go-linting")
	}
	if code, msg := check("go test -race ./..."); code != 2 || !strings.Contains(msg, "go-check-receipt.sh") {
		t.Fatalf("unverified receipts = (%d,%q), want concrete verifier block", code, msg)
	}
	for _, command := range []string{"go -C /tmp vet .", "env -C /tmp go vet .", "timeout -k 10 60 go vet .", "go vet .; bash " + filepath.Join(root, "hooks", "go-check-receipt.sh") + " --gate /missing ."} {
		if code, msg := check(command); code != 2 {
			t.Errorf("verification bypass %q = (%d,%q), want blocked", command, code, msg)
		}
	}
	for _, command := range []string{"go version", "echo 'go vet ./...'", "cat main.go"} {
		if code, msg := check(command); code != 0 {
			t.Errorf("inventory command %q = (%d,%q), want allowed", command, code, msg)
		}
	}
	paths, err := filepath.Glob(filepath.Join(state, "checks", "run.*"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("receipt dirs = %v,%v, want one", paths, err)
	}
	recipe := "bash " + filepath.Join(root, "hooks", "go-check-receipt.sh") + " --gate '" + paths[0] + "' '" + dir + "'"
	if _, msg := check("go vet ."); !strings.Contains(msg, "\n"+recipe+"\n") || !strings.Contains(msg, "alone in its own Bash call") {
		t.Errorf("gate message = %q, want the exact standalone command %q", msg, recipe)
	}
	for _, command := range []string{
		"cat > ci.sh <<'EOF'\ngo vet ./...\nEOF",
		"git commit -m \"$(cat <<'EOF'\nfix: don't stop\n\ngo test ./...\nEOF\n)\"",
	} {
		if code, msg := check(command); code != 0 {
			t.Errorf("stored text %q = (%d,%q), want allowed", command, code, msg)
		}
	}
	for _, command := range []string{
		"bash <<'EOF'\ngo vet ./...\nEOF",
		"cat > ci.sh <<'EOF'\ngo vet ./...\nEOF\nbash ci.sh",
		`echo "result: $(go vet .)"`,
		"if ! go vet .; then echo bad; fi",
	} {
		if code, msg := check(command); code != 2 {
			t.Errorf("executed text %q = (%d,%q), want blocked", command, code, msg)
		}
	}
	for _, command := range []string{"false && " + recipe + "; go vet .", "true || " + recipe + "; go vet .", recipe + " & go vet .", recipe + "; go vet ."} {
		if code, msg := check(command); code != 2 {
			t.Errorf("mixed prerequisite %q = (%d,%q), want standalone attempt first", command, code, msg)
		}
	}
	for _, command := range []string{
		recipe + " | tail",
		recipe + " | tail -n 40",
		recipe + " 2>&1 | tail",
		recipe + " >/tmp/golang-skills-out",
		recipe + " > /tmp/golang-skills-out",
		recipe + ` >"/tmp/my log"`,
		recipe + ` >'/tmp/my log'`,
		recipe + ` >/tmp/my\ log`,
		recipe + " 2>&1|tail -n 40",
		recipe + " &>/tmp/log",
		recipe + " >>/tmp/log",
		recipe + " >/tmp/log|tail -n 40",
	} {
		if code, msg := check(command); code != 0 {
			t.Errorf("display suffix %q = (%d,%q), want the verifier allowed", command, code, msg)
		}
	}
	for _, command := range []string{
		recipe + " 2>&1 | tail; go vet .",
		"go vet . 2>&1 | tail",
		"go test -race ./... | tail",
		`go vet . >"/tmp/my log"`,
		`bash -c "go vet . >/tmp/log"`,
		`echo ' > '; go vet .`,
		recipe + ` >"/tmp/my log"; go vet .`,
		recipe + " >/tmp/log;go vet .",
		recipe + " >/tmp/log&&go vet .",
	} {
		if code, msg := check(command); code != 2 {
			t.Errorf("piped check %q = (%d,%q), want blocked until a standalone verifier", command, code, msg)
		}
	}
	// Саме підказаний рядок має виконуватися оболонкою.
	cmd := exec.CommandContext(t.Context(), "bash", "-c", recipe)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gate verifier = %v: %s", err, out)
	}
	var result struct {
		Checks []struct {
			Check  string `json:"check"`
			Credit bool   `json:"hook_credit"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("gate JSON = %s: %v", out, err)
	}
	credits := map[string]bool{}
	for _, row := range result.Checks {
		credits[row.Check] = row.Credit
	}
	if !credits["vet"] || !credits["fix"] || credits["gofmt"] || credits["bounds"] || credits["test"] || credits["lint"] {
		t.Errorf("credits = %v, want package vet/fix only", credits)
	}
	if attempted, err := filepath.Glob(filepath.Join(state, "verification", "*", "attempted")); err != nil || len(attempted) != 1 {
		t.Fatalf("attempts = %v, %v, want one: stored text must record none", attempted, err)
	}
	if code, msg := check("go vet . && go test -race ."); code != 0 {
		t.Fatalf("verified generation = (%d,%q), want direct checks allowed", code, msg)
	}
	stop := func(message string) string {
		t.Helper()
		payload := routingPayload("Stop", "vroute", "", nil)
		payload["last_assistant_message"] = message
		_, out, _ := hookOutput(t, guard, state, payload, "GOWORK=off")
		return out
	}
	if out := stop("checks: vet pass (hook) · lint pass (hook)"); !strings.Contains(out, `"decision": "block"`) || !strings.Contains(out, "lint") {
		t.Errorf("unsupported final credit = %q, want corrective block", out)
	}
	if out := stop("checks: vet pass (hook) · lint observed (hook, reuse unverified)"); strings.Contains(out, `"decision": "block"`) {
		t.Errorf("qualified final evidence = %q, want allowed", out)
	}
	if code, out := receiptCommand(t, "verify", filepath.Join(paths[0], "vet.json"), dir, "go", "vet", "."); code != 0 {
		t.Fatalf("individual vet = (%d,%q), want success", code, out)
	}
	if out := stop("checks: vet pass (hook) · fix pass (hook)"); strings.Contains(out, `"decision": "block"`) {
		t.Errorf("same-generation credits = %q, want retained", out)
	}
	// The bounds receipt covers one file, so the package gate never credits
	// it; its own verifier, with the hook's command, does.
	if out := stop("checks: vet pass (hook) · bounds pass (hook)"); !strings.Contains(out, `"decision": "block"`) || !strings.Contains(out, "bounds") {
		t.Errorf("bounds claimed before its verifier = %q, want corrective block", out)
	}
	bounds := filepath.Join(root, "skills", "go-security", "scripts", "check-bounds.sh")
	if code, out := receiptCommand(t, "verify", filepath.Join(paths[0], "bounds.json"), dir, "bash", bounds, file); code != 0 {
		t.Fatalf("individual bounds = (%d,%q), want success", code, out)
	}
	if out := stop("checks: vet pass (hook) · bounds pass (hook)"); strings.Contains(out, `"decision": "block"`) {
		t.Errorf("verified bounds credit = %q, want retained", out)
	}
	if err := os.WriteFile(file, []byte("package verifyroute\n\nfunc Value() int { return 2 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := stop("checks: vet pass (hook)"); !strings.Contains(out, `"decision": "block"`) {
		t.Errorf("untracked code mutation = %q, want stale credit rejected", out)
	}
	hookOutput(t, filepath.Join(root, "hooks", "go-vet-on-edit.sh"), state, routingPayload("PostToolUse", "vroute", "Edit", map[string]any{"file_path": file}), "GOWORK=off", "GOLANG_SKILLS_EDIT_LINT=off")
	if code, msg := check("go vet ."); code != 2 {
		t.Fatalf("later edit = (%d,%q), want verifier again", code, msg)
	}
	// An old run can never release the guard for the later edit.
	cmd = exec.CommandContext(t.Context(), "bash", filepath.Join(root, "hooks", "go-check-receipt.sh"), "--gate", paths[0], dir)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	_ = cmd.Run()
	if code, msg := check("go vet ."); code != 2 {
		t.Fatalf("old verifier = (%d,%q), want newer generation still blocked", code, msg)
	}
}

// TestMixedEditAndCheck проходить шлях із повідомлення: заблокована команда
// нічого не змінює, а повтор частинами у вказаному порядку дозволений.
func TestMixedEditAndCheck(t *testing.T) {
	t.Parallel()
	root, state, dir := repoRoot(t), t.TempDir(), t.TempDir()
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	const before = "package mixed\n\nfunc Value() int { return 1 }\n"
	const after = "package mixed\n\nfunc Value() int { return 2 } // go test ./...\n"
	file := filepath.Join(dir, "main.go")
	for name, data := range map[string]string{"go.mod": "module mixed\n\ngo 1.27\n", "main.go": before} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	guard := filepath.Join(root, "hooks", "go-verification-routing.sh")
	for _, skill := range []string{"go-code", "go-linting"} {
		hookEvent(t, filepath.Join(root, "hooks", "go-code-routing.sh"), state, routingPayload("PostToolUse", "mixed", "Skill", map[string]any{"skill": skill}))
	}
	if code, _, msg := hookOutput(t, filepath.Join(root, "hooks", "go-vet-on-edit.sh"), state, routingPayload("PostToolUse", "mixed", "Write", map[string]any{"file_path": file}), "GOWORK=off", "GOLANG_SKILLS_EDIT_LINT=off"); code != 0 {
		t.Fatalf("edit hook = (%d,%q), want 0", code, msg)
	}
	// bash запускає команду лише тоді, коли хук її дозволив, як це робить хост.
	bash := func(command string) (blocked bool, msg string) {
		t.Helper()
		code, msg := hookEvent(t, guard, state, routingPayload("PreToolUse", "mixed", "Bash", map[string]any{"command": command}))
		if code == 2 {
			return true, msg
		}
		cmd := exec.CommandContext(t.Context(), "bash", "-c", command)
		cmd.Dir, cmd.Env = dir, append(os.Environ(), "GOWORK=off")
		out, _ := cmd.CombinedOutput() // застаріла квитанція завершує перевірку з кодом 1
		return false, string(out)
	}
	write := "cat > '" + file + "' <<'EOF'\n" + after + "EOF"
	blocked, msg := bash(write + "\ngo vet .")
	if !blocked {
		t.Fatal("a call that writes a Go file and runs a check was allowed before the verifier")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != before {
		t.Errorf("main.go after the blocked call = %q, %v, want it unchanged", got, err)
	}
	at := 0
	for _, step := range []string{"Nothing in the blocked command ran", "1. the file change", "2. the verifier", "3. the checks"} {
		i := strings.Index(msg[at:], step)
		if i < 0 {
			t.Fatalf("gate message = %q, want %q after byte %d", msg, step, at)
		}
		at += i
	}
	_, recipe, _ := strings.Cut(msg, "\n")
	recipe, _, _ = strings.Cut(recipe, "\n")
	if blocked, msg := bash(write); blocked {
		t.Fatalf("the file change alone was blocked for the go test in its text: %q", msg)
	}
	blocked, out := bash(recipe)
	if blocked || strings.Contains(out, `"hook_credit":true`) || strings.Contains(out, `"hook_credit": true`) {
		t.Errorf("verifier after the change = blocked %t, %s, want no credit for a stale receipt", blocked, out)
	}
	if blocked, msg := bash("go vet . && gofmt -l ."); blocked {
		t.Errorf("checks after the verifier attempt were blocked: %q", msg)
	}
	payload := routingPayload("Stop", "mixed", "", nil)
	payload["last_assistant_message"] = "checks: vet pass (hook)"
	if _, out, _ := hookOutput(t, guard, state, payload, "GOWORK=off"); !strings.Contains(out, `"decision": "block"`) {
		t.Errorf("claim from the stale receipt = %q, want it rejected", out)
	}
}

// TestVerificationStatePerAgent: a Go edit by one agent asks that agent for
// the verifier attempt, not the main thread or a sibling, which share its
// session_id.
func TestVerificationStatePerAgent(t *testing.T) {
	t.Parallel()
	root, state, dir := repoRoot(t), t.TempDir(), t.TempDir()
	file := filepath.Join(dir, "main.go")
	for name, data := range map[string]string{"go.mod": "module peragent\n\ngo 1.27\n", "main.go": "package peragent\n\nfunc Value() int { return 1 }\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	guard := filepath.Join(root, "hooks", "go-verification-routing.sh")
	as := func(p map[string]any, agent string) map[string]any {
		if agent != "" {
			p["agent_id"], p["agent_type"] = agent, "general-purpose"
		}
		return p
	}
	for _, agent := range []string{"", "a1", "a2"} {
		for _, skill := range []string{"go-code", "go-linting"} {
			hookEvent(t, filepath.Join(root, "hooks", "go-code-routing.sh"), state, as(routingPayload("PostToolUse", "peragent", "Skill", map[string]any{"skill": skill}), agent))
		}
	}
	if code, _, msg := hookOutput(t, filepath.Join(root, "hooks", "go-vet-on-edit.sh"), state, as(routingPayload("PostToolUse", "peragent", "Write", map[string]any{"file_path": file}), "a1"), "GOWORK=off", "GOLANG_SKILLS_EDIT_LINT=off"); code != 0 {
		t.Fatalf("subagent edit hook = (%d,%q), want 0", code, msg)
	}
	check := func(agent string) int {
		t.Helper()
		code, _ := hookEvent(t, guard, state, as(routingPayload("PreToolUse", "peragent", "Bash", map[string]any{"command": "go vet ./..."}), agent))
		return code
	}
	if code := check("a1"); code != 2 {
		t.Errorf("check by the editing subagent = %d, want 2 until its verifier attempt", code)
	}
	for _, agent := range []string{"", "a2"} {
		if code := check(agent); code != 0 {
			t.Errorf("check by %q after a1's edit = %d, want 0: the edit is not theirs", agent, code)
		}
	}
}

func TestSpeedClaimGate(t *testing.T) {
	t.Parallel()
	root, state, dir := repoRoot(t), t.TempDir(), t.TempDir()
	file, bench := filepath.Join(dir, "main.go"), filepath.Join(dir, "main_bench_test.go")
	for name, data := range map[string]string{
		"go.mod":             "module speedgate\n\ngo 1.27\n",
		"main.go":            "package speedgate\n\nfunc Value() int { return 1 }\n",
		"main_bench_test.go": "package speedgate\n\nimport \"testing\"\n\nfunc BenchmarkValue(b *testing.B) {\n\tfor b.Loop() {\n\t\tValue()\n\t}\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	guard := filepath.Join(root, "hooks", "go-verification-routing.sh")
	stop := func(message string, env ...string) string {
		t.Helper()
		payload := routingPayload("Stop", "speed", "", nil)
		payload["last_assistant_message"] = message
		_, out, _ := hookOutput(t, guard, state, payload, append(env, "GOWORK=off")...)
		return out
	}
	hookEvent(t, filepath.Join(root, "hooks", "go-code-routing.sh"), state, routingPayload("PostToolUse", "speed", "Skill", map[string]any{"skill": "go-code"}))
	if out := stop("strings.Builder is faster than += in a loop."); out != "" {
		t.Errorf("answer before any Go edit = %q, want allowed", out)
	}
	edit := func(path string) {
		t.Helper()
		if code, _, msg := hookOutput(t, filepath.Join(root, "hooks", "go-vet-on-edit.sh"), state, routingPayload("PostToolUse", "speed", "Write", map[string]any{"file_path": path}), "GOWORK=off", "GOLANG_SKILLS_EDIT_LINT=off"); code != 0 {
			t.Fatalf("edit hook on %s = (%d,%q), want 0", path, code, msg)
		}
	}
	edit(bench)
	if out := stop("SHA hardware support would hash several times faster."); out != "" {
		t.Errorf("advice after a benchmark-only edit = %q, want allowed", out)
	}
	edit(file)
	for _, claim := range []string{
		"Run is now about 3x faster.",
		"BenchmarkRun: sec/op −42%, allocs/op −99%",
		"latency drops by -30% on the hot path",
		"The arena gives a 2.1x speedup.",
		"No allocation remains, and Run is 3x faster.",
		// A negation earlier in the line is about something else.
		"This doesn't change the API and makes Parse 3x faster.",
		"It no longer allocates and runs 40% faster.",
	} {
		if out := stop(claim); !strings.Contains(out, `"decision": "block"`) || !strings.Contains(out, "--verdict") {
			t.Errorf("unmeasured claim %q = %q, want speed block", claim, out)
		}
	}
	for _, report := range []string{
		"speedup: skipped (no verdict)",
		"Not measured: the change should be faster, but the comparison was skipped.",
		"hex.EncodeToString would give the same names but no measurable speedup.",
		"checks: gofmt pass · vet pass",
		"This change does not make Parse faster; it only removes one copy.",
		"The pool isn't measurably faster here.",
	} {
		if out := stop(report); out != "" {
			t.Errorf("report %q = %q, want allowed", report, out)
		}
	}
	if out := stop("Run is now 3x faster.", "GOLANG_SKILLS_SPEED_GATE=off"); out != "" {
		t.Errorf("gate off = %q, want allowed", out)
	}
	// bench-compare.sh rejects --verdict=DIR as an unknown option, so it runs no verdict.
	equals := "bash " + filepath.Join(root, "skills", "go-performance", "scripts", "bench-compare.sh") + " --verdict=/tmp/perf-snap ./pkg"
	hookEvent(t, guard, state, routingPayload("PreToolUse", "speed", "Bash", map[string]any{"command": equals}))
	if out := stop("Run is now 3x faster."); !strings.Contains(out, `"decision": "block"`) {
		t.Errorf("claim after --verdict=DIR = %q, want speed block", out)
	}
	verdict := "bash " + filepath.Join(root, "skills", "go-performance", "scripts", "bench-compare.sh") + " --verdict /tmp/perf-snap ./pkg 2>&1 | tail -5"
	if code, msg := hookEvent(t, guard, state, routingPayload("PreToolUse", "speed", "Bash", map[string]any{"command": verdict})); code != 0 {
		t.Fatalf("verdict command = (%d,%q), want allowed", code, msg)
	}
	if out := stop("BenchmarkRun: sec/op −42% (keep)"); out != "" {
		t.Errorf("claim after a verdict = %q, want allowed", out)
	}
}
