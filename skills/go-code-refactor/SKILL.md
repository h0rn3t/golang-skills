---
name: go-code-refactor
description: Use when refactoring, cleaning up, simplifying, restructuring, or modernizing existing Go code while keeping observable behavior identical — reducing nesting, splitting long functions, deleting dead code, renaming for clarity, or adopting newer Go APIs. Also use when a user hands over a Go file or package and calls it messy, hard to follow, too long, bloated, over-engineered, or outdated, even if they never say "refactor", and when an existing Go monolith needs an architecture proposal — layers, modules, package boundaries, a god package to split — before or instead of a rewrite. Does not cover writing new Go code or the style rules themselves (see go-style-core and the rule owners).
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Refactoring

## Choose the mode

Select by requested outcome. Invoking this skill grants no edit permission.
Analysis and Proposal are read-only. Use existing code and evidence only.
No scripts, edits, output directories, report files, baselines, LOC counts
or benchmarks in either mode, including when a reference describes them.

- **Analysis** — Trace dependencies and consequences, recommend a change
  or keeping the current shape. For a cut list use the ranked format in
  [OVER-ENGINEERING.md](references/OVER-ENGINEERING.md). Reply and stop.
- **Proposal** — Compare alternatives using one [candidate card](references/ARCHITECTURE.md#report-contract)
  each. Give tradeoffs, unverified assumptions and migration order. Reply and stop.
- **Apply** — Only on authorization to change code. Preserve observable
  behavior within scope. Start fresh even after a proposal.

## Resource Routing

Only Apply continues into execution and the Workflow below. An Apply inside
one package with no exported change needs this file and go-style-core; open
a file below only when its trigger matches a step you are about to take.

- `references/BEHAVIOR-TRAPS.md` — Before a step that moves a `defer`, nil versus empty, a goroutine, channel or lock, struct layout, or a numeric conversion.
- `references/PLAYBOOK.md` — When the audit names no transformation, and for Kept markers.
- `references/POLICY-TABLES.md` — Repeated selection from one policy.
- `references/CATALOG.md` — Moves across function, type or package boundaries.
- `references/SAFETY-NET.md` — Thin or missing tests on a concurrent, I/O or package-crossing path.
- `references/MECHANICAL.md` — Repeated edits across sites.
- `references/ARCHITECTURE.md` — Proposal or package-scale issues.
- `references/ARCHITECTURE-BEHAVIOR.md` - Before moving code a use case's atomicity, error identity, or authorization passes through.
- `references/ARCHITECTURE-CHECKS.md` - When installing or reading the architecture checker.
- `testdata/architecture/README.md` - When a staged plan needs a compilable layered example.
- `scripts/check-architecture.sh` - Run from the module root to check `internal/` imports against `architecture.json`; exit 1 on a violation or a stale `known` entry, 2 when a package fails to load or the policy is missing.
- `scripts/check-architecture.go` - The checker the wrapper builds and runs; `scripts/check-architecture_test.go` holds its unit tests. Neither is run or read directly.
- `references/STRUCTURAL.md` - Before moving a type between packages, breaking an import cycle, or changing an exported API.
- `references/MODERNIZATION.md` - When a hunk adopts a newer API or `go fix -diff` proposes one: safe, conditional, report-only.
- `references/LADDER.md` — Before adding a helper, type, layer, option or import, unless the hook supplied the restraint ladder.
- `references/OVER-ENGINEERING.md` - When the ask is "what can we delete", or a simpler stdlib API is sought.
- `scripts/verify-refactor.sh` - Baseline and final check results, and production LOC before and after.
- `scripts/check-debt.sh` - Harvest `Kept:` markers and flag the ones naming no ceiling and no fix.
- `assets/refactor-report.md` - Final Apply report only.

## Workflow

### 1. Orient

Run scripts from the target project. Substitute the full directory containing
this SKILL.md for `<installed-skill-dir>` in each call. On exit 127 check
stderr for a missing script, interpreter or nested command.

Where the plugin hook runs, reuse only the
[current matching receipts](../go-linting/SKILL.md#verification-gate).
With no shell tool, skip all commands and measurements. Read no scripts. Treat observed
[edit hook receipts](../go-style-core/SKILL.md#the-edit-hook-record) as
observations only. Unconfirmed required checks remain unavailable.

Before the first edit load [go-style-core](../go-style-core/SKILL.md) via
Skill or its file, plus the [owner](../go-code/SKILL.md#route-before-the-first-edit)
of each decision the diff changes: a refactor that keeps error text and
wrapping needs no go-error-handling. Load [go-testing](../go-testing/SKILL.md)
before a test that needs helpers, fakes, fixtures, golden files, fuzzing or
concurrency; a table test pinning outputs needs none. Wait for successful
loads. Batch independent reads and loads into one message. Skip incidental generated
files. For other platforms use `GOOS=<os> GOARCH=<arch> go vet -tags=<tags> ./...`
with a shell. Report unexecuted tests.

Before editing, capture tests and production LOC together with a shell.
Run both commands even if the baseline fails. `<pattern>` is one package pattern covering the refactor
(`./internal/cache/...`), the same in step 5:

```bash
bash "<installed-skill-dir>/scripts/verify-refactor.sh" baseline <pattern>
bash "<installed-skill-dir>/scripts/verify-refactor.sh" loc-baseline <pattern>
```

When a `Benchmark*` covers a function the refactor touches, save its baseline
now and compare at step 5; a slowdown `benchstat` calls significant goes in
the findings list with its row:

```bash
bash "<installed-skill-dir>/../go-performance/scripts/bench-compare.sh" --save .refactor-verify/bench.txt ./path/to/pkg
```

If tests are missing, add characterization within scope unless prohibited:
one table test per exported entry point that pins its full output and error
text ([SAFETY-NET.md](references/SAFETY-NET.md) for its triggers). Run against unchanged code,
retain previous failures and recapture the baseline. Report limitations.
Isolate baseline or environment failures. Continue independent work without
assuming equivalence. Regenerate generated targets through authorized inputs.
Ask only when the generator, contract or scope remains unclear.

### 2. Audit before rewriting

Record location, readability cost and intended change. For shared code,
identify each distinct caller contract and the case
that exercises it. Include error paths and observable effects. Report
unrelated defects of every severity without fixing them.

### 3. Scope mechanical modernization

Preview useful changes with `go fix -diff <affected packages>`. Apply only
authorized hunks, manually when needed. Verification scope grants no extra
edits. Respect go.mod and [modernization tiers](references/MODERNIZATION.md).
List Tier 3 as findings without applying them. Inspect hostport, omitzero, waitgroupgo with early
returns and slicessort with NaNs for behavior changes.

### 4. Refactor in verifiable steps

Work in small steps, dependencies first. Build and test before moving to
callers. Reuse unchanged results, respect host delegation and finish the gate.
Use [risk tiers](#risk-tiers) before each move. Search text before renames
or extraction for reflection, templates, string lookups and type assertions.
Stage cross-package type moves through aliases ([structural moves](references/STRUCTURAL.md)).

### 5. Verify

Run the [Reader Pass](../go-code/SKILL.md#workflow). Compare the cases from
step 2 against their original results. Load `go-linting` only to interpret
a failing or unavailable check.
For plugin receipts follow [the verifier](../go-linting/references/RECEIPTS.md#the-verifier)
before direct checks. Otherwise run the check or report it unavailable.

With a shell repeat tests and LOC on the same scope. Compare any saved benchmark from step 1.

```bash
bash "<installed-skill-dir>/scripts/verify-refactor.sh" after <pattern>
bash "<installed-skill-dir>/scripts/verify-refactor.sh" diff
bash "<installed-skill-dir>/scripts/verify-refactor.sh" loc-diff <pattern>
```

Only for a saved benchmark:

```bash
bash "<installed-skill-dir>/../go-performance/scripts/bench-compare.sh" --baseline .refactor-verify/bench.txt ./path/to/pkg
```

`after` runs gofmt, build, vet, test, race and lint. Check lint separately
from `passed`. Inspect `after.lint.raw` and every `go fix -diff` hunk in
`after.fix.diff`, even when `diff` finds no new hunks. In rewritten logic,
resolve findings that can be fixed without changing behavior, including
pre-existing ones. Rerun affected checks after corrections. Report findings
that require API or behavior changes separately.
[Never suppress findings](../go-linting/SKILL.md#holding-the-bar) to reach zero.

Run `govulncheck` and `go mod tidy -diff` per affected module for
dependency changes (including staged changes), release, or explicit requests.
Report both skipped otherwise. A tidy diff fails. Ignore vendor/ and testdata/
for gofmt. Each test run needs its own per-test PASS (-json or -v) and exit zero.

Inspect actual statuses and each difference. Equal records can hide failures.
Attribute new failures, including toolchain changes. Undo only your own
failing transformation. Preserve user edits and observable assertions,
including error text and JSON. Update renamed references mechanically.
Report unverified behavior beyond exercised cases.

### 6. Report

Use `assets/refactor-report.md`; report skipped checks as skipped.

## What "Identical Behavior" Means

> **Normative**: Anything an outside observer could notice must not move.

Exported names and signatures; struct tags and serialization order; error
text, `%w` chains, sentinels, exit and HTTP codes; the order and count of side
effects (I/O, logs, queries, locks, sends, `defer`); concurrency shape; numeric
types and overflow points; nil versus empty collections on the wire;
`defer` order and arguments, receiver kinds, timeouts, evaluation order and
`&&`/`||` short-circuit, package init order.
[BEHAVIOR-TRAPS.md](references/BEHAVIOR-TRAPS.md) has the mechanism behind each.
Internal names, function boundaries, control-flow shape, and comments are fair
game — that is where the readability gain lives.

## Delete Before You Restructure

> **Normative**: Line count is the instrument; readability is the goal. The win
> comes from code that stops existing, not code that gets rearranged.

Work in that order — delete, then shorten, then restructure — and read the net
line count after each step. Growth is a new declaration, layer, indirection,
file, or dependency, and it needs a reason in the report; a guard clause or a
named constant is a name, not growth.

Trace the affected scenarios across files before and after. Compare state, assumptions,
handoffs and next-change sites. Identify new responsibilities even for small
diffs. File length alone proves nothing.

Climb the restraint ladder before writing. Stop at the first sufficient rung.
For each helper count call sites and identify its [Declaration Budget](../go-code/SKILL.md#declaration-budget)
reason (two calls, outside caller, distinct algorithm or different abstraction).
Keep qualifying existing helpers. Inline trivial wrappers. A few-line
`writeHeader`, `writeRow` and `writeTotal` that `Render` calls once each are
not added: they only rename its steps at its own level.

Prove unreachability before deletion. For apparently redundant live checks,
copies, locks or waits inspect `git log -S'<line>' --oneline -- <file>`.
Removing a bug fix requires a reproducer that still passes. Without history
or evidence report the candidate. Preserve readability, never golf.
Keep validation, data-loss handling and security controls.

## Risk Tiers

The tier sets what has to be true *before* the step, and pairs with the coverage
tiers in [SAFETY-NET.md](references/SAFETY-NET.md): low coverage on the blast
radius pushes every transform up a tier except those its Low / zero row allows.

| Tier | Transforms | Required before the step |
|---|---|---|
| **Low** | `go fix` inline of a `//go:fix inline` function; rename of an unexported symbol with no reflection or string-based contract; extract variable or constant (not an operand of `&&`/`||` or a call with side effects: that is Medium); `gofmt -s`; organize imports; guard clauses | Baseline plus the focused check after it |
| **Medium** | Extract function or method, inline across packages, adding or removing one parameter, introducing generics, a bulk rewrite ([MECHANICAL.md](references/MECHANICAL.md)) | Tests that provably reach the touched lines |
| **High** | Signature change across many callers, cross-package moves, package split or merge, breaking an import cycle, a module or layer boundary move (`references/ARCHITECTURE.md`), any exported API change | Full net, and it is a findings-list item unless the user asked for it |

`go fix` inline keeps behavior or leaves the call alone. A rename that
compiles is not proven safe: rename may introduce dynamic errors through
reflection, templates, serialization conventions, or indirect interface
assertions.

## When Not to Refactor

Name the concrete purpose or future change. Stop with a reason only when
neither exists. Safety prerequisites change the sequence, not cancel the work.
Characterize untested critical paths first. Honor minimal
scope under time pressure and propose larger repairs separately. Apply
[current idioms](../go-style-core/SKILL.md#write-current-go) to touched lines only.

## Remove Duplication to the End

When branches differ only in values, select the values once and share the
computation. Extracting constants or changing `if` to `switch` leaves repeated
conditions intact. Define each policy fact once. Combine only fields of one
record. Equal literals or matching keys alone don't imply a shared policy.
A folded branch keeps its exact output: widths, padding, separators and
spacing are values too. Before folding, a test pins each branch's full
output, not a substring.

Reuse an existing exported accessor before adding a helper. Use a `switch`
for logic or a directly indexed [map or slice literal](references/POLICY-TABLES.md)
for values. Keep the `switch` if the table needs a search helper, a method
or a loop to rebuild a list.

Map iteration order is unspecified. Keep ordered literals even when they
repeat map keys. Preserve error text and where unknown keys fail. Stop when
readability no longer improves across callers or coupling outweighs the
benefit. Report any significant duplication that remains.

## Architecture at Package Scale

When the smell is the import graph (a god package, shared global layers,
drivers in services, a cycle), [ARCHITECTURE.md](references/ARCHITECTURE.md#package-scale-rule)
owns the call: the layering rule, candidate cards, and the High-tier move.

## Concision Gate

Keep behavior and make decisions, errors and effects traceable from entry.
Use [Workflow](#workflow) steps 1 and 5 on the same path before editing
and after gofmt. Report both production counts (physical and code) from
`loc-diff` or explain why unavailable. Exit 0 means no growth, 1 requires
justification for each increase and 2 signals path mismatch. Check records
alone cannot measure size. Flag unjustified growth. Preserve useful comments
and formatting. An empty diff is valid.

Something ugly kept because changing it would change behavior gets a
`Kept:` / `Ceiling:` / `Fix:` marker in the code
([PLAYBOOK.md](references/PLAYBOOK.md#10-mark-what-you-deliberately-left-alone)).

## Related Skills

- [go-style-core](../go-style-core/SKILL.md): nesting and the clarity > simplicity > concision order.
- [go-testing](../go-testing/SKILL.md): characterization tests and any `_test.go` edit.
- [go-naming](../go-naming/SKILL.md): renames.
- [go-error-handling](../go-error-handling/SKILL.md): wrapping, sentinels, handle-once rewrites.
- [go-concurrency](../go-concurrency/SKILL.md): goroutine lifetimes, channels, locks in the diff.
- [go-packages](../go-packages/SKILL.md): a refactor that crosses package boundaries; where a new package goes once `references/ARCHITECTURE.md` has named the target.
- [go-code-review](../go-code-review/SKILL.md): the finished diff against the checklist.
