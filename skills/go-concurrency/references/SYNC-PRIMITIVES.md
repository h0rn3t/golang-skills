# Sync Primitives Patterns

> Sources: source/uber-go-style/style.md (Zero-value Mutexes are Valid, Do not embed mutexes, Atomic); https://pkg.go.dev/sync/atomic; https://pkg.go.dev/time#NewTimer
> Authority: advisory
> Last verified: 2026-10-19

## Don't Embed Mutexes

If you use a struct by pointer, the mutex should be a non-pointer field. Do not
embed the mutex on the struct, even if the struct is not exported.

---

## Atomic Operations

Prefer typed atomics in new code. Before replacing an existing `int64` or
`unsafe.Pointer` with `atomic.Int64` or `atomic.Pointer[T]`, find all struct
copies. The change makes the struct noncopyable. `go vet` then reports
`passes lock by value: … contains sync/atomic.noCopy`.
`go fix -atomictypes ./...` changes the field and leaves those copies intact.

Migrate all uses of a type together. Check for semantic differences.
For example, `atomic.Value` panics on a nil store or a dynamic type change.

---

## Run Once

Use `sync.OnceFunc`, `sync.OnceValue` or `sync.OnceValues` to replace a
`sync.Once`, a result field and a getter. The wrapper runs the function at
most once. Each caller receives the same result or the same panic.

```go
// Good: one declaration; every call returns the same *Config
var config = sync.OnceValue(load)
```

For fallible work, return `(T, error)` with `sync.OnceValues`. This also
caches failures. If a dial or token fetch can fail temporarily, protect a
field with a mutex and store only successes. The next call can then retry.

---

## Timers

Timer channels are unbuffered. `Stop` and `Reset` leave no stale value.
The garbage collector can reclaim unreferenced timers without `Stop`.

- Delete `if !t.Stop() { <-t.C }`. Use `t.Reset(d)` alone. A fired timer
  with an undelivered value still returns true from `Stop`. If the timer
  already stopped or delivered the value, the drain blocks.
- Remove `GODEBUG=asynctimerchan=1` from deployments. It prevents startup
  (`removed GODEBUG "asynctimerchan"`).
- For idle timeouts, create one `time.NewTimer` before the loop. Call
  `t.Reset(d)` after each message. A repeated `time.After` in a `select`
  allocates a timer per iteration and restarts after any other case wins.
- For one deadline across the loop, create `context.WithTimeout` once.

---

## Channel Direction Examples

Specifying direction prevents accidental misuse:

```go
// Good: Direction specified - clear ownership
func sum(values <-chan int) int {
    total := 0
    for v := range values {
        total += v
    }
    return total
}
```
