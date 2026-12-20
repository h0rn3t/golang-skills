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

You can handle a known error locally and return other errors wrapped.
For example, use a default for `errors.Is(err, ErrUserNotFound)`.

If you discard an error, explain why on the same line
(`n, _ := b.Write(p) // never returns a non-nil error`). Flag a bare `_`.

When cleanup can invalidate the result, check its error even after a
successful operation. Preserve the primary failure if cleanup also fails.
For best-effort cleanup, explain why its failure cannot change the result.
Never silence an unchecked read or close solely to satisfy a linter.

To report all independent failures, use `errors.Join`. This applies to
field validation and resource cleanup. Both `errors.Is` and `errors.AsType`
can inspect the joined errors.

```go
return errors.Join(closeErr, flushErr)
```

For related tasks, cancel siblings on failure and return the first worker error.

- If `go.mod` requires `golang.org/x/sync`, use
  [`errgroup.WithContext`](https://pkg.go.dev/golang.org/x/sync/errgroup).
  Return the result of `Wait`.
- Otherwise use `wg.Go` with `context.WithCancelCause`. Call `cancel(err)` on
  each failure. Store the first worker error with `sync.Once` or a mutex.
  Return it after `wg.Wait()`. If the parent cancels first,
  `context.Cause(ctx)` reports the parent's cause.

If the contract requires every failure, use `errors.Join`.

---

## Error Types

| Caller contract | Use |
|-----------------|-----|
| Preserve an existing cause while adding context | `fmt.Errorf("...: %w", err)` |
| Match a stable condition without additional data | Reuse a suitable sentinel; define one for a new condition |
| Inspect additional structured fields or type-specific behavior | Custom `error` type |
| Message only, no stable matching contract | `errors.New` for static text; `fmt.Errorf` for dynamic text |

Return `(T, error)` or `(T, bool)`. Do not signal failure with an in-band
value such as `-1`, `""` or `nil`.

Keep the existing cause if callers only need a new message. Wrapping with
`%w` preserves sentinels and types for `errors.Is` and `errors.AsType`.
Add a custom type only for new data or behavior callers need.

Declare the result as `error`. A nil `*PathError` result becomes non-nil in
an interface ([go-defensive](../go-defensive/SKILL.md#common-pitfalls)).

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

- For display or deliberate omission of the chain, use `%v`. It preserves
  text, loses identity and redacts nothing.
- If callers can depend on the cause, put `%w` at the end. For two causes
  of one failure, use two `%w` verbs in one `fmt.Errorf`.
- Add only missing context. An `os` error already contains its path. Use
  `launch codes unavailable: %w` to avoid repeating `read settings.txt`.
- Name the operation (`load config: %w`). Never start context with "failed to". Each layer would repeat it.
- If you have no context to add, return `err` directly.

For example, `fmt.Errorf("resolve %q: %w", sku, err)` gives the operator a
useful message and lets the caller match the cause with `errors.Is`.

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
