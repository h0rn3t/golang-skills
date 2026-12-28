package evals_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func guidanceText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), path))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(string(b)), " ")
}

func TestSharedGateContract(t *testing.T) {
	validation := guidanceSection(t, reviewSkill, "> **Validation**", "## Less Code")
	details := guidanceSection(t, reviewSkill, "## Check details", "## Related Skills")
	report := guidanceSection(t, reviewTemplate, "## Automated Checks", "## Not Reviewed")
	for _, body := range []string{validation, details, report} {
		requireGuidance(t, body, "go-linting/SKILL.md#verification-gate")
	}
	requireGuidance(t, validation, "No automatic PASS")
	for _, body := range []string{details, report} {
		requireGuidance(t, body, "skipped (reason)", "unavailable (reason)", "INCOMPLETE", "FAIL", "missing evidence", "both")
	}
	requireGuidance(t, report, "own runs from supplied", "PASS requires all required checks")
	requireGuidance(t, guidanceSection(t, "go-linting/SKILL.md", "## Verification Gate", "## Modernization"), "even a deliberate omission", "FAIL and list missing evidence")

	for _, path := range []string{"skills/go-linting/SKILL.md", "agents/go-verify.md", "skills/go-code-refactor/SKILL.md"} {
		s := guidanceText(t, path)
		for _, term := range []string{"vendor/", "testdata/", "go mod tidy -diff", "govulncheck", "staged", "release", "skipped", "-json", "module", "go fix", "vet", "lint", "race"} {
			if !strings.Contains(s, term) {
				t.Errorf("%s missing %q", path, term)
			}
		}
	}
}

func TestPortableGuideScope(t *testing.T) {
	const base = "skills/go-project-instructions/"
	guide := guidanceText(t, base+"SKILL.md")
	checks := guidanceText(t, base+"references/CHECK-MAP.md")
	style := guidanceSection(t, "go-project-instructions/SKILL.md", "## Write clear instructions", "## Single correction")
	requireGuidance(t, style, "plain English", "condition before the action", "level of certainty", "warnings", "flags")
	quick := guidanceSection(t, "go-project-instructions/SKILL.md", "## Single correction", "## Resource Routing")
	requireGuidance(t, quick, "working directory", "reverse imports", "Edit only authorized text", "Stop here")
	if strings.Contains(quick, "FULL-AUDIT.md") {
		t.Error("single correction requires full audit")
	}
	requireGuidance(t, guidanceSection(t, "go-project-instructions/SKILL.md", "## Resource Routing", "## Workflow"), "FULL-AUDIT.md", "broad update")
	full := guidanceText(t, base+"references/FULL-AUDIT.md")
	requireGuidance(t, full, "**false**", "**conflicting**", "**enforced**", "**convertible**", "**duplicate**", "**generic**", "**project**", "force, scope and exceptions", "reverse import", "indirect cycles", "shadowing overrides", "truncation", "each host", "does not authorize gate changes")
	if !strings.Contains(guide, "does not authorize gate changes") || !strings.Contains(checks, "A guide request alone does not authorize") || !strings.Contains(checks, "failing on a deliberate violation and passing without it") || !strings.Contains(guide, "passes on the tree") {
		t.Error("guide-only and explicit enforcement paths must stay distinct")
	}
	update := guidanceText(t, base+"references/MODEL-UPDATE.md")
	requireGuidance(t, update, "add no rules", "owner policy", "only if the user names it", "must not weaken a project gate", "effect is unmeasured")
	for _, s := range []string{guide, full, guidanceText(t, base+"references/INSTRUCTION-ABLATION.md")} {
		for _, term := range []string{"unrestricted update", "Astra", "Opus", "evals/cmd/abrun"} {
			if strings.Contains(s, term) {
				t.Errorf("nonportable guide dependency %q", term)
			}
		}
	}
}

func TestDerivedDeadline(t *testing.T) {
	code := exampleBlock(t, "skills/go-context/references/PATTERNS.md", "## Deriving Contexts")
	runExampleTest(t, `package example
import ("testing";"time";"context")
`+code+`
func TestDeadline(t *testing.T) {
 parent:=context.Background()
 if _,ok:=derive(parent);ok {t.Fatal("new deadline")}
 want:=time.Now().Add(time.Hour)
 ctx,cancel:=context.WithDeadline(parent,want)
 defer cancel()
 if got,ok:=derive(ctx);!ok||!got.Equal(want){t.Fatal(got,ok)}
}
`)
}

