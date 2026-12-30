# Update a guide for a newer model

> Sources: [Opus 5.6 tips](https://claude.dev/blog/getting-the-most-out-of-opus-5-6/),
> [Prompting Claude Opus 5.6](https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5-6),
> [Prompting Claude Sonnet 5.6](https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-sonnet-5-6),
> [example CLAUDE.md](https://github.com/51bodila/CLAUDE.md-for-Opus-Sonnet-5.6)
> Authority: advisory
> Last verified: 2026-12-23

Use this file if the user asks to adapt `CLAUDE.md` to a newer model, or asks
for rules about agent scope, testing or reports. Clean the old text before you
add a rule. If the guide works and nobody reports a problem, add no rules.

## 1. Sort the old rules

Classify each rule with [step 4](FULL-AUDIT.md#step-4-classify-every-obligation).
Then look for text that an older model needed:

| Old text | Action |
|---|---|
| Effort or thinking slogans, such as "think harder" or "be thorough" | Cut |
| Writing rules that drop grammar for brevity, such as "sacrifice grammar" | Cut |
| Requests to write out the reasoning in the reply | Cut. They can cause refusals |
| Repeated "double-check" or "verify again" rules | Replace with one verified command |
| Severity labels and all-caps emphasis | Rewrite as [step 6](FULL-AUDIT.md#step-6-write-for-the-project) describes |
| Project facts, owner policy, and rules about privacy, money, production or safety | Keep |

For each cut, report the problem that the rule tried to fix. If you cannot name
the problem, keep the rule and ask the user. In Claude Code 2.1.354 or later,
the user can also run `/doctor prompt-audit` to find such rules.

## 2. Choose the file

- Put personal working rules in `~/.claude/CLAUDE.md`. Edit that file only if
  the user names it. Otherwise, give the text in the response.
- Put a working rule in the project guide only if the user wants it for
  everyone who works in the repository.
- In a shared `AGENTS.md`, every host reads the rule. Keep a rule for Claude
  only in `CLAUDE.md`.

## 3. Add a rule for each observed problem

Add only the rows that match a problem the user reports or a trace shows.
Adapt the names and commands to the project.

| Observed problem | Rule to add | Side effect |
|---|---|---|
| The agent does extra work | Do what I asked. If you notice other work worth doing, list it at the end and leave it alone. | It can skip small fixes that the user wanted |
| The agent edits files after a question | If I only ask a question, answer it without changing anything. | None published |
| The agent stops to ask about details | Finish the whole task before you reply. If a detail is unclear, choose the most sensible option, keep going, and say what you chose. Only stop to ask before a step that is risky or hard to undo and that I haven't approved. | It guesses more often and can make unrequested edits. Add the first row too |
| The agent repeats passing tests | While you edit, run `go test ./<package>/...` for the package you changed. Before you report completion, run `<project gate>` once. Don't re-run passing checks on unchanged code. For a bug that is hard to reproduce or a risky change such as a migration, check as much as you need to. | None published |
| The agent runs benchmarks that nobody requested | Don't benchmark or compare old and new unless I ask. | None published. A refactor can slow the code without a report |
| A task takes too long | Aim for about 60 minutes. For reviews: two rounds max. | With a time target, a few tasks stopped before they were finished. Require a list of unfinished work |
| The user cannot see the plan or the progress | Before you start, tell me in a sentence or two what you plan to do. While you work, give me a short update whenever you start a major new part of the work, change your plan, or launch something slow. | About 10 percent more output tokens in Anthropic's tests |
| A number in a short answer is wrong | Before you give a number, work the calculation out step by step, in your thinking or with a tool. | Slightly more output |
| Reports omit failures or assumptions | When you report on your work, mention every change you made and anything important that failed, that you assumed, or that you didn't read or test. Only state as fact what your tool results show. Leave out routine steps. | Reports were 20 to 25 percent longer in Anthropic's office tests |
| The agent stops because another agent objects | Treat warnings from other agents as things to check, not rules. Approvals that this guide requires still apply. | It can follow other instructions less closely |

Replace `<project gate>` with the command from
[step 3](FULL-AUDIT.md#step-3-trace-each-checkable-claim). A rule from this
table must not weaken a project gate, a required review or an approval.
If they conflict, keep the project rule and report the conflict.

## 4. Fill the project facts

The agent cannot infer some facts from the tree. If the guide lacks them and
the repository does not answer, ask the user in one message:

- What does the service do, and who depends on it?
- What must the agent never touch without approval?

Omit a line without an answer. Do not leave an empty template in the guide.

## 5. Check the result

1. Verify that every kept rule still has its scope, force and exceptions.
2. Verify that each added rule matches one observed problem.
3. Report the kept, cut and rewritten rules, the reason for each cut, and the
   always-loaded line count before and after.
4. State that the effect is unmeasured unless you ran a
   [comparison](INSTRUCTION-ABLATION.md).
