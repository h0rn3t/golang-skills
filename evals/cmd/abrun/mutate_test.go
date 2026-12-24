package main

import (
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
	sum.add(&mutationScore{Total: 6, Caught: 3, Tests: true})
	sum.add(&mutationScore{Total: 4})

	const want = "mutants caught: 30% (3/10) over 2 run(s); where the run left tests: 50% (3/6) over 1"
	if got := sum.line(); got != want {
		t.Errorf("mutationSum.line() = %q, want %q", got, want)
	}

	sum.add(&mutationScore{Excluded: []string{"x.go:1 flip build failure"}})
	sum.Unmeasured++
	if got, want := sum.line(), "mutants caught: 30% (3/10) over 3 run(s); where the run left tests: 50% (3/6) over 1; not counted: 1 excluded mutant(s), 1 unmeasured run(s)"; got != want {
		t.Errorf("mutationSum.line() = %q, want %q", got, want)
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

// Мутація, що обриває процес без події тесту, лишає прогін без оцінки, а не
// з «виявленим» дефектом.
func TestMutantWithoutTestEvidenceIsUnmeasured(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	writeTestFile(t, filepath.Join(work, "go.mod"), "module abeval\n\ngo 1.27\n")
	writeTestFile(t, filepath.Join(work, "task", "x.go"), "package task\n\nvar armed bool\n\nfunc arm() { armed = true }\n\nfunc Prepare() {\n\tarm()\n}\n")
	writeTestFile(t, filepath.Join(work, "task", "x_test.go"), "package task\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\tif Prepare(); !armed {\n\t\tos.Exit(3)\n\t}\n\tos.Exit(m.Run())\n}\n\nfunc TestX(t *testing.T) {}\n")
	score, err := scoreMutants(time.Minute, work, "task", 5, true, nil)
	if score != nil || err == nil || !strings.Contains(err.Error(), "lacks test failure evidence") {
		t.Errorf("scoreMutants() = %+v, %v, want no score and the missing evidence named", score, err)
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
