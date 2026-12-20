---
name: go-code
description: Use when writing or fixing Go code, including diagnosed fixes, implementation from existing declarations or docs, stubs and panic("not implemented"), even when only a package is named. Include persisted state upgrades and rollback. As a workflow modifier (/opsx:apply /go-code), select Go rules. Behavior-preserving changes belong to go-code-refactor.
---

# Go Code Profile

Follow the requested scope and project requirements first. Preserve contracts,
security controls and regression tests before reducing files, lines or runtime.
Apply the owner of each decision. Verify the change before reporting.

## Resource Routing

Load via Skill or read sibling SKILL.md files. Report missing resources.

- `../go-linting/references/RECEIPTS.md` - Read when verifying edit-hook receipts.
- `references/NEW-CODE.md` - Read for new implementations and stub bodies only.
- `references/NEW-CODE-EXAMPLES.md` - Read when you need examples of tables, helpers, or rule chains.
- `references/INTENSITY.md` - Read for lite or ultra.
- `references/INCREMENTAL-IMPLEMENTATION.md` - Read for uncertain dependencies, shared contracts, persisted state, restart, rollback or staged rollout.
- `../go-code-refactor/references/LADDER.md` - Before the first edit, read this file unless the session hook supplied the ladder.
- `../go-code-refactor/references/OVER-ENGINEERING.md` - Read when you need a simpler replacement.

## Workflow

1. **Resolve invocation.** Treat `$go-code <task>` and `/go-code <task>` as Go work.
   Use a leading `lite`, `full` or `ultra` to set [restraint](references/INTENSITY.md).
   Only this file loads automatically. In `/opsx:apply /go-code` or
   `/opsx:apply add-auth /go-code`, the modifier selects Go rules.
   It never names a change or path. Leave state, checkpoints and delegation to the host.
