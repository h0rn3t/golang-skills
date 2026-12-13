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
	if !strings.Contains(guide, "does not authorize gate changes") || !strings.Contains(checks, "A guide request alone does not authorize") || !strings.Contains(checks, "failing on a deliberate violation and passing without it") || !strings.Contains(guide, "passes on the tree") {
		t.Error("guide-only and explicit enforcement paths must stay distinct")
	}
	for _, s := range []string{guide, guidanceText(t, base+"references/INSTRUCTION-ABLATION.md")} {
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
import ("testing";"strings";"net/http";"net/http/httptest";"time";"context";"uuid";"log/slog")
`+code+key+`
func TestRequest(t *testing.T){
 var logs strings.Builder
 slog.SetDefault(slog.New(slog.NewTextHandler(&logs,nil)))
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /users/{id}",func(w http.ResponseWriter,r *http.Request){loggerFromCtx(r.Context()).InfoContext(r.Context(),"handling")})
 req:=httptest.NewRequest("GET","/users/private-value",nil)
 req.Header.Set("X-Request-ID",strings.Repeat("x",65))
 loggingMiddleware(mux).ServeHTTP(httptest.NewRecorder(),req)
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
	s := guidanceText(t, "skills/go-security-audit/SKILL.md")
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
		if strings.Contains(guidanceText(t, "skills/"+router+"/SKILL.md"), "go-security-audit/") {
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
	if strings.Count(expanded, "/verify") != 1 || !strings.Contains(claude, "before handoff") {
		t.Error("Claude must retain the handoff command and its trigger")
	}
}
