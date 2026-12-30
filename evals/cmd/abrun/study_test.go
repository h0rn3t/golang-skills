package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// studyCopy копіює синтетичний еталон у тимчасовий каталог для змін.
func studyCopy(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/study")); err != nil {
		t.Fatalf("copy example: %v", err)
	}
	return dir
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func editJSON(t *testing.T, path string, edit func(map[string]any)) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	edit(doc)
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal %s: %v", path, err)
	}
	writeFile(t, path, string(out))
}

func object(v any) map[string]any { return v.(map[string]any) }

func run0(doc map[string]any, i int) map[string]any { return object(doc["results"].([]any)[i]) }

func firstGroup(doc map[string]any) map[string]any { return object(doc["groups"].([]any)[0]) }

func studyOf(t *testing.T, dir string) studyReport {
	t.Helper()
	out, err := runStudy(filepath.Join(dir, "experiment.json"))
	if err != nil {
		t.Fatalf("runStudy: %v", err)
	}
	return out
}

// steps пише синтетичну трасу: "skill", "test" (go test), "readtest",
// "edit", "noise". Без result траса обірвана.
func steps(t *testing.T, path string, complete bool, names ...string) {
	t.Helper()
	calls := map[string][2]any{
		"skill":    {"Skill", map[string]any{"skill": "go-http"}},
		"test":     {"Bash", map[string]any{"command": "go test ./... # SECRET-MARKER"}},
		"readtest": {"Read", map[string]any{"file_path": "/SECRET-MARKER/a_test.go"}},
		"edit":     {"Edit", map[string]any{"file_path": "/SECRET-MARKER/a.go", "new_string": "SECRET-MARKER"}},
		"noise":    {"Bash", map[string]any{"command": "ls SECRET-MARKER"}},
	}
	var b strings.Builder
	line := func(v any) {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal trace: %v", err)
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	line(map[string]any{"type": "system", "message": "plain string"})
	for i, name := range names {
		id := strconv.Itoa(i)
		line(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": id, "name": calls[name][0], "input": calls[name][1]}}}})
		line(map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": "SECRET-MARKER"}}}})
	}
	if complete {
		line(map[string]any{"type": "result"})
	}
	writeFile(t, path, b.String())
}

func TestStudyExample(t *testing.T) {
	t.Parallel()
	got, err := json.MarshalIndent(studyOf(t, "testdata/study"), "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want, err := os.ReadFile("testdata/study/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	if string(got)+"\n" != string(want) {
		t.Errorf("study of testdata/study:\n%s\nwant expected.json", got)
	}
}

// rewriteRule замінює текст правила в after-знімку й узгоджує з ним обидві
// контрольні суми, щоб перевірялася лише заборонена зміна.
func rewriteRule(t *testing.T, dir, from, to string) {
	t.Helper()
	const file = "skills/go-http/SKILL.md"
	data, err := os.ReadFile(filepath.Join(dir, "after", file))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(data), from, to, 1)
	writeFile(t, filepath.Join(dir, "after", file), text)
	digest, err := pluginDigest(filepath.Join(dir, "after"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(text))
	editJSON(t, filepath.Join(dir, "after.json"), func(d map[string]any) { object(d["arms"].([]any)[0])["sha256"] = digest })
	editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) { object(d["rule"])["after_sha256"] = hex.EncodeToString(sum[:]) })
}

func TestStudyAttributionRefused(t *testing.T) {
	t.Parallel()
	after := func(edit func(map[string]any)) func(*testing.T, string) {
		return func(t *testing.T, dir string) { editJSON(t, filepath.Join(dir, "after.json"), edit) }
	}
	for _, tt := range []struct {
		name   string
		change func(*testing.T, string)
		reason string
	}{
		{"old report", after(func(d map[string]any) {
			delete(d, "cli_version")
			delete(d, "tools")
		}), "missing cli_version"},
		{"fixtures", after(func(d map[string]any) { d["fixtures_sha256"] = "other" }), "different fixtures_sha256"},
		{"effort", after(func(d map[string]any) { d["effort"] = "high" }), "different effort"},
		{"arm name only", after(func(d map[string]any) { delete(object(d["arms"].([]any)[0]), "sha256") }), "snapshot does not match"},
		{"two rules", func(t *testing.T, dir string) { rewriteRule(t, dir, "Keep the public API.", "Keep nothing.") }, "change outside the rule section"},
		{"other file", func(t *testing.T, dir string) {
			if err := os.MkdirAll(filepath.Join(dir, "after/hooks"), 0o700); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(dir, "after/hooks/x.sh"), "true\n")
			rewriteRule(t, dir, "", "")
		}, "change outside the rule: hooks/x.sh"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := studyCopy(t)
			tt.change(t, dir)
			g := studyOf(t, dir).Groups[0]
			if !slices.ContainsFunc(g.Reasons, func(r string) bool { return strings.HasPrefix(r, tt.reason) }) {
				t.Errorf("reasons = %q, want one starting %q", g.Reasons, tt.reason)
			}
			if g.Result != nil {
				t.Errorf("result = %+v, want no estimate", *g.Result)
			}
			if g.Sides[0].Runs != 2 || g.Sides[0].Successes != 1 {
				t.Errorf("before = %d/%d, want the old measurements 1/2", g.Sides[0].Successes, g.Sides[0].Runs)
			}
		})
	}
}

