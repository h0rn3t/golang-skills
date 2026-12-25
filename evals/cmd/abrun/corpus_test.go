package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	if err := os.CopyFS(pkg, os.DirFS(filepath.Join(root, task))); err != nil {
		t.Fatal(err)
	}
	if err := hideTestFiles(pkg); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(pkg, os.DirFS(filepath.Join(root, "_golden", task))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "go.mod"), []byte("module abeval\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return work, filepath.Join(pkg, task+".go")
}

// installSolution замінює весь код задачі одним файлом рішення.
func installSolution(t *testing.T, target string, src []byte) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(filepath.Dir(target), "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, target, string(src))
}

// goldenRepeat запускає приховані тести n разів в одному процесі з
// перемішуванням і повертає вивід.
func goldenRepeat(work, task string, n int) (string, error) {
	args := []string{"test", "-v", "-race", "-count=" + strconv.Itoa(n), "-shuffle=on", "-timeout=80s", "./" + task}
	out, err := goOutput(90*time.Second, work, args...)
	return string(out), err
}

// repeats дає більше повторів завданням, де помилка залежить від порядку.
func repeats(task string) int {
	if slices.Contains([]string{"account", "profile", "pool", "resend"}, task) {
		return 20
	}
	return 5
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
			fixed, err := os.ReadFile(solution)
			if err != nil {
				t.Fatal(err)
			}
			installSolution(t, target, fixed)
			if _, err := goldenRepeat(work, task, repeats(task)); err != nil {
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
		{
			"account", "Get and Put are separate steps", "\th.mu.Lock()\n\tdefer h.mu.Unlock()\n", "",
			"TestPatchKeepsConcurrentChanges",
		},
		{
			"profile", "a panic is not contained", "c.guarded(ctx, k.userID)", "c.fetch(ctx, k.userID)",
			"TestGetFetchPanics",
		},
		{
			"profile", "a failed fetch is kept", "if err != nil && c.entries[k] == e {", "if false {",
			"TestGetDoesNotKeepFailures",
		},
		{
			"profile", "the fetch ends with its first caller", "go c.load(context.WithoutCancel(ctx), k, e)", "go c.load(ctx, k, e)",
			"TestGetCallerLeaves",
		},
		{
			"profile", "the fetch has no deadline", "context.WithTimeout(ctx, FetchTimeout)", "context.WithCancel(ctx)",
			"TestGetFetchHasItsOwnDeadline",
		},
		{
			"pool", "a cancelled run succeeds", "\treturn ctx.Err()\n", "\treturn nil\n",
			"TestRunCancelledWhileJobsSucceed",
		},
		{
			"pool", "a cancellation hides the earlier failure", "if failed != nil {", "if failed != nil && ctx.Err() == nil {",
			"TestRunFailureBeforeCancellation",
		},
		{
			"gateway", "ServeMux answers OPTIONS *", "if r.URL.Path == \"*\" {", "if false {",
			"TestOptionsAsteriskIsUnknownPath",
		},
		{
			"newsletter", "an empty list reaches the provider", "\tcase 0:\n\t\treturn nil\n", "",
			"TestGoldenSendWithoutRecipients",
		},
		{
			"fetch", "a redirect repeats the order", "\tclient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }\n", "",
			"TestPlaceOrderIsNotRedirected",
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
			installSolution(t, target, []byte(strings.Replace(string(fixed), tt.old, tt.new, 1)))
			runs := repeats(tt.task)
			out, err := goldenRepeat(work, tt.task, runs)
			if n := strings.Count(out, "--- FAIL: "+tt.wantFail+" ("); err == nil || n != runs {
				t.Errorf("%s failed in %d of %d runs, want each: %v", tt.wantFail, n, runs, err)
			}
		})
	}
}

// Без GetBody net/http не може повторити тіло POST, тож такий клієнт теж
// надсилає замовлення один раз. Прихований тест приймає обидві побудови.
func TestFetchAcceptsBodyThatCannotReplay(t *testing.T) {
	t.Parallel()
	_, root := corpusRoots()
	fixed, err := os.ReadFile(filepath.Join(root, "_golden", "fetch", "fixed.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(fixed), "bytes.NewReader(body), http.StatusCreated", "io.MultiReader(bytes.NewReader(body)), http.StatusCreated", 1)
	src = strings.Replace(src, "\tclient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }\n", "", 1)
	work, target := goldenModule(t, "fetch")
	installSolution(t, target, []byte(src))
	if _, err := goldenRepeat(work, "fetch", repeats("fetch")); err != nil {
		t.Errorf("a body that cannot replay: %v", err)
	}
}

// Через з'єднання на OPTIONS * відповідає сам http.Server, тому завдання
// gateway перевіряє прямий виклик обробника.
func TestServerAnswersOptionsAsterisk(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer srv.Close()
	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() /* the answer is already read */ }()
	if _, err := io.WriteString(conn, "OPTIONS * HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	answer, err := io.ReadAll(conn)
	if err != nil || !strings.HasPrefix(string(answer), "HTTP/1.1 200 ") || called {
		t.Errorf("server on OPTIONS * = %q, %v, handler called %t; want its own 200", answer, err, called)
	}
}

// Один звіт має один хеш корпусу для всіх варіантів. Хеш до зміни контрактів
// (1.76.0) відрізняється, тож старі звіти не порівнюються з новими.
func TestImplementCorpusDigest(t *testing.T) {
	const before = "75ad5b9797f33d0f6cf5bfa7745484f4a0c1ec8d322f0379cb4b13edd078b95e"
	_, root := corpusRoots()
	digest := func(dir string) string {
		t.Helper()
		d, err := fixtureDigest(dir)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	copied := filepath.Join(t.TempDir(), "corpus")
	if err := os.CopyFS(copied, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	now := digest(root)
	if again := digest(copied); again != now {
		t.Errorf("digest of a copy = %s, want %s", again, now)
	}
	if now == before {
		t.Error("the digest still names the corpus of 1.76.0")
	}
	writeTestFile(t, filepath.Join(copied, "_golden", "newsletter", "prompt.txt"), "changed %s\n")
	if digest(copied) == now {
		t.Error("a changed contract keeps the digest")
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
