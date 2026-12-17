---
name: go-project-instructions
description: Use when asked to audit, create, update, reconcile, or optimize AGENTS.md or CLAUDE.md for a Go repository, including stale commands, changed module layout, conflicting rules, repeated agent mistakes, or excessive context and tool use. Also use for moving agent guidance into checks or comparing instruction variants for task quality and cost. Ordinary Go work that only reads those files belongs to the skill for that work.
---

# Go Project Instructions

Keep the instructions agents load tied to durable project rules and the
commands developers and CI actually use.

## Single correction

For one command or rule, keep audits and dry runs read-only. Verify the target and working directory against
the repository. Trace scope, overrides, relative and reverse imports from
the affected launch directories. Preserve structure and local changes.
Edit only authorized text. Recheck links, discovery and diff. Distinguish
inspection from execution and report conflicts outside scope. Stop here
without loading the full audit or changing checks.

## Resource Routing

- `references/FULL-AUDIT.md` — Read for a full audit, creation, broad update or consolidation after steps 1–2.
- [Codex project instructions](https://learn.chatgpt.com/docs/agent-configuration/agents-md) for directory scope, overrides, and instruction discovery.
- [Claude Code project instructions](https://code.claude.com/docs/en/memory) for discovery, `@path` imports, and scoped rules.
- [references/CHECK-MAP.md](references/CHECK-MAP.md) before classifying or converting rules, including sparse guide checks.
- [references/INSTRUCTION-ABLATION.md](references/INSTRUCTION-ABLATION.md) for measured comparisons of guide variants.

## Workflow

1. **Set the scope and mode.** Start at the target repository root or the
   directory the user names. Audit, review, and dry-run requests are
   read-only. Update or create requests authorize the requested files and
   scopes. For a measured comparison, inventory the relevant evidence in
   steps 2–5, then evaluate candidates with
   [INSTRUCTION-ABLATION.md](references/INSTRUCTION-ABLATION.md) before
   publishing edits. Keep audits read-only and respect the run budget.
   Use existing locations. When both files are requested, create a missing
   counterpart where its host will discover it (step 2). If one guide
   already serves both hosts, keep it alone unless the user requests a pair
   or separate host rules require one within scope. When updating one guide,
   read the other for context and report conflicts outside scope.
2. **Find the instructions in effect.** Read existing root guides and the
   nested guides for the requested modules or directories. Check for
   `AGENTS.override.md`, `.claude/CLAUDE.md`, path-scoped rules, local
   overrides, and imports where they affect that scope. Resolve relative
   imports from the file containing them. For Codex, check instruction
   discovery from the task's launch directory, including configured fallback
   names and the combined byte limit. For Claude Code, check the configured
   choice of instruction files, expanded imports, and rules loaded on path
   access. List other agent rule files in the scope (`.cursor/rules/`,
   `.github/copilot-instructions.md`, `GEMINI.md`) and report rules that
   diverge from the guides; edit them only when named in the request.
   Map imports and symlinks, including reverse imports and cycles. Before
   editing through a shared arrangement,
   check that its target and affected guides are within the authorized
   scope. Inspect local changes before applying a patch.
3. **Continue with [full audit steps 3–7](references/FULL-AUDIT.md).**
   Record the actual host model from run metadata. Verify each host's
   discovery, classify each obligation and preserve scope, force and
   exceptions. Keep disputed policy until resolved. Check effective imports
   for each host before removing copies. Report evidence, gaps and line
   counts separately per host. Separate predicted effects from observations.

A guide update alone does not authorize gate changes. Only an explicit
enforcement request permits editing CI or lint configuration within scope.
Replace a rule with enforcement only after an equivalent check fails on a deliberate violation
and passes on the tree, subject to the policy protections in step 5.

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