func TestRequestIDBounds(t *testing.T) {
	code := exampleBlock(t, "skills/go-logging/references/LOGGING-PATTERNS.md", "## HTTP Request Logging Middleware")
	key := exampleBlock(t, "skills/go-logging/references/LOGGING-PATTERNS.md", "### Retrieving the Logger from Context")
	runExampleTest(t, `package example
import ("cmp";"testing";"strings";"net/http";"net/http/httptest";"time";"context";"uuid";"log/slog")
`+code+key+`
func TestRequest(t *testing.T){
 var logs strings.Builder
 slog.SetDefault(slog.New(slog.NewTextHandler(&logs,nil)))
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /users/{id}",func(w http.ResponseWriter,r *http.Request){loggerFromCtx(r.Context()).InfoContext(r.Context(),"handling")})
 req:=httptest.NewRequest("GET","/users/private-value",nil)
 req.Header.Set("X-Request-ID",strings.Repeat("x",65))
 loggingMiddleware(mux,mux).ServeHTTP(httptest.NewRecorder(),req)
 out:=logs.String()
 if strings.Contains(out,"private-value")||strings.Contains(out,strings.Repeat("x",65))||!strings.Contains(out,"/users/{id}")||strings.Count(out,"request_id=")!=2{t.Fatal(out)}
}
func TestIDs(t *testing.T) {
 for _,id:=range []string{"",strings.Repeat("b",65),"x\ny","hello world","ö"} {if validRequestID(id){t.Errorf("accepted %q",id)}}
 if !validRequestID(strings.Repeat("Z7-_",16)){t.Error("rejected boundary")}
}
`)
}

func TestSignatureCompatibility(t *testing.T) {
	code := exampleBlock(t, "skills/go-functions/SKILL.md", "## Function Signatures")
	runExampleTest(t, `package example
import "testing"
type SomeType struct{}
func bar(string){}
`+code+`
type old interface{ A() }
type added interface{ old; B() }
type before struct{}
func (before) A(){}
type after struct{before}
func (after) B(){}
func TestChanges(t *testing.T){
 var a old=before{}
 if _,ok:=a.(added);ok{t.Fatal("missing method")}
 var _ added=after{}
 variadic:=func(string,...int){}
 required:=func(string,int){}
 variadic("x")
 required("x",1)
 for _,f:=range []any{variadic,required} {if _,ok:=f.(func(string));ok{t.Fatal("function type unchanged")}}
}
`)
}

func TestCallbackJoin(t *testing.T) {
	code := exampleBlock(t, "skills/go-concurrency/SKILL.md", "### Core Rules")
	runExampleTest(t, `package example
import ("context";"testing";"testing/synctest")
`+code+`
func TestJoin(t *testing.T){
 synctest.Test(t,func(t *testing.T){
 ctx,cancel:=context.WithCancel(t.Context())
 defer cancel()
 started,release,returned:=make(chan struct{}),make(chan struct{}),make(chan struct{})
 go func(){
 defer close(returned)
 interrupt(ctx,func(){cancel();<-started},func(){close(started);<-release})
 }()
 <-started
 synctest.Wait()
 select {case <-returned:t.Error("returned during callback");default:}
 close(release)
 <-returned
 })
}
`)
}

func TestReviewExceptions(t *testing.T) {
	requireGuidance(t, guidanceSection(t, "go-performance/SKILL.md", "## Resource Routing", "## Caching"), "OPTIMIZATIONS.md", "interpreting a profile", "measured conversion", "runtime tuning")
	requireGuidance(t, guidanceSection(t, "go-performance/references/OPTIMIZATIONS.md", "## Retained Substrings", "## Read the Profile"), "strings.Clone", "short-lived", "retention boundary")

	testingRules := guidanceSection(t, reviewSkill, "## Testing", "## Data Structures")
	requireGuidance(t, testingRules, "#fix-and-regression-proof", "reachable mechanism, a missing test is a Should Fix", "fails before and passes after", "defect demonstrably restored", "cite that run as a Should Fix", "failure proves no insensitivity", "unreachable mechanism")
	if strings.Contains(testingRules, "a fix without one") {
		t.Error("unconditional regression finding")
	}
	requireGuidance(t, guidanceSection(t, reviewSkill, "## Check details", "## Related Skills"), "#testing", "before/after observations", "same trigger", "residual uncertainty without an automatic Should Fix", "claim unverified", "missing comparison")
	requireGuidance(t, guidanceSection(t, "go-troubleshooting/SKILL.md", "## Fix and Regression Proof", "## Investigation Result"), "trigger", "remains uncertain", "unverified")
	requireGuidance(t, guidanceSection(t, "go-troubleshooting/SKILL.md", "## Investigation Loop", "## Stop Signals"), "report names no package", "entry point that receives the failing input")
	requireGuidance(t, guidanceSection(t, "go-code/SKILL.md", "## Workflow", "## Incremental Implementation"), "#fix-and-regression-proof", "alternative evidence")

	for path, terms := range map[string][]string{
		"go-code-review": {"Streaming", "idle policy", "guessing readiness", "Workers may use", "method sets", "pointer decoders", "used lock"},
		"go-performance": {"CPU-bound", "5%", "heuristic", "percentiles", "block or mutex", "live heap"},
	} {
		s := guidanceText(t, "skills/"+path+"/SKILL.md")
		for _, term := range terms {
			if !strings.Contains(s, term) {
				t.Errorf("%s lacks %q", path, term)
			}
		}
	}
}

