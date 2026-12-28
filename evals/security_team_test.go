package evals_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const auditSchemaPath = "skills/go-security/assets/audit-contracts.schema.json"

// securityTeam — склад агентів безпеки плагіна: модель за складністю задачі,
// право запису і reference, що володіє методом агента. Агент, якого тут
// немає, не проходить TestSecurityTeam.
type securityAgent struct {
	name   string
	model  string
	writes bool
	owner  string
}

var securityTeam = []securityAgent{
	{"go-security-auditor", "opus", false, "AUDIT.md"},
	{"go-security-mapper", "sonnet", false, "ORCHESTRATION.md"},
	{"go-security-validator", "opus", false, "VALIDATION.md"},
	{"go-security-attack-path", "opus", false, "ATTACK-PATHS.md"},
	{"go-business-logic-auditor", "opus", false, "BUSINESS-LOGIC.md"},
	{"go-supply-chain-auditor", "sonnet", false, "SUPPLY-CHAIN.md"},
	{"go-security-judge", "opus", false, "REMEDIATION.md"},
	{"go-security-test-engineer", "sonnet", true, "REMEDIATION.md"},
	{"go-security-remediator", "opus", true, "REMEDIATION.md"},
}

// silentAgents — субагенти, для яких SubagentStart мовчить: вони не пишуть
// Go. Агенти плагіна йдуть в обох формах імені, бо встановлений плагін
// називає їх "golang-skills:<name>".
func silentAgents() []string {
	names := []string{"go-verify", "golang-skills:go-verify", "Explore", "claude-code-guide", "statusline-setup"}
	for _, agent := range securityTeam {
		if !agent.writes {
			names = append(names, agent.name, "golang-skills:"+agent.name)
		}
	}
	return names
}

// notedAgents — субагенти, які мусять почути routing-нотатку й ladder:
// хостові, що пишуть код, і агенти безпеки з правом запису.
func notedAgents() []string {
	names := []string{"general-purpose", "Plan"}
	for _, agent := range securityTeam {
		if agent.writes {
			names = append(names, agent.name, "golang-skills:"+agent.name)
		}
	}
	return names
}

// TestSecurityTeam фіксує контракт кожного агента безпеки: модель із таблиці,
// набір інструментів за правом запису, явний тригер в описі, посилання на
// reference-власника і відсутність копій методу в тілі.
func TestSecurityTeam(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)

	onDisk, err := filepath.Glob(filepath.Join(root, "agents", "go-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range onDisk {
		name := strings.TrimSuffix(filepath.Base(path), ".md")
		known := slices.ContainsFunc(securityTeam, func(a securityAgent) bool { return a.name == name })
		if name != "go-verify" && !known {
			t.Errorf("agents/%s.md is not in the securityTeam table: add its model, write capability, and owner", name)
		}
	}

	// Рядок таблиці статусів чи сімейств або текст правила рішення в агенті
	// був би другим власником того, чим володіють references.
	restated := regexp.MustCompile("(?m)^\\| `(verified|plausible|rejected|not-reachable|hardening|pending|reviewed|partial|blocked|not-applicable|AUTHN|AUTHZ|INJECT|SECRETS|PROTOCOL|CONCURRENCY|LOGIC|RESOURCES|SUPPLY|NEW|EXISTING|FIXED|REGRESSED|ACCEPTED_RISK|NOT_RECHECKED)` \\|")
	for _, agent := range securityTeam {
		t.Run(agent.name, func(t *testing.T) {
			t.Parallel()
			content, err := os.ReadFile(filepath.Join(root, "agents", agent.name+".md"))
			if err != nil {
				t.Fatalf("read agent: %v", err)
			}
			fm, body, ok := splitFrontmatter(content)
			if !ok {
				t.Fatalf("agents/%s.md has no frontmatter", agent.name)
			}
			name, desc, _ := parseFrontmatter(content)
			if name != agent.name {
				t.Errorf("agent name = %q, want %q", name, agent.name)
			}
			var model string
			var tools []string
			for line := range strings.SplitSeq(fm, "\n") {
				line = strings.TrimSpace(line)
				if after, found := strings.CutPrefix(line, "model:"); found {
					model = strings.TrimSpace(after)
				}
				if after, found := strings.CutPrefix(line, "tools:"); found {
					for tool := range strings.SplitSeq(after, ",") {
						tools = append(tools, strings.TrimSpace(tool))
					}
				}
			}
			if model != agent.model {
				t.Errorf("%s: model = %q, want %q", agent.name, model, agent.model)
			}
			wantTools := []string{"Read", "Grep", "Glob", "Bash", "Skill"}
			if agent.writes {
				wantTools = append(wantTools, "Edit", "Write")
			}
			for _, tool := range tools {
				if !slices.Contains(wantTools, tool) {
					t.Errorf("%s: tools include %s; want only %v (a read-only agent has no editing tool, and no agent starts another)", agent.name, tool, wantTools)
				}
			}
			for _, tool := range wantTools {
				if !slices.Contains(tools, tool) {
					t.Errorf("%s: tools lack %s", agent.name, tool)
				}
			}

			// Явний запуск: агент не претендує на звичайне рев'ю чи gate.
			for _, want := range []string{"explicit", "names this agent", "go-code-review"} {
				if !strings.Contains(desc, want) {
					t.Errorf("%s: description lacks %q: %s", agent.name, want, desc)
				}
			}
			for _, want := range []string{"`go-security` skill", "](../skills/go-security/references/" + agent.owner + ")", "say so and stop"} {
				if !strings.Contains(body, want) {
					t.Errorf("%s: body lacks %q", agent.name, want)
				}
			}
			if m := restated.FindString(body); m != "" {
				t.Errorf("%s restates a table row %q; its reference owns it", agent.name, m)
			}
			for _, copied := range []string{"The coordinator decides the status from the votes", `"$defs"`, "## Coverage Ledger", "`completion`: `COMPLETE` only when"} {
				if strings.Contains(body, copied) {
					t.Errorf("%s copies %q from its owner", agent.name, copied)
				}
			}
		})
	}
}

