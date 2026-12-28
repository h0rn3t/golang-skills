# Codex, Cursor, VS Code and Antigravity plugins

These installs package the existing `skills/` tree. Installing with `npx skills`
still installs skills alone, without plugin hooks or rules.

## Codex

From a release that contains the native manifests:

```bash
codex plugin marketplace add h0rn3t/golang-skills
codex plugin add golang-skills@golang-skills
```

For local development, replace the first command's repository argument with
the absolute path of this checkout. Open a new Codex session, then use `/hooks`
to review and trust the plugin hooks. New or changed definitions require a new
review; installation alone does not trust them. Clients without these plugin
commands can use the skills-only install described in the README.

The package uses the supported `.codex-plugin/plugin.json` compatibility
manifest and `.agents/plugins/marketplace.json` catalog. Keeping separate
Codex and Cursor manifests lets each select its own components. OpenAI also
supports a portable root `plugin.json`, but the portable components alone do
not include Cursor rules.

Codex loads `hooks/codex.json`, which registers session and prompt routing
notes and a `PostToolUse` handler for `apply_patch`. That handler reads
`tool_input.command`, resolves add/update paths against the event's `cwd`,
checks rename destinations, and ignores deletions and non-Go files. It runs
the existing file checker for each surviving Go file and combines its receipt
contexts into one hook response. A finding in one file does not skip the rest.
The outer hook has a 600-second timeout; checks can remain incomplete when a
large patch exceeds it. Shell edits are outside this handler's coverage.

