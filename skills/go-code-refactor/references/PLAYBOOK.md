# Refactoring Playbook

> Sources: source/google-go-styleguide/guide.md, decisions.md; source/effective-go/effective_go.html
> Authority: advisory, except the readability hierarchy (normative in the Google guide)
> Last verified: 2026-08-29

Apply these transformations to existing code. Start with the changes
most likely to improve readability. Follow each linked skill for its rules.

## Contents

- [The readability hierarchy](#the-readability-hierarchy)
- [0. Delete first](#0-delete-first)
- [1. Flatten with early returns](#1-flatten-with-early-returns)
- [2. Extract meaningful operations](#2-extract-meaningful-operations)
- [3. Rename for the reader](#3-rename-for-the-reader)
- [4. Name the magic values](#4-name-the-magic-values)
- [5. Error handling in an existing codebase](#5-error-handling-in-an-existing-codebase)
- [6. Reduce what is in scope](#6-reduce-what-is-in-scope)
- [7. Comments that earn their place](#7-comments-that-earn-their-place)
- [8. Anti-patterns of "cleanup"](#8-anti-patterns-of-cleanup)
- [9. Test readability](#9-test-readability)
- [10. Mark what you deliberately left alone](#10-mark-what-you-deliberately-left-alone)

## The readability hierarchy

The Google style guide's order — clarity, simplicity, concision,
maintainability, consistency — is the tie-breaker for every judgment call below.
[go-style-core](../../go-style-core/SKILL.md) owns it.

### Signal-boost the unusual variant

If code resembles a common idiom but has a critical difference, draw
attention to it. A short comment can prevent a reader from overlooking a
reversed condition, as in `if err := doSomething(); err == nil { // if NO error`.

## 0. Delete first

Before restructuring, identify code that can be removed without changing behavior.

```go
// Dead branch — range over nil runs zero times, and nothing follows the loop
func notifyAll(items []Item) {
    if items == nil { // live once a statement such as flush() follows the loop
        return
    }
    for _, it := range items {
        notify(it)
    }
}

// Redundant else after return
if err != nil {
    return err
} else { // adds a level for nothing
    return save(x)
}

// A wrapper with one caller and no added meaning
func doWork(x int) int { return compute(x) }
```

Check these candidates before deletion.

- Unused parameters of an unexported function that no one passes as a func value.
- Unexported fields that no encoder, `binary.Write`, `%v` or `==` reads.
  Keep `_` padding and `noCopy`.
- Code after a panic or a `switch` whose cases all return, including `default`.
  Check vet's `unreachable` findings.
- Commented-out code.
- `err != nil` branches after calls documented never to fail, such as
  `(*bytes.Buffer).Write`, `(*strings.Builder).WriteString` and `hash.Hash.Write`.
- `len(s) > 0` around a `range` with nothing after it, `if b == true` and
  string conversions of strings.

Prove unreachability before removing unused code. Use `deadcode -test ./...`
(`golang.org/x/tools/cmd/deadcode`, where installed), a linter with `unused`
(unexported names only) or a repository search. Include tests, generated code
and reflection-based dispatch. `go vet` cannot identify unused functions.
Check exported symbols for external callers. Keep exported fields that appear
unused in Go because they can still affect the wire format.

If proof is missing, report the candidate and keep the code. List deletions
first in the report. For duplication that differs only in values, follow
[POLICY-TABLES.md](POLICY-TABLES.md).

## 1. Flatten with early returns

The highest-yield change in most Go code. Keep the happy path at the leftmost
indent and let failures exit;
[go-style-core](../../go-style-core/SKILL.md#reduce-nesting) owns the rule, and
[BEHAVIOR-TRAPS.md](BEHAVIOR-TRAPS.md#evaluation-order) the short-circuit trap.

## 2. Extract meaningful operations

Apply the [helper rule](../SKILL.md#delete-before-you-restructure): function
length alone does not justify extraction; mixed abstraction levels can.
Assembling SQL — clauses, placeholders, argument order — is string work beside
the overdue rule, so it is the one step named here, even with one call site.
The cutoff, the scan, and the error wrapping stay inline. Request decoding is
not such a step: [go-http](../../go-http/SKILL.md) keeps it in the handler.

```go
func (s *Service) Overdue(ctx context.Context, now time.Time, region string) ([]Invoice, error) {
    cutoff := now.AddDate(0, 0, -s.graceDays) // past due once the grace period ends
    query, args := overdueQuery(cutoff, region)
    rows, err := s.db.QueryContext(ctx, query, args...)
    if err != nil {
        return nil, fmt.Errorf("overdue invoices: %w", err)
    }
    defer rows.Close()
    var out []Invoice
    for rows.Next() {
        var inv Invoice
        if err := rows.Scan(&inv.ID, &inv.DueAt); err != nil {
            return nil, fmt.Errorf("scan invoice: %w", err)
        }
        out = append(out, inv)
    }
    if err := rows.Err(); err != nil {
        return nil, fmt.Errorf("overdue invoices: %w", err)
    }
    return out, nil
}

// overdueQuery builds the statement; an empty region selects every region.
func overdueQuery(cutoff time.Time, region string) (string, []any) {
    query := "SELECT id, due_at FROM invoices WHERE paid_at IS NULL AND due_at < $1"
    args := []any{cutoff}
    if region != "" {
        query += " AND region = $2"
        args = append(args, region)
    }
    return query + " ORDER BY due_at", args
}
```

Extraction notes:

- Keep helpers unexported and near their caller; a new file per concern only
  when the file itself is unwieldy.
- A helper needing six parameters means the split is along the wrong seam —
  look for a struct that already groups them.
- **Preserve the original order of side effects exactly.** Extraction is safe;
  reordering is not.
- Multi-step business rules (intervals, history, reconciliation, mode or role
  branches) take the chain shape in
  [go-code Business Rules](../../go-code/SKILL.md#business-rules): steps as
  named values, effects lifted to the entry point, untyped data parsed once.
- Extracted functions inherit the caller's context — pass `ctx`, never create
  a new one ([go-context](../../go-context/SKILL.md)).

## 3. Rename for the reader

[go-naming](../../go-naming/SKILL.md) owns the rules; what matters here is
scope. Renaming an unexported identifier is free when no reflection, template,
`go:linkname`, or string-based use names it. Renaming an **exported**
identifier or a **struct tag key** is an API or wire-format change — findings
list, not the diff.

## 4. Name the magic values

Prefer standard-library constants where they exist. For enum-like sets use a
defined type plus `iota` — **only if the numeric values stay identical**, since
they may be persisted or sent over the wire.

## 5. Error handling in an existing codebase

[go-error-handling](../../go-error-handling/SKILL.md) owns the strategy. The
refactor-specific constraint: **error message text is API** — callers grep
logs, tests assert on it, alerts match it.

| Change | Verdict |
|---|---|
| Scope `err` into the `if`; drop `else` after an error return | Free |
| `if err == X \|\| err == Y` → `errors.Is` | Findings list — `Is` also matches a wrapped `X` and an error whose `Is` method claims `X`; equivalent only when every producer returns `X` unwrapped and no error in the chain has an `Is` method |
| `errors.As` → `errors.AsType[T]` | Free when the target is declared for the call and read only after a match; findings list when it holds a prior value read after a failed match — `As` leaves it, `AsType` returns the zero value |
| Rewording an existing message | Findings list |
| `%v` ↔ `%w` | Findings list — changes what `errors.Is`/`AsType` see |
| `strings.Contains(err.Error(), ...)` → `errors.Is` | Findings list — matches a different error set |
| Log-and-return → handle once | Findings list — changes log output |
| Exported func returning a concrete error type | Findings list — API change |
| Bare `_ = f()` with no justifying comment | Findings list |

Messages **you** author follow the owner skill: lowercase, no trailing
punctuation, one clause of new context, `: %w` at the end.

## 6. Reduce what is in scope

Declare at first use; scope to the smallest block; eliminate accidental
shadowing. See [go-style-core](../../go-style-core/SKILL.md).

## 7. Comments that earn their place

Delete comments that restate the code; keep and add comments that explain
**why**. Adding a doc comment to an undocumented exported symbol is pure gain —
nothing changes at runtime; `loc-diff` counts its lines as growth, and the
comment is the reason the report gives. See [go-documentation](../../go-documentation/SKILL.md).
Leave `TODO`/`FIXME` in place; they are someone's open thread. Delete only
those describing work that demonstrably shipped.

## 8. Anti-patterns of "cleanup"

Things that feel like improvement and are not.

- **Interfaces with one implementation**, added "for testability". They move
  the definition away from the usage and force readers to chase.
- **Merging similar-looking code that means different things.** Two rhyming
  10-line blocks are cheaper than one 15-line function with a mode flag.
- **Splitting so far that following one request means opening eight
  functions.** The goal is one job per function, not one statement.
- **Clever over boring** — a bit-twiddling one-liner replacing an obvious loop
  is shorter and worse.
- **Reformatting the whole file**, so the meaningful diff drowns in whitespace.
  Run `gofmt`; stop there.
- **Blanket capacity hints** as drive-by optimization. A size hint earns its
  place when the size is known and the allocation was shown to matter.

## 9. Test readability

Test code has no production observers, so the bar is lower — but the constraint
holds: improving how a test **reports** is fair game; changing what it
**asserts** is not. Never edit a test to agree with refactored code.

Optional improvements to how a test reports: `t.Helper()` in test helpers,
the function name and inputs in failure messages, and the `(-want +got)`
label on `cmp.Diff` output.

Replace field-by-field checks with one `cmp.Diff` only if `go.mod` already
requires go-cmp, the checks cover every field and the type has no unexported
fields. Otherwise keep the checks. Unexported fields can make `cmp.Diff`
panic. See [go-testing](../../go-testing/SKILL.md).

Propose table tests for repetitive cases as a separate change.
Keep that conversion out of a production refactor.

## 10. Mark what you deliberately left alone

When you keep something ugly because changing it would change behavior, say so
in the code, not only in the report. New code that takes a shortcut with a
known limit — a global lock, an O(n²) scan, a naive heuristic — carries the
same marker. `Kept:` / `Ceiling:` / `Fix:` are fixed prefixes, so the markers
stay greppable:

```go
// Kept: defer stays inside the loop; hoisting the body closes each file as its iteration ends.
// Ceiling: descriptors accumulate for the worker's lifetime.
// Fix: close explicitly per iteration, in its own commit.
```

A marker naming no ceiling and no upgrade path rots into "later means never".
`bash "<installed-skill-dir>/scripts/check-debt.sh" ./...` lists every marker and
exits 1 on those.