// TestAuditContractsSchema тримає схему контрактів у двох межах: лише ті
// ключові слова, які audit-store справді перевіряє, і переліки, що збігаються
// з таблицями references-власників. Розбіжність означала б, що запис,
// правильний за текстом методу, сховище відхилить, або навпаки.
func TestAuditContractsSchema(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	var schema struct {
		Defs map[string]map[string]any `json:"$defs"`
	}
	readJSON(t, filepath.Join(root, filepath.FromSlash(auditSchemaPath)), &schema)

	t.Run("RecordKinds", func(t *testing.T) {
		t.Parallel()
		for _, kind := range []string{
			"task", "inventory", "graph", "ledger-row", "candidate", "vote", "finding",
			"tool-run", "test-run", "attack-path", "review-request", "remediation", "baseline-entry",
		} {
			if schema.Defs[kind] == nil {
				t.Errorf("schema has no $defs/%s", kind)
			}
		}
	})

	t.Run("SupportedKeywordsOnly", func(t *testing.T) {
		t.Parallel()
		supported := []string{"type", "required", "properties", "additionalProperties", "enum", "items", "$ref", "pattern", "minLength", "title", "description"}
		var walk func(node map[string]any, at string)
		walk = func(node map[string]any, at string) {
			for key, value := range node {
				if !slices.Contains(supported, key) {
					t.Errorf("%s uses %q; audit-store checks only %v", at, key, supported)
				}
				switch key {
				case "items":
					if sub, ok := value.(map[string]any); ok {
						walk(sub, at+"/items")
					}
				case "properties":
					props, _ := value.(map[string]any)
					for name, prop := range props {
						if sub, ok := prop.(map[string]any); ok {
							walk(sub, at+"/"+name)
						}
					}
				case "additionalProperties":
					if value != false {
						t.Errorf("%s: additionalProperties = %v, want false", at, value)
					}
				}
			}
		}
		for name, def := range schema.Defs {
			walk(def, "$defs/"+name)
		}
	})

	t.Run("EnumsMatchOwners", func(t *testing.T) {
		t.Parallel()
		refs := filepath.Join(root, "skills", "go-security", "references")
		enumOf := func(node any) []string {
			object, _ := node.(map[string]any)
			values, _ := object["enum"].([]any)
			var out []string
			for _, v := range values {
				out = append(out, v.(string))
			}
			return out
		}
		taskProps, _ := schema.Defs["task"]["properties"].(map[string]any)
		remediationProps, _ := schema.Defs["remediation"]["properties"].(map[string]any)
		reviewProps, _ := schema.Defs["review-request"]["properties"].(map[string]any)
		for _, tc := range []struct {
			name    string
			enum    []string
			file    string
			heading string
		}{
			{"family", enumOf(schema.Defs["family"]), "AUDIT.md", "Scan"},
			{"ledger-status", enumOf(schema.Defs["ledger-status"]), "AUDIT.md", "Coverage ledger"},
			{"candidate-status", enumOf(schema.Defs["candidate-status"]), "VALIDATION.md", "Candidate statuses"},
			{"evidence-level", enumOf(schema.Defs["evidence-level"]), "VALIDATION.md", "Evidence level"},
			{"task focus", enumOf(taskProps["focus"]), "VALIDATION.md", "Focus"},
			{"baseline-state", enumOf(schema.Defs["baseline-state"]), "ORCHESTRATION.md", "Fingerprints and baseline"},
			{"remediation state", enumOf(remediationProps["state"]), "REMEDIATION.md", "States"},
			{"review-request kind", enumOf(reviewProps["kind"]), "REMEDIATION.md", "Judging the work"},
		} {
			want := tableKeys(t, readFile(t, filepath.Join(refs, tc.file)), tc.heading)
			if len(want) == 0 {
				t.Errorf("%s: no table rows under %q in %s", tc.name, tc.heading, tc.file)
				continue
			}
			for _, value := range want {
				if !slices.Contains(tc.enum, value) {
					t.Errorf("%s: %s lists %q under %q, the schema enum %v does not", tc.name, tc.file, value, tc.heading, tc.enum)
				}
			}
			for _, value := range tc.enum {
				if !slices.Contains(want, value) {
					t.Errorf("%s: the schema enum has %q, %s lists %v under %q", tc.name, value, tc.file, want, tc.heading)
				}
			}
		}
	})
}

