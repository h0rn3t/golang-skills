# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Language
 
- Respond to the user in Ukrainian.
- Write reasoning summaries, planning notes, specs, review summaries, code comments, and user-facing messages in Ukrainian.
- Keep code identifiers, filenames, commands, package names, and commit messages in English.

## What this repository is

A Claude Code plugin and Agent Skills pack: 24 Go skills under `skills/go-*/`,
each a `SKILL.md` plus optional `references/`, `scripts/`, `assets/`. There is
no Go application. Two Go modules: `hooks/helper` (the hooks' parser and
receipt runner, standard library only) and `evals/`, whose tests are the
structural suite for the Markdown, shell scripts, and hooks, plus two headless
runners (`evalrun`, `abrun`) that drive real model sessions. `source/` holds
upstream style-guide snapshots and is never edited. `docs/` holds the retained
maintenance policy; model-run reports and traces are not committed.

`CLAUDE.md` is listed in `.gitignore`, so this file stays local unless that
entry is removed.

## Commands

Everything the tests shell out to must be on PATH: `go` (1.27), `gofmt`, and
`golangci-lint` (v2.15.0 is pinned in CI; `TestScriptFunctional/SetupLintDryRun`
fails without the binary).

```bash
# Structural suite, as CI runs it. Execs the scripts, compiles every example
# block, drives the hooks through scripted sessions; about a minute with -race.
cd evals && go test -count=1 -race -shuffle=on ./...

# One test or subtest
cd evals && go test -count=1 -run 'TestSkillArchitecture' .
cd evals && go test -count=1 -run 'TestManifestCounts/README.md' .
cd evals && go test -count=1 -run 'TestRoutingGate|TestPromptRouting|TestVetHook|TestSubagentRouting' .

# abrun's own unit tests
cd evals && go test -count=1 ./cmd/abrun/

# The rest of the CI validate job
golangci-lint config verify --config skills/go-linting/assets/golangci.yml
bash -n hooks/*.sh
```

Model-driven runs cost tokens and are opt-in:

```bash
# Trigger + quality evals from evals/evals.json through `claude -p`
cd evals && go run ./cmd/evalrun -set validation -kind all -j 2 -out evals-results.json

# Chosen quality cases, repeated, and the no-plugin control for a new case
cd evals && go run ./cmd/evalrun -kind quality -ids 65,66 -n 3 -out base.json
cd evals && go run ./cmd/evalrun -kind quality -ids 65,66 -n 3 -no-skill -out control.json
# Same cases with Bash allowed for `go doc` only (read-only otherwise)
cd evals && go run ./cmd/evalrun -kind quality -ids 74 -n 3 -go-doc -out godoc.json

# Review corpus as a deep security audit (go-security-auditor, Agent tool),
# scored by the same keys; compare against the same run without -audit
cd evals && go run ./cmd/abrun -corpus review -audit -tasks payouts,console -arms baseline -n 3 -out audit.json
# The same audit coordinated across the security agents (mapper, auditor,
# validator) with the audit-store.sh run store; needs -audit and -shell go
cd evals && go run ./cmd/abrun -corpus review -audit -team -shell go -tasks payouts,console -arms baseline -n 3 -out team.json
# No model: gosec through golangci-lint and govulncheck, scored by the same keys
cd evals && go run ./cmd/abrun -corpus review -arms tools -tasks payouts,console -n 1 -out tools.json
# Fix the fixture's findings; scored by the hidden exploit tests in _golden/<fixture>/
cd evals && go run ./cmd/abrun -corpus review -remediate -shell go -tasks payouts,console,tenantlink -arms baseline -n 3 -out fix.json

# A/B a skill edit: reference arm from a second checkout, baseline = this tree
cd evals && go run ./cmd/abrun -corpus implement -reference-root ../golang-skills-before \
  -arms reference,baseline -n 5 -j 4 -effort medium -keep -out run.json
```

