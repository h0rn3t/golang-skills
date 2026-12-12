---
name: go-code
description: Use when writing or fixing Go code (a behavior-preserving refactor routes to go-code-refactor), whether or not the task has one obvious topic — it loads the go-* skills the task needs and runs the closing gate. Also use when asked to implement a Go package, function, or handler whose declarations and documentation already exist — write the bodies, fill in a stub, replace panic("not implemented") — even if the request names only the package. Use it too when /go-code modifies another workflow (e.g. /opsx:apply /go-code); as a modifier it selects Go rules, not a change name or path. Use directly for a diagnosed fix.
---

# Go Code Profile

Route Go work to the relevant owners, then close with their verification gate.

## Resource Routing

- `references/NEW-CODE.md` — Read for new implementations and stub bodies only.
Run scripts from the target project. Load skills via `Skill` or read `../<name>/SKILL.md` into context. Report missing resources.

- `../go-style-core/SKILL.md` — Load on every task (step 2); it carries the idiom card, and its references are read only for a decision the task requires.
- `../go-linting/SKILL.md` — With a shell, load alongside go-style-core at step 2; its gate and receipt verifier close step 6.
- `../go-security/SKILL.md` — Load before a security-sensitive edit. Use `../go-security/references/REVIEW.md` for the [Security Check](#security-check) on a changed trust boundary.
- `references/INTENSITY.md` — Read when the prompt carries `lite` or `ultra` (`/go-code ultra <task>`, `ultra mode`): what each level changes.
- `references/INCREMENTAL-IMPLEMENTATION.md` — Read for uncertain dependencies, shared contracts or staged rollouts.
- `references/NEW-CODE-EXAMPLES.md` — Read for examples of Contract Tables, Plain Code bodies, budgeted helpers, and business-rule chains.
- `../go-code-refactor/references/LADDER.md` — Read before the first edit on every task, unless `## The Restraint Ladder` is already in context (the plugin's session-start hook prints it): step 5 climbs it for each added entity.
- `../go-code-refactor/references/OVER-ENGINEERING.md` — Read its replacement table only when seeking a simpler existing API.

## Workflow

1. **Resolve invocation.** `$go-code <task>` or `/go-code <task>` selects Go
   work. Leading `lite`, `full` or `ultra` sets [restraint](references/INTENSITY.md).
   Only this file loads automatically. As a modifier (`/opsx:apply add-auth /go-code`)
   it never names a change or path. The host owns state, checkpoints and delegation.
2. **Load `go-style-core` and read the code.** With a shell, load `go-linting`
   in the same initial Skill message. `go-style-core` carries the
   idiom card. Then inspect repository instructions, `go.mod` (its `go`
   directive sets the idiom), neighboring code and tests. Without a shell
   tool, skip commands at step 6 and leave `go-linting` unread. A new function,
   package, or stub body makes step 4 apply. A fix skips the table but adds
   one case that fails before and passes after. If the mechanism cannot be reached, explain why and give alternative evidence
   ([go-troubleshooting](../go-troubleshooting/SKILL.md#fix-and-regression-proof)),
   so `go-testing` is loaded for it too; a restructuring skips both.
3. **Load the owners before the first edit.** Match the task against
   [Route Before The First Edit](#route-before-the-first-edit) and load each
   matched owner plus every `Also load` entry whose condition holds, all in
   one message. When step 4 applies or the task is a fix, `go-testing` is one of them.
   A new or changed handler, RPC method, or consumer that reads a request
   body, parameter, or message loads `go-security` in that message too. Select by the decisions being changed: a routine local
   variable or `if` triggers no owner. No edit before every selected skill is
   in context; add owners when new evidence requires them. Wait for successful
   Skill results before the edit message; do not dispatch loads and edits together.
4. **Write the Contract Table, for new code only.** Turn the documentation
   and the request into the test file the [Contract Table](#contract-table)
   describes before the first production edit: a case written after the body
   checks only what the body already does. When the [Security Check](#security-check)
   finds an affected boundary, its cases go in this table.
5. **Implement the authorized scope.** Follow
   [Incremental Implementation](#incremental-implementation). Every task — new code, a fix,
   a restructuring — climbs the restraint ladder in [LADDER.md](../go-code-refactor/references/LADDER.md#the-restraint-ladder)
   before each new helper, type, layer, interface, option or import. Fix the
   root cause it identifies. For new code follow [Plain Code](#plain-code),
   count surviving package declarations in the [Declaration Budget](#declaration-budget)
   and run the [Delete Pass](#delete-pass) once all cases pass. Restructure
   [delete-first](../go-code-refactor/SKILL.md#delete-before-you-restructure).
   Preserve required behavior, validation, security controls, meaningful tests
   and [assertion style](../go-testing/SKILL.md#assertions-match-the-repository).
   Add dependencies only on request. Follow [go-packages](../go-packages/SKILL.md#dependency-ladder)
   for module changes. Resolve routine choices. Ask only when missing information
   changes correctness, scope or authorization.
   On unexpected failure, pause dependent steps. Keep independent work moving.
   Continue test-first work when a new case fails for the expected reason.
   Preserve the first failure and [investigate](../go-troubleshooting/SKILL.md#investigation-loop)
   before editing further on that path. Resume once a verified correction
   clears the failure or evidence shows it cannot affect the next step.
   Report any remaining failed check.
6. **Reader Pass, then verify and report.** Start with the current task's diff
   and keep simplifications within the authorized scope. Read surrounding
   code and callers as needed to check contracts and the order of effects.
   Trace the entry point to its result or side effects. Make the main
   decision, state transitions, error exits, and write order easy to find.
   Keep a one-use name only when it exposes a domain boundary or state, and a
   helper only when it hides detail that obscures the caller's decision.
   Inline any other wrapper and rerun the cases. Before the gate, run the
   [Security Check](#security-check) for new code and any change to a trust
   boundary.
   With a shell, use `go-linting`. If absent, load it with the namespaced
   `Skill` tool or read its `SKILL.md`. Select the gate scope and run the
   Contract Table file with that gate.
   Hook receipts count only as [go-linting](../go-linting/SKILL.md#verification-gate)
   verifies them. Without a shell, read each case against its code path.
   Use the [closing report](#close-with-the-gate) and [report length](../go-style-core/SKILL.md#how-much-to-say).

## Incremental Implementation

Test assumptions that could invalidate the design before relying on them. For multiple
behaviors, complete one observable path across layers at a time. With a
shell, run focused cases for that path and affected callers before building
on it. Keep completed paths buildable. Only expected failures of pending
cases may remain from this change. A local fix needs no artificial split.
Leave commits to the host and the final gate to step 6.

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

An entry point the task adds or changes that reads client input or returns
stored data is a trust boundary; a changed control (middleware, a tenant
filter, a path or URL check, a fix) or protected operation changes every
entry point behind it. Before the Contract Table, answer each with allowed and
denied cases through those entry points:

- **Who may act?** The operation uses the principal and tenant the check saw,
  not ones the input names.
- **What may the input set?** Decode into the client-writable fields of this
  action and state, never the stored record: its `Role`, `ID`, or owner field
  is set by any sender.
- **What can the input cost?** Each list it reads, exports, or sends, and each
  goroutine and message it starts, is bounded
  ([RESOURCES.md](../go-security/references/RESOURCES.md)).
- **Does the precondition hold at the write?** State, membership, an active
  account: in the write's `WHERE` or a locked row
  ([go-database](../go-database/SKILL.md#transactions)).
- **What does the answer expose?** No hash, token, or internal field in the
  response, error body, or log line.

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

```text
<what the change does, in one sentence>
checks: gofmt pass · build pass · vet pass · test -race pass · fix pass (2 pre-existing hunks) · lint pass · govulncheck skipped (no dependency change)
added package-level declarations: 1 — parseLimit: handleList, handleSearch
security: body sets only title and due (case: owner_id in body → 400) · read scoped to caller's tenant (case: other tenant → 404)
<one sentence per material gap, or nothing>
```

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

Check [declarations](references/NEW-CODE.md#declaration-budget) before adding abstractions.

### Business Rules

Use the [business rule chain](references/NEW-CODE.md#business-rules) for dependent decisions.

## Related Skills

- Every owner in [Route Before The First Edit](#route-before-the-first-edit).
- [go-style-core](../go-style-core/SKILL.md): house style and reporting guidance.
- [go-linting](../go-linting/SKILL.md): the closing gate.
- [go-code-review](../go-code-review/SKILL.md): the checklist before submitting.