func TestComplianceReviewScope(t *testing.T) {
	s := guidanceText(t, "skills/go-compliance-review/SKILL.md")
	for _, phrase := range []string{"explicitly asked", "read-only", "Do not delegate", "unknown", "Redact"} {
		if !strings.Contains(s, phrase) {
			t.Errorf("missing %q", phrase)
		}
	}
	for _, phrase := range []string{"allowed-tools:", "scripts/", "agents/"} {
		if strings.Contains(s, phrase) {
			t.Errorf("unexpected integration %s", phrase)
		}
	}
	for _, router := range []string{"go-code", "go-code-review", "go-code-refactor", "go-security"} {
		if strings.Contains(guidanceText(t, "skills/"+router+"/SKILL.md"), "go-compliance-review/") {
			t.Errorf("%s loads standalone compliance review", router)
		}
	}
}

func TestValidationCoverage(t *testing.T) {
	var corpus struct {
		Trigger []struct {
			Set   string
			Want  []string `json:"should_trigger"`
			Avoid []string `json:"should_not_trigger"`
		} `json:"trigger_evals"`
		Quality []struct {
			Set    string
			Owners []string `json:"target_skills"`
		} `json:"quality_evals"`
	}
	readJSON(t, filepath.Join(repoRoot(t), "evals", "evals.json"), &corpus)
	positive, negative, quality := map[string]int{}, map[string]int{}, map[string]int{}
	for _, x := range corpus.Trigger {
		if x.Set != "validation" {
			continue
		}
		for _, s := range x.Want {
			positive[s]++
		}
		for _, s := range x.Avoid {
			negative[s]++
		}
	}
	for _, x := range corpus.Quality {
		if x.Set == "validation" {
			for _, s := range x.Owners {
				quality[s]++
			}
		}
	}
	for _, dir := range findSkillDirs(t) {
		name := filepath.Base(dir)
		t.Logf("%s positive=%d negative=%d quality=%d", name, positive[name], negative[name], quality[name])
		if positive[name] == 0 || negative[name] == 0 || quality[name] == 0 {
			t.Errorf("%s: incomplete validation coverage", name)
		}
	}
}

func TestProjectGuideConsolidation(t *testing.T) {
	t.Parallel()
	skill := readFile(t, filepath.Join(repoRoot(t), "skills/go-project-instructions/SKILL.md"))
	_, example, ok := strings.Cut(skill, "## Example\n")
	if !ok {
		t.Fatal("missing paired guide example")
	}
	guide := func(name string) string {
		t.Helper()
		_, body, found := strings.Cut(example, "`"+name+"`\n\n```markdown\n")
		body, _, closed := strings.Cut(body, "\n```")
		if !found || !closed {
			t.Fatalf("missing or incomplete example for %s", name)
		}
		return body
	}
	agents, claude := guide("AGENTS.md"), guide("CLAUDE.md")
	if strings.Contains(agents, "@") || strings.Contains(agents, "/verify") {
		t.Error("shared guide must stand alone without Claude imports or commands")
	}
	if !strings.HasPrefix(claude, "@AGENTS.md\n") || strings.Count(claude, "@") != 1 {
		t.Fatal("Claude guide must start with one import of its sibling")
	}
	expanded := strings.Replace(claude, "@AGENTS.md", agents, 1)
	for host, body := range map[string]string{"Codex": agents, "Claude": expanded} {
		for _, rule := range []string{"cd services/api && make check", "Before schema edits", "docs/migrations.md"} {
			if strings.Count(body, rule) != 1 {
				t.Errorf("%s must receive %q exactly once", host, rule)
			}
		}
	}
	if strings.Count(expanded, "/verify") != 1 || !strings.Contains(claude, "Before you hand off the work, run `/verify`") {
		t.Error("Claude must retain the handoff command and its trigger")
	}
}

