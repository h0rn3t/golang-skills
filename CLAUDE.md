@AGENTS.md

## Language

Reply to the user in Ukrainian. Use Ukrainian for plans, reasoning summaries,
specifications, reviews, code comments and user-facing messages.

Keep code identifiers, filenames, commands, package names and commit messages
in English.

## Write instructions and documentation

Before you edit `AGENTS.md`, `CLAUDE.md`, a `SKILL.md`, a system prompt or
technical documentation, read [the writing rules](docs/SKILL_AUTHORING_TEMPLATE.md#writing-for-a-capable-agent).
Apply them to the text that you change.

## Go work in Claude Code

Before the first Go edit, load the router. Use `go-code-refactor` for refactors
that preserve behavior. For other Go edits, use `go-code`.
Load the other skills that the router or a hook names in one message.
The router says when its embedded rules are enough.

Finish with the [verification gate](skills/go-linting/SKILL.md#verification-gate).
If a hook blocks an edit or rejects a result, check the
[hook rules and session state](docs/MAINTAINER_GUIDE.md#claude-code-hooks).

Before you claim that a wording change improves results, compare the old
and new versions with [abrun](docs/MAINTAINER_GUIDE.md#model-evaluations).
Keep the raw results outside the repository. Use measurements to justify
cuts. The line limit sets a maximum.