abrun sessions have no shell and no MCP server; `-gopls mcp` (own
`--mcp-config`) or `-gopls cli` (`Bash(gopls:*)`) gives them a gopls route and
records `gopls_calls` per result. `-keep` leaves the run's trees under one
`$TMPDIR/abrun-keep-*` directory, which the run prints. gopls lives in `~/go/bin`. `-shell go` gives
them Bash for the Go toolchain and the bundled scripts (`commands` counts the
calls). `-mutants N` injects up to N small bugs (a flipped comparison, a moved
boundary, a dropped `if`) into the code each run leaves and reports how many
the run's own tests catch (`mutation` per result, one summary line per arm).
Review-corpus results carry `precision`, `recall`, `f1`, `fp_rate` (baits),
`validation_accuracy`, and `cost_per_true_finding`, and the report's
`review_metrics` adds `reproducibility` per arm (mean pairwise Jaccard of
`found_ids`); a metric with an empty denominator is `null`. `-team` records
`audit: "team"` and counts agent starts by `subagent_type` under `steps.agents`.
`-remediate` results carry `remediation` (`fixed`/`total` over the defects
whose key names an `exploit` test, `regression` with its reasons), and the
report's `remediation_rates` holds the success and regression rate per arm;
`_golden/<fixture>/fixed/` is the reference fix `TestExploitTestsFailThenPass`
checks the exploit tests against.
Every claude result carries `steps` (turns, tool calls by tool, tool calls
before the first `.go` edit, output and thinking tokens) and each arm prints
one `steps/run` line: counts that hold between separate runs, where dollars
do not.
Both runners start `claude` with `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1` and
`CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` (`evalplugin.Env`), since `--restricted`
ignores the settings files only.

## Architecture

### Routing model

`go-code` is the router for any task that writes Go: load `go-style-core`
(always; its SKILL.md carries the idiom card) before the first edit,
match the task against the "Route Before The First Edit" table to pick owner
skills and load them in one message, then close with the Verification Gate
that `go-linting` owns (`gofmt`, `go vet`, `go test -race`, `go fix -diff`,
`golangci-lint`, `govulncheck`). `go-code-refactor` is the second router, for
behavior-preserving changes. Skills link to siblings relatively
(`../go-x/SKILL.md#anchor`) so the same tree works under Codex, Cursor, or
copied into `~/.claude/skills/`.

`hooks/hooks.json` wires six scripts that make the routing enforceable in
Claude Code. They need bash and Go only: JSON parsing, the owner heuristics,
the verification gate, and the check receipts live in `hooks/helper`, which
`hooks/go-hook-helper.sh` builds on first use into
`${XDG_CACHE_HOME:-~/.cache}/golang-skills/hook-helper-<cksum>`:

- `go-code-routing.sh`: PostToolUse on `Skill|Read` records loaded skills;
  PreToolUse on `Edit|Write` blocks (exit 2) every `.go` edit until a router
  (without one, the entry router `prompted` names, else `go-code`),
  `go-style-core` (which carries the idiom card), and the owners are in `loaded`;
  after SessionStart `compact` writes `<state>/compacted` (the line count of
  `loaded`), only loads recorded after it count.
  `reminded` is only a log: a retry without loads is blocked again, and the
  third stalled retry of the same edit returns JSON `continue: false`. A skill
  with no SKILL.md in the plugin copy is reported, not required;
  `GOLANG_SKILLS_ROUTING_GATE=off` disables it. A `go-code-refactor` load by
  Claude Fable 5.2 or Mythos 5.2 (payload `model`, else the last assistant
  message in `transcript_path`, `hooks/helper/model.go`) returns the Fable
  guide's ownership sentence as PostToolUse `additionalContext`;
  `GOLANG_SKILLS_OWNERSHIP=off` disables that. Messages use
  `golang-skills:<name>` when `CLAUDE_PLUGIN_ROOT` is set. State lives under
  `${CLAUDE_PLUGIN_DATA:-$TMPDIR/golang-skills-hooks}/routing/<session>/`, a
  subagent's under `<session>/agent-<agent_id>/` (a fork keeps its parent's);
  verification state is keyed the same way.
- `go-vet-on-edit.sh`: PostToolUse on `Edit|Write` of a `.go` file runs gofmt,
  vet, `go fix -diff`, the package tests, and golangci-lint.
  `GOLANG_SKILLS_EDIT_TESTS=off` / `GOLANG_SKILLS_EDIT_LINT=off` switch parts
  off. In a git checkout it also notes functions pushed past cyclomatic 10
  since HEAD (`helper complexity`, `hooks/helper/complexity.go`);
  `GOLANG_SKILLS_EDIT_COMPLEXITY=<limit>|off`. Never blocks.
- `go-prompt-routing.sh` (UserPromptSubmit) and `go-subagent-routing.sh`
  (SessionStart and SubagentStart) inject one note naming the router and
  `go-style-core` before the first edit; silent otherwise. On SubagentStart
  this hook and the ladder hook print JSON `additionalContext`: a subagent
  never sees plain stdout.
