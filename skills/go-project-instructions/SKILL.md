---
name: go-project-instructions
description: Use when asked to audit, create, update, or reconcile AGENTS.md or CLAUDE.md for a Go repository, including stale build or test commands, changed module or workspace layout, and conflicting agent instructions; also when asked to shrink agent-facing text (guides, skills, Cursor rules, agent docs) by moving checkable rules into linters, types, and tests and keeping only what blind ablation runs show earns its context. Ordinary Go work that only reads those files belongs to the skill for that work.
---

# Go Project Instructions

Keep the instructions agents load tied to durable project rules and the
commands developers and CI actually use.

Target GPT-6.2 Sol in Codex and Claude Opus 5.5 in Claude Code. Use the
host's actual instruction discovery when auditing either setup. When both
hosts use the repository, verify the effective guidance for each host.

## Resource Routing

- [Codex project instructions](https://learn.chatgpt.com/docs/agent-configuration/agents-md) for directory scope, overrides, and instruction discovery.
- [Claude Code project instructions](https://code.claude.com/docs/en/memory) for discovery, `@path` imports, and scoped rules.
- [references/CHECK-MAP.md](references/CHECK-MAP.md) when step 4 meets a rule a tool could check: guide wording mapped to golangci-lint linters, `gosec` rules, `govulncheck`, and gate commands, each marked full or partial, and how to convert a rule.
- [references/INSTRUCTION-ABLATION.md](references/INSTRUCTION-ABLATION.md) when the user asks to turn agent-facing prose (guides, skills, Cursor rules, agent docs) into linters, types, and tests, and to prove by blind A/B/C runs which remaining text earns its context.

## Workflow

1. **Set the scope and mode.** Start at the target repository root or the
   directory the user names. Audit, review, and dry-run requests are
   read-only. Update or create requests authorize the requested files and
   scopes. A request to replace agent-facing prose with checks and measure
   what stays follows
   [INSTRUCTION-ABLATION.md](references/INSTRUCTION-ABLATION.md) instead of
   steps 3-6. The same scope and project policy limits apply to that path.
   When updating both guides, use their existing locations and
   create a missing counterpart where the host can discover it. When
   updating one guide, read the other for context and report conflicts
   outside scope.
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
   Preserve existing import and symlink arrangements. Before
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
4. **Classify every rule, not only checkable claims.** For each rule or
   bullet in the guides in scope, assign exactly one class and record the
   evidence; when several fit, take the first in this list:
   - **false**: contradicted by the repository: a tool for another host
     (`gh` on GitLab), a build flag the Dockerfile lacks, a CI step that
     does not exist, a dependency not in `go.mod`. Cite the file. Drop it
     or reword it to the observed state.
   - **conflicting**: contradicts a check's configuration or another guide
     (a rule a linter setting disables). Report both sources; the user
     decides.
   - **enforced**: a linter, formatter, hook, test, or CI job checks it
     over the rule's whole scope (cite the config line). A check excluded
     for part of that scope (an ID in `gosec.excludes`, a path exclusion)
     does not count there. Keep one line naming the check, or drop it
     when the check's message already says what to do.
   - **convertible**: a tool the project could run checks the rule over
     its whole scope, but no configuration runs it: a golangci-lint
     linter, a `gosec` rule, `govulncheck`, a `go vet` analyzer,
     `go mod tidy -diff`, or a test. Name the tool, the rule ID, and the
     missing configuration line; [CHECK-MAP.md](references/CHECK-MAP.md)
     maps common wording to checks. A check that sees only one form of the
     violation (`full` versus `partial` there) leaves the rule in the
     class it would have without it.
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
   unless the user authorizes changing it. Policy means project-specific
   decisions (classes project and conflicting). Generic, enforced, false,
   and duplicate rules are not policy because they carry an RFC-style
   keyword: an update request authorizes removing them. Never drop a
   conflicting rule without the user's choice. Convert a convertible rule
   only when the request asks to replace guide text with checks, or
   answers an audit that listed it with an update it does not narrow;
   that request authorizes the lint configuration, CI step, and build
   target in scope. Follow
   [Converting a Rule](references/CHECK-MAP.md#converting-a-rule): the rule
   leaves the guide only after its check fails on a deliberate violation
   and passes on the tree. Findings already in the tree stop the
   conversion: the prose and configuration stay as they are, and the
   report gives the count. Without such a request the rule stays, and the
   report names its check. If policy and CI disagree or the
   evidence is incomplete, report the gap and keep the disputed policy
   intact. Keep mandatory checks, optional checks, and CI-only steps distinct.
   Record a duplicate rule (step 4) as drift, and record a guide
   that leaves the agent no command to check its own change. A guide whose
   `git log` stops at its creation commit while `go.mod`, CI, or the build
   recipes changed after it is stale until each claim is re-traced.
6. **Apply the smallest authorized edit.** Keep the existing language,
   structure, and project-specific policies. Put shared rules at their
   existing source of truth and module-specific commands at the scope they
   serve. Keep host-specific guidance and applicable nested exceptions.
   When creating both root files, write shared rules in `AGENTS.md` and
   import it with `@AGENTS.md` in `CLAUDE.md`. A `CLAUDE.md` that only tells
   the agent in words to read `AGENTS.md` gets the import instead: prose
   loads the file only if the agent decides to open it. For a new guide,
   write each line from the evidence of steps 3-4, not from `/init` or a
   generated summary: commands with working directories and prerequisites,
   locations a name or tree listing would mislead about, and durable local
   constraints that an agent needs. Keep secrets, local machine paths, and
   temporary observations out of persistent instructions.
   Hold every guide to these rules:
   - **Always-loaded text is a budget.** The root guide and its imports
     carry only rules that apply to every task. A procedure one workflow
     needs (release, migrations, profiling) goes in a maintained doc,
     nested guide, or path-scoped rule that loads with that work, linked in
     one line from the root that says what the target holds and when to
     read it. A guide over 200 lines is a finding to split, not a target;
     an `@path` import counts toward it, since imports load with the guide.
   - **Rules are concrete.** "Run `make check` from `services/api` before
     committing" replaces "test your changes"; "handlers live in
     `internal/http/`" replaces "keep files organized". A rule the agent
     cannot act on or check is reworded or dropped. Write a rule as a
     prohibition ("never import `internal/db` from `internal/http/`") or
     a prescription with its reason, not as a conditional ("if you touch
     X, consider Y"), which agents follow least; keep the rule's scope
     and exceptions.
   - **The code wins over a stale guide.** A new or rewritten root guide
     carries one line: where this guide and the code disagree, follow
     the existing code and report the conflict. Agents otherwise follow a
     stale guide over the code they read, and rewrite working code to
     match it.
   - **The agent verifies its own change.** List the build, lint, and test
     commands it runs before calling a change done, through the entry point
     CI already uses (`make check`, a Taskfile target, a script), with tool
     versions as CI pins them. When that check is slow, also name the
     command for one package (`go test ./internal/billing/...`) to run
     while iterating.
   - **Enforced rules name their check.** A rule a linter, hook, or CI job
     enforces gets one line naming that check, not a restatement; rules
     converted to checks leave one line naming the command CI runs them
     through, not a line per rule. A rule
     that must never break and has no check stays as written; report that
     a check is missing instead of strengthening the wording. A guide is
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
   For an audit, give findings and suggested wording with evidence
   locations, and list every rule classified generic, enforced, false,
   conflicting, or duplicate in a table with its class, location, and
   evidence, plus the always-loaded line count after removing them. List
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

## Related Skills

- [go-style-core](../go-style-core/SKILL.md#house-style-wins) for project rules and local conventions.
- [go-linting](../go-linting/SKILL.md#verification-gate) when the request also changes the validation gate itself.
- [go-security](../go-security/SKILL.md#quick-reference) for what a `gosec` finding means and which security rules no tool fully checks.
