# Maintainer guide

## Source Watch

[Source Watch](../.github/workflows/source-watch.yml) runs monthly on the
fifth at 08:17 UTC or on manual dispatch. For a local check, install Bash,
jq and authenticated GitHub CLI and run `bash scripts/check-source-versions.sh`
from the repository root. No model or write permission is required.

The [manifest](../scripts/source-versions.json) lists reviewed GitHub files,
full commit IDs and skills to inspect first. The script compares each file's
blob at that revision with its blob on the default branch. The job summary
links to both file revisions and the repository comparison.
Changes elsewhere in the repository do not trigger a report for that file.

| Exit | Meaning | Action |
|---|---|---|
| 0 | All files match | No review needed |
| 1 | Content changed | Review the differences and affected rules |
| 2 | Incomplete check | Check API access, rate limits and moved files. Also review any reported changes |

A nonzero exit flags the scheduled run for attention. Advance a manifest
revision only after review. Keep snapshot provenance in
[Third-party notices](../THIRD_PARTY_NOTICES.md) intact. The watch never
rewrites snapshots, updates skills or opens a pull request.

## Skill checks

Run focused checks from the repository root.

```bash
(cd evals && go test -count=1 -run 'TestManifestCounts/README.md' .)
(cd evals && go test -count=1 -run 'TestRoutingGate|TestPromptRouting|TestVetHook|TestSubagentRouting' .)
(cd evals && go test -count=1 ./cmd/abrun/)
```

Most structural checks live in `evals/eval_test.go`.
`TestTriggerExpectations` fails if one query both requires and forbids a skill.
It logs a warning if another description shares three terms with a query.
A passing run hides warnings. To read them, run this command from `evals/`:
`go test -count=1 -v -run '^TestTriggerExpectations$' .`

`skill-lint` reports `SK001` if a description has no condition and `SK002` if a
`SKILL.md` names no checkable action. Both are candidates.

- Keep each skill within 27 KB. Limit each fenced block in a skill to 40 lines.
  `TestCompactionKeepsPerEditRules` checks which sections appear in the first 5,000 tokens.
- Use `name` and `description` in frontmatter. Only skills with scripts can add
  `allowed-tools`. If a description changes, update `TestFrontmatterDescriptionsInvariant`
  in the same commit.
- Include one `## Resource Routing` section and a `## Related Skills` section.
  Check links and anchors with `TestCrossRefs` and `TestRelativeLinks`.
- In the first 12 lines of a reference, include `> Sources:`, `> Authority:`
  and `> Last verified:`. If a reference exceeds 100 lines and has several
  sections, add a `## Contents` table of contents.
- In skills, omit version markers, history and fallbacks for Go 1.27 or earlier.
  For newer APIs, use `(Go 1.NN+)`. If you name one in a skill body, add a
  `> Compatibility:` note that links to the compatibility guide.
  Check `TestNoPreBaselineVersionNotes`, `TestVersionClaimsMatchToolchain`
  and `TestGoVersionBaseline`. The toolchain records APIs in `$GOROOT/api/go1.NN.txt`.
- Claude Code substitutes numeric arguments and `$ARGUMENTS` even in code
  fences. In skill bodies, use the literal `$N` for a generic placeholder.
  Put SQL with numbered placeholders in references. A backslash can appear
  on other hosts. See `TestSkillBodyArgumentPlaceholders`.
- The `*_examples_test.go` tests compile complete examples and run some of them.
  Start a fragment inside a function or introduce it as a fragment.
- `TestManifestCounts` checks the counts of skills, references, scripts, asset
  templates and trigger and quality evaluations. Both manifests must agree on the version.
- `TestRuleOwnershipMap` checks where rules appear. For example, keep
  “Reduce Nesting” in `go-style-core` and `loggerFromCtx` in the logging reference.
  `TestRestraintLadder` and `TestDeleteFirstRule` each check for one source.
  For CI exceptions, see “Scope Exceptions” in [the ownership map](RULE_OWNERSHIP.md).

`skill-lint` checks wording in `skills/`, `agents/` and `rules/`. Run it from
the repository root. To check specific files, add paths relative to `evals/`.

```bash
go -C evals run ./cmd/skill-lint
go -C evals run ./cmd/skill-lint --json ../skills/go-code/SKILL.md
```

- The compiled command exits 1 for an exact finding of level Error or Warning and
  2 for a usage, read or exception error. `go run` returns 1 in both cases.
