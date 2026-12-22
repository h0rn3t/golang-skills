---
name: go-testing
description: Use when writing, reviewing or explaining Go tests, including synctest, httptest, fake clocks, stub responses, table-driven tests, subtests, t.Parallel, helpers, doubles and cmp.Diff. For test setup alone use go-testing without go-http. Benchmarks belong to go-performance.
---

# Go Testing

> Diff examples use `github.com/google/go-cmp`, in a module that already
> requires it.

<!-- compact-owner -->
Derive expected results independently from the contract. Cover success,
failure and boundary classes, including forbidden effects. Share setup and
table loops only for equivalent cases. Show input, got and want. Keep tests
deterministic and retain them after verification.
<!-- /compact-go -->

## Resource Routing

- `references/TEST-AUDIT-CAMPAIGN.md` - Read for a whole suite, package or subsystem audit.
- `references/TEST-AUDIT.md` - Read when auditing tests, consolidating cases or checking overlap across layers.
- `references/TEST-PATTERNS.md` — Read for golden files, parallel comparisons or fake time examples.
- `references/TEST-ORGANIZATION.md` - Read for test double selection and naming, package structure, black-box tests or large suites. Also read when a parent test fails despite passing subtests.
- `references/VALIDATION-APIS.md` - Read when designing an exported validation function or a `*test` package that other packages' tests call.
- `references/INTEGRATION.md` - Read when testing external services, HTTP handlers, databases, or long-running setup.
- `../go-http/references/JSON-V2.md` - Read when testing JSON v2 defaults, migration compatibility, or golden bytes.

## What Earns a Test

Keep contract and regression tests with the implementation unless the user
excludes them. Temporary diagnostic probes and isolated audit proofs have a
different scope. A passing test still protects the next change.

