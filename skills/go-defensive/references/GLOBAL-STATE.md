# Global State Patterns

> Sources: source/google-go-styleguide/best-practices.md (Global state); source/effective-go/effective_go.html (Initialization)
> Authority: advisory
> Last verified: 2026-09-29

## When Global State Is Acceptable

Not all package-level variables are harmful. Global state is appropriate when
it is **truly process-wide** and **not worth injecting**:

- **Default instances** — `slog.Default()`, `log.Default()`, `flag.CommandLine`
- **Compiled-once values** — `regexp.MustCompile(...)` at package level
- **Registries** — `database/sql.Register`, `image.RegisterFormat`
- **Singleton infrastructure** — a process-wide metric collector or trace exporter

## Injecting Time

A common case: replacing `time.Now` for deterministic tests.

**Bad**
```go
func IsExpired(expiry time.Time) bool {
    return time.Now().After(expiry) // reads the clock: a test controls it only inside a synctest bubble
}
```

**Good**
```go
func IsExpired(now, expiry time.Time) bool {
    return now.After(expiry)
}
```

Pass `time.Now()` from the caller and a fixed instant from the test.
No clock type is necessary.

```go
expiry := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
if !IsExpired(expiry.Add(time.Second), expiry) {
    t.Error("IsExpired(expiry+1s, expiry) = false, want true")
}
```

Keep `time.Now` if the code waits on a timer, sleeps or must preserve its
signature. Run the test inside `synctest.Test`. Its fake clock starts at
midnight UTC on 2000-01-01. Time advances only when all goroutines in the
bubble are durably blocked
([go-testing](../../go-testing/SKILL.md#use-the-toolchains-test-apis)).