- A person decides on each `candidate`. Info findings and candidates do not change
  the exit code. See [candidate review](SKILL_AUTHORING_TEMPLATE.md#review-wording-candidates).
- The command skips code, block quotes, comments and quoted text. It does not
  check a rule written as a `>` block quote.
- To allow a phrase, add its file, rule, phrase and reason to `repoExceptions` in
  `evals/cmd/skill-lint/main.go`. An exception that matches nothing is an error.
- `TestRepository` in `evals/cmd/skill-lint` applies the same rules in CI.

To check rule accuracy, run
`go -C evals test -count=1 -v -run '^TestWordingCorpus$' ./cmd/skill-lint`.
Each row of [the sample set](../evals/cmd/skill-lint/testdata/wording.tsv)
pairs an expected label with a tab and one example. Use a rule ID for an exact
match, append `?` for a candidate or use `-` for no finding.
The test reports precision and recall by rule ID and checks candidate status
separately. The examples cover known cases. Scores apply only to this set.

Run scripts against the target project. In skills, write
`bash <installed-skill-dir>/scripts/<name>.sh`. See `TestScriptCommandsRunThroughBash`.
Scripts resolve their own resources from the install directory.
Check `--help`, `--json`, `--limit` for unbounded output and `--force` for
scripts that write files where applicable. Exit 0 means success, 1 means
findings and 2 means a usage or environment error.
[Script contracts](SCRIPT_JSON_CONTRACTS.md) describe the output.
`TestScriptFunctional` uses clean, violation and `no_go_files` fixtures
under `evals/fixtures/`.

## Claude Code hooks

`hooks/hooks.json` registers six Bash scripts. They use Go for parsing,
routing, verification and check receipts. On first use, `hooks/go-hook-helper.sh`
builds `hooks/helper` into
`${XDG_CACHE_HOME:-~/.cache}/golang-skills/hook-helper-<cksum>`.

### Skill selection

`go-prompt-routing.sh` handles UserPromptSubmit. `go-subagent-routing.sh`
handles SessionStart and SubagentStart. When Go work needs a routing note,
the note names the router and `go-style-core`. At SubagentStart, the routing
and ladder hooks use JSON `additionalContext` because subagents cannot see plain stdout.

In a Go directory, `go-restraint-ladder.sh` reads the ladder section through
the end of `LADDER.md` at session and subagent start. It includes the current
row from the Intensity table in `go-code`. UserPromptSubmit records the level
in `<state>/intensity`. Set `GOLANG_SKILLS_LADDER=lite|full|ultra|off`.

`go-code-routing.sh` records Skill and Read calls in `loaded` after each call.
Before Edit or Write changes a Go file, the hook checks for a router,
embedded or standalone style rules and the owners. If the router is missing, check `prompted`.
The default is `go-code`. With `CLAUDE_PLUGIN_ROOT` set, messages use
`golang-skills:<name>`.

- After compaction, only loads after the line count in `<state>/compacted` count.
- Missing loads block the edit with exit 2. The `reminded` log grants no
  permission. A third stalled retry of the same edit returns `continue: false`.
- If the plugin copy lacks a skill's `SKILL.md`, the hook reports it and
  allows work without it. `GOLANG_SKILLS_ROUTING_GATE=off` disables the gate.
- When Claude Fable 5.2 or Mythos 5.2 loads `go-code-refactor`, PostToolUse
  adds the Fable guide's ownership sentence to `additionalContext`.
  `hooks/helper/model.go` checks the payload's `model` first, then the last
  assistant message in `transcript_path`. `GOLANG_SKILLS_OWNERSHIP=off` disables this addition.

### Compact routing

For a documented local stub the prompt hook records one package. The edit
gate accepts embedded rules only after this session observes go-code via
Skill or a whole Read from this installation. It checks the content digest
again before edits and verification. Compaction, changed files in the plugin,
scope expansion and specialist decisions require fresh evidence or full owners.
A hook confirmation appears as routing.confirmed.embedded_loads when captured.
It never adds Skill calls or standalone style loads.

Without shell access trace the contract and report checks as unavailable.
With Bash, use the same latest-edit verifier for either route. Only matching
checks with hook_credit=true on verifier success count. Run uncovered checks
directly, including after a stale, foreign or incomplete receipt. Load
go-linting in full for lint diagnosis.

### Edit and verification checks

After Edit or Write changes a Go file, `go-vet-on-edit.sh` runs gofmt, vet,
`go fix -diff`, package tests and golangci-lint. It never blocks.
To disable tests or lint, set `GOLANG_SKILLS_EDIT_TESTS=off` or
`GOLANG_SKILLS_EDIT_LINT=off`. In Git, `helper complexity` reports functions
that crossed cyclomatic complexity 10 since HEAD. See `hooks/helper/complexity.go`.
Use `GOLANG_SKILLS_EDIT_COMPLEXITY=<limit>|off` to change this check.

When a router is loaded, `go-verification-routing.sh` checks Bash calls.
After a Go edit, load `go-linting` unless compact rules are current. Try the receipt verifier from the edit
hook before repeating a runtime check. At Stop, the hook blocks `pass (hook)`
and `pass (receipt)` claims without current credits. A speedup claim needs
a session run of `bench-compare.sh --verdict`. Set `GOLANG_SKILLS_SPEED_GATE=off`
to disable the speed check alone. `GOLANG_SKILLS_VERIFICATION_GATE=off`
disables the gate.

The gate parses the Bash text and never runs it (`hooks/helper/shell.go`). It
finds a check in compound commands, substitutions, `bash -c` text, text piped
or redirected to a shell, and a script that the same call writes and runs.
It ignores text that the call only stores or prints. The parser does not follow
variables, aliases, functions or scripts from earlier calls. Add a case to
`TestCommandForms` before you change it. All 14 verification blocks in the
2026-12-24 Opus 5.6 run stopped real checks, so do not expect a parser change
to reduce their number. See `evals/verification_routing_test.go` for this hook
and `evals/hook_test.go` for the other five.

### Session state

Routing state lives in `${CLAUDE_PLUGIN_DATA:-$TMPDIR/golang-skills-hooks}/routing/<session>/`.
Subagents use `<session>/agent-<agent_id>/`. A fork keeps its parent's state.
Verification uses the same session keys.

The routing, prompt and edit hooks call `hook_usage` to append `load`, `block`
and `check` events to `<CLAUDE_PLUGIN_DATA>/usage.jsonl`. Each event records
time, plugin version and session ID. Other fields cover only skill names,
check status, linters and rule names. See `hooks/helper/usage.go` and
`evals/usage_log_test.go`.

The log survives the two-day cleanup of `routing/`, `checks/` and `verification/`.
To disable logging, set `GOLANG_SKILLS_USAGE_LOG=off`. For a session summary,
run `bash hooks/go-hook-helper.sh stats [--json] [--days N] [log ...]`.
From a terminal, it searches under `CLAUDE_CONFIG_DIR` or `~/.claude`.
Look in `golang-skills-inline` for `--plugin-dir` sessions and
`golang-skills-golang-skills` for the installed plugin.

## Model evaluations

Run these examples only on request. From the root, set up a separate output
directory and enter `evals/`. Then choose the command for your task.

```bash
results=$(mktemp -d) || exit 1
echo "$results"
cd evals || exit 1
```

```bash
# Trigger + quality evals from evals/evals.json through `claude -p`
go run ./cmd/evalrun -set validation -kind all -j 2 -out "$results/evals-results.json"

# Chosen quality cases, repeated, and the no-plugin control for a new case
go run ./cmd/evalrun -kind quality -ids 65,66 -n 3 -out "$results/base.json"
go run ./cmd/evalrun -kind quality -ids 65,66 -n 3 -no-skill -out "$results/control.json"
# Case 74 with Bash allowed for `go doc` only (read-only otherwise)
go run ./cmd/evalrun -kind quality -ids 74 -n 3 -go-doc -out "$results/godoc.json"

# Review corpus as a deep security audit (go-security-auditor, Agent tool),
# scored by the same keys. Compare against the same run without -audit
go run ./cmd/abrun -corpus review -audit -tasks payouts,console -arms baseline -n 3 -out "$results/audit.json"
# The same audit coordinated across the security agents (mapper, auditor,
# validator) with the audit-store.sh run store. This needs -audit and -shell go
go run ./cmd/abrun -corpus review -audit -team -shell go -tasks payouts,console -arms baseline -n 3 -out "$results/team.json"
# No model: gosec through golangci-lint and govulncheck, scored by the same keys
go run ./cmd/abrun -corpus review -arms tools -tasks payouts,console -n 1 -out "$results/tools.json"
# Fix the fixture's findings. Results are scored by the hidden exploit tests in _golden/<fixture>/
go run ./cmd/abrun -corpus review -remediate -shell go -tasks payouts,console,tenantlink -arms baseline -n 3 -out "$results/fix.json"

# Compare this tree with a second checkout next to the repository
go run ./cmd/abrun -corpus implement -reference-root ../../golang-skills-before \
  -arms reference,baseline -n 5 -j 4 -effort medium -keep -out "$results/run.json"
```

`evalrun` uses `claude --plugin-dir` in an empty scratch directory.
It reads `trigger_evals` and `quality_evals` from `evals.json`.
For a paired comparison, keep the same cases and pass `-plugin-root` with
a trusted snapshot of the other plugin. Use `-effort medium` for both the
answer and judge. Set both model flags explicitly. The option
`-trigger-filter "Check direct selection"` selects the new trigger cases.
The judge returns one ordered, numbered result per assertion. Missing evidence,
a duplicate ID or a missing verdict invalidates the run. Quality scores measure
the answer. Use trigger cases to check skill selection and the implementation
fixtures `startup` and `replay` for executable checks.
Trigger cases can use Skill. Quality cases also get read-only tools.
The runner records skill selection. A second model grades quality answers.

`evals/internal/evalplugin` stages the plugin so the model can read references
without seeing fixtures. For Claude, both runners set
`CLAUDE_CODE_DISABLE_CLAUDE_MDS=1` and `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`.
The `--restricted` flag alone ignores only the settings files.

### Compare changes with abrun

Compare results within one runner. The `-runner` choices include claude,
codex, copilot, grok and opencode. Compare `reference` from a second checkout
with `baseline` from this tree to assess a skill change. A `no-skill` control
can reveal a trap in a fixture. Each file in `evals/ab/variants/*.md` adds
a variant of `go-code-refactor/SKILL.md`.

Keep the three corpora separate. Each measures a different result.

- For refactoring, `evals/ab/<fixture>` measures lines removed while behavior stays the same.
- For implementation, `evals/ab/_implement` supplies stubs. Hidden tests define the contract.
- For review, `evals/ab/_review` contains seeded defects. The key in
  `_golden/<fixture>/key.json` identifies each defect by source line.

Most implementation tasks pass without any skill, so they cannot show a gain in
correctness. To compare correctness, use the tasks on which Haiku 5.5 failed
without skills at medium effort (2026-12-24):

| Task | Without skills | With skills and Go shell | With the ladder's safe-change rule | What the failed runs missed |
|---|---:|---:|---:|---|
| `newsletter` | 0/3 | 0/6 | 1/3 | Subscribers must not see each other's addresses |
| `credentials` | 0/5 | 0/6 | 6/6 | A password change ends the account's sessions |
| `resend` (before 2026-12-25) | 0/6 | 0/6 | 3/3 | Each SMS costs money, so repeated requests need a limit |
| `attachments` | 1/3 | 6/6 | not run | `part.Close` reads the rest of an oversized upload |
| `casefile` | 2/3 | 20/22 | not run | The row limit must also stop the read, not only the import |
| `linkcard` | 6/9 | 4/6 | 3/3 | A customer's link must not reach internal addresses |

With the rule, both failed `newsletter` runs hid the subscribers but also moved
the welcome message for one person to `Bcc`.

The `resend` prompt changed on 2026-12-25. It now states the contract that the
hidden test checks: one Service instance sends a phone number at most one new
code per minute, also for concurrent requests. The hidden test releases ten
callers together and counts messages. The table row measures the old prompt.
The `zoning` test store now returns only the snapshots that overlap the
requested period, with their full bounds.

These contracts also changed on 2026-12-25, after 1.76.0. Each hidden test
checks a clause that the task states.

| Task | Clause |
|---|---|
| `account` | Two concurrent PATCH requests that change different settings both survive in one process |
| `profile` | A panic of `Fetch` is an error for every waiting caller. A caller can leave alone. `FetchTimeout` bounds the fetch |
| `pool` | A run cancelled before its end returns `ctx.Err()`, even if the started jobs return nil. An earlier failure wins |
| `gateway` | The handler answers a direct `OPTIONS *` with 404. Over a connection `http.Server` answers it with 200 itself |
| `newsletter` | `Send` takes `to []string` and delivers nothing for a nil or empty list |
| `fetch` | `PlaceOrder` follows no redirect, so a 307 or a 308 leaves one POST at both addresses together |

Compare arms only within one `fixtures_sha256`. A report has one digest for all
its arms, and the new digest differs from the one of 1.76.0. Do not compare the
results of these tasks with older reports.

A pilot on 2026-12-29 compared looser wording with the current text for three
rules: `go doc` before each new API, the Reader Pass reruns and the instruction
files to read. It ran `fetch` once per arm on Opus 5.6 at medium effort with
`-shell go`. Both arms passed the hidden tests.

| Arm | Cost | Tool calls |
|---|---:|---:|
| Current text (`reference`) | $2.15 | 24 |
| Looser text (`baseline`) | $2.75 | 45 |

One session per arm proves neither a gain nor a loss. The full comparison did not
run, so the looser wording was not adopted. Compare both texts on Opus 5.6 and
Haiku 5.5 before you loosen these rules.

Both changes give the corpus another `fixtures_sha256`. Compare arms only within
one digest. Run every arm again instead of comparing with an older report.
`TestGoldenCatchesControlDefects` puts one known defect at a time into a
reference solution and names the hidden test that must fail.

Before you add a task, run it with `-arms no-skill -n 5`. Keep it only if some
runs fail for the intended reason. Read the failed diffs: a hidden test must
accept every correct design. Put a reference solution in
`_golden/<fixture>/fixed.go.txt`. `TestReferenceSolutionsPassGolden` checks it.

The runner renames model tests to `*_test.go.model` before it copies in
`_golden/`. The model never sees the hidden tests. Keep raw JSON with
published results. Treat model runs as exploratory.

Claude sessions default to no shell. OpenCode keeps its default shell permissions.
Use `-shell go` for
Go tools and bundled scripts. The `commands` field counts calls.
For gopls, use `-gopls mcp` with its own `--mcp-config` or `-gopls cli` with
`Bash(gopls:*)`. Check `gopls_calls` per result.
With `-keep`, the runner prints the directory under `$TMPDIR/abrun-keep-*`.

### OpenCode checks

Use `-runner opencode -opencode-hooks` to install the adapter in each skill
arm. The control has no plugin. A new implementation prompt requests one
batch of skill loads. The first production Go read can add one contract
reminder per session. After a Go edit the next request includes checks
that need attention. This is advice. OpenCode has no final Stop check.

The adapter handles Edit, Write, MultiEdit, patch destinations and simple
literal `cat` heredocs under the workspace. It skips dynamic shell paths.
OpenCode queues successive Go writes until the next model request or
shell command. It checks each distinct file and runs package checks once
per group. Patch destinations share the same package grouping. Pending
packages stay visible across requests. The adapter warns once per observed
loss of a named test, including in a file that still has other tests.

After the final edit, use the displayed `--gate` command to verify receipts.
Run `bash hooks/go-check-receipt.sh --finish <receipt-dir> <package-dir>`
for the optional package baseline. This explicit command checks formatting,
build, vet, race tests with passing test events and the bundled lint policy.
Only current, matching vet and lint checks can be reused. A missing check,
a failed check or a changed snapshot leaves the package unconfirmed.
A subsequent edit can invalidate evidence across packages in the same
module. Complete any wider project gates separately. If the project uses
different rules, report the actual checks and any outstanding baseline
items. A reminder cannot block a final answer.

 Run `bun test evals/testdata/opencode-hooks.test.ts`
to exercise the adapter with scripted callbacks and real helper scripts.

### Offline study

`abrun study` reads saved reports and prints JSON. It runs no model and changes
no skill. Run the synthetic example from `evals/`:

```bash
go run ./cmd/abrun study cmd/abrun/testdata/study/experiment.json
```

The output must match `cmd/abrun/testdata/study/expected.json`. It shows two
pairs, one improvement and a success difference of 50 percentage points.

An experiment file has `"version": 1`. Paths in it start at its directory.

| Field | Content |
|---|---|
| `mode` | `rule` (default) or `delegation` |
| `rule` | `id`, `file`, `section` (the full heading line), `before_sha256`, `after_sha256`, `action` and optional `applies_to` |
| `selection` | `automatic` (default) or `forced` if the harness or prompt loaded the skill |
| `groups` | one `before` and `after` pair per model and effort, each with `report`, `arm` and `snapshot` |
| `train`, `validation` | optional task names; a task cannot be in both |
| `evidence` | manual client checks |

`action.do` is an event such as `check:go_test`, `check:go_vet`,
`check:go_build`, `check:lint`, `read:go_test`, `read:go`, `edit:go` or
`skill_load:go-http`. `action.before` names the event that must come later.
The study rejects an unknown event and an `applies_to` task that no report contains.

To prepare a rule experiment:

1. Keep a copy of the plugin tree for each version: `.claude-plugin`, `skills`,
   `agents` and `hooks`. Change one section of one file.
2. Run `abrun` for each copy with `-reference-root` and the same tasks, `-n`,
   `-seed`, model, effort and tools. Add `-keep`, because the study reads the
   traces. This step costs tokens. Run it only on request.
3. Record `shasum -a 256` of the rule file from both copies.
4. Keep reports, traces and snapshots outside the repository.

The study estimates a rule only for the Claude runner. Reports from other
runners lack `cli_version`, `tools` and `fixtures_sha256`, so the study rejects them.

Both reports must have the same conditions.
The snapshots must match the report digests and differ only inside the section.
`rejected_pairs` and `reasons` say what failed. An old report still shows its
run counts.

Read each attempt's fields separately. `selection`, `loaded` and `execution`
are `unknown` if the trace is truncated and the event is absent. `selection` is
`hook_recommended` if a hook other than `SessionStart` named the skill. It is
`read_directly` if the model only read the `SKILL.md` file. `success` comes
from hidden tests or the review key. It does not prove that the rule ran.
For remediation, success requires a build, all measured defects fixed and no
regression. The study excludes pairs without measurable defects.

A refused or failed tool call does not count as `performed`. A check that ran
and exited with an error does. If the rule specifies `action.before`, the trace
must also show that later action. The study reads literal Bash commands in
order, including simple sequences and successful `&&` chains. It never runs
the commands. Complex shell syntax can leave execution `unknown`.

`first_divergences` shows the first action that differs from a successful
attempt on the same task. Only accepted pairs from compatible reports can
contribute to divergences and hypotheses. A divergence does not prove cause.

A hypothesis needs the same unnamed step in two independent attempts with
complete traces. It uses only tasks outside `validation`. Check the wording
change on the `validation` tasks. A result covers these tasks, models and
repetitions only. One pilot does not justify a general change.

`tokens_per_success` divides input, cache and output tokens of all measured
attempts by successes. It is absent if any part is unknown or nothing succeeded.

The matrix covers Claude Code, Codex and Cursor. A cell stays `unverified`
without evidence. A harness failure is not evidence. Each evidence entry needs
`client`, `client_version`, `check` (`packaging`, `selection`, `execution` or
`result`), `status` (`pass` or `fail`), `task` and `proof`. A manifest check supports `packaging` only.

#### Compare direct and delegated runs

Run the second arm with `abrun -delegate`. The flag works with the Claude runner
and the implement corpus. Without it, `abrun` does not change.

```bash
go run ./cmd/abrun study cmd/abrun/testdata/study/delegation.json
```

Set `mode` to `delegation`. Give both sides the same `contract` (`budget`,
`permissions`, `acceptance`) and `usage_scope`:

- `includes_children`: the report's usage already contains subagent tokens.
  The study does not add `child_tokens`.
- `parent_only`: add `child_tokens` for each `task#rep`.

Use `-keep` for both runs. The study requires complete traces, no agent call
before and a successful `Agent` or `Task` call after. Each attempt reports
`delegation` as `direct`, `confirmed`, `failed` or `unknown`. A confirmed call
does not prove that the child completed the whole task. The standard
`abrun protocol` accepts only direct runs.

If child usage is missing, the study keeps the result and leaves total tokens
absent. In the example the delegated side lacks `fetch#2`. `mean_duration_ms`
is the session time, which includes subagents.

### Compare skill bodies

To assess one skill, use `-corpus implement -arms baseline,without-go-testing`
with the same runner, model and tasks. Replace `go-testing` with any installed
Go skill name. Select more variants by listing more `without-go-…` arms.
Each arm adds a complete set of model calls. The harness replaces the body
in a temporary copy and keeps discovery metadata, references, scripts and
hooks. This measures the effect of entry instructions while shared rules
remain active. It cannot isolate the whole skill or prove causation.

Read `skill_contributions` for paired baseline minus variant differences in
valid runs, retained passing tests and mean turns. Pairs share task and
repetition and exclude CLI errors. Check `baseline_loaded` before drawing
conclusions about a rarely selected skill. Inspect `efficiency` for first
pass results and spend, input plus output tokens and CLI time per valid
run. Numerators include unsuccessful attempts. Missing measurements or
zero valid runs leave the corresponding ratios absent.

### Read the results

- `contracts` tracks named top-level Test functions in the target package.
  Counts distinguish retained additions, changed bodies, removed tests
  and passing events for added or changed tests. `assertion_changes`
  flags edits to common assertion calls for review. It cannot recognize
  every helper or tell whether an assertion got weaker. The adapter counts
  observed test disappearance and package confirmation events separately.
- Add `-prove-tests` to replay retained test files against original code in
  a disposable module. A named failure followed logically by a pass on
  the implementation is evidence that the test distinguishes versions.
  Replay occurs after the session and cannot prove chronological test order.
  Missing fixtures, incompatible APIs or a compile error can leave the
  result unmeasured.

- OpenCode `routing.confirmed` separates first attempts from
  `router_before_first_success` and `test_first_success`. These describe
  observed tools. A test file alone cannot prove contract coverage.
  Overlap, opaque execution and patches can leave order unknown.
  `hook_events` counts adapter replies, `hook_contexts` counts notes
  appended to tool results, and `attributed_gate_blocks` excludes
  `verification_blocks`. The optional log holds event categories only.
  Missing telemetry stays unmeasured. A process in the session can affect
  this log, so never use it to grant verification credit.
- `steps.session_ms` measures OpenCode CLI time including hooks. Token
  means cover runs where every step reported positive input and output.
  Read `metered_turns` before comparing totals. Cache usage is excluded.
- `new_lint` matches production diagnostics by file, rule, text, column and
  source lines, falling back to line number without source. Repeated
  findings count individually. Identical code in the same file can be
  ambiguous. Keep absolute lint counts and suppression changes alongside it.
- For all 26 implementation tasks, omit `-tasks`. Add `-race-tests` to run
  the original model suite and hidden contracts under the race detector.
  A suite with no passing test events is skipped if it exits successfully.
  Mutation probes run separately without race instrumentation.
- `-cross-tests` runs the tests from each arm on the code from every other arm, for the
  same task and repetition. See [Cross tests](#cross-tests).
- `routing.confirmed.blocks` describes the calls that a plugin gate blocked.
  `routing` and `verification` count only blocks that an ID ties to one call.
  `retried` counts blocked calls that the session sent again with the same tool
  and the same command or input. `unlinked` counts blocks without a known call.
  They are in no rate. If `evidence` is `partial`, read the counts as a lower
  bound. A missing `blocks` object means no data, not zero.
- `routing.confirmed.blocks.events` has one entry per block. `cause` comes from
  the gate's own message: `missing_skill`, `compacted_skill` (loaded before a
  compaction), `verifier_first` (the receipt check must run alone first) or
  `unknown`. `skills` names what the message says to load. `linked` says whether
  the call is known. A block can have a known cause and `linked: false`.
  An exit code of 2 without text gives `unknown`. Text in a command's output is
  not a block. The entry holds no command or path. A cause does not show that a
  block was needless. An older report has no `events`, and the summary prints
  `not recorded`.
- `-mutants N` samples changed production lines only. Operators flip
  comparisons or Boolean returns, change boundaries, drop branches,
  replace a returned `err` with nil or skip a standalone call.
  `sites` counts all mutants of the changed lines and `attempts` lists the
  sample with an `outcome` and a `reason` for each mutant.

  | `outcome` | Meaning |
  |---|---|
  | `caught`, `survived` | A test failed, or all tests passed. Only these count in `total` |
  | `excluded` | `build_failure`, or `equivalent` if the mutant provably changes nothing |
  | `uncertain` | The run failed without a failing test: `timeout`, `panic` or `no_test_failure` |
  | `not_run` | The series stopped, because the source could not be restored |

  `evidence` is `complete` or `partial`. It is `partial` if a mutant is
  `uncertain` or `not_run`. The protocol credits only `complete` sessions.
  An older report has no `evidence`, so its coverage is unknown.
  If the series stops, the report keeps the score so far beside
  `mutation_unmeasured`. If no mutant was caught or survived, the summary
  prints no percentage.
  The equivalence rule covers one form: `if x > limit { x = limit }`, for a
  local integer or string and a condition without calls. Review the other
  surviving sites manually for semantic equivalence and missing coverage.
  A session without tests earns zero detections without executing probes.
- For Claude, `steps` counts turns, calls by tool, calls before the first
  Go edit, output tokens and thinking tokens. Each arm prints `steps/run`.
- Review results include `precision`, `recall`, `f1`, `fp_rate` for baits,
  `validation_accuracy` and `cost_per_true_finding`. A zero denominator gives
  `null`. In `review_metrics`, `reproducibility` is the mean pairwise Jaccard
  similarity of `found_ids` for each arm.
- `-team` records `audit: "team"` and counts starts by `subagent_type` in `steps.agents`.
- With `-remediate`, read `remediation` for `fixed`, `total` and `regression`
  with reasons. The counts cover defects with an `exploit` test.
  `remediation_rates` gives success and regression rates by arm.
  `TestExploitTestsFailThenPass` checks the tests against `_golden/<fixture>/fixed/`.

### Cross tests

Add `-cross-tests` to an implementation run with two or more arms. After the
sessions, abrun copies the tests of one arm and the code of another arm into a
clean module and runs them, in both directions. It first runs each suite on its
own code. Hidden tests and the target's own tests never enter the copy.
With `-race-tests`, these runs also use the race detector.

Read `cross_results` in the report. Each entry names the task, repetition,
`source` (tests) and `target` (code). `tests` counts the source's own tests that
passed on its own code.

| `status` | Meaning |
|---|---|
| `pass`, `fail` | The target meets, or does not meet, what the source's tests expect |
| `no_tests` | The source session wrote or changed no test |
| `self_check_failed` | The suite does not pass on its own code |
| `build_failed` | The copy does not compile, for example because a test names an unexported helper |
| `timeout` | The run passed its limit: three times the time on its own code plus 10 seconds |
| `incomplete` | The run ended without a passing event for every test |
| `rejected` | The tree has a link, a module file or more than 8 MiB |
| `unavailable` | A session left no tree |

A `fail` shows that two sessions read the contract differently. It does not show
which one is right, so it changes neither `golden` nor `first_pass` nor
`regression_proven`. Check each `fail` against the documented contract.

The comparison covers only tests that compile against both trees. If a suite
names an unexported field, function or constant in any file, the whole suite
gives `build_failed` on code without that name. This is a limit of the
comparison, not a defect of either session, and it leaves the main score as it
was. `linkcard` has no public seam for a successful fetch of a page, so its
portable tests cover refusals only. Report `build_failed` pairs beside the
compared ones, and do not count them as disagreements.

This mode runs model code on your machine. abrun removes your environment
variables, sets a temporary home directory, ends the process group and deletes
the copy. The code can still read files and use the network with your account.
Run it in a container or a virtual machine without secrets.

### Quality protocol

Run this comparison only on an explicit request. It starts 234 paid sessions of
Opus 5.6 at low effort: 26 tasks, three arms and three repetitions. The
`no-skill` arm has no plugin, `reference` is the plugin before the change and
`baseline` is this tree. From `evals/`, set `-reference-root` to the snapshot
from before the change:

```bash
go run ./cmd/abrun -runner claude -corpus implement -model claude-opus-5-6 \
  -effort low -shell go -reference-root ../../golang-skills-before \
  -arms no-skill,reference,baseline -n 3 -seed 1 \
  -prove-tests -race-tests -cross-tests -mutants 20 -keep -out "$results/quality.json"
```

`go run ./cmd/abrun protocol` prints the same arguments. Then judge the report
offline with `go run ./cmd/abrun protocol "$results/quality.json"`.

| Criterion | Target for `baseline` against `reference` |
|---|---|
| Mean session price | At least 20% lower |
| Confirmed blocks per session | At least 50% lower |
| Retained and executed tests | In every completed run |
| New lint findings | None |
| Hidden contract, security and concurrency tests | No task passes less often |
| Caught mutants | The rate is not lower |

A criterion is `unconfirmed` if a session has no reading, the reference value is
zero or the report does not follow the protocol. In that case, claim no
percentage. Report the price per success, output tokens, `retried` and the
numbers of partial and missing readings beside the criteria. Then list the tasks
where the arms differ. Three repetitions per task cannot prove a small effect.
This protocol is separate from the price matrix below.

### Claude implementation costs

From evals, run `go run ./cmd/abrun cost` offline to print seven argument
arrays. Each row selects the original twelve fixtures and three repetitions
in the same seeded order. Only on explicit request, pass each array as
arguments to abrun with its own external `-out` path and `-keep`. For reference
rows add `-reference-root` pointing at the trusted pre-change snapshot.
Keep the runner, CLI version, fixtures and environment fixed. The control
omits Skill. All rows omit Bash. The tests variant appends the same sentence
even to the lintfix override.

Use `go run ./cmd/abrun cost left.json right.json` for single-arm reports.
Compare medium profiles first, then low profiles, then medium versus low
within each plugin, then the explicit-tests control versus candidate.
Compare the two control gaps to assess the influence of requiring tests.
Only ordinary medium reference versus baseline can pass acceptance.
Reports include plugin and fixture hashes, CLI version and tools.
Difference is the right mean minus the left mean after putting reference first
for acceptance. RelativeChange divides this by the left mean when positive.
Inspect ByTask prices for spread, Blocks and Turns for routing overhead,
and Thinking per run against 4–6k and turns against 5–7 as diagnostics.

The top-level claude_usage map aggregates counters by arm. Each steps.claude entry preserves a session price and per-model counters.
Usage shows Sum, Observed and Expected for each token category. A missing
model breakdown counts as one unknown observation. Thinking is part of
Output. Cache reads and writes have no inferred dollar value. Priced counts
sessions with a price, including zero. Old run totals remain visible but
cannot establish session coverage. PerSuccess divides all spend including
failures by valid runs with retained, executed tests. Missing prices or zero
successes leave it undefined. Check group Reasons before drawing conclusions.