The checker inspects gofmt output, runs `go vet`, previews `go fix -diff`, runs
package tests, and invokes golangci-lint. It reports skipped or unavailable
checks in receipts. The Claude skill-load gate, the `go-verify` agent, and
the security agents are not registered by the Codex manifest. Routing notes ask for skills, but do not
prove that the model read them. Use the project's `AGENTS.md` block from
[Project Instructions](PROJECT_INSTRUCTIONS.md#clients-without-these-hooks)
when routing is a project requirement.

The helper needs bash and Go 1.27 or newer. It compiles into the user cache on
first use. `GOLANG_SKILLS_EDIT_TESTS=off` and `GOLANG_SKILLS_EDIT_LINT=off`
disable package tests and lint respectively, as in the Claude integration;
`GOLANG_SKILLS_EDIT_BOUNDS=off` skips go-security's `check-bounds.sh`, and
`GOLANG_SKILLS_EDIT_COMPLEXITY=off` drops the cyclomatic-growth note.
Each post-edit run also adds a line to the local usage log, which
`GOLANG_SKILLS_USAGE_LOG=off` stops; the README describes it and its `stats`
command. Run from a terminal, `stats` looks under Claude Code's data directory
only, so pass it the log: `usage.jsonl` in the directory the hook receives as
`CLAUDE_PLUGIN_DATA`, or in `$TMPDIR/golang-skills-hooks/` when the host sets
none.
Only receipts accepted by `go-check-receipt.sh` may be credited as hook passes.

To update a Git-backed install, refresh the marketplace and reinstall:

```bash
codex plugin marketplace upgrade golang-skills
codex plugin add golang-skills@golang-skills
```

Start a new session and review changed hooks again.

## Cursor

Open **Customize**, choose **From GitHub Repository**, and enter
`h0rn3t/golang-skills`. Install `golang-skills` from that marketplace at the
project or user scope. The catalog is `.cursor-plugin/marketplace.json`; its
plugin manifest selects `skills/` and `rules/go-skills.mdc`. It names the file
because Cursor would also load the Antigravity rule, `rules/go-skills.md`.

For local development, copy the checkout to
`~/.cursor/plugins/local/golang-skills`, then reload Cursor. Local plugin
imports must be allowed by the host's organization settings.

The bundled `rules/go-skills.mdc` has `alwaysApply: true`. It routes Go work
to the installed skills without asking the user to paste a project rule or
hard-code an installation directory. It asks for `go-code-review` on reviews,
or `go-code`/`go-code-refactor` plus `go-style-core` before Go edits. Non-Go
work is outside the rule's scope.

The manifest explicitly supplies an empty Cursor hooks configuration and an
empty agents list. Cursor otherwise discovers `hooks/hooks.json` and
`agents/` automatically; those resources implement the Claude integration.
Cursor's native hook events and payloads need their own adapter before that
integration can be enabled. The Cursor rule is guidance, not an edit gate.

Manage updates through the installed marketplace in Customize. After updating,
check the installed rule and skills in a new chat.

## VS Code with GitHub Copilot

Use [Install Plugin from Source](https://code.visualstudio.com/docs/copilot/customization/agent-plugins)
with this checkout's absolute path. To follow changes in a development checkout,
you can instead register it in VS Code user settings (experimental).

```json
{
  "chat.plugins.enabled": true,
  "chat.pluginLocations": {
    "/absolute/path/to/golang-skills": true
  }
}
```

The root [manifest](../plugin.json) selects [Agent Plugins 1.0](https://code.visualstudio.com/docs/agents/reference/agent-plugin-reference).
VS Code discovers the shared `skills/` directories and the
[Copilot rule](../com.github.copilot/rules/go-skills.instructions.md).
The rule applies across files so it can route a request before a Go file is open.
It gives guidance only for Go work. There are no Copilot hooks, custom agents
or MCP servers in this package. On older clients that lack this format,
use the skills-only installation in the README to avoid loading Claude hooks.

## Antigravity CLI

```bash
agy plugin install https://github.com/h0rn3t/golang-skills
```

For local development, pass the absolute path of this checkout instead.
`agy` copies the directory, so reinstall after a change. Then start a new session.

`agy` prefers `.antigravity-plugin/plugin.json` to the root manifest, which
belongs to VS Code. It loads three components from fixed places:

- `skills/`, the shared tree.
- `rules/go-skills.md`, with `trigger: always_on`. `agy` does not load the `.mdc`
  rule. Keep the routing text of both files the same.
- `hooks.json` in the root. `agy` ignores `hooks/hooks.json`. VS Code reads hooks
  of an Agent Plugins 1.0 package only from `com.github.copilot/`.

The hook runs the existing file checker after a successful `edit_file` or
`write_file` on a Go file. `agy` can only replace a tool result, so the adapter
returns the original result followed by the receipts and findings. The hook does
not see shell edits and does not require skills before an edit. If the helper
cannot build, `agy` logs the failed hook and the edit goes unchecked.
The [requirements and `GOLANG_SKILLS_EDIT_*` settings](#codex) are those of the Codex hook.

`agy plugin validate` exits with an error for each file in `agents/`, because
`agy` expects `tools` as a list. It skips these Claude agents and loads the rest.

## Security audits without the Claude agents

The security agents under `agents/` exist only in the Claude Code plugin. On Codex, Cursor, VS Code with Copilot, Antigravity CLI and a skills-only install, an explicit
deep-audit request reaches `go-security`, whose resource routing sends it to
[`AUDIT.md`](../skills/go-security/references/AUDIT.md),
[`VALIDATION.md`](../skills/go-security/references/VALIDATION.md), and
[`ORCHESTRATION.md`](../skills/go-security/references/ORCHESTRATION.md). The
host follows that last file's
[one-context path](../skills/go-security/references/ORCHESTRATION.md#one-context):
the same context builds the application map, reviews it, discovers, and
validates, so the coverage review and every validation are `self-review`.
The `LOGIC` and `SUPPLY` families are searched by
[`BUSINESS-LOGIC.md`](../skills/go-security/references/BUSINESS-LOGIC.md)
and [`SUPPLY-CHAIN.md`](../skills/go-security/references/SUPPLY-CHAIN.md),
and the pass over combined findings follows
[`ATTACK-PATHS.md`](../skills/go-security/references/ATTACK-PATHS.md), in
that same context. Fixing findings is a separate request on every host:
[`REMEDIATION.md`](../skills/go-security/references/REMEDIATION.md) puts the
test before the fix, the fix, the gate, and a second read of every door to
the effect in one context, marked `self-review`, and its judging questions
become a last pass over the report. The Codex and Cursor manifests register
no agent for any of it.

The method's scripts ship in the `skills/` tree, so a host with a shell runs
them the same way: `security-map.sh` builds the graph the map starts from,
and `audit-store.sh` keeps the run's records outside the audited tree,
computes `completion`, and compares the audit with a previous one. A host with no shell keeps the same
records in the conversation and applies the same rule by hand.

## Host verification

Structural tests validate the manifests, catalogs, rules, hook paths, and
adapter behavior. They do not establish that a host discovered or delivered
the components. Verify each host separately when changing its packaging:

1. **Codex:** use a temporary `CODEX_HOME`, add this checkout as a marketplace,
   install the plugin, and inspect the installed version. In an interactive
   session, complete hook trust. Start a new chat and change a Go file through
   `apply_patch`; inspect persisted hook execution and receipts for that file.
   Confirm session routing context and post-edit feedback reached the model.
   Remove temporary credentials after the run; keep sanitized evidence outside
   the repository. Do not treat hooks skipped for lack of trust as a pass.
2. **Cursor:** install locally, reload, and inspect Customize for this plugin's
   skills and the always-applied Go rule. In a fresh chat, ask for a Go edit
   and check that the model receives the rule and loads its selected skills.
   Confirm that Claude hooks, the Claude `go-verify` agent, and the
   security agents were not loaded.
   A parsed manifest without a running Cursor session is structural evidence.
3. **VS Code with Copilot** — In a clean profile, register the checkout and
   open a separate Go project. In Chat: Open Customizations, check the plugin's
   skills and instructions against `skills/*/SKILL.md` and the Copilot rule.
   Check that the plugin contributes no hooks or MCP servers. In a fresh
   Copilot chat, request a read-only Go review. Inspect the chat trace for
   the rule and the load of `go-code-review`. Verify the diff stays unchanged.
4. **Antigravity CLI:** run `agy plugin validate .` and expect 26 skills, 1 rule,
   1 hook and errors only for `agents/`. In a scratch Go module, copy the plugin to
   `.agents/plugins/golang-skills` and ask `agy` to write an unformatted Go file.
   Check that the tool result holds the original text and the `gofmt` finding.

Format references: [OpenAI plugin packaging](https://developers.openai.com/plugins/build/plugins),
[Codex hooks](https://learn.chatgpt.com/docs/hooks),
[Cursor plugin reference](https://cursor.com/docs/reference/plugins),
[Cursor rule import](https://cursor.com/docs/rules),
[Antigravity plugins](https://antigravity.google/docs/build-plugins/) and
[Antigravity hooks](https://antigravity.google/docs/hooks/).
