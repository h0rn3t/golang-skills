# Restraint Ladder

> Sources: github.com/DietrichGebert/ponytail; Go CodeReviewComments
> Authority: project policy for the ladder and the write rules
> Last verified: 2026-10-23 against go1.27.1

Apply these rules whenever you write Go code. The session-start hook prints
the text from the ladder to the end. For standard library replacements or
an audit, read [OVER-ENGINEERING.md](OVER-ENGINEERING.md).

## The Restraint Ladder

Read the affected code. Trace the execution path from start to finish.
Understand the problem before you apply the ladder.
Do not shorten the investigation to simplify the solution.

For each new type, layer, interface, option, helper, or import, start at step 1.
Choose the first option that meets the request and preserves each caller's remaining guarantees.

1. **Does this need to exist at all?** If the need is speculative, skip it.
   Explain the omission in one line (YAGNI). When refactoring, try deletion first.
2. **Can you reuse existing code?** Search the repository for a helper, type, or pattern.
   If it meets the requirements, reuse it.
3. **Does the standard library provide it?** Run `go doc <pkg>` to check.
   For steps 3 and 4, use [Reach For What Go Ships](OVER-ENGINEERING.md#reach-for-what-go-ships).
4. **Does a language or toolchain feature cover it?**
   - Prefer `go:embed` to an asset loader and struct tags to a hand-written marshaler.
   - Prefer a DB constraint to an app-side check.
   - Use `t.Cleanup` for teardown and `testing/synctest` instead of sleep-based waits.
   - Prefer a build tag to a runtime switch.
5. **Does a module in `go.mod` provide it?** Use that module.
   Do not add a module for a few lines of code.
   For dependency order, including `golang.org/x/...`, see [go-packages](../../go-packages/SKILL.md).
6. **Can it be one line?** Use one line.
7. **Implement the minimum that works.** Change as few files as possible.
   Add a file only if the existing file is hard to maintain.

Apply the ladder separately to each helper, type, and method. A required feature
does not justify every declaration that implements it. Judge the final diff, not the opening plan.

If two options work, choose the earlier one.
If that option makes the call site harder to read, choose the later one.
The [go-style-core](../../go-style-core/SKILL.md) priority order applies at every step.
Clarity comes first, then simplicity, then concision.

Every option must be correct on edge cases, even when the fix costs more lines.

**A bug fix is a root-cause fix.** A report names a symptom. Before the edit,
find every caller. Fix a shared invariant once where all affected paths meet.
When callers have different rules, keep the difference where the caller's
intent is known. A guard for one path can reject valid input on another.
[go-troubleshooting](../../go-troubleshooting/SKILL.md) owns the method while
the cause is still unknown.

**What to preserve**

- Keep input validation at trust boundaries, error handling that prevents data loss,
  and security controls. Removing a required bounds check introduces a bug.
- Preserve basic accessibility in user interfaces and clarity at the call site.
- Keep tests that fail when the logic breaks.
- Keep everything the user explicitly requested.

## When to ask the user

Choose the smallest implementation that satisfies every explicit requirement.
Keep requested behavior such as dry-run, pagination, and compatibility.
If a routine assumption fits the request, state it briefly and continue.
Ask only when missing information affects correctness, scope, or authorization.
Continue independent work while you wait.
Respect the user's explicit choice the first time.
`go-code-refactor` owns baseline and generated-code decisions.

For new code, start the report with the code and the gate result.
List each deliberate omission as `skipped: <X>, add when <Y>`.
Keep explanations of simplifications brief. Follow [go-style-core](../../go-style-core/SKILL.md#how-much-to-say) for report length.
If the user requests a report, walkthrough, or per-step notes, provide them in full.
For refactors, use the table in `assets/refactor-report.md`.

Include a runnable check for nontrivial logic, including branches, loops, parsers, and financial or security checks.
Skip tests for speculative requirements.
Use [go-testing](../../go-testing/SKILL.md#what-earns-a-test) to decide which tests to write and how to structure them.
Keep tests that fail when the logic breaks.
