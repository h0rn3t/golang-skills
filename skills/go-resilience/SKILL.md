---
name: go-resilience
description: Use when handling Go dependency failures or overload with retries, backoff/jitter, budgets, idempotency, duplicate delivery, circuit breakers, bulkheads, rate limits, backpressure, or degradation. Unknown root causes belong to go-troubleshooting.
---

# Go Resilience

Preserve operation semantics while bounding time, work, and failure impact.
A timeout leaves the remote outcome uncertain; another attempt consumes real
capacity and may repeat a side effect.

## Resource Routing

- `references/RETRIES-AND-IDEMPOTENCY.md` - Read for HTTP/RPC retries, Retry-After, request replay, ambiguous outcomes, duplicate events, or durable deduplication.
- `references/LOAD-AND-DEGRADATION.md` - Read for concurrency/rate admission, queue bounds, circuit breakers, recovery, fallback, or multi-tenant/fleet limits.

## Start With the Contract

Identify the operation's side effects, replay guarantee, caller deadline,
dependency capacity/quota, and required behavior when it cannot complete.
Inspect existing SDK, transport, proxy, and queue policies before adding a
wrapper. Defaults in different layers can multiply attempts.

Implement or review the protection the task needs; a routine client does not
need every pattern below. Preserve explicit delivery, consistency, freshness,
and security requirements.

## Choose the Protection

| Problem | First mechanism | Boundary |
|---|---|---|
| A dependency call runs too long | End-to-end budget with bounded attempts | Cancellation does not undo remote effects |
| A transient failure on a replay-safe operation | Bounded retry with backoff/jitter | Permanent errors and ambiguous unsafe writes stop |
| Extra attempts sustain an outage | Retry budget and one coordinated owner | Per-call attempt count alone cannot cap fleet load |
| Too much simultaneous work | Bulkhead / bounded concurrency | Bound waiting work too; a semaphore is not a rate limit |
| Requests exceed a quota | Rate admission and bounded backpressure | State whether quota is per process, tenant, or fleet |
| A failing dependency needs recovery time | Circuit breaker if rejection adds value | It neither limits all concurrency nor makes replay safe |
| An optional dependency is unavailable | Contract-approved degraded result | No invented success, weaker authorization, or unmarked stale data |

Follow [go-packages](../go-packages/SKILL.md) before adding a library.
`golang.org/x/time/rate` is an external Go module for token buckets; the standard
library has no general circuit breaker.

## Retry Invariants

- Retry only when both the failure classification and operation contract permit
  replay. A 5xx or network timeout does not prove nothing happened; documented
  429 handling is not forbidden merely because it is a 4xx.
- Count **total attempts including the first**. Bound attempts, elapsed time,
  and aggregate extra traffic; inventory unavoidable lower-layer attempts.
- Queueing, rate admission, backoff, attempts, and response processing share the
  caller's total budget. Each attempt derives from it and can have a shorter
  timeout. Do not reset the total budget or detach retries after cancellation.
- Use capped exponential backoff with jitter and a cancellation-aware wait.
  A valid server retry delay is a lower bound under this policy: do not shrink
  it to a local cap. If it cannot fit, stop or use an already-authorized durable
  rescheduling path; parsing overflow is not permission to retry earlier.
