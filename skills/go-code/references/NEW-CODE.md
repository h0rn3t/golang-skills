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

Before the first production edit, turn the documentation and the request into
contract tests in the package (use tables only for uniform cases) — a new `<pkg>_contract_test.go`, or cases
added to the existing test file — one case per observable clause of the
documentation, not per branch of the body
([go-testing](../../go-testing/SKILL.md#what-earns-a-test) says which cases earn
a place): each request or input class, each method and status code,
ordering, the error a caller matches and any error text the documentation
promises, and the empty, nil, and invalid inputs; a clause that
says what the code must *not* do is a case too. Follow [input classes](../../go-testing/SKILL.md#what-earns-a-test).
For [PATCH](../../go-http/SKILL.md#partial-updates) start each case with
stored tags. Omission preserves them, `[]` clears them, and forbidden
`null` fails without changing the record. For an empty JSON array response
decode into a fresh nil slice and require no error and
`got != nil && len(got) == 0`. Compare bytes only where representation
is the contract. A class clause —
"any other method", "any other value" — takes the member a library default
treats unlike the rest plus an ordinary one: `HEAD` on each `GET` path and a
`POST` for "any method other than `GET`".

Where a case contradicts a standard-library default — a nil slice encoding as
`null`, a `GET` pattern answering `HEAD` with 200 — the contract wins, and the
default is overridden in code rather than explained in prose. A failing or
unrunnable case is reported as such, never deleted or weakened to pass; an
expectation that turns out wrong is corrected against the documentation, not
against the implementation. [go-testing](../../go-testing/SKILL.md) owns the
table-test form;
[NEW-CODE-EXAMPLES.md](NEW-CODE-EXAMPLES.md#a-contract-table)
shows a worked table and why each case.

### Plain Code

The body reads as the documentation reads: reject invalid states early
([the early return](../../go-style-core/SKILL.md#reduce-nesting)), then do the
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
  results. [Reach For What Go Ships](../../go-code-refactor/references/OVER-ENGINEERING.md#reach-for-what-go-ships)
  lists replacements; [go-data-structures](../../go-data-structures/SKILL.md)
  owns collection semantics.
- **Choose JSON for the target build and wire contract.** Follow
  [JSON-V2.md](../../go-http/references/JSON-V2.md) before choosing an import.
- **Neighbors set the register.** Where the package has code, match its
  naming and comment density ([House Style](../../go-style-core/SKILL.md#house-style-wins)).
  Not its Go version: the current form at the module's `go` directive is
  written even beside an older neighbor
  ([Write Current Go](../../go-style-core/SKILL.md#write-current-go)).

[NEW-CODE-EXAMPLES.md](NEW-CODE-EXAMPLES.md) carries a whole
documented JSON document in this form.

### Delete Pass

When the Contract Table passes, walk the diff once, top to bottom, and delete
what the test already proves or the code already shows. Each item below is a
line a reviewer sends back:

- A comment that narrates the next line or repeats what the code already
  shows. A comment giving a reason the code cannot show stays
  ([go-style-core](../../go-style-core/SKILL.md#formatting) owns comments), and
  a shortcut taken with a known limit — a global lock, an O(n²) scan — says
  so in a `Kept:` / `Ceiling:` / `Fix:` marker
  ([go-code-refactor](../../go-code-refactor/references/PLAYBOOK.md#10-mark-what-you-deliberately-left-alone)).
- A name used once that explains nothing, and the variable it fills: the
  value is written where it is used. A name that passes the Plain Code test
  stays.
- A field, header, or option set to what the library uses when it is
  absent: `MaxHeaderBytes: 1 << 20` is `http.DefaultMaxHeaderBytes`,
  `Content-Type: text/plain; charset=utf-8` before `w.Write([]byte("ok"))` is
  what the writer sniffs for a body the code fixes — a body that carries
  input keeps its `Content-Type` ([go-security](../../go-security/SKILL.md)) —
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
  [go-documentation](../../go-documentation/SKILL.md) owns the exported ones.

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
the whole diff; [go-testing](../../go-testing/SKILL.md) owns test helpers. A
declaration is written when the code shows the need at the moment it is
written:

1. Two call sites exist in the diff, and the report names both.
2. A caller outside the function names it: it reads a field through
   `errors.AsType`, satisfies an interface a consumer declares
   ([go-interfaces](../../go-interfaces/SKILL.md) owns the shape), or owns a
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
[LADDER.md](../../go-code-refactor/references/LADDER.md#the-restraint-ladder),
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
  ([BEHAVIOR-TRAPS.md](../../go-code-refactor/references/BEHAVIOR-TRAPS.md#pre-commit-checklist)).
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
  ([go-naming](../../go-naming/references/IDENTIFIERS.md#naming-conventions)
  owns the conventions).
- **Leave complexity headroom.** Before a function grows or two merge, read the
  service's complexity linters in its golangci config (`gocyclo`, `gocognit`,
  `funlen`, `nestif`) and stay clear of their limits, not at them.

See [A Business Rule Chain](NEW-CODE-EXAMPLES.md#a-business-rule-chain).
