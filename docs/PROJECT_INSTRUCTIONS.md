# Project Instructions Template

Choose the block for your client. If the team uses several clients, put
each block in the file that its client reads. The router selects the skills
for the task. `go-style-core` provides the Go idiom card.

## Claude Code with the plugin

In the project's `CLAUDE.md`:

```markdown
## Go work

For a review, start with `golang-skills:go-code-review`.
For an unexplained failure or slowdown, start with `golang-skills:go-troubleshooting`.
Keep both tasks read-only unless the user asks for fixes.

If the user asks for fixes, finish the review or confirm the cause first.
Then use the router to select skills for the edits.
After the edits, recheck the findings or try to reproduce the problem.
For a known bottleneck, include `golang-skills:go-performance`.
For dependencies, include `golang-skills:go-packages`.

Before the first Go edit, load these skills in one message.
This also applies if you change only `go.mod`, `go.sum` or `go.work`.

1. Load the router with the Skill tool: `golang-skills:go-code` to write or
   fix Go, `golang-skills:go-code-refactor` for a behavior-preserving refactor.
2. For documented local bodies use the complete embedded rules in go-code.
   Otherwise load `golang-skills:go-style-core`. Recheck scope before each edit.
3. Load only the owner skills the router's "Route Before The First Edit" table
   names for this task, never the whole pack.

Close with the router's verification gate.
```

The plugin registers each skill as `golang-skills:<name>`, so the block uses
those names; the `name` field in each `SKILL.md` stays bare (`go-code`) for
the other clients. The plugin's hooks enforce the same order:

- `hooks/go-prompt-routing.sh` names the router for a prompt that asks for Go
  work, including a prompt that only names a router (`use go-code`,
  `/opsx:apply add-auth /go-code`), with the router alone for confirmed local bodies.
  Full implementation prompts name the router and `go-style-core` in one line, then `go-testing` and the owners the
  target's code points at, and `go-performance` when the prompt asks for
  speed; a review prompt gets `go-code-review` alone.
- `hooks/go-code-routing.sh` holds every `.go` edit until a router,
  style rules (embedded or `go-style-core`) and the owners the edit's
  content points at are recorded. A session with no router is told which one to
  load. A retry without the loads is blocked again; a third retry of the same
  edit with nothing loaded in between stops the session with the reason
  instead of a third block. A skill missing from the plugin copy is reported,
  not required. `GOLANG_SKILLS_ROUTING_GATE=off` switches the gate off.
- `hooks/go-subagent-routing.sh` explains the local route at session start in a Go
  directory. Subagents that may write Go load `go-code` and
  `go-style-core` in one message, before the first edit. `go-verify`,
  Explore, claude-code-guide, and statusline-setup hear nothing.

The hooks catch a skipped load after the fact; the instruction gets the loads
into the first message, which saves the blocked turn.

Claude Code with the skills copied into `~/.claude/skills/` instead of the
plugin runs none of these hooks and registers bare names: use the block above
with `go-code`, `go-code-refactor`, and `go-style-core`.

## OpenCode + Muse Spark (1.3)

OpenCode discovers skills from its home-derived directories, by default
`~/.config/opencode/skills/go-*/` (also `~/.opencode`, `~/.claude`,
`~/.agents`). Install the pack there and start a new session. Without the
plugin below there are no hooks: the `go-check-receipt.sh` /
`hook_credit=true` flow does not apply (opencode runs the normal
`go-linting` gate directly).

opencode 2 runs the Claude Code hooks through
`hooks/opencode/golang-skills.ts`: symlink it into
`~/.config/opencode/plugins/` (or a project's `.opencode/plugins/`; set
`GOLANG_SKILLS_ROOT` to the plugin checkout when you copy it instead). It
needs bash and Go, like the hooks. With it the routing note, the skill-load
gate, the edit checks and their receipts behave as in Claude Code; only the
Stop check of the final message has no opencode event. The block below still
saves the blocked first edit.

In the project's `AGENTS.md` (the file OpenCode reads for project
instructions):