2. **Load owners before editing.** Use the [routing table](#route-before-the-first-edit).
   Load `go-style-core`, all matching owners and their companions in one batch.
   A routine local variable or `if` statement alone needs no extra owner.
   - With a shell, include `go-linting`. Without a shell leave go-linting unread.
     In that case, skip commands. Trace cases manually.
   - New bodies and fixes require `go-testing`.
   - Load `go-security` for file imports, changes to mail recipients or partial updates.
     Also load it for new or changed handlers, RPCs or consumers that read client data.
   Wait for successful loads. Send the first edit in a separate message.
3. **Check the scope.** Load additional owners as soon as the scope changes.
   - If the task names no package or file, find the code that owns the behavior.
     Start at the entry point: a route, RPC, command or consumer.
     Follow the call path to the logic and the data store.
   - Read repository instructions, `go.mod`, neighboring code and tests.
   - Before changing shared code, trace every caller. Check affected exports,
     tests, fixtures and configuration.
   - For each caller, identify what must change and what must stay unchanged.
     Select a check for each distinct contract. Plan the smallest change
     that satisfies all contracts.
4. **New functions, packages or stubs.** Run the [Security Check](#security-check) first.
   Write [Contract Table](#contract-table) tests in the package before editing production code.
   Keep these tests in the final diff. Without a shell, trace cases manually after writing the tests.
   For other tasks, use the applicable rule below.
   - **Bug fix.** A diagnosed fix skips the table.
     - If a regression test can reach the original failure, write it before
       the fix. Confirm the same test is failing before and passing after the fix.
     - If no test can reach the failure, explain why. Compare
       [alternative evidence](../go-troubleshooting/SKILL.md#fix-and-regression-proof).
       State what remains uncertain.
   - **Behavior-preserving refactor.** Skip the Contract Table and the new bug
     regression test. Follow the [refactor workflow](../go-code-refactor/SKILL.md#workflow).
5. **Implement within scope.** Follow [Incremental Implementation](#incremental-implementation).
   Apply the restraint ladder to new code, fixes, and restructuring.
   Follow [LADDER.md](../go-code-refactor/references/LADDER.md#the-restraint-ladder) for each new helper, type, layer, interface, option, or import.
   - Fix the root cause. Preserve behavior outside the change. Preserve controls,
     tests and [assertions](../go-testing/SKILL.md#assertions-match-the-repository).
     Add dependencies only on request ([ladder](../go-packages/SKILL.md#dependency-ladder)).
     Ask only about unresolved correctness, scope or permission.
   - For new code, apply [Plain Code](#plain-code). Count surviving
     [declarations](#declaration-budget). After tests pass, run the [Delete Pass](#delete-pass).
   - For restructuring, [delete first](../go-code-refactor/SKILL.md#delete-before-you-restructure).
   - If a test fails because the planned behavior is missing, continue implementation.
     On unexpected failure, preserve diagnostics and [investigate](../go-troubleshooting/SKILL.md#investigation-loop).
     Pause dependent work until you resolve the failure. Continue independent work. Report gaps.
6. **Reader Pass.** Trace the diff from the entry point.
   Follow callers, decisions, errors, and effects in execution order. Then verify the change and report the result.
   - **Final simplification.** Check the full task diff against the goal.
     Question new APIs, options, duplicate state, parallel paths and test-only
     hooks. Reuse owners only when lifetime, authority and atomicity fit.
     Preserve migrations, contracts and unrelated edits. Keep justified
     code regardless of line count.
   - Keep one-use names for domain boundaries or state. Keep helpers that clarify
     decisions. Inline other wrappers within scope.
   - Rerun cases for changed and preserved paths. Change an expected result only
     if the contract changed or independent evidence disproves the old expectation.
   - Recheck security for new code and changed trust boundaries.
   - With a shell, load go-linting if missing. Run the [gate](#close-with-the-gate)
     including contract tests. Credit only verified matching hook receipts.

## Incremental Implementation

Test risky assumptions first. Implement one observable path across layers.
Keep the code buildable. Run focused tests for the path and its callers before
you rely on it. Only tests for pending behavior may still fail as expected.
Keep a local fix in one step. Leave commits to the host.

## Route Before The First Edit

Load applicable companions. Prefer the narrower owner.
A local or unexported name alone needs neither `go-naming` nor `go-documentation`.

| Task touches | Skill | Also load |
|---|---|---|
| errors, wrapping, `errors.Is`/`errors.AsType` | [go-error-handling](../go-error-handling/SKILL.md) | — |
| service startup, partial initialization | [go-context](../go-context/SKILL.md#service-startup) | [go-defensive](../go-defensive/SKILL.md#partial-initialization) for owned resources |
| new production service or recovery documentation | [go-documentation](../go-documentation/references/RUNBOOK.md) | [go-logging](../go-logging/SKILL.md) for operational signals |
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
| package layout, imports, dependencies and their APIs, `go.mod`, `go.sum`, `go.work`; reproducible builds, CLI entry point, flags, `main`/`run` | [go-packages](../go-packages/SKILL.md) | — |
| network-to-local calls, restructuring or deleting code while preserving behavior (use go-code for behavior changes) | [go-code-refactor](../go-code-refactor/SKILL.md) | — |
| linter config, CI checks | [go-linting](../go-linting/SKILL.md) | — |
| Production HTTP handlers, routing, middleware, servers and clients, or gRPC services and clients (exclude test scaffolding) | [go-http](../go-http/SKILL.md) ([GRPC.md](../go-http/references/GRPC.md) for gRPC) | [go-security](../go-security/SKILL.md) for new or changed entry points or when input reaches a file, shell, URL, or template |
| SQL queries, transactions, repositories, migrations | [go-database](../go-database/SKILL.md) | [go-security](../go-security/SKILL.md) if a request value picks a row by ID or names a column, table, or sort order |
| untrusted input crossing a trust boundary, file imports (including multipart uploads), mail recipient visibility through any provider, client-supplied patch fields, authentication, authorization, tenant or owner scoping, sensitive data, secrets, tokens, TLS, cookies | [go-security](../go-security/SKILL.md) | [go-defensive](../go-defensive/SKILL.md) |
| retries, idempotency, circuit breakers, overload, backpressure, fallback | [go-resilience](../go-resilience/SKILL.md) | [go-error-handling](../go-error-handling/SKILL.md) if error classification or wrapping changes, plus the HTTP, SQL, context, or concurrency owner when its mechanics change |
| ticket, wrong result, environment regression, panic, hang, leak, flaky test; cause unknown | [go-troubleshooting](../go-troubleshooting/SKILL.md) | the owner of the mechanism once found |
| JSON and other wire formats, struct tags | [go-http](../go-http/SKILL.md) ([JSON-V2.md](../go-http/references/JSON-V2.md)) | [go-defensive](../go-defensive/SKILL.md) (tags) |
| a list of findings from a review or audit | the rows the findings name | per area, not per task |

## Security Check

Trace each changed entry point that reads client data or returns stored data.
Include paths behind changed controls or operations. Check where one person's
data can reach others through mail, notifications, exports or shared caches.
Before editing, cover allowed and denied cases through each affected path.
If one delivery reaches several recipients, no recipient must see the other recipients or their data.
- Mail: put the recipients in `Bcc`. Do not put them in `To` or `Cc`.
- WebSocket, SSE, or push broadcast: send each client only its own payload.
  Do not send a recipient list or the fields of other users.
- Webhooks, exports, and shared caches: build the payload per recipient or per tenant.
If a caller sends to one person, keep its current addressing.
Test what each caller delivers and what each recipient sees.
Check [delivery and visible headers](../go-security/references/SECRETS-AND-CRYPTO.md#keeping-secrets-out-of-output) separately.

- Bind principal and tenant to checked identities. Decode only fields writable
  for this action and state. Exclude IDs, roles and ownership set by the server.
- Bound lists, exports, goroutines and messages ([limits](../go-security/references/RESOURCES.md)).
- Enforce state and membership at write time via predicates or locks
  ([transactions](../go-database/SKILL.md#transactions)).
- Exclude secrets and internal fields from responses, errors and logs.

Apply [go-security's implementation checks](../go-security/references/REVIEW.md#check-an-implementation)
before editing and on the final diff. Report the result in step 6.

## Close With The Gate

Use [go-linting](../go-linting/SKILL.md#verification-gate) to select the scope.
Use the repository gate when available. Otherwise, use the defaults.
After the last edit, follow [receipt verification](../go-linting/references/RECEIPTS.md) per affected package. Run only
missing checks at the selected scope. An edit invalidates earlier evidence
for changed inputs. Confirm the contract tests remain and ran. Resolve new
lint findings and report unrelated existing ones separately.
Run the applicable scripts for evidence the gate lacks.

- Error handling: `bash <installed-skill-dir>/../go-error-handling/scripts/check-errors.sh ./...`.
- Work whose size depends on a request: `bash <installed-skill-dir>/../go-security/scripts/check-bounds.sh ./...`.
- Exported API documentation: `bash <installed-skill-dir>/../go-documentation/scripts/check-docs.sh --limit 30 <path the task touched>`.
- Before submitting: [go-code-review](../go-code-review/SKILL.md).

Run from the project. Substitute this file’s directory for `<installed-skill-dir>`
and use `bash` since installation can drop the executable bit.

Run routine checks inline. Report only results you observed for the current
diff and scope. Use `pass`, `fail`, `unavailable (reason)` or `skipped (reason)`
per go-linting.

- Name the test file and result. Identify failed or unverified cases.
- Include a `security:` line for new code, a changed trust boundary or a security routing hint.
  - If the router flags a boundary, load `go-security` before editing.
  - For a changed boundary, name the control, the test or manual trace and the observed result.
  - For `no trust boundary changed`, name the paths you checked.
    Explain why inputs, permissions and recipients stayed the same.
  - If you cannot check the boundary, write `unverified` and explain the gap.
- List surviving [counted declarations](#declaration-budget), their callers and reasons.
- State remaining gaps briefly.

## Writing New Code

Start at the required entry point and its callers. Implement the documented
success and failure paths within the existing API. Design a new API only when
the task requires one. A stub's `panic("not implemented")` is missing behavior,
not a refactor contract. Replace it. Make the acceptance tests pass.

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
