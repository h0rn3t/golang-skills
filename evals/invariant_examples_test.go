package evals_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// requireExampleFailure запускає приклад із внесеною помилкою і вимагає, щоб
// його провалив саме названий тест, а не збірка.
func requireExampleFailure(t *testing.T, code, test string) {
	t.Helper()
	requireExampleOutput(t, code, "--- FAIL: "+test)
}

// requireExampleOutput вимагає, щоб приклад завершився помилкою з цим текстом.
func requireExampleOutput(t *testing.T, code, want string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"go.mod": "module example\n\ngo 1.27\n", "example_test.go": code} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-timeout=30s", "./...")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), want) {
		t.Errorf("defective example: error = %v, want a failure with %q\n%s", err, want, out)
	}
}

// replaceOnce вносить одну контрольну помилку.
func replaceOnce(t *testing.T, code, from, to string) string {
	t.Helper()
	if n := strings.Count(code, from); n != 1 {
		t.Fatalf("%q occurs %d times, want 1", from, n)
	}
	return strings.Replace(code, from, to, 1)
}

func TestInvariantGuidance(t *testing.T) {
	contract := guidanceSection(t, "go-code/SKILL.md", "### Contract Table", "### Declaration Budget")
	requireGuidance(t, contract, "changes state", "repeated calls", "#check-and-act-in-one-step", "other owners' data", "#partial-failure")
	expectations := guidanceSection(t, "go-testing/SKILL.md", "## What Earns a Test", "## ")
	requireGuidance(t, expectations, "holds for every implementation of the contract", "leaves a choice open", "only internal state shows an effect", "separate test file", "give the reason in a comment")
	requireGuidance(t, guidanceSection(t, "go-concurrency/SKILL.md", "## Check and Act in One Step", "## "), "covers one process", "replicas", "Count the effects")
	requireGuidance(t, guidanceSection(t, "go-context/SKILL.md", "## Shared Requests", "## "), "One caller leaves", "last caller leaves", "source hangs", "source panics", "does not choose")
	requireGuidance(t, guidanceSection(t, "go-defensive/SKILL.md", "### Overlap of Half-Open Periods", "## "), "apart, touching, nested and partly overlapping", "empty, reversed or outside")
}

func TestPartialFailureExample(t *testing.T) {
	code := `package example

import (
	"context"
	"errors"
	"testing"
)

type memDB struct {
	password map[string]string
	sessions map[string]int
	endErr   error
}

func newMemDB() *memDB {
	return &memDB{
		password: map[string]string{"ann": "old", "bob": "old"},
		sessions: map[string]int{"ann": 1, "bob": 1},
	}
}

func (d *memDB) endSessions(_ context.Context, owner string) error {
	if d.endErr != nil {
		return d.endErr
	}
	d.sessions[owner] = 0
	return nil
}

type Accounts struct{ db *memDB }

func NewAccounts(db *memDB) *Accounts { return &Accounts{db: db} }

func (a *Accounts) ChangePassword(ctx context.Context, owner, current, next string) error {
	if a.db.password[owner] != current {
		return errors.New("wrong password")
	}
	a.db.password[owner] = next
	return a.db.endSessions(ctx, owner)
}

` + exampleBlock(t, "skills/go-testing/references/TEST-PATTERNS.md", "### Partial failure")
	runExampleTest(t, code)
	const test = "TestChangePasswordSessionsDown"
	end := "\treturn a.db.endSessions(ctx, owner)"
	requireExampleFailure(t, replaceOnce(t, code, end, "\t_ = a.db.endSessions(ctx, owner)\n\treturn nil"), test)
	requireExampleFailure(t, replaceOnce(t, code, end, "\tclear(a.db.sessions)\n"+end), test)
}

