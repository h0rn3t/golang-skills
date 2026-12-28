# Bulk Mechanical Rewrites

> Sources: `gofmt` docs; golang.org/x/tools/cmd/eg; github.com/uber-go/gopatch; golang.org/x/tools/go/analysis; golang.org/x/tools/cmd/deadcode; github.com/dave/dst
> Authority: advisory — tool selection; the behavior promise stays in SKILL.md
> Last verified: 2026-10-01

For repeated edits across call sites, generate a rewrite that reviewers
can rerun and test against golden files. Start with the first tool below.
Move to the next only when the current tool cannot express the rewrite.
For version-driven idioms use [MODERNIZATION.md](MODERNIZATION.md).

> **Normative**: Never use `sed` or `perl` for structural Go changes.
> A text pattern can also rewrite strings or comments.

## Contents

- [`gofmt -r` — syntactic, one expression](#gofmt--r--syntactic-one-expression)
- [`eg` — type-aware, by example](#eg--type-aware-by-example)
- [`gopatch` — statements, import-aware](#gopatch--statements-import-aware)
- [A `go/analysis` fixer — bespoke and testable](#a-goanalysis-fixer--bespoke-and-testable)
- [`dave/dst` — when comments must survive](#davedst--when-comments-must-survive)
- [After every bulk rewrite](#after-every-bulk-rewrite)

## `gofmt -r` — syntactic, one expression

Purely syntactic and type-unaware: it matches expression shape, not the types
involved. Wildcards are single-character lowercase identifiers (`a`, `x`)
matching any subexpression; a longer name such as `ab` matches only itself.

```bash
gofmt -r 'bytes.Compare(a, b) == 0 -> bytes.Equal(a, b)' -d cache.go store.go   # read the diff first
gofmt -r 'bytes.Compare(a, b) == 0 -> bytes.Equal(a, b)' -w cache.go store.go
```

If a call on another type or in another package has the same shape, use
`eg` to distinguish the calls. For recursive changes, enumerate the exact
non-generated files in a checked script. Exclude generated and vendor trees.
Use the `./...` package pattern with `go list` only. Never pass it to `gofmt`.

## `eg` — type-aware, by example

`golang.org/x/tools/cmd/eg` rewrites from a template declaring `before` and
`after` functions of identical type, each with a single-expression body.

```go
// template.go
package template

import (
	"errors"
	"fmt"
)

func before(s string) error { return fmt.Errorf("%s", s) }
func after(s string) error  { return errors.New(s) }
```

```bash
eg -t template.go -w ./...
```

Types match semantically, so the type `func(x int)` in the template also
matches the type `func(y int)`. Match expressions only. You cannot match statements or function literals. The
rewrite must preserve the expression's type. The tool adds imports but never
removes them. If you repeat a wildcard in the `after` template, you also repeat
the matched expression's side effects.

## `gopatch` — statements, import-aware

`github.com/uber-go/gopatch` works at statement level and tracks imports as part
of the patch. It can operate on a tree that does not fully compile during a large
migration. Metavariables are declared
between `@@` markers, then a diff-like body:

```
@@
var x expression
@@
-errors.New(fmt.Sprintf(x))
+fmt.Errorf(x)
```

```bash
gopatch -d -p rewrite.patch ./...   # dry run first
gopatch -p rewrite.patch ./...
```

Still beta, and the project describes it as covering roughly 80% of a migration
rather than all of it. A pattern cannot match an import statement in isolation —
something has to follow it.

## A `go/analysis` fixer — bespoke and testable

If none of the three tools supports the rewrite, write an `analysis.Analyzer`.

1. In `Run(pass)`, walk the type-checked AST.
2. Report `analysis.Diagnostic{SuggestedFixes: ...}` at each match.
3. Test the analyzer against `.golden` files with `analysistest.RunWithSuggestedFixes`.

Distribute the analyzer as a `singlechecker` binary or apply the fixes locally.
To apply them locally, preview the changes with `go fix -fixtool=<path> -diff ./...`.
Then run the same command without `-diff`. The command `go vet -vettool=<path>` only reports diagnostics.

## `dave/dst` — when comments must survive

When `go/ast` moves a node, comments can lose their association with that node.
`github.com/dave/dst` keeps comments attached. Use it only if a custom fixer must preserve comments.
It adds a dependency. Apply [LADDER.md](LADDER.md) to tools too.

## After every bulk rewrite

```bash
goimports -w cache.go store.go   # the files the rewrite touched; `.` would sweep vendor/ and testdata/
deadcode -test ./...             # what the rewrite orphaned; without -test a library has no main package
```

`goimports` and `deadcode` are `golang.org/x/tools/cmd/...` binaries, not part
of the Go distribution; where one is not installed, run it as
`go run golang.org/x/tools/cmd/deadcode@latest`. A `deadcode` verdict on code
using assembly, `go:linkname`, or reflection-driven dispatch is a strong hint,
not a proof. Then run the repository gate: a rewrite that touched thirty files
earns the full check, not the focused one.