func TestStudyRejectedPairs(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		edit   func(results []any) []any
		reason string
	}{
		{"missing", func(r []any) []any { return r[:1] }, "fetch#2: missing run on one side"},
		{"duplicate", func(r []any) []any { return append(r, r[1]) }, "fetch#2: duplicate run"},
		{"harness", func(r []any) []any { object(r[1])["harness_failure"] = true; return r }, "fetch#2: harness failure"},
		{"prompt", func(r []any) []any { object(r[1])["fixture_prompt"] = "other"; return r }, "fetch#2: different task prompt"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := studyCopy(t)
			editJSON(t, filepath.Join(dir, "after.json"), func(d map[string]any) { d["results"] = tt.edit(d["results"].([]any)) })
			g := studyOf(t, dir).Groups[0]
			if !slices.Equal(g.Rejected, []string{tt.reason}) {
				t.Errorf("rejected = %q, want %q", g.Rejected, tt.reason)
			}
			if g.Result == nil || g.Result.Pairs != 1 || g.Result.Improved != 1 {
				t.Errorf("result = %+v, want the one full pair", g.Result)
			}
		})
	}
}

func TestStudyIndependentOutcomes(t *testing.T) {
	t.Parallel()
	dir := studyCopy(t)
	editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) {
		d["selection"] = "forced"
		object(d["rule"])["applies_to"] = []any{"fetch"}
	})
	steps(t, filepath.Join(dir, "traces/after-1.jsonl"), false, "skill")
	got := studyOf(t, dir).Groups[0].Attempts[2]
	if !got.Success || got.Selection != "not_evaluated" || got.Loaded != "confirmed" || got.Execution != "unknown" || got.Trace != "partial" {
		t.Errorf("forced, truncated attempt = %+v", got)
	}

	editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) {
		delete(d, "selection")
		object(d["rule"])["applies_to"] = []any{"other"}
	})
	editJSON(t, filepath.Join(dir, "after.json"), func(d map[string]any) {
		d["results"] = append(d["results"].([]any), map[string]any{"arm": "baseline", "task": "other", "rep": 1})
	})
	writeFile(t, filepath.Join(dir, "traces/after-1.jsonl"),
		`{"type":"system","subtype":"hook_response","output":"load go-http"}`+"\n"+`{"type":"result"}`+"\n")
	got = studyOf(t, dir).Groups[0].Attempts[2]
	if got.Selection != "hook_recommended" || got.Loaded != "not_loaded" || got.Execution != "not_applicable" {
		t.Errorf("hook recommendation = %+v, want recommended but not loaded", got)
	}
}

