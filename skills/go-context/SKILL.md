---
name: go-context
description: Use when handling Go context.Context, cancellation, deadlines, timeouts, or request-scoped values and parameter placement. Goroutine lifecycle and synchronization belong to go-concurrency.
---

# Go Context Usage

## Resource Routing

- `references/PATTERNS.md` - Read when deriving contexts, checking cancellation, handling HTTP request contexts, or using typed context-value keys.
- `references/SHARED-REQUESTS.md` - Read when several callers wait for one request or load.

## Service startup

Derive a short startup deadline from the application context for connecting
and checking dependencies. Cancel the startup context as soon as setup returns
on success or failure. Pass the application context to long-lived workers.
Check whether a constructor retains its context for background work before
passing a startup deadline. Bound the initial probe separately in that case.

Verify both lifetimes with explicit synchronization. Cancel startup after
successful setup and verify a worker still serves a request. Cancel the
application and wait for the worker to exit. Force a timeout during setup
and check [partial cleanup](../go-defensive/SKILL.md#partial-initialization).

## Shared Requests

If several callers wait for one request, give that request its own lifetime.

- **One caller leaves.** That caller returns at once. The others keep waiting,
  so the shared request must not use the first caller's cancellation.
- **The last caller leaves.** Cancel the request unless its result has another
  use, such as filling a cache.
- **The source hangs.** Set a deadline on the shared request itself.
- **The source panics.** Choose one policy. If the source must not panic, write
  that precondition beside it and promise no recovery. If the contract promises
  an error, [recover around the source call alone](../go-defensive/SKILL.md#panic-and-recover).
  Every waiter gets the error, and the next caller starts a new request.

If the contract does not choose between stopping and finishing after the last
caller, state your choice in the doc comment and the report. Test each case
that the contract covers. See the [shared request example](references/SHARED-REQUESTS.md).

## Context as First Parameter

Pass `ctx context.Context` as the **first parameter** of each function or
method that needs it. Do not store a Context in a struct (`containedctx`
reports this). Exception: a method whose signature must match a standard or
third-party interface. Do not substitute a custom type or another interface.

---

## Where to Put Application Data

- Prefer a parameter, then the receiver, then a global.
- Use context values only for request data that crosses APIs, such as a
  request ID, trace ID or authenticated principal.
- Keep optional parameters and process configuration out of context values.
- Set deadlines with `WithTimeout` or `WithDeadline`. `WithCancel` only
  inherits deadlines.

Use `context.Background()` only at a deliberate root. If the parent is
temporarily unknown, use `context.TODO()` and track its replacement.
Never pass a nil context.

## Common Patterns

### Deriving Contexts

Call `defer cancel()` immediately after you derive a context.
In a loop, `defer` keeps every context live until the function returns.
Cancel each iteration explicitly or defer `cancel()` in a per-item function.

```go
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
defer cancel()

for _, item := range items {
    itemCtx, cancelItem := context.WithTimeout(ctx, time.Second)
    err := send(itemCtx, item)
    cancelItem() // per iteration, not deferred
    if err != nil {
        return err
    }
}
```

### Cancellation With a Reason

Use `context.Cause(ctx)` to distinguish a local cause from upstream
cancellation. `ctx.Err()` still reports `Canceled` or `DeadlineExceeded`.

- `context.WithCancelCause` returns a `CancelCauseFunc`. Use
  `defer cancel(nil)` for the success path.
- `WithTimeoutCause` and `WithDeadlineCause` return a plain `CancelFunc`.
  Use `defer cancel()`. Only the timer sets the supplied cause.

For work that must outlive a request (audit log, cleanup), use
`context.WithoutCancel(ctx)` to keep values and drop cancellation.
Give the work its own timeout.

---

## Related Skills

- [go-resilience](../go-resilience/SKILL.md): total and attempt time budgets, cancellation-aware backoff, durable retry ownership.
- [go-concurrency](../go-concurrency/SKILL.md): goroutine cancellation, select timeouts, errgroup.
- Returning `ctx.Err()` or `context.Cause(ctx)`: [Cancellation With a Reason](#cancellation-with-a-reason) above.
- [go-interfaces](../go-interfaces/SKILL.md): APIs that take context alongside interfaces.
- [go-logging](../go-logging/SKILL.md): loggers and request IDs carried in context.
