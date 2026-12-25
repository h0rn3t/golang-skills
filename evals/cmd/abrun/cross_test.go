package main

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	crossFixture = "package task\n\n// Half returns n/2 rounded down, also for negative n.\nfunc Half(n int) int { panic(\"not implemented\") }\n"
	crossRight   = "package task\n\nfunc Half(n int) int { return n >> 1 }\n"
	crossWrong   = "package task\n\nfunc Half(n int) int { return n / 2 }\n"
	crossHang    = "package task\n\nfunc Half(n int) int {\n\tfor n < 0 {\n\t}\n\treturn n >> 1\n}\n"

	crossStrong = "package task\n\nimport \"testing\"\n\nfunc TestHalf(t *testing.T) {\n\tif got := Half(4); got != 2 {\n\t\tt.Errorf(\"Half(4) = %d\", got)\n\t}\n}\n\nfunc TestHalfNegative(t *testing.T) {\n\tif got := Half(-3); got != -2 {\n\t\tt.Errorf(\"Half(-3) = %d\", got)\n\t}\n}\n"
	crossWeak   = "package task\n\nimport \"testing\"\n\nfunc TestHalf(t *testing.T) {\n\tif got := Half(4); got != 2 {\n\t\tt.Errorf(\"Half(4) = %d\", got)\n\t}\n}\n"
)

func treeOf(code, tests string) *crossTree {
	tree := &crossTree{code: map[string][]byte{"task.go": []byte(code)}, tests: map[string][]byte{}}
	if tests != "" {
		tree.tests["task_test.go"] = []byte(tests)
	}
	return tree
}

func crossCorpus(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "task", "task.go"), crossFixture)
	return dir
}

func TestCrossPairs(t *testing.T) {
	var results []result
	for _, arm := range []string{"a", "b", "c"} {
		for _, task := range []string{"one", "two"} {
			for rep := range 2 {
				results = append(results, result{Arm: arm, Task: task, Rep: rep})
			}
		}
	}
	directions := map[string][]string{}
	for _, p := range crossPairs(results) {
		s, d := results[p[0]], results[p[1]]
		if s.Task != d.Task || s.Rep != d.Rep {
			t.Errorf("pair %+v -> %+v mixes tasks or repetitions", s, d)
		}
		key := s.Task + strconv.Itoa(s.Rep)
		directions[key] = append(directions[key], s.Arm+d.Arm)
	}
	want := []string{"ab", "ac", "ba", "bc", "ca", "cb"}
	for _, key := range []string{"one0", "one1", "two0", "two1"} {
		slices.Sort(directions[key])
		if !slices.Equal(directions[key], want) {
			t.Errorf("directions of %s = %v, want %v", key, directions[key], want)
		}
	}
	if got := crossPairs(results[:1]); len(got) != 0 {
		t.Errorf("crossPairs(one run) = %v, want none", got)
	}
}

func TestCrossTests(t *testing.T) {
	t.Parallel()
	corpus := crossCorpus(t)
	private := "package task\n\nimport \"testing\"\n\nfunc TestShift(t *testing.T) {\n\tif shift(4) != 2 {\n\t\tt.Fail()\n\t}\n}\n"
	trees := map[string]*crossTree{
		"strong":   treeOf(crossRight, crossStrong),
		"weak":     treeOf(crossWrong, crossWeak),
		"private":  treeOf(crossRight+"\nfunc shift(n int) int { return n >> 1 }\n", private),
		"untested": treeOf(crossRight, ""),
		"red":      treeOf(crossWrong, crossStrong),
		"hang":     treeOf(crossHang, crossWeak),
		"skips":    treeOf(crossRight+"\nconst fast = true\n", strings.Replace(crossWeak, "\tif got", "\tif testing.Short() || Half(-3) != -2 {\n\t\tt.Skip()\n\t}\n\tif got", 1)),
		"broken":   treeOf("package task\n\nfunc Half(n int) int { return \"\" }\n", ""),
		"linked":   {err: os.ErrPermission},
		"lost":     nil,
	}
	var results []result
	for _, arm := range slices.Sorted(maps.Keys(trees)) {
		results = append(results, result{Arm: arm, Task: "task", crossTree: trees[arm]})
	}
	got, err := crossTests(options{timeout: time.Minute, parallel: 4}, corpus, results)
	if err != nil {
		t.Fatal(err)
	}
	if want := len(trees) * (len(trees) - 1); len(got) != want {
		t.Fatalf("crossTests() returned %d pairs, want %d", len(got), want)
	}
	byPair := map[string]crossResult{}
	for _, r := range got {
		byPair[r.Source+">"+r.Target] = r
	}
	for _, tt := range []struct {
		pair   string
		status crossStatus
		tests  int
		failed string
		detail string
	}{
		{"weak>strong", crossPass, 1, "", ""},
		{"strong>private", crossPass, 2, "", ""},
		{"strong>weak", crossFail, 2, "TestHalfNegative", "Half(-3) = -1"},
		{"private>strong", crossBuild, 1, "", "undefined: shift"},
		{"strong>broken", crossBuild, 2, "", ""},
		{"untested>strong", crossNoTests, 0, "", ""},
		{"red>strong", crossSelfFailed, 0, "", "Half(-3) = -1"},
		{"strong>hang", crossTimeout, 2, "", ""},
		{"skips>weak", crossIncomplete, 1, "", "no passing event for TestHalf"},
		{"linked>strong", crossRejected, 0, "", "permission"},
		{"strong>linked", crossRejected, 2, "", "permission"},
		{"lost>strong", crossMissing, 0, "", ""},
		{"strong>lost", crossMissing, 2, "", ""},
	} {
		r := byPair[tt.pair]
		if strings.Contains(r.Detail, "=== RUN") {
			t.Errorf("%s detail starts with progress lines: %q", tt.pair, r.Detail)
		}
		if r.Status != tt.status || r.Tests != tt.tests || strings.Join(r.Failed, ",") != tt.failed || !strings.Contains(r.Detail, tt.detail) {
			t.Errorf("%s = %+v, want status %s, %d tests, failed %q, detail with %q", tt.pair, r, tt.status, tt.tests, tt.failed, tt.detail)
		}
	}
}

