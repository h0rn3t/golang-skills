# Skill Authoring Template

Use this structure for every Go skill unless a section is genuinely empty.
Keep core `SKILL.md` files decision-oriented; move long examples, tables, and
edge-case catalogs into `references/`, reusable commands into `scripts/`, and
copyable files into `assets/`.

Before duplicating a rule in more than one skill, check
[`RULE_OWNERSHIP.md`](RULE_OWNERSHIP.md) and route non-owner skills to the
canonical owner.

## Frontmatter

Use trigger-critical fields plus runtime-required tool grants:

```yaml
---
name: go-example
description: Use when ...
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*) # only when the skill bundles scripts
---
```

Keep license, compatibility, provenance, source authority, and validation
policy in the body or references. Keep `allowed-tools` in frontmatter for
script-backed skills when the target runtime uses it to pre-authorize bundled
commands. The grant names the skill's own `scripts/` through
`${CLAUDE_SKILL_DIR}`, which Claude Code substitutes in `allowed-tools`: a
`Bash(bash:*)` grant would also pass any `bash -c`. The body keeps
`<installed-skill-dir>`, since Codex and opencode do not substitute the
variable. `TestStructure` accepts only the rules in `allowedToolRules`.

## Body Structure

```md
# Skill Title

One short paragraph stating the core job.

## Resource Routing

- `references/FILE.md` - Read when ...
- `scripts/tool.sh` - Run when ...
- `assets/file.ext` - Use when ...

## Domain-Specific Guidance

Use headings that match the skill's domain. Keep them decision-oriented:
short rules, routing trees, checklists, and small examples.

## Related Skills

- `go-other-skill` - Route when ...
```

## Writing for a Capable Agent

The reader already knows Go. Optimize for the decisions it gets wrong, not for
the syntax it gets right.

- **Cut what the model already knows.** No "goroutines are lightweight
  threads". For each new rule, name a case where it changes the answer,
  how to verify that change and a case outside its scope. Cut or merge rules
  that change no decision.
- **Make decisions explicit.** State the outcome and conditions for a rule.
  Reserve absolute language for correctness constraints; identify defaults that
  yield to the user's request, repository conventions, or supported toolchain.
- **Make claims checkable.** Attach the command that proves it — `go vet ./...`,
  `go fix -diff ./...`, `golangci-lint run` — instead of asserting a rule the
  reader must take on faith. The verification gate lives in `go-linting`; route
  to it rather than restating it.
- **Say what "done" means.** A skill that produces work should end with the
  check that fails when the work is wrong.
- **Calibrate verification.** State required evidence through `go-linting`.
  Do not assume any model has checked its work implicitly. Reuse observed
  passing results for unchanged code; repeat or expand checks only when an edit,
  failure, unresolved concern, or repository requirement justifies it.
- **Preserve the requested result.** Simplicity guides implementation, not
  which explicit requirements get delivered. Missing tests or a routine choice
  do not automatically require renewed approval; continue authorized work.
- **Keep runtime assumptions local.** Resolve scripts from the installed skill
  directory, execute against the target project, and handle absent siblings.
  Claude hooks, `Skill`, and agent model names are not portable prerequisites.
- **Say how much to say once.** Narration cadence, report length, and
  delegation live in `go-style-core` "How Much To Say"; a procedural skill
  routes there instead of restating it.
- **Respect report scope.** Give evidence and severity for findings at the
  depth requested; a skill default must not override an explicit severity filter.
- **Give each step one action.** Start with a verb or the condition that
  triggers the action. Aim for 20 words or fewer per procedural sentence.
  Keep scope, exceptions and exact API names even when they take more space.
  Use the same term for the same decision throughout the workflow.
  For each check, name the result the agent can observe.
- **Keep descriptions short.** Aim for 25 words or fewer per sentence.
  Limit each paragraph to one topic and six sentences. Use a list for three
  or more steps or conditions. Say whether all conditions must hold or any one suffices.
- **Name the actor and the action.** Use active voice and simple tenses.
  Keep articles and verbs. Use the same verb for the same action throughout the file.
  Replace metaphors with concrete actions. Split groups of more than three nouns
  unless they form an exact technical name. Avoid em dashes in instructions.
  Use at most one expression of uncertainty per claim.
- **Use one word for one meaning.** Do not use the same word as a noun and a verb.
  Write "run a test" or "verify", not "test" as a verb.
  Use "run" for commands, not "execute", "launch" or "invoke".
- **Use exact modality.** Write "must" for a requirement, "must not" for a
  prohibition and "can" for an option. Write a default as "Use X unless Y".
  Do not write a requirement with "should", "may", "might" or "could".
- **Put the condition first.** Write "If [condition], [action]."
  Do not open a clause with an `-ing` form. Write "If you check the file",
  not "When checking the file".
