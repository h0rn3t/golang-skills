---
name: go-testing
description: Use when writing, reviewing or explaining Go tests, including synctest, httptest, fake clocks, stub responses, table-driven tests, subtests, t.Parallel, helpers, doubles and cmp.Diff. For test setup alone use go-testing without go-http. Benchmarks belong to go-performance.
---

# Go Testing

> Diff examples use `github.com/google/go-cmp`, in a module that already
> requires it.

<!-- compact-owner -->
Derive expected results independently from the contract. Cover success,
failure, boundary classes and forbidden effects. Test below, at and above
each bound if representable (1 to N: 0, 1, 2, N-1, N, N+1). Make each
dependency fail. Check the error and that no later effect ran. Name no
unexported identifier of the code in contract tests unless no public path
shows the effect. Share setup and table loops only for equivalent cases.
Show input, got and want. Keep tests deterministic and retain them.
<!-- /compact-go -->

For page sizes 1 to N, test 0, 1, 2, N-1, N, N+1
with more than N rows. Assert that size 2 returns two rows. For a cooldown,
repeat just before expiry, at expiry and just after. Count the effects.
For JSON responses, check Content-Type with mime.ParseMediaType as well
as the body. Accept optional parameters.

## Resource Routing

- `references/TEST-AUDIT-CAMPAIGN.md` - Read for a whole suite, package or subsystem audit.
- `references/TEST-AUDIT.md` - Read when auditing tests, consolidating cases or checking overlap across layers.
- `references/TEST-PATTERNS.md` — Read for golden files, parallel comparisons or fake time examples. Also read for tests of limits, repeated actions, dependency failures, HTTP refusals, shared loads and partial failure.
- `references/TEST-ORGANIZATION.md` - Read for test double selection and naming, package structure, black-box tests or large suites. Also read when a parent test fails despite passing subtests.
- `references/VALIDATION-APIS.md` - Read when designing an exported validation function or a `*test` package that other packages' tests call.
- `references/INTEGRATION.md` - Read when testing external services, HTTP clients or handlers, databases, or long-running setup.
- `../go-http/references/JSON-V2.md` - Read when testing JSON v2 defaults, migration compatibility, or golden bytes.

## What Earns a Test

Keep contract and regression tests with the implementation unless the user
excludes them.