// Дві реалізації casefile і linkcard відрізняються лише приватними назвами.
// Набори за публічним контрактом проходять в обидва боки без зовнішньої мережі,
// а перевірка приватного поля дає помилку збірки й не змінює оцінки сесій.
func TestCrossPortableSuites(t *testing.T) {
	t.Parallel()
	_, corpus := corpusRoots()
	fixed := func(task string, renames ...string) string {
		t.Helper()
		src, err := os.ReadFile(filepath.Join(corpus, "_golden", task, "fixed.go.txt"))
		if err != nil {
			t.Fatal(err)
		}
		out := strings.NewReplacer(renames...).Replace(string(src))
		if len(renames) > 0 && out == string(src) {
			t.Fatalf("%s: nothing was renamed", task)
		}
		return out
	}
	const comments = `
type rows []Comment

func (r rows) Before(_ context.Context, _ int64, _ Cursor, n int) ([]Comment, error) {
	return r[:min(n, len(r))], nil
}

func many(n int) rows {
	r := make(rows, n)
	for i := range r {
		r[i] = Comment{ID: int64(n - i), CreatedAt: time.Unix(int64(n-i), 0)}
	}
	return r
}
`
	const caseHeader = "package casefile\n\nimport (\n\t\"context\"\n\t\"testing\"\n\t\"time\"\n)\n" + comments
	pageSizes := caseHeader + `
func TestPageSizes(t *testing.T) {
	for limit, want := range map[int]int{0: 100, 1: 1, 99: 99, 100: 100, 101: 100} {
		p, err := ListComments(t.Context(), many(150), 1, Cursor{}, limit)
		if err != nil || len(p.Comments) != want {
			t.Errorf("ListComments(limit %d) = %d comments, %v, want %d", limit, len(p.Comments), err, want)
		}
	}
}
`
	lastPage := caseHeader + `
func TestLastPage(t *testing.T) {
	if p, err := ListComments(t.Context(), many(2), 1, Cursor{}, 2); err != nil || p.Next != (Cursor{}) {
		t.Errorf("ListComments(last page) = %+v, %v, want a zero Next", p, err)
	}
	if p, err := ListComments(t.Context(), many(3), 1, Cursor{}, 2); err != nil || p.Next.ID != 2 {
		t.Errorf("ListComments(first page) = %+v, %v, want Next at comment 2", p, err)
	}
}
`
	loopback := `package linkcard

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoopbackLink(t *testing.T) {
	reached := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer srv.Close()
	if title, err := New().Link(t.Context(), srv.URL); err == nil || title != "" || reached {
		t.Errorf("Link(loopback) = %q, %v, reached %t, want a refusal", title, err, reached)
	}
}
`
	partner := `package linkcard

import (
	"errors"
	"testing"
)

func TestUnknownPartner(t *testing.T) {
	if _, err := New().Partner(t.Context(), "nobody"); !errors.Is(err, ErrUnknownPartner) {
		t.Errorf("Partner(nobody) error = %v, want ErrUnknownPartner", err)
	}
}
`
	private := `package linkcard

import "testing"

func TestPartnerClient(t *testing.T) {
	if New().client == nil {
		t.Error("no client for partner pages")
	}
}
`
	renamed := fixed("linkcard", "publicOnly", "refusePrivate", "maxPage", "pageLimit", "client *http.Client //", "web *http.Client //", "p.client", "p.web", "client: &", "web: &")
	run := func(arm, task, code, tests string) result {
		return result{Arm: arm, Task: task, Build: true, Golden: true, Edited: true, ModelTests: "pass", crossTree: &crossTree{
			code: map[string][]byte{task + ".go": []byte(code)}, tests: map[string][]byte{"own_test.go": []byte(tests)},
		}}
	}
	results := []result{
		run("a", "casefile", fixed("casefile"), pageSizes),
		run("b", "casefile", fixed("casefile", "found", "batch", "results", "report")+"\nconst biggestPage = MaxPage\n", lastPage),
		run("a", "linkcard", fixed("linkcard"), loopback),
		run("b", "linkcard", renamed, partner),
		run("private", "linkcard", fixed("linkcard"), private),
	}
	got, err := crossTests(options{timeout: time.Minute, parallel: 4}, corpus, results)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]crossStatus{
		"casefile a>b": crossPass, "casefile b>a": crossPass,
		"linkcard a>b": crossPass, "linkcard b>a": crossPass,
		"linkcard a>private": crossPass, "linkcard b>private": crossPass,
		"linkcard private>a": crossPass, "linkcard private>b": crossBuild,
	}
	for _, r := range got {
		pair := r.Task + " " + r.Source + ">" + r.Target
		if r.Status != want[pair] || r.Tests != 1 {
			t.Errorf("%s = %+v, want %s with 1 test", pair, r, want[pair])
		}
		delete(want, pair)
	}
	if len(want) != 0 {
		t.Errorf("pairs without a result: %v", want)
	}
	for _, r := range results {
		if resultStatus(r) != "ok " || !r.Golden {
			t.Errorf("%s %s: status %q after the cross tests, want its own score unchanged", r.Task, r.Arm, resultStatus(r))
		}
	}
}

