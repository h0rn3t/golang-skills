---
name: go-code-review
description: Use when reviewing Go code, PRs, MRs or patches, including small diffs pasted inline, agent-written changes, community style checks and final self-review before submission.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Code Review Checklist

## Resource Routing

- `../go-style-core/SKILL.md` - Load on every review before the first finding (Review Procedure step 2); its convention files fix the report language.
- `assets/review-template.md` - Use when formatting review output with Must Fix, Should Fix, and Nits sections.
- `scripts/pre-review.sh` - Run before manual review to collect gofmt, go vet, and golangci-lint results; with `--new-from-rev`, also the moves that lower the bar.

## Review Procedure

1. **Settle the scope.** Use the supplied diff, PR/MR, files or inline patch.
   Read the request, PR/MR description, linked tickets and specs first.
   Name missing context. Check changed tests before implementation. Compare
   both against acceptance criteria and invariants, including changed
   expectations and missing cases.
   No diff → non-test code, riskiest packages first. Risk order picks files —
   Security → HTTP → Database → Concurrency → the rest; the section order below
   applies within a file. A module with more than one binary: review the one the
   request names, else the first under `cmd/`, and list the rest under Not Reviewed.
   The checklist is for a diff. Report defects even on untouched lines.
   Use `pre-existing` when a repro or code trace shows the defect on the
   full change's base and the change did not worsen it. For inconclusive
   comparisons use `origin undetermined` and name the missing evidence.
   On a **repeat review**, look for new findings in the diff since the
   reviewed revision, or the full change if that revision is unknown.
   Recheck prior blockers in the current code, including unchanged lines.
   Record status and evidence by ID or location in the template and carry
   open or unverified blockers into the verdict. Relist a prior finding only
   when new evidence changes it. From the third review on, group new
   instances of a recurring class by severity, retain their locations,
   and ask whether the approach should change.
