---
name: go-testing
description: Use when writing, reviewing or explaining Go tests, including synctest, httptest, fake clocks, stub responses, table-driven tests, subtests, t.Parallel, helpers, doubles and cmp.Diff. For test setup alone use go-testing without go-http. Benchmarks belong to go-performance.
---

# Go Testing

> Diff examples use `github.com/google/go-cmp`, in a module that already
> requires it.

## Resource Routing

- `references/TEST-PATTERNS.md` — Read for golden files, parallel comparisons or fake time examples.
- `references/TEST-ORGANIZATION.md` - Read when choosing or naming test doubles, structuring packages, black-box tests, or larger test suites, or when a parent test fails over subtests that all pass.
- `references/VALIDATION-APIS.md` - Read when designing an exported validation function or a `*test` package that other packages' tests call.
- `references/INTEGRATION.md` - Read when testing external services, HTTP handlers, databases, or long-running setup.
- `../go-http/references/JSON-V2.md` - Read when testing JSON v2 defaults, migration compatibility, or golden bytes.

## What Earns a Test

Name a plausible change that would fail each new case. Omit cases without
one. Preserve existing tests unless asked ([Holding the Bar](../go-linting/SKILL.md#holding-the-bar)).

- Exercise the documented entry point. Observe writes through public reads.
  Test a helper separately only for otherwise unreachable inputs.
- Choose independent expected values from literals or hand-checked fixtures.
  Never reuse the implementation or repeat its formula.
- **One case per input class, plus each boundary**: separate absent,
  explicit `null` or nil, and empty whenever the contract distinguishes them.
  Merge only equivalent cases on the same path. Cover one and many, the
  limit and one past it, each error path.
- Skip trivial assignments, forwarding, generated code and compiler guarantees.
  Check effects such as retry counts. Use a spy only for contractual calls.
  Share contract cases between fake and real stores. Tag only real runs integration
  ([test doubles](references/TEST-ORGANIZATION.md#test-double-types)).
- Use uncovered lines to find missing bugs. Coverage alone earns no case.

Check sensitivity to wrong comparisons, constants, branches, dropped effects,
zero returns and missing input or access checks. Add cases for plausible
surviving defects ([review probes](../go-code-review/SKILL.md#testing)).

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

`NewTestServer` works in a synctest bubble. Only `srv.Client()` reaches
its in-memory network. Client starts the server and sets srv.URL to
`http://example.com`. For code building its own client use loopback:

```go
srv := httptest.NewTestServer(t, http.HandlerFunc(handle))
srv.Start() // FetchURL builds its own client: listen on 127.0.0.1
got, err := FetchURL(t.Context(), srv.URL)
```

Bubble time starts at 2000-01-01 UTC and advances when every goroutine
is durably blocked. See [fake time](references/TEST-PATTERNS.md#fake-time).

## Useful Test Failures

Show function, inputs, got and want without requiring source inspection.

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

For large exact outputs use [golden files](references/TEST-PATTERNS.md#golden-files).
Require `-update`, hand-check the first recording and review later changes.
Compare ports against the old implementation with differential fuzzing.

## t.Error vs t.Fatal

`t.Error` by default, so one run reports every failure; `t.Fatal` only when
the next check cannot run — setup failed, or it reads what the previous one
produced. Never `t.Fatal`/`t.FailNow` from a goroutine other than the test's.

---

## Table-Driven Tests

Share a table for uniform setup, execution and assertions (one error flag
is fine). Split complex branches and conditional mocks into separate tests.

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
