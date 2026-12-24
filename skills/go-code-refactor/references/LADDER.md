# Restraint Ladder

> Sources: github.com/DietrichGebert/ponytail; Go CodeReviewComments
> Authority: project policy for the ladder and the write rules
> Last verified: 2026-12-19 against go1.27.1

Apply these rules whenever you write Go code. The session-start hook prints
the text from the ladder to the end. For standard library replacements or
an audit, read [OVER-ENGINEERING.md](OVER-ENGINEERING.md).

## The Restraint Ladder

Read the affected code. Trace the execution path from start to finish.
Understand the problem before you apply the ladder.
Do not shorten the investigation to simplify the solution.
List every place the change must reach: callers, tests, fixtures, config and exports.
That list is the scope. Extra features are not.

For each new type, layer, interface, option, helper, or import, take the first option
that meets the request and preserves each caller's remaining guarantees:

1. **Does this need to exist at all?** If the need is speculative, skip it
   and name the omission in one line. When refactoring, try deletion first.
2. **Can you reuse existing code?** Search the repository for a helper, type, or pattern.
   Use it the way the surrounding code does.
3. **Does the standard library provide it?** Run `go doc <pkg>` to check.
   For steps 3 and 4, use [Reach For What Go Ships](OVER-ENGINEERING.md#reach-for-what-go-ships).
4. **Does a language or toolchain feature cover it?** For example `go:embed`, struct tags,
   a DB constraint, `t.Cleanup`, `testing/synctest`, or a build tag.
5. **Does a module in `go.mod` provide it?** Use it. Do not add a module for a few lines.
   For dependency order, see [go-packages](../../go-packages/SKILL.md).
6. **Can it be one line?** Use one line if a reader understands it at a glance.
7. **Otherwise, write the minimum that works** in as few files as possible.

- Do not add an abstraction, wrapper, type conversion, option, config, or code "for later" that nobody requested.
  Keep values in the types the standard library or the caller already gives you.
- Keep the structure the codebase already has: its packages, layers, interfaces and conventions.
- Deletion beats addition. Apply the ladder to each helper, type, and method; a required feature
  does not justify every declaration that implements it. Judge the final diff, not the plan.
- If two options work, choose the earlier one, unless it makes the call site harder to read.
  The [go-style-core](../../go-style-core/SKILL.md) order applies: clarity, then simplicity, then concision.
- Every option must be correct on edge cases, even when the fix costs more lines.
- Code that you move or merge keeps its error handling and validation.
- If a signature change forces you to edit an existing test, change only the call.
  You must keep every assertion.

**A bug fix is a root-cause fix.** Before the edit, find every caller. Fix a shared
invariant once where all affected paths meet. When callers have different rules, keep
the difference where the caller's intent is known.
[go-troubleshooting](../../go-troubleshooting/SKILL.md) owns the method while the cause is unknown.

**What to preserve**

Never cut input validation at trust boundaries, error handling that prevents data loss,
security controls, accessibility basics, clarity at the call site, tests that fail when the
logic breaks, or anything the user explicitly requested.

**Make the change safe**

If the code you add causes one of these harms, the control is part of the request:

- A person receives another person's data.
- Access outlives an event that ends it, such as a password change.
- A caller can repeat without limit a request that costs money or sends a message.
- Client input makes the server contact internal systems.

Write the smallest control. Add a test that fails without it.
Report the control and its numbers. Never list it as skipped or as a user decision.
If it contradicts an explicit requirement, follow that requirement and report the conflict first.
This excludes harms the code already had and general hardening.

## When to ask the user

Choose the smallest implementation that satisfies every explicit requirement,
including requested dry-run, pagination, or compatibility.
If a routine assumption fits the request, state it briefly and continue.
Ask only when missing information affects correctness, scope, or authorization.
Respect the user's explicit choice the first time.
`go-code-refactor` owns baseline and generated-code decisions.

For new code, start the report with what changed and the gate result.
Never list a required contract test as an optional future improvement.
List each deliberate omission as `skipped: <X>, add when <Y>`.
Follow [go-style-core](../../go-style-core/SKILL.md#how-much-to-say) for report length.
For refactors, use the table in `assets/refactor-report.md`.

Include a runnable check for nontrivial logic: a branch, a loop, a parser, or a financial or security path.
For new functions and stubs, cover every clause of the [Contract Table](../../go-code/SKILL.md#contract-table).
For other changes, write one small test that fails when that logic breaks. A trivial change needs no new test.
Keep these tests in the final diff. The scope includes them, even if the request does not mention tests.
Skip tests for speculative requirements.
[go-testing](../../go-testing/SKILL.md#what-earns-a-test) decides which tests earn their place and their form.
