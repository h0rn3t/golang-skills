# The Safety Net, Sized to the Blast Radius

> Sources: Feathers, *Working Effectively with Legacy Code*; `go help testflag`; `go tool cover` docs; golang.org/x/tools/cmd/deadcode
> Authority: project policy for the tiers; advisory for the seam mechanics
> Last verified: 2026-09-06

Measure coverage across the blast radius: the lines you plan to change and
the callers they affect. Choose a tier before the first edit. The tier sets
only how much test coverage must exist before that edit. Overall project coverage cannot establish which paths run.
Follow [go-linting](../../go-linting/SKILL.md) for final verification.

---

## Contents

- [The three tiers](#the-three-tiers)
- [Measuring the blast radius](#measuring-the-blast-radius)
- [Two things the coverage number will not tell you](#two-things-the-coverage-number-will-not-tell-you)
- [Seams](#seams)

## The three tiers

| Tier | Coverage of the touched lines | Strategy | Transforms allowed |
|---|---|---|---|
| **High** | ≳80% | Refactor, verify after each step | Anything in [CATALOG.md](CATALOG.md) and [MECHANICAL.md](MECHANICAL.md) |
| **Medium** | ~40–80% | Harden the touched paths first, confirm green, then refactor | Same as high, once targeted tests provably reach the touched lines |
| **Low / zero** | <40%, or the touched lines are uncovered | Characterize first, then refactor | `go fix` inline; unexported rename with no dynamic-name contract; sprout or wrap for new behavior; no extract (except a [seam](#seams)) and no cross-package move until a net exists |

Without a shell, default to Low unless a package test visibly reaches the
affected lines. Report that you inspected tests without measuring coverage.

- **High** — Keep each step small enough to identify the cause of a failure.
  Verify behavior after each change. High coverage can still miss regressions.
- **Medium** — Add tests for the affected paths. Run them on unchanged code.
  After they pass, rerun with `-coverprofile`. Confirm that the new tests
  execute the lines you plan to change. Importing a package is insufficient.
- **Low / zero** — Before writing tests, run `deadcode -test ./...`.
  Treat each result as a candidate for investigation, never proof of safe
  deletion. Exported APIs can have external consumers. Even for unexported
  symbols check build tags, generated code, `go:linkname` and dynamic uses.
  Write characterization tests that record current behavior, including defects.

> **Normative**: Run each characterization test on unchanged code first.
> Require a pass before editing. A test written afterward can preserve a
> newly introduced bug.

## Measuring the blast radius

References first, coverage second: find every caller of the code you will
touch, then measure only those packages.
[go-testing](../../go-testing/SKILL.md) owns how to write the tests themselves;
`scripts/verify-refactor.sh` captures the before/after comparison.

## Two things the coverage number will not tell you

- **Go measures statement coverage.** A test can execute the `if` body and skip the `else` body.
  A test can also reach just one `switch` case. Use the percentage as a lower bound on what ran.
  Inspect each branch in the code you plan to change.
- **`go test -cover ./...` reports packages with no tests as 0%.**
  The `-coverpkg=./...` flag expands the set of packages instrumented in each test binary.
  Tests in callers can then contribute to coverage for dependencies.
  Neither reachability nor the overall percentage tells you which branches ran.

## Seams

A seam is a place where behavior can be changed without editing that exact spot.
It is how a fake gets into a characterization test without first performing the
refactor the test exists to protect.

Two kinds matter in Go:

- An **object seam** — an interface, or a function-typed field or parameter,
  injected at construction. Go satisfies interfaces implicitly. If you define an
  interface at the point of
  use, only the consumer changes. Leave its dependency unchanged.
- A **build-tag seam** — swapping a whole implementation at build time via
  `//go:build`. Rare, and mostly for platform-specific substitution.

If untested code cannot accept a fake, add a seam first. This is the only edit
allowed before the net. Keep it mechanical, then build and vet. Run the
characterization tests on that state before any other edit. Find where it accesses the database,
filesystem or clock. Extract one method or function field at that point.
Choose a result the fake can construct. Supply the real dependency in the constructor.

```go
// Before — the concrete field gives a test nowhere to substitute a small fake.
type Report struct {
    db *sql.DB
}

func newReport(db *sql.DB) *Report {
    return &Report{db: db}
}

// After — the query is a field returning plain values; a test assigns a closure.
// A seam returning *sql.Row is none: no fake can build a Row.
type Report struct {
    monthTotal func(ctx context.Context, month string) (int64, error)
}

func newReport(db *sql.DB) *Report {
    return &Report{monthTotal: func(ctx context.Context, month string) (total int64, err error) {
        err = db.QueryRowContext(ctx, "SELECT COALESCE(sum(cents), 0) FROM sales WHERE month = $1", month).Scan(&total)
        return total, err
    }}
}
```

When the query has to stay on a `*sql.DB` field, a `database/sql/driver` double
is the seam instead, as
[the architecture fixture](../testdata/architecture/internal/order/repositories/postgres_test.go)
does.

Two cautions before this becomes a habit. Use this technique for code that lacks
tests. Avoid splitting every struct into an
interface and an implementation. PLAYBOOK section 8 and [LADDER.md](LADDER.md)
still apply. See [go-interfaces](../../go-interfaces/SKILL.md) for interface
placement.
Changing an **exported** constructor's signature to accept the seam is an API
change and stays outside a behavior-preserving refactor. Prefer an internal seam
or an additive constructor when the public signature must remain available.
