---
name: go-project-instructions
description: Use when asked to audit, create, update, reconcile, or optimize AGENTS.md or CLAUDE.md for a Go repository, including stale commands, changed module layout, conflicting rules, repeated agent mistakes, or excessive context and tool use. Also use for moving agent guidance into checks or comparing instruction variants for task quality and cost. Ordinary Go work that only reads those files belongs to the skill for that work.
---

# Go Project Instructions

Limit the instructions agents load to durable project rules and the commands
developers and CI actually use.

## Single correction

For one command or rule, complete these steps. Keep audits and dry runs read-only.

1. Verify the target and working directory against the repository.
2. From each affected launch directory, trace scope, overrides, relative
   imports and reverse imports.
3. Edit only authorized text. Preserve the structure and local changes.
4. Recheck links, discovery and the diff. Report conflicts outside scope.
   Distinguish commands you inspected from commands you ran.

Stop here. Skip the full audit. Leave checks unchanged.

## Resource Routing

- `references/FULL-AUDIT.md` — Read for a full audit, creation, broad update or consolidation after steps 1–2.
- [Codex project instructions](https://learn.chatgpt.com/docs/agent-configuration/agents-md) for directory scope, overrides, and instruction discovery.
- [Claude Code project instructions](https://code.claude.com/docs/en/memory) for discovery, `@path` imports, and scoped rules.
- [references/CHECK-MAP.md](references/CHECK-MAP.md) before classifying or converting rules, including sparse guide checks.
- [references/INSTRUCTION-ABLATION.md](references/INSTRUCTION-ABLATION.md) for measured comparisons of guide variants.

## Workflow

1. **Set the scope and mode.** Start at the repository root or the named directory.
   - For an audit, review or dry run, keep all files unchanged.
   - For creation or updates, edit only the requested files and scopes.
     Keep existing locations. If the user requests both guides, create a
     missing guide where its host can discover it.
   - If one guide serves both hosts, keep it unless the user requests a pair
     or separate host rules require one within scope. When updating one guide,
     read the other for context. Report out-of-scope conflicts.
   - For measured comparisons, collect evidence in steps 2–5. Evaluate
     variants with [INSTRUCTION-ABLATION.md](references/INSTRUCTION-ABLATION.md)
     before publishing edits. Respect the run budget and read-only scope.
2. **Find the instructions in effect.** Read root guides and nested guides
   for the requested modules or directories. Check `AGENTS.override.md`,
   `.claude/CLAUDE.md`, path rules, local overrides and imports.
   - **Codex.** Check discovery from the task's launch directory.
     Include configured fallback names and the combined byte limit.
   - **Claude Code.** Check the configured instruction files, expanded
     imports and rules that activate on path access.
   - **Other agents.** List applicable files such as `.cursor/rules/`,
     `.github/copilot-instructions.md` and `GEMINI.md`. Report divergent rules.
     Edit those files only if the request names them.
   - Resolve relative imports from the importing file. Map symlinks, reverse
     imports and cycles. Before editing shared content, verify authorization
     for the target and all affected guides. Inspect local changes.
3. **Continue with [full audit steps 3–7](references/FULL-AUDIT.md).**
   Record the actual host model from run metadata. Verify discovery per host.
   Classify each obligation. Preserve its scope, force and exceptions.
   Keep disputed policy until resolved. Check effective imports for each
   host before removing copies. Report evidence, gaps and line counts by host.
   Distinguish predictions from observations.

A guide update alone does not authorize gate changes. Edit CI or lint
configuration only for explicit enforcement requests within scope.
Before replacing a rule, verify that an equivalent check fails on a
deliberate violation and passes on the tree. Apply the protections in step 5.

## Example

A root guide says to run `go test ./...` from the root. The root has no
`go.mod` or `go.work`, and the CI job sets `working-directory: services/api`
and runs `make check`. The API Makefile's `check` target runs tests with
`-race`. Document `(cd services/api && make check)` for that module and cite
the workflow step and the Makefile target. Keep a separate command for
other modules when their checks differ.

Suppose both root guides repeat the API check. Only `CLAUDE.md` mentions
required review before schema edits and `/verify` before handoff.
Codex reads the root `AGENTS.md`. Claude reads the root `CLAUDE.md` and
expands imports. The review procedure is in `docs/migrations.md`.

`AGENTS.md`

```markdown
For API changes run `(cd services/api && make check)`.
Before schema edits, obtain review per [the procedure](docs/migrations.md).
```

`CLAUDE.md`

```markdown
@AGENTS.md

Run `/verify` before handoff.
```

## Related Skills

- [go-style-core](../go-style-core/SKILL.md#house-style-wins) for project rules and local conventions.
- [go-linting](../go-linting/SKILL.md#verification-gate) for lint setup recommendations and changes to the validation gate.
- [go-security](../go-security/SKILL.md#quick-reference) for what a `gosec` finding means and which security rules no tool fully checks.