- `go-restraint-ladder.sh`: SessionStart and SubagentStart in a Go directory
  print `LADDER.md` from the ladder heading to its end plus the session's
  `lite`/`full`/`ultra` row from go-code's Intensity table, both read at run
  time; UserPromptSubmit records a level word in `<state>/intensity`.
  `GOLANG_SKILLS_LADDER=lite|full|ultra|off`.
- `go-verification-routing.sh`: in a session with a router loaded,
  PreToolUse on `Bash` blocks a repeated runtime check after a Go edit until
  `go-linting` is loaded and the receipt verifier the edit hook printed was
  attempted; Stop blocks a final message whose `pass (hook)` /
  `pass (receipt)` claims lack current verifier credits, or one that claims a
  speedup when no `bench-compare.sh --verdict` ran in the session.
  `GOLANG_SKILLS_VERIFICATION_GATE=off` disables it;
  `GOLANG_SKILLS_SPEED_GATE=off` only the speed check.
`evals/hook_test.go` drives the first five; `evals/verification_routing_test.go`
drives the sixth.

The routing, prompt, and edit hooks also append to a usage log,
`<CLAUDE_PLUGIN_DATA>/usage.jsonl` (`hooks/helper/usage.go`), through
`hook_usage` in `go-hook-helper.sh`: `load`, `block`, and `check` events
holding the time, the plugin version, the session id, and beyond those skill
names, check statuses, and linter and rule names only.
It outlives the two-day prune of `routing/`, `checks/`, and `verification/`;
`bash hooks/go-hook-helper.sh stats [--json] [--days N] [log ...]` summarizes
it by sessions (from a terminal it looks under `CLAUDE_CONFIG_DIR` or
`~/.claude`), and `GOLANG_SKILLS_USAGE_LOG=off` stops it.
`evals/usage_log_test.go` drives it.
`golang-skills-inline` holds `--plugin-dir` sessions (abrun and evalrun among
them), `golang-skills-golang-skills` the installed plugin's.

### Rule ownership

Every rule has one owner skill; other skills route to it in one or two lines
plus a link. `docs/RULE_OWNERSHIP.md` is the map and is updated before guidance
appears in a second skill. `TestRuleOwnershipMap` pins specific needles
("Reduce Nesting" only in go-style-core, `loggerFromCtx` only in the logging
reference); `TestRestraintLadder` and `TestDeleteFirstRule` pin that those two
rules each live in exactly one file. The map's "Scope Exceptions" section
records where this repository's own tooling deliberately departs from a
skill's advice (the CI workflow is the main case). Do not "fix" those without
updating the record.

### Invariants the eval tests enforce on skill files

Spread across `evals/eval_test.go`; an ordinary edit trips them:

- `SKILL.md` at most 400 lines and 27 KB, largest fenced block at most 40
  lines; references at most 300 lines, with a `## Contents` TOC when over 100
  and holding more than one section. `TestCompactionKeepsPerEditRules` pins
  the sections that must sit in the first 5,000 tokens.
- Frontmatter is `name`, `description`, and (script-backed skills only)
  `allowed-tools`. Descriptions are goldens in
  `TestFrontmatterDescriptionsInvariant`: changing one means changing the test
  in the same commit.
- Exactly one `## Resource Routing` section listing every file under
  `references/`, `scripts/`, `assets/` (an unlisted file fails as an orphan),
  and a `## Related Skills` section. Every relative link and `#anchor` must
  resolve (`TestCrossRefs`; the CI link check also covers `docs/`, `agents/`,
  and root Markdown).
- No Go version marker, "since Go 1.NN" history, or older-Go fallback at or
  below the 1.27 baseline anywhere under `skills/`
  (`TestNoPreBaselineVersionNotes`). Only an API newer than the baseline
  carries `(Go 1.NN+)`; such markers are checked against
  `$GOROOT/api/go1.NN.txt` by `TestVersionClaimsMatchToolchain`, and a
  `SKILL.md` body naming one needs a `> Compatibility:` note pointing at
  `skills/go-style-core/references/COMPATIBILITY.md`.
  `TestGoVersionBaseline` pins the 1.27 baseline and specific rows.
- Reference files open with `> Sources:`, `> Authority:`, `> Last verified:`
  within the first 12 lines.
- No `$N` or `$ARGUMENTS`, escaped or not, in a `SKILL.md`
  (`TestSkillBodyArgumentPlaceholders`): Claude Code substitutes skill
  arguments into the body, code fences included, and other hosts show the
  backslash. Prose writes `$N`; SQL with placeholders lives in references.
