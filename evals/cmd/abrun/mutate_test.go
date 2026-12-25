package main

import (
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMutants(t *testing.T) {
	tests := []struct {
		name    string
		body    string   // statements of func f(a, b int) int, starting on line 4
		want    []string // "kind line: the mutated line"
		wantErr bool
	}{
		{name: "equal", body: "\t_ = a == b", want: []string{"flip 4: _ = a != b"}},
		{name: "not equal", body: "\t_ = a != b", want: []string{"flip 4: _ = a == b"}},
		{name: "less", body: "\t_ = a < b", want: []string{"flip 4: _ = a >= b", "boundary 4: _ = a <= b"}},
		{name: "less or equal", body: "\t_ = a <= b", want: []string{"flip 4: _ = a > b", "boundary 4: _ = a < b"}},
		{name: "greater", body: "\t_ = a > b", want: []string{"flip 4: _ = a <= b", "boundary 4: _ = a >= b"}},
		{name: "greater or equal", body: "\t_ = a >= b", want: []string{"flip 4: _ = a < b", "boundary 4: _ = a > b"}},
		{
			name: "if is dropped and its condition mutated",
			body: "\tif a > 0 {\n\t\treturn a\n\t}\n\treturn b",
			want: []string{"drop-if 4: if (a > 0) && false {", "flip 4: if a <= 0 {", "boundary 4: if a >= 0 {"},
		},
		{
			name: "if keeps its init statement",
			body: "\tif n := a + b; n != 0 {\n\t\treturn n\n\t}\n\treturn 0",
			want: []string{"drop-if 4: if n := a + b; (n != 0) && false {", "flip 4: if n := a + b; n == 0 {"},
		},
		{
			name: "each site reports its own line",
			body: "\t_ = b\n\n\tif a == 0 {\n\t\treturn 0\n\t}\n\treturn b",
			want: []string{"drop-if 6: if (a == 0) && false {", "flip 6: if a != 0 {"},
		},
		{
			name: "arithmetic and logic are left alone",
			body: "\tok := a*b+a&b > 0 || false\n\t_ = ok\n\treturn a - b",
			want: []string{"flip 4: ok := a*b+a&b <= 0 || false", "boundary 4: ok := a*b+a&b >= 0 || false"},
		},
		{name: "nothing to mutate", body: "\treturn a + b"},
		{name: "source that does not parse", body: "\treturn a +", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			src := "package p\n\nfunc f(a, b int) int {\n" + tt.body + "\n}\n"

			got, err := mutants("p.go", []byte(src))

			if (err != nil) != tt.wantErr {
				t.Fatalf("mutants(%q) error = %v, wantErr %v", tt.body, err, tt.wantErr)
			}
			var lines []string
			for _, m := range got {
				if m.file != "p.go" {
					t.Errorf("mutants(%q) file = %q, want p.go", tt.body, m.file)
				}
				if _, err := parser.ParseFile(token.NewFileSet(), m.file, m.src, parser.SkipObjectResolution); err != nil {
					t.Errorf("mutants(%q) %s at line %d does not parse: %v", tt.body, m.kind, m.line, err)
				}
				mutated := strings.Split(string(m.src), "\n")[m.line-1]
				lines = append(lines, fmt.Sprintf("%s %d: %s", m.kind, m.line, strings.TrimSpace(mutated)))
			}
			if !slices.Equal(lines, tt.want) {
				t.Errorf("mutants(%q) =\n%s\nwant\n%s", tt.body, strings.Join(lines, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestPickMutants(t *testing.T) {
	ten := make([]mutant, 10)
	for i := range ten {
		ten[i].line = i
	}
	tests := []struct {
		name  string
		limit int
		want  []int // the lines picked
	}{
		{name: "under the limit keeps all", limit: 12, want: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}},
		{name: "at the limit keeps all", limit: 10, want: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}},
		{name: "over the limit samples evenly", limit: 3, want: []int{0, 3, 6}},
		{name: "one", limit: 1, want: []int{0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []int
			for _, m := range pickMutants(ten, tt.limit) {
				got = append(got, m.line)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("pickMutants(10 mutants, %d) lines = %v, want %v", tt.limit, got, tt.want)
			}
		})
	}
}

// clampSource has six mutation sites: a drop, a flip and a boundary move on
// each of its two guards. clampTests reach the first guard and the middle of
// the range, so they miss the second guard and both boundary moves.
const (
	clampSource = `package task

// Clamp returns v limited to [0, 10].
func Clamp(v int) int {
	if v < 0 {
		return 0
	}
	if v > 10 {
		return 10
	}
	return v
}
`
	clampTests = `package task

import "testing"

func TestClamp(t *testing.T) {
	if got := Clamp(5); got != 5 {
		t.Errorf("Clamp(5) = %d, want 5", got)
	}
	if got := Clamp(-3); got != 0 {
		t.Errorf("Clamp(-3) = %d, want 0", got)
	}
}
`
)

func TestScoreMutants(t *testing.T) {
	tests := []struct {
		name    string
		tests   string // task_test.go, or "" for a run that left none
		limit   int
		want    mutationScore
		wantErr bool
	}{
		{
			name: "tests catch what they reach", tests: clampTests, limit: 20,
			want: mutationScore{Total: 6, Caught: 3, Tests: true, Survived: []string{"task.go:5 boundary", "task.go:8 drop-if", "task.go:8 boundary"}},
		},
		{
			name: "the limit samples the sites", tests: clampTests, limit: 2,
			want: mutationScore{Total: 2, Caught: 1, Tests: true, Survived: []string{"task.go:8 drop-if"}},
		},
		{name: "no tests catch nothing", limit: 20, want: mutationScore{Total: 6}},
		{
			name:  "red tests are not scored",
			tests: strings.Replace(clampTests, "got != 5", "got != 6", 1), limit: 20, wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			work := t.TempDir()
			writeTestFile(t, filepath.Join(work, "go.mod"), "module abeval\n\ngo 1.27\n")
			writeTestFile(t, filepath.Join(work, "task", "task.go"), clampSource)
			if tt.tests != "" {
				writeTestFile(t, filepath.Join(work, "task", "task_test.go"), tt.tests)
			}

			got, err := scoreMutants(time.Minute, work, "task", tt.limit, tt.tests != "", nil)

			if (err != nil) != tt.wantErr {
				t.Fatalf("scoreMutants(limit %d) error = %v, wantErr %v", tt.limit, err, tt.wantErr)
			}
			if err == nil && (got.Total != tt.want.Total || got.Caught != tt.want.Caught || got.Tests != tt.want.Tests || !slices.Equal(got.Survived, tt.want.Survived)) {
				t.Errorf("scoreMutants(limit %d) = %+v, want %+v", tt.limit, *got, tt.want)
			}
			// The run's tree is what the golden test is overlaid on next.
			if left, err := os.ReadFile(filepath.Join(work, "task", "task.go")); err != nil || string(left) != clampSource {
				t.Errorf("scoreMutants(limit %d) left task.go = %q, err = %v; want the source untouched", tt.limit, left, err)
			}
		})
	}
}

// TestRunOneScoresMutants pins where the score is taken: after the session,
// while its tests are still in the tree, and without disturbing the golden run.
func TestRunOneScoresMutants(t *testing.T) {
	const goldenTest = `package task

import "testing"

func TestGoldenClamp(t *testing.T) {
	if got := Clamp(12); got != 10 {
		t.Fatalf("Clamp(12) = %d, want 10", got)
	}
}
`
	for _, tt := range []struct {
		name    string
		mutants int
		want    *mutationScore
	}{
		{name: "flag set", mutants: 20, want: &mutationScore{Total: 6, Caught: 3, Tests: true}},
		{name: "flag off"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bin, corpus, model := t.TempDir(), t.TempDir(), t.TempDir()
			cli := filepath.Join(bin, "claude")
			writeTestFile(t, cli, "#!/bin/sh\nset -eu\ncp \"$ABRUN_TEST_SOURCE\"/*.go task/\nprintf '%s\\n' '{\"type\":\"result\",\"result\":\"done\"}'\n")
			if err := os.Chmod(cli, 0o700); err != nil { // the fake CLI has to be executable
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("ABRUN_TEST_SOURCE", model)
			writeTestFile(t, filepath.Join(corpus, "task/task.go"), "package task\n\n// Clamp returns v limited to [0, 10].\nfunc Clamp(v int) int { panic(\"not implemented\") }\n")
			writeTestFile(t, filepath.Join(corpus, "_golden/task/golden_test.go"), goldenTest)
			writeTestFile(t, filepath.Join(model, "task.go"), clampSource)
			writeTestFile(t, filepath.Join(model, "task_test.go"), clampTests)

			got := runOne(options{runner: runnerClaude, prompt: "Implement %s", timeout: time.Minute, mutants: tt.mutants, raceTests: tt.mutants > 0}, corpus, arm{Name: "baseline"}, "task", 0)

			if status := resultStatus(got); status != "ok " {
				t.Fatalf("runOne(mutants %d) status = %q, want ok: %s %s", tt.mutants, status, got.Err, got.GoFail)
			}
			if (got.Mutation == nil) != (tt.want == nil) || got.MutationUnmeasured != "" {
				t.Fatalf("runOne(mutants %d) mutation = %+v, unmeasured = %q; want %+v", tt.mutants, got.Mutation, got.MutationUnmeasured, tt.want)
			}
			if tt.want != nil && (got.Mutation.Total != tt.want.Total || got.Mutation.Caught != tt.want.Caught || got.Mutation.Tests != tt.want.Tests) {
				t.Errorf("runOne(mutants %d) mutation = %+v, want %+v", tt.mutants, *got.Mutation, *tt.want)
			}
		})
	}
}

func TestMutationSum(t *testing.T) {
	var sum mutationSum
	if got := sum.line(); got != "" {
		t.Errorf("mutationSum{}.line() = %q, want it empty when nothing was measured", got)
	}

	sum.add(nil)
	sum.add(&mutationScore{Total: 6, Caught: 3, Tests: true, Evidence: mutationComplete})
	sum.add(&mutationScore{Total: 4, Evidence: mutationComplete})

	const want = "mutants caught: 30% (3/10) over 2 run(s); where the run left tests: 50% (3/6) over 1"
	if got := sum.line(); got != want {
		t.Errorf("mutationSum.line() = %q, want %q", got, want)
	}
}

// Звіт до появи полів evidence та attempts читається, але повноти не доводить.
func TestMutationInOldReport(t *testing.T) {
	var old report
	if err := json.Unmarshal([]byte(`{"results":[{"arm":"baseline","task":"pool","build":true,"golden":true,"edited":true,"mutation":{"total":2,"caught":1,"tests":true,"excluded":["x.go:1 flip build failure"],"survived":["x.go:2 flip"]}}]}`), &old); err != nil {
		t.Fatal(err)
	}
	summary := summarizeArm(old, "baseline")
	want := "mutants caught: 50% (1/2) over 1 run(s); where the run left tests: 50% (1/2) over 1; mutants not counted: excluded 1; coverage: complete 0 run(s), partial 0, unknown 1, unmeasured 0"
	if got := summary.Mutation.line(); got != want {
		t.Errorf("line(old report) = %q\nwant %q", got, want)
	}
	if got := protocolSummary(old, "baseline").MutationRead; got != 0 {
		t.Errorf("MutationRead(old report) = %d, want 0", got)
	}
}

// Змішаний набір: повний, перерваний, без оцінки та без надійного знаменника.
func TestMutationTotalsAgree(t *testing.T) {
	run := func(arm, task string, m *mutationScore, unmeasured string) result {
		return result{Arm: arm, Task: task, Build: true, Golden: true, Edited: true, Mutation: m, MutationUnmeasured: unmeasured}
	}
	full := &mutationScore{Total: 4, Caught: 3, Tests: true, Evidence: mutationComplete}
	cut := &mutationScore{Total: 2, Caught: 1, Tests: true, Evidence: mutationPartial, Attempts: []mutationAttempt{
		{Outcome: mutantCaught}, {Outcome: mutantSurvived}, {Outcome: mutantUncertain, Reason: reasonTimeout}, {Outcome: mutantNotRun, Reason: reasonInterrupted},
	}}
	none := &mutationScore{Tests: true, Evidence: mutationPartial, Attempts: []mutationAttempt{{Outcome: mutantUncertain, Reason: reasonPanic}}}
	rep := report{Results: []result{
		run("baseline", "pool", full, ""), run("baseline", "pool", cut, "restore failed"),
		run("baseline", "fetch", none, ""), run("baseline", "gateway", nil, "tests fail"),
		run(referenceArm, "pool", full, ""),
	}}
	for arm, want := range map[string]string{
		"baseline":   "mutants caught: 66% (4/6) over 3 run(s); where the run left tests: 66% (4/6) over 3; mutants not counted: not_run interrupted 1, uncertain panic 1, uncertain timeout 1; coverage: complete 1 run(s), partial 2, unknown 0, unmeasured 1",
		referenceArm: "mutants caught: 75% (3/4) over 1 run(s); where the run left tests: 75% (3/4) over 1",
	} {
		summary := summarizeArm(rep, arm)
		if got := summary.Mutation.line(); got != want {
			t.Errorf("%s line = %q\nwant %q", arm, got, want)
		}
		var total, caught, runs int
		for _, s := range summary.MutationTasks {
			total, caught, runs = total+s.Total, caught+s.Caught, runs+s.Runs+s.Unmeasured
		}
		if all := summary.Mutation; total != all.Total || caught != all.Caught || runs != all.Runs+all.Unmeasured {
			t.Errorf("%s tasks add up to %d/%d over %d, want %d/%d over %d", arm, caught, total, runs, all.Caught, all.Total, all.Runs+all.Unmeasured)
		}
	}
	const tasks = "mutants by task: fetch — (incomplete), gateway — (incomplete), pool 4/6 (incomplete)"
	if got := mutationTasksLine(summarizeArm(rep, "baseline").MutationTasks); got != tasks {
		t.Errorf("mutationTasksLine() = %q, want %q", got, tasks)
	}
}

// Контрольні мутації: межа інтервалу та обов'язковий виклик. Сильний набір
// виявляє обидві, слабкий перевіряє лише середину інтервалу.
func TestBoundaryAndEffectMutants(t *testing.T) {
	t.Parallel()
	const stub = "package task\n\ntype Log interface{ Add(int) }\n\nfunc Record(l Log, from, to, at int) bool { panic(\"not implemented\") }\n"
	const source = `package task

type Log interface{ Add(int) }

func Record(l Log, from, to, at int) bool {
	inside := from <= at && at < to
	if inside {
		l.Add(at)
	}
	return inside
}
`
	const header = `package task

import (
	"slices"
	"testing"
)

type spy struct{ added []int }

func (s *spy) Add(n int) { s.added = append(s.added, n) }

`
	const weak = header + `func TestRecord(t *testing.T) {
	if !Record(&spy{}, 3, 7, 5) || Record(&spy{}, 3, 7, 1) || Record(&spy{}, 3, 7, 9) {
		t.Error("Record() reports the wrong side of [3, 7)")
	}
	_ = slices.Equal[[]int]
}
`
	const strong = header + `func TestRecord(t *testing.T) {
	for at, want := range map[int]bool{2: false, 3: true, 6: true, 7: false} {
		s := &spy{}
		if got := Record(s, 3, 7, at); got != want {
			t.Errorf("Record(%d) = %t, want %t", at, got, want)
		}
		if want && !slices.Equal(s.added, []int{at}) || !want && len(s.added) != 0 {
			t.Errorf("Record(%d) added %v", at, s.added)
		}
	}
}
`
	score := func(tests string, limit int) *mutationScore {
		t.Helper()
		work := t.TempDir()
		writeTestFile(t, filepath.Join(work, "go.mod"), "module abeval\n\ngo 1.27\n")
		writeTestFile(t, filepath.Join(work, "task", "task.go"), source)
		writeTestFile(t, filepath.Join(work, "task", "task_test.go"), tests)
		got, err := scoreMutants(time.Minute, work, "task", limit, true, map[string]string{"task.go": stub})
		if err != nil {
			t.Fatalf("scoreMutants() error = %v", err)
		}
		return got
	}
	const sites = 6 // flip і boundary для двох порівнянь, drop-if, drop-call
	if got := score(strong, 20); got.Total != sites || got.Caught != sites || len(got.Survived)+len(got.Excluded) != 0 {
		t.Errorf("strong suite = %+v, want all %d caught", *got, sites)
	}
	want := []string{"task.go:6 boundary", "task.go:6 boundary", "task.go:7 drop-if", "task.go:8 drop-call"}
	if got := score(weak, 20); got.Total != sites || got.Caught != sites-len(want) || !slices.Equal(got.Survived, want) {
		t.Errorf("weak suite = %+v, want survivors %v", *got, want)
	}
	first, second := score(weak, 3), score(weak, 3)
	if first.Total != 3 || !slices.Equal(first.Survived, second.Survived) || first.Caught != second.Caught {
		t.Errorf("two samples of 3 = %+v and %+v, want the same sites", *first, *second)
	}
}

// scoreOne оцінює пакет task з одним файлом коду та одним файлом тестів.
func scoreOne(t *testing.T, limit int, code, tests string) (*mutationScore, error) {
	t.Helper()
	work := t.TempDir()
	writeTestFile(t, filepath.Join(work, "go.mod"), "module abeval\n\ngo 1.27\n")
	writeTestFile(t, filepath.Join(work, "task", "x.go"), code)
	writeTestFile(t, filepath.Join(work, "task", "x_test.go"), tests)
	return scoreMutants(time.Minute, work, "task", limit, true, nil)
}

func attemptText(s *mutationScore) string {
	var out []string
	for _, a := range s.Attempts {
		out = append(out, strings.TrimSpace(a.Kind+" "+a.Outcome+" "+a.Reason))
	}
	return strings.Join(out, "; ")
}

// Три місця мутації: тест виявляє перше, друге обриває процес до тестів,
// третє лишається непоміченим.
const (
	threeSites = `package task

var armed, seen bool

func arm() { armed = true }

func note() { seen = true }

func First() bool { return true }

func Prepare() {
	arm()
	note()
}
`
	threeTests = `package task

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if Prepare(); !armed {
		os.Exit(3)
	}
	os.Exit(m.Run())
}

func TestFirst(t *testing.T) {
	if !First() {
		%s
	}
}
`
)

func TestUncertainMutantKeepsTheSeries(t *testing.T) {
	t.Parallel()
	got, err := scoreOne(t, 5, threeSites, fmt.Sprintf(threeTests, `t.Error("First() = false")`))
	if err != nil {
		t.Fatalf("scoreMutants() error = %v", err)
	}
	const want = "flip-return caught; drop-call uncertain no_test_failure; drop-call survived"
	if attemptText(got) != want || got.Caught != 1 || got.Total != 2 || got.Sites != 3 || got.Evidence != mutationPartial {
		t.Errorf("scoreMutants() = %+v, want 1/2 of 3 sites, partial, %q", *got, want)
	}
	var sum mutationSum
	sum.add(got)
	if line := sum.line(); !strings.Contains(line, "50% (1/2)") || !strings.Contains(line, "uncertain no_test_failure 1") || !strings.Contains(line, "partial 1") {
		t.Errorf("line() = %q, want 1/2, the uncertain mutant and the partial coverage", line)
	}
}

// Тест замінює файл каталогом, тож відновити джерело неможливо.
func TestFailedRestoreKeepsMeasuredMutants(t *testing.T) {
	t.Parallel()
	got, err := scoreOne(t, 5, threeSites, fmt.Sprintf(threeTests, `_ = os.Remove("x.go")
		_ = os.Mkdir("x.go", 0o700)
		t.Error("First() = false")`))
	if err == nil || !strings.Contains(err.Error(), "restore after mutant x.go:9") {
		t.Fatalf("scoreMutants() error = %v, want the failed restore named", err)
	}
	const want = "flip-return caught; drop-call not_run interrupted; drop-call not_run interrupted"
	if got == nil || attemptText(got) != want || got.Caught != 1 || got.Total != 1 || got.Evidence != mutationPartial {
		t.Errorf("scoreMutants() = %+v, want the first result kept and %q", got, want)
	}
}

func TestMutantReasonsWithoutDenominator(t *testing.T) {
	t.Parallel()
	const spin = "package task\n\nvar stop bool\n\nfunc halt() { stop = true }\n\nfunc Run() {\n\thalt()\n}\n"
	for _, tt := range []struct{ name, code, tests, want, evidence string }{
		{
			"build failure", "package task\n\nfunc F() error {\n\tvar err error\n\treturn err\n}\n",
			"package task\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) {\n\tif F() != nil {\n\t\tt.Fatal()\n\t}\n}\n",
			"drop-error excluded build_failure", mutationComplete,
		},
		{
			"panic outside a test", spin,
			"package task\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) {\n\tif Run(); !stop {\n\t\tpanic(\"not stopped\")\n\t}\n\tm.Run()\n}\n\nfunc TestX(t *testing.T) {}\n",
			"drop-call uncertain panic", mutationPartial,
		},
		{
			"timeout", spin,
			"package task\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestX(t *testing.T) {\n\tfor Run(); !stop; {\n\t\ttime.Sleep(time.Millisecond)\n\t}\n}\n",
			"drop-call uncertain timeout", mutationPartial,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := scoreOne(t, 5, tt.code, tt.tests)
			if err != nil {
				t.Fatalf("scoreMutants() error = %v", err)
			}
			if attemptText(got) != tt.want || got.Total != 0 || got.Caught != 0 || got.Evidence != tt.evidence {
				t.Errorf("scoreMutants() = %+v, want no denominator and %q", *got, tt.want)
			}
			var sum mutationSum
			sum.add(got)
			if line := sum.line(); strings.Contains(line, "%") {
				t.Errorf("line() = %q, want no percentage", line)
			}
		})
	}
}

// Обидві межі casefile: `limit > MaxPage` за рівності присвоює те саме
// значення, а `limit < 1` змінює поведінку для limit = 1.
func TestCasefileBoundaries(t *testing.T) {
	t.Parallel()
	const code = "package task\n\nconst MaxPage = 100\n\nfunc Page(limit int) int {\n\tif limit < 1 || limit > MaxPage {\n\t\tlimit = MaxPage\n\t}\n\treturn limit\n}\n"
	const tests = "package task\n\nimport \"testing\"\n\nfunc TestPage(t *testing.T) {\n\tfor in, want := range map[int]int{0: 100, 1: 1, 99: 99, 100: 100, 101: 100} {\n\t\tif got := Page(in); got != want {\n\t\t\tt.Errorf(\"Page(%d) = %d, want %d\", in, got, want)\n\t\t}\n\t}\n}\n"
	got, err := scoreOne(t, 20, code, tests)
	if err != nil {
		t.Fatalf("scoreMutants() error = %v", err)
	}
	const want = "drop-if caught; flip caught; boundary caught; flip caught; boundary excluded equivalent"
	if attemptText(got) != want || got.Caught != 4 || got.Total != 4 || got.Evidence != mutationComplete {
		t.Errorf("scoreMutants() = %+v, want %q", *got, want)
	}
}

func TestEquivalentBoundaries(t *testing.T) {
	for _, tt := range []struct {
		name, body string // statements of func f(n, max int, x float64, s []int)
		want       int
	}{
		{"variable limit", "if n > max {\n\t\tn = max\n\t}", 1},
		{"reversed operands", "if 10 <= n {\n\t\tn = 10\n\t}", 1},
		{"other limit", "if n > max {\n\t\tn = 10\n\t}", 0},
		{"float keeps the sign of zero", "if x > 0 {\n\t\tx = 0\n\t}", 0},
		{"another effect in the body", "if n > max {\n\t\tn = max\n\t\tg()\n\t}", 0},
		{"a call in the condition", "if n > max || g() {\n\t\tn = max\n\t}", 0},
		{"else branch", "if n > max {\n\t\tn = max\n\t} else {\n\t\tn++\n\t}", 0},
		{"package variable", "if shared > max {\n\t\tshared = max\n\t}", 0},
		{"element of a slice", "if s[0] > max {\n\t\ts[0] = max\n\t}", 0},
		{"return instead of an assignment", "if n > max {\n\t\treturn\n\t}", 0},
	} {
		src := "package p\n\nimport \"example.com/missing\"\n\nvar shared int\n\nfunc g() bool { return missing.Do() }\n\nfunc f(n, max int, x float64, s []int) {\n\t" + tt.body + "\n}\n"
		if got := len(equivalentBoundaries(map[string]string{"p.go": src})); got != tt.want {
			t.Errorf("%s: equivalentBoundaries() found %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestChangedMutationSites(t *testing.T) {
	old := "package p\nfunc old() bool {return true}\n"
	src := old + "func f(err error) (bool,error){println(1);return false,err}\n"
	ms, err := changedMutants("x.go", old, src)
	if err != nil || len(ms) != 3 {
		t.Fatal(len(ms), err)
	}
	for _, m := range ms {
		if m.line != 3 {
			t.Fatal(m)
		}
	}
	if ms, err = changedMutants("x.go", src, src); err != nil || len(ms) != 0 {
		t.Fatal(ms, err)
	}
}

func TestInvalidMutationDoesNotEarnCredit(t *testing.T) {
	work := t.TempDir()
	writeTestFile(t, filepath.Join(work, "go.mod"), "module abeval\n\ngo 1.27\n")
	writeTestFile(t, filepath.Join(work, "task", "x.go"), "package task\nfunc F() error{var err error; return err}\n")
	writeTestFile(t, filepath.Join(work, "task", "x_test.go"), `package task;import "testing";func TestF(t *testing.T){if F()!=nil{t.Fatal()}}`)
	score, err := scoreMutants(time.Minute, work, "task", 2, true, nil)
	if err != nil || score.Caught != 0 || score.Total != 0 || len(score.Excluded) != 1 {
		t.Fatalf("%+v %v", score, err)
	}
}
