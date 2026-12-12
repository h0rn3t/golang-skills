---
name: go-code
description: Use when writing or fixing Go code (a behavior-preserving refactor routes to go-code-refactor), whether or not the task has one obvious topic — it loads the go-* skills the task needs and runs the closing gate. Also use when asked to implement a Go package, function, or handler whose declarations and documentation already exist — write the bodies, fill in a stub, replace panic("not implemented") — even if the request names only the package. Use it too when /go-code modifies another workflow (e.g. /opsx:apply /go-code); as a modifier it selects Go rules, not a change name or path.
---

# Go Code Profile

Route Go work to the relevant owners, then close with their verification gate.

## Resource Routing

Sibling skills resolve relative to this installed directory; scripts run from the target project. A skill is loaded when
its `SKILL.md` is in context: the `Skill` tool where the host has one, else a read of `../<name>/SKILL.md`. Report missing resources.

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
   one case that fails on the code before it and passes after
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

Load column three unless its condition is false. Prefer the narrower owner on overlap.
A local or unexported name alone needs neither `go-naming` nor `go-documentation`.

| Task touches | Skill | Also load |
|---|---|---|
| errors, wrapping, `errors.Is`/`errors.AsType` | [go-error-handling](../go-error-handling/SKILL.md) | — |
| goroutines, channels, mutexes, races, timers and tickers | [go-concurrency](../go-concurrency/SKILL.md) | [go-context](../go-context/SKILL.md) if anything is cancelled or a context controls worker lifetime |
| `context.Context`, timeouts, cancellation | [go-context](../go-context/SKILL.md) | [go-concurrency](../go-concurrency/SKILL.md) if goroutines are started |
| tests, table-driven cases, `synctest` | [go-testing](../go-testing/SKILL.md) | — |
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
| HTTP handlers, routing, middleware, servers, clients; gRPC services and clients | [go-http](../go-http/SKILL.md) ([GRPC.md](../go-http/references/GRPC.md) for gRPC) | [go-security](../go-security/SKILL.md) for new or changed entry points or when input reaches a file, shell, URL, or template |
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

