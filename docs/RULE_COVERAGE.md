# Rule Coverage Map

This map records which skill rules a tool checks, how much of each rule the
tool checks, and what the agent must still decide. It is PR 1 and PR 2 of
the Lint First plan. [RULE_OWNERSHIP.md](RULE_OWNERSHIP.md) names the owner of
each rule. This file names the check for the rule.

A linter name alone is not evidence. The "Evidence" column names the test in
`evals/` that makes the check fire on a violation. If no test does, the column
says `untested`, and the coverage value is a claim that a later PR must test.

## Contents

- [Snapshot](#snapshot)
- [Columns and Values](#columns-and-values)
- [Coverage by Skill](#coverage-by-skill)
- [Candidate Decisions](#candidate-decisions)
- [Measurements](#measurements)
- [Corrections to the Plan](#corrections-to-the-plan)
- [Next Steps](#next-steps)

## Snapshot

| Item | Value |
|---|---|
| Branch and commit | `asd-ste100` at `b156ef1` |
| Go | 1.27.0 |
| golangci-lint | v2.15.0, the version CI pins |
| Bundled profile | [golangci.yml](../skills/go-linting/assets/golangci.yml), unchanged by this work |
| Candidate profile | [fixtures/lintcandidates/.golangci.yml](../evals/fixtures/lintcandidates/.golangci.yml) |
| Control examples | `evals/fixtures/lintcandidates/`, asserted by `TestLintCandidates` |
| Old `abrun` reports | `evals/ab-refactor-opencode.json` and `evals/ab-review-opencode.json` stay as inputs for JSON compatibility checks |

Model-run reports stay outside the repository. The measurements below come
from local runs. Repeat them with the commands in [Measurements](#measurements).

## Columns and Values

- **ID** — A stable identifier. A later PR must keep the ID when it changes the row.
- **Mechanism** — The linter, script, hook or gate step that checks the rule.
- **Mode** — `gate`: the bundled profile or the verification gate reports it.
  `script`: a bundled script reports it with exit 1. `hook`: a Claude Code hook
  prints it. `review`: no tool checks it.
- **Coverage** — `full`: the check finds every violation in the rule's scope.
  `partial`: the check finds a named subset. `none`: no check exists.
  `n/a`: the rule is a judgment or a procedure.
- **Agent keeps** — The question that stays with the agent after the check passes.
- **If unavailable** — What the agent must do if the tool is missing.
  "Gate" means the [verification gate](../skills/go-linting/SKILL.md#verification-gate)
  rules for an unavailable check apply: report the check as unavailable, never as passed.

Rules from [CHECK-MAP.md](../skills/go-project-instructions/references/CHECK-MAP.md)
are not repeated here. That file maps a project guide's wording to a check.
This file maps the skills' own rules.

## Coverage by Skill

Each skill has at least one row. A rule with two parts has one row for each part.

| ID | Rule (owner) | Mechanism | Mode | Coverage | Evidence | Agent keeps | If unavailable |
|---|---|---|---|---|---|---|---|
| GO-001 | Every error result is used (go-error-handling) | `errcheck` with the bundled `exclude-functions` | gate | partial: `_ =` passes | `TestBundledLintConfig` | Whether the reaction to the error is correct | Gate |
| GO-002 | The reaction to an error is correct (go-error-handling) | none | review | none | — | Wrap, return, retry, or log; the operation named in the context | — |
| GO-003 | Match errors with `errors.Is` / `errors.AsType`, never `==` or a type assertion (go-error-handling) | `errorlint` (`errorf: false`) | gate | full | `TestBundledLintConfig` | Which sentinel or type the API promises | Gate |
| GO-004 | Never match on `err.Error()` text (go-error-handling) | `check-errors.sh` `string-error-compare` | script | partial: text stored in a variable first passes | `TestScriptFunctional` | — | Read the diff for `.Error()` comparisons |
| GO-005 | Log or return an error, not both (go-logging) | `check-errors.sh` `log-and-return` | script | partial: syntax only, variables named `err` | `TestScriptFunctional` | Which layer owns the log | Read the diff |
| GO-006 | A checked non-nil error is not returned as nil; no `nil, nil` (go-error-handling) | `nilerr`, `nilnil` | gate | full | `TestCheckMapFires` (nilerr) | — | Gate |
| GO-007 | Sentinels are `ErrX`, types are `XError` (go-naming) | `errname` | gate | full | untested | — | Gate |
| GO-008 | Initialisms, receiver names, error strings (go-naming) | `revive` var-naming, receiver-naming, error-strings | gate | full | `TestBundledLintConfig` (var-naming only) | — | Gate |
| GO-009 | No generic package names, `Get` accessors, SCREAMING_CASE, `this`/`self` receivers (go-naming) | `check-naming.sh` | script | full for the listed forms | `TestScriptFunctional` | Whether the name says what the value is | Read the diff |
| GO-010 | No local named `len`, `max`, `new`, `error` (go-naming) | `predeclared` | gate | full | `TestBundledLintConfig` | — | Gate |
| GO-011 | Exported API has doc comments (go-documentation) | `revive` exported, `check-docs.sh` | gate, script | full for presence | `TestBundledLintConfig`, `TestScriptFunctional` | Whether the comment states the contract | Run `check-docs.sh` |
| GO-012 | Doc comments are full sentences (go-documentation) | `godot` | gate | partial: punctuation only | `TestCheckMapFires` | Whether the sentence is complete | Gate |
| GO-013 | A runnable example has `// Output:` (go-documentation, go-linting) | `testableexamples` (candidate) | review | none in the bundled profile | `TestLintCandidates` LC-10 | — | Read the example |
| GO-014 | gofmt and goimports formatting (go-style-core) | `gofmt -l`, `goimports` formatter | gate | full | `TestScriptFunctional` | — | Gate |
| GO-015 | Current Go idioms at the `go` directive (go-style-core) | `modernize`, `go fix -diff` | gate | full for the shipped modernizers | untested | Idioms no modernizer ships | Gate |
| GO-016 | No `else` after a branch that exits (go-style-core) | `revive` early-return, indent-error-flow, superfluous-else | gate | full | untested | — | Gate |
| GO-017 | Reduce nesting (go-style-core) | `nestif` (candidate) | review | none in the bundled profile | `TestLintCandidates` LC-04 | Whether an early return reads better | Read the function |
| GO-018 | A switch covers every enum member (go-style-core) | `exhaustive` (`default-signifies-exhaustive`) | gate | partial: a `default:` counts as covered | `TestCheckMapFires` | Whether `default:` fails loudly | Gate |
| GO-019 | Complexity past a tangled function (go-style-core, go-code-refactor) | `gocyclo` 30; edit hook note at cyclomatic 10 since HEAD | gate, hook | partial: a flat error chain passes on purpose | `TestBundledLintConfig` (`flat.go`) | Whether a split helps the reader | Gate |
| GO-020 | A context is a parameter, never a struct field (go-context) | `containedctx` | gate | full | `TestBundledLintConfig` | — | Gate |
| GO-021 | Outbound calls carry a context (go-context, go-http) | `noctx` | gate | full | `TestCheckMapFires` | — | Gate |
| GO-022 | Propagate the parent context (go-context) | `contextcheck` (candidate) | review | partial | `TestLintCandidates` LC-05 | Whether a detached context is deliberate | Read the call chain |
| GO-023 | A Context is the first parameter (go-context) | `revive` context-as-argument | review | none in the bundled profile | `TestCheckMapFires` | — | Read the signature |
| GO-024 | Close response bodies (go-http) | `bodyclose` | gate | full | `TestCheckMapFires` | — | Gate |
| GO-025 | Construct an `http.Server` with timeouts (go-http) | `gosec` G112, G114 | gate | full | `TestCheckMapFires` | Values of the timeouts | Gate |
| GO-026 | Named HTTP methods and status codes (go-http) | `usestdlibvars` | gate | full | untested | — | Gate |
| GO-027 | Handler shape, partial updates, error-to-status mapping (go-http) | none | review | n/a | — | All of the rule | — |
| GO-028 | Bound what a request can size (go-security, go-http, go-concurrency) | `check-bounds.sh`, `gosec` G110, G120 | script, gate | partial: the listed forms | `TestScriptFunctional` | Bounds the script cannot see | Read the decoders |
| GO-029 | Close rows and statements; check `rows.Err` (go-database) | `sqlclosecheck`, `rowserrcheck` | gate | full | `TestCheckMapFires` | — | Gate |
| GO-030 | Placeholders, never concatenated SQL (go-database, go-security) | `gosec` G201, G202, G701 | gate | partial: G701 misses a closure handler | `TestCheckMapFires` | Dynamic identifiers | Gate |
| GO-031 | Tenant isolation in data access (go-security) | positive and negative tests in the target project | review | none | — | Every path to the data | — |
| GO-032 | Security controls in [CHECK-MAP Security](../skills/go-project-instructions/references/CHECK-MAP.md#security-gosec) (go-security) | `gosec` | gate | per CHECK-MAP row | `TestCheckMapFires` | Authorization, the threat model | Gate |
| GO-033 | Map trust boundaries before a review (go-security) | `security-map.sh` | script | partial: an inventory, not a verdict | `TestScriptFunctional` | All findings | Read the entry points |
| GO-034 | Never copy a mutex; pass values that hold locks by pointer (go-concurrency, go-functions) | `govet` copylocks | gate | full | `TestCheckMapFires` | — | Gate |
| GO-035 | Data races (go-concurrency) | `go test -race` | gate | partial: races the tests reach | untested: a gate step | Goroutine lifetime and ownership | Gate |
| GO-036 | Every goroutine has an owner and an exit (go-concurrency) | none | review | none | — | All of the rule | — |
| GO-037 | A constructor returns the concrete type (go-interfaces) | `iface` opaque | gate | partial: one implementation in the package | `TestLintCandidates` LC-13 | Real callers that need the interface | Gate |
| GO-038 | One receiver kind per type (go-interfaces) | `recvcheck` with decoder exclusions | gate | full | `TestBundledLintConfig` | — | Gate |
| GO-039 | Interfaces on the consumer side (go-interfaces) | `check-interface-compliance.sh` | script | partial: producer-side declarations | `TestScriptFunctional` | Whether the interface has a second implementation | Read the package |
| GO-040 | Generics only where a type parameter earns its place (go-generics) | none | review | n/a | — | All of the rule | — |
| GO-041 | Exported API changes that break importers (go-functions) | none; `apidiff` is a PR 6 candidate | review | none | — | All of the rule | — |
| GO-042 | Printf-style names end in `f` (go-functions) | `govet` printf | gate | partial: vet checks the calls of wrappers it infers, not the name | untested | — | Gate |
| GO-043 | A written file's `Close` error is checked (go-defensive) | `errcheck` | gate | full | `TestBundledLintConfig` (`write.go`) | — | Gate |
| GO-044 | No `defer` in a loop (go-defensive) | `revive` defer loop | gate | full | untested | — | Gate |
| GO-045 | Tokens from `crypto/rand` (go-defensive, go-security) | `gosec` G404 | gate | full | `TestCheckMapFires` | Jitter is not a secret: a `//nolint` with a reason | Gate |
| GO-046 | Avoid mutable globals (go-defensive) | `gochecknoglobals` (candidate) | review | partial | `TestLintCandidates` LC-15 | Whether a table is read-only | Read the package |
| GO-047 | File paths from clients stay inside an `os.Root` (go-defensive) | `gosec` G703; G304 excluded | gate | partial | `TestCheckMapFires` | The root and its lifetime | Gate |
| GO-048 | Nil versus empty collections (go-data-structures) | none | review | n/a | — | All of the rule | — |
| GO-049 | `slices` and `maps` over hand-written loops (go-data-structures) | `modernize` | gate | partial: the loops modernize knows | untested | — | Gate |
| GO-050 | stdlib-first dependencies (go-packages) | `depguard` stdlib-first | gate | full for the listed modules | `TestCheckMapFires` | New modules not on the list | Gate |
| GO-051 | No known vulnerable dependency; tidy modules (go-packages, go-linting) | `govulncheck`, `go mod tidy -diff` | gate | full | untested: gate steps outside golangci-lint | — | Gate |
| GO-052 | Import boundaries between layers (go-code-refactor) | `check-architecture.sh`, `depguard` with `files` | script | full for the policy file | `TestArchitectureFixtureAndChecker` | Whether the boundary is right | Read the imports |
| GO-053 | `strconv` over `fmt.Sprint` for one value (go-performance) | `perfsprint` | gate | full | untested: `TestBundledLintConfig` checks only that it stays silent on Sprintf formatting | — | Gate |
| GO-054 | A speedup claim has a benchmark verdict (go-performance) | `bench-compare.sh --verdict`; Stop hook speed gate | script, hook | full for the claim | `TestBenchVerdictUnitTests`, `TestVerificationRouting` | Whether the benchmark is representative | Do not claim a speedup |
| GO-055 | Structured `slog`: static messages, snake_case keys (go-logging) | `sloglint` | gate | full | `TestBundledLintConfig` | What to log | Gate |
| GO-056 | Test helpers call `t.Helper()` first (go-testing) | `thelper` begin checks (candidate) | review | none in the bundled profile | `TestLintCandidates` LC-09 | — | Read the helpers |
| GO-057 | `t.Context`, `t.TempDir`, `t.Setenv` (go-testing) | `usetesting` | gate | full | `TestBundledLintConfig` | — | Gate |
| GO-058 | What earns a test; `want` from outside the code (go-testing) | none | review | n/a | — | All of the rule | — |
| GO-059 | A failing check turns green by a code change (go-linting) | `pre-review.sh --new-from-rev` `bar` section | script | partial: the listed moves | `TestScriptFunctional/PreReviewBar` | Whether a move has a reason | Read the diff |
| GO-060 | Suppressions name a linter and a reason (go-linting) | `nolintlint` | gate | full | `TestCheckMapFires` | Whether the reason holds | Gate |
| GO-061 | Evidence that tests ran (go-linting) | edit hook receipts, Stop hook | hook | partial: Claude Code only | `TestHookReceipts`, `TestVerificationRouting` | Other hosts | Report the check as unverified |
| GO-062 | Load the router and owners before the first `.go` edit (go-code) | routing hook | hook | full in Claude Code | `TestRoutingGate` | Other hosts | Load the skills by hand |
| GO-063 | Behavior is preserved across a refactor (go-code-refactor) | `verify-refactor.sh` baseline and after | script | partial: build, vet, tests, race | `TestScriptFunctional` | Observable behavior the tests miss | Run the gate twice |
| GO-064 | A kept shortcut names a ceiling and a fix (go-code-refactor) | `check-debt.sh` | script | full for `Kept:` markers | `TestScriptFunctional` | — | Read the markers |
| GO-065 | A parameter that always gets one value (go-code-refactor) | `unparam` | gate | full | untested | Whether the parameter is a contract | Gate |
| GO-066 | Declaration budget and the delete pass (go-code) | none | review | n/a | — | All of the rule | — |
| GO-067 | Review procedure (go-code-review) | `pre-review.sh` | script | partial: gofmt, vet, lint | `TestScriptFunctional` | All findings beyond lint | Gate |
| GO-068 | Retries, idempotency, overload (go-resilience) | none | review | n/a | — | All of the rule | — |
| GO-069 | Root cause before a fix (go-troubleshooting) | none | review | n/a | — | All of the rule | — |
| GO-070 | Instruction wording to a check (go-project-instructions) | [CHECK-MAP.md](../skills/go-project-instructions/references/CHECK-MAP.md) | review | n/a: a procedure | `TestCheckMapFires` | Classification of each clause | — |
| GO-071 | Compliance review of supplied evidence (go-security-audit) | none | review | n/a: no code edits | — | All of the rule | — |

## Candidate Decisions

`TestLintCandidates` runs the candidate profile on the control examples. Each
row names its control pair. The decisions do not change the bundled profile.
A later PR must change the bundled profile, the owner skill and
`TestBundledLintConfig` together.

Values: **include** — propose for the bundled profile in a separate PR.
**optional** — document as a project-specific choice. **defer** — needs a
threshold or more data. **reject** — no added coverage or the wrong signal.

| ID | Linter | Control pair | Result | Decision |
|---|---|---|---|---|
| LC-01 | `gocyclo` | tangled `Fee` (18) and flat `Setup` (19) | No finding at 30 on either | keep at 30; the edit hook already notes cyclomatic 10 since HEAD |
| LC-02 | `cyclop` | same pair, max 15, package average 10 | Reports both, the flat chain too | reject: a second cyclomatic limit that fails the shape the skills allow |
| LC-03 | `gocognit` | same pair, min 15 | `Fee` 30, `Setup` 18: reports both | defer: a threshold near 20 separates this pair; tests dominate the real findings |
| LC-04 | `nestif` | nested `AllowNested` and flat `AllowFlat` | Reports the nested form and `Fee`, not the flat forms | defer, promising: matches Reduce Nesting; 6 of 7 chi findings sit at the minimum 5 |
| LC-05 | `contextcheck` | `Dropped` and `Passed`, `Detached` with `context.WithoutCancel` | Reports `Dropped` only | optional: 160 findings on pgx, many on cleanup paths that detach on purpose |
| LC-06 | `wastedassign` | overwritten and used assignment | Reports the overwrite; `staticcheck` SA4006 reports it too | reject: duplicates SA4006; the 2 extra pgx findings are redundant zero values |
| LC-07 | `tparallel` | parallel top level with serial subtests, both parallel, both serial | Reports the mixed test only | optional: the skills do not require `t.Parallel` |
| LC-08 | `errchkjson` | `b, _ := json.Marshal(any)` and a checked call | Reports the dropped error; `report-no-exported` repeats SA9005 | optional: evaluate `errcheck` `check-blank` as the broader fix for GO-001 |
| LC-09 | `thelper` | helper with and without `t.Helper()`, begin checks only | Reports the helper without the call | include: enforces go-testing's normative `t.Helper()` first; 2 findings in `evals`, 7 in chi |
| LC-10 | `testableexamples` | example with and without `// Output:` | Reports the example without output | include: go-linting already says such an example proves nothing; no real findings |
| LC-11 | `gocritic` | if-else chain, `x = x + n`, `c := append(a, 1)` | Reports all three; `ifElseChain` repeats `staticcheck` QF1003 | defer to PR 3: enable named checks (`appendAssign`) with Ruleguard, not the default set (53 `singleCaseSwitch` on pgx) |
| LC-12 | `forbidigo` | `fmt.Println` and `fmt.Fprintln(w)` in library code | Reports the print only | optional: a project names its banned calls and scopes out `package main` (36 findings in `hooks/helper`, a command) |
| LC-13 | `ireturn` | constructor that returns the interface and one that returns the concrete type | Reports the interface; `iface` opaque reports it too | reject: duplicates `iface` here and reports every interface return elsewhere (156 on pgx) |
| LC-14 | `interfacebloat` | interface with 11 methods and one with 2 | Reports the wide one | optional: go-interfaces names no method limit |
| LC-15 | `gochecknoglobals` | counter, lookup map, sentinel, compiled regexp | Reports the counter and the map; allows the sentinel and the regexp | optional: cannot tell a read-only table from mutable state |
| LC-16 | `funlen` | 70-line table literal | Reports it | reject: the skills do not split code to meet a line count |
| LC-17 | `maintidx` | same function | No finding | reject as a gate: 14 findings in `evals`, all in tests |
| LC-18 | `dupl` | two 20-line copies | No finding at the default 150 tokens | reject as a gate: misses short copies, reports 31 on pgx |

## Measurements

Each corpus ran the candidate profile once with a warm module cache. The
counts are findings. Peak memory: not measured.

| Corpus | Go lines | Candidate profile | Bundled profile |
|---|---|---|---|
| `evals` module (fixtures and `ab/` excluded from the line count) | 30,608 | 13.0 s | not measured |
| `hooks/helper` module | 4,890 | 4.1 s | not measured |
| `github.com/go-chi/chi/v5` v5.2.3 | 9,313 | 4.6 s | 3.7 s |
| `github.com/jackc/pgx/v5` v5.7.6 | 67,779 | 15.0 s | 6.6 s |

| Linter | `evals` | `hooks/helper` | chi | pgx |
|---|---|---|---|---|
| `contextcheck` | 0 | 0 | 0 | 160 (88 in tests) |
| `cyclop` | 75 | 25 | 6 | 40 |
| `dupl` | 2 | 0 | 3 | 31 |
| `errchkjson` | 4 | 4 | 0 | 0 |
| `forbidigo` | 0 | 36 | 0 | 4 |
| `funlen` | 79 | 14 | 23 | 97 |
| `gochecknoglobals` | 21 | 42 | 39 | 52 |
| `gocognit` | 150 | 30 | 13 | 101 |
| `gocritic` | 16 | 0 | 5 | 92 |
| `interfacebloat` | 0 | 0 | 1 | 1 |
| `ireturn` | 4 | 0 | 7 | 156 |
| `maintidx` | 14 | 0 | 0 | 4 |
| `nestif` | 13 | 0 | 7 | 21 |
| `testableexamples` | 0 | 0 | 0 | 0 |
| `thelper` | 2 | 0 | 7 | 292 |
| `tparallel` | 15 | 2 | 0 | 4 |
| `wastedassign` | 0 | 0 | 0 | 5 |

One linter at a time on pgx, after `golangci-lint cache clean`:
`contextcheck` 3.0 s, `tparallel` 2.2 s, `wastedassign` 1.4 s, `gocritic` 0.9 s.
Every other candidate took 0.6 s or less. `ineffassign`, as a floor, took 0.4 s.

To repeat a corpus row, run this from the corpus root:

```bash
golangci-lint run --config <repo>/evals/fixtures/lintcandidates/.golangci.yml \
  --output.json.path report.json ./...
```

## Corrections to the Plan

The review of the repository found three plan rows that existing tools already cover:

- **GO-006 of the plan (a removed test).** `pre-review.sh --new-from-rev`
  already reports `test-deleted`, `assertions-dropped`, `test-skipped`,
  `suppression-added` and `golden-changed` (GO-059 here). PR 6 must extend
  that `bar` section, not start a second tool.
- **GO-009 of the plan (log and return).** `check-errors.sh` already reports
  `log-and-return` (GO-005 here). PR 4 must compare Tricorder with that script.
- **GO-003 of the plan (complexity).** The edit hook already notes functions
  past cyclomatic 10 since HEAD. A `cyclop` gate adds a third limit (LC-02).

## Next Steps

1. Propose LC-09 (`thelper`) and LC-10 (`testableexamples`) for the bundled
   profile. Update go-testing, go-documentation and `TestBundledLintConfig` in the same PR.
2. Choose a `nestif` threshold (LC-04) after a review of its real findings.
3. Start PR 3 with Ruleguard and the named `gocritic` checks (LC-11).
4. Keep this map current: each later PR must update the rows it changes.
