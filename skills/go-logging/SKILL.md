---
name: go-logging
description: Use when choosing a logging approach, configuring slog, writing structured log statements, or deciding log levels in Go. Also use when making a Go service observable. This includes request-scoped context, trace correlation, metric shape and label cardinality, dashboards and alerts as done-criteria. Also use when setting up production logging or migrating from log to slog, even if the user doesn't explicitly mention logging. Does not cover error handling strategy (see go-error-handling).
---

# Go Logging

## Resource Routing

- `references/LEVELS-AND-CONTEXT.md` - Read when choosing log levels, deciding logger-in-context versus explicit parameters, or excluding sensitive fields.
- `references/LOGGING-PATTERNS.md` - Read when configuring slog handlers, logging HTTP requests, testing handlers, or migrating from `log.Printf`.
- `references/OBSERVABILITY.md` - Read for post-rollout checks, metrics, histograms, route labels or production profiles. Include OpenTelemetry log correlation, propagation and sampling.

## Choosing a Logger

> **Normative**: Use `log/slog` for new code if the package has no logger.
> Keep existing zap, zerolog or logrus usage
> ([House Style Wins](../go-style-core/SKILL.md#house-style-wins)).
> For migrations, follow [go-packages](../go-packages/SKILL.md).

Add a third-party logger only if profiling identifies `slog` as a bottleneck.

---

## Structured Logging

> **Normative**: Always use key-value pairs. Never interpolate values into the message string.

The message is a **static description** of what happened. Dynamic data goes in
key-value attributes:

```go
// Good: static message, structured fields
slog.Info("order placed", "order_id", orderID, "total", total)

// Bad: dynamic data baked into the message string
slog.Info(fmt.Sprintf("order %d placed for $%.2f", orderID, total))
```

### Key Naming

> **Advisory**: Use `snake_case` for log attribute keys.

### Typed Attributes

Use typed constructors on hot paths to avoid allocations.
Group related attributes with `slog.GroupAttrs`. Its `...Attr` signature lets
the compiler check arguments. `slog.Group` takes `...any`.

```go
slog.LogAttrs(ctx, slog.LevelInfo, "request handled",
    slog.String("method", r.Method),
    slog.Int("status", code),
    slog.Duration("elapsed", elapsed),
    slog.GroupAttrs("client", slog.String("ua", ua), slog.String("region", region)),
)
```

### Fanning out to several sinks

Use `slog.NewMultiHandler` to send records to multiple handlers.
For example, send JSON to stdout for processing and text to stderr for people.

```go
logger := slog.New(slog.NewMultiHandler(
    slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}),
    slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}),
))
```

Set each handler's level and format independently. `Enabled` returns true
if any child accepts the level. To discard logs, pass
`slog.New(slog.DiscardHandler)`. Do not write a no-op handler.

---

## Log Levels

- Use Warn or Info when no one needs to act.
- Use Debug for information useful only during debugging.
- Give `slog.Error` the original error in the `"err"` attribute.

On hot paths, check `logger.Enabled(ctx, slog.LevelDebug)` before allocating
debug attributes.

---

## Request-Scoped Logging

> **Advisory**: Derive loggers from context to carry request-scoped fields.

1. In middleware, add the request ID, user ID or trace ID to the logger.
2. Pass the logger in the context for handlers and middleware. For libraries
   and background workers, prefer an explicit logger unless the package already stores it in context
   ([decision table](references/LEVELS-AND-CONTEXT.md#when-to-use-each)).
3. If the context carries a logger, retrieve it with the package's existing accessor.
   Call `logger.InfoContext` or `logger.ErrorContext` on that logger.
   Package functions such as `slog.InfoContext` use the default logger.
   Passing the context to `Handler.Handle` alone does not select the request logger.
   The built-in `TextHandler` and `JSONHandler` ignore the context.

To record an ID, enrich the logger or read the ID in a custom handler.
In a custom handler, wrap the results of `WithAttrs` and `WithGroup` too.
Otherwise `With` can drop the field.
See [LOGGING-PATTERNS.md](references/LOGGING-PATTERNS.md#context-attributes).

---

## Log or Return, Not Both

Follow [go-error-handling](../go-error-handling/SKILL.md#error-flow).
Only the top-level handler may both log the details and send a status.
Make one `*Context` call with the required fields. Here `logger` is the request logger.

```go
logger.ErrorContext(r.Context(), "checkout failed", "err", err, "user_id", uid)
http.Error(w, "internal error", http.StatusInternalServerError)
```

---

## Production Observability

During diagnosis, log only fields that distinguish the remaining causes.
Exclude sensitive data even locally. Remove probes after the experiment.

Add a permanent signal only within scope, separately from temporary probes.
Identify the operator action, cost bound and telemetry gap. Use the service's
usual levels and fields.

Before you finish a service feature, verify that operators can detect failure.

- Count operations and errors. Connect each metric to a dashboard or alert.
- Join logs and traces by trace ID.
- Bound labels to values such as method, route pattern and status.
  Never use user IDs, full URLs or request bodies.

See [OBSERVABILITY.md](references/OBSERVABILITY.md) for metric shapes, routes,
OpenTelemetry and profiles.

---

## What NOT to Log

> **Normative**: Never log secrets, credentials, PII, or high-cardinality unbounded data.

Give secrets a type that prints `[REDACTED]`. Cover each output path.

- `slog` calls `LogValue` only for the attribute value itself.
- A containing struct, slice or map can go through `fmt` (`TextHandler`,
  `%v`, `%#v`, errors with `%s`) or `encoding/json` (`JSONHandler`, `json.Marshal`).

```go
// Token is a credential; slog, %v/%+v/%#v/%s/%q, and JSON values print [REDACTED].
type Token string

func (Token) LogValue() slog.Value         { return slog.StringValue("[REDACTED]") }
func (Token) String() string               { return "[REDACTED]" }
func (Token) GoString() string             { return "[REDACTED]" }
func (Token) MarshalText() ([]byte, error) { return []byte("[REDACTED]"), nil }

// client holds its token in an unexported field, where fmt cannot call
// Token's methods, so client prints itself without it.
type client struct {
	baseURL string
	token   Token
}

func (c client) String() string       { return "client{" + c.baseURL + "}" }
func (c client) GoString() string     { return c.String() }
func (c client) LogValue() slog.Value { return slog.StringValue(c.String()) }
```

An exported `Token` field can redact itself when a `Config` prints.
For an unexported field, `fmt` cannot call `String` or `GoString`.
Make the containing struct omit the secret as `client` does. Otherwise
`TextHandler`, `%v`, `%+v` and `%#v` expose it.
Convert with `string(tok)` only where you must send the secret.

Log individual safe fields such as `"base_url", c.baseURL`. Avoid logging
containers of secrets. Unsupported verbs can leak the value
(`%d` produces `%!d(main.Token=…)`). JSON v1 writes `map[Token]V` keys
directly from the string and bypasses `MarshalText`.

Use `slog` attributes for request values. Both handlers quote or escape them.
With `%s`, `log.Printf` and `fmt` write CR/LF verbatim and allow forged lines.

Treat trackers and analytics SDKs (Sentry, Segment) as log sinks.
Send the user ID. Remove email, phone and request headers in the SDK's
before-send hook.

---

## Related Skills

- [go-error-handling](../go-error-handling/SKILL.md): log or return, the handle-once pattern.
- [go-context](../go-context/SKILL.md): which request-scoped values a context may carry.
- [go-performance](../go-performance/SKILL.md): hot-path logging and allocations in log calls.
- [go-code-review](../go-code-review/SKILL.md): reviewing logging in a PR.
