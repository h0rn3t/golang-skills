# Read for new implementations and stub bodies only

> Sources: project workflow, Go 1.27 standard library and linked owner guidance.
> Authority: project policy for examples and workflow.
> Last verified: 2026-12-12

## Contents

- [Contract Table](#contract-table)
- [Plain Code](#plain-code)
- [Delete Pass](#delete-pass)
- [Declaration Budget](#declaration-budget)
- [Business Rules](#business-rules)

### Contract Table

Before the first production edit, derive tests from the documentation and the
request. Add them to an existing test file in the package or create
`<pkg>_contract_test.go`. Use tables only for cases with the same structure.
Keep the file in the final diff. Do not delete a contract test after it passes.

1. Write a case for each observable clause, including prohibited effects.
   Follow [go-testing](../../go-testing/SKILL.md#what-earns-a-test) to select
   input classes. Cover each request, method, status code and ordering guarantee.
   Check error identity and promised error text. Include empty, nil and invalid
   inputs. Avoid cases based only on branches.
2. For a clause such as "any other method", test an ordinary member and one
   the library treats differently. For "any method other than `GET`", test
   `POST` and `HEAD` on each `GET` path.
3. For [PATCH](../../go-http/SKILL.md#partial-updates), start with a populated record.
   Change one field. Check that omitted fields keep their stored values.
   Test explicit empty values and `null` against the contract.
   For example, if `[]` clears tags, verify that the stored tags become empty.
   For a rejected change, check that no write occurred.
4. For an empty JSON array, decode the response into a fresh nil slice.
   Require no error and `got != nil && len(got) == 0`.
   Compare bytes only when the contract specifies the representation.

If a library default violates the contract, override it in code. Examples include
a nil slice encoded as `null` and a `GET` pattern that returns 200 for `HEAD`.

Report any case that fails or cannot run. Never delete or weaken a test to
make it pass. Correct a wrong expectation against the documentation. Never adjust it to
match the implementation.
Use the [go-testing](../../go-testing/SKILL.md) table format.
See the [worked cases](NEW-CODE-EXAMPLES.md#a-contract-table).

### Plain Code

Follow the documented order in the entry point, its callees and the contract test.
[Reject invalid states early](../../go-style-core/SKILL.md#reduce-nesting).
Return directly when the result is clear. Avoid variables that only create a single exit.

- **Names.** Use the nouns in the doc comment for variable names.
  Name a value if its expression nests more than one call or its name explains
  something the expression cannot show. Otherwise, use the expression inline.
  Keep separate variables for distinct facts such as requests, deliveries and failures,
  even when another variable almost holds the same fact.
- **Scope.** If one function builds a document, use an anonymous struct or a local type.
  Keep one-use steps inline unless [rule 4](#declaration-budget) applies.
- **Errors.** Add context with `fmt.Errorf("op %q: %w", key, err)`.
  Match the wrapped error with `errors.Is` at the caller.
- **Standard library.** Use a standard operation when it expresses intent more clearly.
  Keep a loop if it makes related state changes easier to follow.
  Check ordering, ownership and nil versus empty results.
  See the idiom card, [standard replacements](../../go-code-refactor/references/OVER-ENGINEERING.md#reach-for-what-go-ships)
  and [collection semantics](../../go-data-structures/SKILL.md).
- **JSON.** Check the target build and wire contract in
  [JSON-V2.md](../../go-http/references/JSON-V2.md) before choosing an import.
- **Local conventions.** Match [naming and comment density](../../go-style-core/SKILL.md#house-style-wins).
  Use [current Go forms](../../go-style-core/SKILL.md#write-current-go) for the
  module's `go` directive even when neighboring code uses older forms.

See the [JSON example](NEW-CODE-EXAMPLES.md).

### Delete Pass

After the Contract Table passes, review the diff once from top to bottom.
Keep each line a case requires. Preserve trust-boundary validation, failure
behavior and security controls.

1. Remove comments that repeat the code. Keep [reasons the code cannot show](../../go-style-core/SKILL.md#formatting).
   If you keep a shortcut with a known limit, such as a global lock or an
   O(n²) scan, record [`Kept:` / `Ceiling:` / `Fix:`](../../go-code-refactor/references/PLAYBOOK.md#10-mark-what-you-deliberately-left-alone).
2. Inline a one-use variable unless its name or value meets the Plain Code criteria.
3. Remove settings that duplicate defaults.
   - Omit `MaxHeaderBytes: 1 << 20` when `http.DefaultMaxHeaderBytes` applies.
   - For a fixed `w.Write([]byte("ok"))`, the writer infers
     `Content-Type: text/plain; charset=utf-8`. If the body includes input,
     keep an explicit `Content-Type` ([go-security](../../go-security/SKILL.md)).
   - Omit redundant `false`, `0`, `nil` and `""` fields in keyed literals.
4. Remove `fmt.Errorf` wrappers that only repeat the operation. For example,
   use `return json.Marshal(doc)`. Keep the handler's 500 response for errors.
   Marshaling can fail on invalid UTF-8 or a `time.Duration` under v2, or NaN under v1.
5. Remove failure branches for calls documented to always succeed, such as
   `(*bytes.Buffer).Write`, `(*strings.Builder).WriteString` and `hash.Hash.Write`.
   If you cannot propagate a write error, use `_, _ = w.Write(body)`.
   Keep the reason on that line. A bare call triggers `errcheck`.
6. Limit doc comments on unexported helpers to one line.
   Follow [go-documentation](../../go-documentation/SKILL.md) for exported names.

Rerun or reread the cases after these edits.

### Declaration Budget

When implementing an existing signature, start with zero new
declarations. Exclude declarations the request or documentation names.
Their callers may be outside the repository.

Count every other function, method, type, interface and variable added at
package level across the production diff. Follow [go-testing](../../go-testing/SKILL.md)
for test helpers. Count named function literals that capture nothing even
when you declare them inside a function.

Before each addition, apply the [restraint ladder](../../go-code-refactor/references/LADDER.md#the-restraint-ladder).
Keep the declaration only if the code already shows one of these needs.

1. **Two call sites.** Name both sites in the diff in your report.
2. **External caller.** A caller outside the function needs the declaration.
   The caller might read a field through `errors.AsType`.
   The declaration might satisfy an interface that a [consumer declares](../../go-interfaces/SKILL.md).
   It might also own a resource that outlives one call.
   To match a wrapped sentinel, use `errors.Is`.
   Matching alone requires no new type.
3. **Distinct algorithm.** A parser or scheduler has a name that explains more
   than its body would at the call site. The caller remains readable in execution order.
4. **Different level of abstraction.** Separate SQL construction from a domain
   rule even with one caller. Report the caller and this rule.
   Keep a few lines inline if the helper name only repeats them.
   See [Business Rules](#business-rules) for parsing, matching and interval arithmetic.

Follow the handler pattern that the package already uses.
If the package uses receiver methods, add the route to the existing receiver.
For a new standalone handler, use a closure to capture state.
Add a new receiver type only when shared state or a lifecycle needs it.

Use [Plain Code](#plain-code) for wire documents, formatted errors and sorted views.
A representation alone does not justify a declaration. Keep steps at the
caller's own level inline. Example names such as `validate`, `writeJSON` and
`writeError` illustrate order. Apply the same rules before adding those helpers.

Report `added declarations: N`. For each declaration, give its
name and the callers or call sites that need it. Remove any declaration whose
callers do not meet one of the four rules. Remove it before the report.
Do not explain it in the report instead. Use the count as a record. Do not move
helpers into functions to reduce it.

### Business Rules

Use these steps when writing or refactoring multi-step rules for intervals,
history, snapshots, property matching, modes or roles. Exclude simple CRUD and glue code.

1. **Show the sequence at the entry point.** Name each result.
   Pass results explicitly, as in `a := step1()`, `b := step2(a)`, `c := step3(a, b)`.
   Keep key branches here or one level below. Methods can share dependencies
   such as `ctx`, `tx` and input through a struct. Do not pass intermediate
   results through fields in a fluent chain.
2. **Keep effects visible.** Return data from deeper functions.
   Perform writes and external calls at the entry point or in a direct step.
   If invalid input must leave state unchanged, validate all input and compute
   all changes before the first write. Preserve the [order and count of writes](../../go-code-refactor/references/BEHAVIOR-TRAPS.md#pre-commit-checklist).
3. **Parse once.** Check types and convert the map, JSON document or database
   row to a typed struct in one pass. A validator may return an error.
   Pass the validated struct to the matcher. Return the decision directly.
   Keep `map[string]any`, type switches and assertions out of the matcher.
4. **Separate domain steps.** Apply [Declaration Budget](#declaration-budget)
   rule 4 even for a single caller. Use package-level functions for parsing,
   pure matching or decisions, and interval or set arithmetic. Avoid local closures
   for these steps. Keep the step calls, branches and writes in the entry point.
   Keep it within about 40 lines. Inline other wrappers around a single expression or error check.
5. **Name each step by its domain meaning.** Use verbs for actions and predicates
   (`subtract`, `matches`). Use nouns for values (`processingInterval`).
   Avoid `leftDifferences`, which describes the mechanism, and `processReminder`,
   which omits the decision. See [go-naming](../../go-naming/references/IDENTIFIERS.md#naming-conventions).
6. **Check complexity before you extend or merge functions.** Read the service's
   golangci limits for `gocyclo`, `gocognit`, `funlen` and `nestif`.
   Leave room below those limits.

See [A Business Rule Chain](NEW-CODE-EXAMPLES.md#a-business-rule-chain).