For each new case, name a plausible change that only this case would catch.
Extend an existing table when possible. Across layers, name the distinct risk
each case covers. Preserve existing tests unless asked
([Holding the Bar](../go-linting/SKILL.md#holding-the-bar)).

1. Exercise the documented entry point. Observe writes through public reads.
   Test a helper separately only for otherwise unreachable inputs.
2. Choose expected values from independent literals or hand-checked fixtures.
   Never reuse the implementation or repeat its formula.
3. Cover each input class and boundary. If the contract distinguishes absent,
   explicit `null` or nil, and empty, test each separately.
   Merge only equivalent cases on the same path. Test one and many.
   For a batch operation, mix one valid item with one failing item. Check that
   the error names only the failing item. If the contract reports every failure,
   include two failing items and require both.
   For wire input add a value of the wrong type.
   For pagination, keep the first two valid sizes even if both use the same
   branch. Check the returned counts against literals.
   For a cooldown, start each case with a successful action on fresh state.
   Advance fake time to one tick before expiry and repeat the same request.
   Assert no second effect. At expiry and one tick later expect two effects
   in total if the interval is inclusive. See [limits](references/TEST-PATTERNS.md#limits).
4. Check effects such as retry counts. Use spies only for contractual calls.
   Run the same cases against fake and real stores. Apply the integration tag
   only to real runs ([test doubles](references/TEST-ORGANIZATION.md#test-double-types)).
   Make each dependency fail, including a delete. Check the error and that
   [no later effect ran](references/TEST-PATTERNS.md#dependency-failures).
   For a stored change followed by a failing step, check
   [what remains](references/TEST-PATTERNS.md#partial-failure).
5. Skip trivial assignments, forwarding, generated code and compiler guarantees.
   Coverage alone earns no case.

Write each expectation so that it holds for every implementation of the contract.
If the contract leaves a choice open, such as an error or silence for a refused
call, accept both and check the promised effect. Do not name an unexported type,
field, helper or constant of the implementation in a contract test. Write the
expected value as a literal. Replace a dependency through a parameter, an
exported field or a local server, never through the external network.
If only internal state shows an effect, such as released memory, or the only
seam is private, put that check in a separate test file and give the reason
in a comment.

For HTTP 405, compare the methods in `Allow` as a set. For each endpoint
that promises JSON, check the header sent on success even if decoding works.
Parse `resp.Header.Get("Content-Type")` with `mime.ParseMediaType`. Fail on
a parse error or the wrong media type. For `application/json`, accept
`application/json; charset=utf-8` and reject `text/plain`. Check parameters
only when required by the contract.

For a check that can pass without the intended effect, probe
[weak or vacuous assertions](references/TEST-AUDIT.md#check-assertions).
In the [Reader Pass](../go-code/SKILL.md#workflow), merge added rows that detect
the same defect on the same path. Keep distinct failures and boundary cases.

## Use the Toolchain's Test APIs

| Instead of | Use |
|---|---|
| `context.Background()` in a test | `t.Context()`; work inside `t.Cleanup` uses `context.WithoutCancel(t.Context())`, since `t.Context()` is cancelled before cleanups run |
| `httptest.NewServer` + `defer srv.Close()` | `httptest.NewTestServer(t, h)` — registers cleanup; only `srv.Client()` reaches it until `srv.Start()` (below) |
| Real waits for timeout paths | In a fake-clock bubble, call `synctest.Sleep` only from the test goroutine. Elsewhere use `time.Sleep`: concurrent `synctest.Sleep` calls panic. |
| A logger or command under test writing to `os.Stdout`/`os.Stderr` | `slog.New(slog.NewTextHandler(t.Output(), nil))` |
| Ad-hoc temp dir for output to keep | `t.ArtifactDir()` with `go test -artifacts -outputdir=DIR` — otherwise removed after the test |
| A parameter added so a test can fix `crypto/rand` output | `cryptotest.SetGlobalRandom(t, seed)` (`testing/cryptotest`) — deterministic `crypto/rand` for that test; process-wide, so not in a parallel test |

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

`NewTestServer` works in a synctest bubble. Only `srv.Client()` reaches its
in-memory network. If the code under test builds its own client, call
`srv.Start()` first. The server then listens on 127.0.0.1.

Bubble time starts at 2000-01-01 UTC and advances when every goroutine
is durably blocked. See [fake time](references/TEST-PATTERNS.md#fake-time).

## Useful Test Failures

Show function, inputs, got and want: `t.Errorf("Add(2, 3) = %d, want %d", got, 5)`.
Use `t.Error` by default and `t.Fatal` if the next check depends on this one.
Call `t.Fatal` and `t.FailNow` only from the test goroutine.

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
- With testify, use `require` for prerequisites, only from the test goroutine.
  Build `assert.New` and `require.New` with
  [each subtest's own `t`](references/TEST-ORGANIZATION.md#assertion-objects-in-subtests).
- For protocol buffers, add `protocmp.Transform()` as a cmp option.
  Include `(-want +got)` in diff messages.
- Compare serialized values semantically unless the contract requires exact
  bytes. Check [JSON v2 options and golden-test limits](../go-http/references/JSON-V2.md#json-in-golden-tests).

### Golden files

For large exact outputs use [golden files](references/TEST-PATTERNS.md#golden-files).
Require `-update`, hand-check the first recording and review later changes.
Compare ports against the old implementation with differential fuzzing.

## Table-Driven Tests

Share a table for uniform setup, execution and assertions. Split complex
branches and conditional mocks into separate tests.

- Identify failures by input. Keep subtest names short and without `/`.
- For pure functions, default to `t.Parallel()` in each subtest.
  Omit it for globals, `t.Setenv`, `t.Chdir` or shared fixtures.

For each parser, decoder or encoder, seed a `FuzzX` with the table inputs.
Check a property without a `want`, such as `Decode(Encode(x))` equals `x`.
Follow [go-security](../go-security/SKILL.md) for time-capped parser fuzzing at trust boundaries.

Run the full suite with `-race` once at the end in the
[go-linting](../go-linting/SKILL.md) gate.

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
