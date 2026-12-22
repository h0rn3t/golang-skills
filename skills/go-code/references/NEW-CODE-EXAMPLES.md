# New Code Examples

> Sources: project policy ([go-code](../SKILL.md#writing-new-code)); `go doc encoding/json/v2`
> Authority: advisory examples and project rules for design decisions
> Last verified: 2026-12-02 against go1.27.4

Use these examples alongside the [parent skill](../SKILL.md).

## Contents

- [A Contract Table](#a-contract-table)
- [A Plain Code Body](#a-plain-code-body)
- [A Name Used Once](#a-name-used-once)
- [A Helper That Earns Its Line](#a-helper-that-earns-its-line)
- [Domain invariants](#domain-invariants)
- [A Business Rule Chain](#a-business-rule-chain)
- [Plain Code](#plain-code)
- [Reader Pass cuts](#reader-pass-cuts)
- [Declaration Budget](#declaration-budget)
- [Business Rules](#business-rules)

## A Contract Table

Test each observable clause. For a class of inputs, include an ordinary
member and one that the library treats differently.

| Clause | Case | Expected |
|---|---|---|
| "an unknown id is a 404" | `GET /items/nope` | 404 |
| "returns the matching entries as a JSON array" | zero matches | decodes without error to a non-nil slice of length 0 (`[]` or `[ ]`, not `null`) |
| "any other value is an error naming the parameter" | `limit=abc` | error text contains `limit` |
| "any method other than `GET` is a 405" | `HEAD` and `POST` on /healthz | 405 for each |
| "largest names the largest listed file" | one file `empty.txt` of size 0 | `largest: "empty.txt"`, `total: 0` |

For the method clause, check the status code. A `GET /healthz` pattern on
`ServeMux` answers `HEAD` with 200. With `httptest.Server` the body arrives
empty. With `httptest.ResponseRecorder` the recorder keeps the `GET` body.
Test `POST` too. A handler that rejects only `HEAD` would pass a `HEAD`-only case.
Apply the same reasoning to `t` and `1` with `strconv.ParseBool` and the
bare path with a subtree pattern.

For the array clause, decode into a fresh nil `[]T`. Check both length and
nil status. `json.Unmarshal` leaves the slice nil for `null`. For `[]` and
`[ ]` it produces a non-nil empty slice. A length check alone accepts `null`.
Comparing trimmed text with `[]` rejects `[ ]`. Compare bytes only for a
fixed representation ([JSON in golden tests](../../go-http/references/JSON-V2.md#json-in-golden-tests)).

For cases with the same setup and assertions, use one table and one `t.Run` loop.
Split cases that need branches or conditional mocks. Format failures as
`Func(input) = got, want`. See [go-testing](../../go-testing/SKILL.md).

## A Plain Code Body

Use `import json "encoding/json/v2"` for this example.
Define the wire fields locally. Track the size of `doc.Largest` in `largest`.
Use one loop to collect entries, total sizes and find the largest file.

Test the empty-input rule. With v2, a nil `Files` encodes as `[]`, so the rule
needs a case in the contract test, not a line in the body.
With `encoding/json` v1, set `Files: []entry{}` in the literal.
Explain the default you override in one comment.
Two package-level types, an entry constructor and a `writeJSON` helper for
the same document are the growth that the
[Declaration Budget](../SKILL.md#declaration-budget) counts. Avoid them.

```go
func Manifest(build string, files []File) ([]byte, error) {
	if build == "" {
		return nil, errors.New("manifest: build is empty")
	}
	type entry struct {
		Path string `json:"path"`
		Size int64  `json:"size"`
	}
	doc := struct {
		Build   string  `json:"build"`
		Files   []entry `json:"files"`
		Largest string  `json:"largest"`
		Total   int64   `json:"total"`
	}{Build: build}
	var largest int64
	for _, f := range files {
		if f.Path == "" {
			continue
		}
		doc.Files = append(doc.Files, entry{Path: f.Path, Size: f.Size})
		doc.Total += f.Size
		if doc.Largest == "" || f.Size > largest {
			largest = f.Size
			doc.Largest = f.Path
		}
	}
	return json.Marshal(doc)
}
```

## A Name Used Once

With `time` imported, `expiresAt` names the boundary the comparison checks.
Inlining it saves a line but makes that boundary less visible:

```go
func expired(now, issuedAt time.Time, ttl time.Duration) bool {
	expiresAt := issuedAt.Add(ttl)
	return !now.Before(expiresAt)
}
```

## A Helper That Earns Its Line

Two handlers write the same JSON document, so the step has two call sites in
the diff and the report names both:

```text
added declarations: 1 — writeJSON: handleList, handleGet
```

Keep `writeJSON` at package level. A named function literal in the
constructor captures nothing here. It counts against the same budget.

For a single caller, check whether the helper separates substantial work.
For example, let `listQuery(filter)` build SQL text, select an allowed sort
column and assemble placeholder arguments. Keep the domain rule in the
repository method. In a request handler, keep the size limit, decoding and
validation together as [go-http](../../go-http/SKILL.md#handler-shape) shows.
Inline helpers that only forward a call.

## Domain invariants

- If states exclude each other, use one status instead of independent flags. Keep independent facts separate.
- If fields share a constraint, group them in a value object. Avoid wrappers for simple data without constraints.
  For example, `NewInterval` checks `start.Before(end)`. Keep both fields private to prevent independent changes.
- Define how each operation handles the zero value. Check decoded input and database rows for invalid combinations and unknown statuses.
- If several entry points change related fields, give one domain operation control of the transition.
  For example, HTTP handlers and jobs call `order.Pay(at)`. It checks the current status before it sets both status and payment time.
  Keep SQL and HTTP calls outside the operation.
- If concurrent writers can invalidate the check, enforce the transition in storage with a conditional update.
  Check the affected row count. Cover valid transitions, invalid initial values and unchanged state after rejection.

## A Business Rule Chain

In this entry-point fragment, `planZoneChanges` validates every snapshot and
computes changes in period order. Binding clears an uncovered period, while
unbinding leaves it as it is. A bad snapshot leaves the store untouched.

```go
	interval, ok, err := b.processingInterval()
	if err != nil || !ok {
		return false, err
	}
	snapshots, err := b.loadSnapshots(interval)
	if err != nil {
		return false, err
	}
	changes, err := planZoneChanges(interval, snapshots, data)
	if err != nil {
		return false, err
	}
	for _, change := range changes {
		if err := b.setZone(change); err != nil {
			return false, err
		}
	}
	return true, nil
```

## Plain Code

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

See the [JSON example](#a-plain-code-body).

## Reader Pass cuts

For new code, make these cuts during the [Reader Pass](../SKILL.md#workflow).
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

## Declaration Budget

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

## Business Rules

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

See [A Business Rule Chain](#a-business-rule-chain).
