---
name: go-concurrency
description: Use when writing concurrent Go code with goroutines, channels, mutexes, timers, or tickers; parallelizing work; fixing data races; or protecting shared state. Context cancellation belongs to go-context.
---

# Go Concurrency

## Resource Routing

- `references/GOROUTINE-PATTERNS.md` - Read when starting, stopping, or waiting for goroutines.
- `references/SYNC-PRIMITIVES.md` - Read to choose mutexes, atomics, channels or once-like primitives. Also read before stopping, resetting or draining a timer.
- `references/BUFFER-POOLING.md` - Read when considering channel-backed or sync.Pool-style reuse.
- `references/ADVANCED-PATTERNS.md` - Read for bounded errgroup work, cooperative cancellation, request/reply channels, and CPU-bound parallelization.

## Goroutine Lifetimes

For workers started during setup, check [startup deadlines](../go-context/SKILL.md#service-startup) and [partial cleanup](../go-defensive/SKILL.md#partial-initialization).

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

1. Give every goroutine a predictable end time, a cancellation signal or both.
2. Let the owner wait for each goroutine to finish.
3. Keep goroutines out of `init()`. Expose `Close`, `Stop` or `Shutdown`.
4. Keep synchronization local to a function. Put work in synchronous functions.
5. **Bound fan-out.** Never start one goroutine per item of unbounded input.
   - If `go.mod` already requires `golang.org/x/sync`, use `errgroup.Group.SetLimit(n)`.
   - Otherwise use a buffered-channel semaphore with `wg.Go`.
   - Count work across requests too. For each request or event, send audit
     records, email or notifications to a bounded queue with fixed workers.
     Follow [go-resilience](../go-resilience/SKILL.md#overload-and-recovery)
     for overflow policy and the outbox for events you cannot lose.

**Joining a fixed pair**

```go
// Good: a fixed pair of tasks, both joined before returning
var wg sync.WaitGroup
wg.Go(func() { process(ctx, first) })
wg.Go(func() { process(ctx, second) })
wg.Wait()
```

`process` must honor `ctx` and must not panic. `WaitGroup.Go` does not propagate
errors or cancel tasks, and a panic ends the process. If the task can panic,
[recover at its call](../go-defensive/SKILL.md#panic-and-recover). For variable-size input or sibling cancellation on
error, use the bounded `errgroup` pattern in `references/ADVANCED-PATTERNS.md`.
`bash <installed-skill-dir>/../go-security/scripts/check-bounds.sh` reports
an errgroup `Go` in a loop without `SetLimit` (`errgroup-unbounded`).
It also reports a `go` statement in an HTTP handler (`goroutine-per-request`).

**Test for leaks** with `synctest.Test`. Check where a goroutine blocks after
the test function returns.

- A *durably* blocked goroutine in the bubble fails the test. Examples include
  an in-bubble channel, `sync.Cond.Wait`, a bubble `WaitGroup.Wait` or `time.Sleep`.
- A goroutine stuck in `Mutex.Lock`, I/O or a channel created outside the
  bubble makes the test hang until `-timeout`.
- Outside a bubble, read the `goroutineleak` profile in the tested process.
  See [DIAGNOSTIC-TOOLS.md](../go-troubleshooting/references/DIAGNOSTIC-TOOLS.md#stack-dumps)
  for instructions and limits.

Keep [go.uber.org/goleak](https://pkg.go.dev/go.uber.org/goleak) where already
in use. Do not add it for code a bubble can host.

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

If the caller immediately waits for the goroutine, consider a direct call.
See [go-code-refactor](../go-code-refactor/references/OVER-ENGINEERING.md).

## Synchronous Functions

> **Normative**: Prefer synchronous functions over asynchronous ones.

## Mutexes

Use a named `mu` field. Embedding a mutex exposes `Lock` and `Unlock` in the API.

**No recursive `RLock`.** While holding `mu.RLock`, never call a method that
takes the same read lock. A waiting writer blocks the second `RLock` and
causes a deadlock. Let both public methods call a shared `…Locked` method
that assumes the caller holds the lock.

## Check and Act in One Step

If concurrent callers can all pass one check before any of them acts, join the
check with the write that stops the next caller. Two separately locked calls
still leave a gap, and `go test -race` does not report it.

```go
// Begin reports whether key can act now. The limit holds for one Cooldown.
func (c *Cooldown) Begin(key string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Drop expired keys, or last grows forever. This reads every live key.
	maps.DeleteFunc(c.last, func(_ string, at time.Time) bool { return now.Sub(at) >= c.every })
	if _, ok := c.last[key]; ok {
		return false
	}
	c.last[key] = now // reserved before the caller sends anything
	return true
}
```

An update that reads a record, changes it and saves it is one step too. Two
calls that are each safe for concurrent use do not make a safe update.

```go
// Update changes one stored record. mu also covers Get: a Put by another
// Update between Get and Put would be lost. It covers this process only.
func (s *Settings) Update(ctx context.Context, id string, change func(*Record)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.store.Get(ctx, id)
	if err != nil {
		return err
	}
	change(&r)
	return s.store.Put(ctx, r)
}
```

- Hold the lock for the check and the reservation, or from the read to the
  write. Release it before a slow effect such as a message or a payment.
- Send every writer of the record through the same lock. Include deletes, renames
  and writers of derived state such as a stored hash or cache entry.
- Use a lock key that every writer knows from the request, such as the record ID.
- If the lock key must come from a stored record, read the record again under the lock.
  If the key changed, release the lock and retry with the new key.
  If the record is missing, lock a key from the request and then the key of the
  new record, in that order everywhere. Read again under both locks before the write.
  With only the request key, a writer that finds the new record takes another lock.
- A mutex covers one process. If replicas share the limit, use a
  [conditional write](../go-database/SKILL.md#transactions) in their shared store.
  State the scope of the guarantee in the doc comment.
- A sequential transformation of local values needs no lock.
- Release callers together against a store that delays its read. Count the
  effects, not the errors. Do not wait until every caller reaches the store,
  because a correct implementation can admit them one at a time.

## Channel Direction

> **Normative**: Specify channel direction where possible.

### Channel Size: One or None

Start with capacity **zero** (unbuffered) or **one**. For larger buffers,
explain how you chose the size, what prevents saturation under load and what
happens when writers block.

For a semaphore (`make(chan struct{}, n)`), the concurrency limit justifies `n`.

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
