package main

import (
	"encoding/json"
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

	turn := parseOpencodeStream([]byte(transcript))
	skills, final, cost := turn.skills, turn.final, turn.cost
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

func TestParseOpencodeStreamCompletedSkills(t *testing.T) {
	// OpenCode 2.5.1 uses input.id. Older transcripts use input.name.
	transcript := `{"type":"tool_use","part":{"tool":"skill","state":{"status":"completed","input":{"id":"go-code-refactor"}}}}
{"type":"tool_use","part":{"tool":"skill","state":{"status":"completed","input":{"name":"go-style-core"}}}}
{"type":"tool_use","part":{"tool":"skill","state":{"status":"completed","input":{"id":"go-style-core"}}}}
{"type":"tool_use","part":{"tool":"skill","state":{"status":"error","input":{"id":"go-testing"}}}}
{"type":"tool_use","part":{"tool":"skill","state":{"status":"error","input":{"name":"go-linting"}}}}
{"type":"tool_use","part":{"tool":"skill","state":{"status":"running","input":{"id":"go-code"}}}}`

	skills := parseOpencodeStream([]byte(transcript)).skills
	if want := []string{"go-code-refactor", "go-style-core"}; !slices.Equal(skills, want) {
		t.Errorf("completed skills = %v, want %v", skills, want)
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
			if err := writeOpencodeHome(home, tt.armDir, []byte(`{"opencode-go":{"type":"api","key":"k"}}`), tt.audit, "", ""); err != nil {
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

func TestWriteOpencodeAgentsVoteModel(t *testing.T) {
	src := t.TempDir()
	writeTestFile(t, filepath.Join(src, "go-security-validator.md"),
		"---\nname: go-security-validator\ndescription: Casts one vote.\nmodel: opus\n---\n\nYou vote.\n")
	writeTestFile(t, filepath.Join(src, "go-security-auditor.md"),
		"---\nname: go-security-auditor\ndescription: Audits.\n---\n\nYou audit.\n")

	tests := []struct {
		name      string
		voteModel string
		want      string // "" — агента altValidator немає
	}{
		{name: "no vote model"},
		{
			name:      "vote model",
			voteModel: "opencode-go/other",
			want:      "---\ndescription: \"The same validator on opencode-go/other: start it for the vote that must come from a different model. Casts one vote.\"\nmodel: opencode-go/other\nmode: subagent\npermission:\n  edit: deny\n---\n\nYou vote.\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dst := t.TempDir()
			if err := writeOpencodeAgents(dst, src, tt.voteModel); err != nil {
				t.Fatalf("writeOpencodeAgents(%q) error = %v, want nil", tt.voteModel, err)
			}
			got, err := os.ReadFile(filepath.Join(dst, altValidator+".md"))
			if tt.want == "" {
				if err == nil {
					t.Errorf("writeOpencodeAgents(%q) wrote %s, want none", tt.voteModel, altValidator)
				}
				return
			}
			if err != nil {
				t.Fatalf("writeOpencodeAgents(%q): %v, want %s", tt.voteModel, err, altValidator)
			}
			if string(got) != tt.want {
				t.Errorf("%s =\n%s\nwant\n%s", altValidator, got, tt.want)
			}
			entries, err := os.ReadDir(dst)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 3 {
				t.Errorf("writeOpencodeAgents(%q) wrote %d agents, want 3: only the validator gets a pinned copy", tt.voteModel, len(entries))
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

func TestWriteOpencodeHomeShell(t *testing.T) {
	tests := []struct {
		shell string
		// want is the bash rule set the config carries; nil means no
		// permission block, so the build agent keeps opencode's own default.
		want map[string]string
	}{
		{shell: "", want: nil},
		{shell: shellGo, want: map[string]string{
			"*":  "deny",
			"go": "allow", "go *": "allow",
			"gofmt": "allow", "gofmt *": "allow",
			"golangci-lint": "allow", "golangci-lint *": "allow",
			"govulncheck": "allow", "govulncheck *": "allow",
			"cd": "allow", "cd *": "allow",
			"bash": "allow", "bash *": "allow",
		}},
	}
	for _, tt := range tests {
		t.Run("shell "+tt.shell, func(t *testing.T) {
			home := t.TempDir()
			if err := writeOpencodeHome(home, "", nil, false, tt.shell, ""); err != nil {
				t.Fatalf("writeOpencodeHome(-shell %q) error = %v, want nil", tt.shell, err)
			}
			data, err := os.ReadFile(filepath.Join(home, ".config", "opencode", "opencode.json"))
			if err != nil {
				t.Fatal(err)
			}
			var config struct {
				Permission *struct {
					Bash map[string]string `json:"bash"`
				} `json:"permission"`
				Agent struct {
					Build struct {
						Steps int `json:"steps"`
					} `json:"build"`
				} `json:"agent"`
			}
			if err := json.Unmarshal(data, &config); err != nil {
				t.Fatalf("opencode.json is not JSON: %v\n%s", err, data)
			}
			if config.Agent.Build.Steps != maxSteps {
				t.Errorf("build steps = %d, want %d", config.Agent.Build.Steps, maxSteps)
			}
			var got map[string]string
			if config.Permission != nil {
				got = config.Permission.Bash
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("permission.bash = %v, want %v", got, tt.want)
			}
			// opencode applies the rules in written order and the last match
			// wins, so the catch-all deny has to come first.
			if tt.want != nil && !strings.Contains(string(data), `"bash":{"*":"deny"`) {
				t.Errorf("opencode.json does not open the bash rules with the deny:\n%s", data)
			}
		})
	}
}

func TestOpencodeCommands(t *testing.T) {
	// opencode 1.x names the tool bash, 2.x shell; a skill call and text
	// naming the tool do not count.
	transcript := `{"type":"tool_use","part":{"type":"tool","tool":"bash","state":{"status":"completed","input":{"command":"go test ./..."}}}}
{"type":"tool_use","part":{"type":"tool","tool":"shell","state":{"status":"completed","input":{"command":"gofmt -l ."}}}}
{"type":"tool_use","part":{"type":"tool","tool":"skill","state":{"status":"completed","input":{"name":"go-code"}}}}
{"type":"text","part":{"type":"text","text":"bash"}}
not json
`
	if got, want := parseOpencodeStream([]byte(transcript)).commands, 2; got != want {
		t.Errorf("command count = %d, want %d", got, want)
	}
}

func TestInstallOpencodePlugin(t *testing.T) {
	t.Parallel()
	arm, home := t.TempDir(), t.TempDir()
	if err := installOpencodePlugin(home, arm); err == nil {
		t.Fatal("installOpencodePlugin on an arm without the plugin = nil, want an error")
	}
	src := filepath.Join(arm, opencodePlugin)
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("export default {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installOpencodePlugin(home, arm); err != nil {
		t.Fatalf("installOpencodePlugin() error = %v, want nil", err)
	}
	// The plugin finds its tree through the link, so it must point at the arm.
	got, err := os.Readlink(filepath.Join(home, ".config", "opencode", "plugins", "golang-skills.ts"))
	if err != nil || got != src {
		t.Fatalf("plugin link = %q, %v; want %q", got, err, src)
	}
}

func TestOpencodeRoutingAndSteps(t *testing.T) {
	out := []byte(`{"type":"tool_use","part":{"tool":"skill","callID":"s","state":{"status":"completed","input":{"id":"go-code"}}}}
{"type":"tool_use","part":{"tool":"skill","callID":"s","state":{"status":"completed","input":{"id":"go-code"}}}}
{"type":"tool_use","part":{"tool":"skill","state":{"status":"completed","input":{"name":"go-testing"}}}}
{"type":"tool_use","part":{"tool":"skill","state":{"status":"error","input":{"id":"go-style-core"}}}}
{"type":"step_finish","part":{"cost":0.02}}
{"type":"tool_use","part":{"tool":"write","state":{"status":"error","input":{"path":"p_test.go"}}}}
{"type":"step_finish","part":{}}
{"type":"tool_use","part":{"tool":"skill","state":{"status":"completed","input":{"name":"go-security"}}}}
{"type":"step_finish","part":{}}
{"type":"tool_use","part":{"tool":"edit","state":{"status":"completed","input":{"filePath":"p.go"}}}}
{"type":"step_finish","part":{}}`)
	turn := parseOpencodeStream(out)
	if s := turn.steps; s == nil || s.Turns != 4 || s.Tools["skill"] != 4 || s.BeforeFirstGoEdit == nil || *s.BeforeFirstGoEdit != 3 {
		t.Fatalf("steps = %+v", s)
	}
	st := turn.routing
	if st == nil || st.ContractFirst == nil || !*st.ContractFirst || st.Confirmed == nil {
		t.Fatalf("routing = %+v", st)
	}
	e := st.Confirmed
	if e.ToolEvidence != "observed" || e.HookEvidence != "unmeasured" || e.GoEditAttempts != 2 || e.SuccessfulGoEdits != 1 || !slices.Equal(e.LoadsBeforeFirstGoEdit, []string{"go-code", "go-testing"}) || !*e.RouterBeforeFirstGoEdit || *e.StyleCoreBeforeFirstGoEdit {
		t.Errorf("evidence = %+v", e)
	}
	rep := report{Runner: runnerOpencode, Corpus: corpusImplement, Arms: []arm{{Name: "baseline"}}, Results: []result{
		{Arm: "baseline", Routing: st, Steps: turn.steps, Edited: true, Build: true, Golden: true, Cost: turn.cost},
		{Arm: "baseline", Edited: true, Build: true, Cost: 0.01},
	}}
	got := captureRoutingSummary(t, rep)
	for _, want := range []string{"go-testing 1/1", "go-security 0/1", "$0.0300/valid run", "4.0 turns"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "legacy attempts") {
		t.Errorf("unexpected Claude counts: %s", got)
	}
}

func TestOpencodeEditOrder(t *testing.T) {
	for _, tc := range []struct {
		name, skillTime string
		want            string
		loaded          bool
	}{
		{"completed earlier", `"start":1,"end":9`, "observed", true},
		{"concurrent", `"start":1,"end":11`, "observed", false},
		{"missing times", "", "partial", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			turn := parseOpencodeStream([]byte(`{"type":"tool_use","part":{"tool":"write","state":{"status":"completed","input":{"path":"main.go"},"time":{"start":10,"end":20}}}}
{"type":"tool_use","part":{"tool":"skill","state":{"status":"completed","input":{"id":"go-code"},"time":{` + tc.skillTime + `}}}}
{"type":"step_finish","part":{}}`))
			e := turn.routing.Confirmed
			if e.BeforeFirstGoEditEvidence != tc.want || (tc.want == "partial" && e.RouterBeforeFirstGoEdit != nil) || (tc.want == "observed" && (e.RouterBeforeFirstGoEdit == nil || *e.RouterBeforeFirstGoEdit != tc.loaded)) {
				t.Errorf("routing evidence = %+v", e)
			}
		})
	}
}

func TestOpencodeRetryEvidence(t *testing.T) {
	turn := parseOpencodeStream([]byte(`{"type":"tool_use","part":{"tool":"edit","state":{"status":"error","input":{"path":"app.go"}}}}
{"type":"step_finish"}
{"type":"tool_use","part":{"tool":"skill","state":{"status":"completed","input":{"id":"go-code"}}}}
{"type":"step_finish"}
{"type":"tool_use","part":{"tool":"multiedit","state":{"status":"completed","input":{"filePath":"app_test.go"}}}}`))
	turn.recordHooks("before\nroute-block\nafter\ncontext\n")
	e := turn.routing.Confirmed
	if *e.RouterBeforeFirstGoEdit || !*e.RouterBeforeFirstSuccess || !*e.TestFirstSuccess || e.AttributedGateBlocks != 1 || e.HookContexts != 1 || e.HookEvidence != "observed" {
		t.Fatalf("%+v", e)
	}
}
func TestOpencodeUnknownEvidence(t *testing.T) {
	turn := parseOpencodeStream([]byte(`{"type":"tool_use","part":{"tool":"execute","state":{"status":"completed","input":{}}}}
{"type":"tool_use","part":{"tool":"write","state":{"status":"completed","input":{"path":"x.go"}}}}`))
	turn.recordHooks("invalid\n")
	if e := turn.routing.Confirmed; e.TestFirstSuccess != nil || e.HookEvidence != "partial" || e.ToolEvidence != "partial" {
		t.Fatalf("%+v", e)
	}
}

func TestOpencodeHookLogPerArm(t *testing.T) {
	bin := t.TempDir()
	cli := filepath.Join(bin, "opencode")
	if err := os.WriteFile(cli, []byte(`#!/bin/sh
if [ -n "$GOLANG_SKILLS_AB_EVENTS" ]; then
 printf 'before\nroute-block\n' >> "$GOLANG_SKILLS_AB_EVENTS"
fi
echo '{"type":"step_finish"}'
`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cli, 0o700); err != nil { //nolint:gosec // G302: only the owner can execute this temporary CLI fixture.
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, name := range []string{controlArm, "baseline", "baseline"} {
		turn := runOpencodeTurn(options{opencodeHooks: true, timeout: time.Minute}, arm{Name: name, home: t.TempDir()}, t.TempDir(), "probe")
		if turn.err != nil {
			t.Fatal(turn.err)
		}
		e := turn.routing.Confirmed
		if name == controlArm && e.HookEvidence != "unmeasured" || name != controlArm && (e.HookEvidence != "observed" || e.AttributedGateBlocks != 1) {
			t.Fatalf("%s: %+v", name, e)
		}
	}
}

func TestOpencodeMeteredSteps(t *testing.T) {
	turn := parseOpencodeStream([]byte(`{"type":"step_finish","part":{"tokens":{"input":45,"output":18,"reasoning":3}}}
{"type":"step_finish","part":{"tokens":{"input":0,"output":0}}}`))
	s := turn.steps
	if s.MeteredTurns != 1 || s.InputTokens != 45 || s.OutputTokens != 18 || s.ThinkingTokens != 3 {
		t.Fatalf("%+v", s)
	}
	line := stepsLine(report{Runner: runnerOpencode, Results: []result{{Steps: s}}}, "")
	if strings.Contains(line, "tokens") {
		t.Fatal(line)
	}
}
