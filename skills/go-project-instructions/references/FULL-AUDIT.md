# Audit and consolidation

> Sources: [Project instructions](../SKILL.md#resource-routing) and [check map](CHECK-MAP.md).
> Authority: project policy and examples.
> Last verified: 2026-12-17

## Contents

- [Step 3 Trace each checkable claim](#step-3-trace-each-checkable-claim)
- [Step 4 Classify every obligation](#step-4-classify-every-obligation)
- [Step 5 Resolve drift with evidence](#step-5-resolve-drift-with-evidence)
- [Step 6 Write for the project](#step-6-write-for-the-project)
- [Step 7 Verify and report](#step-7-verify-and-report)

Continue [the workflow](../SKILL.md#workflow) after scope and discovery.

## Step 3 Trace each checkable claim

1. List relevant `go.mod` files and tracked `go.work` membership.
   Record each module directory and `go` directive. Record `toolchain`
   directives and CI versions separately.
2. Trace CI steps from their working directories into Makefile targets,
   Taskfiles and scripts. Record build and test commands, tags, services,
   integration opt-ins, and applicable linter and generator settings.
3. Verify package paths and architecture against the tree and durable design
   documents. Keep supported local constraints such as compatibility checks,
   latency budgets and production access restrictions.
4. **Check sparse guides even when there are no rules to convert.**
   When you create, audit, or update a guide, check for lint and pre-commit instructions.
   If either is missing, follow [Sparse Guides](CHECK-MAP.md#sparse-guides).
   - Recommend specific missing checks in the response.
   - Document only verified commands as available. A short guide can point to a working gate.
5. **Evaluate efficiency changes.** Use review feedback or supplied traces to find repeated mistakes.
   For each proposal, answer three questions.
   - What mistake recurs?
   - What should the agent do?
   - How can you observe the result?

   Check the proposed fix against current project evidence. Treat savings as estimates until you measure them.
   Keep transient failures, session details, and raw logs out of guides.

## Step 4 Classify every obligation

1. Split each bullet, table row and numbered rule into clauses you can test separately.
   Keep each rule's ID, force, scope and exceptions. Find copies across sections,
   including gate lists and the definition of done.
2. Read [CHECK-MAP.md](CHECK-MAP.md#reading-a-row) even for a MUST or a familiar Go idiom.
   Check the project's other tools and tests for gaps in the map.
3. Mark owner policy and mandatory constraints separately from the class.
   Preserve their force, scope and exceptions even when older code violates them.
4. If an obligation is disputed, classify it as **conflicting**.
   Otherwise, separate factual claims from obligations.
   Use the first applicable class below. Apply the policy protections in step 5.
5. Record exactly one class and the evidence for each clause.
   Also record uncited rule IDs, severity markers and all-caps emphasis.
   Flag lines that would not change what the agent does.

- **false**. The repository contradicts a factual claim. Examples include
  a tool for another host (`gh` on GitLab) or a build flag the Dockerfile lacks.
  Check for nonexistent CI steps and dependencies missing from `go.mod`.
  Cite the file. Remove the claim or describe the observed state.
- **conflicting**. A rule contradicts a check's configuration or another guide.
  For example, a linter setting disables the rule. Report both sources.
  Keep the rule until the user decides.
- **enforced**. A linter, formatter, hook, test or CI job checks the entire scope.
  Cite the configuration line. Exclude paths and rule IDs the check skips,
  such as IDs in `gosec.excludes`. Group covered clauses under the command
  that runs them.
- **convertible**. A tool the project could run checks the entire scope,
  but no configuration runs it. Consider a golangci-lint linter, a `gosec` rule,
  `govulncheck`, a `go vet` analyzer, `go mod tidy -diff` or a test.
  Name the tool, the rule ID and the missing configuration line.
  [CHECK-MAP.md](CHECK-MAP.md) maps common wording to checks.
  For partial coverage, separate each independently enforceable requirement.
  Classify the rest separately. A heuristic alone cannot replace an obligation.
- **duplicate**. The same host loads the rule more than once for the same scope.
  Check discovery per host, including repeats within a guide.
  Codex stops at the git root. It skips a workspace `AGENTS.md` above a nested repository.
  Keep one copy at the source of truth.
- **generic**. The agent already follows the practice or can read the information
  from the tree. Examples include `%w` wrapping, sender closes channels,
  "keep changes minimal" and "measure before optimizing".
  Also check repository overviews, directory trees and README summaries.
  Drop a rule only if this leaves agent behavior unchanged in this repository.
  When in doubt, classify it as **project**.
- **project**. The agent cannot infer a local convention, boundary or procedure
  from the code or general practice. Keep it.

## Step 5 Resolve drift with evidence

For each stale claim, missing instruction or conflict, record the guide path
and the repository path with a line number or target. Verify build and test
claims against executable configuration.

- **Policy.** Preserve explicit policy unless the user authorizes a change.
  A keyword such as MUST alone cannot establish owner policy. Remove a protected
  rule only with an authorized equivalent check or a retained copy in every
  affected scope. Keep required actions visible. If evidence is incomplete or
  CI conflicts with policy, report the gap. Keep conflicting rules until the
  user resolves them.
- **Guide edits.** A guide update alone, even after an audit, does not authorize gate changes.
  Respect file limits and read-only requests. Consolidate existing enforcement.
  Remove unprotected generic advice and duplicates. For missing checks, keep
  the requirement and report the exact change needed. Distinguish mandatory,
  optional and CI-only checks.
- **Authorized conversion.** Implement each eligible conversion within scope,
  including the lint configuration, CI step or build target needed to run it.
  Follow [Converting a Rule](CHECK-MAP.md#converting-a-rule).
  Remove the rule only after the check fails on a deliberate violation and
  passes on the tree. If the tree has findings, leave that check's configuration
  and prose unchanged. Report the count. Continue with independent checks.
- **Drift.** Record duplicate rules and missing verification commands.
  If `git log` shows only the guide's creation and `go.mod`, CI or build
  recipes changed later, treat the guide as stale until you verify each claim.

## Step 6 Write for the project

Follow [Write clear instructions](../SKILL.md#write-clear-instructions) for both guides.
If the user asks for a narrow fix, keep the structure.
If the user asks for a rewrite, simplification or optimization, you can
rebuild the guides from the evidence in steps 3–5. Keep project policy intact.

Start with the checks for a change. Give the prerequisites and working
directory for each command. Then explain local decisions and exceptions.
Name locations that an agent could misread from the directory tree.
Link to detailed procedures where the agent needs them.
Use verified evidence for each claim. A generated summary or `/init` output
can contain errors. Omit empty sections, secrets, machine-local paths and
temporary observations.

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
  reverse import only after transferring its unique obligations. If a move loses
  required coverage, exposes a disputed rule to another host or
  requires editing an out-of-scope target, keep the current arrangement. Report
  why. Continue independent improvements.

Review each guide against these rules.

- **Always-loaded text is a budget.** The root guide and its imports
  carry universal rules and brief triggers for task-specific actions.
  If only one workflow needs a procedure, put it in a maintained document,
  a nested guide or a rule for that path. In the root guide, link to the
  procedure and say when to read it. Keep the required action in the guide.
  If the guide exceeds 200 lines, check what can load on demand before
  recommending a split. Count each `@path` import because it loads with the guide.
- **Make each rule testable.** Replace vague advice such as “test your changes”.
  Give a verified command. For example, “Before you commit, run `make check` from `services/api`.”
  If the agent cannot tell what to do or how to check the result, flag the ambiguity.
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
- **Every line changes behavior.** Drop instructions the agent already follows or
  cannot act on. Remove legends for
  deleted labels and restatements of tool defaults. Omit CLI catalogs the host's
  skill already provides and CI or Dockerfile details the agent never uses. Keep what alters a
  decision: layout, gates with their working directory, prerequisites,
  and project policy.
- **Resolve stale descriptions narrowly.** In a new or rewritten root
  guide, tell agents to follow existing conventions when descriptive
  guidance is stale and report the discrepancy. Explicit policy and
  task acceptance criteria still apply.
- **The agent verifies its own change.** List the build, lint, and test commands the
  agent must run before it reports
  completion. Use the same entry point as CI (`make check`, a Taskfile target, or
  a script). Include the tool versions CI pins. When that check is slow, also name the
  command for one package (`go test ./internal/billing/...`) to run
  while iterating.
- **Group by verification command.** Give one invocation per distinct
  scope, trigger and obligation level. Fold repeated checks into it,
  including previously enforced clauses. Preserve cited IDs as compact
  references or retirement notes where required. Keep only the uncovered
  policy in a mixed rule. Report missing checks. A guide alone cannot enforce a
  boundary on secrets, production hosts, or
  destructive commands. Check for host permissions or a hook. Report which control
  is missing.
- **New rules need evidence.** Base new rules on configuration, explicit policy, or
  recurring mistakes the user
  reports. Include review findings the agent could have anticipated from
  repository evidence. Omit general Go advice the agent already follows.
  Project-independent agent behavior ("think before coding", "keep changes
  surgical") stays out of the project guide. It belongs in user-level instructions
  such as `~/.claude/CLAUDE.md` or in a plugin. If the user asks for such rules,
  follow [MODEL-UPDATE.md](MODEL-UPDATE.md).

## Step 7 Verify and report

1. Check Markdown, relative links, imports, command targets and working directories.
   Inspect the diff and new guides for scope and preservation of local edits.
   Run commands only when required by the repository or requested by the user.
   Check prerequisites and side effects first. Report inspection and execution separately.
2. For each changed route, trace one relevant and one unrelated task.
   From each intended Codex launch directory, verify that the trigger appears
   before the decision. Include launches above nested guides. For Claude Code,
   distinguish expanded imports from ordinary links. Check when path rules activate.
   Separate predictions from observed reads, actions and costs.
3. Map each original clause and location to a surviving rule, check, justified
   removal or unresolved conflict. Group equivalent rows. Verify that each host
   gets the intended rules once at decision time. Report exceptions and expanded
   line counts by host and scope. A second pass on unchanged evidence should
   produce no edits.
4. In the response, list each remaining checkable clause by ID or location.
   Include the candidate tool, coverage gap or blocker, and next step.
   Group identical outcomes. Keep this inventory outside the guides.

**For an audit**, give findings, suggested wording and evidence locations.
Exclude unresolved conflicts and protected obligations from cuts. Include two tables.

- List every generic, enforced, false, conflicting or duplicate rule with its
  class, location and evidence. Give the always-loaded line count after proposed removals.
- List each convertible rule with location, check, rule ID, configuration line
  and findings on the tree if measured. Give the always-loaded line count after conversion.

**For an update request that follows the audit**, apply the audited removals
unless the user narrows the request.
Report changed files, always-loaded line counts before and after, verification
results and unresolved conflicts. Leave guides unchanged if they match the evidence.
