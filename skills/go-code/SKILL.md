---
name: go-code
description: Use when writing or fixing Go code, including diagnosed fixes, implementation from existing declarations or docs, stubs and panic("not implemented"), even when only a package is named. Include persisted state upgrades and rollback. As a workflow modifier (/opsx:apply /go-code), select Go rules. Behavior-preserving changes belong to go-code-refactor.
---

# Go Code Profile

Follow the requested scope and project requirements first. Preserve contracts,
security controls and regression tests before reducing files, lines or runtime.

## Resource Routing

Load via Skill or read sibling SKILL.md files. Report missing resources.

- `../go-linting/references/RECEIPTS.md` - Read when verifying edit-hook receipts.
- `references/NEW-CODE-EXAMPLES.md` - Read for helper decisions, domain invariants, state transitions or multi-step business rules.
- `references/INTENSITY.md` - Read for lite or ultra.
- `references/INCREMENTAL-IMPLEMENTATION.md` - Read for uncertain dependencies, shared contracts, persisted state, restart, rollback or staged rollout.
- `../go-code-refactor/references/LADDER.md` - Before the first edit, read this file unless the session hook supplied the ladder.
- `../go-code-refactor/references/OVER-ENGINEERING.md` - Read when you need a simpler replacement.

## Workflow

1. In `/opsx:apply /go-code` or `/opsx:apply add-auth /go-code`, the modifier selects Go rules.
   It never names a change or path. Leave delegation and checkpoints to the host.
   Honor lite, full and ultra independently of routing.
2. **Load owners before editing.** Read the contract, local instructions, go.mod,
   code and tests. If the task names no package or file, trace the entry point.
   Trace every caller, fixtures and config. Identify what must stay unchanged.