func TestCheckAndActExample(t *testing.T) {
	code := `package example

import (
	"maps"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var _ = maps.DeleteFunc[map[int]int]

type Cooldown struct {
	mu    sync.Mutex
	every time.Duration
	last  map[string]time.Time
}

func newCooldown() *Cooldown {
	return &Cooldown{every: time.Minute, last: map[string]time.Time{}}
}

` + exampleBlock(t, "skills/go-concurrency/SKILL.md", "## Check and Act in One Step") + `
func sends(replicas ...*Cooldown) int64 {
	var sent atomic.Int64
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	now := time.Now()
	for i := range 10 {
		ready.Add(1)
		done.Go(func() {
			ready.Done()
			<-start
			if replicas[i%len(replicas)].Begin("ann", now) {
				sent.Add(1)
			}
		})
	}
	ready.Wait()
	close(start)
	done.Wait()
	return sent.Load()
}

func TestOneProcess(t *testing.T) {
	c := newCooldown()
	if got := sends(c); got != 1 {
		t.Errorf("10 concurrent callers sent %d, want 1", got)
	}
	if !c.Begin("bob", time.Now()) {
		t.Error("Begin(bob) = false after ann acted, want true")
	}
	if !c.Begin("ann", time.Now().Add(time.Minute)) {
		t.Error("Begin(ann) = false after the cooldown, want true")
	}
}

// Only the map shows that expired keys do not stay in memory.
func TestExpiredKeysAreRemoved(t *testing.T) {
	c := newCooldown()
	start := time.Now()
	for i := range 100 {
		c.Begin(strconv.Itoa(i), start)
	}
	c.Begin("active", start.Add(time.Second))
	if c.Begin("active", start.Add(time.Minute)) {
		t.Error("Begin(active) = true 59s after it acted, want false")
	}
	if len(c.last) != 1 {
		t.Errorf("%d keys kept after 100 expired, want 1", len(c.last))
	}
}

// The mutex says nothing about another replica: each one admits a caller.
func TestReplicasDoNotShareTheLimit(t *testing.T) {
	if got := sends(newCooldown(), newCooldown()); got != 2 {
		t.Errorf("two replicas sent %d, want 2", got)
	}
}
`
	runExampleTest(t, code)
	// Дві окремо захищені операції не дають гонки даних, але пропускають дублі.
	requireExampleFailure(t, replaceOnce(t, code, "\tc.last[key] = now",
		"\tc.mu.Unlock()\n\ttime.Sleep(20 * time.Millisecond)\n\tc.mu.Lock()\n\tc.last[key] = now"), "TestOneProcess")
}

// Окремо захищені Get і Put не дають гонки даних, але гублять зміну.
func TestAtomicUpdateExample(t *testing.T) {
	code := `package example

import (
	"context"
	"sync"
	"testing"
	"time"
)

type Record struct{ Phone, Name string }

// store is safe for concurrent use. Its first Get returns only after another
// caller has saved, or after a wait that a serialized caller needs.
type store struct {
	mu     sync.Mutex
	rec    Record
	gets   int
	loaded chan struct{}
	saved  chan struct{}
}

func (s *store) Get(context.Context, string) (Record, error) {
	s.mu.Lock()
	r := s.rec
	s.gets++
	first := s.gets == 1
	s.mu.Unlock()
	if first {
		close(s.loaded)
		select {
		case <-s.saved:
		case <-time.After(100 * time.Millisecond):
		}
	}
	return r, nil
}

func (s *store) Put(_ context.Context, r Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rec = r
	select {
	case s.saved <- struct{}{}:
	default:
	}
	return nil
}

type Settings struct {
	mu    sync.Mutex
	store *store
}

` + exampleBlock(t, "skills/go-concurrency/SKILL.md", "An update that reads a record") + `
func TestUpdateKeepsBothChanges(t *testing.T) {
	st := &store{loaded: make(chan struct{}), saved: make(chan struct{}, 1)}
	s := &Settings{store: st}
	var wg sync.WaitGroup
	wg.Go(func() { _ = s.Update(t.Context(), "7", func(r *Record) { r.Phone = "1" }) })
	<-st.loaded
	wg.Go(func() { _ = s.Update(t.Context(), "7", func(r *Record) { r.Name = "Ann" }) })
	wg.Wait()
	if want := (Record{Phone: "1", Name: "Ann"}); st.rec != want {
		t.Errorf("record = %+v, want %+v", st.rec, want)
	}
}
`
	runExampleTest(t, code)
	requireExampleFailure(t, replaceOnce(t, code, "\ts.mu.Lock()\n\tdefer s.mu.Unlock()\n\tr, err :=", "\tr, err :="), "TestUpdateKeepsBothChanges")
}

