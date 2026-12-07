# Instruction Ablation

> Sources: project policy; the A/B method of this plugin's `evals/cmd/abrun`
> Authority: project policy for converting agent prose to checks and for keeping the rest
> Last verified: 2026-12-07

Use when the user asks to shrink the agent-facing text of a repository —
`AGENTS.md`, `CLAUDE.md`, skills, Cursor rules, architecture and spec docs
written for agents — by turning what can be checked into code and proving by
measurement what the rest is worth. It is an update request: it deletes text.
The model runs in step 3 cost tokens; state their count (conditions × tasks ×
repeats) and get the user's go-ahead before starting them.

## 1. Inventory

List every agent-facing file with its size in bytes and whether it is always
loaded, loaded by path, or loaded on demand. Split each file into claims and
put each claim in one class:

| Class | Test | Action |
|---|---|---|
| Restates code or types | The source, a type, a signature, or `go doc` already says it | Delete |
| Mechanically checkable | A compiler, a typed API, a linter rule, a test, or a CI step could fail when it breaks | Convert, then delete the prose |
| Expert judgment | No check can decide it; a wrong call costs a bug or a review round | Keep only in its shortest form, pending step 3 |

Record the class with the claim's file and line; the table is the audit's
evidence.

## 2. Convert, Then Cut

1. For each checkable claim, add the check first: a `golangci-lint` rule
   (`depguard`, `forbidigo`, `revive` and similar in the repository's config),
   an unexported type or constructor that makes the wrong call fail to
   compile, a test (an architecture test that walks `go list -deps` is a
   common one), or a CI or hook step. Show it failing on a deliberate
   violation, then passing on the tree.
2. Replace the prose with nothing, or with one line naming the check when an
   agent must know to run it (see "Enforced rules name their check" in
   [SKILL.md](../SKILL.md#workflow)).
3. Delete the restating claims.
4. Cut the root guide to what no check catches. The result of this step is
   condition B's text (below); the untouched originals are condition A.

## 3. Blind Ablation

Run this before keeping any remaining text.

1. **Pick tasks.** One or two real tasks from the repository's history (a
   merged change with its tests is the best source), each with an objective
   rubric and stress tests: hidden tests the session never sees, edge cases,
   the checks added in step 2.
2. **Fix the cut rule before the first run** and write it down, for example:
   "drop the larger text set unless its median score beats the smaller set's
   by at least 2 points". Do not change it after seeing results.
3. **Conditions**, each on a clean commit (or worktree) that differs from the
   others **only** in the text under test:
   - **A**: the full current instructions and skills.
   - **B**: only the domain instructions left after step 2.
   - **C**: a minimal root guide only: build and test commands, no skills,
     no extra docs.
   Disable the user's own memory and instruction files in every run (for
   Claude Code, `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1` and
   `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` with the condition's guide passed
   explicitly), so a condition holds only its own text.
4. **Run three fresh, isolated repeats per condition per task**: a new
   headless session (`claude -p`, `codex exec`) in its own checkout, same
   model, same effort, same tool permissions.
5. **Audit the transcripts for leaks.** For each run, list the files the
   agent actually opened, separately from what sat in its system prompt.
   A condition C run that read a skill file from disk, or any run that read
   the hidden tests or another condition's tree, is void: fix the isolation
   and rerun it.
6. **Grade blind.** Collect only the diff and the built artifacts; strip
   branch names, SHAs, commit messages, and the agent's notes. Score with the
   automated stress tests and with a separate judge model that sees the
   rubric and the anonymized diff, never the condition label.

## 4. Report and Cut

Give one table: task, condition, the three scores, median, stress tests
passed, input and output tokens. Then list:

- each instruction file and skill no run opened;
- where extra text hurt (A or B below C) and where it helped, with the
  margin against the cut rule;
- the deletions the cut rule requires, made in the same change.

A mistake that repeats across runs becomes a test, a linter rule, or a typed
API, not a new paragraph. Keep the raw run output outside the repository and
cite its location in the report.
