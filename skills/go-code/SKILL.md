---
name: go-code
description: Use when writing or fixing Go code (a behavior-preserving refactor routes to go-code-refactor), whether or not the task has one obvious topic — it loads the go-* skills the task needs and runs the closing gate. Also use when asked to implement a Go package, function, or handler whose declarations and documentation already exist — write the bodies, fill in a stub, replace panic("not implemented") — even if the request names only the package. Use it too when /go-code modifies another workflow (e.g. /opsx:apply /go-code); as a modifier it selects Go rules, not a change name or path. Use directly for a diagnosed fix.
---

# Go Code Profile

Route Go work to the relevant owners, then close with their verification gate.

## Resource Routing

Load via Skill or read sibling SKILL.md files. Report missing resources.

- `references/NEW-CODE.md` — Read for new implementations and stub bodies only.
- `references/NEW-CODE-EXAMPLES.md` — Worked tables, helpers and rule chains as needed.
- `references/INTENSITY.md` — Read for lite or ultra.
- `references/INCREMENTAL-IMPLEMENTATION.md` — Uncertain dependencies, shared contracts or staged rollout.
- `../go-code-refactor/references/LADDER.md` — Before the first edit unless the session hook supplied the ladder.
- `../go-code-refactor/references/OVER-ENGINEERING.md` — When seeking simpler replacements.

## Workflow

1. **Resolve invocation.** `$go-code <task>` or `/go-code <task>` selects Go
   work. Leading `lite`, `full` or `ultra` sets [restraint](references/INTENSITY.md).
   Only this file loads automatically. In OpenSpec, `/opsx:apply /go-code` or
   `/opsx:apply add-auth /go-code` selects Go rules. The modifier never names
   a change or path. The host owns state, checkpoints and delegation.
2. **Orient.** Load `go-style-core` (idiom card) and, with a shell, `go-linting`
   together. Inspect repository instructions, `go.mod`, neighbors and tests.
   Before changing shared code, trace every caller and check affected
   exports, tests, fixtures and configuration. Separate what must change
   from what must stay unchanged for each caller. Identify a check for
   each distinct contract. Choose the smallest change that satisfies all.
   Without a shell leave go-linting unread, skip commands and trace cases manually.