// Дві політики паніки: без відновлення передумова стоїть поруч із прикладом, а
// guarded віддає помилку всім очікувачам і дозволяє наступне завантаження.
func TestSharedPanicPolicies(t *testing.T) {
	shared := readFile(t, filepath.Join(repoRoot(t), "skills/go-context/references/SHARED-REQUESTS.md"))
	intro, _, _ := strings.Cut(shared, "```go")
	requireGuidance(t, strings.Join(strings.Fields(intro), " "), "Precondition: `load` must not panic", "does not recover", "ends the process", "If the contract promises an error instead")
	requireGuidance(t, guidanceSection(t, "go-concurrency/SKILL.md", "`process` must honor", "For variable-size"), "must not panic", "ends the process")
	cache := strings.Join(strings.Fields(guidanceSection(t, "go-performance/references/CACHING.md", "4. **Share one load", "5. **Bound")), " ")
	requireGuidance(t, cache, "its own goroutine", "every caller gets an error", "recover around the load alone", "then wake the waiters")
	requireGuidance(t, guidanceSection(t, "go-performance/references/CACHING.md", "3. **Invalidate after commit", "4. **Share one load"), "`Forget`", "count did not change")
	requireGuidance(t, guidanceSection(t, "go-defensive/SKILL.md", "## Panic and Recover", "## Must"), "around that call only", "must not panic")

	code := `package example

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

` + exampleBlock(t, "skills/go-context/references/SHARED-REQUESTS.md", "# Shared Requests") + "\n" +
		exampleBlock(t, "skills/go-defensive/references/PANIC-RECOVER.md", "## Recover Around a Shared Call") + `
func TestPanicReachesEveryWaiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		loads := 0
		s := &Shared{limit: time.Minute, calls: map[string]*call{}, load: func(_ context.Context, key string) (string, error) {
			loads++
			if loads == 1 {
				time.Sleep(time.Second)
				panic("secret detail")
			}
			return key + "!", nil
		}}
		errs := make([]error, 3)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() { _, errs[i] = s.Get(t.Context(), "k") })
		}
		wg.Wait()
		for i, err := range errs {
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Errorf("caller %d error = %v, want one without the panic text", i, err)
			}
		}
		if got, err := s.Get(t.Context(), "k"); got != "k!" || err != nil || loads != 2 {
			t.Errorf("next Get() = %q, %v after %d loads, want k! from a second load", got, err, loads)
		}
	})
}
`
	guarded := replaceOnce(t, code, "s.load(ctx, key)", "guarded(ctx, s.load, key)")
	runExampleTest(t, guarded)
	requireExampleOutput(t, code, "panic: secret detail") // без guarded паніка завершує процес
}