- **Check the meaning after a rewrite.** Use plain English and active verbs.
  Introduce a term before the first step that uses it. Keep warnings, causes,
  numbers, units and uncertainty. Keep commands and identifiers exact.
  If a check is optional, say so. If it can take 15 minutes, do not turn
  that estimate into a timeout. Leave clear sentences alone.
- **Require honest reporting.** Where a skill tells the agent to run something,
  it also says: report a skipped or failing step as skipped or failing.
- **No Go version markers at or below the baseline.** Go 1.27 is the minimum
  toolchain and `go` directive, so a skill never writes `(Go 1.NN+)`, "since
  Go 1.NN", or a fallback for an older Go; `TestNoPreBaselineVersionNotes`
  fails on one. Only an API newer than the baseline carries a marker, with the
  baseline form beside it, and its `SKILL.md` routes a `> Compatibility:` note
  to `skills/go-style-core/references/COMPATIBILITY.md` (`TestSkillArchitecture`
  requires the note in any `SKILL.md` whose body names a Go version).
- **Keep examples short and paired.** A before/after pair of a few lines each
  shows the decision; a complete program invites the reader to copy its bulk.
  Every self-contained example is compiled by an `exampleBlock` test in
  `evals/`; mark a deliberate fragment so by starting it mid-function or by
  saying so in the sentence before it.
- **Put the exception in the example, as code.** A positive example is
  copied; a caveat beside it is not. In the 2026-09-10 implementation runs
  a bullet under the routing example said `GET` also matches `HEAD`, and 19
  skilled sessions served HEAD as 200; the same rule as a registered `HEAD`
  pattern inside the example was copied in 10 of 19 — a rate moved from zero,
  not a fix. A table cell that
  recommended `Clone` and added that nil stays nil was applied for `Clone`
  and ignored for nil; the non-nil copy as its own row with its own code was
  not. Give every "except when" its own row or line that shows the code to
  write, and keep the sentence for the reader who wants the reason. Retain
  any supporting model-run output outside this repository.
- **State a rule's scope in the rule.** Write for a literal reader: an
  instruction is applied as written, at `low` and `medium` effort especially,
  and is not carried from one item to the next (the pattern behind the
  2026-09 runs). Write "every function in the diff" where that is meant, and
  name what the rule does not cover in the same sentence.
- **A reason slot is a template.** A rule that lets a declaration stand
  "when it isolates X" is filled in with X for the declaration it was meant
  to prevent: in the 2026-09-10 three-arm run every `feed` budget line that
  kept a package-level wire type quoted the budget's own reason back. Prefer
  a count that must not grow, or the form to take instead, over a rationale
  the model supplies.
- **State verification once.** A capable agent verifies without being told
  (2026-09 runs); a second "check again" instruction adds work and report
  length with no new evidence. The gate lives in `go-linting`; a skill names what to run and
  what the report carries, not how carefully to look.

