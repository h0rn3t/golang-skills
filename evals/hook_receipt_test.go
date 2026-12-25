package evals_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestHookReceipts(t *testing.T) {
	t.Parallel()
	script := filepath.Join(repoRoot(t), "hooks", "go-vet-on-edit.sh")
	module := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		for name, content := range map[string]string{
			"go.mod":  "module receipt\n\ngo 1.27\n",
			"main.go": "package receipt\n\nfunc Value() int { return 1 }\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return filepath.Join(dir, "main.go")
	}
	type receipt struct {
		Check       string            `json:"check"`
		Status      string            `json:"status"`
		ExitCode    *int              `json:"exit_code"`
		Command     []string          `json:"command"`
		Scope       map[string]string `json:"scope"`
		Config      string            `json:"config"`
		ToolVersion string            `json:"tool_version"`
		Started     string            `json:"started"`
		Ended       string            `json:"ended"`
		Before      string            `json:"inputs_before"`
		After       string            `json:"inputs_after"`
		Reusable    bool              `json:"reusable"`
		Reason      string            `json:"reason"`
		Diagnostic  string            `json:"diagnostic"`
	}
	read := func(t *testing.T, state string) map[string]receipt {
		t.Helper()
		out := map[string]receipt{}
		err := filepath.WalkDir(state, func(path string, ent os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ent.IsDir() || !strings.HasSuffix(path, ".json") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var r receipt
			if err := json.Unmarshal(raw, &r); err != nil {
				return err
			}
			out[r.Check] = r
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	t.Run("explicit results include skipped checks and actual scope", func(t *testing.T) {
		t.Parallel()
		path, state := module(t), t.TempDir()
		code, out, msg := hookOutput(t, script, state, routingPayload("PostToolUse", "receipts", "Write", map[string]any{"file_path": path}), "GOLANG_SKILLS_EDIT_LINT=off", "GOWORK=off")
		if code != 0 || msg != "" || !strings.Contains(out, "additionalContext") {
			t.Fatalf("clean hook = (%d, %q, %q), want exit 0 with context", code, out, msg)
		}
		r := read(t, state)
		if len(r) != 6 {
			t.Fatalf("receipts = %v, want six explicit checks", r)
		}
		for _, check := range []string{"gofmt", "bounds", "vet", "fix"} {
			v := r[check]
			if v.Status != "pass" || v.ExitCode == nil || *v.ExitCode != 0 || !v.Reusable || v.Before == "" || v.Before != v.After || len(v.Command) == 0 || v.ToolVersion == "" || v.Started == "" || v.Ended == "" {
				t.Errorf("%s receipt = %+v, want complete reusable pass", check, v)
			}
		}
		if r["gofmt"].Scope["kind"] != "file" || r["bounds"].Scope["kind"] != "file" || r["vet"].Scope["kind"] != "package" {
			t.Errorf("receipt scopes = %v, want file gofmt and bounds, package vet", r)
		}
		for _, check := range []string{"test", "lint"} {
			if r[check].Status != "skipped" || r[check].ExitCode != nil || r[check].Reusable {
				t.Errorf("%s receipt = %+v, want skipped without exit or reuse", check, r[check])
			}
		}
		paths, err := filepath.Glob(filepath.Join(state, "checks", "run.*", "vet.json"))
		if err != nil || len(paths) != 1 {
			t.Fatalf("vet receipt paths = %v, %v; want one", paths, err)
		}
		if code, out := receiptCommand(t, "verify", paths[0]); code != 0 {
			t.Fatalf("verify hook result from shell = (%d, %q), want current pass", code, out)
		}
	})
	// check-bounds.sh runs on the edited file like gofmt: its finding blocks
	// the edit with the rule named, and the switch records a skip with its
	// reason rather than a silent pass.
	t.Run("bounds finding, switch, and test file", func(t *testing.T) {
		t.Parallel()
		path, state := module(t), t.TempDir()
		src := "package receipt\n\nimport (\n\t\"io\"\n\t\"net/http\"\n)\n\nfunc Fetch(resp *http.Response) ([]byte, error) {\n\treturn io.ReadAll(resp.Body)\n}\n"
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		payload := routingPayload("PostToolUse", "bounds", "Write", map[string]any{"file_path": path})
		code, _, msg := hookOutput(t, script, state, payload, "GOLANG_SKILLS_EDIT_LINT=off", "GOLANG_SKILLS_EDIT_TESTS=off", "GOWORK=off")
		if code != 2 || !strings.Contains(msg, "check-bounds") || !strings.Contains(msg, path+":9") || !strings.Contains(msg, "[readall-response-body]") {
			t.Fatalf("bounds finding: exit %d, stderr %q; want 2 naming check-bounds, %s:9, and the rule", code, msg, path)
		}
		if v := read(t, state)["bounds"]; v.Status != "fail" || v.ExitCode == nil || *v.ExitCode != 1 || !strings.HasSuffix(v.Config, "check-bounds.sh") {
			t.Errorf("bounds receipt = %+v, want fail with exit 1 and the script as config", v)
		}

		off := t.TempDir()
		hookOutput(t, script, off, payload, "GOLANG_SKILLS_EDIT_BOUNDS=off", "GOLANG_SKILLS_EDIT_LINT=off", "GOLANG_SKILLS_EDIT_TESTS=off", "GOWORK=off")
		if v := read(t, off)["bounds"]; v.Status != "skipped" || v.Reason != "disabled by GOLANG_SKILLS_EDIT_BOUNDS" {
			t.Errorf("bounds off: receipt = %+v, want skipped with the switch as reason", v)
		}

		testFile := filepath.Join(filepath.Dir(path), "fetch_test.go")
		if err := os.WriteFile(testFile, []byte("package receipt\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		tests := t.TempDir()
		hookOutput(t, script, tests, routingPayload("PostToolUse", "bounds-test", "Write", map[string]any{"file_path": testFile}), "GOLANG_SKILLS_EDIT_LINT=off", "GOLANG_SKILLS_EDIT_TESTS=off", "GOWORK=off")
		if v := read(t, tests)["bounds"]; v.Status != "skipped" || v.Reason != "test file" {
			t.Errorf("bounds on a test file: receipt = %+v, want skipped as a test file", v)
		}
	})
	t.Run("exit zero with no test run is not a test pass", func(t *testing.T) {
		t.Parallel()
		for name, tests := range map[string]string{
			"no m.Run": "func TestMain(m *testing.M) {}\n\nfunc TestFails(t *testing.T) { t.Fatal(\"never runs\") }\n",
			"all skip": "func TestShort(t *testing.T) {\n\tif testing.Short() {\n\t\tt.Skip(\"short\")\n\t}\n}\n",
			"one runs": "func TestOK(t *testing.T) {}\n",
		} {
			path, state := module(t), t.TempDir()
			if err := os.WriteFile(filepath.Join(filepath.Dir(path), "main_test.go"), []byte("package receipt\n\nimport \"testing\"\n\n"+tests), 0o600); err != nil {
				t.Fatal(err)
			}
			hookOutput(t, script, state, routingPayload("PostToolUse", "notest", "Write", map[string]any{"file_path": path}), "GOLANG_SKILLS_EDIT_LINT=off", "GOWORK=off")
			v, want := read(t, state)["test"], "skipped"
			if name == "one runs" {
				want = "pass"
			}
			if v.Status != want || v.ExitCode == nil || *v.ExitCode != 0 {
				t.Errorf("%s: test receipt = %+v, want %s with exit 0", name, v, want)
			}
		}
	})
	// The baseline lints in place of a config that loads plugin code, and the
	// receipt keeps the repository's config, so the run earns no hook credit
	// for rules the project does not use.
	t.Run("a config with custom linters is replaced by the baseline", func(t *testing.T) {
		t.Parallel()
		path, state := module(t), t.TempDir()
		config := filepath.Join(filepath.Dir(path), ".golangci.yml")
		body := "version: \"2\"\nlinters:\n  settings:\n    custom:\n      mine:\n        type: goplugin\n        path: ./evil.so\n"
		if err := os.WriteFile(config, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		hookOutput(t, script, state, routingPayload("PostToolUse", "custom", "Write", map[string]any{"file_path": path}), "GOLANG_SKILLS_EDIT_TESTS=off", "GOWORK=off")
		v := read(t, state)["lint"]
		bundled := filepath.Join("skills", "go-linting", "assets", "golangci.yml")
		if len(v.Command) < 2 || !strings.HasSuffix(v.Command[len(v.Command)-1], bundled) {
			t.Errorf("lint command = %q, want the bundled config", v.Command)
		}
		if !strings.HasSuffix(v.Config, ".golangci.yml") || !strings.Contains(v.Reason, "custom linters") {
			t.Errorf("lint receipt config = %q, reason = %q; want the repository config and the reason", v.Config, v.Reason)
		}
		records, err := filepath.Glob(filepath.Join(state, "checks", "run.*"))
		if err != nil || len(records) != 1 {
			t.Fatalf("receipt directories = %q, %v; want one", records, err)
		}
		if code, out := receiptCommand(t, "verify-gate", records[0], filepath.Dir(path)); strings.Contains(out, `"check": "lint", "status": "pass", "valid": true, "hook_credit": true`) {
			t.Errorf("verify-gate = (%d, %s), want no lint credit", code, out)
		}
	})
	t.Run("formatting findings are failure despite exit zero", func(t *testing.T) {
		t.Parallel()
		path, state := module(t), t.TempDir()
		if err := os.WriteFile(path, []byte("package receipt\nfunc Value() int{return 1}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		hookOutput(t, script, state, routingPayload("PostToolUse", "format", "Write", map[string]any{"file_path": path}), "GOLANG_SKILLS_EDIT_LINT=off", "GOWORK=off")
		v := read(t, state)["gofmt"]
		if v.Status != "fail" || v.ExitCode == nil || *v.ExitCode != 0 || v.Reusable {
			t.Fatalf("gofmt receipt = %+v, want fail with actual exit 0", v)
		}
	})
	for _, tc := range []struct{ name, status, output, want string }{
		{"new finding", "1", "/tmp/example.go:2:1: unchecked (errcheck)", "fail"},
		{"config failure", "3", "invalid configuration", "unavailable"},
		{"empty failure", "1", "", "unavailable"},
		{"timeout", "124", "", "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path, state, bin := module(t), t.TempDir(), t.TempDir()
			stub := "#!/usr/bin/env bash\ncase $1 in version) echo test-lint-1; exit 0;; config) exit 1;; esac\nprintf '%s' \"$LINT_OUTPUT\"\nexit \"$LINT_STATUS\"\n"
			if err := os.WriteFile(filepath.Join(bin, "golangci-lint"), []byte(stub), 0o755); err != nil {
				t.Fatal(err)
			}
			hookOutput(t, script, state, routingPayload("PostToolUse", tc.name, "Write", map[string]any{"file_path": path}), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "GOWORK=off", "LINT_STATUS="+tc.status, "LINT_OUTPUT="+tc.output)
			v := read(t, state)["lint"]
			if v.Status != tc.want || v.ExitCode == nil || v.Reusable || v.Config == "" || !strings.Contains(v.Diagnostic, tc.output) {
				t.Errorf("lint %s receipt = %+v, want %s with exit/config/diagnostic", tc.name, v, tc.want)
			}
			// The runner caps the check itself: timeout(1) is not on stock macOS.
			if len(v.Command) == 0 || v.Command[0] != "golangci-lint" {
				t.Errorf("lint %s command = %q, want golangci-lint first", tc.name, v.Command)
			}
		})
	}
	t.Run("outside a module records skipped package checks", func(t *testing.T) {
		t.Parallel()
		path, state := module(t), t.TempDir()
		if err := os.Remove(filepath.Join(filepath.Dir(path), "go.mod")); err != nil {
			t.Fatal(err)
		}
		hookOutput(t, script, state, routingPayload("PostToolUse", "no-module", "Write", map[string]any{"file_path": path}), "GOWORK=off")
		receipts := read(t, state)
		for check, v := range receipts {
			if check != "gofmt" && check != "bounds" && (v.Status != "skipped" || v.ExitCode != nil || v.Reusable || len(v.Command) == 0) {
				t.Errorf("outside module %s = %+v, want skipped with planned command", check, v)
			}
		}
		// The file checks read syntax only and need no module.
		if v := receipts["bounds"]; v.Status != "pass" || !v.Reusable {
			t.Errorf("outside module bounds = %+v, want a reusable pass", v)
		}
	})
	t.Run("typecheck failure explains skipped dependent checks", func(t *testing.T) {
		t.Parallel()
		path, state := module(t), t.TempDir()
		if err := os.WriteFile(path, []byte("package receipt\n\nvar value = undefined\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		hookOutput(t, script, state, routingPayload("PostToolUse", "typecheck", "Write", map[string]any{"file_path": path}), "GOWORK=off")
		v := read(t, state)
		if v["vet"].Status != "fail" {
			t.Errorf("vet = %+v, want fail", v["vet"])
		}
		for _, check := range []string{"fix", "test", "lint"} {
			if v[check].Status != "skipped" || v[check].Reusable {
				t.Errorf("%s = %+v, want skipped", check, v[check])
			}
		}
	})
}

func TestPromptStubHints(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, source string
		want, absent []string
	}{
		{"aliased signatures", "package stub\nimport (ctx \"context\"; lock \"sync\"; log \"log/slog\")\ntype Pool struct { mu lock.Mutex; logger *log.Logger }\n// Run returns when c is cancelled.\nfunc Run(c ctx.Context) error { panic(\"not implemented\") }\n", []string{"go-context", "go-concurrency", "go-logging"}, nil},
		{"ctx parameter alone", "package stub\nimport \"context\"\n// Run stores the record.\nfunc Run(c context.Context) error { panic(\"not implemented\") }\n", nil, []string{"go-context"}},
		{"context result", "package stub\nimport \"context\"\nfunc WithTenant(c context.Context, tenant string) context.Context { panic(\"not implemented\") }\n", []string{"go-context"}, nil},
		{"errors alias", "package stub\nimport e \"errors\"\nvar ErrInvalid = e.New(\"invalid\")\nfunc Run() error { panic(\"not implemented\") }\n", []string{"go-error-handling"}, nil},
		{"error result", "package stub\n// Run stores the record.\nfunc Run() error { panic(\"not implemented\") }\n", []string{"go-error-handling"}, nil},
		{"blank and unused imports", "package stub\nimport (_ \"sync\"; _ \"context\"; \"errors\"; \"log/slog\")\nfunc Run() { panic(\"not implemented\") }\n", nil, []string{"go-context", "go-concurrency", "go-error-handling", "go-logging"}},
		{"dot signature", "package stub\nimport . \"context\"\n// Run gives up at the deadline of c.\nfunc Run(c Context) { panic(\"not implemented\") }\n", []string{"go-context"}, nil},
		{"comments and strings are not imports", "package stub\n// import \"sync\"\n// context.WithCancel and errors.New are examples, not this contract.\nvar text = `import \"log/slog\"; sync.Mutex; go func`\nfunc Run() { panic(\"not implemented\") }\n", nil, []string{"go-context", "go-concurrency", "go-error-handling", "go-logging"}},
		{"foreign aliases are not standard owners", "package stub\nimport (sync \"example.com/locks\"; context \"example.com/ctx\")\nfunc Run(c context.Context, m sync.Mutex) { panic(\"not implemented\") }\n", nil, []string{"go-context", "go-concurrency"}},
		{"existing HTTP signature", "package stub\nimport \"net/http\"\nfunc Run(r *http.Request) { panic(\"not implemented\") }\n", []string{"go-http"}, []string{"go-error-handling"}},
		{"existing security and resilience imports", "package stub\nimport (\"html/template\"; \"crypto/rand\"; \"golang.org/x/time/rate\")\nfunc Run(t *template.Template, limiter *rate.Limiter) { rand.Read(nil); panic(\"not implemented\") }\n", []string{"go-security", "go-resilience"}, nil},
		{"raw stub contract", "// Package stub runs jobs on bounded workers.\npackage stub\nfunc Run() { panic(`not implemented`) }\n", []string{"go-concurrency"}, nil},
		{"raw sample is not a stub", "// Sample of bounded workers.\npackage stub\nvar sample = `panic(\"not implemented\")`\nfunc Run() {}\n", nil, []string{"go-concurrency"}},
		{"format wrap example is not code", "package stub\nvar sample = `fmt.Errorf(\"%w\", err)`\nfunc Run() {}\n", nil, []string{"go-error-handling"}},
		{"retry contract", "package stub\n// Run retries unavailable requests, honoring Retry-After.\nfunc Run() { panic(\"not implemented\") }\n", []string{"go-resilience"}, nil},
		{"backoff contract", "package stub\n// Run retries failures with bounded exponential backoff.\nfunc Run() { panic(\"not implemented\") }\n", []string{"go-resilience"}, nil},
		{"unrelated retry prose", "package stub\n// Retry-After and backoff are names in an example, not this contract.\nfunc Run() { panic(\"not implemented\") }\n", nil, []string{"go-resilience"}},
		{"retry prose without a stub", "package stub\n// Run used to retry unavailable requests honoring Retry-After.\nfunc Run() {}\n", nil, []string{"go-resilience"}},
		{"cache contract", "package stub\n// Cache keeps each answer for ttl. A failed fetch is not kept.\nfunc Run() { panic(\"not implemented\") }\n", []string{"go-performance"}, nil},
		{"cached answers expire", "package stub\n// Cached answers expire after ttl.\nfunc Run() { panic(\"not implemented\") }\n", []string{"go-performance"}, nil},
		{"caching with a ttl", "package stub\n// Run uses a TTL for caching.\nfunc Run() { panic(\"not implemented\") }\n", []string{"go-performance"}, nil},
		{"cache without ttl", "package stub\n// Cache keeps the last response.\nfunc Run() { panic(\"not implemented\") }\n", nil, []string{"go-performance"}},
		{"cache-control is not a cache", "package stub\n// Honor Cache-Control and the TTL header.\nfunc Run() { panic(\"not implemented\") }\n", nil, []string{"go-performance"}},
		{"cache prose without a stub", "package stub\n// Cache keeps each answer for ttl.\nfunc Run() {}\n", nil, []string{"go-performance"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cwd := t.TempDir()
			if err := os.WriteFile(filepath.Join(cwd, "stub.go"), []byte(tc.source), 0o644); err != nil {
				t.Fatal(err)
			}
			code, out := promptEvent(t, t.TempDir(), "stub", cwd, "Implement the Go package in ./stub.go")
			if code != 0 {
				t.Fatalf("prompt hook exit = %d, want 0", code)
			}
			for _, owner := range tc.want {
				if !strings.Contains(out, "`golang-skills:"+owner+"`") {
					t.Errorf("prompt = %q, want %s", out, owner)
				}
			}
			for _, owner := range tc.absent {
				if strings.Contains(out, "`golang-skills:"+owner+"`") {
					t.Errorf("prompt = %q, unexpected %s", out, owner)
				}
			}
		})
	}
	t.Run("pool contract signals concurrency before bodies exist", func(t *testing.T) {
		t.Parallel()
		cwd := filepath.Join(repoRoot(t), "evals", "ab", "_implement")
		_, out := promptEvent(t, t.TempDir(), "pool-stub", cwd, "Implement the Go package in ./pool")
		for _, owner := range []string{"go-context", "go-concurrency"} {
			if !strings.Contains(out, "`golang-skills:"+owner+"`") {
				t.Errorf("pool prompt = %q, want %s", out, owner)
			}
		}
	})
	t.Run("shared state contracts name go-concurrency before any edit", func(t *testing.T) {
		t.Parallel()
		cwd := filepath.Join(repoRoot(t), "evals", "ab", "_implement")
		resend, err := os.ReadFile(filepath.Join(cwd, "_golden", "resend", "prompt.txt"))
		if err != nil {
			t.Fatal(err)
		}
		const owner = "Skill tool, name `golang-skills:go-concurrency`"
		for _, prompt := range []string{
			"Implement the Go package in ./account", "Implement the Go package in ./profile", "Implement the Go package in ./startup",
			strings.ReplaceAll(string(resend), "%s", "resend"),
			"У пакеті Go ./roster додай метод, що витримує одночасні запити на резервування",
		} {
			if _, out := promptEvent(t, t.TempDir(), "shared", cwd, prompt); !strings.Contains(out, owner) {
				t.Errorf("note for %q = %q, want go-concurrency", prompt, out)
			}
		}
		local := t.TempDir()
		source := "package names\n\n// Normalize trims and lowers each name in order. A cache of its results is one example of a caller.\nfunc Normalize(names []string) []string { panic(\"not implemented\") }\n"
		if err := os.WriteFile(filepath.Join(local, "names.go"), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
		for dir, prompt := range map[string]string{
			local: "Implement the Go package in ./names.go",
			cwd:   "Implement the Go package in ./feed",
		} {
			if _, out := promptEvent(t, t.TempDir(), "local", dir, prompt); strings.Contains(out, "go-concurrency") {
				t.Errorf("note for a sequential task %q = %q, want no go-concurrency", prompt, out)
			}
		}
	})
	t.Run("profile cache contract names go-performance", func(t *testing.T) {
		t.Parallel()
		cwd := filepath.Join(repoRoot(t), "evals", "ab", "_implement")
		_, out := promptEvent(t, t.TempDir(), "profile-stub", cwd, "Implement the Go package in ./profile")
		if !strings.Contains(out, "`golang-skills:go-performance`") {
			t.Errorf("profile note = %q, want go-performance", out)
		}
	})
	t.Run("fetch retains resilience from the Retry-After contract", func(t *testing.T) {
		t.Parallel()
		cwd := filepath.Join(repoRoot(t), "evals", "ab", "_implement")
		_, out := promptEvent(t, t.TempDir(), "fetch-stub", cwd, "Implement the Go package in ./fetch")
		for _, owner := range []string{"go-context", "go-http", "go-error-handling", "go-resilience"} {
			if !strings.Contains(out, "`golang-skills:"+owner+"`") {
				t.Errorf("fetch note = %q, want %s", out, owner)
			}
		}
	})
	// New prompt heuristics must not become unconditional edit requirements.
	t.Run("context signature alone does not widen edit gate", func(t *testing.T) {
		t.Parallel()
		script, state := filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh"), t.TempDir()
		for _, skill := range []string{"go-code", "go-style-core"} {
			hookEvent(t, script, state, routingPayload("PostToolUse", "gate", "Skill", map[string]any{"skill": skill}))
		}
		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "gate", "Edit", map[string]any{"file_path": "/repo/stub.go", "new_string": "func Run(ctx context.Context) error { return nil }"}))
		if code != 0 || msg != "" {
			t.Fatalf("signature edit = (%d, %q), want unchanged permissive gate", code, msg)
		}
	})
	// Підказка кешу лишається в prompt: edit-гейт не вимагає go-performance.
	t.Run("cache comment does not widen edit gate", func(t *testing.T) {
		t.Parallel()
		script, state := filepath.Join(repoRoot(t), "hooks", "go-code-routing.sh"), t.TempDir()
		for _, skill := range []string{"go-code", "go-style-core"} {
			hookEvent(t, script, state, routingPayload("PostToolUse", "gate", "Skill", map[string]any{"skill": skill}))
		}
		code, msg := hookEvent(t, script, state, routingPayload("PreToolUse", "gate", "Edit", map[string]any{"file_path": "/repo/stub.go", "new_string": "package stub\n// Cache keeps each answer for ttl.\nfunc Get() { panic(\"not implemented\") }\n"}))
		if code != 0 || msg != "" {
			t.Fatalf("cache edit = (%d, %q), want unchanged permissive gate", code, msg)
		}
	})
}

// receiptCommand runs the public receipt verifier, with the same build profile
// as the hook tests. A stale record must be rejected even after an edit via Bash.
func receiptCommand(t *testing.T, args ...string) (int, string) {
	t.Helper()
	return receiptCommandEnv(t, nil, args...)
}

func receiptCommandEnv(t *testing.T, env []string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", append([]string{filepath.Join(repoRoot(t), "hooks", "go-hook-helper.sh"), "receipt"}, args...)...)
	cmd.Env = append(append(os.Environ(), "GOWORK=off"), env...)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return 0, string(out)
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode(), string(out)
	}
	t.Fatalf("receipt command %v: %v", args, err)
	return 0, ""
}

func TestReceiptShellCredit(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "module with ' quote")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "main.go")
	for name, contents := range map[string]string{"go.mod": "module credit\n\ngo 1.27\n", "main.go": "package credit\n\nfunc Value() int { return 1 }\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	records := t.TempDir()
	if code, out := receiptCommand(t, "run", records, "vet", file, "", "all", "run", "", "go", "vet", "."); code != 0 {
		t.Fatalf("vet run = (%d, %q), want success", code, out)
	}
	record := filepath.Join(records, "vet.json")
	verify := func(t *testing.T, cwd string, command ...string) (int, string) {
		t.Helper()
		args := append([]string{filepath.Join(repoRoot(t), "hooks", "go-check-receipt.sh"), record, cwd}, command...)
		cmd := exec.CommandContext(t.Context(), "bash", args...)
		cmd.Env = append(os.Environ(), "GOWORK=off")
		out, err := cmd.CombinedOutput()
		if err == nil {
			return 0, string(out)
		}
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return exit.ExitCode(), string(out)
		}
		t.Fatalf("shell verifier: %v", err)
		return 0, ""
	}
	t.Run("matching package and command grants hook credit", func(t *testing.T) {
		code, out := verify(t, dir, "go", "vet", ".")
		var result struct {
			Valid  bool `json:"valid"`
			Credit bool `json:"hook_credit"`
		}
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatalf("verifier JSON = %q, error %v", out, err)
		}
		if code != 0 || !result.Valid || !result.Credit {
			t.Errorf("verifier = (%d, %s), want verified hook credit", code, out)
		}
	})
	t.Run("wider command cannot borrow package receipt", func(t *testing.T) {
		if code, out := verify(t, dir, "go", "vet", "./..."); code == 0 {
			t.Errorf("wide vet = (%d, %q), want rejected", code, out)
		}
	})
	t.Run("same dot command in a different directory is rejected", func(t *testing.T) {
		if code, out := verify(t, filepath.Dir(dir), "go", "vet", "."); code == 0 {
			t.Errorf("different cwd = (%d, %q), want rejected", code, out)
		}
	})
	t.Run("state-only legacy verifier does not grant hook credit", func(t *testing.T) {
		code, out := receiptCommand(t, "verify", record)
		var result map[string]any
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatal(err)
		}
		if code != 0 || result["valid"] != true || result["hook_credit"] != false {
			t.Errorf("state-only verify = (%d, %q), want valid without hook credit", code, out)
		}
	})
	t.Run("host-only hook and shell metadata does not invalidate inputs", func(t *testing.T) {
		code, out := receiptCommandEnv(t, []string{"AI_AGENT=changed", "CLAUDE_CODE_EXECPATH=/another/cli", "CLAUDE_PROJECT_DIR=/another/host-dir", "GIT_EDITOR=changed"}, "verify", record, dir, "go", "vet", ".")
		if code != 0 || !strings.Contains(out, `"hook_credit": true`) {
			t.Errorf("host bookkeeping = (%d,%q), want current credit", code, out)
		}
	})
	t.Run("changed input cancels previously verified credit", func(t *testing.T) {
		if err := os.WriteFile(file, []byte("package credit\n\nfunc Value() int { return 2 }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, out := verify(t, dir, "go", "vet", "."); code == 0 {
			t.Errorf("stale verify = (%d, %q), want rejected", code, out)
		}
	})
}

func TestHookOffersRunnableVerifier(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	for name, contents := range map[string]string{"go.mod": "module offer\n\ngo 1.27\n", "main.go": "package offer\n\nfunc Value() int { return 1 }\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code, out, msg := hookOutput(t, filepath.Join(repoRoot(t), "hooks", "go-vet-on-edit.sh"), t.TempDir(), routingPayload("PostToolUse", "offer", "Write", map[string]any{"file_path": file}), "GOWORK=off", "GOLANG_SKILLS_EDIT_LINT=off")
	if code != 0 || msg != "" {
		t.Fatalf("hook = (%d, %q), want clean check offer", code, msg)
	}
	var result struct {
		Output struct {
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatal(err)
	}
	command := offeredGate(t, result.Output.Context)
	if credits := runOfferedGate(t, command); !credits["vet"] {
		t.Errorf("offered gate %q credits = %v, want vet credited", command, credits)
	}
}

// offeredGate returns the single --gate verifier line a hook printed: the
// one command the model is told to run after the final edit.
func offeredGate(t *testing.T, text string) string {
	t.Helper()
	var commands []string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, "bash ") {
			commands = append(commands, line)
		}
	}
	if len(commands) != 1 || !strings.Contains(commands[0], " --gate ") {
		t.Fatalf("hook text = %q, want exactly one Bash --gate verifier", text)
	}
	return commands[0]
}

// runOfferedGate runs the command exactly as copied from model context,
// without plugin env, and returns hook_credit per check.
func runOfferedGate(t *testing.T, command string) map[string]bool {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", "-c", command)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, _ := cmd.Output()
	var result struct {
		Checks []struct {
			Check  string `json:"check"`
			Credit bool   `json:"hook_credit"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("offered gate %q = %s: %v", command, out, err)
	}
	credits := map[string]bool{}
	for _, row := range result.Checks {
		credits[row.Check] = row.Credit
	}
	return credits
}

func TestFailingHookOffersVerificationForPassingChecks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	for name, contents := range map[string]string{"go.mod": "module offer\n\ngo 1.27\n", "main.go": "package offer\nfunc Value() int{return 1}\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code, _, msg := hookOutput(t, filepath.Join(repoRoot(t), "hooks", "go-vet-on-edit.sh"), t.TempDir(), routingPayload("PostToolUse", "offer-fail", "Write", map[string]any{"file_path": file}), "GOWORK=off", "GOLANG_SKILLS_EDIT_LINT=off")
	if code != 2 {
		t.Fatalf("unformatted hook = (%d, %q), want failure", code, msg)
	}
	command := offeredGate(t, msg)
	if credits := runOfferedGate(t, command); credits["gofmt"] || !credits["vet"] {
		t.Errorf("error-path gate %q credits = %v, want the passing package check only", command, credits)
	}
}

func TestReceiptInvalidation(t *testing.T) {
	t.Parallel()
	newRecord := func(t *testing.T, check, config string, command ...string) (string, string) {
		t.Helper()
		dir, records := t.TempDir(), t.TempDir()
		file := filepath.Join(dir, "main.go")
		for name, content := range map[string]string{"go.mod": "module receipts\n\ngo 1.27\n", "main.go": "package receipts\n\nfunc Value() int { return 1 }\n"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if config != "" {
			config = filepath.Join(dir, config)
			if err := os.WriteFile(config, []byte("version: \"2\"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		args := append([]string{"run", records, check, file, config, "all", "run", ""}, command...)
		if code, out := receiptCommand(t, args...); code != 0 {
			t.Fatalf("receipt run = (%d, %q), want success", code, out)
		}
		return dir, filepath.Join(records, check+".json")
	}
	for _, changed := range []string{"other.go", "main_test.go", "go.mod", "go.sum", ".golangci.yml"} {
		t.Run(changed, func(t *testing.T) {
			t.Parallel()
			dir, record := newRecord(t, "vet", ".golangci.yml", "go", "vet", ".")
			if code, out := receiptCommand(t, "verify", record); code != 0 {
				t.Fatalf("verify unchanged = (%d, %q), want reusable", code, out)
			}
			if err := os.WriteFile(filepath.Join(dir, changed), []byte("changed inputs"), 0o644); err != nil {
				t.Fatal(err)
			}
			if code, out := receiptCommand(t, "verify", record); code == 0 {
				t.Fatalf("verify after %s change = (%d, %q), want stale", changed, code, out)
			}
		})
	}
	t.Run("inputs changed during command never become reusable", func(t *testing.T) {
		t.Parallel()
		_, record := newRecord(t, "vet", "", "bash", "-c", "printf 'package receipts\\n' > other.go")
		if code, out := receiptCommand(t, "verify", record); code == 0 {
			t.Fatalf("verify changed-during-check = (%d, %q), want rejected", code, out)
		}
	})
	t.Run("invalid receipt fails closed", func(t *testing.T) {
		t.Parallel()
		_, record := newRecord(t, "vet", "", "go", "vet", ".")
		if err := os.WriteFile(record, []byte("{\"status\":\"pass\""), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, out := receiptCommand(t, "verify", record); code == 0 {
			t.Fatalf("verify truncated = (%d, %q), want rejected", code, out)
		}
	})
	t.Run("external local replacement changes invalidate", func(t *testing.T) {
		t.Parallel()
		dir, _ := newRecord(t, "vet", "", "go", "vet", ".")
		dep, records := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(dep, "go.mod"), []byte("module example.com/dep\n\ngo 1.27\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mod := "module receipts\n\ngo 1.27\n\nreplace example.com/dep => " + strconv.Quote(dep) + "\n"
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, "main.go")
		if code, out := receiptCommand(t, "run", records, "vet", file, "", "all", "run", "", "go", "vet", "."); code != 0 {
			t.Fatalf("replacement run = (%d, %q), want 0", code, out)
		}
		record := filepath.Join(records, "vet.json")
		if code, out := receiptCommand(t, "verify", record); code != 0 {
			t.Fatalf("replacement verify = (%d, %q), want current pass", code, out)
		}
		if err := os.WriteFile(filepath.Join(dep, "dep.go"), []byte("package dep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, out := receiptCommand(t, "verify", record); code == 0 {
			t.Fatalf("replacement changed = (%d, %q), want stale", code, out)
		}
	})
	t.Run("workspace sibling inputs invalidate", func(t *testing.T) {
		t.Parallel()
		dir, _ := newRecord(t, "vet", "", "go", "vet", ".")
		dep, records, workDir := t.TempDir(), t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(dep, "go.mod"), []byte("module example.com/dep\n\ngo 1.27\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		work := filepath.Join(workDir, "go.work")
		physicalDir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			t.Fatal(err)
		}
		physicalDep, err := filepath.EvalSymlinks(dep)
		if err != nil {
			t.Fatal(err)
		}
		content := "go 1.27\n\nuse (\n" + strconv.Quote(physicalDir) + "\n" + strconv.Quote(physicalDep) + "\n)\n"
		if err := os.WriteFile(work, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		env := []string{"GOWORK=" + work}
		if code, out := receiptCommandEnv(t, env, "run", records, "vet", filepath.Join(dir, "main.go"), "", "all", "run", "", "go", "vet", "."); code != 0 {
			t.Fatalf("workspace run = (%d, %q), want 0", code, out)
		}
		record := filepath.Join(records, "vet.json")
		if code, out := receiptCommandEnv(t, env, "verify", record); code != 0 {
			t.Fatalf("workspace verify = (%d, %q), want pass", code, out)
		}
		if err := os.WriteFile(filepath.Join(dep, "dep.go"), []byte("package dep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, out := receiptCommandEnv(t, env, "verify", record); code == 0 {
			t.Fatalf("workspace changed = (%d, %q), want stale", code, out)
		}
	})
	t.Run("build environment changes invalidate", func(t *testing.T) {
		t.Parallel()
		_, record := newRecord(t, "vet", "", "go", "vet", ".")
		if code, out := receiptCommandEnv(t, []string{"GOFLAGS=-tags=receipt"}, "verify", record); code == 0 {
			t.Fatalf("changed flags = (%d, %q), want stale", code, out)
		}
	})
	t.Run("FIFO inputs do not block snapshot or allow reuse", func(t *testing.T) {
		t.Parallel()
		dir, _ := newRecord(t, "vet", "", "go", "vet", ".")
		if out, err := exec.CommandContext(t.Context(), "mkfifo", filepath.Join(dir, "runtime.pipe")).CombinedOutput(); err != nil {
			t.Fatalf("mkfifo = %v: %s", err, out)
		}
		records := t.TempDir()
		if code, out := receiptCommand(t, "run", records, "vet", filepath.Join(dir, "main.go"), "", "all", "run", "", "go", "vet", "."); code != 0 {
			t.Fatalf("FIFO run = (%d, %q), want completed check", code, out)
		}
		if code, out := receiptCommand(t, "verify", filepath.Join(records, "vet.json")); code == 0 {
			t.Fatalf("FIFO verify = (%d, %q), want incomplete snapshot", code, out)
		}
	})
	t.Run("terminal and session variables do not invalidate", func(t *testing.T) {
		t.Parallel()
		_, record := newRecord(t, "vet", "", "go", "vet", ".")
		// The Bash tool's environment differs from the hook's in these.
		env := []string{"COLUMNS=0", "LINES=0", "HTTPS_PROXY=http://proxy.invalid:1", "CLAUDE_CODE_SESSION_ID=other", "LS_COLORS=x"}
		if code, out := receiptCommandEnv(t, env, "verify", record); code != 0 {
			t.Fatalf("unrelated environment = (%d, %q), want the receipt still current", code, out)
		}
	})
	t.Run("a test receipt earns no credit", func(t *testing.T) {
		t.Parallel()
		dir, record := newRecord(t, "test", "", "go", "test", "-short", "-count=1", ".")
		code, out := receiptCommand(t, "verify", record, dir, "go", "test", "-short", "-count=1", ".")
		if code == 0 || !strings.Contains(out, `"hook_credit": false`) {
			t.Fatalf("test receipt verify = (%d, %q), want no credit", code, out)
		}
	})
	t.Run("the per-check limit stops a slow check", func(t *testing.T) {
		t.Parallel()
		dir, _ := newRecord(t, "vet", "", "go", "vet", ".")
		start := time.Now()
		code, out := receiptCommandEnv(t, []string{"GOLANG_SKILLS_CHECK_LIMIT=1"}, "run", t.TempDir(), "vet", filepath.Join(dir, "main.go"), "", "all", "run", "", "sleep", "30")
		if elapsed := time.Since(start); code != 124 || !strings.Contains(out, "check exceeded its 1s limit") || elapsed > 20*time.Second {
			t.Fatalf("slow check = (%d, %q) after %v, want 124 at the 1s limit", code, out, elapsed)
		}
	})
	t.Run("overlapping go fix fixes are a failure", func(t *testing.T) {
		t.Parallel()
		dir, _ := newRecord(t, "vet", "", "go", "vet", ".")
		records := t.TempDir()
		// go1.27.1 prints only this line when two analyzers' fixes overlap.
		receiptCommand(t, "run", records, "fix", filepath.Join(dir, "main.go"), "", "all", "run", "", "sh", "-c", "echo 'fix: 1 of 25 fixes skipped (e.g. due to conflicts)'; exit 1")
		raw, err := os.ReadFile(filepath.Join(records, "fix.json"))
		if err != nil {
			t.Fatal(err)
		}
		var r struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(raw, &r); err != nil || r.Status != "fail" {
			t.Fatalf("fix receipt = %s (%v), want status fail", raw, err)
		}
	})
}

// The hooks' helper is its own module beside the scripts; its unit tests and
// vet run here, on every platform the hooks support.
func TestHookHelperUnitTests(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(repoRoot(t), "hooks", "helper")
	for _, run := range []struct {
		env  []string
		args []string
	}{
		{nil, []string{"vet", "./..."}},
		{[]string{"GOOS=darwin"}, []string{"vet", "./..."}},
		{[]string{"GOOS=windows"}, []string{"vet", "./..."}},
		{nil, []string{"test", "-count=1", "./..."}},
	} {
		cmd := exec.CommandContext(t.Context(), "go", run.args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), append([]string{"GOWORK=off", "GOFLAGS="}, run.env...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v go %s: %v\n%s", run.env, strings.Join(run.args, " "), err, out)
		}
	}
}

func TestPromptBoundaryOwners(t *testing.T) {
	t.Parallel()
	cwd := filepath.Join(repoRoot(t), "evals", "ab", "_implement")
	mail, err := os.ReadFile(filepath.Join(cwd, "_golden", "newsletter", "prompt.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, prompt := range []string{strings.ReplaceAll(string(mail), "%s", "newsletter"), "Implement the Go package in ./casefile",
		"Implement the Go package in ./bulletin",
		"Implement the Go package in ./attachments",
		"Implement the Go package in ./preferences",
	} {
		code, out := promptEvent(t, t.TempDir(), "boundary", cwd, prompt)
		if code != 0 || !strings.Contains(out, "Skill tool, name `golang-skills:go-security`") {
			t.Errorf("missing explicit security owner for %q (exit %d): %s", prompt, code, out)
		}
	}
}
