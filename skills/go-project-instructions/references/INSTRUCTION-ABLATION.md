# Instruction Ablation

> Sources: project policy, this plugin's `evals/cmd/abrun`, and published
> [context-file](https://arxiv.org/abs/2602.11988)
> [ablations](https://arxiv.org/abs/2607.27250) and
> [rule experiments](https://arxiv.org/abs/2604.11088),
> [stale guides](https://arxiv.org/abs/2610.30571), and
> [policy wording](https://arxiv.org/abs/2611.04367)
> Authority: project policy for converting agent prose to checks and for keeping the rest
> Last verified: 2026-12-11

Use when comparing agent instructions for quality and cost. Skip check
conversion when the experiment concerns wording or routing alone. Follow the scope and
mode in [SKILL.md](../SKILL.md#workflow). For model-driven evaluation, include
task runs (models × conditions × tasks × repeats), judge calls, and
calibration in the run budget. Confirm the budget if the user has yet to
authorize model runs.

## Contents

- [1. Inventory](#1-inventory)
- [2. Convert and build candidates](#2-convert-and-build-candidates)
- [3. Blind ablation](#3-blind-ablation)
- [4. Report and cut](#4-report-and-cut)

## 1. Inventory

List the in-scope agent-facing files with their sizes in bytes and how each
host loads them. Record each claim, source file and line, applicable scope,
and class.

| Class | Test | Action |
|---|---|---|
| Restates code or types | The source, type, signature, or `go doc` already says it | Remove the restatement after checking that it adds no obligation |
| Mechanically checkable | A compiler, typed API, linter, test, or CI step can fail when it breaks | Verify equivalent enforcement before removing the prose |
| Expert judgment | Correctness depends on a decision the checks cannot make | Preserve the meaning and test any proposed reduction |

Mark explicit policy and mandatory constraints separately from the class.
Keep them in every candidate unless an equivalent check covers the same
scope or the owner explicitly authorizes changing the policy. Keep the
entry point to any replacement check the agent must run.

A short prohibition with a reason can clarify a genuine guardrail.
Preserve the force, scope, and exceptions of each rule. The results from
Claude Code with Opus 4.6 on SWE-bench Verified offer a phrasing heuristic.
Measure the rule with its peers before generalizing to these target models.

## 2. Convert and build candidates

1. For each checkable claim, verify an existing equivalent check or add one
   where authorized. Use a compiler constraint, linter, test, or CI step
   reached by the project's normal verification flow. Show the check
   rejecting a deliberate violation and accepting the valid tree.
2. Keep a line naming the check when the agent needs it. Prepare text
   candidates from the inventory and record each proposed edit. Keep these
   candidates outside the live guides until the decision in step 4.
3. For each evaluation task, give every condition the same code, tests
   available to the agent, and working replacement checks. If a new check
   cannot run against the task's starting snapshot, choose a compatible
   task or report the affected claim as untested.

## 3. Blind ablation

1. **Pick tasks.** Use one or two real changes as a starting sample. Freeze
   the task prompt, pre-change snapshot, rubric, and mandatory hidden tests.
   Map each proposed deletion or rewrite, across all conditions, to a
   task that puts the rule at stake and an observable outcome that
   distinguishes compliance from violation. Keep unexercised claims
   unchanged in every candidate and report them as untested.
2. **Define conditions.** Compare A (original text), B (converted and
   shortened text), and C (minimal guidance). C retains the commands,
   protected policy, and untested claims that apply to the task.
   For routing, add D (B with workflow details linked on
   demand). For repeated errors, add E (B with one verified corrective
   instruction). Compare D and E separately against B. Budget only the
   relevant variants. In every condition, keep the task, available tools,
   and permissions fixed. Vary only
   the selected instruction and skill content.
   Pair each routed task with unrelated work. Check that the procedure
   was loaded and followed before the affected action and that unrelated
   work avoided loading it. Score actual behavior as well as file reads.
   Reserve unseen tasks for confirmation before generalizing pilot results.
3. **Fix the decision rule before task runs.** Require every valid repeat
   of a candidate to pass mandatory tests, respect protected policy and
   stay within scope. Grade passing solutions with a fixed scale and rubric.
   Require each candidate's median to match or exceed the original
   within a predeclared margin per task and model. Among eligible
   candidates prefer lower cost per successful task. Define success,
   task weights and the minimum useful saving before collecting results.
   Use several fixed diffs spanning the rubric, each scored five times, to estimate
   judge repeatability. Set the margin above the observed scoring spread
   and within the largest acceptable quality loss. If there is no such
   margin, improve the rubric or report the result as inconclusive.
   Track variation between independent task runs separately. Treat three
   repeats as a screen for large, consistent effects.
4. **Isolate every repeat.** Copy the same pre-change snapshot into a
   fresh temporary directory. Start without the source repository's
   `.git`, remotes, or Git object store. If a tool requires Git, initialize
   a fresh repository in the copy. Keep the reference patch, hidden
   tests, judge files, and other runs outside the agent's accessible
   filesystem. Limit tool and network access to what the task needs.
   Keep the source checkout, branch, and workspace policy intact.
5. **Run each model as a separate experiment.** Use the same task prompts,
   rubric, and condition texts for both hosts. Within each host, pin and
   record the CLI version, resolved model, effort, and permissions. Start
   with three fresh sessions per task and condition. Use the native
   instruction files or inject the condition's complete text in the same
   way for every run on that host. Record the delivery method. Explicit
   injection measures supplied text. Use native discovery for claims
   about startup loading or path-scoped behavior.

   | Host and target | Model selection | Isolation |
   |---|---|---|
   | Codex, GPT-6.3 Astra | `codex exec -m gpt-6.3-astra` | Use a clean home, `CODEX_HOME`, and XDG directories. Allow only intentional instructions and skills. This repository's `evals/cmd/abrun/codex.go` uses this pattern. |
   | Claude Code, Claude Opus 5.5 | `claude -p --model claude-opus-5-5` | Use a clean home and `CLAUDE_CONFIG_DIR`. Disable auto memory. For explicit injection, `--bare` suppresses native discovery and should be used consistently across conditions. For native discovery, enable only the selected guides, scoped rules, and skills. |

   Verify the effective model from runner metadata. Record missing or
   unverifiable model evidence. Exclude unverified and fallback runs
   from conclusions about the requested model.
   Compare all selected variants within each model. For shared guides,
   require the proposed package to pass on both models.
   [Codex models](https://learn.chatgpt.com/docs/models) ·
   [Claude models](https://platform.claude.com/docs/en/models/overview) ·
   [Claude Code CLI](https://code.claude.com/docs/en/cli-reference)
6. **Verify the context and grade blind.** Check startup context and later
   instruction or skill loads separately from tool reads. Invalidate a
   repeat with leaked instructions, hidden tests, reference answers, or
   cross-run data. Fix the isolation before retrying. Run hidden tests in
   the grading environment against the result. Give a separate judge the
   rubric and anonymized diff with condition and model labels, commit
   metadata, and agent notes removed. Treat a valid task failure as an
   outcome. Retry invalid runs under the predeclared budget.

## 4. Report and cut

For each model and condition, divide total cost of all valid attempts
(including failures) by successful attempts on the same task mix. With
zero successes report no viable result. Account for invalid runs,
calibration and judging separately in total experiment spend. Use billed
cost or documented rates with cache accounting. When rates or usage are
missing, report available counts and leave cost unverified.

Track first-pass success, tool calls, time to first correct edit when
observable, unnecessary edits and required checks actually run. Compare
whole-session usage, including later reads and retries. A shorter guide
can increase total work. Keep the original if savings are uncertain or
one host regresses. Treat a host-specific exception as a new candidate.

Report the model and CLI, task, condition, individual scores, median,
mandatory test failures, and input and output tokens. Include the decision
margin and judge calibration spread, within-condition variation, actual
context loaded, invalid runs, and any missing model series. Keep raw
artifacts outside the repository and cite their location.

Apply the decision only to the exact tested package and within authorized
scope. To attribute an effect to one rule or remove it from a different
package, run a targeted comparison with only that rule changed in the
intended surrounding instructions. A task touching a rule's area is evidence
of applicability. Attribution requires an observed outcome tied to the rule.
Keep the current text where the evidence is inconclusive or a required model
series is missing. Report policy that still lacks an equivalent check.