func TestLimitExamples(t *testing.T) {
	code := `package example

import (
	"encoding/json/v2"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

var ErrAmount = errors.New("amount out of range")

func Charge(body []byte, save func(cents int) error) error {
	var in struct {
		Cents int ` + "`json:\"cents\"`" + `
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return errors.Join(ErrAmount, err)
	}
	if in.Cents < 1 || in.Cents > 500 {
		return ErrAmount
	}
	return save(in.Cents)
}

func Ready(last, now time.Time, every time.Duration) bool {
	return now.Sub(last) >= every
}

func List(rows []string, size int) []string {
	if size < 1 || size > 50 {
		size = 50
	}
	return rows[:min(size, len(rows))]
}

type Reminder struct {
	last time.Time
	send func()
}

func NewReminder(send func()) *Reminder { return &Reminder{send: send} }

func (r *Reminder) Remind() {
	now := time.Now()
	if !r.last.IsZero() && now.Sub(r.last) < time.Minute {
		return
	}
	r.last = now
	r.send()
}

` + exampleBlock(t, "skills/go-testing/references/TEST-PATTERNS.md", "### Limits")
	runExampleTest(t, code)
	for _, control := range []struct{ old, new, test string }{
		{"in.Cents < 1", "in.Cents < 0", "TestChargeLimits"},
		{"in.Cents < 1", "in.Cents <= 1", "TestChargeLimits"},
		{"in.Cents > 500", "in.Cents >= 500", "TestChargeLimits"},
		{"in.Cents > 500", "in.Cents > 501", "TestChargeLimits"},
		{"\treturn save(in.Cents)", "\tif in.Cents == 2 {\n\t\t_ = save(in.Cents)\n\t}\n\treturn save(in.Cents)", "TestChargeLimits"},
		{"\t\treturn ErrAmount\n", "\t\t_, _ = save(in.Cents), save(in.Cents)\n\t\treturn ErrAmount\n", "TestChargeLimits"},
		{"return errors.Join(ErrAmount, err)", "in.Cents = 500", "TestChargeLimits"},
		{"now.Sub(last) >= every", "now.Sub(last) > every", "TestReadyInterval"},
		{"size < 1 ", "size < 0 ", "TestListSize"},
		{"size < 1 ", "size <= 1 ", "TestListSize"},
		{"size < 1 ", "size == 2 || size < 1 ", "TestListSize"},
		{"size > 50 ", "size > 51 ", "TestListSize"},
		{"< time.Minute {", "<= time.Minute {", "TestRemindAgain"},
		{"< time.Minute {", "< time.Minute-time.Second {", "TestRemindAgain"},
		{"< time.Minute {", "< time.Minute-1 {", "TestRemindAgain"},
	} {
		t.Run(control.new, func(t *testing.T) {
			t.Parallel()
			requireExampleFailure(t, replaceOnce(t, code, control.old, control.new), control.test)
		})
	}
}

func TestDependencyFailureExamples(t *testing.T) {
	code := `package example

import (
	"encoding/json/jsontext"
	"errors"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func Notify(save, send func() error) error {
	if err := save(); err != nil {
		return err
	}
	return send()
}

func NewHandler(remove func(id string) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			w.Header().Set("Allow", http.MethodDelete)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write([]byte("{\"error\": \"method not allowed\"}"))
			return
		}
		if err := remove(strings.TrimPrefix(r.URL.Path, "/items/")); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

` + exampleBlock(t, "skills/go-testing/references/TEST-PATTERNS.md", "### Dependency failures")
	runExampleTest(t, code)
	// Параметр медіатипу і 500 без Content-Type контракт дозволяє.
	allowed := replaceOnce(t, code, `"application/json")
			w.W`, `"application/json; charset=utf-8")
			w.W`)
	runExampleTest(t, replaceOnce(t, allowed, `http.Error(w, "internal error", http.StatusInternalServerError)`, "w.WriteHeader(http.StatusInternalServerError)"))
	for _, control := range []struct{ old, new, test string }{
		{"\tif err := save(); err != nil {\n\t\treturn err\n\t}\n\treturn send()", "\treturn errors.Join(save(), send())", "TestNotifyStoreDown"},
		{"\t\tif err := remove(strings.TrimPrefix(r.URL.Path, \"/items/\")); err != nil {\n\t\t\thttp.Error(w, \"internal error\", http.StatusInternalServerError)\n\t\t\treturn\n\t\t}\n", "\t\t_ = remove(strings.TrimPrefix(r.URL.Path, \"/items/\"))\n", "TestDeleteStoreDown"},
		{"\t\t\tw.Header().Set(\"Allow\", http.MethodDelete)\n", "", "TestMethodNotAllowed"},
		{"\"Content-Type\", \"application/json\"", "\"Content-Type\", \"text/plain\"", "TestMethodNotAllowed"},
	} {
		requireExampleFailure(t, replaceOnce(t, code, control.old, control.new), control.test)
	}
}

