---
name: go-resilience
description: Use when handling Go dependency failures or overload with retries, backoff/jitter, budgets, idempotency, duplicate delivery, circuit breakers, bulkheads, rate limits, backpressure, or degradation. Unknown root causes belong to go-troubleshooting.
---

# Go Resilience

Preserve operation semantics. Limit time, work and failure impact.
After a timeout, the remote outcome can be unknown. Each new attempt
consumes capacity and can repeat a side effect.

## Resource Routing

- `references/RETRIES-AND-IDEMPOTENCY.md` - Read for HTTP/RPC retries, Retry-After, request replay, ambiguous outcomes, duplicate events, or durable deduplication.
- `references/LOAD-AND-DEGRADATION.md` - Read for concurrency/rate admission, queue bounds, circuit breakers, recovery, fallback, or multi-tenant/fleet limits.

## Start With the Contract

1. Identify side effects, replay guarantees, the caller deadline,
   dependency capacity or quota and required failure behavior.
2. Inspect SDK, transport, proxy and queue policies before adding a
   wrapper. Retries in separate layers can multiply attempts.
3. Select only the protections the task needs. Preserve explicit delivery,
   consistency, freshness and security requirements.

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

1. **Classify the failure.** Retry only if the failure and the operation
   contract permit replay. A 5xx or timeout can follow a successful write.
   Follow documented 429 recovery even though the code is a 4xx.
2. **Coordinate retries.** Assign one owner that knows the operation.
   Account for application, SDK, mesh and broker retries. Count
   **total attempts including the first** and any unavoidable lower-layer
   attempts. Limit attempts, elapsed time and aggregate extra traffic.
   Apply admission and breaker checks to each real attempt.
3. **Share the caller's budget.** Include queueing, rate admission, backoff,
   attempts and response processing. Derive each attempt from the caller.
   You can shorten its timeout. Never reset the total budget or continue
   after cancellation.
4. **Isolate each request.** Use a fresh replayable body for each attempt.
   The Transport can still read the previous body
   ([go-http](../go-http/SKILL.md#clients)).
5. **Handle the response.** Close discarded responses and release attempt
   resources before waiting. For accepted responses, keep the context
   alive until you consume the body or transfer cleanup ownership.
   Returning from `Do` does not complete the body.
6. **Wait with cancellation.** Use capped exponential backoff with jitter.
   Treat a valid server delay as a minimum, even above the local cap.
   Never retry early on parsing overflow. If the delay cannot fit, stop
   or use an already authorized durable rescheduling path.

Here the caller classifies failures. The loop checks the budget, waits
and handles cancellation.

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

In `attempt`, close discarded responses before returning
([go-http](../go-http/SKILL.md#clients)). Release the dependency permit
before the wait.

## Idempotency and Delivery

- Check that the receiver enforces the key. Use one key and a stable
  payload per logical operation. Reuse the key for every attempt: a new
  attempt is not a new operation. Check that the key's account or tenant
  scope and retention are documented. For a request already sent, recover the original key.
  A new key cannot deduplicate that request.
- For duplicate delivery, use durable atomic claims. Distinguish
  in-progress, completed and unknown states. An in-memory map cannot
  cover replicas or restarts. Lease expiry proves neither worker
  termination nor remote failure.
- Use a SQL transaction to bind local effects to a receipt. A local
  transaction or outbox cannot commit a separate remote effect atomically.
  If you cannot reconcile the result or replay safely, report the limit.
  Do not promise exactly-once completion.
- Check ordering separately. At-least-once delivery can deliver older
  events late. Include a version or source timestamp in each state event.
  Set the new version in `UPDATE` only where `id` matches and
  `version` is less than the event version. An older event must change
  no row. See [RETRIES-AND-IDEMPOTENCY.md](references/RETRIES-AND-IDEMPOTENCY.md#durable-duplicate-handling).

## Overload and Recovery

Limit admission **before** starting goroutines. Follow the caller's
contract for rejection, waiting or durable backpressure. Bound admission
and waiting by lifetime and cancellation. Isolate expensive tenants
or dependencies. Limit per-key state.

For audit records, emails and notifications, specify what happens when
the queue fills. Never silently drop required work. Write required effects
to an outbox in the same transaction as the recorded change
([durable handoff](references/RETRIES-AND-IDEMPOTENCY.md#durable-duplicate-handling)).

Release per-attempt concurrency permits during backoff. Limit pending
logical work separately. Rate tokens limit attempts over time.
Use a separate limit for in-flight calls. Local limiters alone cannot
enforce a global quota.

For a circuit breaker, limit half-open probes and discard completions
from earlier state generations. Apply the same admission rules to retries
to prevent bypass or a surge during recovery.

| Outcome | Count as a dependency failure? |
|---|---|
| Caller `context.Canceled`, local rejection or validation error | No |
| `DeadlineExceeded` after the caller context ended (`ctx.Err() != nil`) | No |
| Per-attempt timeout while the caller is still active | Yes |

Choose windows and thresholds from traffic and failure data.
If data is missing, expose constructor parameters. Report the chosen
values as assumptions.

Define identity scope, freshness, consistency and visible degradation
for each fallback. Preserve security decisions and required side effects.
An empty list or cached allow on failure is not a neutral fallback.
Follow [go-security](../go-security/SKILL.md) for authorization.

## Verify Failure Behavior

Control outcomes and record attempt times and counts. Where suitable,
inject randomness and a clock or use `testing/synctest`. Isolate real
network I/O separately. Test applicable cases.

- Cancel before admission, during backoff and during a call. Verify
  that an expired deadline prevents further intended attempts.
- Confirm that permanent errors stop retries. Exercise recovery from
  safe transient failures within budget. Check server delays, request
  replay and response cleanup.
- Test concurrent duplicates, payload mismatch and crashes. Check durable
  constraints against the actual database. Claim only demonstrated guarantees.
- Saturate the system. Check active and queued limits, required delivery,
  tenant isolation and concurrent recovery probe limits.
- Check fallback identity, freshness and error semantics. Confirm that
  old breaker results cannot change newer state.
- Measure logical requests separately from attempts, exhausted or
  suppressed retries, queue waits, rejections and degraded responses.

Follow [go-testing](../go-testing/SKILL.md) for test mechanics and
[go-linting](../go-linting/SKILL.md) for the repository gate. Race tests
can expose local synchronization bugs. They cannot prove distributed
idempotency. Report results, unrun checks and remaining contract limits.
Follow [go-style-core](../go-style-core/SKILL.md#how-much-to-say)
for report length. A proposed policy alone cannot prove outage recovery.

## Related Skills

- [go-http](../go-http/SKILL.md): clients, transports, response handling, server shutdown.
- [go-context](../go-context/SKILL.md) and [go-concurrency](../go-concurrency/SKILL.md): cancellation propagation, goroutine lifetime, synchronization.
- [go-database](../go-database/SKILL.md): transactions, constraints, pool and query mechanics.
- [go-error-handling](../go-error-handling/SKILL.md) and [go-logging](../go-logging/SKILL.md): error matching and structured logs; no high-cardinality or secret metric labels.
- [go-troubleshooting](../go-troubleshooting/SKILL.md): incident evidence and diagnosis before speculative retry or breaker changes.
