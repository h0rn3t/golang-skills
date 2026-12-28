# Test patterns

> Sources: Go 1.27 standard library and linked owner guidance.
> Authority: project policy and examples.
> Last verified: 2026-12-25

## Contents

- [Golden files](#golden-files)
- [Parallel comparisons](#parallel-comparisons)
- [Fake time](#fake-time)
- [Limits](#limits)
- [Dependency failures](#dependency-failures)
- [Shared load](#shared-load)
- [Partial failure](#partial-failure)

### Golden files

If exact bytes are required and too long for a literal, store `want` in
`testdata/<name>.golden`. Examples include rendered reports, generated code
and command output. Require an explicit flag for writes.

```go
var update = flag.Bool("update", false, "rewrite testdata/*.golden from current output")

func TestRender(t *testing.T) {
	got := Render(order)
	golden := filepath.Join("testdata", "order.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("Render(order) differs from %s:\n got: %q\nwant: %q", golden, got, want)
	}
}
```

Use `go test -update` to record current output. Check the first recording
by hand. Treat every later rewrite as a change to expected output.
[Review the diff](../../go-linting/SKILL.md#holding-the-bar).

If both implementations still run during a port or rewrite, prefer a fuzz
target. Give both implementations the same input. Compare the results.

### Parallel comparisons

When go-cmp is already available, use a literal oracle for independent cases.

```go
func TestFields(t *testing.T) {
    for _, tc := range []struct {
        name, input string
        want        []string
    }{
        {"spaces", "a  b", []string{"a", "b"}},
        {"tabs", "a\tb", []string{"a", "b"}},
    } {
        t.Run(tc.name, func(t *testing.T) {
            t.Parallel()
            if diff := cmp.Diff(tc.want, strings.Fields(tc.input)); diff != "" {
                t.Errorf("Fields(-want +got)\n%s", diff)
            }
        })
    }
}
```

### Fake time

```go
func TestDeadline(t *testing.T) {
    synctest.Test(t, func(t *testing.T) {
        ctx, cancel := context.WithTimeout(t.Context(), time.Second)
        defer cancel()
        synctest.Sleep(time.Second)
        if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
            t.Fatalf("deadline error = %v", ctx.Err())
        }
    })
}
```

### Limits

Take the limits from the contract and write them as literals. Here `Charge`
accepts 1 to 500 cents and `Ready` allows one action per interval. `List`
returns 1 to 50 rows and uses 50 for any other size. Store more rows than the
largest page. With fewer rows, a wrong limit can return the same result.
`Remind` can send again once a full minute has passed since the last message.
Use fake time and new state for each wait, and count the messages.

```go
func TestChargeLimits(t *testing.T) {
	for _, tt := range []struct {
		body  string
		saves int
		want  error
	}{
		{`{"cents": 0}`, 0, ErrAmount},
		{`{"cents": 1}`, 1, nil},
		{`{"cents": 2}`, 1, nil},
		{`{"cents": 499}`, 1, nil},
		{`{"cents": 500}`, 1, nil},
		{`{"cents": 501}`, 0, ErrAmount},
		{`{"cents": "500"}`, 0, ErrAmount}, // the wrong JSON type is not a number to guess
	} {
		saved := 0
		err := Charge([]byte(tt.body), func(int) error { saved++; return nil })
		if !errors.Is(err, tt.want) || saved != tt.saves {
			t.Errorf("Charge(%s) = %v with %d saves, want %v with %d", tt.body, err, saved, tt.want, tt.saves)
		}
	}
}

func TestReadyInterval(t *testing.T) {
	last := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		every, passed time.Duration
		want          bool
	}{
		{time.Minute, time.Minute - 1, false},
		{time.Minute, time.Minute, true},
		{time.Minute, time.Minute + 1, true},
		{0, 0, true}, // a zero interval never waits
	} {
		if got := Ready(last, last.Add(tt.passed), tt.every); got != tt.want {
			t.Errorf("Ready(%v after, every %v) = %t, want %t", tt.passed, tt.every, got, tt.want)
		}
	}
}

func TestListSize(t *testing.T) {
	rows := make([]string, 60)
	for _, tt := range []struct{ size, want int }{{0, 50}, {1, 1}, {2, 2}, {49, 49}, {50, 50}, {51, 50}} {
		if got := len(List(rows, tt.size)); got != tt.want {
			t.Errorf("List(60 rows, size %d) = %d rows, want %d", tt.size, got, tt.want)
		}
	}
}

func TestRemindAgain(t *testing.T) {
	for _, tt := range []struct {
		wait time.Duration
		want int
	}{{time.Minute - 1, 1}, {time.Minute, 2}, {time.Minute + 1, 2}} {
		synctest.Test(t, func(t *testing.T) {
			sent := 0
			r := NewReminder(func() { sent++ })
			r.Remind()
			synctest.Sleep(tt.wait)
			r.Remind()
			if sent != tt.want {
				t.Errorf("two calls %v apart sent %d reminders, want %d", tt.wait, sent, tt.want)
			}
		})
	}
}
```

### Dependency failures

Make the dependency fail before the effect that depends on it. Check the error
and count the effect. A handler must not report success for a failed delete.
Only the 405 in this example promises JSON and allows only DELETE.

```go
func TestNotifyStoreDown(t *testing.T) {
	errDown := errors.New("store down")
	sent := 0
	err := Notify(func() error { return errDown }, func() error { sent++; return nil })
	if !errors.Is(err, errDown) || sent != 0 {
		t.Errorf("Notify() = %v with %d messages, want %v and none", err, sent, errDown)
	}
}

func TestDeleteStoreDown(t *testing.T) {
	h := NewHandler(func(string) error { return errors.New("disk full") })
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/items/7", nil))
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "disk full") {
		t.Errorf("DELETE with the store down = %d %q, want 500 without the cause", w.Code, w.Body)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	h := NewHandler(func(string) error { return nil })
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/items/7", nil))
	sent := w.Result().Header // the headers as sent, without later changes
	allow := strings.Split(strings.ReplaceAll(sent.Get("Allow"), " ", ""), ",")
	if w.Code != http.StatusMethodNotAllowed || !slices.Equal(allow, []string{"DELETE"}) {
		t.Errorf("POST = %d, Allow %q, want 405 and DELETE", w.Code, allow)
	}
	media, _, err := mime.ParseMediaType(sent.Get("Content-Type"))
	if err != nil || media != "application/json" || !jsontext.Value(w.Body.Bytes()).IsValid() {
		t.Errorf("POST body = %q as %q (%v), want JSON", w.Body, media, err)
	}
}
```

### Shared load

Block the load and wait until every caller has joined it. Test cancellation and
panic separately. Here `Get` runs one load per key and keeps no failure. A caller
whose context ends leaves at once. A panic in the load is an error for all callers.

```go
func TestCallerLeavesLoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		l := NewLoader(func(ctx context.Context, _ string) (string, error) {
			<-release
			return "v", ctx.Err() // fails if a caller's cancellation reaches the load
		})
		ctx, cancel := context.WithCancel(t.Context())
		var got string
		var left, joined, late, stayed error
		go func() { _, left = l.Get(ctx, "k") }() // starts the load
		synctest.Wait()
		go func() { _, joined = l.Get(ctx, "k") }()
		go func() { got, stayed = l.Get(t.Context(), "k") }()
		synctest.Wait()
		cancel()
		go func() { _, late = l.Get(ctx, "k") }() // arrives with a cancelled context
		synctest.Wait()
		if !errors.Is(left, context.Canceled) || !errors.Is(joined, context.Canceled) || !errors.Is(late, context.Canceled) {
			t.Errorf("before the load ends: left = %v, joined = %v, late = %v, want Canceled", left, joined, late)
		}
		close(release)
		synctest.Wait()
		if got != "v" || stayed != nil {
			t.Errorf("remaining caller = %q, %v, want v", got, stayed)
		}
	})
}

func TestLoadPanics(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release, loads := make(chan struct{}), 0
		l := NewLoader(func(context.Context, string) (string, error) {
			if loads++; loads == 1 {
				<-release
				panic("bad answer")
			}
			return "v", nil
		})
		errs := make([]error, 3)
		for i := range errs {
			go func() { _, errs[i] = l.Get(t.Context(), "k") }()
		}
		synctest.Wait()
		close(release)
		synctest.Wait()
		if slices.Contains(errs, nil) {
			t.Errorf("callers of the failed load got %v, want an error for each", errs)
		}
		if got, err := l.Get(t.Context(), "k"); got != "v" || err != nil || loads != 2 {
			t.Errorf("next Get() = %q, %v after %d loads, want v from a second load", got, err, loads)
		}
	})
}
```

### Partial failure

If an operation makes two writes without a transaction, make the second write
fail. Check the returned error, the state after the first write and the data of
another owner. Take the expected state from the contract. If the contract does
not define it, report that gap instead of copying what the code does.

Here the contract stores the new password first and then ends the sessions.

```go
func TestChangePasswordSessionsDown(t *testing.T) {
	errDown := errors.New("sessions down")
	db := newMemDB() // ann and bob each have password "old" and one session
	db.endErr = errDown
	err := NewAccounts(db).ChangePassword(t.Context(), "ann", "old", "new")
	if !errors.Is(err, errDown) {
		t.Errorf("ChangePassword() error = %v, want %v: ann must learn that old sessions remain", err, errDown)
	}
	if got := db.password["ann"]; got != "new" {
		t.Errorf("ann's password = %q, want %q", got, "new")
	}
	if got := db.sessions["bob"]; got != 1 {
		t.Errorf("bob's sessions = %d, want 1", got)
	}
}
```