func TestStudyDivergence(t *testing.T) {
	t.Parallel()
	dir := studyCopy(t)
	steps(t, filepath.Join(dir, "traces/before-1.jsonl"), true, "skill", "noise", "edit")
	steps(t, filepath.Join(dir, "traces/after-1.jsonl"), true, "skill", "test", "edit")
	editJSON(t, filepath.Join(dir, "before.json"), func(d map[string]any) {
		run0(d, 0)["review"] = map[string]any{"missed": []any{"defect-1"}, "baits_hit": 1, "bait_hit_ids": []any{"bait-1"}}
	})
	out := studyOf(t, dir)
	want := divergence{Success: "after/baseline/fetch#1", Failure: "before/baseline/fetch#1", Kind: "missing", Action: "check:go_test", SuccessPos: 2, FailurePos: 2}
	if got := out.Groups[0].Diverge; !slices.Equal(got, []divergence{want}) {
		t.Errorf("divergences = %+v, want %+v", got, want)
	}
	failed := out.Groups[0].Attempts[0]
	if !slices.Equal(failed.Missed, []string{"defect-1"}) || !slices.Equal(failed.BaitsHit, []string{"bait-1"}) {
		t.Errorf("review ids = %q and %q", failed.Missed, failed.BaitsHit)
	}
	data, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SECRET-MARKER") {
		t.Errorf("report leaks trace content: %s", data)
	}
}

func TestStudyImplicitSteps(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		failing  []int // before-повтори, що провалилися без кроку
		step     string
		complete bool
		want     []string
	}{
		{"two pairs", []int{1, 2}, "readtest", true, []string{"read:go_test"}},
		{"one pair", []int{1}, "readtest", true, nil},
		{"explicit step", []int{1, 2}, "test", true, nil},
		{"missing events", []int{1, 2}, "readtest", false, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := studyCopy(t)
			for rep := 1; rep <= 2; rep++ {
				failed := slices.Contains(tt.failing, rep)
				editJSON(t, filepath.Join(dir, "before.json"), func(d map[string]any) { run0(d, rep-1)["golden"] = !failed })
				before := []string{"skill", tt.step, "edit"}
				if failed {
					before = []string{"skill", "edit"}
				}
				steps(t, filepath.Join(dir, fmt.Sprintf("traces/before-%d.jsonl", rep)), tt.complete, before...)
				steps(t, filepath.Join(dir, fmt.Sprintf("traces/after-%d.jsonl", rep)), true, "skill", tt.step, "edit")
			}
			file := filepath.Join(dir, "after/skills/go-http/SKILL.md")
			rule, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, h := range studyOf(t, dir).Hypotheses {
				got = append(got, h.Action)
				if len(h.Pairs) != 2 {
					t.Errorf("pairs = %q, want both", h.Pairs)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("hypotheses = %q, want %q", got, tt.want)
			}
			if after, err := os.ReadFile(file); err != nil || string(after) != string(rule) {
				t.Errorf("skill file changed: %v", err)
			}
		})
	}
}

// secondGroup додає конфігурацію з іншим effort, де ті самі прогони
// помінялися місцями: вплив протилежний.
func secondGroup(t *testing.T, dir string) {
	t.Helper()
	for from, to := range map[string]string{"before": "before-high", "after": "after-high"} {
		data, err := os.ReadFile(filepath.Join(dir, from+".json"))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, to+".json"), string(data))
		editJSON(t, filepath.Join(dir, to+".json"), func(d map[string]any) {
			d["effort"] = "high"
			run0(d, 0)["golden"] = from == "before"
		})
	}
	editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) {
		d["groups"] = append(d["groups"].([]any), map[string]any{
			"before": map[string]any{"report": "before-high.json", "arm": "baseline", "snapshot": "before"},
			"after":  map[string]any{"report": "after-high.json", "arm": "baseline", "snapshot": "after"},
		})
	})
}

func TestStudyModels(t *testing.T) {
	t.Parallel()
	dir := studyCopy(t)
	secondGroup(t, dir)
	editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) { d["validation"] = []any{"fetch"} })
	out := studyOf(t, dir)
	var got []float64
	for _, g := range out.Groups {
		got = append(got, *g.Result.DiffPoints)
	}
	if !slices.Equal(got, []float64{50, -50}) || !out.Opposite {
		t.Errorf("diffs = %v, opposite = %v, want 50 and -50 apart", got, out.Opposite)
	}

	editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) { d["train"] = []any{"fetch"} })
	if _, err := runStudy(filepath.Join(dir, "experiment.json")); err == nil || !strings.Contains(err.Error(), "both train and validation") {
		t.Errorf("overlapping split error = %v", err)
	}
}