- Self-contained Go example blocks are extracted and compiled (some run) by
  the `*_examples_test.go` files. A deliberate fragment starts mid-function or
  is introduced as one in the sentence before it.
- Counts stated in `README.md`, `README.uk.md`, `.claude-plugin/plugin.json`,
  and `.claude-plugin/marketplace.json` (skills, reference files, scripts,
  asset templates, trigger and quality evals) must equal what is on disk, and
  the two manifests must agree on the version (`TestManifestCounts`). Adding a
  reference or script means updating all four files; the Ukrainian README is a
  mirror, not optional.

`docs/SKILL_AUTHORING_TEMPLATE.md` is the authoring contract behind these,
including how to write for a capable model: cut what it already knows, put the
exception in the code sample rather than a caveat beside it, state a rule's
scope in the rule, name the check that fails when the rule is broken.

### Bundled scripts

The 12 `skills/*/scripts/*.sh` share one CLI contract: `--help`, `--json`,
exit 0 clean / 1 findings / 2 usage or environment error, `--limit` where
output is unbounded, `--force` on the two that write files. JSON shapes are
specified in `docs/SCRIPT_JSON_CONTRACTS.md` and asserted by
`TestScriptFunctional` against `evals/fixtures/<area>/` (each area has a clean
tree and a violations tree; `no_go_files` checks the empty-scan status
marker). Scripts resolve paths relative to their installed skill directory and
run against the target project. Skill text writes every command as
`bash <installed-skill-dir>/scripts/<name>.sh` (`TestScriptCommandsRunThroughBash`).

### Evaluation harnesses

- `evals/cmd/evalrun` runs `evals.json` (`trigger_evals`, `quality_evals`)
  through `claude --plugin-dir` in an empty scratch dir with tools cut to
  `Skill` (plus read-only tools for quality), records which skills fired, and
  has a second model grade quality answers. `evals/internal/evalplugin` stages
  a copy of the plugin so restricted sessions can read references without
  seeing fixtures.
- `evals/cmd/abrun` measures the code a session writes, not its prose, across
  arms: `no-skill` (control), `baseline` (this tree), `reference`
  (`-reference-root` to another checkout; the arm for before/after claims),
  and one arm per `evals/ab/variants/*.md` spliced into
  `go-code-refactor/SKILL.md`. Three corpora, never averaged together:
  `evals/ab/<fixture>` refactor (score is lines removed with behavior held),
  `evals/ab/_implement` (stub bodies; the hidden golden test is the spec), and
  `evals/ab/_review` (seeded defects scored against
  `_golden/<fixture>/key.json` by source line). `_golden/` is copied in after
  the session and never reaches the model; the model's own tests are renamed
  `*_test.go.model` first. `-runner` supports claude, codex, copilot, grok, and
  opencode with differences documented by the runner implementations; compare
  arms within one runner. `no-skill` vs `baseline` only shows a fixture has a trap;
  `reference` vs `baseline` is what judges a skill edit.
- Model-driven runs are exploratory and their reports, traces, and scratch
  trees stay outside this repository. If a result is published elsewhere,
  retain the raw JSON with it and compare arms within one runner.

## Conventions

- Changes are recorded under `## [Unreleased]` in `CHANGELOG.md`. A release is
  one `release: X.Y.Z` commit bumping `.claude-plugin/plugin.json`,
  `.claude-plugin/marketplace.json`, and the changelog heading, then an
  annotated `vX.Y.Z` tag; CI creates the GitHub release from that changelog
  section once validation passes. `docs/RELEASE_CHECKLIST.md` lists the validation set.
- Go baseline is 1.27, the minimum for both the toolchain and the module's
  `go` directive (1.26 is not supported).
  `skills/go-style-core/references/COMPATIBILITY.md` is the
  source of truth for every version-sensitive claim and says how to re-verify
  each against the installed toolchain. The language version is the module's
  `go` directive, not the installed Go. `go-release-watch.yml` reads the
  baseline sentence in that file and `GOLANGCI_LINT_VERSION` in
  `validate-skills.yml` by regex, so keep both spellings intact.
- Skill wording is judged by measurement, not by reading: a claim that an edit
  helps needs a reference-vs-baseline `abrun` run with raw output retained
  outside the repository. The
  400-line cap is a ceiling, not a target; cut only on measured evidence.
- `source/` snapshots keep upstream licenses and provenance headers, and
  `THIRD_PARTY_NOTICES.md` must cover every file there. Project files are
  Apache-2.0.