3. **Choose the route.** Recheck the choice before each edit.
   - **Local bodies.** Use the embedded rules below if you fill documented bodies
     in one package from supplied values only, the rules are complete and no
     specialist decision in the [route table](#route-before-the-first-edit) applies.
     For client data, file imports, mail recipients or partial updates,
     load go-security and use the full route.
   - **Full route.** For other edits, uncertainty, missing rules or a scope change,
     load the owners before the first affected edit. Load go-style-core, the
     matching owners and, with a shell, go-linting in one message.
     New bodies and fixes require `go-testing`, including synchronized and
     integration tests. Wait for successful loads. Edit in a separate message.
   - **No shell.** This applies to both routes. Without a shell leave go-linting unread,
     skip commands, trace cases manually and report unverified checks.
4. **New functions or stubs.** Run the Security Check. Write package tests from
   the [Contract Table](#contract-table) before editing production code. Keep tests in the final diff unless excluded.
   A diagnosed fix skips the table. Prove the regression failing before and passing after
   the fix or give [alternative evidence](../go-troubleshooting/SKILL.md#fix-and-regression-proof) and gaps.
5. **Implement within scope.** Apply the restraint ladder to new code, fixes, and restructuring.
   Preserve controls and tests. Add dependencies only on request.
   For refactors [delete first](../go-code-refactor/SKILL.md#delete-before-you-restructure).
   Investigate unexpected failures before dependent work.
6. **Reader Pass.** Trace decisions, errors and effects from the entry point.
   Final simplification covers the full task diff. Remove redundant code,
   unjustified wrappers, state and parallel paths. Preserve migrations and unrelated edits.
   Rerun cases for changed and preserved paths. Change an expected result only
   on contract or independent evidence. In the same pass recheck the
   [security controls](#security-check) and the tests you added. Then run the gate.
   This pass is the only self-review.
   Credit only verified matching hook receipts.

<!-- compact-go-v1 -->

Keep the public API and local conventions. Use clear domain names, early
returns and the simplest control flow. Check errors. Preserve nil and empty
semantics, ownership, ordering and effects. Format with gofmt.

Derive expected results independently from the contract. Cover success,
failure and boundary classes, including forbidden effects. Share setup and
table loops only for equivalent cases. Show input, got and want. Keep tests
deterministic and retain them after verification.

Use the repository gate. Otherwise check affected packages and consumers
with gofmt -l, go build, go vet, go test -race -json, go fix -diff and
golangci-lint run (use the bundled config if none exists). Inspect output
and test events. Run govulncheck and go mod tidy -diff for dependency changes
including staged files, release or request. Report omissions. After the last
edit run the hook receipt verifier first if applicable. Credit only matching
hook_credit=true checks on exit zero. Run missing checks directly.
<!-- /compact-go -->

## Incremental Implementation

Test risky assumptions first. Keep each observable path buildable and check
its callers before relying on it.

## Route Before The First Edit

A local or unexported name alone needs neither `go-naming` nor `go-documentation`.

| Task touches | Skill | Also load |
|---|---|---|
| errors, wrapping, `errors.Is`/`errors.AsType` | [go-error-handling](../go-error-handling/SKILL.md) | — |
| service startup, partial initialization | [go-context](../go-context/SKILL.md#service-startup) | [go-defensive](../go-defensive/SKILL.md#partial-initialization) for owned resources |
| new production service or recovery documentation | [go-documentation](../go-documentation/references/RUNBOOK.md) | [go-logging](../go-logging/SKILL.md) for operational signals |
| goroutines, channels, mutexes, races, timers and tickers | [go-concurrency](../go-concurrency/SKILL.md) | [go-context](../go-context/SKILL.md) for cancellation or worker contexts |
| `context.Context`, timeouts, cancellation | [go-context](../go-context/SKILL.md) | [go-concurrency](../go-concurrency/SKILL.md) if goroutines are started |
| complex tests, synchronized table-driven cases, `synctest`, `httptest` stubs and recorders | [go-testing](../go-testing/SKILL.md) | — |
| API naming changes or a naming question | [go-naming](../go-naming/SKILL.md) | — |
| new or changed exported API, doc comments | [go-documentation](../go-documentation/SKILL.md) | [go-naming](../go-naming/SKILL.md) if API names change; [go-functions](../go-functions/SKILL.md#changing-an-exported-api) if an existing exported signature, interface, or struct changes |
| interfaces, embedding, test doubles, pointer vs value receivers | [go-interfaces](../go-interfaces/SKILL.md) | — |
| function API design, constructor configuration, ordering, signatures, `Printf` helpers | [go-functions](../go-functions/SKILL.md) | — |
| slices, maps, arrays, sets | [go-data-structures](../go-data-structures/SKILL.md) | — |
| declaration, enum, initialization, loop/switch, or statement scoping decisions | [go-style-core references](../go-style-core/SKILL.md#resource-routing) | — |
| type parameters, constraints, generic methods | [go-generics](../go-generics/SKILL.md) | — |
| `slog`, log levels, request-scoped fields, metrics and trace correlation | [go-logging](../go-logging/SKILL.md) | [go-security](../go-security/SKILL.md) if a secret or PII could reach a log line |
| panic/recover and `Must` helpers, deferred closures, `runtime.AddCleanup`, file writes, boundary copies, mutable globals, nil/aliasing/overflow traps, `time.Time`/`Duration` values | [go-defensive](../go-defensive/SKILL.md) | — |
| a cache, hot paths, allocations, benchmarks | [go-performance](../go-performance/SKILL.md) | [go-troubleshooting](../go-troubleshooting/SKILL.md) if the cause of slowness is unknown |
| package layout, imports, dependencies and their APIs, `go.mod`, `go.sum`, `go.work`; reproducible builds, CLI entry point, flags, `main`/`run` | [go-packages](../go-packages/SKILL.md) | — |
| network-to-local calls, restructuring or deletion preserving behavior | [go-code-refactor](../go-code-refactor/SKILL.md) | — |
| linter config, CI checks | [go-linting](../go-linting/SKILL.md) | — |
| Production HTTP handlers, routing, middleware, servers and clients, or gRPC services and clients (exclude test scaffolding) | [go-http](../go-http/SKILL.md) ([GRPC.md](../go-http/references/GRPC.md) for gRPC) | [go-security](../go-security/SKILL.md) for new or changed entry points or when input reaches a file, shell, URL, or template |
| SQL queries, transactions, repositories, migrations | [go-database](../go-database/SKILL.md) | [go-security](../go-security/SKILL.md) if input selects rows, identifiers or sorting |
| untrusted input, client data, file imports, multipart, mail recipients, partial updates (PATCH), authentication, authorization, tenant or owner scope, sensitive data, secrets, tokens, TLS, cookies | [go-security](../go-security/SKILL.md) | [go-defensive](../go-defensive/SKILL.md) |
| retries, idempotency, circuit breakers, overload, backpressure, fallback | [go-resilience](../go-resilience/SKILL.md) | [go-error-handling](../go-error-handling/SKILL.md) for error policy, plus owners of changed mechanisms |
| ticket, wrong result, environment regression, panic, hang, leak, flaky test; cause unknown | [go-troubleshooting](../go-troubleshooting/SKILL.md) | the owner of the mechanism once found |
| JSON and other wire formats, struct tags | [go-http](../go-http/SKILL.md) ([JSON-V2.md](../go-http/references/JSON-V2.md)) | [go-defensive](../go-defensive/SKILL.md) (tags) |
| a list of findings from a review or audit | the rows the findings name | per area, not per task |

## Security Check

Trace inputs, authority, recipients and stored data through each caller.
For boundaries apply [implementation checks](../go-security/references/REVIEW.md#check-an-implementation)
before edits. The Reader Pass rechecks them on the final diff. Test allowed and denied cases.
Bind identity and tenant, limit writable fields and resource use, enforce
membership at write time and exclude secrets. Isolate broadcasts and exports
per recipient. Keep addressing for one person. For groups use Bcc and check
[delivery and visible headers](../go-security/references/SECRETS-AND-CRYPTO.md#keeping-secrets-out-of-output).

## Close With The Gate

For the full route or lint diagnosis use [go-linting](../go-linting/SKILL.md#verification-gate).
Resolve new findings. Separate existing ones. Run applicable checks from the project.

- Error handling: `bash <installed-skill-dir>/../go-error-handling/scripts/check-errors.sh ./...`.
- Work whose size depends on a request: `bash <installed-skill-dir>/../go-security/scripts/check-bounds.sh ./...`.
- Exported API documentation: `bash <installed-skill-dir>/../go-documentation/scripts/check-docs.sh --limit 30 <path the task touched>`.
- On request or before a pull request: [go-code-review](../go-code-review/SKILL.md).

Use this skill directory for `<installed-skill-dir>`. Report observed results
and scope, test file, failures and skipped or unavailable checks with reasons.
For new code, boundary changes or a security routing hint include `security:`.
For boundaries load `go-security` and give control, test or manual trace and result.
Otherwise name the paths you checked and why trust stayed unchanged, or say unverified.

## Writing New Code

Apply this section to new implementations and stub bodies only.
Replace stubs within the documented API.

### Contract Table

Cover each clause and prohibited effect, including
ordering, nil, empty, invalid inputs, error identity and promised text.
For complex cases use
[go-testing](../go-testing/SKILL.md#what-earns-a-test).
If an operation changes state, choose the invariants that apply before the body: repeated calls,
[concurrent calls](../go-concurrency/SKILL.md#check-and-act-in-one-step), other owners' data and
[partial failure](../go-testing/references/TEST-PATTERNS.md#partial-failure). Test each one.
Test ordinary and exceptional library behavior (POST and HEAD on each GET path).
For [PATCH](../go-http/SKILL.md#partial-updates) verify omitted fields retain
stored values, explicit empty and null follow the contract and rejection causes no write.
Decode an empty array into a fresh nil slice. Require no error and
`got != nil && len(got) == 0`. Compare bytes only for fixed representations.

### Plain Code

Follow documented order. Keep effects visible. Name results that clarify decisions.

### Declaration Budget

Start with zero declarations beyond the required ones. Count each package-level
addition in production code and each named closure that captures nothing.
Keep an added declaration only if it has two call sites, an external caller,
a distinct algorithm or a different level of abstraction.
Report the count and the callers. Before you add one, read [detailed rules](references/NEW-CODE-EXAMPLES.md#declaration-budget).

### Business Rules

For value objects or state transitions read [domain invariants](references/NEW-CODE-EXAMPLES.md#domain-invariants).
For dependent decisions follow [business rules](references/NEW-CODE-EXAMPLES.md#business-rules).

## Related Skills

- Every owner in [Route Before The First Edit](#route-before-the-first-edit).
- [go-style-core](../go-style-core/SKILL.md): house style and reporting guidance.