func TestStudyTokens(t *testing.T) {
	t.Parallel()
	usage := func(d map[string]any, i int) map[string]any {
		return object(object(object(run0(d, i)["steps"])["claude"].([]any)[0])["modelUsage"])
	}
	for _, tt := range []struct {
		name   string
		edit   func(map[string]any)
		want   float64 // 0 — показник недоступний
		reason string
	}{
		{"failure spend counts", func(d map[string]any) {
			object(usage(d, 0)["m"])["inputTokens"] = 250
			object(usage(d, 1)["m"])["inputTokens"] = 150
		}, 500, ""},
		{"cache unknown", func(d map[string]any) { delete(object(usage(d, 0)["m"]), "cacheReadInputTokens") }, 0, "unknown token usage in fetch#1"},
		{"no success", func(d map[string]any) { run0(d, 1)["golden"] = false }, 0, "no successful runs"},
		{"no telemetry", func(d map[string]any) { delete(run0(d, 1), "steps") }, 0, "unknown token usage in fetch#2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := studyCopy(t)
			editJSON(t, filepath.Join(dir, "before.json"), tt.edit)
			got := studyOf(t, dir).Groups[0].Sides[0]
			var per float64
			if got.TokensPerSuccess != nil {
				per = *got.TokensPerSuccess
			}
			if per != tt.want || got.TokensReason != tt.reason {
				t.Errorf("tokens per success = %v %q, want %v %q", per, got.TokensReason, tt.want, tt.reason)
			}
		})
	}
}

// delegation перетворює еталон на порівняння прямого й делегованого запуску.
func delegation(t *testing.T, scope string, child map[string]any) string {
	t.Helper()
	dir := studyCopy(t)
	data, err := os.ReadFile(filepath.Join(dir, "before.json"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "after.json"), string(data))
	editJSON(t, filepath.Join(dir, "after.json"), func(d map[string]any) {
		d["delegate"] = true
		object(d["tools"])["baseline"] = "Skill,Read,Edit,Agent,Bash"
		for i := range 2 {
			run0(d, i)["trace_path"] = fmt.Sprintf("traces/delegated-%d.jsonl", i+1)
		}
	})
	editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) {
		d["mode"] = "delegation"
		delete(d, "rule")
		delete(d, "evidence")
		contract := map[string]any{"budget": "1 USD", "permissions": "edit", "acceptance": "hidden tests"}
		g := firstGroup(d)
		for name, side := range map[string]map[string]any{"before": object(g["before"]), "after": object(g["after"])} {
			delete(side, "snapshot")
			side["contract"] = contract
			side["usage_scope"] = usageIncluded
			if name == "after" {
				side["usage_scope"], side["child_tokens"] = scope, child
			}
		}
	})
	return dir
}