func TestGuidanceHoldouts(t *testing.T) {
	var corpus struct {
		Quality []struct {
			ID          int
			Prompt, Set string
			Assertions  []string
		} `json:"quality_evals"`
		Trigger []struct{ Query string } `json:"trigger_evals"`
	}
	readJSON(t, filepath.Join(repoRoot(t), "evals", "evals.json"), &corpus)
	normalize := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	counts := map[string]int{}
	for _, x := range corpus.Quality {
		counts[normalize(x.Prompt)]++
	}
	for _, x := range corpus.Trigger {
		counts[normalize(x.Query)]++
	}
	examples := strings.Builder{}
	for _, pattern := range []string{"skills/*/SKILL.md", "skills/*/references/*.md"} {
		paths, err := filepath.Glob(filepath.Join(repoRoot(t), pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			examples.WriteString(normalize(readFile(t, p)) + "\n")
		}
	}
	seen := map[int]bool{}
	for _, x := range corpus.Quality {
		if x.ID < 125 || x.ID > 142 {
			continue
		}
		seen[x.ID] = true
		key := normalize(x.Prompt)
		if x.Set != "validation" || len(x.Assertions) < 2 || counts[key] != 1 || strings.Contains(examples.String(), key) {
			t.Errorf("invalid or duplicated holdout %d", x.ID)
		}
	}
	if len(seen) != 18 {
		t.Fatalf("missing guidance holdouts: %v", seen)
	}
}

func guidanceSection(t *testing.T, file, start, end string) string {
	t.Helper()
	_, tail, ok := strings.Cut(guidanceText(t, "skills/"+file), start)
	body, _, closed := strings.Cut(tail, end)
	if !ok || (end != "" && !closed) {
		t.Fatalf("%s: missing or misordered %q .. %q", file, start, end)
	}
	if end == "" {
		return tail
	}
	return body
}

func requireGuidance(t *testing.T, body string, terms ...string) {
	t.Helper()
	for _, term := range terms {
		if !strings.Contains(body, term) {
			t.Errorf("missing guidance %q", term)
		}
	}
}

const reviewSkill = "go-code-review/SKILL.md"
const reviewTemplate = "go-code-review/assets/review-template.md"

func TestReviewCoverage(t *testing.T) {
	for file, terms := range map[string][]string{
		reviewSkill:   {"Try to disprove", "unreachable mechanism", "without an automatic finding"},
		refactorSkill: {"**Analysis**", "**Proposal**", "**Apply**", "restraint ladder"},
	} {
		raw := readFile(t, filepath.Join(repoRoot(t), "skills", file))
		requireGuidance(t, strings.Join(strings.Fields(raw[:min(len(raw), 13312)]), " "), terms...)
	}

	scope := guidanceSection(t, reviewSkill, "## Review Procedure", "### Check Proposed Fixes")
	requireGuidance(t, scope, "every module", "all entry points", "outside `cmd/`", "shared packages", "libraries without main", "by risk", "named program, diff or snippet", "links needed for evidence", "each gap with its reason", "Recheck prior blockers", "including unchanged lines", "Try to disprove")
	if strings.Contains(scope, "first under") || strings.Contains(scope, "first binary") {
		t.Error("directory order cannot select scope")
	}
	requireGuidance(t, guidanceSection(t, reviewTemplate, "## Summary", "## Findings"), "Reviewed scope", "Limit the verdict", "unverified")
	requireGuidance(t, guidanceSection(t, reviewTemplate, "## Not Reviewed", ""), "remaining in-scope", "its reason")
}

const refactorSkill = "go-code-refactor/SKILL.md"

func TestRefactorModes(t *testing.T) {
	initial := guidanceSection(t, refactorSkill, "### 1. Orient", "### 2.")
	final := guidanceSection(t, refactorSkill, "### 5. Verify", "### 6.")
	requireGuidance(t, initial, "With no shell tool", "unavailable", "Before editing", "baseline <pattern>", "loc-baseline <pattern>", "`Benchmark*` covers", "--save")
	requireGuidance(t, final, "after <pattern>", "loc-diff <pattern>", "Compare any saved benchmark", "--baseline")
	requireGuidance(t, final, "after.lint.raw", "after.fix.diff", "pre-existing", "Rerun affected checks", "API or behavior changes", "#holding-the-bar")

	mode := guidanceSection(t, refactorSkill, "## Choose the mode", "## Resource Routing")
	requireGuidance(t, mode, "read-only", "No scripts, edits, output directories, report files, baselines, LOC counts or benchmarks", "Only on authorization", "compare it with the current tree", "Recheck a finding if its code changed", "Before editing, record a new baseline", "never replaces it")
	analysis := guidanceSection(t, refactorSkill, "**Analysis**", "**Proposal**")
	proposal := guidanceSection(t, refactorSkill, "**Proposal**", "**Apply**")
	requireGuidance(t, analysis, "dependencies", "consequences", "recommend", "Reply and stop")
	requireGuidance(t, proposal, "ARCHITECTURE.md#report-contract", "tradeoffs", "unverified assumptions", "migration order", "Reply and stop")
	requireGuidance(t, guidanceSection(t, refactorSkill, "## Resource Routing", "## Workflow"), "Only Apply", "Final Apply report only")
	for _, file := range []string{"references/ARCHITECTURE.md", "assets/refactor-report.md"} {
		requireGuidance(t, guidanceText(t, "skills/go-code-refactor/"+file), "#choose-the-mode")
	}
}

func TestSharedCallerContracts(t *testing.T) {
	const code = "go-code/SKILL.md"
	before := guidanceSection(t, code, "## Workflow", "4. **New functions")
	requireGuidance(t, before, "every caller", "fixtures", "must stay unchanged")
	after := guidanceSection(t, code, "6. **Reader Pass", "## Incremental Implementation")
	requireGuidance(t, after, "changed and preserved paths", "expected result")
	requireGuidance(t, guidanceSection(t, refactorSkill, "### 2. Audit", "### 3."), "distinct caller contract")
	requireGuidance(t, guidanceSection(t, reviewSkill, "## Correctness", "## Security"), "below, at and above", "unexported")
}

// The prompt hook names these owners and the verification gate blocks
// verify-refactor.sh after an edit until go-linting is loaded.
func TestRefactorLoads(t *testing.T) {
	orient := guidanceSection(t, refactorSkill, "### 1. Orient", "### 2. Audit")
	requireGuidance(t, orient, "leave go-linting unread", "Before the first edit, load [go-style-core](../go-style-core/SKILL.md) and [go-testing](../go-testing/SKILL.md)", "With a shell also load [go-linting](../go-linting/SKILL.md)")
	whole := guidanceText(t, "skills/"+refactorSkill)
	for _, stale := range []string{"Load `go-linting` only", "go-style-core are enough"} {
		if strings.Contains(whole, stale) {
			t.Errorf("refactor skill contradicts the hooks: %q", stale)
		}
	}
}

func TestSingleSelfReview(t *testing.T) {
	for _, path := range []string{"SKILL.md", "references/NEW-CODE-EXAMPLES.md"} {
		if strings.Contains(guidanceText(t, "skills/go-code/"+path), "Delete Pass") {
			t.Errorf("%s adds a second review beside the Reader Pass", path)
		}
	}
}

func TestRefactorCutList(t *testing.T) {
	const audit = "go-code-refactor/references/OVER-ENGINEERING.md"
	requireGuidance(t, guidanceSection(t, audit, "## Tags", "## Output"), "`merge:`", "`split:`")
	output := guidanceSection(t, audit, "## Output", "## Go hunt list")
	requireGuidance(t, output, "#choose-the-mode", "Apply", "evidence")
	if strings.Contains(output, "net:") {
		t.Error("read-only cut lists cannot report a net change without an applied diff")
	}
}

func TestEditRoutes(t *testing.T) {
	const code = "go-code/SKILL.md"
	requireGuidance(t, guidanceSection(t, code, "## Resource Routing", "## Workflow"), "LADDER.md", "Before the first edit")
	requireGuidance(t, guidanceSection(t, code, "## Workflow", "## Incremental Implementation"), "/opsx:apply /go-code", "/opsx:apply add-auth /go-code", "never names a change or path", "Without a shell leave go-linting unread", "skip commands", "trace cases manually", "Load owners before editing", "names no package or file", "New bodies and fixes require `go-testing`", "diagnosed fix skips the table", "before and passing after", "Security Check", "Reader Pass", "verified matching hook receipts")
}

func TestHTTPRoleRoutes(t *testing.T) {
	routes := guidanceSection(t, "go-http/SKILL.md", "## Resource Routing", "## Routing")
	requireGuidance(t, routes, "Handler only reads HANDLERS.md", "client only reads CLIENTS.md", "Mixed work reads both", "Test scaffolding alone", "go-security")
	requireGuidance(t, guidanceSection(t, "go-http/references/HANDLERS.md", "## Handler Shape", "### Mapping"), "MaxBytesReader", "r.Context()")
	requireGuidance(t, guidanceSection(t, "go-http/references/CLIENTS.md", "## Clients", "### Bounded"), "Transport", "Client.Timeout", "Body.Close()")
}

func TestImplementationBoundaries(t *testing.T) {
	before := guidanceSection(t, "go-code/SKILL.md", "## Workflow", "4. **New functions")
	requireGuidance(t, before, "first affected edit", "**Local bodies.**", "**Full route.**", "**No shell.**")
	local := guidanceSection(t, "go-code/SKILL.md", "**Local bodies.**", "**Full route.**")
	requireGuidance(t, local, "client data", "file imports", "mail recipients", "partial updates", "load go-security and use the full route")
	routes := guidanceSection(t, "go-code/SKILL.md", "| untrusted input", "| retries")
	requireGuidance(t, routes, "client data", "mail recipients", "file imports", "partial updates", "go-security")
	report := guidanceSection(t, "go-code/SKILL.md", "## Close With The Gate", "## Writing New Code")
	requireGuidance(t, report, "security routing hint", "test or manual trace", "name the paths you checked", "load `go-security`", "unverified")
	patch := guidanceSection(t, "go-http/SKILL.md", "## Partial Updates", "1. Load the record")
	requireGuidance(t, patch, "required", "omitted", "`null`", "one field")
	mail := guidanceSection(t, "go-security/references/SECRETS-AND-CRYPTO.md", "## Keeping secrets out of output", "## Deprecated")
	requireGuidance(t, mail, "unrelated recipients", "`Bcc`", "single recipient", "visibility")
	csv := guidanceSection(t, "go-security/references/RESOURCES.md", "## Decoder bounds", "## What grows")
	requireGuidance(t, csv, "first extra", "`io.EOF`", "unread", "before any write")
}

func TestImplementationEvidence(t *testing.T) {
	workflow := guidanceSection(t, "go-code/SKILL.md", "4. **New functions", "5. **Implement")
	requireGuidance(t, workflow, "before editing production code", "tests in the final diff")
	security := guidanceSection(t, "go-code/SKILL.md", "## Security Check", "## Close With The Gate")
	requireGuidance(t, security, "each caller", "one person", "visible headers")
	patch := guidanceSection(t, "go-code/SKILL.md", "### Contract Table", "### Declaration Budget")
	requireGuidance(t, patch, "omitted fields", "stored values", "no write")
	multipart := guidanceSection(t, "go-security/references/RESOURCES.md", "For streaming multipart imports", "For CSV, count")
	requireGuidance(t, multipart, "one byte beyond", "before any write", "one extra byte", "`part.Close`", "`NextPart`")
	surface := guidanceSection(t, "go-security/SKILL.md", "## HTTP Surface", "CORS relaxes")
	requireGuidance(t, surface, "`NextPart`", "`Close`", "RESOURCES.md#decoder-bounds")
	logging := guidanceSection(t, "go-logging/SKILL.md", "## Request-Scoped Logging", "## Log or Return")
	requireGuidance(t, logging, "existing accessor", "logger.InfoContext", "default logger")
}

// Agents follow a named command more reliably than a described step, so a
// wording pass must keep these commands in the skill that runs them.
func TestSkillCommandsSurvive(t *testing.T) {
	required := map[string][]string{
		"skills/go-code-review/SKILL.md":   {"git rev-parse HEAD", "git status --porcelain", "go fix -diff"},
		"skills/go-code-refactor/SKILL.md": {"git log -S", "go fix -diff"},
		"skills/go-testing/SKILL.md":       {"go fix -testingcontext ./..."},
	}
	for path, commands := range required {
		text := guidanceText(t, path)
		for _, command := range commands {
			if !strings.Contains(text, command) {
				t.Errorf("%s: missing command %q", path, command)
			}
		}
	}
}

func TestAuditStartupAndChangeGuidance(t *testing.T) {
	for file, terms := range map[string][]string{
		"go-testing/SKILL.md":                                  {"TEST-AUDIT.md", "distinct risk", "TEST-AUDIT-CAMPAIGN.md", "#check-assertions", "#persisted-state-across-versions"},
		"go-testing/references/TEST-AUDIT.md":                  {"explicitly authorized", "surviving test", "CI job", "persistence check", "transport check", "Skip the operation", "only part of the operation", "unrelated record survives", "valid control"},
		"go-testing/references/TEST-AUDIT-CAMPAIGN.md":         {"Start read-only", "| R | Retain", "| F | Fix", "| C | Consolidate", "| D | Delete candidate", "explicit permission for removals", "R + F + C + D + pending"},
		"go-code-review/SKILL.md":                              {"TEST-AUDIT.md", "#partial-initialization", "#service-startup", "#check-assertions", "TEST-AUDIT-CAMPAIGN.md", "#network-to-in-process-calls", "#persisted-state-across-versions", "REPRODUCIBLE-BUILDS.md"},
		"go-context/SKILL.md":                                  {"application context to long-lived workers", "success or failure", "worker still serves", "worker to exit"},
		"go-defensive/SKILL.md":                                {"borrowed resources", "Unblock I/O", "release Accept", "Join workers", "reverse dependency order", "Continue after a close error", "Inject failure"},
		"go-concurrency/SKILL.md":                              {"#partial-initialization", "#service-startup"},
		"go-documentation/SKILL.md":                            {"RUNBOOK.md"},
		"go-documentation/references/RUNBOOK.md":               {"unverified", "mitigation", "private access", "rollback command", "partial migrations", "credential rotation", "stop condition"},
		"go-logging/SKILL.md":                                  {"RUNBOOK.md"},
		"go-troubleshooting/SKILL.md":                          {"RUNBOOK.md"},
		"go-code/SKILL.md":                                     {"Final simplification", "full task diff", "unrelated edits", "Rerun cases", "persisted state", "reproducible builds"},
		"go-code-refactor/SKILL.md":                            {"merge base", "production and test deltas", "network calls with local calls"},
		"go-code-refactor/references/ARCHITECTURE-BEHAVIOR.md": {"middleware", "slice backing arrays", "original transport and local entry point", "cross-tenant denial", "cancellation"},
		"go-code/references/INCREMENTAL-IMPLEMENTATION.md":     {"| Old | Old |", "| Old | New |", "| New | Old |", "| New | New |", "| Interrupted | Restarted |", "commit but before acknowledgement", "last safe rollback point"},
		"go-packages/SKILL.md":                                 {"REPRODUCIBLE-BUILDS.md"},
		"go-packages/references/REPRODUCIBLE-BUILDS.md":        {"vcs.revision", "vcs.modified", "revision identity unverified", "empty build caches", "-trimpath", "wall-clock timestamps", "byte for byte"},
	} {
		t.Run(file, func(t *testing.T) {
			requireGuidance(t, guidanceText(t, "skills/"+file), terms...)
		})
	}
}

func TestSecurityAuditRecordGuidance(t *testing.T) {
	validation := guidanceSection(t, "go-security/references/VALIDATION.md", "## Decision rule", "## ")
	requireGuidance(t, validation, "Use `hardening` when it cites a working control", "`missing_control` names another layer", "vocabulary fields")
	orchestration := guidanceText(t, "skills/go-security/references/ORCHESTRATION.md")
	requireGuidance(t, orchestration, "C1 to C99", "its candidate ID range", "the graph of each build variant", "graph-<variant>.json", "same `kind` and `target`", "keeps that state")
	requireGuidance(t, guidanceText(t, "skills/go-security/assets/audit-report.md"), "not reachable <n>", "| Fingerprint | Missing layer |", "fixed earlier, not rechecked")
	requireGuidance(t, guidanceText(t, "skills/go-security/references/AUDIT.md"), "Score it 3, and score `uncertainty` 3", "name that layer in `missing_control`", "`controls_seen`")
	requireGuidance(t, guidanceText(t, "skills/go-security/references/REMEDIATION.md"), "Apply the fix's diff to the isolated copy", "overrides go-code's rule")
	for path, banned := range map[string][]string{
		"skills/go-security/references/AUDIT.md":        {"material candidate"},
		"skills/go-security/references/VALIDATION.md":   {"material candidate"},
		"skills/go-security/references/SUPPLY-CHAIN.md": {"GONOSUMCHECK", "`-insecure`"},
	} {
		body := guidanceText(t, path)
		for _, term := range banned {
			if strings.Contains(body, term) {
				t.Errorf("%s contains %q", path, term)
			}
		}
	}
}

func TestStandardReplacementsHoldForms(t *testing.T) {
	table := guidanceSection(t, "go-code-refactor/references/OVER-ENGINEERING.md", "## Reach For What Go Ships", "## Tags")
	requireGuidance(t, table, "`for i := range n`", "`slices.SortFunc`", "`slices.Max` and `slices.Min` panic", "`slices.Sorted(maps.Keys(m))`", "`iter.Seq`", "`cmp.Or`", "`errors.AsType[T]`", "`errors.Join`", "`wg.Go(f)`", "`context.AfterFunc`", "`uuid`", "`omitzero`", "`t.Context()`")
	requireGuidance(t, guidanceText(t, "skills/go-data-structures/SKILL.md"), "`slices.Max` and `slices.Min` panic on an empty slice")
}

// TestStatedToolchainBehavior runs the claims that the skills make about
// surprising results, on the toolchain that CI pins.
func TestStatedToolchainBehavior(t *testing.T) {
	runExampleTest(t, `package example
import ("bytes"; "context"; "crypto/tls"; "encoding/json"; jsonv2 "encoding/json/v2"; "errors"; "io"; "math"; "net"; "net/http"; "net/http/httptest"; "os"; "path/filepath"; "strings"; "testing"; "time")

// MODERNIZATION.md, bytes.Buffer.Peek.
func TestBufferSlice(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("abc")
	if n := b.Available() + b.Len(); n < 5 { t.Fatalf("capacity %d leaves no room for the claim", n) }
	if got := b.Bytes()[:5]; string(got) != "abc\x00\x00" { t.Errorf("Bytes()[:5] = %q, want bytes past the content", got) }
	defer func() { if recover() == nil { t.Error("a slice beyond the capacity did not panic") } }()
	_ = b.Bytes()[:b.Cap()+1]
}

type zero struct{ N int }
func (zero) IsZero() bool { return true }

// COMPATIBILITY.md, omitzero; NEW-CODE-EXAMPLES.md, NaN.
func TestJSON(t *testing.T) {
	got, err := json.Marshal(struct {
		A zero `+"`json:\"a,omitempty\"`"+`
		B zero `+"`json:\"b,omitzero\"`"+`
	}{})
	if err != nil || string(got) != "{\"a\":{\"N\":0}}" { t.Errorf("Marshal = %s, %v; want only a", got, err) }
	if _, err := json.Marshal(math.NaN()); err == nil { t.Error("v1 encoded NaN") }
	if _, err := jsonv2.Marshal(math.NaN()); err == nil { t.Error("v2 encoded NaN") }
}

// COMPATIBILITY.md, Patch observations. A failure here means a patch fixed it.
func TestRootRemoveAll(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "ws"), 0o700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(dir, "keep"), nil, 0o600); err != nil { t.Fatal(err) }
	root, err := os.OpenRoot(dir)
	if err != nil { t.Fatal(err) }
	defer func() { _ = root.Close() }()
	if err := root.RemoveAll("ws/.."); err == nil { t.Error("RemoveAll(ws/..) error = nil") }
	if left, _ := os.ReadDir(dir); len(left) != 0 { t.Errorf("RemoveAll(ws/..) left %d entries: update the observation", len(left)) }
}

// go-http, TimeoutHandler: past WriteTimeout the 503 is lost. HTTP/1 gets EOF
// at d, HTTP/2 a stream reset at WriteTimeout. Without WriteTimeout the 503 arrives.
func TestTimeoutHandlerBeyondWriteTimeout(t *testing.T) {
	const d = 400 * time.Millisecond
	slow := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	for _, tt := range []struct { h2 bool; writeTimeout time.Duration }{{false, 50 * time.Millisecond}, {true, 50 * time.Millisecond}, {false, 0}, {true, 0}} {
		srv := httptest.NewUnstartedServer(http.TimeoutHandler(slow, d, "late"))
		srv.Config.WriteTimeout = tt.writeTimeout
		srv.Config.Protocols = new(http.Protocols) // no TLS: WriteTimeout also bounds the handshake
		srv.Config.Protocols.SetHTTP1(!tt.h2)
		srv.Config.Protocols.SetUnencryptedHTTP2(tt.h2)
		srv.Start()
		srv.Client().Transport.(*http.Transport).Protocols = srv.Config.Protocols
		start := time.Now()
		resp, err := srv.Client().Get(srv.URL)
		took := time.Since(start)
		if err == nil { _ = resp.Body.Close() }
		var ok bool
		switch {
		case tt.writeTimeout == 0: ok = err == nil && resp.StatusCode == http.StatusServiceUnavailable && (resp.ProtoMajor == 2) == tt.h2 && took >= d
		case tt.h2: ok = err != nil && strings.Contains(err.Error(), "INTERNAL_ERROR") && took < d
		default: ok = errors.Is(err, io.EOF) && took >= d
		}
		if !ok { t.Errorf("HTTP/2 = %t, WriteTimeout = %v: Get = %v, %v after %v", tt.h2, tt.writeTimeout, resp, err, took) }
		srv.Close()
	}
}

// SECRETS-AND-CRYPTO.md, CurvePreferences: what a partial list negotiates.
func TestCurvePreferencesFallback(t *testing.T) {
	for _, tt := range []struct { name string; server, client []tls.CurveID; want tls.CurveID }{
		{"MLKEM1024 without a hybrid, peer opted in", []tls.CurveID{tls.MLKEM1024, tls.X25519}, []tls.CurveID{tls.MLKEM1024, tls.X25519}, tls.MLKEM1024},
		{"MLKEM1024 without a hybrid, default peer", []tls.CurveID{tls.MLKEM1024, tls.X25519}, nil, tls.X25519},
		{"some hybrids, peer has another", []tls.CurveID{tls.SecP256r1MLKEM768, tls.X25519}, []tls.CurveID{tls.X25519MLKEM768, tls.X25519}, tls.X25519},
		{"some hybrids, default peer", []tls.CurveID{tls.SecP256r1MLKEM768, tls.X25519}, nil, tls.SecP256r1MLKEM768},
	} {
		srv := httptest.NewUnstartedServer(http.NotFoundHandler())
		srv.TLS = &tls.Config{CurvePreferences: tt.server}
		srv.StartTLS()
		srv.Client().Transport.(*http.Transport).TLSClientConfig.CurvePreferences = tt.client
		if resp, err := srv.Client().Get(srv.URL); err != nil { t.Errorf("%s: %v", tt.name, err) } else {
			_ = resp.Body.Close()
			if got := resp.TLS.CurveID; got != tt.want { t.Errorf("%s: negotiated %v, want %v", tt.name, got, tt.want) }
		}
		srv.Close()
	}
}

// PATTERNS.md: a failed write cancels the context even if the body is unread.
func TestFailedWriteCancelsWithUnreadBody(t *testing.T) {
	entered, cancelled := make(chan struct{}), make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)
		if err := rc.EnableFullDuplex(); err != nil { t.Error(err) } // or the first write drains the body
		close(entered)
		for stop := time.Now().Add(5 * time.Second); r.Context().Err() == nil && time.Now().Before(stop); time.Sleep(time.Millisecond) {
			_, _ = io.WriteString(w, "x")
			_ = rc.Flush()
		}
		cancelled <- r.Context().Err()
	}))
	defer srv.Close()
	var d net.Dialer
	conn, err := d.DialContext(t.Context(), "tcp", srv.Listener.Addr().String())
	if err != nil { t.Fatal(err) }
	if _, err := io.WriteString(conn, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 4\r\n\r\nbody"); err != nil { t.Fatal(err) }
	<-entered
	_ = conn.Close()
	if err := <-cancelled; !errors.Is(err, context.Canceled) { t.Errorf("context after failed writes = %v, want Canceled", err) }
}

// PATTERNS.md: on HTTP/1 an unread body delays detection of a disconnect.
func TestDisconnectNeedsReadBody(t *testing.T) {
	for _, read := range []bool{false, true} {
		entered, cancelled := make(chan struct{}), make(chan bool, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			if read { _, _ = io.Copy(io.Discard, r.Body) }
			close(entered)
			select {
			case <-r.Context().Done(): cancelled <- true
			case <-time.After(500 * time.Millisecond): cancelled <- false
			}
		}))
		var d net.Dialer
		conn, err := d.DialContext(context.Background(), "tcp", srv.Listener.Addr().String())
		if err != nil { t.Fatal(err) }
		if _, err := io.WriteString(conn, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 4\r\n\r\nbody"); err != nil { t.Fatal(err) }
		<-entered
		_ = conn.Close()
		if got := <-cancelled; got != read { t.Errorf("body read = %t: context cancelled = %t, want %t", read, got, read) }
		srv.Close()
	}
}
`)
}
