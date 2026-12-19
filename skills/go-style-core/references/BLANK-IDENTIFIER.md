# Blank Identifier Patterns

> Sources: source/effective-go/effective_go.html (The blank identifier); source/uber-go-style/style.md (Verify Interface Compliance)
> Authority: advisory for usage patterns; language semantics follow the Go specification
> Last verified: 2026-09-10

## Multiple Assignment

Use `_` to discard unwanted values from multi-value expressions.

### Never Discard Errors Carelessly

If you truly don't need the error, document why:

```go
_ = logger.Sync() // best-effort flush; error is non-actionable
```

## Import for Side Effect

Use a blank import when you need only a package's `init()` side effects.
Examples include driver, codec and debug handler registration.

Use side-effect imports in `main` packages and tests. A library file that
embeds data into a `string` or `[]byte` can also use `import _ "embed"`.
See [go-packages](../../go-packages/references/IMPORTS.md#blank-imports-import-_).

## Interface Satisfaction Checks

Follow [go-interfaces](../../go-interfaces/SKILL.md) for compile-time
interface assertions with `_`.