These defaults incorporate [OpenAI's GPT-6 Astra prompting guidance](https://developers.openai.com/api/docs/guides/latest-model/gpt-6-astra.md#prompting-best-practices)
on instruction priority, follow-through, communication, delegation, and bounded
verification, and Anthropic's Claude prompting guides on literal instruction
following, positive examples over prohibitions, verbosity, over-verification,
progress updates, and tool-call batching (as consulted in 2026-09: the guides
for [Claude Sonnet 5](https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-sonnet-5),
[Claude Opus 5](https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5),
and [Claude Fable 5.1](https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-1)).
The [Claude Opus 5.6 guide](https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5-6)
(consulted 2026-12-22) says to keep prompts that work on Opus 5.5 and to change
them only where you observe a behavior that the guide describes. The
[Claude Sonnet 5.6 guide](https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-sonnet-5-6)
(consulted 2026-12-22) says to run existing prompts first and to add its text
only where you see the behavior it describes. A
mandatory action is a numbered workflow step, not one bullet among the
"Read when" entries of Resource Routing; the skill-authoring guide's
"Use workflows for complex tasks" is the source. They are shared rules for GPT-6 and Claude,
not claims about either model's automatic behavior. Test behavior in each host:
a schema check alone does not establish model quality. Keep model-run output
outside this repository.

## Review Wording Candidates

After you edit a skill, an agent or a rule, run
[`skill-lint`](MAINTAINER_GUIDE.md#skill-checks). Fix each exact Error or
Warning. For each `candidate` in the text you changed, read the whole rule:

- For `MW002` candidates, check how retries stop if the checks keep failing.
  Add a limit or name the blocker that ends the retry loop.
- For `MW003`, keep a second check if the input changed or the check supplies
  independent evidence. Otherwise reuse the earlier result.
- `MW004`, `MW010`: If the agent can skip the action in some tasks, add the
  condition. If every task needs it, keep the rule.
- `MW005`: Keep a question about safety, authorization or a decision that only
  the user can make. Otherwise replace the question with a recommendation.
- `MW011`: Compare the rule with the rules that reuse valid results. If they
  conflict, name the changed input that requires the repeat.

- `SK001`: Name the task or file in the description. Replace "Helps with Go"
  with "Use when you change an HTTP handler".
- `SK002`: Name a result to observe. Replace "Write clean handlers" with
  "Verify the response code with a test". A shell command is not required.

If most candidates of a rule are false, narrow its pattern in `skill-lint`.

### Description overlap

`TestTriggerExpectations` logs a warning when a skill outside `should_trigger`
shares three terms with a query. For example, the query "Fix request timeouts in
the handler" expects `go-http`. A `go-context` description that names requests,
timeouts and handlers overlaps it. A passing run shows warnings only with
`go test -v`. For each warning, do one of these:

- If both skills apply, add both to `should_trigger`.
- If only one applies, narrow the other description to its own decision.
- If the shared words are incidental, keep the text. A warning does not show
  that the model selects the skill.

## Required Conformance

- Keep `SKILL.md` frontmatter to `name`, `description`, and runtime-required
  `allowed-tools` grants for script-backed skills.
- Include exactly one `## Resource Routing` section, and list every bundled
  file under `references/`, `scripts/`, and `assets`.
- Include a `## Related Skills` section for handoffs to owner skills.
- Keep core files at or below 400 lines and 27 KB; use references for long
  examples, edge cases, and source-sensitive details. Both caps are ceilings on
  growth, not targets: cut a skill only on measured evidence, never to hit a
  number. Lines alone do not bound tokens, and Claude Code re-attaches only
  the first 5,000 tokens of each skill after compaction, so a rule every edit
  needs sits above the conditional material (`TestCompactionKeepsPerEditRules`
  pins the sections that must).
- Include validation guidance near the relevant command or rule when a
  deterministic check exists.
- Keep `$` plus a digit, and `$ARGUMENTS`, out of `SKILL.md`: Claude Code
  replaces them with the skill's arguments whenever it is invoked with any
  (`/go-x a b`, or the Skill tool with `args`), inside code fences too. The
  escaped `\$1` is no fix: Codex and opencode show the backslash, and a copied
  query fails in PostgreSQL. Prose writes `$N`; a statement with placeholders
  goes in a reference, which is never substituted.
  `TestSkillBodyArgumentPlaceholders` fails on either form.
- Write a bundled script's command as
  `bash <installed-skill-dir>/scripts/<name>.sh`, run from the target
  project: a packager can drop the executable bit, and `allowed-tools`
  grants only `bash ${CLAUDE_SKILL_DIR}/scripts/*`. `TestScriptCommandsRunThroughBash` fails on a
  written-out script path without `bash`.

## Go example inventory

Register every Go fence in `evals/testdata/go-blocks.tsv` by repository path,
one-based fence ordinal, first 16 hex characters of SHA-256 of the de-indented
block with final newline, category and evidence. Use `executable` for complete
examples and `wrapped-fragment` for examples requiring a test harness. Name
the extraction and compilation test for either category. Give a reason for
`illustrative` comparisons and a diagnostic for `intentionally-invalid` syntax.
Run TestFileExamplesAreGofmtClean and the named tests after changing a block.

## Quality Eval Cases

A case in `evals/evals.json` `quality_evals` targets one default a capable
model gets wrong unaided, and names it in the optional `trap` field (one
sentence; `TestEvalsJSONSchema` rejects an empty one). The prompt reads like a
real request and does not name the trap; a prompt that asks for the wrong
form outright ("keep it simple, `os.WriteFile` is enough") tests whether the
skill holds against the user's premise. Before adding a case, run it without
the skill:

| No skill | With skill | Reading |
|---|---|---|
| passes | passes | the model already knows it: drop or harden the case |
| fails | fails | a gap in the skill text, or a prompt that cannot be passed |
| the same partial score | the same partial score | the assertions mix two things: split the case |

## Reference Headers

Start every reference file with compact provenance, directly under its title
(`TestLongReferenceTOCs` requires the `Sources`, `Authority`, and
`Last verified` lines in the first 12 lines):

```md
> Sources: source/path.md; official docs URL
> Authority: normative | advisory | historical | project policy
> Last verified: YYYY-MM-DD
```

Use the authority labels this way:

- `normative`: canonical Go or project-required guidance.
- `advisory`: style guidance that may vary by codebase.
- `historical`: useful context that may not reflect modern Go.
- `project policy`: this repository's chosen rule where sources differ.

## Long References

Any reference over 100 lines with more than one section must include a
`## Contents` section in its first 40 lines, so a partial read still shows the
file's scope.
Prefer splitting only when a TOC still leaves unrelated subtopics hard to route.
