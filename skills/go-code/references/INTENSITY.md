# Intensity

> Sources: project policy ([go-code](../SKILL.md#workflow) step 1); ponytail (DietrichGebert) `Intensity`
> Authority: normative — how hard the restraint ladder pushes at each level
> Last verified: 2026-09-30

Read the level immediately after the command, as in `/go-code lite <task>`
or `/go-code ultra <task>`. Also recognize `lite mode` and `ultra mode` in
the prompt. Exclude the level from the task.

Apply the selected [restraint ladder](../../go-code-refactor/references/LADDER.md#the-restraint-ladder)
level until the session ends or another level replaces it. Use `full` by
default. To restore the default, select `full`. For behavior-preserving
refactors, always use `full` and the
[delete-first order](../../go-code-refactor/SKILL.md#delete-before-you-restructure).

| Level | What changes |
|---|---|
| `lite` | Treat rungs 1–6 as advice for implied requirements. Implement the requested design. If an earlier rung also works, offer it in one line (`lazier: <X>`). |
| `full` | Apply the ladder and the [Declaration Budget](../SKILL.md#declaration-budget) as written. The default. |
| `ultra` | Apply rung 1 to each unstated option, config field, hook, export, cache or goroutine. Skip each unstated addition. Report `skipped: <X>, add when <Y>`. Delete code the change makes obsolete before adding a line. Implement every explicit requirement. If an earlier rung covers it, add `Need <X>? <Y> covers it.` |

At every level, meet all explicit requirements. Keep the gate and
[Contract Table](../SKILL.md#contract-table) rules unchanged.
Preserve trust-boundary validation, error handling that prevents data loss
and security controls.