// agentTrace — виклик субагента з результатом, без завершення сесії.
func agentTrace(failed bool) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"a","name":"Agent","input":{}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","is_error":%t}]}}
`, failed)
}

func TestStudyDelegation(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		scope  string
		child  map[string]any
		tokens int // 0 — невідомо
	}{
		{"children inside parent", usageIncluded, map[string]any{"fetch#1": 999}, 300},
		{"children added once", usageParentOnly, map[string]any{"fetch#1": 10, "fetch#2": 20}, 330},
		{"child unknown", usageParentOnly, map[string]any{"fetch#1": 10}, 0},
		{"scope unknown", "", nil, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			g := studyOf(t, delegation(t, tt.scope, tt.child)).Groups[0]
			if len(g.Reasons) > 0 || g.Result == nil {
				t.Fatalf("reasons = %q, result = %v, want a comparison", g.Reasons, g.Result)
			}
			got := g.Sides[1]
			var tokens int
			if got.Tokens != nil {
				tokens = *got.Tokens
			}
			if tokens != tt.tokens || got.Successes != 1 || got.MeanMillis == nil || *got.MeanMillis != 1500 {
				t.Errorf("after = %+v, tokens %d, want %d with the result kept", got, tokens, tt.tokens)
			}
		})
	}

	t.Run("documented example", func(t *testing.T) {
		t.Parallel()
		out, err := runStudy("testdata/study/delegation.json")
		if err != nil {
			t.Fatalf("runStudy: %v", err)
		}
		g := out.Groups[0]
		direct, delegated := g.Sides[0], g.Sides[1]
		if len(g.Reasons) > 0 || direct.Tokens == nil || *direct.Tokens != 300 || delegated.Tokens != nil ||
			delegated.TokensReason != "unknown child session usage in fetch#2" {
			t.Errorf("reasons = %q, direct = %+v, delegated = %+v", g.Reasons, direct, delegated)
		}
	})

	for _, tt := range []struct{ name, trace string }{
		{"no agent call", `{"type":"result"}` + "\n"},
		{"agent call failed", agentTrace(true) + `{"type":"result"}` + "\n"},
		{"trace truncated", agentTrace(false)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := delegation(t, usageIncluded, nil)
			writeFile(t, filepath.Join(dir, "traces/delegated-2.jsonl"), tt.trace)
			g := studyOf(t, dir).Groups[0]
			if want := []string{"fetch#2: delegation not confirmed by the after trace"}; !slices.Equal(g.Rejected, want) {
				t.Errorf("rejected = %q, want %q", g.Rejected, want)
			}
			if g.Result == nil || g.Result.Pairs != 1 {
				t.Errorf("result = %+v, want only the delegated pair", g.Result)
			}
		})
	}

	t.Run("budgets differ", func(t *testing.T) {
		t.Parallel()
		dir := delegation(t, usageIncluded, nil)
		editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) {
			object(firstGroup(d)["after"])["contract"] = map[string]any{"budget": "2 USD", "permissions": "edit", "acceptance": "hidden tests"}
		})
		g := studyOf(t, dir).Groups[0]
		if g.Result != nil || !slices.Contains(g.Reasons, "both sides need the same budget, permissions and acceptance") {
			t.Errorf("reasons = %q, result = %v, want rejection", g.Reasons, g.Result)
		}
	})

	t.Run("rule mode refuses it", func(t *testing.T) {
		t.Parallel()
		dir := studyCopy(t)
		editJSON(t, filepath.Join(dir, "after.json"), func(d map[string]any) { d["delegate"] = true })
		if g := studyOf(t, dir).Groups[0]; !slices.Contains(g.Reasons, "different delegation") {
			t.Errorf("reasons = %q, want different delegation", g.Reasons)
		}
	})
}

func TestDelegateTools(t *testing.T) {
	t.Parallel()
	o := options{corpus: corpusImplement}
	if got, want := runTools(o, true), sessionTools(corpusImplement, true, false); got != want {
		t.Errorf("default tools = %q, want %q", got, want)
	}
	o.delegate = true
	if got := runTools(o, false); got != "Read,Glob,Grep,Edit,Write,Agent" {
		t.Errorf("-delegate tools = %q", got)
	}
}

func TestStudyEvidence(t *testing.T) {
	t.Parallel()
	dir := studyCopy(t)
	evidence := func(client, check, proof string) {
		editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) {
			d["evidence"] = []any{map[string]any{"client": client, "client_version": "1", "check": check, "status": "fail", "task": "fetch", "proof": proof}}
		})
	}
	evidence("cursor", "selection", "session log 1")
	if got := studyOf(t, dir).Matrix["cursor"]; got["selection"].Status != "fail" || got["result"].Status != "unverified" {
		t.Errorf("cursor matrix = %+v", got)
	}
	evidence("cursor", "selection", "")
	if _, err := runStudy(filepath.Join(dir, "experiment.json")); err == nil {
		t.Error("evidence without proof accepted")
	}
}

func TestStudyTraceEvidence(t *testing.T) {
	t.Parallel()
	const (
		skill = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"s","name":"Skill","input":{"skill":"golang-skills:go-http"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"s"}]}}
`
		read = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"r","name":"Read","input":{"file_path":"/p/skills/go-http/SKILL.md"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"r"}]}}