For each new case, name a plausible change that would make the case fail.
Ask which existing test would miss that change and why. Extend its table
when possible. Across layers, name the distinct risk each case covers.
Omit cases without one. Preserve existing tests unless asked
([Holding the Bar](../go-linting/SKILL.md#holding-the-bar)).

1. Exercise the documented entry point. Observe writes through public reads.
   Test a helper separately only for otherwise unreachable inputs.
2. Choose expected values from independent literals or hand-checked fixtures.
   Never reuse the implementation or repeat its formula.
3. Cover each input class and boundary. If the contract distinguishes absent,
   explicit `null` or nil, and empty, test each separately.
   Merge only equivalent cases on the same path. Test one and many, the limit
   and one past it, and each error path.
4. Check effects such as retry counts. Use spies only for contractual calls.
   Run the same cases against fake and real stores. Apply the integration tag
   only to real runs ([test doubles](references/TEST-ORGANIZATION.md#test-double-types)).
5. Skip trivial assignments, forwarding, generated code and compiler guarantees.
   Inspect uncovered lines for missing bugs. Coverage alone earns no case.

In the [Reader Pass](../go-code/SKILL.md#workflow), merge added rows that detect the
same defect on the same path. Share setup only when it leaves inputs and
expected results visible. Keep distinct failures, concurrency and boundary
cases. If you merged rows, rerun the suite and confirm it still catches the regression.

For a check that can pass without the intended effect, probe
[weak or vacuous assertions](references/TEST-AUDIT.md#check-assertions).
Ask which cases would catch wrong comparisons, constants or branches,
dropped effects, zero returns and missing input or access checks.
Add cases for plausible defects that escape detection
([review probes](../go-code-review/SKILL.md#testing)).

## Use the Toolchain's Test APIs

> **Normative**: Prefer the standard-library helper over hand-rolled setup and
> teardown. Each one below removes a class of flake.

| Instead of | Use |
|---|---|
| `context.Background()` in a test | `t.Context()`; work inside `t.Cleanup` uses `context.WithoutCancel(t.Context())`, since `t.Context()` is cancelled before cleanups run |
| `httptest.NewServer` + `defer srv.Close()` | `httptest.NewTestServer(t, h)` — registers cleanup; only `srv.Client()` reaches it until `srv.Start()` (below) |
| Real waits for timeout paths | In a fake-clock bubble, call `synctest.Sleep` only from the test goroutine. Use `time.Sleep` in goroutines the code starts. `synctest.Sleep` calls `synctest.Wait`, which panics with `wait already in progress` on concurrent waits. |
| A logger or command under test writing to `os.Stdout`/`os.Stderr` | `slog.New(slog.NewTextHandler(t.Output(), nil))` — printed with its test, on failure or `-v`; a `fmt.Println` in the test itself is `t.Log` |
| Ad-hoc temp dir for output to keep | `t.ArtifactDir()` with `go test -artifacts -outputdir=DIR` — otherwise removed after the test |
| An `io.Reader` parameter or a package variable added so a test can fix `crypto/rand` output | `cryptotest.SetGlobalRandom(t, seed)` (`testing/cryptotest`) — deterministic `crypto/rand` for that test; process-wide, so not in a parallel test |

To replace `context.WithCancel` with `t.Context()` in tests, run `go fix -testingcontext ./...`.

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

> **Project policy**: Follow the user's choice and
> [repository conventions](../go-style-core/SKILL.md).
> Keep working assertions. Use `testify/assert` and `testify/require` if
> `go.mod` already requires testify or the user asks for it. Otherwise
> never add a module dependency for a test.

- If no convention applies, use standard comparisons. For structured values,
  use `cmp.Diff` if the module already requires `github.com/google/go-cmp`.
  Otherwise use `reflect.DeepEqual`, `slices.Equal` or `maps.Equal`.
- With testify, enable `testifylint`. Use `assert` for independent checks.
  Use `require` for prerequisites. Call it only from the test goroutine.
  Match wrapped errors with `require.ErrorIs`. Build `assert.New` and
  `require.New` with [each subtest's own `t`](references/TEST-ORGANIZATION.md#assertion-objects-in-subtests).
- For protocol buffers, add `protocmp.Transform()` as a cmp option.
  Include `(-want +got)` in diff messages.
- Compare serialized values semantically unless the contract requires exact
  bytes. Check [JSON v2 options and golden-test limits](../go-http/references/JSON-V2.md#json-in-golden-tests).

### Golden files

For large exact outputs use [golden files](references/TEST-PATTERNS.md#golden-files).
Require `-update`, hand-check the first recording and review later changes.
Compare ports against the old implementation with differential fuzzing.

## t.Error vs t.Fatal

Use `t.Error` by default. Use `t.Fatal` only if setup failed or the next
check depends on the failed check. Call `t.Fatal` and `t.FailNow` only
from the test goroutine.

---

## Table-Driven Tests

Share a table for uniform setup, execution and assertions (one error flag
is fine). Split complex branches and conditional mocks into separate tests.

- Name fields in multiline cases or when adjacent fields have the same type.
- Identify failures by input. Do not use the row index.
- Keep subtest names short. Avoid `/` because it splits the `-run` pattern.
- Keep subtests independent of state and order.
- For pure functions, default to `t.Parallel()` in each subtest.
  Omit it for globals, `t.Setenv`, `t.Chdir` or shared fixtures.
  Omit `tt := tt` (`go fix -forvar` removes it on touched lines).

For each parser, decoder or encoder, seed a `FuzzX` with the table inputs.
Check a property without a `want`, such as `Decode(Encode(x))` equals `x`.
For invalid inputs, check for an error without panic or partial values.
Use `go test` to run the seeds and `-fuzz` to explore.
Follow [go-security](../go-security/SKILL.md) for time-capped parser fuzzing at trust boundaries.

> **Validation**: Rerun focused cases between steps per
> [go-code](../go-code/SKILL.md#incremental-implementation).
> Run the full suite with `-race` and pipeline flags once at the end in the
> [go-linting](../go-linting/SKILL.md) gate.

---

## Test Helpers

> **Normative**: Call `t.Helper()` first. Use `t.Cleanup()` for teardown.
> A helper's `defer` runs before the test can use the resource.
> For real databases see [INTEGRATION.md](references/INTEGRATION.md#real-databases).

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

> **Advisory**: Match Go errors with `errors.Is` or `errors.AsType`.
> Compare text when the contract promises a response body or CLI message.

Name the expected error in `wantErr error`. A bare `err != nil` can pass
when an earlier step fails. Set `wantErr` to nil to require success.

```go
if !errors.Is(err, tt.wantErr) {
    t.Errorf("Parse(%q) error = %v, want %v", tt.in, err, tt.wantErr)
}
```

Presence alone fits only a function with one error path.

---

## Related Skills

- For upgrade and restart tests, use the [state compatibility matrix](../go-code/references/INCREMENTAL-IMPLEMENTATION.md#persisted-state-across-versions).
- [go-error-handling](../go-error-handling/SKILL.md): designing the sentinels and error types a test matches.
- [go-interfaces](../go-interfaces/SKILL.md): test doubles implemented at the consumer side; their names are [TEST-ORGANIZATION.md](references/TEST-ORGANIZATION.md#test-double-naming-conventions)'s.
- [go-naming](../go-naming/SKILL.md): the identifiers a test declares.
- [go-linting](../go-linting/SKILL.md): linters alongside tests in CI.
