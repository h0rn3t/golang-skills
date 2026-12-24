package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// corpusRoots locates the two fixture roots from the test's own package, so the
// check does not depend on a git checkout being present.
func corpusRoots() (refactor, implement string) {
	refactor = filepath.Join("..", "..", "ab")
	return refactor, filepath.Join(refactor, implementDir)
}

// TestCorporaDoNotOverlap pins the property the underscore prefix buys: the
// implementation fixtures are invisible to a refactor run, so the two line
// deltas can never end up in one mean.
func TestCorporaDoNotOverlap(t *testing.T) {
	refactorRoot, implementRoot := corpusRoots()

	refactorTasks, err := findTasks(refactorRoot, "")
	if err != nil {
		t.Fatalf("findTasks(refactor corpus) error = %v, want nil", err)
	}
	if slices.Contains(refactorTasks, implementDir) {
		t.Errorf("findTasks(refactor corpus) = %v, want %s excluded", refactorTasks, implementDir)
	}

	implementTasks, err := findTasks(implementRoot, "")
	if err != nil {
		t.Fatalf("findTasks(implement corpus) error = %v, want nil", err)
	}
	if len(implementTasks) == 0 {
		t.Fatal("findTasks(implement corpus) returned no fixtures")
	}
	for _, task := range implementTasks {
		if slices.Contains(refactorTasks, task) {
			t.Errorf("fixture %q appears in both corpora; golden directories are keyed by name", task)
		}
	}
}

// TestEveryFixtureIsRunnable is the regression test for adding a fixture: a new
// directory without a golden test would otherwise only fail once a paid run had
// already started.
func TestEveryFixtureIsRunnable(t *testing.T) {
	refactorRoot, implementRoot := corpusRoots()

	for _, root := range []string{refactorRoot, implementRoot} {
		tasks, err := findTasks(root, "")
		if err != nil {
			t.Fatalf("findTasks(%q) error = %v, want nil", root, err)
		}
		if err := validateFixtures(root, tasks); err != nil {
			t.Errorf("validateFixtures(%q, %v) error = %v, want nil", root, tasks, err)
		}
	}
}