3. **Load owners before editing.** Use [routing](#route-before-the-first-edit),
   including applicable companions. Load matched skills together. Wait for
   successful results before editing. Add owners as evidence changes.
   New bodies and fixes require `go-testing`. New or changed handlers, RPCs
   and consumers reading client data require `go-security`.
4. **New functions, packages or stubs** — Run the [Security Check](#security-check)
   first. Write [Contract Table](#contract-table) tests in the package before
   production edits. A diagnosed fix skips the table. Write a case failing
   before and passing after. If unreachable explain why, compare alternative evidence
   and state residual uncertainty ([proof](../go-troubleshooting/SKILL.md#fix-and-regression-proof)).
   Restructuring skips both.
5. **Implement within scope.** Follow [Incremental Implementation](#incremental-implementation).
   Every task — new code, a fix, a restructuring — climbs the restraint ladder in [LADDER.md](../go-code-refactor/references/LADDER.md#the-restraint-ladder)
   for every new helper, type, layer, interface, option or import. Fix the root
   cause. For new code apply [Plain Code](#plain-code), count surviving
   [declarations](#declaration-budget) and run the [Delete Pass](#delete-pass)
   after green tests. Restructure [delete-first](../go-code-refactor/SKILL.md#delete-before-you-restructure).
   Preserve behavior, controls, tests and [assertions](../go-testing/SKILL.md#assertions-match-the-repository).
   Add dependencies only on request ([ladder](../go-packages/SKILL.md#dependency-ladder)).
   Ask only about unresolved correctness, scope or permission.
   Expected red tests allow implementation. On unexpected failure preserve
   diagnostics and [investigate](../go-troubleshooting/SKILL.md#investigation-loop).
   Pause dependent work until cleared. Continue independent work and report gaps.
6. **Reader Pass, then verify and report.** Trace the current task's diff
   from entry through callers, decisions, errors and effects in order.
   Keep one-use names for domain boundaries or state and helpers that
   clarify decisions. Inline other wrappers within scope. Rerun cases for
   changed and preserved paths. Change an expected result only when the contract changes
   or independent evidence shows the old expectation was wrong.
   Recheck security on new code and changed trust boundaries. With a shell
   load go-linting if missing and [close](#close-with-the-gate) including
   the contract tests. Credit only verified matching hook receipts.

## Incremental Implementation

Test risky assumptions first. Complete one observable path across layers,
keep it buildable and run focused cases and callers before depending on it.
Only expected pending cases may remain red. A local fix needs no split.
Leave commits to the host.

## Route Before The First Edit

Load applicable companions. Prefer the narrower owner.
A local or unexported name alone needs neither `go-naming` nor `go-documentation`.

| Task touches | Skill | Also load |
|---|---|---|
| errors, wrapping, `errors.Is`/`errors.AsType` | [go-error-handling](../go-error-handling/SKILL.md) | — |
| goroutines, channels, mutexes, races, timers and tickers | [go-concurrency](../go-concurrency/SKILL.md) | [go-context](../go-context/SKILL.md) if anything is cancelled or a context controls worker lifetime |
| `context.Context`, timeouts, cancellation | [go-context](../go-context/SKILL.md) | [go-concurrency](../go-concurrency/SKILL.md) if goroutines are started |
| tests, table-driven cases, `synctest`, `httptest` stubs and recorders | [go-testing](../go-testing/SKILL.md) | — |
| API naming changes or a naming question | [go-naming](../go-naming/SKILL.md) | — |
| new or changed exported API, doc comments | [go-documentation](../go-documentation/SKILL.md) | [go-naming](../go-naming/SKILL.md) if API names change; [go-functions](../go-functions/SKILL.md#changing-an-exported-api) if an existing exported signature, interface, or struct changes |
| interfaces, embedding, test doubles, pointer vs value receivers | [go-interfaces](../go-interfaces/SKILL.md) | — |
| function API design, constructor configuration, ordering, signatures, `Printf` helpers | [go-functions](../go-functions/SKILL.md) | — |
| slices, maps, arrays, sets | [go-data-structures](../go-data-structures/SKILL.md) | — |
| declaration, enum, initialization, loop/switch, or statement scoping decisions | [go-style-core references](../go-style-core/SKILL.md#resource-routing) | — |
| type parameters, constraints, generic methods | [go-generics](../go-generics/SKILL.md) | — |
| `slog`, log levels, request-scoped fields, metrics and trace correlation | [go-logging](../go-logging/SKILL.md) | [go-security](../go-security/SKILL.md) if a secret or PII could reach a log line |
| panic/recover and `Must` helpers, a deferred closure or a written file's `Close`, boundary copies, mutable globals, nil/aliasing/overflow traps, `time.Time`/`Duration` values | [go-defensive](../go-defensive/SKILL.md) | — |
| a cache, hot paths, allocations, benchmarks | [go-performance](../go-performance/SKILL.md) | [go-troubleshooting](../go-troubleshooting/SKILL.md) if the cause of slowness is unknown |
| package layout, imports, dependencies and their APIs, `go.mod`, `go.sum`, `go.work`; CLI entry point, flags, `main`/`run` | [go-packages](../go-packages/SKILL.md) | — |
| restructuring or deleting code while preserving behavior (use go-code for behavior changes) | [go-code-refactor](../go-code-refactor/SKILL.md) | — |
| linter config, CI checks | [go-linting](../go-linting/SKILL.md) | — |
| Production HTTP handlers, routing, middleware, servers and clients, or gRPC services and clients (exclude test scaffolding) | [go-http](../go-http/SKILL.md) ([GRPC.md](../go-http/references/GRPC.md) for gRPC) | [go-security](../go-security/SKILL.md) for new or changed entry points or when input reaches a file, shell, URL, or template |
| SQL queries, transactions, repositories, migrations | [go-database](../go-database/SKILL.md) | [go-security](../go-security/SKILL.md) if a request value picks a row by ID or names a column, table, or sort order |
| untrusted input crossing a trust boundary, authentication, authorization, tenant or owner scoping, sensitive data, secrets, tokens, TLS, cookies | [go-security](../go-security/SKILL.md) | [go-defensive](../go-defensive/SKILL.md) |
| retries, idempotency, circuit breakers, overload, backpressure, fallback | [go-resilience](../go-resilience/SKILL.md) | [go-error-handling](../go-error-handling/SKILL.md) if error classification or wrapping changes, plus the HTTP, SQL, context, or concurrency owner when its mechanics change |
| ticket, wrong result, environment regression, panic, hang, leak, flaky test; cause unknown | [go-troubleshooting](../go-troubleshooting/SKILL.md) | the owner of the mechanism once found |
| JSON and other wire formats, struct tags | [go-http](../go-http/SKILL.md) ([JSON-V2.md](../go-http/references/JSON-V2.md)) | [go-defensive](../go-defensive/SKILL.md) (tags) |
| a list of findings from a review or audit | the rows the findings name | per area, not per task |

## Security Check

Trace changed entry points reading client data or returning stored data,
or code that sends or shows one person's data to others: mail,
notifications, exports, shared caches. Include those behind changed
controls or operations. Before editing,
cover allowed and denied cases through each affected path.

- Bind principal and tenant to checked identities. Decode only fields writable
  for this action and state. Exclude IDs, roles and ownership set by the server.
- Bound lists, exports, goroutines and messages ([limits](../go-security/references/RESOURCES.md)).
- Enforce state and membership at write time via predicates or locks
  ([transactions](../go-database/SKILL.md#transactions)).
- Exclude secrets and internal fields from responses, errors and logs.

Apply [go-security's implementation checks](../go-security/references/REVIEW.md#check-an-implementation)
before editing and on the final diff; report on step 6's `security:` line.

## Close With The Gate

Select scope with [go-linting](../go-linting/SKILL.md#verification-gate). A repository gate
replaces the defaults. Bundled scripts add evidence the gate lacks.

- Error handling: `bash <installed-skill-dir>/../go-error-handling/scripts/check-errors.sh ./...`.
- Work a request sizes: `bash <installed-skill-dir>/../go-security/scripts/check-bounds.sh ./...`.
- Exported API documentation: `bash <installed-skill-dir>/../go-documentation/scripts/check-docs.sh --limit 30 <path the task touched>`.
- Before submitting: [go-code-review](../go-code-review/SKILL.md).

Run from the project. Substitute this file’s directory for `<installed-skill-dir>`
and use `bash` since installation can drop the executable bit.

Run routine checks inline. The report carries only results observed for the
current diff and scope, each as `pass`, `fail`, `unavailable (reason)`, or
`skipped (reason)` per go-linting.
Name the test file and result, not each case. New code always carries the
`security:` line: the control and its case, or `no trust boundary changed`.

Report surviving package-level declarations with their callers and reasons.
State remaining gaps briefly.

## Writing New Code

Start at the required entry point and its callers. Implement the documented
success and failure paths within the existing API; design a new API only when
the task calls for one. A stub's `panic("not implemented")` is missing
behavior, not a refactor contract: replace it and satisfy the acceptance
tests.

### Contract Table

Use [contract cases](references/NEW-CODE.md#contract-table) before implementation.
Use a table for cases sharing setup and assertions. Keep unlike cases separate.

### Plain Code

Follow [plain code](references/NEW-CODE.md#plain-code) for new bodies.

### Delete Pass

Apply the [delete pass](references/NEW-CODE.md#delete-pass) after tests pass.

### Declaration Budget

Before adding an abstraction, identify the need it serves. Use the
[owner](#route-before-the-first-edit) for each decision and check surviving
[declarations](references/NEW-CODE.md#declaration-budget).

| Proposed addition | What justifies it today? |
|---|---|
| Interface or wrapper | Which consumer needs the contract or extra behavior? |
| Factory or functional option | Which construction choice or setting varies? |
| Type parameter | Which types share an algorithm? |
| Goroutine | What work can overlap, and who stops it? |
| Cache | Which measured cost or explicit requirement calls for it? |
| Package | Which responsibility needs a separate boundary? |
| Dependency | What do existing code and the standard library lack? |

### Business Rules

Use the [business rule chain](references/NEW-CODE.md#business-rules) for dependent decisions.

## Related Skills

- Every owner in [Route Before The First Edit](#route-before-the-first-edit).
- [go-style-core](../go-style-core/SKILL.md): house style and reporting guidance.
- [go-linting](../go-linting/SKILL.md): the closing gate.
- [go-code-review](../go-code-review/SKILL.md): the checklist before submitting.