`
		start = `{"type":"system","subtype":"init"}` + "\n"
		end   = `{"type":"result"}` + "\n"
	)
	hook := func(event, output string) string {
		return fmt.Sprintf(`{"type":"system","subtype":"hook_response",%s,"output":%q}`+"\n", event, output)
	}
	for _, tt := range []struct {
		name, trace                 string
		selection, execution, state string
	}{
		{"skill call", skill + end, "automatic", "missed", "complete"},
		{"session start by event", hook(`"hook_event":"SessionStart"`, "see ../go-http/SKILL.md") + skill + end, "automatic", "missed", "complete"},
		{"session start by name", hook(`"hook_name":"SessionStart:startup"`, "see go-http") + skill + end, "automatic", "missed", "complete"},
		{"hook names a longer skill", hook(`"hook_event":"PreToolUse"`, "load go-http-client") + skill + end, "automatic", "missed", "complete"},
		{"hook names the skill", hook(`"hook_event":"PreToolUse"`, "load golang-skills:go-http.") + skill + end, "hook_recommended", "missed", "complete"},
		{"file read only", read + end, "read_directly", "missed", "complete"},
		{"file read before skill call", read + skill + end, "automatic", "missed", "complete"},
		{"second turn truncated", start + skill + end + start + read, "automatic", "unknown", "partial"},
		{"second turn truncated at start", start + skill + end + start, "automatic", "unknown", "partial"},
		{"both turns finished", start + skill + end + start + read + end, "automatic", "missed", "complete"},
		{"system event after the result", skill + end + hook(`"hook_event":"SessionEnd"`, ""), "automatic", "missed", "complete"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := studyCopy(t)
			writeFile(t, filepath.Join(dir, "traces/after-1.jsonl"), tt.trace)
			got := studyOf(t, dir).Groups[0].Attempts[2]
			if got.Selection != tt.selection || got.Loaded != "confirmed" || got.Execution != tt.execution || got.Trace != tt.state {
				t.Errorf("attempt = %+v, want selection %q, loaded, execution %q, trace %q", got, tt.selection, tt.execution, tt.state)
			}
		})
	}
}

func TestStudyRuleNames(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, do, before, task string
		wantErr                string // порожній — опис прийнято
	}{
		{"unknown action", "check:gotest", "", "fetch", `unknown action "check:gotest"`},
		{"unknown before", "check:go_test", "edit:golang", "fetch", `unknown action "edit:golang"`},
		{"skill without go prefix", "skill_load:http", "", "fetch", `unknown action "skill_load:http"`},
		{"unknown task", "check:go_test", "edit:go", "fetchh", `applies_to task "fetchh" is in no report`},
		{"check without before", "check:lint", "", "fetch", ""},
		{"skill load before a test edit", "skill_load:go-http", "edit:go_test", "fetch", ""},
		{"delegation before a read", "delegate:agent", "read:go", "fetch", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := studyCopy(t)
			path := filepath.Join(dir, "experiment.json")
			editJSON(t, path, func(d map[string]any) {
				rule := object(d["rule"])
				rule["action"] = map[string]any{"do": tt.do, "before": tt.before}
				rule["applies_to"] = []any{tt.task}
			})
			_, err := runStudy(path)
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("runStudy error = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("runStudy error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestStudyHarnessFailureIsNotModelFailure(t *testing.T) {
	t.Parallel()
	dir := studyCopy(t)
	if got := studyOf(t, dir).Groups[0].Diverge; len(got) == 0 {
		t.Fatal("the example has no divergence to suppress")
	}
	editJSON(t, filepath.Join(dir, "before.json"), func(d map[string]any) { run0(d, 0)["harness_failure"] = true })
	if got := studyOf(t, dir).Groups[0].Diverge; len(got) != 0 {
		t.Errorf("divergences = %+v, want none from a harness failure", got)
	}
}

// Збій стенда не є спостереженням клієнта, тож клітинки лишаються порожніми.
func TestStudyHarnessFailureIsNotClientEvidence(t *testing.T) {
	t.Parallel()
	dir := studyCopy(t)
	editJSON(t, filepath.Join(dir, "after.json"), func(d map[string]any) {
		for i := range 2 {
			run0(d, i)["harness_failure"] = true
		}
	})
	for check, cell := range studyOf(t, dir).Matrix["claude-code"] {
		if cell.Status != "unverified" {
			t.Errorf("%s = %+v, want unverified", check, cell)
		}
	}
}

func TestStudyFailedActions(t *testing.T) {
	t.Parallel()
	call := func(id, tool, input, result string) string {
		return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":%q,"name":%q,"input":%s}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":%q,%s}]}}
`, id, tool, input, id, result)
	}
	const (
		skill   = `{"skill":"go-http"}`
		file    = `{"file_path":"/work/a.go"}`
		command = `{"command":"go test ./..."}`
		ok      = `"is_error":false`
		blocked = `"is_error":true,"content":"PreToolUse:Edit hook error: [x]: load go-http"`
		red     = `"is_error":true,"content":"Exit code 1\nFAIL"`
		redText = `"is_error":true,"content":[{"type":"text","text":"Exit code 1\nFAIL"}]`
	)
	for _, tt := range []struct {
		name, do, trace, want string
	}{
		{"echo is not a check", "check:go_test", call("1", "Bash", `{"command":"echo go test"}`, ok) + call("2", "Edit", file, ok), "missed"},
		{"missing later action", "check:go_test", call("1", "Bash", command, ok), "missed"},
		{"failed read", "read:go", call("1", "Read", file, red) + call("2", "Edit", file, ok), "missed"},
		{"failed skill load", "skill_load:go-http", call("1", "Skill", skill, blocked), "missed"},
		{"blocked edit before the load", "skill_load:go-http", call("1", "Edit", file, blocked) + call("2", "Skill", skill, ok) + call("3", "Edit", file, ok), "performed"},
		{"load after an edit", "skill_load:go-http", call("1", "Edit", file, ok) + call("2", "Skill", skill, ok), "missed"},
		{"failed load, then a load after the edit", "skill_load:go-http", call("1", "Skill", skill, blocked) + call("2", "Edit", file, ok) + call("3", "Skill", skill, ok), "missed"},
		{"red test ran", "check:go_test", call("1", "Bash", command, red) + call("2", "Edit", file, ok), "performed"},
		{"red test ran, text blocks", "check:go_test", call("1", "Bash", command, redText) + call("2", "Edit", file, ok), "performed"},
		{"refused test", "check:go_test", call("1", "Bash", command, blocked) + call("2", "Edit", file, ok), "missed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := studyCopy(t)
			editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) {
				object(d["rule"])["action"] = map[string]any{"do": tt.do, "before": "edit:go"}
			})
			writeFile(t, filepath.Join(dir, "traces/after-1.jsonl"), tt.trace+`{"type":"result"}`+"\n")
			if got := studyOf(t, dir).Groups[0].Attempts[2]; got.Execution != tt.want || got.Trace != "complete" {
				t.Errorf("execution = %q, trace %q, want %q in a complete trace", got.Execution, got.Trace, tt.want)
			}
		})
	}
}

