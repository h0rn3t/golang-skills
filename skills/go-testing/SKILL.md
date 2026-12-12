---
name: go-testing
description: Use when writing, reviewing or explaining Go tests, including synctest, httptest, fake clocks, stub responses, table-driven tests, subtests, t.Parallel, helpers, doubles and cmp.Diff. For test setup alone use go-testing without go-http. Benchmarks belong to go-performance.
---

# Go Testing

> Diff examples use `github.com/google/go-cmp`, in a module that already
> requires it.

## Resource Routing

- `references/TEST-ORGANIZATION.md` - Read when choosing or naming test doubles, structuring packages, black-box tests, or larger test suites, or when a parent test fails over subtests that all pass.
- `references/VALIDATION-APIS.md` - Read when designing an exported validation function or a `*test` package that other packages' tests call.
- `references/INTEGRATION.md` - Read when testing external services, HTTP handlers, databases, or long-running setup.
- `../go-http/references/JSON-V2.md` - Read when testing JSON v2 defaults, migration compatibility, or golden bytes.

## What Earns a Test

> **Normative**: A test exists for the bug it catches. Before writing a test
> or a case, name the plausible change to the code that turns it red; one that
> no such change can fail is not written. Scope: the tests this task writes —
> an existing passing test stays unless the user asks
> ([Holding the Bar](../go-linting/SKILL.md#holding-the-bar)).

- **Through the contract.** Call the exported entry point and assert what the
  documentation promises. An unexported helper gets its own test only when
  the entry point cannot reach its inputs (a parser, money arithmetic).
  Observe through the contract too: after `Create`, a `Get`, not a `SELECT`
  on the table behind it.
- **`want` comes from outside the code**: a literal or a hand-checked
  fixture, never the function under test, its helpers, or the same formula —
  `want := Total(a, b)` repeats the implementation, including its defects.
- **One case per input class, plus each boundary**: nil and empty, one and
  many, the limit and one past it, each error path. A row that takes the same
  branch with the same class of input as another is a duplicate.
- **Nothing that cannot break on its own**: a getter or setter, a constructor
  that only assigns, a pass-through to the standard library or a dependency,
  a restated constant, generated code, or what the compiler checks —
  `var _ Store = (*memStore)(nil)` proves the interface. For a constant, test
  what depends on it: not `MaxRetries == 5` but five attempts and no sixth.
- **No mock echo.** Asserting that a double received what the code handed it
  proves the wiring, not the behavior: assert the observable result, through a
  fake ([TEST-ORGANIZATION.md](references/TEST-ORGANIZATION.md#test-double-types)).
  A spy stays where the call is the contract — an email sent, an event emitted.
  Where the package has the real store too, the cases live in one
  `func testStore(t *testing.T, s Store)` run against the fake and, under the
  `integration` tag, the real store; a case only the fake passes is a bug in
  the fake.
- **Coverage is a question, not a target.** An uncovered line asks which bug
  would go unnoticed there; when the answer is none, it stays uncovered.

Before closing, mutate the body in your head: a wrong constant or comparison,
the other branch, a dropped side effect, a zero-value return, a missing nil,
empty, or unauthorized check. Each needs a test that turns red; the one none
catches is the missing case. Review runs the same probe for real
([go-code-review](../go-code-review/SKILL.md#testing)).

---

## Use the Toolchain's Test APIs

> **Normative**: Prefer the standard-library helper over hand-rolled setup and
> teardown. Each one below removes a class of flake.

| Instead of | Use |
|---|---|
| `context.Background()` in a test | `t.Context()`; work inside `t.Cleanup` uses `context.WithoutCancel(t.Context())`, since `t.Context()` is cancelled before cleanups run |
| `httptest.NewServer` + `defer srv.Close()` | `httptest.NewTestServer(t, h)` — registers cleanup; only `srv.Client()` reaches it until `srv.Start()` (below) |
| Real waits for timeout paths | `synctest.Sleep` inside a bubble (fake clock), from the test goroutine only: it calls `synctest.Wait`, which panics with `wait already in progress` when two goroutines reach it at once, so a goroutine the code under test starts sleeps with `time.Sleep` |
| A logger or command under test writing to `os.Stdout`/`os.Stderr` | `slog.New(slog.NewTextHandler(t.Output(), nil))` — printed with its test, on failure or `-v`; a `fmt.Println` in the test itself is `t.Log` |
| Ad-hoc temp dir for output to keep | `t.ArtifactDir()` with `go test -artifacts -outputdir=DIR` — otherwise removed after the test |
| An `io.Reader` parameter or a package variable added so a test can fix `crypto/rand` output | `cryptotest.SetGlobalRandom(t, seed)` (`testing/cryptotest`) — deterministic `crypto/rand` for that test; process-wide, so not in a parallel test |

```go
func TestFetch(t *testing.T) {
    srv := httptest.NewTestServer(t, http.HandlerFunc(handle))
    client := srv.Client() // starts the in-memory server and fills srv.URL
    got, err := Fetch(t.Context(), client, srv.URL)
    if err != nil {
        t.Fatalf("Fetch(%q) error = %v, want nil", srv.URL, err)
    }
    if got != want {
        t.Errorf("Fetch(%q) = %q, want %q", srv.URL, got, want)
    }
}
```

`NewTestServer` serves over an in-memory network, so it works inside a
`synctest` bubble — and only `srv.Client()` reaches it. Its `srv.URL` is
`http://example.com` (empty until the first `Client()` call starts the server),
so code that builds its own client from that URL talks to the real
example.com instead of the handler. When the code under test dials `srv.URL`
with a client of its own, `srv.Start()` puts the same server on loopback and
keeps the registered cleanup and the handler-panic failure:

```go
srv := httptest.NewTestServer(t, http.HandlerFunc(handle))
srv.Start() // FetchURL builds its own client: listen on 127.0.0.1
got, err := FetchURL(t.Context(), srv.URL)
```

Inside a `synctest.Test` bubble the clock is fake and starts at 2000-01-01 UTC;
time advances only when every goroutine in the bubble is durably blocked. That
turns a two-second timeout test into a microsecond one, deterministically.
`go fix -testingcontext ./...` rewrites the `context.WithCancel` form.

---

## Useful Test Failures

> **Normative**: Test failures must be diagnosable without reading the test
> source.

Every failure message must include: function name, inputs, actual (got), and
expected (want). Use the format `YourFunc(%v) = %v, want %v`.

```go
t.Errorf("Add(2, 3) = %d, want %d", got, 5)
```

---

## Assertions: Match the Repository

> **Project policy**: `testify/assert` and `testify/require` are allowed,
> including in new projects. Follow the user's choice and existing repository
> conventions; do not replace working assertions just to change style. With
> no chosen convention, default to standard comparisons; for structured values
> use `cmp.Diff` when the module already requires `github.com/google/go-cmp`,
> otherwise `reflect.DeepEqual`, `slices.Equal`, or `maps.Equal`. A test never
> adds a module dependency. Enable `testifylint` when using testify.
> [go-style-core](../go-style-core/SKILL.md) owns the house-style rule.

Use `assert` for independent checks that can continue after failure and
`require` for prerequisites, only from the test goroutine; a wrapped error is
`require.ErrorIs`, not a match on its text. `assert.New`/`require.New` are
built from the subtest's own `t`
([why](references/TEST-ORGANIZATION.md#assertion-objects-in-subtests)).

For protocol buffers, add `protocmp.Transform()` as a cmp option. Include
the direction key `(-want +got)` in diff messages. Compare serialized
output semantically when formatting is irrelevant; compare bytes when exact
serialization is the contract. For JSON v2 options and golden-test limits, see
[JSON v2 at API boundaries](../go-http/references/JSON-V2.md#json-in-golden-tests).

### Golden files

When exact bytes are the contract and too long for a literal (a rendered
report, generated code, a command's output), `want` lives in
`testdata/<name>.golden` and is rewritten only behind a flag:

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

`go test -update` records what the code does, so the first golden file is
checked by hand like any other `want`, and each later rewrite is a change to
expected output reviewed in the diff
([Holding the Bar](../go-linting/SKILL.md#holding-the-bar)). When an old
implementation still runs beside the new one (a port, a rewrite), a fuzz target
that feeds both the same input and compares the results is the stronger oracle.

---

## t.Error vs t.Fatal

`t.Error` by default, so one run reports every failure; `t.Fatal` only when
the next check cannot run — setup failed, or it reads what the previous one
produced. Never `t.Fatal`/`t.FailNow` from a goroutine other than the test's.

---

## Table-Driven Tests

**Use table tests when:** all cases run the same code path with no conditional
setup, mocking, or assertions. A single `shouldErr` bool is acceptable.

**Don't use table tests when:** cases need complex setup, conditional mocking,
or multiple branches — write separate test functions instead.

**Key rules:**
- Use field names when cases span many lines or have same-type adjacent fields
- Include inputs in failure messages — never identify rows by index
- Subtest names are short and carry no `/`, which splits a `-run` pattern; no
  subtest depends on another's state or order
- `t.Parallel()` on each subtest is the default for a pure function; leave
  it off when the table touches globals, `t.Setenv`, `t.Chdir`, or a shared
  fixture. No `tt := tt` capture line (`go fix -forvar` removes one in
  touched lines).

A table holds the cases someone thought of. A parser, decoder, or encoder
also gets a `FuzzX` seeded with the table's inputs and a property that needs
no `want`: a round trip (`Decode(Encode(x))` equals `x`), or an error instead
of a panic or a partial value. Plain `go test` runs the seeds; `-fuzz`
explores. The time-capped fuzz run for a parser at a trust boundary is
[go-security](../go-security/SKILL.md)'s.

> **Validation**: The full run, with `-race` and the pipeline's flags, belongs
> to the [go-linting](../go-linting/SKILL.md) gate, once, at the end of the
> task. Rerunning the cases in hand between steps is the router's workflow
> ([go-code](../go-code/SKILL.md#incremental-implementation)), not a second gate.

---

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

## Test Helpers

> **Normative**: Test helpers must call `t.Helper()` first and use `t.Cleanup()`
> for teardown: a `defer` in the helper runs when the helper returns, before
> the test has used what it built. A helper that opens a real database is in
> [INTEGRATION.md](references/INTEGRATION.md#real-databases).

```go
func newStore(t *testing.T) *Store {
    t.Helper()
    dir := t.TempDir()
    s, err := Open(dir)
    if err != nil {
        t.Fatalf("Open(%q) error = %v", dir, err)
    }
    t.Cleanup(func() {
        if err := s.Close(); err != nil {
            t.Errorf("close: %v", err)
        }
    })
    return s
}
```

---

## Test Error Semantics

> **Advisory**: Test the error a Go caller receives by its semantics
> (`errors.Is`, `errors.AsType`), not its message string. Text the
> documentation promises on the wire (a response body, a CLI message) is the
> contract and is compared as text.

A case that expects an error names which one, as `wantErr error`; a bare
`err != nil` stays green when an earlier step fails first. A nil `wantErr`
makes the same check require success:

```go
if !errors.Is(err, tt.wantErr) {
    t.Errorf("Parse(%q) error = %v, want %v", tt.in, err, tt.wantErr)
}
```

Presence alone fits only a function with one error path.

---

## Related Skills

- [go-error-handling](../go-error-handling/SKILL.md): designing the sentinels and error types a test matches.
- [go-interfaces](../go-interfaces/SKILL.md): test doubles implemented at the consumer side; their names are [TEST-ORGANIZATION.md](references/TEST-ORGANIZATION.md#test-double-naming-conventions)'s.
- [go-naming](../go-naming/SKILL.md): the identifiers a test declares.
- [go-linting](../go-linting/SKILL.md): linters alongside tests in CI.
