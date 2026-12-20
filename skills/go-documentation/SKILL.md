---
name: go-documentation
description: Use when writing or reviewing Go service runbooks or Go doc comments, or creating exported types, functions, or packages even without a documentation request. Internal code comments belong to go-style-core.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Documentation

## Resource Routing

- `references/RUNBOOK.md` - Read for production service runbooks and recovery instructions.
- `scripts/check-docs.sh` - Run when checking exported functions, types, methods, constants, and packages for missing doc comments.
- `scripts/check-docs-ast.go` - Implementation helper built and run by `check-docs.sh`; not run or read directly.
- `assets/doc-template.go` - Use when starting a documented package or exported API.
- `references/CONVENTIONS.md` - Read for contract rewrites or to document parameters, context behavior, concurrency safety, cleanup, errors, named results or deprecations.
- `references/EXAMPLES.md` - Read when adding runnable examples or package examples.
- `references/FORMATTING.md` - Read when formatting Godoc lists, paragraphs, links, and code blocks.

---

## Doc Comments

> **Normative** — Write a doc comment for every top-level exported name
> outside `package main`, `internal/` and `cmd/`. The gate uses revive `exported`
> for this public API.

### Basic Rules

1. Start with the object's name. You may put "a", "an" or "the" before it.
2. Write complete sentences. Capitalize the first word and add punctuation.

```go
// A Request represents a request to run a command.
type Request struct { ...

// Encode writes the JSON encoding of req to w.
func Encode(w io.Writer, req *Request) { ...
```

For unexported names and exports under `internal/` or `cmd/`, add a comment
when the signature leaves the behavior unclear.

**Validation**

Run `bash <installed-skill-dir>/scripts/check-docs.sh --limit 30 <path>`
once from the project at the end of the task. Pass one affected file or
directory. Without a path, the script scans the module.
Run it alongside the [go-linting](../go-linting/SKILL.md) gate. The gate omits this script.

- Check reported exports outside `package main`. A comment with only
  directives or only a `Deprecated:` paragraph counts as missing.
- Read the `(advisory)` marks (`"advisory":true` in `--json`). The script
  includes `internal/` and `cmd/`. Advisory findings also cause exit 1.
- The script skips generated files and methods of unexported types.
  It also skips `Error`, `Read`, `ServeHTTP`, `String`, `Write` and `Unwrap`.
  It skips `Len`, `Less` and `Swap` on types with all three methods.

---

## Struct Documentation

Group fields with section comments. Mark optional fields with defaults:

```go
type Options struct {
    // General setup:
    Name  string
    Group *FooGroup

    // Customization:
    LargeGroupThreshold int // optional; default: 10
}
```

---

## Package Comments

> **Normative**: Every package must have exactly one package comment.

```go
// Package math provides basic constants and mathematical functions.
package math
```

- For `main` packages, use the binary name: `// The seed_generator command ...`
- For long package comments, use a `doc.go` file

---

## Preserve the API Contract

Describe observable behavior a caller needs to know beyond the signature.
During review, leave accurate and useful comments unchanged.

1. Before shortening a comment, list its promises, conditions and exceptions.
2. Check each one against the rewrite. Include ownership, cleanup, cancellation,
   ordering, concurrency, nil results, error identity and deprecation guidance.
3. If a length limit would remove a condition, keep the condition.
   Explain the conflict outside the comment.
4. Check new claims against the specification, code and tests.
   An implementation detail alone cannot establish a public guarantee.
   Before changing a promise, flag conflicts and identify missing evidence.

See the [rewrite example](references/CONVENTIONS.md#rewriting-a-contract).

## What to Document

> **Advisory**: Document non-obvious behavior, not obvious behavior.

| Topic | Document when... | Skip when... |
|-------|-----------------|--------------|
| Parameters | Non-obvious behavior, edge cases | Restates the type signature |
| Contexts | Behavior differs from standard cancellation | Standard `ctx.Err()` return |
| Concurrency | Ambiguous thread safety (e.g., read that mutates) | Read-only is safe, mutation is unsafe |
| Cleanup | Always document resource release | — |
| Errors | Sentinel values, error types (use `*PathError`) | — |
| Named results | Multiple params of same type, action-oriented names | Type alone is clear enough |

---

## Runnable Examples

> **Advisory**: Provide runnable `Example` functions in test files (`*_test.go`); [EXAMPLES.md](references/EXAMPLES.md) shows the form.

Use `go doc -ex <symbol>` to list the examples attached to a symbol in Godoc.
Use `go doc <pkg>@<version>` to read documentation for a version you have
not imported.

---

## Related Skills

- [go-naming](../go-naming/SKILL.md): the identifiers the comments describe.
- [go-testing](../go-testing/SKILL.md): the tests beside the examples; `Example` functions are [EXAMPLES.md](references/EXAMPLES.md)'s.
- [go-linting](../go-linting/SKILL.md): linters that enforce doc comment presence.
- [go-style-core](../go-style-core/SKILL.md): verbosity against clarity and concision.