func TestStudyRemediation(t *testing.T) {
	t.Parallel()
	dir := studyCopy(t)
	for _, side := range []string{"before", "after"} {
		editJSON(t, filepath.Join(dir, side+".json"), func(d map[string]any) {
			d["corpus"], d["remediate"] = "review", true
			for i := range 2 {
				r := run0(d, i)
				r["golden"] = false
				r["remediation"] = map[string]any{"total": 1, "fixed": 1, "regression": side == "before"}
			}
		})
	}
	g := studyOf(t, dir).Groups[0]
	if g.Result == nil || g.Result.Improved != 2 || g.Sides[1].Successes != 2 {
		t.Fatalf("result = %+v, sides = %+v", g.Result, g.Sides)
	}
	editJSON(t, filepath.Join(dir, "after.json"), func(d map[string]any) {
		run0(d, 0)["remediation"] = map[string]any{"total": 0, "fixed": 0}
		run0(d, 1)["remediation"] = map[string]any{"total": 2, "fixed": 1}
	})
	g = studyOf(t, dir).Groups[0]
	if len(g.Rejected) != 1 || g.Result == nil || g.Result.BothFailed != 1 || g.Sides[1].Runs != 1 {
		t.Errorf("rejected = %v, result = %+v", g.Rejected, g.Result)
	}
}

