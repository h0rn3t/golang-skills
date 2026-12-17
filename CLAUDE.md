@AGENTS.md

## Language

Reply to the user in Ukrainian. Use Ukrainian for plans, reasoning summaries,
specifications, reviews, code comments and user-facing messages.

Keep code identifiers, filenames, commands, package names and commit messages
in English.

## Go work in Claude Code

Before the first Go edit, load the router, `go-style-core` and the skills
that own the task in one message. Use `go-code-refactor` for refactors that
preserve behavior. For other Go edits, use `go-code`.
Select the owners from the router's “Route Before The First Edit” table.

Finish with the [verification gate](skills/go-linting/SKILL.md#verification-gate).
If a hook blocks an edit or rejects a result, check the
[hook rules and session state](docs/MAINTAINER_GUIDE.md#claude-code-hooks).

Before you claim that a wording change improves results, compare the old
and new versions with [abrun](docs/MAINTAINER_GUIDE.md#model-evaluations).
Keep the raw results outside the repository. Use measurements to justify
cuts. The line limit sets a maximum.