func TestOverlapExample(t *testing.T) {
	code := `package example

import (
	"testing"
	"time"
)

type Period struct{ From, To time.Time }

` + exampleBlock(t, "skills/go-defensive/SKILL.md", "### Overlap of Half-Open Periods") + `
func span(from, to int) Period {
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	return Period{day.AddDate(0, 0, from), day.AddDate(0, 0, to)}
}

func TestOverlap(t *testing.T) {
	for _, tt := range []struct {
		name string
		a, b Period
		want Period
		ok   bool
	}{
		{"apart", span(0, 2), span(5, 7), Period{}, false},
		{"touching", span(0, 3), span(3, 7), Period{}, false},
		{"nested", span(0, 9), span(3, 7), span(3, 7), true},
		{"partly overlapping", span(2, 5), span(3, 7), span(3, 5), true},
		{"equal", span(3, 7), span(3, 7), span(3, 7), true},
	} {
		for _, pair := range [][2]Period{{tt.a, tt.b}, {tt.b, tt.a}} {
			got, ok := overlap(pair[0], pair[1])
			if ok != tt.ok || ok && got != tt.want {
				t.Errorf("%s: overlap(%v, %v) = %v, %t, want %v, %t", tt.name, pair[0], pair[1], got, ok, tt.want, tt.ok)
			}
		}
	}
}
`
	runExampleTest(t, code)
	requireExampleFailure(t, replaceOnce(t, code, "a.From.Before(a.To)\n}", "!a.To.Before(a.From)\n}"), "TestOverlap")
}

func TestSharedRequestExample(t *testing.T) {
	code := `package example

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

` + exampleBlock(t, "skills/go-context/references/SHARED-REQUESTS.md", "# Shared Requests") + `
// source answers after delay or stops when its context ends.
type source struct {
	delay    time.Duration
	started  int
	finished error
}

func (s *source) load(ctx context.Context, key string) (string, error) {
	s.started++
	select {
	case <-time.After(s.delay):
		s.finished = nil
		return key + "!", nil
	case <-ctx.Done():
		s.finished = ctx.Err()
		return "", ctx.Err()
	}
}

func newShared(s *source) *Shared {
	return &Shared{load: s.load, limit: time.Minute, calls: map[string]*call{}}
}

func TestFirstCallerLeaves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := &source{delay: 10 * time.Second}
		shared := newShared(src)
		first, cancel := context.WithCancel(t.Context())
		var firstErr error
		go func() { _, firstErr = shared.Get(first, "k") }()
		synctest.Wait()
		var got string
		var err error
		go func() { got, err = shared.Get(t.Context(), "k") }()
		synctest.Wait()
		cancel()
		synctest.Wait()
		if !errors.Is(firstErr, context.Canceled) {
			t.Errorf("first caller error = %v, want Canceled at once", firstErr)
		}
		synctest.Sleep(10 * time.Second)
		if got != "k!" || err != nil || src.started != 1 {
			t.Errorf("second caller = %q, %v after %d loads, want k! from one load", got, err, src.started)
		}
	})
}

func TestLastCallerLeaves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := &source{delay: 10 * time.Second}
		shared := newShared(src)
		ctx, cancel := context.WithCancel(t.Context())
		for range 2 {
			go func() { _, _ = shared.Get(ctx, "k") }()
		}
		synctest.Wait()
		cancel()
		synctest.Wait()
		if !errors.Is(src.finished, context.Canceled) {
			t.Errorf("load ended with %v after the last caller left, want Canceled", src.finished)
		}
		if got, err := shared.Get(t.Context(), "k"); got != "k!" || err != nil || src.started != 2 {
			t.Errorf("next caller = %q, %v after %d loads, want k! from a second load", got, err, src.started)
		}
	})
}

func TestSourceHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shared := newShared(&source{delay: 24 * time.Hour})
		start := time.Now()
		_, err := shared.Get(t.Context(), "k")
		if took := time.Since(start); !errors.Is(err, context.DeadlineExceeded) || took != time.Minute {
			t.Errorf("Get() error = %v after %v, want DeadlineExceeded after 1m", err, took)
		}
	})
}
`
	runExampleTest(t, code)
	requireExampleFailure(t, replaceOnce(t, code, "context.WithoutCancel(ctx)", "ctx"), "TestFirstCallerLeaves")
	requireExampleFailure(t, replaceOnce(t, code, "c.waiters == 0", "c.waiters < 0"), "TestLastCallerLeaves")
}

