# Panic and Recover Patterns

> Sources: source/effective-go/effective_go.html (Panic, Recover); source/uber-go-style/style.md (Do not Panic)
> Authority: advisory
> Last verified: 2026-12-25

## Contents

- [Panic Guidelines](#panic-guidelines)
  - [When to Panic](#when-to-panic)
  - [Panic in Initialization](#panic-in-initialization)
  - [When Panic IS Acceptable](#when-panic-is-acceptable)
- [Recover in Goroutines and Middleware](#recover-in-goroutines-and-middleware)
- [Recover Around a Shared Call](#recover-around-a-shared-call)

## Panic Guidelines

Return errors for input or environment failures. Reserve panics for
programming errors. An unrecovered panic terminates the process.

### When to Panic

Avoid panic in library functions. Continue if you can safely handle the problem.

A branch no input can reach is an exception. In this example the package
defines every value of an unexported enum. Reaching `default` indicates a bug.

```go
func eval(c opcode, a, b int) int {
    switch c {
    case opAdd:
        return a + b
    case opSub:
        return a - b
    default:
        panic(fmt.Sprintf("eval: unknown opcode %d", c))
    }
}
```

### Panic in Initialization

`init()` may panic when a package cannot set itself up from its own constants
and embedded files — a bug the first test run reports. A value from the
environment is not that case: read it in `main` and return the error.

```go
// Bad: a missing variable is the environment, not a bug in this package
func init() {
    if os.Getenv("USER") == "" {
        panic("no value for $USER")
    }
}

// Good: run, called from main, returns it and main exits non-zero
user := os.Getenv("USER")
if user == "" {
    return errors.New("USER is not set")
}
```

### When Panic IS Acceptable

Beyond initialization, panic is acceptable in these narrow cases:

1. **API misuse** — analogous to how core language panics on out-of-bounds
   access. The `reflect` package uses this approach.
2. **Internal implementation detail with matching `recover`** at the package
   boundary. Panic simplifies deeply-nested control flow while the public API
   still returns errors (the Parse/parseInt pattern below).
3. **`panic("unreachable")`** after `log.Fatal` when the compiler can't detect
   unreachable code.

#### Parse/parseInt Pattern

Use panic internally to unwind complex recursion, but always convert to an error
at the package boundary:

```go
func parseInt(in string) int {
    n, err := strconv.Atoi(in)
    if err != nil {
        panic(&syntaxError{"not a valid integer"})
    }
    return n
}

func Parse(in string) (_ *Node, err error) {
    defer func() {
        if p := recover(); p != nil {
            sErr, ok := p.(*syntaxError)
            if !ok {
                panic(p)  // not ours — re-panic
            }
            err = fmt.Errorf("syntax error: %v", sErr.msg)
        }
    }()
    return &Node{Value: parseInt(in)}, nil
}
```

**Key**: The type check `p.(*syntaxError)` ensures only *our* panics are caught.
Unexpected panics (nil pointer, etc.) propagate normally.

## Recover in Goroutines and Middleware

`net/http` recovers a handler panic, logs it and closes the connection.
A new goroutine must recover its own panic or the process exits.
Call `recover` directly from the deferred function. Use `defer handlePanic()`.
A deferred closure that calls `handlePanic()` makes `recover` return nil.

```go
var wg sync.WaitGroup
wg.Go(func() {
    defer func() {
        if p := recover(); p != nil {
            logger.Error("worker panic", "panic", p, "stack", string(debug.Stack()))
        }
    }()
    work(ctx)
})
wg.Wait() // the goroutine's owner waits for it
```

A recovery middleware re-panics `http.ErrAbortHandler`.
`httputil.ReverseProxy` panics with it when the backend body fails mid-copy.
Middleware that swallows it and writes a 500 hands the client a truncated body
that reads as a complete response.
A panic after the first write has the same effect: `http.Error` appends its text
to a 200. If the header was sent, abort the connection. The example uses the
`responseWriter` from
[go-logging](../../go-logging/references/LOGGING-PATTERNS.md#http-request-logging-middleware),
which records that in `wroteHeader`. Put the logging layer outside `recoverer`.
Then `loggerFromCtx` returns the request logger and the record has the request ID:

```go
func recoverer(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        rw := &responseWriter{ResponseWriter: w}
        defer func() {
            p := recover()
            if p == nil {
                return
            }
            if err, ok := p.(error); ok && errors.Is(err, http.ErrAbortHandler) {
                panic(p) // keep the abort: the client must see a broken response
            }
            loggerFromCtx(r.Context()).ErrorContext(r.Context(), "handler panic", "panic", p, "stack", string(debug.Stack()))
            if rw.wroteHeader {
                panic(http.ErrAbortHandler) // too late for a 500: break the response instead
            }
            http.Error(rw, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
        }()
        next.ServeHTTP(rw, r)
    })
}
```

## Recover Around a Shared Call

Use this form if several callers wait for one external call and the contract
promises them an error after a panic. Run it in the goroutine that makes the
call. Code outside `guarded` keeps its panics, so a bug in the cache stays visible.

```go
// guarded turns a panic of load into an error for every waiting caller.
func guarded(ctx context.Context, load func(context.Context, string) (string, error), key string) (val string, err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "load panic", "panic", p, "stack", string(debug.Stack()))
			err = errors.New("load failed")
		}
	}()
	return load(ctx, key)
}
```

Store the error, remove the failed entry, then wake the waiters once.
Do not use this form if the caller expects the panic to end the process.
