# Over-Engineering Audit

> Sources: github.com/DietrichGebert/ponytail; Go CodeReviewComments; `$GOROOT/api/go1.2*.txt`
> Authority: project policy for the audit lane; version claims checked against the api files
> Last verified: 2026-10-01 against go1.27.1

For rungs 3 and 4 of the [restraint ladder](LADDER.md), use **Reach For
What Go Ships** to find a standard library or toolchain replacement.

If the user requests a ranked cut list, start the complexity audit at Tags.
Refer correctness bugs, races and security issues to
[go-code-review](../../go-code-review/SKILL.md). Leave fixes out of the audit.

## Contents

- [Reach For What Go Ships](#reach-for-what-go-ships)
- [Tags](#tags)
- [Output](#output)
- [Go hunt list](#go-hunt-list)
- [Prove it before you cut](#prove-it-before-you-cut)

## Reach For What Go Ships

Before writing a loop, helper, wrapper or type, check [ladder](LADDER.md)
rungs 3 and 4. Find the matching row and use the right-hand column.
For existing code, check `MODERNIZATION.md` for behavior changes first.

**Language**

| Instead of writing | Reach for |
|---|---|
| Copies of one function that differ only in a type | One generic function, or a generic method — [go-generics](../../go-generics/SKILL.md) owns the threshold; two rhyming copies can be cheaper than a type parameter |
| A struct with one method plus a constructor, to satisfy a one-method interface | A function type carrying the method, `http.HandlerFunc` style → [go-interfaces](../../go-interfaces/references/EMBEDDING.md) |
| Forwarding methods that all call the same field | Embed the type — [go-interfaces](../../go-interfaces/SKILL.md) owns the exported-struct caveat |
| A hand-written `String()` switch for an enum | `//go:generate go tool stringer -type=T` where `go.mod` already tracks it (`tool golang.org/x/tools/cmd/stringer`) or the task asks for it; otherwise a hand-written switch → [go-style-core](../../go-style-core/SKILL.md) |
| A hand-written marshaler or field mapper | Struct tags → [go-defensive](../../go-defensive/SKILL.md) |
| An asset loader, a file read at start-up, a static-file handler | `//go:embed` with `embed.FS`; `http.FileServerFS` → [go-packages](../../go-packages/SKILL.md) |
| A runtime `GOOS`/`GOARCH` switch | A build tag |
| `(T, error)` boxed in a struct with a `get`/`unwrap` method | Return the two values; box only where one value is required, such as a map value |

**Collections and strings**

| Instead of writing | Reach for |
|---|---|
| `for i := 0; i < n; i++` | `for i := range n`, only if the body changes neither `i` nor `n` |
| A search, sort or copy loop | `slices` and `maps` helpers. `slices.Max` and `slices.Min` panic on an empty slice. `slices.Compact` drops only adjacent duplicates |
| `sort.Slice` | `slices.SortFunc`; the comparator returns `int`, not `bool`. `sort.SliceStable` becomes `slices.SortStableFunc` |
| Collecting and sorting map keys | `slices.Sorted(maps.Keys(m))`; nil for an empty map |
| A callback or channel only to walk values | `iter.Seq` → [go-style-core](../../go-style-core/references/CONTROL-FLOW.md) |
| An `if` chain for the first nonzero value | `cmp.Or`; it evaluates every argument and treats zero as absent |
| A loop concatenating slices | `slices.Concat` → [go-data-structures](../../go-data-structures/SKILL.md) |
| `map[T]bool` used only for membership | `map[T]struct{}` |
| Per-type nullable wrappers | `sql.Null[T]` → [go-database](../../go-database/SKILL.md) |

**Errors, concurrency, context**

| Instead of writing | Reach for |
|---|---|
| `var target *T` and `errors.As` | `errors.AsType[T]`, such as `errors.AsType[*PathError](err)`; it replaces `As`, never `Is` |
| A multi-error accumulator | `errors.Join`; for a fixed set in one message, `fmt.Errorf` with several `%w` |
| `wg.Add(1)` and `go func() { defer wg.Done() }()` | `wg.Go(f)`; it returns no error and does not recover a panic |
| A goroutine that waits for `ctx.Done()` to run one call | `context.AfterFunc`; `stop` does not wait for a running callback → [go-concurrency](../../go-concurrency/SKILL.md#core-rules) |
| A wrapping error type that only carries context | `fmt.Errorf("...: %w", err)` and `errors.Is` → [go-error-handling](../../go-error-handling/SKILL.md) |
| A `WaitGroup`, an error channel, and first-error logic; a semaphore channel | `errgroup.Group` and `SetLimit` (`golang.org/x/sync`: a new module on the dependency ladder unless `go.mod` already has it) → [go-concurrency](../../go-concurrency/SKILL.md) |
| A detached copy of a context | `context.WithoutCancel` → [go-context](../../go-context/SKILL.md) |

**I/O, HTTP, tests, logging**

| Instead of writing | Reach for |
|---|---|
| Open, read, close by hand; a recursive directory walker | `os.ReadFile`, `os.WriteFile`, `io.ReadAll`; `filepath.WalkDir` |
| Path-traversal guards around `filepath.Join` | `os.Root` → [go-defensive](../../go-defensive/SKILL.md) |
| Hand-rolled body limits and CSRF origin checks | `http.MaxBytesReader`; `http.NewCrossOriginProtection` → [go-security](../../go-security/SKILL.md) |
| Hand-parsed `os.Args` | `flag`, before any CLI module → [go-packages](../../go-packages/SKILL.md) |
| A random-string generator | `crypto/rand.Text()` |
| A module only to create and parse UUIDs | The standard `uuid` package; keep an existing module until a migration is asked for |
| A pointer field only to omit a zero struct or `time.Time` | `omitzero`; on an existing field it changes the wire |
| `context.WithCancel(context.Background())` in a test | `t.Context()`; it ends before `t.Cleanup` functions run |
| A fan-out or no-op log handler | `slog.NewMultiHandler`, `slog.DiscardHandler` → [go-logging](../../go-logging/SKILL.md) |
| N near-identical test functions; hand-rolled teardown and env restore | One table with `t.Run`; `t.Cleanup`, `t.Setenv` → [go-testing](../../go-testing/SKILL.md) |

`go fix` applies the rows it has modernizers for (`-diff` previews them); the
rest are yours.

## Tags

One tag per finding. Identify the complexity removed by the proposed change.

| Tag | Means | Replacement |
|---|---|---|
| `delete:` | Dead code, unreachable branch, unused export, speculative feature | Nothing |
| `reuse:` | Helper, type, or pattern the repository already has, written again | Name the existing symbol and its file |
| `stdlib:` | Hand-rolled thing the standard library, the language, or the toolchain ships (`slices`, `go:embed`, struct tags, `synctest`) | Name the function or feature |
| `dep:` | Module doing what the stdlib or the toolchain already does | Name the stdlib replacement |
| `yagni:` | Unused flexibility, such as an option no caller sets | Remove it after checking caller needs |
| `merge:` | Copies of one rule that must change together | Name the shared decision and keep caller-specific effects separate |
| `split:` | Independent responsibilities obscure a decision or prevent focused tests | Name the boundary and the job to extract |
| `shrink:` | Same behavior, fewer lines | Show the shorter form |

Check the [declaration budget](../../go-code/SKILL.md#declaration-budget).
One implementation alone does not prove an interface is redundant. Similar
syntax alone cannot justify a merge. Length alone cannot justify a split.

## Output

In [Analysis](../SKILL.md#choose-the-mode), rank by the maintenance burden
removed. Give evidence and a concrete replacement for each finding.
Leave line counts and dependency savings out of the report. Only Apply
can report measured changes from a baseline and a verified diff.

```
<file>:L<line>: <tag> <evidence>. <proposed change>.
```

If no finding holds, reply `Lean already.` for the inspected scope.

```
internal/billing/quote.go:L24: merge: Quote and Invoice duplicate the same rounding policy. Share the rounding calculation.
internal/report/send.go:L38: split: Testing CSV formatting requires a live mailer. Extract formatting and keep delivery in Send.
internal/util/strings.go:L8: stdlib: contains compares strings for exact equality. Use slices.Contains.
```

## Go hunt list

Treat these as leads. Check caller contracts before recommending a change.

**Layers that only forward**

- If a constructor returns a provider-defined interface with one implementation, check whether consumers need the interface.
  Check whether returning a concrete type would break compatibility.
  See [go-interfaces](../../go-interfaces/SKILL.md).
- If every wrapper method forwards the same arguments to one field,
  consider calling the inner type directly.
- Check each `Manager`, `Service` or `Handler` layer with one caller and no state.
- Check constructors with a single functional option or with unused options
  against [go-functions](../../go-functions/SKILL.md).
- For a generic function instantiated at only one type, check
  [go-generics](../../go-generics/SKILL.md).
- In `util`, `common`, `helpers` or `base` packages, check whether each
  function can move beside its only caller. Propose removing the empty package per
  [go-naming](../../go-naming/references/IDENTIFIERS.md#avoid-uninformative-names).

**Hand-rolled standard library**

Check each row of [Reach For What Go Ships](#reach-for-what-go-ships).
Report the left column as the finding. Propose the right column as the replacement.

**Flexibility nobody asked for**

- Config field, flag, or environment variable with one value across the repo
  and no test that varies it.
- `any` parameter that only ever receives one concrete type.
- Callback or hook slice with zero registrations outside tests.
- Channel or mutex where a return value would do; a goroutine whose caller
  immediately waits for it → [go-concurrency](../../go-concurrency/SKILL.md).
- Exported symbol in an `internal/` package with one in-tree caller — export
  is free flexibility that costs a rename later.
- `init()` doing work a caller could do explicitly.

**Volume without content**

- Files that export one small function and import nothing special.
- Check whether a composite literal can replace a constructor that only assigns fields.
- Review comments that repeat the code and doc comments on unexported one-line functions.
  See [go-documentation](../../go-documentation/SKILL.md).
- Simplify one-row table tests. If a table is shorter, combine separate subtests for each input.
  Keep every check. See [go-testing](../../go-testing/SKILL.md).

## Prove it before you cut

A deletion is a behavior change if the code was reachable. Exported symbols
need one more step: grep the module for callers, and confirm nothing outside
the module imports the package. If it is a published API, the finding is a
deprecation proposal, not a cut.