func TestStudyIneligibleEvidence(t *testing.T) {
	t.Parallel()
	for _, why := range []string{"snapshot", "prompt", "harness"} {
		t.Run(why, func(t *testing.T) {
			t.Parallel()
			dir := studyCopy(t)
			editJSON(t, filepath.Join(dir, "before.json"), func(d map[string]any) {
				for i := range 2 {
					r := run0(d, i)
					r["golden"] = false
					switch why {
					case "prompt":
						r["fixture_prompt"] = "different"
					case "harness":
						r["harness_failure"] = true
					case "snapshot":
						object(d["arms"].([]any)[0])["sha256"] = "wrong"
					}
					steps(t, filepath.Join(dir, fmt.Sprintf("traces/before-%d.jsonl", i+1)), true, "edit")
					steps(t, filepath.Join(dir, fmt.Sprintf("traces/after-%d.jsonl", i+1)), true, "readtest", "edit")
				}
			})
			out := studyOf(t, dir)
			if g := out.Groups[0]; g.Result != nil || len(g.Diverge) > 0 || len(out.Hypotheses) > 0 {
				t.Errorf("result=%+v divergences=%v hypotheses=%v", g.Result, g.Diverge, out.Hypotheses)
			}
		})
	}
}

func TestStudyDirectTrace(t *testing.T) {
	t.Parallel()
	dir := delegation(t, usageIncluded, nil)
	writeFile(t, filepath.Join(dir, "traces/before-1.jsonl"), agentTrace(false)+`{"type":"result"}`)
	g := studyOf(t, dir).Groups[0]
	if len(g.Rejected) != 1 || g.Result == nil || g.Result.Pairs != 1 {
		t.Errorf("rejected = %v, result = %+v", g.Rejected, g.Result)
	}
}

func TestStudyFailedChain(t *testing.T) {
	t.Parallel()
	dir := studyCopy(t)
	writeFile(t, filepath.Join(dir, "traces/after-1.jsonl"), `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","id":"1","input":{"command":"go vet ./... && go test ./..."}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"1","is_error":true,"content":"Exit code 1"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Edit","id":"2","input":{"file_path":"fetch.go"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"2"}]}}
{"type":"result"}`)
	if got := studyOf(t, dir).Groups[0].Attempts[2].Execution; got != "unknown" {
		t.Errorf("execution = %q, cannot prove the second command ran", got)
	}
}

func TestStudyCheckOrder(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ command, want string }{
		{"go vet ./... && go test ./...", "performed"},
		{"rtk go vet ./...; rtk go test ./...", "performed"},
		{"echo go vet && go test ./...", "missed"},
		{"exit 0; go vet; go test", "unknown"},
		{"go vet | go test", "unknown"},
		{"go test ./...; go vet ./...", "missed"},
		{"echo 'go vet'; go test ./...", "missed"},
		{"go test ./... # go vet", "missed"},
		{"go vetting; go test ./...", "missed"},
	} {
		t.Run(tt.command, func(t *testing.T) {
			t.Parallel()
			dir := studyCopy(t)
			editJSON(t, filepath.Join(dir, "experiment.json"), func(d map[string]any) {
				object(d["rule"])["action"] = map[string]any{"do": "check:go_vet", "before": "check:go_test"}
			})
			writeFile(t, filepath.Join(dir, "traces/after-1.jsonl"), fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","id":"1","input":{"command":%q}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"1"}]}}
{"type":"result"}`, tt.command))
			if got := studyOf(t, dir).Groups[0].Attempts[2].Execution; got != tt.want {
				t.Errorf("execution=%s, want %s", got, tt.want)
			}
		})
	}
}
