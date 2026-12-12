---
name: go-concurrency
description: Use when writing concurrent Go code with goroutines, channels, mutexes, timers, or tickers; parallelizing work; fixing data races; or protecting shared state. Context cancellation belongs to go-context.
---

# Go Concurrency

## Resource Routing

- `references/GOROUTINE-PATTERNS.md` - Read when starting, stopping, or waiting for goroutines.
- `references/SYNC-PRIMITIVES.md` - Read when choosing between mutexes, atomics, channels, and once-like primitives, or when code stops, resets, or drains a timer.
- `references/BUFFER-POOLING.md` - Read when considering channel-backed or sync.Pool-style reuse.
- `references/ADVANCED-PATTERNS.md` - Read for bounded errgroup work, cooperative cancellation, request/reply channels, and CPU-bound parallelization.

## Goroutine Lifetimes

> **Normative**: When you spawn goroutines, make it clear when or whether they
> exit.

The GC **will not terminate** a blocked goroutine even if no other goroutine
holds a reference to the channel.

### Core Rules

For `context.AfterFunc`, stopping registration does not wait for a running
callback. When a single owner releases shared state, join before release:

```go
func interrupt(ctx context.Context, work, unblock func()) {
    done := make(chan struct{})
    stop := context.AfterFunc(ctx, func() {
        defer close(done)
        unblock()
    })
    defer func() {
        if !stop() {
            <-done
        }
    }()
    work()
}
```

The callback must finish independently of the join. For cleanup that must
outlive this function, give the stop function to the longer-lived owner.

1. **Every goroutine needs a stop mechanism** — a predictable end time, a
   cancellation signal, or both
2. **Code must be able to wait** for the goroutine to finish
3. **No goroutines in `init()`** — expose lifecycle methods (`Close`, `Stop`,
   `Shutdown`) instead
4. **Keep synchronization scoped** — constrain to function scope, factor logic
   into synchronous functions
5. **Bound fan-out** — `errgroup.Group.SetLimit(n)` when `go.mod` already
   requires `golang.org/x/sync`, otherwise a buffered-channel semaphore with
   `wg.Go`; never one
   goroutine per element of an unbounded input. A goroutine a handler or
   service starts per request or event — an audit record, an email, a
   notification — is the same fan-out across requests: hand the work to a
   bounded queue drained by a fixed set of workers, with the overflow policy
   and the outbox for events that must not be lost from
   [go-resilience](../go-resilience/SKILL.md#overload-and-recovery)

**Joining a fixed pair**

```go
// Good: a fixed pair of tasks, both joined before returning
var wg sync.WaitGroup
wg.Go(func() { process(ctx, first) })
wg.Go(func() { process(ctx, second) })
wg.Wait()
```

`process` must honor `ctx` and must not panic; `WaitGroup.Go` does not propagate
errors or cancel tasks. For variable-size input or sibling cancellation on
error, use the bounded `errgroup` pattern in `references/ADVANCED-PATTERNS.md`.
`bash <installed-skill-dir>/../go-security/scripts/check-bounds.sh` reports an
errgroup `Go` in a loop with no `SetLimit` (`errgroup-unbounded`) and a `go`
statement in an HTTP handler (`goroutine-per-request`).

**Test for leaks** with `synctest.Test`, which fails when a goroutine
started in its bubble is still *durably* blocked once the test function
returns: on a channel made in the bubble, `sync.Cond.Wait`, a bubble
`WaitGroup.Wait`, or `time.Sleep`. A goroutine stuck in `Mutex.Lock`, in I/O,
or on a channel made outside the bubble makes `Test` hang until `-timeout`
instead. Outside a bubble, read the `goroutineleak` profile in the tested
process;
[DIAGNOSTIC-TOOLS.md](../go-troubleshooting/references/DIAGNOSTIC-TOOLS.md#stack-dumps)
has the in-process form and what it misses. Keep
[go.uber.org/goleak](https://pkg.go.dev/go.uber.org/goleak) where the project
already uses it; do not add the module for code a bubble can host.

## Share by Communicating

> "Do not communicate by sharing memory; instead, share memory by communicating."

For a reported race, reproduce the conflicting accesses with
`go test -race -count=1 -run TestName ./pkg`. Inspect both stacks, identify
the shared state and establish ownership or synchronization. Repeat with
the same workload and the package suite. A clean run covers exercised paths only.

Use this decision tree as a heuristic. Existing ownership and fairness
requirements take precedence over line count.

```
Do you need a goroutine at all?
├─ No — a return value or a synchronous call does it → no goroutine, no channel
└─ Yes
   ├─ Handing a value or ownership to another goroutine → channel
   ├─ Protecting shared state (cache, counter, map)      → sync.Mutex / RWMutex; atomic.* for one word
   ├─ Fan-out that must be bounded                       → errgroup SetLimit (x/sync in go.mod) or wg.Go + semaphore
   └─ Both fit                                           → the one with fewer lines
```

A goroutine whose caller immediately waits for it is a function call with
extra steps — it is on the hunt list in
[go-code-refactor](../go-code-refactor/references/OVER-ENGINEERING.md).

## Synchronous Functions

> **Normative**: Prefer synchronous functions over asynchronous ones.

## Mutexes

**Don't embed mutexes** — use a named `mu` field to keep `Lock`/`Unlock` as
implementation details, not exported API.

**No recursive `RLock`.** A method holding `mu.RLock` never calls one that
takes `mu.RLock` again: once a writer waits in `Lock`, the second `RLock`
blocks behind it and neither proceeds. Split the body into an unlocked
`…Locked` variant that both public methods call.

## Channel Direction

> **Normative**: Specify channel direction where possible.

### Channel Size: One or None

As a starting heuristic, channels have size **zero** (unbuffered) or **one**. Any other size
requires justification for:

- How the size was determined
- What prevents the channel from filling under load
- What happens when writers block

A semaphore channel (`make(chan struct{}, n)` for the bounded fan-out above)
is not a buffer: `n` is the concurrency limit, and that is its justification.

## Atomic Operations

Use `atomic.Bool`, `atomic.Int64`, etc. from the standard `sync/atomic` package
for type-safe atomic operations. Keep `go.uber.org/atomic` when already
used by the project or when a required operation is absent from the standard
library.

## Related Skills

- [go-resilience](../go-resilience/SKILL.md): bulkhead admission, backpressure, rate scope, recovery budgets.
- [go-context](../go-context/SKILL.md): deriving contexts, deadlines, cancel causes, request-scoped values.
- [go-error-handling](../go-error-handling/SKILL.md): errors from goroutines, errgroup.
- [go-defensive](../go-defensive/SKILL.md): shared state at API boundaries, defer for cleanup.
- [go-interfaces](../go-interfaces/SKILL.md): receiver types for types holding sync primitives.
- [go-troubleshooting](../go-troubleshooting/SKILL.md): goroutine dumps, race reports, the symptom catalog when the cause is unknown.