// Скрипти сховища й карти постачаються як Go-джерела поруч з обгортками;
// їхні unit-тести йдуть як пакет command-line-arguments, без модуля.
func TestSecurityScriptUnitTests(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(repoRoot(t), "skills", "go-security", "scripts")
	for _, args := range [][]string{
		{"vet", "./audit-store.go", "./audit-store_test.go"},
		{"test", "-count=1", "./audit-store.go", "./audit-store_test.go"},
		{"vet", "./security-map.go"},
	} {
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
}

// tableKeys повертає значення першої колонки в бектиках із таблиць розділу
// "## heading".
func tableKeys(t *testing.T, doc, heading string) []string {
	t.Helper()
	_, section, ok := strings.Cut(doc, "\n## "+heading+"\n")
	if !ok {
		t.Fatalf("no section %q", heading)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	var keys []string
	for _, m := range regexp.MustCompile("(?m)^\\| `([^`]+)` \\|").FindAllStringSubmatch(section, -1) {
		keys = append(keys, m[1])
	}
	return keys
}

// testAuditStore — функціональні підтести audit-store.sh на фікстурах
// evals/fixtures/security; їх запускає TestScriptFunctional/AuditStore.
func testAuditStore(t *testing.T, script, fixtures string) {
	clean := filepath.Join(fixtures, "security", "clean")
	violations := filepath.Join(fixtures, "security", "violations")
	target := filepath.Join(clean, "target")

	type statusOut struct {
		Completion string `json:"completion"`
		Coverage   struct {
			Reviewed      int      `json:"reviewed"`
			NotApplicable int      `json:"not_applicable"`
			Denominator   int      `json:"denominator"`
			Ratio         *float64 `json:"ratio"`
		} `json:"coverage"`
		Candidates struct {
			Decided   int `json:"decided"`
			Undecided int `json:"undecided"`
		} `json:"candidates"`
		CoverageReview string `json:"coverage_review"`
		Reasons        []struct {
			Code   string `json:"code"`
			Ref    string `json:"ref"`
			Detail string `json:"detail"`
		} `json:"reasons"`
		Total     int  `json:"total"`
		Truncated bool `json:"truncated"`
	}
	type addOut struct {
		Valid  bool `json:"valid"`
		Stored int  `json:"stored"`
		Errors []struct {
			Field string `json:"field"`
		} `json:"errors"`
	}
	run := func(t *testing.T, wantExit int, into any, args ...string) {
		t.Helper()
		out := runCommandStdout(t, wantExit, "bash", append([]string{script}, args...)...)
		if into == nil {
			return
		}
		if err := json.Unmarshal(out, into); err != nil {
			t.Fatalf("audit-store.sh %s: output is not the JSON contract: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	newStore := func(t *testing.T, tree string) string {
		t.Helper()
		store := filepath.Join(t.TempDir(), "run")
		run(t, 0, nil, "init", "--target", tree, "--store", store)
		return store
	}

	t.Run("CompleteRun", func(t *testing.T) {
		t.Parallel()
		store := filepath.Join(t.TempDir(), "run")
		var created struct {
			Store    string `json:"store"`
			Snapshot struct {
				Modules []string `json:"modules"`
				Mode    string   `json:"mode"`
			} `json:"snapshot"`
		}
		run(t, 0, &created, "init", "--target", target, "--store", store, "--mode", "deep", "--json")
		if !slices.Equal(created.Snapshot.Modules, []string{"example.com/ledger"}) || created.Snapshot.Mode != "deep" {
			t.Errorf("init snapshot = %+v, want module example.com/ledger in mode deep", created.Snapshot)
		}
		for _, rec := range [][2]string{
			{"inventory", "inventory.json"}, {"review-request", "review.json"}, {"ledger-row", "ledger.json"},
			{"candidate", "candidates.json"}, {"vote", "votes.json"}, {"candidate", "decisions.json"},
			{"finding", "finding.json"}, {"tool-run", "tool-run.json"},
		} {
			var added addOut
			run(t, 0, &added, "add", "--store", store, "--kind", rec[0], "--json", filepath.Join(clean, rec[1]))
			if !added.Valid || added.Stored == 0 {
				t.Errorf("add %s %s = %+v, want a stored record", rec[0], rec[1], added)
			}
		}
		var status statusOut
		run(t, 0, &status, "status", "--store", store, "--json")
		if status.Completion != "COMPLETE" || status.CoverageReview != "closed" || status.Total != 0 {
			t.Errorf("status = %+v, want COMPLETE with a closed coverage review and no reasons", status)
		}
		// Рядок pending замінено пізнішим reviewed; not-applicable поза знаменником.
		c := status.Coverage
		if c.Reviewed != 2 || c.Denominator != 2 || c.NotApplicable != 1 || c.Ratio == nil || *c.Ratio != 1 {
			t.Errorf("coverage = %+v, want 2/2 with 1 not-applicable", c)
		}
		if status.Candidates.Decided != 2 || status.Candidates.Undecided != 0 {
			t.Errorf("candidates = %+v, want 2 decided", status.Candidates)
		}

		var printed struct {
			Fingerprint string `json:"fingerprint"`
		}
		run(t, 0, &printed, "fingerprint", "--json", "--module", "example.com/ledger", "--symbol", "main.getInvoice",
			"--mechanism", "missing-object-authorization", "--control", "object-authorization", "--resource", "invoice")
		findings := readFile(t, filepath.Join(store, "findings.jsonl"))
		if printed.Fingerprint == "" || !strings.Contains(findings, `"fingerprint":"`+printed.Fingerprint+`"`) {
			t.Errorf("stored finding lacks the computed fingerprint %q:\n%s", printed.Fingerprint, findings)
		}
		if _, err := os.Stat(filepath.Join(store, "validations", "C1.jsonl")); err != nil {
			t.Errorf("votes on C1 were not stored: %v", err)
		}
	})

	t.Run("InvalidRecordIsNotStored", func(t *testing.T) {
		t.Parallel()
		store := newStore(t, target)
		for _, tc := range []struct{ kind, file, field, stored string }{
			{"candidate", "candidate-no-sink.json", "/sink", "candidates.jsonl"},
			{"vote", "vote-refute-no-anchor.json", "/control_anchor", filepath.Join("validations", "C1.jsonl")},
		} {
			var added addOut
			run(t, 1, &added, "add", "--store", store, "--kind", tc.kind, "--json", filepath.Join(violations, tc.file))
			if added.Valid || len(added.Errors) != 1 || added.Errors[0].Field != tc.field {
				t.Errorf("add %s = %+v, want one error on %s", tc.file, added, tc.field)
			}
			if _, err := os.Stat(filepath.Join(store, tc.stored)); err == nil {
				t.Errorf("invalid %s reached the store as %s", tc.kind, tc.stored)
			}
		}
		// Невідомий вид запису — помилка використання, а не знахідка.
		run(t, 2, nil, "add", "--store", store, "--kind", "verdict", filepath.Join(clean, "finding.json"))
	})

	// Паралельні воркери нумерують кандидатів самі: чужий C1 не має тихо
	// замінити вже збереженого.
	t.Run("CandidateIDBelongsToOneCandidate", func(t *testing.T) {
		t.Parallel()
		store := newStore(t, target)
		record := func(family, module string, line int, extra string) string {
			return fmt.Sprintf(`{"id":"C1","family":%q,"claim":"c","module":%q,"caller":"client","source":{"file":"a.go","line":1},"sink":{"file":"a.go","line":%d,"symbol":"a.Read"},"missing_control":"m","resource":"r","entries":["E1"]%s}`, family, module, line, extra)
		}
		add := func(t *testing.T, wantExit int, body string) addOut {
			t.Helper()
			path := filepath.Join(t.TempDir(), "record.json")
			writeFile(t, path, body)
			var added addOut
			run(t, wantExit, &added, "add", "--store", store, "--kind", "candidate", "--json", path)
			return added
		}
		first := record("AUTHZ", "example.com/a", 9, "")
		if got := add(t, 1, "["+first+","+record("INJECT", "example.com/a", 9, "")+"]"); got.Stored != 0 {
			t.Errorf("a batch with two candidates C1 stored %d records, want 0", got.Stored)
		}
		add(t, 0, first)
		for name, other := range map[string]string{
			"family": record("INJECT", "example.com/a", 9, ""),
			"module": record("AUTHZ", "example.com/b", 9, ""),
			"sink":   record("AUTHZ", "example.com/a", 10, ""),
			"symbol": strings.Replace(first, "a.Read", "a.Write", 1),
		} {
			got := add(t, 1, other)
			if len(got.Errors) != 1 || got.Errors[0].Field != "/id" {
				t.Errorf("another candidate C1 with a different %s = %+v, want one error on /id", name, got)
			}
		}
		add(t, 0, record("AUTHZ", "example.com/a", 9, `,"status":"rejected"`))
		var status statusOut
		run(t, 1, &status, "status", "--store", store, "--json")
		if status.Candidates.Decided != 1 || status.Candidates.Undecided != 0 {
			t.Errorf("candidates after the decision = %+v, want one decided", status.Candidates)
		}
	})

	t.Run("HardeningCandidateHasFingerprint", func(t *testing.T) {
		t.Parallel()
		store := newStore(t, target)
		const base = `{"id":"C1","family":"PROTOCOL","claim":"the cookie has no SameSite","module":"example.com/ledger","caller":"client","source":{"file":"main.go","line":1},"sink":{"file":"main.go","line":2},"missing_control":"SameSite on the session cookie","resource":"session","entries":["E1"],"status":"hardening"`
		const vocabulary = `,"affected_symbol":"main.login","vulnerability_mechanism":"csrf","protected_resource":"session"`
		path := filepath.Join(t.TempDir(), "record.json")
		add := func(t *testing.T, wantExit int, body string) addOut {
			t.Helper()
			writeFile(t, path, body)
			var added addOut
			run(t, wantExit, &added, "add", "--store", store, "--kind", "candidate", "--json", path)
			return added
		}
		if got := add(t, 1, base+vocabulary+"}"); len(got.Errors) != 1 || got.Errors[0].Field != "/violated_control" {
			t.Errorf("hardening without violated_control = %+v, want one error on /violated_control", got)
		}
		full := base + vocabulary + `,"violated_control":"csrf-protection"`
		if got := add(t, 1, full+`,"fingerprint":"0000000000000000"}`); len(got.Errors) != 1 || got.Errors[0].Field != "/fingerprint" {
			t.Errorf("hardening with a wrong fingerprint = %+v, want one error on /fingerprint", got)
		}
		add(t, 0, full+"}")
		var printed struct {
			Fingerprint string `json:"fingerprint"`
		}
		run(t, 0, &printed, "fingerprint", "--json", "--module", "example.com/ledger", "--symbol", "main.login",
			"--mechanism", "csrf", "--control", "csrf-protection", "--resource", "session")
		if stored := readFile(t, filepath.Join(store, "candidates.jsonl")); printed.Fingerprint == "" || !strings.Contains(stored, `"fingerprint":"`+printed.Fingerprint+`"`) {
			t.Errorf("stored hardening item lacks the fingerprint %q:\n%s", printed.Fingerprint, stored)
		}
	})

	t.Run("PartialRowBlocksComplete", func(t *testing.T) {
		t.Parallel()
		store := newStore(t, target)
		run(t, 0, nil, "add", "--store", store, "--kind", "review-request", filepath.Join(clean, "review.json"))
		run(t, 0, nil, "add", "--store", store, "--kind", "ledger-row", filepath.Join(violations, "ledger-partial.json"))
		var status statusOut
		run(t, 1, &status, "status", "--store", store, "--json")
		if status.Completion != "INCOMPLETE" || status.Total != 1 || len(status.Reasons) != 1 {
			t.Fatalf("status = %+v, want INCOMPLETE for the one partial row", status)
		}
		if r := status.Reasons[0]; r.Code != "ledger-partial" || !strings.Contains(r.Detail, "batch export") || !strings.Contains(r.Ref, "E1 AUTHZ") {
			t.Errorf("reason = %+v, want ledger-partial naming the row and what remains", r)
		}
	})

	t.Run("OpenCoverageReviewBlocksComplete", func(t *testing.T) {
		t.Parallel()
		store := newStore(t, target)
		run(t, 0, nil, "add", "--store", store, "--kind", "ledger-row", filepath.Join(clean, "ledger.json"))
		var status statusOut
		run(t, 1, &status, "status", "--store", store, "--json", "--limit", "1")
		if status.Completion != "INCOMPLETE" || status.CoverageReview != "open" || status.Reasons[0].Code != "coverage-review-open" {
			t.Errorf("status = %+v, want INCOMPLETE with coverage-review-open", status)
		}
	})

	// Baseline: той самий finding через чотири аудити — новий, виправлений
	// і перевірений, неперевірений, і такий, що повернувся.
	t.Run("Baseline", func(t *testing.T) {
		t.Parallel()
		type diffOut struct {
			Baseline string         `json:"baseline"`
			Counts   map[string]int `json:"counts"`
			Entries  []struct {
				Fingerprint string   `json:"fingerprint"`
				State       string   `json:"state"`
				EntryNames  []string `json:"entry_names"`
				Reason      string   `json:"reason"`
				Date        string   `json:"date"`
			} `json:"entries"`
		}
		audit := func(t *testing.T, ledger, finding, baseline string, wantExit int, extra ...[2]string) diffOut {
			t.Helper()
			store := newStore(t, target)
			run(t, 0, nil, "add", "--store", store, "--kind", "inventory", filepath.Join(clean, "inventory.json"))
			run(t, 0, nil, "add", "--store", store, "--kind", "ledger-row", ledger)
			if finding != "" {
				run(t, 0, nil, "add", "--store", store, "--kind", "finding", finding)
			}
			for _, rec := range extra {
				run(t, 0, nil, "add", "--store", store, "--kind", rec[0], rec[1])
			}
			args := []string{"diff", "--store", store, "--json"}
			if baseline != "" {
				args = append(args, "--baseline", baseline)
			}
			var out diffOut
			run(t, wantExit, &out, args...)
			if len(out.Entries) != 1 {
				t.Fatalf("diff listed %d entries, want the one finding: %+v", len(out.Entries), out)
			}
			if written := readFile(t, out.Baseline); !strings.Contains(written, `"state":"`+out.Entries[0].State+`"`) {
				t.Errorf("%s does not hold the state diff printed (%s):\n%s", out.Baseline, out.Entries[0].State, written)
			}
			return out
		}
		reviewed, pending := filepath.Join(clean, "ledger.json"), filepath.Join(violations, "ledger-pending.json")
		finding := filepath.Join(clean, "finding.json")

		first := audit(t, reviewed, finding, "", 1)
		if e := first.Entries[0]; e.State != "NEW" || !slices.Equal(e.EntryNames, []string{"http GET /invoices/{id}"}) {
			t.Errorf("first audit = %+v, want NEW at the entry named by type and route", e)
		}
		fixed := audit(t, reviewed, "", first.Baseline, 0)
		if fixed.Entries[0].State != "FIXED" {
			t.Errorf("finding gone, every row of its place reviewed: state %s, want FIXED", fixed.Entries[0].State)
		}
		if unchecked := audit(t, pending, "", first.Baseline, 0); unchecked.Entries[0].State != "NOT_RECHECKED" {
			t.Errorf("finding gone, its row still pending: state %s, want NOT_RECHECKED", unchecked.Entries[0].State)
		}
		if back := audit(t, reviewed, finding, fixed.Baseline, 1); back.Entries[0].State != "REGRESSED" {
			t.Errorf("FIXED in the baseline and confirmed again: state %s, want REGRESSED", back.Entries[0].State)
		}
		if still := audit(t, reviewed, finding, first.Baseline, 0); still.Entries[0].State != "EXISTING" {
			t.Errorf("confirmed in both audits: state %s, want EXISTING", still.Entries[0].State)
		}
		accepted := audit(t, reviewed, finding, first.Baseline, 0, [2]string{"baseline-entry", filepath.Join(clean, "accepted-risk.json")})
		if e := accepted.Entries[0]; e.State != "ACCEPTED_RISK" || e.Date != "2026-12-10" || !strings.Contains(e.Reason, "one tenant") {
			t.Errorf("risk the user accepted, confirmed again = %+v, want ACCEPTED_RISK with its reason and date", e)
		}

		// Будь-який стан, крім ACCEPTED_RISK, рахує diff: вручну його не записати.
		store := newStore(t, target)
		var added addOut
		run(t, 1, &added, "add", "--store", store, "--kind", "baseline-entry", "--json", filepath.Join(violations, "baseline-fixed-by-hand.json"))
		if len(added.Errors) != 1 || added.Errors[0].Field != "/state" {
			t.Errorf("FIXED recorded by hand = %+v, want one error on /state", added)
		}
		run(t, 2, nil, "diff", "--store", store, "--baseline", filepath.Join(violations, "missing.jsonl"))
	})

	t.Run("StoreInsideTreeIsRefused", func(t *testing.T) {
		t.Parallel()
		tree := t.TempDir()
		copyTree(t, target, tree)
		inside := filepath.Join(tree, ".audit")
		run(t, 2, nil, "init", "--target", tree, "--store", inside)
		if _, err := os.Stat(inside); err == nil {
			t.Errorf("init created %s inside the audited tree", inside)
		}
	})

	t.Run("DefaultStoreUnderStateHome", func(t *testing.T) {
		t.Parallel()
		state := t.TempDir()
		out := runCommandStdout(t, 0, "env", "XDG_STATE_HOME="+state, "bash", script, "init", "--target", target)
		store := strings.TrimSpace(string(out))
		resolved, err := filepath.EvalSymlinks(state)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(store, filepath.Join(resolved, "golang-skills", "security-audit")+string(filepath.Separator)) {
			t.Errorf("default store = %q, want it under %s/golang-skills/security-audit/", store, resolved)
		}
	})

	t.Run("Resume", func(t *testing.T) {
		t.Parallel()
		tree := t.TempDir()
		copyTree(t, target, tree)
		store := newStore(t, tree)
		run(t, 0, nil, "add", "--store", store, "--kind", "ledger-row", filepath.Join(violations, "ledger-partial.json"))
		var resumed struct {
			Snapshot string `json:"snapshot"`
			Open     []struct {
				Code string `json:"code"`
			} `json:"open"`
		}
		run(t, 1, &resumed, "resume", "--store", store, "--target", tree, "--json")
		codes := make([]string, 0, len(resumed.Open))
		for _, o := range resumed.Open {
			codes = append(codes, o.Code)
		}
		if resumed.Snapshot != "match" || !slices.Equal(codes, []string{"ledger-partial", "coverage-review-open"}) {
			t.Errorf("resume = %+v, want a matching snapshot with the partial row and the coverage review open", resumed)
		}
		// Змінене дерево: записи двох snapshot не змішуються.
		if err := os.WriteFile(filepath.Join(tree, "extra.go"), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run(t, 2, nil, "resume", "--store", store, "--target", tree, "--json")
	})

	t.Run("NoGoFiles", func(t *testing.T) {
		t.Parallel()
		store := filepath.Join(t.TempDir(), "run")
		var created struct {
			Snapshot struct {
				Modules []string `json:"modules"`
			} `json:"snapshot"`
		}
		run(t, 0, &created, "init", "--target", filepath.Join(fixtures, "security", "no_go_files"), "--store", store, "--json")
		if created.Snapshot.Modules == nil || len(created.Snapshot.Modules) != 0 {
			t.Errorf("modules = %v, want an empty list", created.Snapshot.Modules)
		}
		var status statusOut
		run(t, 1, &status, "status", "--store", store, "--json")
		if status.Completion != "INCOMPLETE" || status.Coverage.Ratio != nil || status.Reasons[0].Code != "ledger-empty" {
			t.Errorf("status = %+v, want INCOMPLETE, a null ratio, and ledger-empty first", status)
		}
	})

	t.Run("UsageErrors", func(t *testing.T) {
		t.Parallel()
		for _, args := range [][]string{
			{},
			{"verify"},
			{"status"},
			{"status", "--store", t.TempDir()},
			{"status", "--store", t.TempDir(), "--limit", "nope"},
			{"init", "--target", target, "--store", filepath.Join(t.TempDir(), "run"), "--mode", "thorough"},
			{"fingerprint", "--module", "example.com/ledger"},
		} {
			run(t, 2, nil, args...)
		}
	})
}

// testSecurityMap — функціональні підтести security-map.sh на фікстурах
// evals/fixtures/security-map; їх запускає TestScriptFunctional/SecurityMap.
func testSecurityMap(t *testing.T, script, auditStore, fixtures string) {
	clean := filepath.Join(fixtures, "security-map", "clean")
	gaps := filepath.Join(fixtures, "security-map", "violations")

	type mapNode struct {
		Kind     string   `json:"kind"`
		Type     string   `json:"type"`
		Name     string   `json:"name"`
		Handler  string   `json:"handler"`
		Wrappers []string `json:"wrappers"`
		File     string   `json:"file"`
		Variants []string `json:"variants"`
		Excluded []string `json:"excluded"`
	}
	type mapGraph struct {
		Status  string    `json:"status"`
		Variant string    `json:"variant"`
		Nodes   []mapNode `json:"nodes"`
		Edges   []struct {
			From string `json:"from"`
			To   string `json:"to"`
			Kind string `json:"kind"`
		} `json:"edges"`
		Unresolved []struct {
			Kind string `json:"kind"`
			File string `json:"file"`
			Line int    `json:"line"`
		} `json:"unresolved"`
		Limits          []string `json:"limits"`
		TotalUnresolved int      `json:"total_unresolved"`
		Truncated       bool     `json:"truncated"`
	}
	run := func(t *testing.T, wantExit int, args ...string) (mapGraph, []byte) {
		t.Helper()
		out := runCommandStdout(t, wantExit, "bash", append([]string{script, "--json"}, args...)...)
		var g mapGraph
		if err := json.Unmarshal(out, &g); err != nil {
			t.Fatalf("security-map.sh %s: output is not the JSON contract: %v\n%s", strings.Join(args, " "), err, out)
		}
		return g, out
	}
	find := func(g mapGraph, kind, name string) *mapNode {
		for i, n := range g.Nodes {
			if n.Kind == kind && n.Name == name {
				return &g.Nodes[i]
			}
		}
		return nil
	}
	lineOf := func(t *testing.T, path, needle string) int {
		t.Helper()
		for i, line := range readLines(t, path) {
			if strings.Contains(line, needle) {
				return i + 1
			}
		}
		t.Fatalf("%s has no line with %q", path, needle)
		return 0
	}

	t.Run("Clean", func(t *testing.T) {
		t.Parallel()
		g, out := run(t, 0, clean)
		if len(g.Unresolved) != 0 || g.Variant != "default" || len(g.Limits) == 0 {
			t.Errorf("clean graph: unresolved %v, variant %q, %d limits; want none, default, and the declared limits", g.Unresolved, g.Variant, len(g.Limits))
		}
		entry := find(g, "entry", "GET /invoices/{id}")
		if entry == nil || entry.Handler != "(*example.com/mapclean.server).getInvoice" || !slices.Equal(entry.Wrappers, []string{"requireUser"}) {
			t.Errorf("GET /invoices/{id} = %+v, want the handler method behind requireUser", entry)
		}
		for _, want := range [][2]string{{"entry", "POST /exports"}, {"entry", "main ."}, {"sink", "s.db.QueryRowContext"}, {"sink", "exec.CommandContext"}} {
			if find(g, want[0], want[1]) == nil {
				t.Errorf("clean graph lacks the %s %q:\n%s", want[0], want[1], out)
			}
		}
		called := false
		for _, e := range g.Edges {
			// Скрипт не має типового інструмента рівня gopls: усі його ребра синтаксичні.
			if e.Kind != "syntactic" {
				t.Errorf("edge %s -> %s is %q, want syntactic", e.From, e.To, e.Kind)
			}
			called = called || (e.From == "(*example.com/mapclean.server).getInvoice" && e.To == "(*example.com/mapclean.store).invoiceOwner")
		}
		if !called {
			t.Errorf("no edge from getInvoice to the store method:\n%s", out)
		}

		// Вивід скрипта — це запис graph за схемою: сховище його приймає.
		store := filepath.Join(t.TempDir(), "run")
		runCommandStdout(t, 0, "bash", auditStore, "init", "--target", clean, "--store", store)
		record := filepath.Join(t.TempDir(), "graph.json")
		if err := os.WriteFile(record, out, 0o600); err != nil {
			t.Fatal(err)
		}
		runCommandStdout(t, 0, "bash", auditStore, "add", "--store", store, "--kind", "graph", record)
	})

	t.Run("Unresolved", func(t *testing.T) {
		t.Parallel()
		g, out := run(t, 1, gaps)
		table := lineOf(t, filepath.Join(gaps, "main.go"), "mux.HandleFunc(rt.pattern")
		kinds := map[string]int{}
		tableListed := false
		for _, u := range g.Unresolved {
			kinds[u.Kind]++
			tableListed = tableListed || (u.Kind == "table-registration" && u.File == "main.go" && u.Line == table)
		}
		if !tableListed || kinds["interface-dispatch"] != 2 || kinds["func-value"] != 1 {
			t.Errorf("unresolved = %v; want the table registration at main.go:%d, two interface dispatches, one function value\n%s", g.Unresolved, table, out)
		}
		// Маршрути з таблиці не стають входами з вигаданими назвами.
		if find(g, "entry", "GET /users") != nil {
			t.Errorf("a table-registered route was reported as an entry:\n%s", out)
		}
		admin := find(g, "entry", "DELETE /admin/users/{id}")
		if admin == nil || !slices.Equal(admin.Variants, []string{"admin"}) || !slices.Equal(admin.Excluded, []string{"default"}) {
			t.Errorf("admin entry = %+v, want variants [admin] and excluded [default]", admin)
		}
		if consumer := find(g, "entry", "payouts.requested"); consumer == nil || consumer.Type != "consumer" || consumer.Handler != "(*example.com/mapgaps.app).onPayout" {
			t.Errorf("queue consumer = %+v, want a consumer entry handled by onPayout", consumer)
		}

		tagged, _ := run(t, 1, "-tags", "admin", gaps)
		admin = find(tagged, "entry", "DELETE /admin/users/{id}")
		if tagged.Variant != "tags:admin" || admin == nil || len(admin.Excluded) != 0 || admin.Handler != "(*example.com/mapgaps.app).deleteUser" {
			t.Errorf("with -tags admin: variant %q, admin entry %+v; want it included and its handler resolved", tagged.Variant, admin)
		}
		if other := find(tagged, "build-constraint", "!admin"); other == nil || !slices.Equal(other.Excluded, []string{"tags:admin"}) {
			t.Errorf("with -tags admin: !admin constraint = %+v, want it excluded from tags:admin", other)
		}

		limited, _ := run(t, 1, "--limit", "1", gaps)
		if !limited.Truncated || len(limited.Unresolved) != 1 || limited.TotalUnresolved != g.TotalUnresolved {
			t.Errorf("--limit 1: truncated %t, %d listed, total %d; want true, 1, %d", limited.Truncated, len(limited.Unresolved), limited.TotalUnresolved, g.TotalUnresolved)
		}
	})

	t.Run("NoGoFiles", func(t *testing.T) {
		t.Parallel()
		if g, _ := run(t, 0, filepath.Join(fixtures, "security-map", "no_go_files")); g.Status != "no_go_files" || len(g.Nodes) != 0 {
			t.Errorf("graph = %+v, want status no_go_files and no nodes", g)
		}
	})

	t.Run("LoadFailure", func(t *testing.T) {
		t.Parallel()
		// Go-файл поза будь-яким модулем: go list не завантажує жодного пакета.
		orphan := t.TempDir()
		if err := os.WriteFile(filepath.Join(orphan, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runCommand(t, 2, "env", "GOFLAGS=-mod=mod", "GOWORK=off", "bash", script, "--json", orphan)
		runCommand(t, 2, "bash", script, "--limit", "nope", clean)
		runCommand(t, 2, "bash", script, filepath.Join(clean, "missing"))
	})
}