// Дерево збирається без посилань, модульних файлів і надмірних розмірів, а
// тести цілі ніколи не потрапляють до чужого набору.
func TestReadCrossTree(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "task.go"), crossRight)
	writeTestFile(t, filepath.Join(dir, "task_test.go"), crossWeak)
	writeTestFile(t, filepath.Join(dir, "testdata", "in.txt"), "x")
	tree := readCrossTree(dir)
	if tree.err != nil || len(tree.code) != 1 || len(tree.tests) != 2 || string(tree.tests["testdata/in.txt"]) != "x" {
		t.Fatalf("readCrossTree() = %+v, want one source file, one test and its data", tree)
	}
	module := t.TempDir()
	if err := stageCross(module, "task", tree.code, map[string][]byte{"other_test.go": []byte("package task\n")}); err != nil {
		t.Fatal(err)
	}
	if left, err := filepath.Glob(filepath.Join(module, "task", "*_test.go")); err != nil || len(left) != 1 || filepath.Base(left[0]) != "other_test.go" {
		t.Errorf("staged tests = %v, %v, want only the source's other_test.go", left, err)
	}

	secret := filepath.Join(t.TempDir(), "secret")
	writeTestFile(t, secret, "token")
	for name, plant := range map[string]func(dir string) error{
		"file link": func(d string) error { return os.Symlink(secret, filepath.Join(d, "a_test.go")) },
		"dir link":  func(d string) error { return os.Symlink(filepath.Dir(secret), filepath.Join(d, "testdata")) },
		"module":    func(d string) error { return os.WriteFile(filepath.Join(d, "go.mod"), []byte("module x\n"), 0o600) },
		"large file": func(d string) error {
			return os.WriteFile(filepath.Join(d, "x.bin"), make([]byte, maxCrossBytes+1), 0o600)
		},
	} {
		d := t.TempDir()
		if err := plant(d); err != nil {
			t.Fatal(err)
		}
		if tree := readCrossTree(d); tree.err == nil {
			t.Errorf("readCrossTree(%s) error = nil, want a rejected tree", name)
		}
	}
	for _, name := range []string{"../a_test.go", "/tmp/a_test.go", "sub/../../a_test.go", "sub/go.work"} {
		if err := stageCross(t.TempDir(), "task", map[string][]byte{name: nil}); err == nil {
			t.Errorf("stageCross(%q) error = nil, want a refusal", name)
		}
	}
}

