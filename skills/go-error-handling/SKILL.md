---
name: go-error-handling
description: Use when returning, wrapping, or handling Go errors; choosing sentinels or custom errors; using errors.Is/As or %w; or deciding whether to log or return. Panic/recover belongs to go-defensive.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Error Handling

## Resource Routing

- `scripts/check-errors.sh` - Run when checking string-based error matching and log-and-return patterns; `--bare-return` adds the opt-in bare `return err` review.
- `scripts/check-errors-ast.go` - Implementation helper built and run by `check-errors.sh`; not run or read directly.

---

## Error Flow

Handle errors first and return, so the success path stays unindented;
[go-style-core](../go-style-core/SKILL.md#reduce-nesting) owns nesting,
`if`-init scope, and `else`.

**Handle errors once** — either log or return, never both:

```
Error encountered?
├─ Caller can act on it? → Return (with context via %w)
├─ Top of call chain (main, a request handler)? → Log the detail and handle it
│   A handler writes a status, never the error text; that is the one place
│   the same error is both logged and answered.
└─ Neither? → Log at appropriate level, continue
```

Handling one matched case — `errors.Is(err, ErrUserNotFound)` falls back to a
default — and returning the rest wrapped is handling once too.

An error discarded on purpose says why on the same line
(`n, _ := b.Write(p) // never returns a non-nil error`); a bare `_` is a
finding. Independent failures that must all be reported — validating several
fields, closing several resources — aggregate with `errors.Join`, which
`errors.Is` and `errors.AsType` see through:

```go
return errors.Join(closeErr, flushErr)
```

Related concurrent work returns through
[`errgroup.WithContext`](https://pkg.go.dev/golang.org/x/sync/errgroup) when
`go.mod` already requires `golang.org/x/sync`: the first failure cancels the
rest and is what `Wait` returns. Without it, `wg.Go` with
`context.WithCancelCause` cancels the rest when each failure calls
`cancel(err)`, but `context.Cause(ctx)` is the parent's cause when the parent
was canceled first: the first worker error is kept in its own variable
(`sync.Once` or a mutex) and returned after `wg.Wait()`. `errors.Join` is the
other contract, every failure reported.

---

## Error Types

| Caller contract | Use |
|-----------------|-----|
| Preserve an existing cause while adding context | `fmt.Errorf("...: %w", err)` |
| Match a stable condition without additional data | Reuse a suitable sentinel; define one for a new condition |
| Inspect additional structured fields or type-specific behavior | Custom `error` type |
| Message only, no stable matching contract | `errors.New` for static text; `fmt.Errorf` for dynamic text |

A failure is never an in-band value (`-1`, `""`, `nil`): return `(T, error)`
or `(T, bool)`. Dynamic wording alone does not justify a new type. `%w` already preserves
existing sentinels and typed causes for `errors.Is` and `errors.AsType`.
Add a custom type when callers need new programmatic data or behavior beyond
the existing cause and a contextual message. Whatever the type, the result is
declared as `error`: a concrete `*PathError` result turns a nil pointer into a
non-nil interface
([go-defensive](../go-defensive/SKILL.md#common-pitfalls) owns the mechanism).

### Matching a typed error

Use `errors.AsType[T]` — it returns the value instead of writing through a
pointer. `go fix -errorsastype ./...` rewrites the `errors.As` form.

### Matching multiple typed errors

Keep the original `err` visible to every check; name each extracted cause:

```go
if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
    return pathErr.Path
}
if linkErr, ok := errors.AsType[*os.LinkError](err); ok {
    return linkErr.New
}
```

Keep the original error in scope. A shadowing `err` in an if initializer
also shadows it in later else-if clauses. A typed nil can obscure the
original cause and may panic if an invoked method dereferences it.

---

## Error Wrapping

- **Use `%v`**: For display or annotation that deliberately omits the error chain;
  it keeps the text, not the identity, and redacts nothing
- **Use `%w`**: When the underlying cause is part of the caller-facing contract

**Key rules**: Place `%w` at the end (two causes of one failure take two `%w`
verbs in one `fmt.Errorf`). Add context callers don't have: an `os` error
already names its path, so `launch codes unavailable: %w` rather than
`read settings.txt: %w`. Context names the operation — `load config: %w`,
not `failed to load config: %w`: each layer that says "failed to" repeats it.
If annotation adds nothing, return `err` directly. One error often serves two
audiences — the operator reading a log line and the caller matching with
`errors.Is` — and `fmt.Errorf("resolve %q: %w", sku, err)` serves both where
`%v` serves only the first.

> **Validation**: From the project, run
> `bash <installed-skill-dir>/scripts/check-errors.sh ./...` to detect common
> anti-patterns. The [go-linting](../go-linting/SKILL.md) gate covers the
> rest and runs once, at the end of the task, not again here.

---

## Error Text

Follow ST1005 for composed error messages. Start with lower case except for
proper nouns or identifiers and omit terminal punctuation. Format complete
sentences at the presentation boundary.

## Related Skills

- [go-naming](../go-naming/SKILL.md#error-names): `ErrX` sentinels and `XError` types.
- [go-testing](../go-testing/SKILL.md): `errors.Is`/`errors.AsType` under test, error-checking helpers.
- [go-defensive](../go-defensive/SKILL.md): panic versus error, recover guards.
- [go-logging](../go-logging/SKILL.md): log levels and what a log line carries.