```markdown
## Go work (OpenCode + Muse Spark)

The golang-skills pack is installed in `~/.config/opencode/skills`.
For a review, start with `go-code-review`.
For an unexplained failure or slowdown, start with `go-troubleshooting`.
Keep both tasks read-only unless the user asks for fixes.

If the user asks for fixes, finish the review or confirm the cause first.
Then use the router to select skills for the edits.
After the edits, recheck the findings or try to reproduce the problem.
For a known bottleneck, include `go-performance`.
For dependencies, include `go-packages`.

Before the first Go edit, load these skills in one message.
This also applies if you change only `go.mod`, `go.sum` or `go.work`.

1. Load the router with the skill tool: `go-code` to write or fix Go,
   `go-code-refactor` for a behavior-preserving refactor.
   If the tool is unavailable, read the router's full `SKILL.md` under
   `~/.config/opencode/skills/`.
2. For documented local bodies use the complete embedded rules in go-code.
   Otherwise load `go-style-core`. Recheck scope before each edit.
3. Load only the owner skills the router's "Route Before The First Edit" table
   names for this task, never the whole pack. Wait for all loads before editing.

Before the first edit, name the skills you loaded.
Finish with the router's verification gate. Without the plugin, run the checks directly.

- `gofmt -l`, `go vet`, `go test -race`, `golangci-lint` from the target module.
- Report each as `pass` / `fail` / `unavailable (reason)`. A missing result cannot count as a pass.
- Without the plugin, do not wait for a hook receipt.
- Bundled checks run as `bash <installed-skill-dir>/../go-<area>/scripts/*.sh`.
- Keep a routine edit in this session. Do not start subagents just to repeat a check.
```

Replace `~/.config/opencode/skills` with the install directory when it
differs. The batch load in one message matters for Spark: sequential
load-then-edit turns cost one skipped load into a failed edit, and the
`agent.build.steps` ceiling in `opencode.json` punishes the retry loop.

## Clients without these hooks

Native Codex and Cursor plugins are described in [Host Plugins](HOST_PLUGINS.md).
Codex's plugin supplies routing notes and post-edit checks but no skill-load
gate; the block below remains useful for project-required routing. Cursor's
plugin installs the equivalent Go routing rule automatically, and so does the
Antigravity CLI plugin, which adds post-edit checks. The directory
installs described below still need project instructions.

Codex, GitHub Copilot, Cursor, and any other client that reads the
skills from a directory. In `AGENTS.md`, or the file the client reads for project
instructions:

```markdown
## Go work

The golang-skills pack is installed in `<skills>` (for example
`~/.agents/skills`).

For a review, start with `go-code-review`.
For an unexplained failure or slowdown, start with `go-troubleshooting`.
Keep both tasks read-only unless the user asks for fixes.

If the user asks for fixes, finish the review or confirm the cause first.
Then use the router to select skills for the edits.
After the edits, recheck the findings or try to reproduce the problem.
For a known bottleneck, include `go-performance`.
For dependencies, include `go-packages`.

Before the first Go edit, read each file below in full.
This also applies if you change only `go.mod`, `go.sum` or `go.work`.

1. The router: `<skills>/go-code/SKILL.md` to write or fix Go, or
   `<skills>/go-code-refactor/SKILL.md` for a behavior-preserving refactor.
2. For documented local bodies use the complete embedded rules in go-code.
   Otherwise read `<skills>/go-style-core/SKILL.md`. Recheck scope before each edit.
3. Only the owner skills the router's routing table names for this task,
   never the whole pack.

Before the first edit, name the skills you read.
```

Replace `<skills>` with the install directory from the
[README](../README.md#installation) table. Nothing blocks an edit in these
clients, so the instruction is the whole mechanism, and the last line makes a
skipped load visible in the reply rather than only in the transcript. Codex
also takes an explicit `$go-code <task>`.

Cursor applies a project rule without a model choosing it: save the same
block as `.cursor/rules/go-skills.mdc` under this frontmatter, so every
request in a Go project starts with it.

```markdown
---
description: Route Go edits through the golang-skills router
alwaysApply: true
---
```