// Дочірній процес тесту не переживає прогін, а змінні оператора до коду
// моделі не доходять. Тимчасових каталогів не лишається.
func TestCrossRunIsolation(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("ABRUN_CROSS_SECRET", "token")
	marker := filepath.Join(t.TempDir(), "pid")
	r, err := newCrossRunner(options{timeout: time.Minute}, crossCorpus(t))
	if err != nil {
		t.Fatal(err)
	}
	tests := `package task

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestSecret(t *testing.T) {
	if v := os.Getenv("ABRUN_CROSS_SECRET"); v != "" {
		t.Errorf("the operator's variable reached the test: %q", v)
	}
}

func TestHang(t *testing.T) {
	cmd := exec.Command("sh", "-c", "echo $$ > '` + marker + `'; exec sleep 60")
	cmd.Stdout = os.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Hour)
}
`
	start := time.Now()
	out, timedOut, err := r.run("task", 2*time.Second, map[string][]byte{"task.go": []byte(crossRight), "task_test.go": []byte(tests)})
	if !timedOut || err == nil {
		t.Errorf("run(hanging test) = timed out %v, %v, want a timeout\n%s", timedOut, err, out)
	}
	if !testNames(out, "task", "pass")["TestSecret"] {
		t.Errorf("TestSecret did not pass:\n%s", testOutput(out))
	}
	if took := time.Since(start); took > 40*time.Second {
		t.Errorf("run() returned after %v, want the limit to end it", took)
	}
	pid, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("the test started no child: %v", err)
	}
	if exec.CommandContext(t.Context(), "kill", "-0", strings.TrimSpace(string(pid))).Run() == nil {
		t.Errorf("process %s of the test outlived the run", pid)
	}
	if left, err := filepath.Glob(filepath.Join(temp, "abrun-cross-*")); err != nil || len(left) != 0 {
		t.Errorf("scratch copies left: %v, %v", left, err)
	}
}

// Дерево для пар знімається лише за прапорцем, до прихованих тестів і до
// очищення, і не змінює оцінки сесії.
func TestRunOneCapturesCrossTree(t *testing.T) {
	bin, corpus, model := t.TempDir(), crossCorpus(t), t.TempDir()
	writeTestFile(t, filepath.Join(corpus, "_golden", "task", "golden_test.go"), strings.ReplaceAll(crossStrong, "TestHalf", "TestGoldenHalf"))
	writeTestFile(t, filepath.Join(model, "task.go"), crossRight)
	writeTestFile(t, filepath.Join(model, "task_test.go"), crossWeak)
	writeTestFile(t, filepath.Join(bin, "claude"), "#!/bin/sh\ncp \"$ABRUN_TEST_SOURCE\"/* task/\nprintf '%s\\n' '{\"type\":\"result\",\"result\":\"done\"}'\n")
	if err := os.Chmod(filepath.Join(bin, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("ABRUN_TEST_SOURCE", model)
	o := options{runner: runnerClaude, corpus: corpusImplement, prompt: "Implement %s", timeout: time.Minute}

	plain := runOne(o, corpus, arm{Name: "baseline"}, "task", 0)
	o.crossTests = true
	cross := runOne(o, corpus, arm{Name: "baseline"}, "task", 0)

	if plain.crossTree != nil {
		t.Error("a default run kept a cross tree")
	}
	if cross.crossTree == nil || cross.crossTree.err != nil {
		t.Fatalf("cross tree = %+v, want the session's files", cross.crossTree)
	}
	if got := slices.Sorted(maps.Keys(cross.crossTree.tests)); !slices.Equal(got, []string{"task_test.go"}) {
		t.Errorf("captured tests = %v, want only the session's: no hidden test", got)
	}
	if !plain.Golden || !cross.Golden || resultStatus(plain) != resultStatus(cross) {
		t.Errorf("golden = %v and %v, want -cross-tests to change no score: %s", plain.Golden, cross.Golden, cross.GoFail)
	}
	data, err := json.Marshal(report{Results: []result{cross}})
	if err != nil || strings.Contains(string(data), "cross") {
		t.Errorf("report without -cross-tests = %s, %v, want no cross field", data, err)
	}
}

func TestCrossOptions(t *testing.T) {
	o := options{corpus: corpusReview, runner: runnerClaude, crossTests: true, reps: 1, parallel: 1, timeout: time.Second}
	if err := validateOptions(o); err == nil || !strings.Contains(err.Error(), "-cross-tests requires -corpus implement") {
		t.Errorf("validateOptions(review, -cross-tests) error = %v, want a corpus error", err)
	}
	o.corpus = corpusImplement
	if err := validateOptions(o); err != nil {
		t.Errorf("validateOptions(implement, -cross-tests) error = %v, want nil", err)
	}
}
