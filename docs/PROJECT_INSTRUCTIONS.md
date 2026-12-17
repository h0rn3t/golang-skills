# Project Instructions Template

A short block for a work project's instruction file, so the first Go edit
starts from the router and `go-style-core`, which carries the idiom card,
instead of depending on the model to pick them. Paste the block for the client the team
uses; a team on several clients keeps both, one per file.

## Claude Code with the plugin

In the project's `CLAUDE.md`:

```markdown
## Go work

Start reviews with `golang-skills:go-code-review` and unexplained failures or slowness
with `golang-skills:go-troubleshooting`. Keep both read-only unless fixes are requested.
Finish the review or confirm the cause first, then route requested edits
and recheck the findings or reproduction. For a known bottleneck include
`golang-skills:go-performance`. For dependencies include `golang-skills:go-packages`.

Before the first Go edit, including changes limited to `go.mod`, `go.sum`
or `go.work`, in one message:

1. Load the router with the Skill tool: `golang-skills:go-code` to write or
   fix Go, `golang-skills:go-code-refactor` for a behavior-preserving refactor.
2. Load `golang-skills:go-style-core`; it carries the idiom card.
3. Load only the owner skills the router's "Route Before The First Edit" table
   names for this task, never the whole pack.

Close with the router's verification gate.
```

The plugin registers each skill as `golang-skills:<name>`, so the block uses
those names; the `name` field in each `SKILL.md` stays bare (`go-code`) for
the other clients. The plugin's hooks enforce the same order:

- `hooks/go-prompt-routing.sh` names the router for a prompt that asks for Go
  work, including a prompt that only names a router (`use go-code`,
  `/opsx:apply add-auth /go-code`), with the exact Skill names: the router
  and `go-style-core` in one line, then `go-testing` and the owners the
  target's code points at, and `go-performance` when the prompt asks for
  speed; a review prompt gets `go-code-review` alone.
- `hooks/go-code-routing.sh` holds every `.go` edit until a router,
  `go-style-core` (which carries the idiom card), and the owners the edit's
  content points at are recorded. A session with no router is told which one to
  load. A retry without the loads is blocked again; a third retry of the same
  edit with nothing loaded in between stops the session with the reason
  instead of a third block. A skill missing from the plugin copy is reported,
  not required. `GOLANG_SKILLS_ROUTING_GATE=off` switches the gate off.
- `hooks/go-subagent-routing.sh` repeats that note at session start in a Go
  directory and to each subagent that may write Go: `go-code` and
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
Start reviews with `go-code-review` and unexplained failures or slowness
with `go-troubleshooting`. Keep both read-only unless fixes are requested.
Finish the review or confirm the cause first, then route requested edits
and recheck the findings or reproduction. For a known bottleneck include
`go-performance`. For dependencies include `go-packages`.

Before the first Go edit, including changes limited to `go.mod`, `go.sum`
or `go.work`, in one message:

1. Load the router with the skill tool: `go-code` to write or fix Go,
   `go-code-refactor` for a behavior-preserving refactor.
   Fallback when the skill tool is unavailable: read whole
   `~/.config/opencode/skills/go-code/SKILL.md` (or `go-code-refactor/SKILL.md`).
2. Load `go-style-core` the same way; it carries the idiom card.
3. Load only the owner skills the router's "Route Before The First Edit" table
   names for this task, never the whole pack. Wait for all loads before editing.

No hook checks this here: name the skills you loaded before the first edit.
Close with the router's verification gate run directly:

- `gofmt -l`, `go vet`, `go test -race`, `golangci-lint` from the target module.
- Report each as `pass` / `fail` / `unavailable (reason)`; silence is never pass.
- Do not wait for a hook receipt; there is none on this host.
- Bundled checks run as `bash <installed-skill-dir>/../go-<area>/scripts/*.sh`.
- Keep subagents bounded: one routine edit stays in this session, no fan-out
  just to repeat a check.
```

Replace `~/.config/opencode/skills` with the install directory when it
differs. The batch load in one message matters for Spark: sequential
load-then-edit turns cost one skipped load into a failed edit, and the
`agent.build.steps` ceiling in `opencode.json` punishes the retry loop.

## Clients without these hooks

Native Codex and Cursor plugins are described in [Host Plugins](HOST_PLUGINS.md).
Codex's plugin supplies routing notes and post-edit checks but no skill-load
gate; the block below remains useful for project-required routing. Cursor's
plugin installs the equivalent Go routing rule automatically. The directory
installs described below still need project instructions.

Codex, GitHub Copilot, Cursor, and any other client that reads the
skills from a directory. In `AGENTS.md`, or the file the client reads for project
instructions:

```markdown
## Go work

The golang-skills pack is installed in `<skills>` (for example
`~/.agents/skills`).

Start reviews with `go-code-review` and unexplained failures or slowness
with `go-troubleshooting`. Keep both read-only unless fixes are requested.
Finish the review or confirm the cause first, then route requested edits
and recheck the findings or reproduction. For a known bottleneck include
`go-performance`. For dependencies include `go-packages`.

Before the first Go edit, including changes limited to `go.mod`, `go.sum`
or `go.work`, read whole:

1. The router: `<skills>/go-code/SKILL.md` to write or fix Go, or
   `<skills>/go-code-refactor/SKILL.md` for a behavior-preserving refactor.
2. `<skills>/go-style-core/SKILL.md`, which carries the idiom card.
3. Only the owner skills the router's routing table names for this task,
   never the whole pack.

No hook checks this here: name the skills you read before the first edit.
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