- Use a fresh replayable request body for each attempt: the Transport may still
  be reading the previous one ([go-http](../go-http/SKILL.md#clients)).
  Finish/close a discarded response and release attempt resources before
  waiting. Preserve the attempt context until the accepted response body is
  consumed or explicitly handed off with cleanup ownership; returning from
  `Do` does not finish the body.
- Scope retry ownership where operation semantics are known. Application, SDK,
  mesh, and broker retries must compose to a bounded policy rather than retry
  independently. Every real attempt passes dependency admission and breaker gates.

The whole policy in one function — the caller classifies the failure, the
loop owns the budget, the wait, and cancellation:

```go
// retry makes at most attempts calls, with capped, jittered backoff between them.
// ctx's deadline is the only elapsed-time bound: without one, a server delay of
// any length is slept out, so callers give ctx a deadline. base is at most an
// hour: base<<20 must fit a Duration.
func retry(ctx context.Context, attempts int, base, maxWait time.Duration,
    attempt func(context.Context) (retryAfter time.Duration, retryable bool, err error)) error {
    if base < 0 || maxWait < 0 || base > time.Hour {
        return errors.New("retry: invalid backoff duration")
    }
    var err error
    for i := range attempts {
        if ctx.Err() != nil { // before every attempt, the first one included
            return errors.Join(ctx.Err(), err)
        }
        var retryAfter time.Duration
        var retryable bool
        retryAfter, retryable, err = attempt(ctx)
        if err == nil || !retryable || i == attempts-1 {
            return err
        }
        if retryAfter < 0 {
            return errors.Join(err, errors.New("retry: negative retry delay"))
        }
        wait := min(base<<min(i, 20), maxWait) // an uncapped shift overflows to a negative wait
        wait = wait/2 + rand.N(wait/2+1) //nolint:gosec // G404: retry jitter, not a secret; within [wait/2, wait]
        wait = max(wait, retryAfter)     // Retry-After is a lower bound
        if d, ok := ctx.Deadline(); ok && time.Until(d) <= wait {
            return err // the wait outlasts the budget: stop now, do not sleep it out
        }
        select { // with a zero wait it may pick the timer; the loop's check still stops
        case <-ctx.Done():
            return errors.Join(ctx.Err(), err)
        case <-time.After(wait):
        }
    }
    return errors.New("retry: attempts < 1, nothing was tried") // not a success
}
```

`attempt` closes a discarded response before returning (closing is enough:
[go-http](../go-http/SKILL.md#clients)), and the permit for the dependency is
released before the wait, not held through it.

## Idempotency and Delivery

A key is meaningful only when the receiver enforces it. Keep one key per logical
operation, stable payload, and documented account/tenant scope and retention.
A new attempt is not a new operation. For an already-sent request, recover the
key actually sent; a newly chosen stable key cannot deduplicate an earlier one. An in-memory map is insufficient for
cross-replica or restart-safe deduplication.

Use durable atomic claims and explicit in-progress/completed/unknown states for
duplicate delivery. A lease expiring does not prove the previous worker stopped
or the remote operation failed. SQL can atomically bind local effects to a
receipt; a local transaction/outbox does not atomically commit an unrelated
remote effect. If its outcome cannot be reconciled and replay is unsafe, expose
that limit instead of promising exactly-once completion.

Deduplication is not ordering: at-least-once delivery also delivers late, and
an older event applied second reverts the row. An event that sets state
carries a version or source timestamp, and the write keeps the newest: the
`UPDATE` sets the new version and matches only `WHERE id = … AND version <`
the event's version, so an older event changes no row (the statement is in
[RETRIES-AND-IDEMPOTENCY.md](references/RETRIES-AND-IDEMPOTENCY.md#durable-duplicate-handling)).

## Overload and Recovery

Bound admission **before** spawning unbounded goroutines. Choose reject, wait,
or durable backpressure from the caller's contract; do not silently drop work
that must be retained. Both admission and waiting need cancellation/lifetime
bounds. Isolate expensive tenants or dependencies without unbounded per-key state.
A queue of side effects a request leaves behind (audit records, emails,
notifications) states which policy it takes when full; an effect the contract
requires is written to an outbox in the transaction of the change it records
([durable handoff](references/RETRIES-AND-IDEMPOTENCY.md#durable-duplicate-handling)),
not to a queue that drops it.

Release a dependency's per-attempt concurrency permit during backoff; retain a
separate bound on pending logical work. Rate tokens govern attempts over time,
not in-flight calls. Multiple local limiters do not enforce one global quota.

A breaker samples relevant dependency outcomes, limits half-open probes, and
ignores stale completions from earlier state generations. Only the
dependency's own failures count: a caller's `context.Canceled`, a local
rejection, and a validation error leave the breaker unchanged. A
`DeadlineExceeded` counts when the per-attempt timeout fired and not when the
caller's context had already ended (`ctx.Err() != nil` on the caller's `ctx`).
Coordinate recovery admission so retries cannot bypass an open breaker or flood
the recovering dependency. Choose windows/thresholds from traffic and failure
behavior, not universal magic numbers; with no traffic data they are
constructor parameters, and the report names the chosen values as assumptions.

Fallback is an alternate result with a contract: identity scope, freshness,
consistency, and caller-visible degradation. Preserve security decisions and
required side effects. Returning an empty list or cached allow on failure is
not a neutral substitute. Route authorization rules to
[go-security](../go-security/SKILL.md).

## Verify Failure Behavior

Test the selected policy, not just eventual success. Use controlled outcomes,
recorded attempt times/counts, injected randomness/clock or `testing/synctest`
where suitable; real network I/O still needs appropriate test seams.

- Cancellation before admission, during backoff, and during the active call;
  exhausted deadlines start no further intended attempts.
- Nonretryable errors stop; safe transient errors recover within budget;
  server delay is honored; request bodies replay and response cleanup occurs.
- Concurrent duplicates, payload mismatch, and crash windows do not produce
  unsupported guarantees; test durable constraints with the actual database.
- Saturation bounds in-flight and queued work, preserves required delivery, and
  contains a noisy tenant. Recovery probes remain bounded under concurrency.
- Fallback preserves identity/freshness/error semantics; old breaker outcomes
  cannot change a newer state. Observe logical requests separately from attempts,
  retries exhausted/suppressed, queue wait/rejection, and degraded responses.

Use [go-testing](../go-testing/SKILL.md) for test mechanics and
[go-linting](../go-linting/SKILL.md) for the actual repository gate. Race tests
can expose in-process synchronization bugs; they do not establish distributed
idempotency. Report executed results, unrun checks, and remaining contract
limits honestly; follow [go-style-core](../go-style-core/SKILL.md#how-much-to-say)
for report length. A proposed policy is not evidence of outage recovery.

## Related Skills

- [go-http](../go-http/SKILL.md): clients, transports, response handling, server shutdown.
- [go-context](../go-context/SKILL.md) and [go-concurrency](../go-concurrency/SKILL.md): cancellation propagation, goroutine lifetime, synchronization.
- [go-database](../go-database/SKILL.md): transactions, constraints, pool and query mechanics.
- [go-error-handling](../go-error-handling/SKILL.md) and [go-logging](../go-logging/SKILL.md): error matching and structured logs; no high-cardinality or secret metric labels.
- [go-troubleshooting](../go-troubleshooting/SKILL.md): incident evidence and diagnosis before speculative retry or breaker changes.
