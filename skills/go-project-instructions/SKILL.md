---
name: go-project-instructions
description: Use when asked to audit, create, update, reconcile, or optimize AGENTS.md or CLAUDE.md for a Go repository, including stale commands, changed module layout, conflicting rules, repeated agent mistakes, or excessive context and tool use. Also use for moving agent guidance into checks or comparing instruction variants for task quality and cost. Ordinary Go work that only reads those files belongs to the skill for that work.
---

# Go Project Instructions

Keep the instructions agents load tied to durable project rules and the
commands developers and CI actually use.

For a narrow correction, verify the affected rule, its imports and scope,
edit only the requested text and check the result. Reserve the full audit
for broader revisions. Record the actual host model from run metadata. Use the
host's actual instruction discovery when auditing either setup. When both
hosts use the repository, verify the effective guidance for each host.

## Resource Routing

- [Codex project instructions](https://learn.chatgpt.com/docs/agent-configuration/agents-md) for directory scope, overrides, and instruction discovery.
- [Claude Code project instructions](https://code.claude.com/docs/en/memory) for discovery, `@path` imports, and scoped rules.
- [references/CHECK-MAP.md](references/CHECK-MAP.md) for every audit and update in step 4: guide wording mapped to golangci-lint linters, `gosec` rules, `govulncheck`, and gate commands, each marked full or partial, and how to convert a rule.
- [references/INSTRUCTION-ABLATION.md](references/INSTRUCTION-ABLATION.md) for comparing task outcomes, routing, and cost across guide variants, with or without moving rules into checks.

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
3. **Trace each checkable claim.** Inventory the relevant `go.mod` files and
   tracked `go.work` membership. Record each module's directory and `go`
   directive separately from a `toolchain` directive and CI's tested Go
   versions. Inspect workflow steps, their working directories, and the
   Makefile, Taskfile, or scripts those steps call. Capture actual build and
   test commands, tags, service prerequisites, integration opt-ins, and
   linter or generator configuration where relevant. Verify architecture
   and package paths against the source tree and durable design docs.
   Look for local constraints that change a decision, such as a required
   compatibility check, a latency budget for a hot path or restrictions
   on production access. Include only supported requirements.
   **Check sparse guides even when there are no rules to convert.** On
   creation, audit or update, if the effective instructions omit lint or
   pre-commit guidance, inspect the actual setup using
   [Sparse Guides](references/CHECK-MAP.md#sparse-guides). Include concrete
   recommendations for missing checks in the response. Only document
   verified commands as available. A short guide pointing to a working
   gate may already be sufficient.
   For efficiency work, use available review feedback or supplied task
   traces to identify repeated mistakes. For each proposed change name
   the mistaken action, the desired action and how to observe it. Verify
   the fix against current project evidence. Keep transient failures,
   session details and raw logs out of guides. Treat savings as hypotheses
   until measured.
4. **Classify every obligation.** Split each bullet, table row and
   numbered rule into independently testable clauses. Carry its ID, force,
   scope and exceptions into each decision. Trace repeated clauses across
   sections, including gate lists and the definition of done. Consult
   [CHECK-MAP.md](references/CHECK-MAP.md#reading-a-row) before classifying
   even a MUST or a familiar Go idiom. Search the project's other checks
   and tests for gaps in the map. Mark owner policy and mandatory constraints
   independently of class. Preserve their force, scope and exceptions
   even when older code violates them. Treat a disputed obligation as
   conflicting. For all other rules, classify factual descriptions
   separately from obligations. Assign each clause exactly one class and
   record the evidence. Use the first applicable class below, subject
   to the policy protections in step 5.
   Also record uncited rule IDs, severity markers and all-caps emphasis,
   and lines that would not change what the agent does.
   - **false**: a factual claim contradicted by the repository, such as a tool for another host
     (`gh` on GitLab), a build flag the Dockerfile lacks, a CI step that
     does not exist, a dependency not in `go.mod`. Cite the file. Drop it
     or reword it to the observed state.
   - **conflicting**: contradicts a check's configuration or another guide
     (a rule a linter setting disables). Report both sources; the user
     decides.
   - **enforced**: a linter, formatter, hook, test, or CI job checks it
     over the rule's whole scope (cite the config line). A check excluded
     for part of that scope (an ID in `gosec.excludes`, a path exclusion)
     does not count there. Group covered clauses under the command that runs them.
   - **convertible**: a tool the project could run checks the rule over
     its whole scope, but no configuration runs it: a golangci-lint
     linter, a `gosec` rule, `govulncheck`, a `go vet` analyzer,
     `go mod tidy -diff`, or a test. Name the tool, the rule ID, and the
     missing configuration line; [CHECK-MAP.md](references/CHECK-MAP.md)
     maps common wording to checks. For partial coverage, separate any
     independently enforceable requirement and classify the remainder on
     its own. A heuristic alone cannot replace an obligation.
   - **duplicate**: stated again in the same guide or another guide that
     the same host loads for the same scope. Check discovery per host
     before calling a copy redundant: Codex stops at the git root, so a
     rule in the workspace `AGENTS.md` above a nested repository is not
     loaded there. Keep one copy at the source of truth.
   - **generic**: standard Go or engineering practice the agent follows
     without being told (`%w` wrapping, sender closes channels, "keep
     changes minimal", "measure before optimizing"), and a repository
     overview, directory tree, or README summary the agent gets by listing
     or reading the tree. Drop it.
   - **project**: a local convention, boundary, or procedure the agent
     cannot infer from the code or general practice. Keep it.

   A rule is generic only if dropping it would not change what an agent
   does in this repository; when unsure, classify it as project.
5. **Resolve drift with evidence.** For each stale claim, missing instruction,
   or conflict, record the guide path and the supporting repository path
   and line or target. Use executable configuration for factual claims
   about how the project builds and tests. Preserve explicit project policy
   unless the user authorizes changing it. A keyword like MUST alone
   cannot establish owner policy. Remove a protected rule only with an
   authorized equivalent check or a retained copy in every affected
   scope, keeping required actions visible. Never drop a
   conflicting rule without the user's choice. When asked to replace prose with tools,
   implement every eligible conversion within scope, including the lint
   configuration, CI step or build target needed to run it. A guide update alone, even after an audit,
   does not authorize gate changes. Respect explicit file limits and read-only requests. Follow
   [Converting a Rule](references/CHECK-MAP.md#converting-a-rule): the rule
   leaves the guide only after its check fails on a deliberate violation
   and passes on the tree. Existing findings block only that check.
   Keep its prose and configuration unchanged, report the count and
   continue with independent checks.
   Guide-only updates still consolidate existing
   enforcement and remove unprotected generic advice and duplicates.
   For missing checks, retain the requirement and report the exact change
   needed to enable each check. If policy and CI disagree or the
   evidence is incomplete, report the gap and keep the disputed policy
   intact. Keep mandatory checks, optional checks, and CI-only steps distinct.
   Record a duplicate rule (step 4) as drift, and record a guide
   that leaves the agent no command to check its own change. A guide whose
   `git log` stops at its creation commit while `go.mod`, CI, or the build
   recipes changed after it is stale until each claim is re-traced.
6. **Write for the project.** Keep the project's language unless asked
   to translate. A narrow fix preserves structure. A request to optimize,
   simplify or rewrite the guides permits rebuilding them from the evidence
   in steps 3–5, even when that replaces the entire text. Keep policy intact.
   Start with how to verify a change, then the non-obvious boundaries,
   decisions and exceptions that affect work here. Write each line from
   that evidence, not from `/init` or a generated summary: commands with
   working directories and prerequisites, and locations a name or tree
   listing would mislead about. Link detailed procedures at the point of
   use. Omit empty sections, secrets, machine-local paths and temporary
   observations.

   **Consolidate an existing pair** when both files are in scope for a
   broad update, including deduplication. Use the same layout for a new pair.

   - Draft one `AGENTS.md` per shared scope. Combine equivalent obligations
     even when phrased differently. Compare action, trigger, force, scope
     and exceptions. Keep complementary details from either file. Keep
     module exceptions local. Label Codex-only actions explicitly since
     Claude may read this file too. Keep Claude-only actions in `CLAUDE.md`.
   - When Claude needs an import, start `CLAUDE.md` with a standalone
     `@AGENTS.md` beside the shared file, or `@../AGENTS.md` from
     `.claude/CLAUDE.md` to the root. Compute other paths relative to the
     importing file. With no Claude-only instructions the import is the
     entire file. Replace prose pointers and Markdown links intended to
     load mandatory rules. Keep a working symlink or existing shared source
     that already delivers each rule once. If Claude loads both directly,
     avoid a second load. Never rely on Codex expanding Claude imports.
   - Simulate the candidate for each host and launch directory **before
     removing a copy**. Check for a reverse import, indirect cycles,
     broken or rebased links, shadowing overrides, exclusions and truncation.
     Recheck nested discovery when adding a root guide. Remove a redundant
     reverse import only after transferring its unique obligations. If a
     move loses required coverage, exposes a disputed rule to another host
     or requires editing an out-of-scope target, preserve the affected
     arrangement and report why. Continue independent improvements.

   Hold every guide to these rules:
   - **Always-loaded text is a budget.** The root guide and its imports
     carry universal rules and brief triggers for task-specific actions.
     A procedure one workflow
     needs (release, migrations, profiling) goes in a maintained doc,
     nested guide, or path-scoped rule that loads with that work, linked in
     one line from the root that says what the target holds and when to
     read it. Above 200 lines, review what can load on demand before
     recommending a split. An `@path` import counts toward the limit,
     since imports load with the guide.
   - **Rules are concrete.** "Run `make check` from `services/api` before
     committing" replaces "test your changes"; "handlers live in
     `internal/http/`" replaces "keep files organized". A rule the agent
     cannot act on or check needs clarification. State the trigger and
     required action directly. For example, “Before schema edits, read
     `docs/migrations.md` and obtain review.”
     Avoid vague qualifiers such as “consider”. Keep the obligation in
     the loaded guide and link the detailed procedure on demand.
   - **Keep IDs that people or tools use.** Search for references to rule
     IDs (`CS-5`, `G-1`) in specs, code, tests, CI, history and available
     reviews. Keep IDs with external citations or an explicit owner
     requirement to retain them. A “never renumber” legend alone does not
     establish that requirement. Drop unused IDs and their
     obsolete legend. Preserve working references when merging rules,
     including links within the guide. Flag uncertain dependencies.
   - **State priority in words.** Replace severity labels and all-caps
     emphasis with an imperative for a requirement, a conditional
     preference for a recommendation, or “optional” for a choice. Preserve
     the original priority and exceptions. Aggressive tool prompts can
     make Claude invoke a tool too often. State exactly when to use it.
   - **Every line changes behavior.** Drop text the agent would do anyway
     or cannot act on: legends for removed labels, restated tool defaults,
     CLI command catalogs the host's own skill already provides, CI or
     Dockerfile internals the agent never runs. Keep what alters a
     decision: layout, gates with their working directory, prerequisites,
     and project policy.
   - **Resolve stale descriptions narrowly.** In a new or rewritten root
     guide, tell agents to follow existing conventions when descriptive
     guidance is stale and report the discrepancy. Explicit policy and
     task acceptance criteria still apply.
   - **The agent verifies its own change.** List the build, lint, and test
     commands it runs before calling a change done, through the entry point
     CI already uses (`make check`, a Taskfile target, a script), with tool
     versions as CI pins them. When that check is slow, also name the
     command for one package (`go test ./internal/billing/...`) to run
     while iterating.
   - **Group by verification command.** Give one invocation per distinct
     scope, trigger and obligation level. Fold repeated checks into it,
     including previously enforced clauses. Preserve cited IDs as compact
     references or retirement notes where required. Keep only the uncovered
     policy in a mixed rule. Report missing checks. A guide is
     advice, not a control: a boundary on secrets, production hosts, or
     destructive commands needs host permissions or a hook, and the
     report says which is missing.
   - **New rules need evidence.** Add a rule from configuration, explicit
     policy, an agent mistake the user reports as recurring, or a review
     finding the agent should have known from the repository, not from
     general Go advice the agent already follows. Project-independent
     agent behavior ("think before coding", "keep changes surgical") stays
     out of the project guide; it belongs in user-level instructions such
     as `~/.claude/CLAUDE.md` or in a plugin.
7. **Verify and report.** Check the resulting Markdown, relative links and
   imports, command targets, and working directories. Inspect the diff and
   newly created guides for scope and preservation of local edits. Run
   documented commands only when required by the repository or requested
   by the user, with their prerequisites and side effects understood.
   Report inspected commands separately from observed execution results.
   For each changed route, trace one relevant and one unrelated task.
   From each intended Codex launch directory, check that the trigger is
   visible before the decision, including launches above nested guides.
   In Claude Code, distinguish always-expanded imports from ordinary
   links and check when path rules activate. A rule loaded after the
   decision cannot guide it. Report static predictions separately from
   observed document reads, actions and costs.
   Before finishing an audit or update, reconcile the original clauses
   against the result. Map each original location to its surviving rule,
   check, justified removal or unresolved conflict. Group equivalent rows.
   Verify each host gets the intended rules once at decision time. Report
   any exceptions and count expanded lines per host and scope separately.
   A second pass on unchanged evidence should produce no edits.
   For every remaining checkable clause report its ID
   or location, candidate tool, what it misses or why conversion stopped,
   and the next concrete step. Group identical outcomes. Keep this inventory
   in the response, outside the guides.
   For an audit, give findings and suggested wording with evidence
   locations, and list every rule classified generic, enforced, false,
   conflicting, or duplicate in a table with its class, location, and
   evidence, plus the always-loaded line count after proposed removals.
   Exclude unresolved conflicts and protected obligations from cuts. List
   convertible rules in a second table with location, check and rule ID,
   the configuration line to add, and the findings it reports on the tree
   when measured, plus the always-loaded line count after converting them. An
   update request that follows the audit covers these removals unless the
   user narrows it. For an update, give the changed files, the line count of the
   always-loaded text before and after, verification results, and
   unresolved conflicts. If the guides already match the evidence,
   leave them as they are.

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