func TestSharedLoadExamples(t *testing.T) {
	code := `package example

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
)

type call struct {
	done  chan struct{}
	value string
	err   error
}

type Loader struct {
	mu    sync.Mutex
	calls map[string]*call
	load  func(ctx context.Context, key string) (string, error)
}

func NewLoader(load func(ctx context.Context, key string) (string, error)) *Loader {
	return &Loader{calls: map[string]*call{}, load: load}
}

func (l *Loader) Get(ctx context.Context, key string) (string, error) {
	l.mu.Lock()
	c, joined := l.calls[key]
	if !joined {
		c = &call{done: make(chan struct{})}
		l.calls[key] = c
		go l.run(context.WithoutCancel(ctx), key, c)
	}
	l.mu.Unlock()
	select {
	case <-c.done:
		return c.value, c.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (l *Loader) run(ctx context.Context, key string, c *call) {
	defer func() {
		if r := recover(); r != nil {
			c.err = fmt.Errorf("load %q panicked", key)
		}
		l.mu.Lock()
		delete(l.calls, key)
		l.mu.Unlock()
		close(c.done)
	}()
	c.value, c.err = l.load(ctx, key)
}

` + exampleBlock(t, "skills/go-testing/references/TEST-PATTERNS.md", "### Shared load")
	runExampleTest(t, code)
	for _, control := range []struct{ name, old, new, want string }{
		{"caller cancels the load", "context.WithoutCancel(ctx)", "ctx", `remaining caller = "v", context canceled`},
		{"callers ignore their context", "case <-ctx.Done():", "case <-context.WithoutCancel(ctx).Done():", "left = <nil>, joined = <nil>, late = <nil>"},
		{"joined callers ignore their context", "\tselect {", "\tif joined {\n\t\t<-c.done\n\t\treturn c.value, c.err\n\t}\n\tselect {", "left = context canceled, joined = <nil>, late = <nil>"},
		{"joined callers check their context only on entry", "\tselect {", "\tif joined {\n\t\tif ctx.Err() != nil {\n\t\t\treturn \"\", ctx.Err()\n\t\t}\n\t\t<-c.done\n\t\treturn c.value, c.err\n\t}\n\tselect {", "left = context canceled, joined = <nil>, late = context canceled"},
		{"failure is kept", "\t\tdelete(l.calls, key)\n", "", "after 1 loads, want v from a second load"},
		{"panic is hidden", `c.err = fmt.Errorf("load %q panicked", key)`, `_ = fmt.Errorf("load %q panicked", key)`, "callers of the failed load got [<nil> <nil> <nil>]"},
		{"success becomes a failure", "r != nil {", "r != nil || c.err == nil {", `remaining caller = "v", load "k" panicked`},
	} {
		t.Run(control.name, func(t *testing.T) {
			t.Parallel()
			requireExampleOutput(t, replaceOnce(t, code, control.old, control.new), control.want)
		})
	}
}

