# Behavior Traps

> Sources: Go spec; `encoding/json`, `sync`, `slices` package docs; Go release notes 1.22–1.27
> Authority: normative
> Last verified: 2026-08-29

Check the affected cases below before accepting a cleanup.
A smaller diff can still change observable behavior.

## Contents

- [nil vs empty slices and maps](#nil-vs-empty-slices-and-maps)
- [defer](#defer)
- [Error handling](#error-handling)
- [Interfaces and typed nil](#interfaces-and-typed-nil)
- [Concurrency](#concurrency)
- [Slices sharing backing arrays](#slices-sharing-backing-arrays)
- [Loops and closures](#loops-and-closures)
- [Numbers and conversions](#numbers-and-conversions)
- [Receivers and method sets](#receivers-and-method-sets)
- [Struct layout and tags](#struct-layout-and-tags)
- [Evaluation order](#evaluation-order)
- [Maps and randomness](#maps-and-randomness)
- [Modernization traps](#modernization-traps)
- [Pre-commit checklist](#pre-commit-checklist)

---

## nil vs empty slices and maps

`var s []string` and `s := []string{}` behave identically for `len`, `append`,
and `range` — but not on the wire under `encoding/json` v1:

```go
json.Marshal(struct{ Items []string }{nil})        // v1 {"Items":null}; encoding/json/v2 {"Items":[]}
json.Marshal(struct{ Items []string }{[]string{}}) // {"Items":[]}
```

Preserve nil versus empty on success and error paths. Clients can distinguish
the wire values. Go callers can also test `s == nil`.

- A nil map allows reads but panics on writes. Adding `make(map...)` can
  silently turn that panic into a successful write.
- `slices.Clone(nil)` and `maps.Clone(nil)` preserve nil. A `make` followed
  by `copy` or a map-copy loop creates a non-nil empty collection for nil
  input. Before replacing the loop with a clone, check whether a later map
  write could panic. See [go-defensive](../../go-defensive/SKILL.md).

## defer

**Arguments evaluate immediately; the call is deferred.**

```go
defer log.Printf("took %v", time.Since(start))              // runs NOW
defer func() { log.Printf("took %v", time.Since(start)) }() // runs at return
```

Converting between these forms changes the logged value.

**Order is LIFO.** Reordering defers reorders the operations — mutex release
relative to a channel close, for instance.

**Deferred closures see named results.** Moving returns from named to unnamed
while a defer mutates the result changes what the caller receives:

```go
func f() (err error) {
    defer func() {
        if r := recover(); r != nil {
            err = fmt.Errorf("panic: %v", r)
        }
    }()
```

**`defer` in a loop accumulates.** Hoisting a loop body into its own function
makes deferred calls fire per iteration instead of at function exit. That is
usually the fix someone wants, but it *is* a behavior change: handles now close
earlier. Flag it rather than doing it silently.

## Error handling

- Error message text is API: do not rephrase, capitalize, or punctuate.
- Converting `%v` to `%w` makes previously-failing `errors.Is` checks start
  succeeding.
- Consolidating several distinct error returns into one shared error changes
  what `errors.Is` can distinguish.
- `errors.New` at package level is a comparable sentinel; moving it inside a
  function creates a new value per call and breaks `==`.
- A dropped `err` (`_ = f()`) may be load-bearing at the call site. Adding a
  check where none existed changes control flow — record it as a finding.

## Interfaces and typed nil

```go
var p *MyError = nil
var err error = p
err != nil // true — the interface holds a type
```

If you change the return type from `*MyError` to `error`, check each return. For a
nil `*MyError` variable, `return p` makes `err != nil` true. A literal `return
nil` stays nil. Widening a concrete return to an interface
removes methods callers may use; narrowing an interface parameter to a concrete
type breaks callers passing other implementations.

## Concurrency

Almost nothing here is safe to tidy:

- Channel buffer size changes blocking behavior and can turn a deadlock into a
  leak, or the reverse.
- Moving `mu.Lock()` changes the critical section; reordering two acquisitions
  can introduce deadlock.
- `wg.Add` must happen before the goroutine starts. Extracting the goroutine
  into a helper often moves `Add` inside — a race. `wg.Go` makes
  this structurally impossible, which is why the swap is worth doing.
- Replacing goroutine + channel with `errgroup` changes cancellation semantics
  and which error surfaces first.
- `sync.Mutex` → `sync.RWMutex` is not a no-op if any "read" path mutates.
- Timeouts, tickers, and `context.WithTimeout` durations are observable.

If concurrency is touched, verify with `go test -race` and say so explicitly in
the report. See [go-concurrency](../../go-concurrency/SKILL.md).

## Slices sharing backing arrays

`a := b[:n]` shares memory with `b`. Replacing it with a copy — or the reverse —
changes whether writes propagate:

```go
s = append(s[:i], s[i+1:]...) // mutates the original backing array
```

`append` may or may not reallocate depending on capacity. Code relying on
aliasing after append is fragile, but changing it is still a behavior change.
Preserve `make([]T, 0, n)` capacity hints: they move the reallocation point and
therefore the aliasing.

## Loops and closures

Converting `for i := 0; i < len(s); i++` to `for i, v := range s` copies each
element into `v`. If the body writes through `s[i]`, or the elements are large
structs, this is not equivalent.

`range` over a slice evaluates `len` once; the three-clause loop re-evaluates
it. If the body appends, the two loops iterate different numbers of times.

## Numbers and conversions

- `int`, `int64`, and `int32` differ in overflow points. Overflow is defined in
  Go, so code may rely on wrapping.
- `float64` arithmetic is not associative — reordering `a + b + c` can change
  the last bits.
- Integer division truncates toward zero; `a/b*c` and `a*c/b` differ.
- `strconv.FormatFloat` precision and `%v` vs `%f` produce different strings.
  For a float, `%v` and `%g` differ only if its type has `String`, `Error` or `Format`.

## Receivers and method sets

**Never change receiver kind during a readability pass.** Both changes can compile.

- A pointer receiver can mutate the original. The value type can lose interface implementations that require this method.
- A value receiver operates on a copy. Changes to the receiver's own fields can disappear when the method returns.

## Struct layout and tags

- Struct tags (`json`, `db`, `yaml`, `validate`) are behavior. Reformatting is
  fine; renaming a key, adding `omitempty`, or dropping `,string` is not.
- Field order affects `encoding/json` output order, `encoding/binary`, `unsafe`
  offsets, and unkeyed struct literals.
- Embedding vs a named field changes the method set and JSON flattening.
- Adding or removing a field changes `==` comparability and `reflect.DeepEqual`.

## Evaluation order

```go
if ok && expensive() { } // expensive() may not run
if a() && b() { }        // reordering changes which side effects fire
```

Extracting subexpressions into variables above the `if` forces evaluation of
both — which matters when one panics on nil or has side effects. This is the
most common accidental breakage in "flatten the condition" refactors.

## Maps and randomness

Go does not guarantee map iteration order. If code depends on that order, record a finding.
Do not add a sort during the refactor. Downstream systems may depend on the current output.

## Modernization traps

Adopting a newer API is a rewrite wearing a cleanup's costume. The ones that
bite most often:

| Swap | Verdict |
|---|---|
| `fmt.Sprintf("%s:%d", host, port)` → `net.JoinHostPort` | Differs for IPv6 — a bug fix, not a swap |
| `os.Open` → `os.Root` | Starts rejecting paths that escape the directory |
| `runtime.SetFinalizer` → `runtime.AddCleanup` | Changes when cleanup runs and how cycles behave |

[`MODERNIZATION.md`](MODERNIZATION.md) (next to this file) has the full catalog, including toolchain
releases that break green tests with no diff from you.

---

## Pre-commit checklist

Before calling a step behavior-preserving, confirm none of these moved:

- Exported signatures, receiver kinds, numeric types, struct tags and field order.
- Error text, `%w` chains, nil versus empty returns and JSON field presence.
- Defer order and arguments, channel buffers, lock scopes, goroutine counts and timeout durations.
- Evaluation order and short-circuit behavior. Check for operands moved above `&&` or `||`.
- Order and count of side effects.
- Package initialization order. Check whether an `init()` or a `var` with a side
  effect moved to another file.
