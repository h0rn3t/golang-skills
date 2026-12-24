package evals_test

import (
	"os/exec"
	"strings"
	"testing"
)

func TestComparisonAndClockExamples(t *testing.T) {
	requireGuidance(t, guidanceSection(t, "go-testing/SKILL.md", "## Resource Routing", "## What Earns"), "TEST-PATTERNS.md", "golden files, parallel comparisons or fake time")
	const path = "skills/go-testing/references/TEST-PATTERNS.md"
	code := exampleBlock(t, path, "### Parallel comparisons") + exampleBlock(t, path, "### Fake time")
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod": "module comparison\n\ngo 1.27\n\nrequire github.com/google/go-cmp v0.7.0\n",
		"go.sum": `github.com/google/go-cmp v0.7.0 h1:wk8382ETsv4JYUZwIsn6YpYiWiBsYLSJiTsyBybVuN8=
github.com/google/go-cmp v0.7.0/go.mod h1:pXiqmnSA92OHEEa9HXL2W4E7lf9JzCmGVUdgjX3N/iU=
`,
		"comparison_test.go": `package comparison
import ("context";"errors";"testing";"testing/synctest";"time";"strings";"github.com/google/go-cmp/cmp")
` + code,
	})
	cmd := exec.CommandContext(t.Context(), "go", "test", "-mod=readonly", "-race", "-count=1", ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestDefensiveParseAndTime(t *testing.T) {
	parse := exampleBlock(t, "skills/go-defensive/references/PANIC-RECOVER.md", "#### Parse/parseInt Pattern")
	clock := exampleBlock(t, "skills/go-defensive/references/TIME-ON-THE-WIRE.md", "### Millisecond input")
	runExampleTest(t, `package example
import ("testing";"strconv";"fmt";"time";"math"; _ "time/tzdata")
type Node struct {Value int}
type syntaxError struct {msg string}
`+parse+clock+`
func TestParse(t *testing.T){
 if n,err:=Parse("42");err!=nil||n.Value!=42{t.Fatal(n,err)}
 if n,err:=Parse("bad");err==nil||n!=nil{t.Fatal(n,err)}
 for _,v:=range []int64{-1,math.MaxInt64/int64(time.Millisecond)+1}{if _,err:=(Config{IntervalMillis:v}).interval();err==nil{t.Fatal(v)}}
 loc,err:=time.LoadLocation("America/New_York")
 if err!=nil{t.Fatal(err)}
 for _,tc:=range []struct{month time.Month;day,hours int}{{time.March,7,23},{time.October,31,25}}{
 start:=time.Date(2026,tc.month,tc.day,12,0,0,0,loc)
 end:=start.AddDate(0,0,1)
 if end.Hour()!=12||end.Sub(start)!=time.Duration(tc.hours)*time.Hour{t.Fatal(end)}
 }
}
`)
}

// A zero http.Client.Timeout means no limit, so "0s" must not reach one.
func TestDefensiveExampleTextDuration(t *testing.T) {
	code := exampleBlock(t, "skills/go-defensive/references/TIME-ON-THE-WIRE.md", "### Human-readable duration")
	runExampleTest(t, `package example
import ("fmt"; "testing"; "time")
`+code+`
func TestTimeout(t *testing.T) {
 if got, err := (Config{Timeout: "1m30s"}).timeout(); err != nil || got != 90*time.Second { t.Errorf("timeout(1m30s) = %v, %v; want 1m30s, nil", got, err) }
 for _, in := range []string{"", "5", "0s", "-1s"} {
  if got, err := (Config{Timeout: in}).timeout(); err == nil { t.Errorf("timeout(%q) = %v, want an error", in, got) }
 }
}
`)
}

func TestNumericIteratorExamples(t *testing.T) {
	const path = "skills/go-generics/SKILL.md"
	runExampleTest(t, `package example
import ("iter";"slices";"testing")
`+exampleBlock(t, path, "## Constraints")+exampleBlock(t, path, "## Iteration and Pointer Methods")+`
type count uint64
func (n *count) M(){*n=7}
func identity[T Numeric](n T)T{return n}
func TestFirst(t *testing.T){
 if got,ok:=first(slices.Values([]count{}));ok||got!=0{t.Fatal(got,ok)}
 if got,ok:=first(slices.Values([]count{identity(initialize[count]()),8}));!ok||got!=7{t.Fatal(got,ok)}
}
`)
}

func TestDocResponseBounds(t *testing.T) {
	text := readFile(t, repoRoot(t)+"/skills/go-documentation/references/CONVENTIONS.md")
	_, section, ok := strings.Cut(text, "//\tresp, err := client.Get(endpoint)")
	if !ok {
		t.Fatal("missing response example")
	}
	lines, _, ok := strings.Cut(section, "\nfunc (c *Client) Get(")
	if !ok {
		t.Fatal("missing Get")
	}
	runExampleTest(t, `package example
import ("testing";"net/http";"net/http/httptest";"io";"strings";"errors";"time")
func fetch(client *http.Client,endpoint string)([]byte,error){
 resp,err:=client.Get(endpoint)
`+strings.ReplaceAll(lines, "//\t", "")+`
}
func TestRead(t *testing.T){
 for _,n:=range []int{1<<20,1<<20+1}{
 srv:=httptest.NewTestServer(t,http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){_,_=io.WriteString(w,strings.Repeat("a",n))}))
 client:=srv.Client()
 client.Timeout=5*time.Second
 b,err:=fetch(client,srv.URL)
 if (err!=nil)!=(n>1<<20)||len(b)>1<<20{t.Fatal(n,len(b),err)}
 }
}
`)
}

func TestOptionTypes(t *testing.T) {
	const file = "skills/go-functions/references/OPTIONS-VS-STRUCTS.md"
	runExampleTest(t, `package example
import "testing"
type Server struct{ cfg Config }
`+exampleBlock(t, file, "## Functional Options Implementation")+exampleBlock(t, file, "## Hybrid Approach")+`
func TestOption(t *testing.T){
 if !NewServer(Config{},WithCache(true)).cfg.cache{t.Fatal("option not applied")}
}
`)
}