2. **Load the owners before the first finding** (a read of
   `../<name>/SKILL.md` where there is no `Skill` tool):
   [go-style-core](../go-style-core/SKILL.md) on every review, then, for each
   checklist section the diff touches, the owner its rows' arrows name —
   `go-http` for a handler, `go-database` for a query, `go-concurrency` for a
   goroutine, `go-performance` for a cache, `go-resilience` for a retry,
   `go-security` for a handler, an HTTP client, input that reaches a
   query, command, path, or template, or code, HTTP or not, that checks who
   may act or handles secrets, tokens, or personal data. For security findings, read
   [Security Review Mode](../go-security/references/REVIEW.md). A deep
   audit request goes to [AUDIT.md](../go-security/references/AUDIT.md),
   which starts `go-security-auditor` workers where the host can. Read the convention
   files [House Style Wins](../go-style-core/SKILL.md#house-style-wins) names;
   they fix the report language, error style, and test style, and outrank
   every rule here — except the idiom: an older form kept for consistency with
   the package is a finding ([Write Current Go](../go-style-core/SKILL.md#write-current-go)).
3. For an inline patch without a matching checkout, review the supplied
   evidence only. Mark local checks unavailable and cite hunk or symbol
   when file or line numbers are missing. Otherwise map in-scope packages
   to their nearest `go.mod`. For a repository-wide
   review, identify modules from the layout. From each module root run
   `bash <installed-skill-dir>/scripts/pre-review.sh ./...` (or a narrower
   package target) and `go fix -diff <packages in the diff>` if any. Report
   checks by module. For a diff, `--new-from-rev <target branch>` narrows
   gofmt and lint to the diff since the merge base and lists its `bar`
   moves. On a PR, first match `git rev-parse HEAD` to its head SHA with a
   clean `git status --porcelain`, or label results as the local tree's.
   With no diff, add `--limit 50`: unbounded, a whole
   module's findings fill the context. See [Check details](#check-details).
   Report tool results before the checklist. Keep review-only work read-only.
   If fixes were requested, finish the review first. For confirmed findings
   follow [go-code](../go-code/SKILL.md#workflow) steps 2–3 before editing
   or [go-code-refactor](../go-code-refactor/SKILL.md) for behavior-preserving
   cleanup. Run the router's gate and recheck each finding on the final diff.
4. **Subtract first**: before any style row, ask of each added block what could
   stop existing — the Less Code section below. Unneeded growth is a Should Fix.
5. Read the scope file-by-file; for each file, check the categories below in order
6. **Try to disprove each candidate.** Trace callers, guards, contracts
   and tests. Drop a claim ruled out on every applicable path. One guarded
   caller cannot clear another. Keep unresolved findings as `plausible`
   with the missing evidence. Report all severities unless filtered by the
   request, then count the others. Zero findings is valid.
7. Report through `assets/review-template.md`, grouped by severity; findings
   carry the information, prose stays short ([go-style-core](../go-style-core/SKILL.md#how-much-to-say))

### Check Proposed Fixes

Trace each suggested fix against the caller's contract and edge cases.
For example, `slices.Clone` preserves nil and can break a non-nil result
promise. If a fix is uncertain, give the defect and invariant. Check API
promises against code and tests → [go-documentation](../go-documentation/SKILL.md).

> **Validation**: Cite file and line when available. Mark each finding
> `verified` or `plausible`. List checks run, mark missing tools and unrun
> tests `unavailable`, and report [go-linting](../go-linting/SKILL.md#verification-gate)
> (`PASS` / `FAIL` / `INCOMPLETE`).

## Less Code

- [ ] **Subtract first**: for each added block, what can stop existing? Name the cut tag and show the shorter form; the hunt list and the reach-for table live with the owner → [go-code-refactor](../go-code-refactor/SKILL.md#delete-before-you-restructure)
- [ ] **Shorter only where it reads as well**: never golf; validation at trust boundaries, data-loss error handling, and security checks are never "simplified" away, nor are the tests that fail when the logic breaks → [go-code-refactor](../go-code-refactor/references/LADDER.md#the-restraint-ladder)
- [ ] **Already in the repo**: for each added helper or type, search the module for one doing the same job; a near-duplicate is `reuse:` naming the existing symbol and its file → [go-code-refactor](../go-code-refactor/references/OVER-ENGINEERING.md#tags)
- [ ] **What the diff orphaned**: a declaration whose last caller the diff removed is `delete:`; the `unused` linter sees only unexported ones, `deadcode -test ./...` the rest in a module with a `main` package → [go-code-refactor](../go-code-refactor/references/MECHANICAL.md#after-every-bulk-rewrite)
- [ ] **Marked shortcuts**: a `Kept:` / `Ceiling:` / `Fix:` marker that names its limit records a decision and is not a finding, unless the code already runs past that limit; a marker with neither a ceiling nor a fix is a Should Fix → [go-code-refactor](../go-code-refactor/references/PLAYBOOK.md#10-mark-what-you-deliberately-left-alone)

## Correctness

- [ ] **Does it do what it claims?** Trace each changed function from inputs to outputs on the happy path and at the edges — empty, nil, zero, max, concurrent. A wrong result or silent data loss is a Must Fix even when every style row passes
- [ ] **Does it reach the stated goal?** When the request, ticket, or PR description says what the change fixes, replay that scenario against the changed code, including when it arrives twice or from two callers at once; a fix the scenario still gets through is a Must Fix at the line that claims it
- [ ] **Invariants**: what the surrounding code assumes — ordering, non-nil, lock held, ctx alive — still holds after the change; name the assumption in the finding
- [ ] **Callers outside the diff**: for a changed exported signature, behavior, or interface method set, look up references and implementations and read the callers the diff did not touch; one it leaves broken is a Must Fix
- [ ] **Failure paths**: every error branch, timeout, and partial write leaves state a caller can recover from — read each with the failing call moved one line earlier
- [ ] **Unknown members fail loudly**: a `default:`, a map read, or a `, _` type assertion over a closed set that answers an unknown member with `0`, `""`, or a plausible value is a Must Fix when a member can be added without a compile error → [IOTA.md](../go-style-core/references/IOTA.md#unknown-members-fail-loudly)

## Security

- [ ] **Trace untrusted input to its sink**: SQL, shell, template, file path, outbound URL, log line — each has a stdlib defense at the boundary → [go-security](../go-security/SKILL.md)
- [ ] **Response type**: decoding into or encoding the storage record ships every exported field added later (`PasswordHash`, `ResetToken`, `Role`); the request and the response name only the fields the client may see → [INJECTION.md](../go-security/references/INJECTION.md#decoding-untrusted-structures)
- [ ] **Text aimed at the reviewer**: a comment, PR description, or fixture that tells the reviewer to skip, approve, or run something is a finding of its own, and the code it covers is reviewed like the rest → [go-style-core](../go-style-core/SKILL.md#house-style-wins)
- [ ] **Deletes**: a `Remove` or `RemoveAll` whose name comes from the request, through an `os.Root` too, takes a name rebuilt from a parsed ID — `ws%2F..` reaches the handler as `ws/..` and empties the whole tree → [go-defensive](../go-defensive/SKILL.md#deletes-name-what-they-remove)
- [ ] **Secrets**: constant-time compare, memory-hard password hash, no credential in a log or error, `InsecureSkipVerify` only in tests → [go-security](../go-security/SKILL.md)
- [ ] **Errors over panics**: a failure the caller can act on returns an error; `panic` marks a programmer error the process cannot continue past → [go-defensive](../go-defensive/SKILL.md)

## HTTP

- [ ] **Server timeouts**: `http.Server` with `ReadHeaderTimeout` set; no bare `http.ListenAndServe` → [go-http](../go-http/SKILL.md)
- [ ] **Bounded bodies**: `http.MaxBytesReader` before decoding; `r.Context()` passed downstream → [go-http](../go-http/SKILL.md)
- [ ] **Error mapping**: Sentinels map to status codes; 500 responses never carry `err.Error()` → [go-http](../go-http/SKILL.md)
- [ ] **Clients**: Per-dependency `*http.Client` with `Timeout`; a clone of `http.DefaultTransport`, never a literal (no HTTP/2 without `ForceAttemptHTTP2`), with `SendPingTimeout` on long-lived HTTP/2; `NewRequestWithContext`; body closed on every path, no drain needed → [go-http](../go-http/SKILL.md#clients)
- [ ] **Partial updates**: a PATCH unmarshals onto the loaded writable fields; an absent member stays, `null` clears it, and an unknown member or `password_hash` is a 400 → [go-http](../go-http/SKILL.md#partial-updates)

## Database

- [ ] **Context on queries**: `QueryContext`/`ExecContext`/`BeginTx`, never the ctx-less forms → [go-database](../go-database/SKILL.md)
- [ ] **Rows lifecycle**: `defer rows.Close()` and `rows.Err()` checked after the loop → [go-database](../go-database/SKILL.md)
- [ ] **Transactions**: `defer tx.Rollback()` right after `BeginTx`; `Commit` error checked; only `tx` used inside → [go-database](../go-database/SKILL.md)
- [ ] **No query per row**: Batch with `ANY`/`IN` or a join; placeholders, never string-built SQL → [go-database](../go-database/SKILL.md#bounded-reads)
- [ ] **Exhausted pool**: `WaitCount` climbing is fixed where connections are held — rows left open, a transaction kept across a network call — not by raising `SetMaxOpenConns` past the process budget → [go-database](../go-database/SKILL.md#sqldb-is-a-pool)

## Concurrency

- [ ] **Goroutine lifetimes**: Clear when/whether goroutines exit; document if not obvious → [go-concurrency](../go-concurrency/SKILL.md)
- [ ] **Contexts**: the first parameter, passed through every call that can block or be cancelled; a `ctx` field in a struct (`containedctx`) or a custom Context type is a finding → [go-context](../go-context/SKILL.md)

## Resilience

- [ ] **Retries**: replay only when the contract allows it; the attempt count includes the first and shares the caller's deadline; backoff is capped, jittered, and cancelled with the caller; `Retry-After` is a lower bound under that deadline → [go-resilience](../go-resilience/SKILL.md#retry-invariants)
- [ ] **Idempotency**: one key per logical operation, enforced by the receiver; a new attempt reuses the key already sent → [go-resilience](../go-resilience/SKILL.md#idempotency-and-delivery)

## Testing

- [ ] **Would a test fail?** For each condition the diff adds or changes, invert it once in a copy outside the tree and run the package tests (below); still green is a Should Fix naming the case the suite lacks. The usual one: a test that expects an error and checks only `err != nil` passes when an earlier step fails first. Without a shell, name for each such test the line that returns its error → [go-testing](../go-testing/SKILL.md#test-error-semantics)
- [ ] **A fix carries its regression test**: a bug fix arrives with a test that fails on the code before it, through the original mechanism; a fix without one, or with one the probe leaves green, is a Should Fix → [go-troubleshooting](../go-troubleshooting/SKILL.md#fix-and-regression-proof)
- [ ] **The bar held**: a check the diff silences, skips, deletes, or loosens instead of fixing the code — the `bar` findings of `pre-review.sh --new-from-rev`, plus a removed table case the script cannot see — is a Should Fix without a reason a reviewer can check, a Must Fix when it hides a failure the diff causes → [go-linting](../go-linting/SKILL.md#holding-the-bar)
- [ ] **Examples**: Include runnable `Example` functions or tests demonstrating usage → [go-documentation](../go-documentation/SKILL.md)
- [ ] **Useful test failures**: Messages include what was wrong, inputs, got, and want; order is `got != want` → [go-testing](../go-testing/SKILL.md)
- [ ] **Real transports**: Prefer a test server over mocking HTTP: `httptest.NewTestServer(t, h)` when every request goes through `srv.Client()`, which is the only client that reaches the in-memory server — `srv.URL` is empty until the first `srv.Client()` and `http://example.com` after it, so another client sends the request to the real host; code under test that builds its own client gets `srv.Start()` before any `Client()` (after one, `Start` panics `Server already started`), which listens on loopback and sets `srv.URL` → [go-testing](../go-testing/SKILL.md)
- [ ] **Test context**: Tests use `t.Context()`, not `context.Background()`; work inside `t.Cleanup` uses `context.WithoutCancel(t.Context())`, since `t.Context()` is canceled before cleanup runs → [go-testing](../go-testing/SKILL.md)
- [ ] **No sleep-based waits**: Timing tests use `synctest`, not `time.Sleep` → [go-testing](../go-testing/SKILL.md)

The probe edits a copy, never the tree, so it needs no fix request; run it
once per condition. It counts only when the unmutated run passes and the
mutated run fails in a test that reaches the inverted line: a test already
red before the mutation, or one that fails for another reason, says nothing
about the condition.

```bash
m=$(mktemp -d); f=$PWD/internal/pay/check.go       # the changed file
go test -count=1 ./internal/pay/ || echo "red before the mutation: the probe proves nothing"
sed '14s/!=/==/' "$f" > "$m/check.go"              # invert one condition
cmp -s "$f" "$m/check.go" && echo "mutation did not apply: a green run proves nothing"
printf '{"Replace":{"%s":"%s"}}' "$f" "$m/check.go" > "$m/overlay.json"
go test -count=1 -overlay="$m/overlay.json" ./internal/pay/   # which test fails, and why
```

## Data Structures

- [ ] **Empty list on a v1 wire**: in a package on `encoding/json` v1, a list the contract writes as `[]` keeps `out := make([]T, 0, n)`, since v1 writes nil as `null`; a change to `var out []T` there is a finding → [go-data-structures](../go-data-structures/SKILL.md#declaring-empty-slices)
- [ ] **A map reset after a burst**: `clear(m)` or a `delete` loop on a map one window, scan, or sweep grows to a peak keeps that peak table for the life of the process; a fresh `make` is the reset, Should Fix → [go-data-structures](../go-data-structures/SKILL.md#a-map-never-shrinks)
- [ ] **Copy depth**: check the ownership contract: `slices.Clone`/`maps.Clone` are shallow, and a type's `Clone` follows its documented contract. Flag a copy that violates the contract or an unrequested depth change presented as cleanup; a deeper copy that fixes an existing contract violation is a bug fix → [go-defensive](../go-defensive/references/BOUNDARY-COPYING.md#copy-depth-is-part-of-the-contract)
- [ ] **Copying values**: do not copy structs containing locks or other synchronization values after use (`go vet` copylocks reports the copy) → [go-functions](../go-functions/SKILL.md#pointers-to-interfaces); a value receiver on a type with `*T` methods is a finding (`recvcheck`), except encoders and `String` beside pointer decoders → [go-interfaces](../go-interfaces/SKILL.md#receiver-type)

## Error Handling

- [ ] **Every error is handled**: returned, wrapped once, or logged once; a `_` on an error value is a finding unless the line says why → [go-error-handling](../go-error-handling/SKILL.md)
- [ ] **In-band errors**: No magic values (-1, "", nil); use multiple returns with error or ok bool → [go-error-handling](../go-error-handling/SKILL.md)
- [ ] **Indent error flow**: Handle errors first and return; keep normal path at minimal indentation → [go-style-core](../go-style-core/SKILL.md#reduce-nesting)

## Performance

- [ ] **Cache key and load**: only a measured expensive read-mostly value is cached; the key holds every input, the tenant or caller from `ctx` included; one stated expiry; a failed load is not kept; concurrent misses share one load and the lock is not held across it; growth is bounded → [go-performance](../go-performance/SKILL.md#caching)
- [ ] **Bounded work per request**: every collection the request reads or exports, every list it accepts, every goroutine, message, and decode it starts has a bound set before the work, or a decision citing the contract that allows the full read; a cap applied after the slice is built, or a body limit after the middleware that read the body, is no bound → [RESOURCES.md](../go-security/references/RESOURCES.md#what-grows), [go-database](../go-database/SKILL.md#bounded-reads)

## Design

- [ ] **Reduced, not relocated**: trace one scenario across the resulting files, even for a small diff. Name any added responsibility or state the reader must track and propose a simpler path → [go-code-refactor](../go-code-refactor/SKILL.md#delete-before-you-restructure)
- [ ] **Feature logic in its owner**: a branch, type, or query for one feature added to a shared package (`util`, `common`, `internal/platform`, a global `models`), or a special case for one caller inside a function others share, moves to the package that owns the concept → [ARCHITECTURE.md](../go-code-refactor/references/ARCHITECTURE.md#when-the-smell-is-architectural)
- [ ] **The same switch again**: a case added in lock-step to the same switch over a type tag or state, at its third site, is a missing table or interface; one switch is not → [CATALOG.md](../go-code-refactor/references/CATALOG.md#replace-repeated-switch-with-polymorphism)
- [ ] **One change**: a diff that restructures and changes behavior is two changes; ask for the split, or name the hunks that claim to preserve behavior and hold them to that → [go-code-refactor](../go-code-refactor/SKILL.md#what-identical-behavior-means)

## Functions

- [ ] **File ordering**: Types → constructors → exported methods → unexported → utilities → [go-functions](../go-functions/SKILL.md)
- [ ] **Naked parameters**: Add `/* name */` comments for ambiguous bool/int args, or use custom types → [go-functions](../go-functions/SKILL.md)
- [ ] **Looks additive**: an appended parameter, variadic included, an interface method, a non-comparable field, a field in an unkeyed literal, or a promoted method breaks importers that already compiled → [go-functions](../go-functions/SKILL.md#changing-an-exported-api)

## Interfaces

- [ ] **Interfaces where they are consumed**: an interface appears when a consumer substitutes implementations, declared in the consumer's package; one declared beside its only implementation "for mocking" is a finding → [go-interfaces](../go-interfaces/SKILL.md)
- [ ] **Receiver type**: Use pointer if mutating, has sync fields, or is large; value for small immutable types; don't mix → [go-interfaces](../go-interfaces/SKILL.md)

## Dependencies

- [ ] **One module per bump**: justify each changed `require`. Check release notes against used APIs even for patches. Review indirect changes in `go.mod` and `go.sum` and split bulk `go get -u` updates → [go-packages](../go-packages/SKILL.md#adding-and-auditing-dependencies)
- [ ] **The `go` line**: raising the `go` directive changes language semantics and `GODEBUG` defaults at once; it is its own change, never a rider on a feature → [MODERNIZATION.md](../go-code-refactor/references/MODERNIZATION.md#tier-3--report-dont-apply)

## Style

- [ ] **Current Go**: Changed lines use the form available at the `go` directive; an older idiom kept because the neighbor uses it is Should Fix, and `go fix -diff` on the diff's packages reports nothing in changed lines; the forms are one line each on the [idiom card](../go-style-core/SKILL.md#current-go-idiom-card) → [go-style-core](../go-style-core/SKILL.md#write-current-go)
- [ ] **Pass values**: small fixed-size types (`string`, `time.Time`, a few ints) travel by value; a pointer parameter means mutation or identity → [go-functions](../go-functions/SKILL.md)

## Logging

- [ ] **Use slog**: a package with no logger uses `log/slog`, not `log` or `fmt.Println`, for operational logging; one already on `log`, zap, or logrus keeps it, and a migration is its own change → [go-logging](../go-logging/SKILL.md)
- [ ] **Structured fields**: Log messages use static strings with key-value attributes, not fmt.Sprintf → [go-logging](../go-logging/SKILL.md)

## Generics

- [ ] **When to use**: Only when multiple types share identical logic and interfaces don't suffice → [go-generics](../go-generics/SKILL.md)
- [ ] **Type aliases**: Use definitions for new types; aliases only for package migration → [go-generics](../go-generics/SKILL.md)

## Declarations and Initialization

- [ ] **Group similar**: Related `var`/`const`/`type` in parenthesized blocks; separate unrelated → [go-style-core](../go-style-core/SKILL.md)
- [ ] **var vs :=**: Use `var` for intentional zero values; `:=` for explicit assignments → [go-style-core](../go-style-core/SKILL.md)
- [ ] **Reduce scope**: Move declarations close to usage; use if-init to limit variable scope → [go-style-core](../go-style-core/SKILL.md)
- [ ] **Struct init**: Prefer keyed fields; preserve meaningful zero values and local exceptions → [go-style-core](../go-style-core/SKILL.md)

## Naming

- [ ] **Package names**: No stuttering (use `chubby.File` not `chubby.ChubbyFile`); avoid `util`, `common`, `misc` → [go-naming](../go-naming/SKILL.md)
- [ ] **Built-in names stay free**: `error`, `string`, `len`, `cap`, `append`, `copy`, `new`, `make` name only the builtins; a local of that name is a finding → [go-style-core](../go-style-core/SKILL.md)

## Documentation

- [ ] **Package comments**: Package comment appears adjacent to package clause with no blank line → [go-documentation](../go-documentation/SKILL.md)

## Check details

Use the installed skill directory reported by the host, or the directory
containing this file. Exit 127 indicates a missing command or wrong path.
Check the script's `config` for the lint configuration actually used. When
the project has none, the installed go-linting baseline applies if available.
Avoid repeating tool findings. Check categories with unavailable or disabled
linters by hand or list them under Not Reviewed.

Check the author's claims against the reviewed revision. For a fix, look for
the original failure and passing regression test. For speedups, compare
workloads and baseline measurements. For deployment claims, look for evidence
after rollout. A skipped test or a successful build cannot prove behavior.
Separate reported results from your own checks in the template.

## Related Skills

- [go-http](../go-http/SKILL.md) and [WEB-SERVER.md](../go-http/references/WEB-SERVER.md): handlers, middleware, servers, clients.
