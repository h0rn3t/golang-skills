# Symptom Catalog

> Sources: `go doc runtime`; `$GOROOT/doc/godebug.md`; go.dev/doc/diagnostics; go.dev/doc/articles/race_detector; Go Wiki CodeReviewComments; runtime panic messages as printed by Go 1.27
> Authority: advisory — candidate mechanisms; ordering is not a measured likelihood
> Last verified: 2026-12-09

Match the symptom to a possible cause. Run the confirmation check before
fixing it. Multiple mechanisms can produce the same stack or profile.
Verify ownership, causality and suspected leaks separately.

## Contents

- [Latency regressions](#latency-regressions)
- [Panics by message](#panics-by-message)
- [Hangs](#hangs)
- [Leaks and growth](#leaks-and-growth)
- [Wrong results](#wrong-results)
- [Tests](#tests)
- [Startup and build](#startup-and-build)
- [Edits do not change behavior](#edits-do-not-change-behavior)
- [Environment differences](#environment-differences)

---

## Latency regressions

Compare slow and healthy requests for the same route and payload size.
Start with the affected routes, then narrow by timing and load.

| Scope | First measurement |
|---|---|
| One route | Compare trace spans for SQL count and duration, upstream waits and time in the handler. Profile CPU if local computation dominates. |
| Many routes | Check shared dependencies, CPU throttling and heap pressure. Compare deltas of `db.Stats().WaitCount` and `WaitDuration` with query execution time before changing pool size. |
| Intermittent spikes | Align slow traces with GC, scheduling delays, lock waits and dependency spikes in the same window. |
| Only under load | Plot queue depth, pool waits and throughput against offered load. Capture block and mutex profiles at the onset of saturation. |

For pool diagnosis follow [go-database](../../go-database/SKILL.md).
After rollout [check the same latency percentile](../../go-logging/references/OBSERVABILITY.md#verify-a-service-optimization).

## Panics by message

| Message | Mechanism | Confirm | Owner |
|---|---|---|---|
| `nil pointer dereference` | Method on a nil receiver; field of a nil struct pointer; a constructor's error ignored so the value is nil | Inspect the faulting operation and inputs in matching source/debugger; printed argument words are only clues | [go-defensive](../../go-defensive/SKILL.md) |
| `nil pointer dereference` with a non-nil-looking value | Interface holding a typed nil pointer (`var p *T; var i I = p; i != nil`) | `fmt.Printf("%T %v", i, i)` prints the type with `<nil>` | [go-defensive](../../go-defensive/SKILL.md#common-pitfalls) |
| `concurrent map writes` / `concurrent map read and map write` | Unsupported concurrent access to a shared map; runtime checks are not a complete race detector | `go test -race` shows the two stacks | [go-concurrency](../../go-concurrency/SKILL.md) |
| `send on closed channel` | Producer still running after `close`; multiple closers | Trace send/close ownership and ordering; this panic can occur without a data race. The fix is one closer on the sending side, after every sender is done (`go func() { wg.Wait(); close(out) }()`), never the receiver, never a `closed` flag checked before the send | this skill |
| `sync: negative WaitGroup counter` | More `Done` calls than `Add`: `Done` without `Add`, `Done` twice on one path, or a negative `Add`. `Add` inside the goroutine instead lets `Wait` return early or panics `sync: WaitGroup misuse: Add called concurrently with Wait` | `wg.Go` replaces the pair; `go vet` `waitgroup` analyzer | [go-concurrency](../../go-concurrency/SKILL.md) |
| `all goroutines are asleep - deadlock!` | Every goroutine blocked: unbuffered send with no receiver; `wg.Wait` with a missing `Done`; `Lock` twice on a non-reentrant mutex | The dump printed with the panic lists each wait state. Reported only when nothing outside can wake a goroutine: a test binary (its `-timeout` alarm), a process with a listener, or a cgo-linked binary hangs silently instead — take the dump (Hangs) | [go-concurrency](../../go-concurrency/SKILL.md) |
| Panic inside `net/http` handler, connection closed | Handler panicked; `http.Server` recovers per connection and logs `http: panic serving` | Server error log; wrap with a recovering middleware that logs the panic value, `debug.Stack()`, and the request ID — `%+v` on a panic value prints no stack | [go-http](../../go-http/SKILL.md) |
| Truncated or uninformative trace | Capture/log truncation, hidden runtime frames, or missing matching source | Preserve complete panic output and matching binary/source; use `GOTRACEBACK=all` on an authorized subsequent run | this skill |

---

## Hangs

| Symptom | Mechanism | Confirm | Owner |
|---|---|---|---|
| Whole process stops responding | Lock-order inversion between two mutexes | Trace a wait cycle through stacks and code. Two `Lock` frames alone cannot prove inversion. | [go-concurrency](../../go-concurrency/SKILL.md) |
| | Unbuffered channel, receiver exited on error | Dump: N goroutines in `chan send` at one line | [go-concurrency](../../go-concurrency/SKILL.md) |
| | `wg.Wait` forever | One worker returned early without `Done`, or panicked and recovered elsewhere | [go-concurrency](../../go-concurrency/SKILL.md) |
| | Connection pool exhausted | `db.Stats().WaitCount` climbing; goroutines in `database/sql.(*DB).conn` | [go-database](../../go-database/SKILL.md) |
| One request never returns | `select` without `ctx.Done()`; `time.After` in a loop; HTTP client with no timeout | Dump shows the goroutine in `select` or `net.(*netFD).Read` for minutes | [go-context](../../go-context/SKILL.md) / [go-http](../../go-http/SKILL.md) |
| Shutdown never completes | `srv.Shutdown` waits on an active streaming handler; a worker ignores the shutdown context | Dump during shutdown; `Shutdown` with its own deadline | [go-http](../../go-http/SKILL.md) |
| CPU 100%, no progress | Spin loop on a condition another goroutine sets without synchronization; `for { select { default: } }` | CPU profile: one frame ~100% | [go-concurrency](../../go-concurrency/SKILL.md) |
| Slow, but CPU idle | Blocking syscall or network wait; GC assist; lock contention | `go tool trace` — long "Syscall" or "Blocked" bands; block/mutex profile | this skill, then owner |
| Starts fast, hangs after N requests | Semaphore or buffered channel never released on the error path | Compare acquisition and release counts. Check for a missing `defer` on early return. | [go-concurrency](../../go-concurrency/SKILL.md) |

---

## Leaks and growth

| Symptom | Mechanism | Confirm | Owner |
|---|---|---|---|
| Goroutine count rises | Goroutine waiting after its owner finished; worker has no effective termination path | `/debug/pprof/goroutineleak?debug=1` ([DIAGNOSTIC-TOOLS](DIAGNOSTIC-TOOLS.md#stack-dumps)) lists goroutines that can never unblock. For others, compare dumps beyond the expected lifetime. Inspect the growing stack and its owner. | [go-concurrency](../../go-concurrency/SKILL.md) |
| | HTTP client body not closed → connection goroutines held | `bodyclose` linter; dump shows `net/http.(*persistConn)` stacks | [go-http](../../go-http/SKILL.md) |
| Heap `inuse` rises, GC runs | Map used as a cache without eviction; slice of pointers retaining everything; global `append` | `pprof -sample_index=inuse_space -top`; `gctrace` live heap climbs | [go-data-structures](../../go-data-structures/SKILL.md) |
| | Subslice `s[:n]` of a large buffer keeps the whole array alive | Look for `bytes` held from a read buffer; `slices.Clone` the part you keep | [go-data-structures](../../go-data-structures/SKILL.md) |
| | `sync.Pool` of huge buffers; `bytes.Buffer` grown once and pooled | `inuse` at `bytes.(*Buffer).grow` | [go-concurrency](../../go-concurrency/SKILL.md) |
| RSS high, heap `inuse` low | Goroutine stacks (thousands of goroutines × stack size); CGO/`mmap`; runtime not yet returning memory | `MemStats.StackInuse`, `Sys - HeapSys`; `madvdontneed=0` in the process's `GODEBUG` (the Linux default is 1) keeps freed pages in RSS until memory pressure — RSS shape only | [go-concurrency](../../go-concurrency/SKILL.md) if stacks |
| GC constantly running | Allocation rate high, not a leak | `alloc_space` top; `gctrace` shows frequent, small heaps | [go-performance](../../go-performance/SKILL.md) |
| OOM-killed with modest heap | `GOMEMLIMIT` unset in a memory-capped container; GC targets 2× live heap | `GODEBUG=gctrace=1`: `MB goal` plus non-heap memory exceeds `/sys/fs/cgroup/memory.max`. Live heap well under the limit: `GOMEMLIMIT` 5–10% under it; live heap near the limit is a leak or sizing problem | [go-performance](../../go-performance/SKILL.md#runtime-settings) |
| File descriptors rise | `os.Open` without `Close` on the error path; `Rows` not closed; listeners per request | `lsof`; `sqlclosecheck`; a missing `defer` right after the open | [go-defensive](../../go-defensive/SKILL.md) |

---

## Wrong results

For a concrete ticket, first use [ticket investigation](TICKET-INVESTIGATION.md)
and [data-flow tracing](DATA-FLOW-TRACING.md). Follow identity, row count, values,
and serialization before choosing a runtime capture.

| Symptom | Mechanism | Confirm | Owner |
|---|---|---|---|
| Value sometimes stale or garbled | Data race | `-race` | [go-concurrency](../../go-concurrency/SKILL.md) |
| Slice changes appear elsewhere | Two slices sharing a backing array after `s[:n]` or `append` within capacity | Print `cap` and pointers; `slices.Clone` at the boundary | [go-defensive](../../go-defensive/SKILL.md#common-pitfalls) |
| `errors.Is` never matches | Wrapped with `%v` not `%w`; a new error value each call instead of a sentinel; compared across a JSON/gRPC boundary | `golangci-lint run --no-config --enable-only errorlint ./...` for `%v` (the `errorf` check the bundled baseline turns off); print `%T` at each `errors.Unwrap` step; go-error-handling's `bash <installed-skill-dir>/scripts/check-errors.sh ./...` finds `err.Error()` text comparisons, not the verb | [go-error-handling](../../go-error-handling/SKILL.md) |
| Rows missing after a loop | `rows.Err()` unchecked after `Next` stopped on a driver error; a `Scan` error ignored or skipped with `continue` | `rowserrcheck` for `Err`; read the loop for `Scan` | [go-database](../../go-database/SKILL.md) |
| Behavior differs after upgrade | `GODEBUG` default changed with the `go` directive | `go version -m <binary>` (`build DefaultGODEBUG=…`) or `go list -f '{{.DefaultGODEBUG}}' ./cmd/app` for both builds; `MODERNIZATION.md` release notes | [go-code-refactor](../../go-code-refactor/SKILL.md) |

---

## Tests

| Symptom | Mechanism | Confirm | Owner |
|---|---|---|---|
| Consistent failure after an edit | Regression, outdated expectation, or existing failure | Compare the assertion and actual result independently with the requirement. If behavior violates it, fix the implementation. Change an expectation only with evidence of the intended result and retain coverage. Resolve ambiguous intent before editing either side. | this skill |
| An apparently unrelated test fails | Shared dependency, initialization, process state or baseline failure | Compare the same command, inputs, environment and failure signature before and after the edit. Trace shared paths if new. Without comparable evidence leave attribution open. | this skill |
| Passes alone, fails with the package | Shared package-level state; `t.Parallel` tests touching a global; `os.Chdir`; shared temp file name | `-shuffle=on` changes the failure; replay the seed with `-v`, then bisect the tests that ran before it with `-run` until the pair remains | [go-testing](../../go-testing/SKILL.md) |
| Fails 1 in N | Race; `time.Sleep`-based ordering; map iteration order assumed | `-race -count=100`; rewrite under `synctest` | [go-testing](../../go-testing/SKILL.md) |
| Hangs | Goroutine waiting on a channel the test never feeds; `wg.Wait` with a missing `Done` | `-timeout 30s` dump | [go-concurrency](../../go-concurrency/SKILL.md) |
| `-race` fails only in CI | A path the local run never takes (a timeout, retry or `default` branch that fires under CI load; CI-only config or tags); the detector needs both accesses executed with no happens-before edge, not a simultaneous interleaving | It is a real race. The CI report's two stacks name both accesses; locally force that path (shorter timeout, injected delay) and run `-race -count=N` | [go-concurrency](../../go-concurrency/SKILL.md) |
| Test is green but the bug persists | Test asserts on a mock, not behavior; test edited to match the code | Revert the code; the test must fail | [go-testing](../../go-testing/SKILL.md) |

---

## Startup and build

| Symptom | Mechanism | Confirm | Owner |
|---|---|---|---|
| Slow start | Heavy `init`; global regexp compiles; TLS handshakes at boot | `GODEBUG=inittrace=1` | [go-packages](../../go-packages/SKILL.md) |
| `go: inconsistent vendoring` with no edit to `vendor/` | Vendor mode, set by `-mod=vendor` in `GOFLAGS` (often `go env -w`) or chosen automatically when `vendor/` exists, while `vendor/modules.txt` is missing or disagrees with `go.mod` | `go env GOFLAGS`; `go env -changed`; `ls vendor/modules.txt`; `go mod vendor && git diff --stat vendor/` | [go-packages](../../go-packages/SKILL.md) |
| `go: -race requires cgo` in CI or a container, not on a Mac | `CGO_ENABLED=0` from the image environment or `go env -w` (`GOFLAGS` cannot carry it); Linux and Windows need cgo for `-race`, macOS does not | `go env CGO_ENABLED GOOS GOARCH` where it fails; `go env -changed` | [go-linting](../../go-linting/SKILL.md) |
| `go.mod requires go >= X (running go Y; GOTOOLCHAIN=local)` | Local toolchain older than the `go` directive, with downloads off | `go version`; `go env GOTOOLCHAIN`; the `go` and `toolchain` lines of `go.mod` | [go-packages](../../go-packages/references/DEPENDENCIES.md) |
| `undefined: X` after upgrade | A toolchain older than the release that added `X` (an API newer only than the `go` directive still builds; `go vet` `stdversion` reports it), or `X` removed from an upgraded dependency | `go version` where it fails; `grep X $(go env GOROOT)/api/go1.*.txt`; `go list -m <dep>` and `go doc <pkg> X` | [go-code-refactor](../../go-code-refactor/SKILL.md) |

---

## Edits do not change behavior

Check the code before the toolchain. Test these explanations in order.

1. The change leaves the faulty logic in place.
2. The command runs a different file, function or package.
3. Another call site has the same bug.
4. A different execution path causes the failure.

Use a log line or `t.Log` at the edited site to distinguish cases 2–4 in one run.

Only then, establish which source and artifact the failing command actually uses.
Run these from the failing command's working directory, replacing `.` with its
package target and preserving its build flags (`-tags`, `-mod`, `-modfile`,
`-overlay`) and environment:

```bash
go env GOMOD GOWORK GOFLAGS GOOS GOARCH CGO_ENABLED GOTOOLCHAIN
go list -compiled -json .
go list -m -json all
```

- Check `Dir`, `ImportPath`, `GoFiles`, `CgoFiles`, `CompiledGoFiles`, and
  `IgnoredGoFiles`. Match `//go:build`, filename OS/architecture suffixes, and
  cgo settings to the failing invocation. For tests, use `go list -test -json`
  with the same target/flags and inspect `TestGoFiles` and `XTestGoFiles` too.
  If the edit is in a dependency, list that package's import path explicitly
  or add `-deps`; listing only the caller does not show dependency files.
- Inspect the active `go.mod` and, when enabled, `go.work`: workspace `use`
  entries and `replace` directives can select a different checkout. Module
  JSON exposes `Replace` and `Dir`; an active workspace replacement overrides
  a module replacement. Account for vendor mode rather than switching it off
  to make a diagnostic command succeed.
- Distinguish `go run main.go` (explicit files) from `go run .` (the selected
  package). For a running binary/container, establish its executable/image
  identity and inspect `go version -m /path/to/binary`; a local `go list` cannot
  prove which artifact is deployed. Confirm the edited code path executes.

Build caching and test-result caching are different. For a suspicious cached
test result, rerun the focused test with `-count=1`; this does not disable the
build cache. Go normally tracks Go source and compiler-input changes, so avoid
routine cache deletion. Toolchain/cache defects remain possible: if evidence
points there, preserve the reproduction and inspect `GODEBUG=gocachetest=1`
(test reuse) or `gocacheverify=1` (rebuild and verify build-cache entries).
Changes to external C libraries used by cgo are a documented exception to
build-cache tracking; a targeted rebuild with `-a` may then be appropriate.

---

## Environment differences

When "it works on my machine", diff these before reading code:

```bash
go env GOOS GOARCH GOFLAGS CGO_ENABLED GOTOOLCHAIN
go version -m ./app | head            # exact module versions and build settings in the binary
nproc; ulimit -n; cat /sys/fs/cgroup/memory.max 2>/dev/null
echo "$TZ" "$LANG"; date +%Z
```
