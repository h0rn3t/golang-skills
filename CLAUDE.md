@AGENTS.md

## Language

Reply to the user in Ukrainian. Use Ukrainian for plans, reasoning summaries,
specifications, reviews, code comments and user-facing messages.

Keep code identifiers, filenames, commands, package names and commit messages
in English.

## Prompt & Documentation Authoring Rules (ASD-STE100)

Apply these rules whenever you create, edit, or refactor `AGENTS.md`, `SKILL.md`, system prompts, or technical documentation.

### Vocabulary & Terminology
* **Preserve Technical Names:** Keep CLI commands, file paths, tool names, code snippets, and API endpoints unchanged.
* **One Word, One Meaning:** Do not use the same word as both a noun and a verb. Use *run a test* or *verify* instead of *test* as a verb.
* **No Synonyms:** Use one standard verb per action across all files. Always use *run* instead of *execute*, *launch*, or *invoke*.
* **Exact Modality:** Use **must** for mandatory rules, **must not** for prohibitions, and **can** for optional actions. Do not use *should*, *may*, *might*, or *could*.

### Grammar & Sentence Structure
* **Active Voice Only:** Always state the exact actor (*you*, *the script*, *the user*). Do not use passive voice.
* **Imperative Steps:** Start every procedural step with an imperative verb (for example: *Check*, *Read*, *Create*, *Stop*).
* **Single Action per Step:** Write only one instruction per sentence in procedures.
* **Word Limits:** Limit procedural steps to **20 words** per sentence. Limit descriptive text to **25 words** per sentence.
* **No `-ing` Openers:** Do not start clauses with gerunds or participles. Write *If you check the file...* instead of *When checking the file...*.
* **Short Noun Clusters:** Use a maximum of **3 consecutive nouns**. Break longer clusters with prepositions (for example: *error in the user session token*).
* **Explicit Conditions:** Format conditional steps strictly as `If [condition], [imperative action].`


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