Before the first production edit, turn the documentation and the request into
a table-driven test in the package — a new `<pkg>_contract_test.go`, or cases
added to the existing test file — one case per observable clause of the
documentation, not per branch of the body
([go-testing](../go-testing/SKILL.md#what-earns-a-test) says which cases earn
a place): each request or input class, each method and status code,
ordering, the error a caller matches and any error text the documentation
promises, and the empty, nil, and invalid inputs; a clause that
says what the code must *not* do is a case too. The empty case is built from
nil — a nil slice, a nil map, a request with no body — not from an empty
literal: `[]T{}` already has the shape the case is meant to prove, and
`slices.Clone` of nil is nil. An empty-JSON-array case decodes into a nil
`[]T` and checks no error, `got != nil`, and `len(got) == 0`; bytes are
compared only where the representation is the contract. A class clause —
"any other method", "any other value" — takes the member a library default
treats unlike the rest plus an ordinary one: `HEAD` on each `GET` path and a
`POST` for "any method other than `GET`".

Where a case contradicts a standard-library default — a nil slice encoding as
`null`, a `GET` pattern answering `HEAD` with 200 — the contract wins, and the
default is overridden in code rather than explained in prose. A failing or
unrunnable case is reported as such, never deleted or weakened to pass; an
expectation that turns out wrong is corrected against the documentation, not
against the implementation. [go-testing](../go-testing/SKILL.md) owns the
table-test form;
[NEW-CODE-EXAMPLES.md](references/NEW-CODE-EXAMPLES.md#a-contract-table)
shows a worked table and why each case.

### Plain Code

The body reads as the documentation reads: reject invalid states early
([the early return](../go-style-core/SKILL.md#reduce-nesting)), then do the
main work in its natural order. Return directly when that makes the
result clear; do not introduce a result variable to enforce one final return.
This applies to the entry point, anything it calls, and the contract test.

- **Vocabulary from the specification.** The doc comment's nouns name the
  variables.
- **Smallest scope that works.** A document built in one function is an
  anonymous struct or a type declared inside that function; a step done once
  is inline unless it sits at another level of abstraction
  ([Declaration Budget](#declaration-budget) rule 4); an error carrying
  context is `fmt.Errorf("op %q: %w", key, err)`, matched by the caller with
  `errors.Is`.
- **Names that explain, states that stay.** An intermediate value gets a name
  when its expression nests deeper than one call or the name says what the
  expression does not; otherwise it is written where it is used. A fact the
  code tracks — what was already asked for, what was sent, what failed —
  keeps its own variable even when another one almost holds it.
- **Use a standard-library operation when it states the intent more clearly**
  (the idiom card lists them); a loop that tracks several related facts may
  read better as a loop. Check ordering, ownership, and nil-versus-empty
  results. [Reach For What Go Ships](../go-code-refactor/references/OVER-ENGINEERING.md#reach-for-what-go-ships)
  lists replacements; [go-data-structures](../go-data-structures/SKILL.md)
  owns collection semantics.
- **Choose JSON for the target build and wire contract.** Follow
  [JSON-V2.md](../go-http/references/JSON-V2.md) before choosing an import.
- **Neighbors set the register.** Where the package has code, match its
  naming and comment density ([House Style](../go-style-core/SKILL.md#house-style-wins)).
  Not its Go version: the current form at the module's `go` directive is
  written even beside an older neighbor
  ([Write Current Go](../go-style-core/SKILL.md#write-current-go)).

[NEW-CODE-EXAMPLES.md](references/NEW-CODE-EXAMPLES.md) carries a whole
documented JSON document in this form.

### Delete Pass

When the Contract Table passes, walk the diff once, top to bottom, and delete
what the test already proves or the code already shows. Each item below is a
line a reviewer sends back:

- A comment that narrates the next line or repeats what the code already
  shows. A comment giving a reason the code cannot show stays
  ([go-style-core](../go-style-core/SKILL.md#formatting) owns comments), and
  a shortcut taken with a known limit — a global lock, an O(n²) scan — says
  so in a `Kept:` / `Ceiling:` / `Fix:` marker
  ([go-code-refactor](../go-code-refactor/references/PLAYBOOK.md#10-mark-what-you-deliberately-left-alone)).
- A name used once that explains nothing, and the variable it fills: the
  value is written where it is used. A name that passes the Plain Code test
  stays.
- A field, header, or option set to what the library uses when it is
  absent: `MaxHeaderBytes: 1 << 20` is `http.DefaultMaxHeaderBytes`,
  `Content-Type: text/plain; charset=utf-8` before `w.Write([]byte("ok"))` is
  what the writer sniffs for a body the code fixes — a body that carries
  input keeps its `Content-Type` ([go-security](../go-security/SKILL.md)) —
  and `false`, `0`, `nil`, or `""` in a keyed literal is the zero value. The
  line says nothing its absence does not.
- A `fmt.Errorf` wrap that only restates the call: `return json.Marshal(doc)`.
  The failure branch stays, since `json.Marshal` fails on input (invalid
  UTF-8 or a `time.Duration` under v2, NaN under v1) and a handler keeps its
  500; a branch on a call documented never to fail — `(*bytes.Buffer).Write`,
  `(*strings.Builder).WriteString`, `hash.Hash.Write` — goes. A write whose
  error has nowhere to go is discarded in the open, `_, _ = w.Write(body)`
  with its reason, never bare: `errcheck` in the gate reads a bare call as a
  finding, and the reason on that line is not a comment to delete.
- A doc comment on an unexported helper beyond one line;
  [go-documentation](../go-documentation/SKILL.md) owns the exported ones.

The pass runs behind the test, never ahead of it: a line a case needs stays,
and validation at a trust boundary, failure behavior, and security controls
are not deleted for a smaller diff. Rerun or reread the cases after it.

### Declaration Budget

The specification already declares what the task needs: a body behind an
existing signature adds no package-level declaration by default, and the count
of those it does add is what the report carries. One the request or
documentation names is the contract: uncounted, its callers may live outside
the repository. Count every other function, method,
type, interface, and variable added at package level in production code across
the whole diff; [go-testing](../go-testing/SKILL.md) owns test helpers. A
declaration is written when the code shows the need at the moment it is
written:

1. Two call sites exist in the diff, and the report names both.
2. A caller outside the function names it: it reads a field through
   `errors.AsType`, satisfies an interface a consumer declares
   ([go-interfaces](../go-interfaces/SKILL.md) owns the shape), or owns a
   resource whose lifetime outlives one call. A caller that *inspects* or
   *matches* an error reads no field: it uses `errors.Is` on the wrapped
   sentinel, and that needs no type.
3. It is a distinct algorithm — a parser, a scheduler — whose name at the
   call site says more than its body would, and the body left behind reads
   top to bottom without it.
4. It is a step at another level of abstraction than the rest of the
   function — building SQL beside the domain rule — even with one call site;
   the report names its caller and this rule. A helper whose name only
   restates two or three lines of its body is not such a step: those lines
   stay inline. In multi-step business rules the parse, the pure match, and
   the interval arithmetic are such steps ([Business Rules](#business-rules)).

A function literal bound to a name that captures nothing from the function
around it counts under the same four rules: the count is a record, not a
score, and hiding a helper inside a function changes the number without
changing the code. A closure is for capturing state, and a handler registered
once is written at its registration; the values routes share are locals of
the constructor that the handler literals capture, not fields of a `server`
type with one method per route.

A representation is a value, not a reason: a wire document, a formatted error,
and a sorted view take the [Plain Code](#plain-code) form. A helper that names
a step at its caller's own level of abstraction meets none of the four; write
the step inline.
The named helpers in skill examples (`validate`, `writeJSON`, `writeError`)
show the order of an operation, not a list to reproduce.

The budget counts what survives the restraint ladder in
[LADDER.md](../go-code-refactor/references/LADDER.md#the-restraint-ladder),
climbed per declaration before the four rules are checked.

The report carries one line — `added package-level declarations: N` — and,
for each, its name and the call sites or caller that need it. A declaration
whose line cannot name them is removed before the report is written, not
explained in it.

### Business Rules

Code that carries multi-step business rules — intervals, history or snapshot
processing, reconciling against a set of properties, branching on mode or
role — is written as a chain, new or refactored; plain CRUD and glue code are
exempt.

- **The entry point is the chain.** Each step's result is a named value the
  next step takes: `a := step1()`, `b := step2(a)`, `c := step3(a, b)`. The
  whole algorithm and its key branches read in that function or one level
  below it. A struct holding the call's dependencies (`ctx`, `tx`, the input)
  may carry the steps as methods; a fluent chain that passes intermediate
  results through struct fields hides the data flow and is not written.
- **Effects at the top, logic below.** Deep functions return data; writes and
  external calls happen in the entry point or a step of its chain. When bad
  input must leave state untouched, validate all input and compute the changes
  before the first write. Lifting an effect keeps the order and count of writes
  ([BEHAVIOR-TRAPS.md](../go-code-refactor/references/BEHAVIOR-TRAPS.md#pre-commit-checklist)).
- **Untyped data is parsed once.** A map, a JSON document, or a database row
  becomes a typed struct in one place. A step that validates a domain rule
  can return an error. A comparison on validated data returns its decision.
  Checking the value types and converting them is one pass, not
  a validation loop followed by a second `switch v.(type)` in the matcher:
  the matcher takes the typed struct, never the `map[string]any`, and holds
  no type switch or assertion.
- **A step earns its function** by the [Declaration Budget](#declaration-budget):
  a step of the entry point's chain, or a pure step below it, is rule 4's
  other level of abstraction even with one call site. Three steps are named
  here because a body written behind one signature folds them in: the parse
  of untyped data into its typed struct, the pure match or decision on that
  struct, and the interval or set arithmetic. Each is a package-level
  function, not a closure inside the entry point. The entry point keeps the
  step names, the branches, and the writes, and stays within about 40 lines. Any other
  wrapper around one expression or one error check is inlined. Its name says what the
  step means in the domain, not the library call behind it: verb-like for an
  action or a predicate (`subtract`, `matches`), noun-like for a value it
  returns (`processingInterval`); `leftDifferences` names the mechanism and
  `processReminder` names nothing
  ([go-naming](../go-naming/references/IDENTIFIERS.md#naming-conventions)
  owns the conventions).
- **Leave complexity headroom.** Before a function grows or two merge, read the
  service's complexity linters in its golangci config (`gocyclo`, `gocognit`,
  `funlen`, `nestif`) and stay clear of their limits, not at them.

See [A Business Rule Chain](references/NEW-CODE-EXAMPLES.md#a-business-rule-chain).

## Related Skills

- Every owner in [Route Before The First Edit](#route-before-the-first-edit).
- [go-style-core](../go-style-core/SKILL.md): house style, report length, and delegation.
- [go-linting](../go-linting/SKILL.md): the closing gate.
- [go-code-review](../go-code-review/SKILL.md): the checklist before submitting.
