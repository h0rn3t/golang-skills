package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestValidateOptionsAcceptsOpencodeWithModel(t *testing.T) {
	o := options{corpus: corpusRefactor, runner: runnerOpencode, model: "opencode-go/minimax-m3", reps: 1, parallel: 1, timeout: time.Second}

	if err := validateOptions(o); err != nil {
		t.Fatalf("validateOptions(%+v) error = %v, want nil", o, err)
	}
}

func TestParseOpencodeStream(t *testing.T) {
	// The bash line carries an input shape that is not the skill tool's, and the
	// truncated line is what a killed session leaves behind; neither may cost the
	// parser the events around it.
	transcript := `{"type":"step_start","part":{"type":"step-start"}}
{"type":"tool_use","part":{"type":"tool","tool":"bash","state":{"status":"completed","input":{"command":"ls"}}}}
{"type":"tool_use","part":{"type":"tool","tool":"skill","state":{"status":"completed","input":{"name":"go-code-refactor"}}}}
{"type":"tool_use","part":{"type":"tool","tool":"skill","state":{"status":"completed","input":{"name":"go-code-refactor"}}}}
{"type":"tool_use","part":{"type":"tool","tool":"skill","state":{"status":"completed","input":{"name":"customize-opencode"}}}}
{"type":"text","part":{"type":"text","text":"first pass"}}
{"type":"step_finish","part":{"type":"step-finish","cost":0.01}}
{"type":"text","part":{"type":"text","text":"final answer"}}
{"type":"step_finish","part":{"type":"step-finish","cost":0.02}}
{"type":"step_finish","part":{"type":"step
`

	skills, final, cost := parseOpencodeStream([]byte(transcript))
	if want := []string{"go-code-refactor"}; !reflect.DeepEqual(skills, want) {
		t.Errorf("parseOpencodeStream skills = %v, want %v", skills, want)
	}
	if final != "final answer" {
		t.Errorf("parseOpencodeStream final = %q, want %q", final, "final answer")
	}
	if cost != 0.03 {
		t.Errorf("parseOpencodeStream cost = %v, want 0.03", cost)
	}
}

func TestWriteOpencodeHome(t *testing.T) {
	armDir := t.TempDir()
	writeTestFile(t, filepath.Join(armDir, "skills", "go-code-refactor", "SKILL.md"), "skill body\n")
	writeTestFile(t, filepath.Join(armDir, "agents", "go-security-auditor.md"),
		"---\nname: go-security-auditor\ndescription: Worker: starts with `role: validate`.\ntools: Read, Bash\nmodel: opus\n---\n\nYou audit.\n")

	tests := []struct {
		name      string
		armDir    string
		audit     bool
		wantSkill bool
		wantAgent bool
	}{
		{name: "skilled arm", armDir: armDir, wantSkill: true},
		{name: "audit arm", armDir: armDir, audit: true, wantSkill: true, wantAgent: true},
		{name: "control arm", armDir: "", audit: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			if err := writeOpencodeHome(home, tt.armDir, []byte(`{"opencode-go":{"type":"api","key":"k"}}`), tt.audit); err != nil {
				t.Fatalf("writeOpencodeHome(%q) error = %v, want nil", tt.armDir, err)
			}
			for _, path := range []string{
				filepath.Join(home, ".config", "opencode", "opencode.json"),
				filepath.Join(home, ".local", "share", "opencode", "auth.json"),
			} {
				if _, err := os.Stat(path); err != nil {
					t.Errorf("os.Stat(%q) error = %v, want a written file", path, err)
				}
			}
			skill := filepath.Join(home, ".config", "opencode", "skills", "go-code-refactor", "SKILL.md")
			_, err := os.Stat(skill)
			if tt.wantSkill && err != nil {
				t.Errorf("os.Stat(%q) error = %v, want the arm's skill copied in", skill, err)
			}
			// A control arm home with a skills directory would silently load
			// whatever the operator installed globally and stop being a control.
			if !tt.wantSkill && err == nil {
				t.Errorf("os.Stat(%q) found a skill in the %s arm home", skill, controlArm)
			}
			agent := filepath.Join(home, ".config", "opencode", "agent", "go-security-auditor.md")
			got, err := os.ReadFile(agent)
			if !tt.wantAgent {
				if err == nil {
					t.Errorf("os.ReadFile(%q) found an agent in a home that is not an audit arm's", agent)
				}
				return
			}
			if err != nil {
				t.Fatalf("os.ReadFile(%q) error = %v, want the audit arm's agent", agent, err)
			}
			want := "---\ndescription: \"Worker: starts with `role: validate`.\"\nmode: subagent\npermission:\n  edit: deny\n---\n\nYou audit.\n"
			if string(got) != want {
				t.Errorf("opencode agent =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestOpencodeEnvRedirectsEveryInheritedPath(t *testing.T) {
	// opencode takes its working directory from PWD, so an inherited PWD is not
	// cosmetic: it decides which checkout the session edits.
	t.Setenv("PWD", "/operator/repo")
	t.Setenv("OLDPWD", "/operator/repo")
	t.Setenv("XDG_CONFIG_HOME", "/operator/config")
	t.Setenv("XDG_DATA_HOME", "/operator/data")
	home := t.TempDir()
	work := t.TempDir()

	env := opencodeEnv(home, work)

	want := map[string]string{
		"HOME":            home,
		"PWD":             work,
		"OLDPWD":          work,
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_DATA_HOME":   filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME":  filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME":  filepath.Join(home, ".cache"),
	}
	// Later entries win in exec.Cmd.Env, so the effective value is the last one.
	for key, value := range want {
		if got := lastEnv(env, key); got != value {
			t.Errorf("opencodeEnv(%q, %q)[%s] = %q, want %q", home, work, key, got, value)
		}
	}
}

func lastEnv(env []string, key string) string {
	value := ""
	for _, entry := range env {
		if name, v, ok := strings.Cut(entry, "="); ok && name == key {
			value = v
		}
	}
	return value
}

func TestOpencodeVariants(t *testing.T) {
	listing := []byte("opencode-go/gpt-6-luna-mini\n{\"id\": \"mini\", \"variants\": {\"high\": {}}}\n" +
		"opencode-go/gpt-6-luna\n{\n  \"id\": \"gpt-6-luna\",\n  \"variants\": {\"none\": {}, \"medium\": {\"reasoningEffort\": \"medium\"}, \"low\": {}}\n}\n")
	got, ok := opencodeVariants(listing, "opencode-go/gpt-6-luna")
	if !ok || !slices.Equal(got, []string{"low", "medium", "none"}) {
		t.Errorf("opencodeVariants(gpt-6-luna) = %v, %t; want [low medium none], true", got, ok)
	}
	if _, ok := opencodeVariants(listing, "opencode-go/absent"); ok {
		t.Error("opencodeVariants(absent model) ok = true, want false")
	}
}

func TestOpencodeErrorEvent(t *testing.T) {
	out := []byte(`{"type":"step_start"}` + "\n" +
		`{"type":"error","error":{"name":"UnknownError","data":{"message":"Unexpected server error."}}}` + "\n")
	if got, want := opencodeErrorEvent(out), "UnknownError: Unexpected server error."; got != want {
		t.Errorf("opencodeErrorEvent() = %q, want %q", got, want)
	}
	if got := opencodeErrorEvent([]byte(`{"type":"text"}`)); got != "" {
		t.Errorf("opencodeErrorEvent(no error event) = %q, want empty", got)
	}
}
