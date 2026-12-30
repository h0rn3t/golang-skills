---
name: go-code-refactor
description: Use when asked for behavior-preserving Go refactoring, cleanup, simplification, modernization, renaming, dead code, nesting, splitting functions or replacing network hops with local calls. Include messy, hard to follow, long, bloated, over-engineered or outdated code and architecture proposals for monoliths, layers, modules, package boundaries or god packages. Use go-code for new behavior.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Refactoring

## Choose the mode

Choose the mode from the requested outcome. Invoking this skill grants no edit permission.

- **Analysis** — Trace dependencies and consequences, for example for
  "Is this worth splitting?". Then recommend a change or keeping the
  current structure. For a cut list use the ranked format in
  [OVER-ENGINEERING.md](references/OVER-ENGINEERING.md). Reply and stop.
- **Proposal** — Compare alternatives. Use one [candidate card](references/ARCHITECTURE.md#report-contract)
  per alternative. Give tradeoffs, unverified assumptions and migration order.
  Reply and stop.
- **Apply** — Only on authorization to change code. If the user approved a
  proposal, compare it with the current tree. Reuse findings that still hold.
  Recheck a finding if its code changed. Before editing, record a new baseline.
  Earlier analysis never replaces it. Preserve observable behavior within scope.

Keep Analysis and Proposal read-only. Use existing code and evidence only.
No scripts, edits, output directories, report files, baselines, LOC counts
or benchmarks in either mode. These limits apply even when a reference describes those steps.

## Resource Routing

Only Apply runs the Workflow. Within one package without exported changes,
this file and the skills that step 1 loads are enough. Open a file below only
when its trigger matches your next step.

- `references/BEHAVIOR-TRAPS.md` — Read before moving a `defer`, goroutine, channel, lock or numeric conversion. Include changes to struct layout or nil versus empty values.
- `references/PLAYBOOK.md` — When the audit names no transformation, and for Kept markers.
- `references/POLICY-TABLES.md` — Repeated selection from one policy.
- `references/CATALOG.md` — Renames with uses outside one function. Moves across function, type or package boundaries.
- `references/SAFETY-NET.md` — Thin or missing tests on a concurrent, I/O or package-crossing path.
- `references/MECHANICAL.md` — Repeated edits across sites.
- `references/ARCHITECTURE.md` — Proposal or package-scale issues.
- `references/ARCHITECTURE-BEHAVIOR.md` - When replacing network calls with local calls or before moving code a use case's atomicity, error identity, or authorization passes through.
- `references/ARCHITECTURE-CHECKS.md` - When installing or reading the architecture checker.
- `testdata/architecture/README.md` - When a staged plan needs a compilable layered example.
- `scripts/check-architecture.sh` - Run from the module root to check `internal/` imports against `architecture.json`. Exit 1 indicates a violation or stale `known` entry. Exit 2 indicates a missing policy or a package load failure.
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

- With no shell tool, skip commands and measurements. Leave scripts unread
  and leave go-linting unread.
  Treat [edit hook receipts](../go-style-core/SKILL.md#the-edit-hook-record)
  as observations only. Report unconfirmed required checks as unavailable.
- With the plugin hook, reuse only [current matching receipts](../go-linting/SKILL.md#verification-gate).

Before the first edit, load [go-style-core](../go-style-core/SKILL.md) and
[go-testing](../go-testing/SKILL.md) via Skill or their files.
With a shell also load [go-linting](../go-linting/SKILL.md) for the checks in step 5.
Load the [owner](../go-code/SKILL.md#route-before-the-first-edit)
for each decision the diff changes. Skip go-error-handling if error text and
wrapping stay unchanged.
Batch independent reads and loads in one message. Wait for successful loads.
Skip incidental generated files. With a shell, check other platforms with
`GOOS=<os> GOARCH=<arch> go vet -tags=<tags> ./...`. Report unexecuted tests.

Before editing, use the shell to capture tests and production LOC together.
Run both commands even if the baseline run fails. Use one `<pattern>` for the refactor
(e.g. `./internal/cache/...`). Reuse it in step 5.

```bash
bash "<installed-skill-dir>/scripts/verify-refactor.sh" baseline <pattern>
bash "<installed-skill-dir>/scripts/verify-refactor.sh" loc-baseline <pattern>
```

When a `Benchmark*` covers a function you will change, save its baseline now.
Set `--filter` to match only the benchmarks that cover the function. Use the same filter in step 5.
Compare it in step 5. If `benchstat` reports a significant slowdown, include
the row in the findings list.

```bash
bash "<installed-skill-dir>/../go-performance/scripts/bench-compare.sh" --save .refactor-verify/bench.txt --filter '^BenchmarkX$' ./path/to/pkg
```

If tests are missing, add characterization tests within scope unless prohibited.
Write one table test per exported entry point. Check full output and error
text ([SAFETY-NET.md](references/SAFETY-NET.md)). Run on unchanged code.
Keep earlier failures and recapture the baseline. Report limitations.

Isolate environment and baseline failures. Continue independent work.
Leave equivalence unconfirmed where evidence is missing. Regenerate targets
through authorized inputs. Ask only if the generator, contract or scope is unclear.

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
Before you rename a symbol with uses outside one function, run `command -v gopls`.
If it prints a path, rename with `gopls`, not by hand or with a script. Follow
[the rename steps](references/CATALOG.md#rename-a-symbol). They cover other builds and JSON keys.
Stage cross-package type moves through aliases ([structural moves](references/STRUCTURAL.md)).

### 5. Verify

Review the full task diff once. Trace decisions, errors and effects from the entry point.
Remove redundant code, wrappers, state and parallel paths that the refactor left behind.
Recheck security controls and the tests you added. For an authorized PR cleanup,
compare the whole change with its merge base. Report production and test
deltas separately from savings since the previous revision. Name the
responsibility removed and what still protects its behavior.
Compare the cases from
step 2 against their original results.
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
bash "<installed-skill-dir>/../go-performance/scripts/bench-compare.sh" --baseline .refactor-verify/bench.txt --filter '^BenchmarkX$' ./path/to/pkg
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

> **Normative**: Preserve everything an outside observer can detect.

Check each affected path for changes to these properties.

- Exported names and signatures, struct tags, serialization order and receiver kinds.
- Error text, `%w` chains, sentinels, exit codes and HTTP status codes.
- Order and count of I/O, logs, queries, locks, sends and `defer` calls.
- Concurrency, timeouts, numeric types, overflow points and nil versus empty collections on the wire.
- `defer` arguments, evaluation order, `&&`/`||` short-circuiting and package initialization order.

See [BEHAVIOR-TRAPS.md](references/BEHAVIOR-TRAPS.md) for examples.
Improve readability through internal names, function boundaries, control flow and comments.

## Delete Before You Restructure

> **Normative**: Line count is the instrument; readability is the goal. The win
> comes from code that stops existing, not code that gets rearranged.

Use this order — delete, then shorten, then restructure. Check net lines
after each step. Justify each new declaration, layer, indirection, file or
dependency in the report. Exclude guard clauses and named constants from growth.

Trace affected scenarios across files before and after each change.
Compare state, assumptions, handoffs and the sites a future change would touch.
If you move state transitions, preserve [domain invariants](../go-code/references/NEW-CODE-EXAMPLES.md#domain-invariants) across callers.
Identify new responsibilities even in small diffs. File length alone proves nothing.

Before you write code, apply the restraint ladder. Stop at the first sufficient rung.
Add a helper only if it has two call sites, an external caller, a distinct algorithm
or a different level of abstraction.
For each helper you keep, name the criterion in the report.
Keep qualifying existing helpers. Inline trivial wrappers.
Suppose `Render` calls `writeHeader`, `writeRow` and `writeTotal` once each.
If they only rename its steps, keep those few lines in `Render`.

Prove unreachability before deletion. For apparently redundant live checks,
copies, locks or waits inspect `git log -S'<line>' --oneline -- <file>`.
Removing a bug fix requires a reproducer that still passes. Without history
or evidence report the candidate. Preserve readability, never golf.
Keep validation, data-loss handling and security controls.

## Risk Tiers

The tier sets what must be true before each step. Check coverage across the
blast radius (changed lines and the callers they affect) in
[SAFETY-NET.md](references/SAFETY-NET.md). For low coverage raise the risk
one tier unless the Low / zero row permits the transformation.

| Tier | Transforms | Required before the step |
|---|---|---|
| **Low** | `go fix` inline of a `//go:fix inline` function; rename of an unexported symbol with no reflection or string-based contract; extract variable or constant (not an operand of `&&`/`||` or a call with side effects: that is Medium); `gofmt -s`; organize imports; guard clauses | Baseline plus the focused check after it |
| **Medium** | Extract function or method, inline across packages, adding or removing one parameter, introducing generics, a bulk rewrite ([MECHANICAL.md](references/MECHANICAL.md)) | Tests that provably reach the touched lines |
| **High** | Signature change across many callers, cross-package moves, package split or merge, breaking an import cycle, a module or layer boundary move (`references/ARCHITECTURE.md`), any exported API change | Full net, and it is a findings-list item unless the user asked for it |

`go fix` inline keeps behavior or leaves the call alone.
A rename may introduce dynamic errors even when the code compiles.
Check reflection, templates, serialization conventions and indirect interface assertions.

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
output, not a substring. A fold already in the code stays folded: never
unfold it to keep the output.

Reuse an existing exported accessor before adding a helper. Use a `switch`
for logic or a directly indexed [map or slice literal](references/POLICY-TABLES.md)
for values. If the lookup needs a search helper or a method, keep the `switch`.
Keep it also if a loop would rebuild an existing literal.

Map iteration order is unspecified. Keep ordered literals even when they
repeat map keys. Preserve error text and where unknown keys fail. Stop when
readability no longer improves across callers or coupling outweighs the
benefit. Report any significant duplication that remains.

## Architecture at Package Scale

For a god package, shared global layers, drivers in services or an import cycle,
read [ARCHITECTURE.md](references/ARCHITECTURE.md#package-scale-rule).
Apply its layering, candidate cards and High-tier moves.

## Concision Gate

Preserve behavior. Make decisions, errors and effects traceable from the entry point.
Use [Workflow](#workflow) steps 1 and 5 on the same path before editing and
after gofmt. Report both production counts (physical and code) from
`loc-diff` or explain why unavailable. Check records alone cannot show size.

- Exit 0 indicates no growth. An empty diff is valid.
- On exit 1 justify each increase. Flag unjustified growth.
- On exit 2 check for a path mismatch.

Preserve useful comments and formatting. If an improvement would change
behavior, mark the retained code with `Kept:` / `Ceiling:` / `Fix:`
([PLAYBOOK.md](references/PLAYBOOK.md#10-mark-what-you-deliberately-left-alone)).

## Related Skills

- [go-style-core](../go-style-core/SKILL.md): nesting and the clarity > simplicity > concision order.
- [go-testing](../go-testing/SKILL.md): characterization tests and any `_test.go` edit.
- [go-naming](../go-naming/SKILL.md): renames.
- [go-error-handling](../go-error-handling/SKILL.md): wrapping, sentinels, handle-once rewrites.
- [go-concurrency](../go-concurrency/SKILL.md): goroutine lifetimes, channels, locks in the diff.
- [go-packages](../go-packages/SKILL.md): a refactor that crosses package boundaries; where a new package goes once `references/ARCHITECTURE.md` has named the target.
- [go-code-review](../go-code-review/SKILL.md): the checklist on request or before a pull request.
