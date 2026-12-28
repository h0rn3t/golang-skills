# Logging Patterns

> Sources: https://pkg.go.dev/log/slog; https://go.dev/blog/slog
> Authority: advisory
> Last verified: 2026-10-01

## Contents

- [Setting Up slog](#setting-up-slog)
- [Handler Configuration](#handler-configuration)
- [Testing with slogtest](#testing-with-slogtest)
- [HTTP Request Logging Middleware](#http-request-logging-middleware)
- [Migration from log.Printf to slog](#migration-from-logprintf-to-slog)

## Setting Up slog

### Dynamic Level Control

Use `slog.LevelVar` to change the minimum level at runtime (e.g., via an
admin endpoint or signal handler):

```go
level := new(slog.LevelVar) // Info until changed
slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})))
level.Set(slog.LevelDebug)
```

---

## Handler Configuration

### Default Attributes

Use `logger.With` for fixed fields; a custom handler is only needed when fields
must be extracted dynamically from each call's context.

### Context Attributes

Wrap the handler to read trace or request IDs from context.
Wrap the results of `WithAttrs` and `WithGroup` too. Promoted methods return
the inner handler. A logger built with `With` would then lose the field.

```go
type traceIDKey struct{}

// traceHandler adds the trace ID that middleware stored in the context.
type traceHandler struct{ slog.Handler }

func (h traceHandler) Handle(ctx context.Context, r slog.Record) error {
    if id, ok := ctx.Value(traceIDKey{}).(string); ok {
        r.AddAttrs(slog.String("trace_id", id))
    }
    return h.Handler.Handle(ctx, r)
}

func (h traceHandler) WithAttrs(as []slog.Attr) slog.Handler {
    return traceHandler{h.Handler.WithAttrs(as)}
}

func (h traceHandler) WithGroup(name string) slog.Handler {
    return traceHandler{h.Handler.WithGroup(name)}
}
```

The field reaches the record only through a `*Context` call. Under an open
`WithGroup`, it lands inside that group.

### Multi-Handler (Fan-Out)

Use `slog.NewMultiHandler` to write to multiple destinations:

```go
logger := slog.New(slog.NewMultiHandler(
    slog.NewJSONHandler(os.Stdout, nil),
    slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}),
))
```

Each destination keeps its own level; [go-logging](../SKILL.md#fanning-out-to-several-sinks) has the rule.

---

## Testing with slogtest

`testing/slogtest` verifies handler implementations with the `Run` form below:

```go
package myhandler_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
	"testing/slogtest"
)

func TestHandler(t *testing.T) {
	var buf bytes.Buffer
	newHandler := func(*testing.T) slog.Handler {
		buf.Reset()
		return slog.NewJSONHandler(&buf, nil) // replace with your handler
	}
	// result parses the one record each slogtest case wrote.
	result := func(t *testing.T) map[string]any {
		var m map[string]any
		if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	slogtest.Run(t, newHandler, result)
}
```

---

## HTTP Request Logging Middleware

A complete middleware that logs each request with timing, status, and
request-scoped fields. Put it outside the recovery layer, so a panic record
carries the request ID: `loggingMiddleware(mux, recoverer(auth(mux)))`, with
[`recoverer`](../../go-defensive/references/PANIC-RECOVER.md#recover-in-goroutines-and-middleware).
The completion record is deferred, because `recoverer` panics again to abort a
response that has started. `mux.Handler` gives the route: `r.Pattern` stays
empty here if a layer between passes on a copy of the request.

```go
func validRequestID(id string) bool {
    if len(id) == 0 || len(id) > 64 {
        return false
    }
    for _, c := range id {
        if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
            continue
        }
        return false
    }
    return true
}

// loggingMiddleware logs every request next serves; mux names its route.
func loggingMiddleware(mux *http.ServeMux, next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        reqID := r.Header.Get("X-Request-ID")
        if !validRequestID(reqID) {
            reqID = uuid.New().String() // standard-library uuid
        }

        logger := slog.With(
            "request_id", reqID,
            "method", r.Method,
        )

        rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}
        ctx := context.WithValue(r.Context(), loggerKey{}, logger)
        r = r.WithContext(ctx)
        _, route := mux.Handler(r)
        aborted := true
        defer func() {
            logger.InfoContext(ctx, "request completed",
                "route", cmp.Or(route, "unmatched"),
                "status", rw.status,
                "aborted", aborted,
                "elapsed_ms", time.Since(start).Milliseconds(),
            )
        }()
        next.ServeHTTP(rw, r)
        aborted = false
    })
}

type responseWriter struct {
    http.ResponseWriter
    status int
    wroteHeader bool
}

func (rw *responseWriter) WriteHeader(code int) {
    if rw.wroteHeader {
        return
    }
    rw.ResponseWriter.WriteHeader(code)
    if code >= 200 || code == http.StatusSwitchingProtocols {
        rw.status = code
        rw.wroteHeader = true
    }
}

func (rw *responseWriter) Write(p []byte) (int, error) {
    if !rw.wroteHeader {
        rw.WriteHeader(http.StatusOK)
    }
    return rw.ResponseWriter.Write(p)
}

func (rw *responseWriter) Unwrap() http.ResponseWriter {
    return rw.ResponseWriter
}

func (rw *responseWriter) FlushError() error {
    if !rw.wroteHeader {
        rw.WriteHeader(http.StatusOK)
    }
    return http.NewResponseController(rw.ResponseWriter).Flush()
}
```

- Use `http.NewResponseController(w)` downstream for flush, hijack and
  deadline operations. `Unwrap` exposes the underlying writer.
- Record the implicit 200 when `FlushError` commits a response. Keep final
  status open for intermediate 1xx responses except 101, which switches protocols.
- If a library asserts `http.Flusher` or `http.Hijacker` directly, supply
  an adapter that implements those interfaces. `Unwrap` alone is insufficient.

### Retrieving the Logger from Context

```go
type loggerKey struct{}

func loggerFromCtx(ctx context.Context) *slog.Logger {
    if l, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok {
        return l
    }
    return slog.Default()
}
```

---

## Migration from log.Printf to slog

### Replace log.Fatalf in main()

```go
// Before
log.Fatalf("failed to connect: %v", err)

// After — slog has no Fatal; use slog + os.Exit in main
slog.Error("connect", "err", err)
os.Exit(1)
```

### Bridge Legacy Code

If migrating incrementally, redirect the standard `log` package output
through slog:

```go
// In main(), after setting up slog:
slog.SetDefault(logger)

// The standard log package now writes through slog's default handler.
// This works because slog.SetDefault also updates log.Default().
```