func TestClientRequestExamples(t *testing.T) {
	requireGuidance(t, guidanceSection(t, "go-testing/references/INTEGRATION.md", "## Client Requests", "```go"), "only for identifiers that the contract refuses", "report the gap", "Do not require the status text", "Do not assert an error class for a damaged 201 body or an unexpected 200 unless the contract gives one")
	code := `package example

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func Fetch(ctx context.Context, transport http.RoundTripper, id string) (string, error) {
	if id == "" || id == "." || id == ".." {
		return "", fmt.Errorf("fetch %q: invalid identifier", id)
	}
	var err error
	for range 3 {
		var body string
		var retry bool
		if body, retry, err = send(ctx, transport, id); !retry {
			return body, err
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}
	return "", err
}

func send(ctx context.Context, transport http.RoundTripper, id string) (body string, retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docs.test/docs/"+url.PathEscape(id), nil)
	if err != nil {
		return "", false, err
	}
	resp, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return "", true, fmt.Errorf("fetch %q: %w", id, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("fetch %q: status %d", id, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	return string(data), false, err
}

` + exampleBlock(t, "skills/go-testing/references/INTEGRATION.md", "## Client Requests")
	const (
		status  = `fmt.Errorf("fetch %q: status %d", id, resp.StatusCode)`
		refusal = "\tif id == \"\" || id == \".\" || id == \"..\" {\n\t\treturn \"\", fmt.Errorf(\"fetch %q: invalid identifier\", id)\n\t}\n"
		refused = "\t\t{\"\", nil}, {\".\", nil}, {\"..\", nil}, // refused by this contract\n"
	)
	runExampleTest(t, code)
	// Інший допустимий текст помилки. Без рядка заборонених ідентифікаторів тест
	// приймає і клієнта, що їх надсилає: заборона походить лише з контракту.
	runExampleTest(t, replaceOnce(t, code, status, `fmt.Errorf("%d %s for %s", resp.StatusCode, http.StatusText(resp.StatusCode), id)`))
	// Контракт дозволяє менше трьох спроб і будь-який регістр цифр у %2F.
	runExampleTest(t, replaceOnce(t, code, "for range 3 {", "for range 1 {"))
	runExampleTest(t, replaceOnce(t, code, "url.PathEscape(id)", `strings.ReplaceAll(url.PathEscape(id), "%2F", "%2f")`))
	unrestricted := replaceOnce(t, code, refusal, "")
	runExampleTest(t, replaceOnce(t, unrestricted, refused, ""))

	for _, control := range []struct{ name, old, new, want string }{
		{"refused identifiers are sent", refusal, "", `Fetch("..") requested path segments ["" "docs" ".."]`},
		{"path is not escaped", "url.PathEscape(id)", `strings.ReplaceAll(url.PathEscape(id), "%2F", "/")`, `Fetch("a/b") requested path segments ["" "docs" "a" "b"]`},
		{"path is escaped twice", "url.PathEscape(id)", "url.PathEscape(url.PathEscape(id))", `Fetch("a/b") requested path segments ["" "docs" "a%2Fb"]`},
		{"a fourth attempt is sent", "for range 3 {", "for range 4 {", "after 4 sends, want connection reset after 1 to 3"},
		{"cancellation is ignored", "\t\tif ctx.Err() != nil {\n\t\t\treturn \"\", ctx.Err()\n\t\t}\n", "", "cancelled true: error = "},
		{"transport error is lost", "fetch %q: %w", "fetch %q: %v", "cancelled false: error = "},
		{"error has no identifier", status, `fmt.Errorf("status %d", resp.StatusCode)`, "want one with doc-7 and 404"},
		{"error has no status", status, `fmt.Errorf("fetch %q: refused", id)`, "want one with doc-7 and 404"},
	} {
		t.Run(control.name, func(t *testing.T) {
			t.Parallel()
			requireExampleOutput(t, replaceOnce(t, code, control.old, control.new), control.want)
		})
	}
}