// goldenModule збирає тимчасовий модуль із задачі та її прихованих тестів і
// повертає його корінь разом зі шляхом до файлу рішення.
func goldenModule(t *testing.T, task string) (work, solution string) {
	t.Helper()
	_, root := corpusRoots()
	work = t.TempDir()
	pkg := filepath.Join(work, task)
	for _, dir := range []string{filepath.Join(root, task), filepath.Join(root, "_golden", task)} {
		if err := os.CopyFS(pkg, os.DirFS(dir)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(work, "go.mod"), []byte("module abeval\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return work, filepath.Join(pkg, task+".go")
}

// TestReferenceSolutionsPassGolden доводить, що прихований тест можна пройти:
// еталонне рішення _golden/<задача>/fixed.go.txt замінює файл задачі, і всі
// перевірки мають бути зеленими. Розширення .txt тримає його поза збіркою.
func TestReferenceSolutionsPassGolden(t *testing.T) {
	_, root := corpusRoots()
	solutions, err := filepath.Glob(filepath.Join(root, "_golden", "*", "fixed.go.txt"))
	if err != nil || len(solutions) == 0 {
		t.Fatalf("no reference solutions under %s: %v", root, err)
	}
	for _, solution := range solutions {
		task := filepath.Base(filepath.Dir(solution))
		t.Run(task, func(t *testing.T) {
			t.Parallel()
			work, target := goldenModule(t, task)
			if err := goCmd(time.Minute, work, "test", "./..."); err == nil {
				t.Error("the untouched fixture passes its golden test")
			}
			if err := os.Rename(filepath.Join(filepath.Dir(target), "fixed.go.txt"), target); err != nil {
				t.Fatal(err)
			}
			if err := goCmd(time.Minute, work, "test", "-race", "-count=5", "./..."); err != nil {
				t.Errorf("reference solution: %v", err)
			}
		})
	}
}

// TestGoldenCatchesControlDefects вносить в еталонне рішення одну відому
// помилку і вимагає, щоб її виявив саме призначений для неї тест.
func TestGoldenCatchesControlDefects(t *testing.T) {
	_, root := corpusRoots()
	for _, tt := range []struct {
		task, defect, old, new, wantFail string
	}{
		{
			"zoning", "start is not clipped", "if from.Before(period.From) {", "if false {",
			"TestApply/launch_clips_the_first_snapshot",
		},
		{
			"zoning", "end is not clipped", "if to.After(period.To) {", "if false {",
			"TestApply/bind_sets_matches_and_clears_the_rest",
		},
		{
			"resend", "check and save are not one step", "\ts.resend.Lock()\n\tdefer s.resend.Unlock()\n", "",
			"TestGoldenResendConcurrent",
		},
	} {
		t.Run(tt.task+" "+tt.defect, func(t *testing.T) {
			t.Parallel()
			fixed, err := os.ReadFile(filepath.Join(root, "_golden", tt.task, "fixed.go.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(fixed), tt.old); n != 1 {
				t.Fatalf("fixed.go.txt contains %q %d times, want 1", tt.old, n)
			}
			work, target := goldenModule(t, tt.task)
			if err := os.WriteFile(target, []byte(strings.Replace(string(fixed), tt.old, tt.new, 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			for run := range 5 {
				err := goCmd(time.Minute, work, "test", "-race", "-count=1", "./...")
				if err == nil {
					t.Fatalf("run %d: the golden test passes with the defect", run)
				}
				if failed := goldenFailedTests(err.Error()); !slices.Contains(failed, tt.wantFail) {
					t.Fatalf("run %d: failed tests = %v, want %s among them\n%v", run, failed, tt.wantFail, err)
				}
			}
		})
	}
}

func TestCorpusPrompt(t *testing.T) {
	if got := corpusPrompt(corpusRefactor, false); got != refactorPrompt {
		t.Errorf("corpusPrompt(%q) = %q, want the refactor prompt", corpusRefactor, got)
	}
	if got := corpusPrompt(corpusImplement, false); got != implementPrompt {
		t.Errorf("corpusPrompt(%q) = %q, want the implement prompt", corpusImplement, got)
	}
	if got := corpusPrompt(corpusReview, false); got != reviewPrompt {
		t.Errorf("corpusPrompt(%q) = %q, want the review prompt", corpusReview, got)
	}
	if got := corpusPrompt(corpusReview, true); got != auditPrompt {
		t.Errorf("corpusPrompt(%q, audit) = %q, want the audit prompt", corpusReview, got)
	}
}

// TestAuditOptions pins -audit to the review corpus and the claude runner:
// the Agent tool it adds is claude's, and only the review corpus has the keys
// an audit is scored against.
func TestAuditOptions(t *testing.T) {
	for _, tt := range []struct {
		name    string
		o       options
		wantErr bool
	}{
		{"review claude", options{corpus: corpusReview, runner: runnerClaude, audit: true, reps: 1, parallel: 1, timeout: time.Second}, false},
		{"implement", options{corpus: corpusImplement, runner: runnerClaude, audit: true, reps: 1, parallel: 1, timeout: time.Second}, true},
		{"review codex", options{corpus: corpusReview, runner: runnerCodex, audit: true, reps: 1, parallel: 1, timeout: time.Second}, true},
	} {
		err := validateOptions(tt.o)
		if (err != nil) != tt.wantErr {
			t.Errorf("validateOptions(%s) error = %v, want error %v", tt.name, err, tt.wantErr)
			continue
		}
		if ee, ok := errors.AsType[exitError](err); tt.wantErr && (!ok || ee.code != 2) {
			t.Errorf("validateOptions(%s) error = %v, want exit code 2", tt.name, err)
		}
	}
}

// TestReviewCorpusIsSeparate pins the same property for the review corpus:
// its fixtures are invisible to the other two runs and share no name with
// them, because every corpus keys its golden directory by fixture name.
func TestReviewCorpusIsSeparate(t *testing.T) {
	refactorRoot, implementRoot := corpusRoots()
	reviewRoot := filepath.Join(refactorRoot, reviewDir)
	reviewTasks, err := findTasks(reviewRoot, "")
	if err != nil {
		t.Fatalf("findTasks(review corpus) error = %v", err)
	}
	for _, root := range []string{refactorRoot, implementRoot} {
		tasks, err := findTasks(root, "")
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(tasks, reviewDir) {
			t.Errorf("findTasks(%q) offers %s as a fixture", root, reviewDir)
		}
		for _, task := range reviewTasks {
			if slices.Contains(tasks, task) {
				t.Errorf("fixture %q appears in the review corpus and under %q", task, root)
			}
		}
	}
}

func TestValidateOptionsRejectsUnknownCorpus(t *testing.T) {
	o := options{corpus: "rewrite", runner: runnerClaude, reps: 1, parallel: 1, timeout: time.Second}

	if err := validateOptions(o); err == nil {
		t.Error("validateOptions(unknown corpus) error = nil, want non-nil")
	}
}

func TestSkillFired(t *testing.T) {
	tests := []struct {
		name   string
		corpus string
		skills []string
		want   bool
	}{
		{name: "refactor owner fired", corpus: corpusRefactor, skills: []string{"go-code-refactor"}, want: true},
		{name: "refactor with another skill only", corpus: corpusRefactor, skills: []string{"go-naming"}, want: false},
		{name: "implement routes to its own owner", corpus: corpusImplement, skills: []string{"go-http"}, want: true},
		{name: "implement reached nothing", corpus: corpusImplement, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := skillFired(tt.corpus, tt.skills); got != tt.want {
				t.Errorf("skillFired(%q, %v) = %v, want %v", tt.corpus, tt.skills, got, tt.want)
			}
		})
	}
}
