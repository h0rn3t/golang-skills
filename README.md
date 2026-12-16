# Agent Skills For Go

**English** | [Українська](README.uk.md)

AI [Agent Skills](https://agentskills.io/) for writing idiomatic,
production-quality Go 1.27 code. The pack contains **26 modular skills**,
**102 reference files**, **13 bundled scripts**, and **7 asset templates**.
The Claude Code plugin also ships a `go-verify` agent, read-only security
agents for deep audits (mapper, auditor, validator, attack-path,
business-logic, supply-chain, and judge), two opt-in agents that test and
fix the findings you permit, and hooks for routing and post-edit
verification.

The guidance is derived from the [Google Go Style Guide](https://google.github.io/styleguide/go/),
[Effective Go](https://go.dev/doc/effective_go), the [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md),
and [Go Wiki CodeReviewComments](https://github.com/golang/go/wiki/CodeReviewComments).

## Skills Included

The pack covers routing, refactoring, review, HTTP, databases, security,
resilience, troubleshooting, style, naming, errors, testing, concurrency,
generics, logging, documentation, performance, and package organization.
The current skill names are the directories under `skills/go-*/`.

### Skill selection

Start with the user's immediate goal. Each router selects the topic skills
for the work in front of it. Load later steps only when you reach them.

| Request | Start with | Next step |
|---|---|---|
| Implement a feature or fix a known bug | `go-code` | Follow its [owner table](skills/go-code/SKILL.md#route-before-the-first-edit) |
| Simplify without changing behavior | `go-code-refactor` | Compare against the baseline |
| Explain a failure, leak or unexplained slowdown | `go-troubleshooting` | Confirm the cause before any requested fix |
| Optimize a known bottleneck | `go-code` with `go-performance` | Check correctness and measure the change |
| Review a diff | `go-code-review` | Report confirmed findings |
| Fix findings already supplied | `go-code` or `go-code-refactor` | Recheck each finding against the changed code |
| Update dependencies or edit only `go.mod`, `go.sum` or `go.work` | `go-code` with `go-packages` | Verify dependency resolution |
| Compare supplied controls and evidence, track changes or request JSON (read-only) | [`go-security-audit`](skills/go-security-audit/SKILL.md) | Explicit compliance review only, no agents or scans |
| Run a deep security audit | `go-security` | Follow the audit workflow below |
| Update project instructions | `go-project-instructions` | Check the commands against CI |

For “find and fix the leak”, confirm the cause first. If a worker ignores
cancellation, switch to `go-code` with `go-concurrency`, `go-context` and
`go-testing`. Reproduce the leak, fix it and rerun the reproduction.
For “review and fix”, finish the review, route confirmed findings by the
behavior they change, then recheck them. A read-only request ends at the report.

Use [`go-project-instructions`](skills/go-project-instructions/SKILL.md) to
audit or update `AGENTS.md` and `CLAUDE.md` against the Go module layout,
build recipes, and CI. For example, ask “Optimize both guides for this Go
repo. Verify commands against CI and consolidate shared rules in AGENTS.md.
Keep only the import and Claude-specific instructions in CLAUDE.md.”

For a deep security audit rather than a review, ask for it explicitly, for
example “Run a deep security audit of this Go module with the security
agents. Read-only.” The Claude Code session follows
[`AUDIT.md`](skills/go-security/references/AUDIT.md) in `go-security` as
coordinator, with the agents
[`ORCHESTRATION.md`](skills/go-security/references/ORCHESTRATION.md) names:
`go-security-mapper` builds the application map, a separate context reviews
that map for missed entry points, `go-security-auditor` workers search one
family each and return candidates without a status
(`go-business-logic-auditor` takes business invariants,
`go-supply-chain-auditor` the build's trust in dependencies, CI, and
images), and `go-security-validator` casts each vote from the position that
the claim is wrong. The coordinator decides every candidate by
[`VALIDATION.md`](skills/go-security/references/VALIDATION.md); after dedup,
`go-security-attack-path` looks for findings that combine across a boundary
none crosses alone. The run's records stay outside the audited tree with
`audit-store.sh`, a later audit can be compared with an earlier one by
finding fingerprint, and the report gives `result` and `completion` with
every check that did not run; `go-security-judge` then checks the report
against the run's records and asks for another look where a claim has no
evidence. Other hosts follow the same references in one context.

### Running a security audit

Install the plugin ([Installation](#installation)), open Claude Code in the
module, and name the scope and the mode in the request. The mode sets the
budget in [`AUDIT.md`](skills/go-security/references/AUDIT.md#modes-and-budgets);
without one the audit runs in `full`.

| Mode | Ask, for example | What runs |
|---|---|---|
| `quick` | “Run a quick security audit of the diff against main. Read-only.” | high-risk entries only, 1 vote per candidate |
| `full` | “Run a full security audit of ./internal/api with the security agents. Read-only.” | every applicable family, the coverage ledger, 1 vote per candidate |
| `deep` | “Run a security audit of this module in deep mode with the security agents; cast one vote per candidate on a different model. Read-only.” | `full` plus build variants and backward tracing, 3 votes per candidate |

`deep` starts the most agents (up to 72 validation tasks), most of them on
Opus; start with `quick` or `full` on a package before a whole module. The
report opens with `result`, `completion`, `mode`, `execution` (the models
that ran, and `multi-model` when one candidate's votes came from different
models), and `coverage`.

The run store lives under
`${XDG_STATE_HOME:-~/.local/state}/golang-skills/security-audit/`, never in
the audited tree, and the report names its path. Check a report against it,
pick up an interrupted run, or compare with a previous audit (the script is
under the plugin's `skills/go-security/scripts/`):

```bash
bash audit-store.sh status --store <store>              # coverage and completion
bash audit-store.sh resume --store <store> --target .   # what is still open
bash audit-store.sh diff --store <store> --baseline <old-store>/baseline.jsonl
```

An audit changes no file, and asking for one is not asking for fixes. To fix
findings, ask separately and name them, for example “Fix findings F1 and F3
from the audit.” [`REMEDIATION.md`](skills/go-security/references/REMEDIATION.md)
then runs its own workflow: `go-security-test-engineer` writes a test that
shows the effect in an isolated copy, `go-security-remediator` fixes the
root cause and its variants through `go-code` without touching contracts or
neighboring code, and a validator that never saw the remediator's reasoning
checks whether the effect is still reachable.

## Bundled Scripts

**13 scripts automate** common checks. They support `--help`, structured
`--json` output, and documented exit codes; analysis scripts also support
`--limit`, and file-writing scripts require `--force`.

The plugin includes `agents/go-verify.md`, the security agents beside it
under `agents/`, routing hooks under `hooks/`, and
the manifests under `.claude-plugin/`. In a Go project the hooks print the
restraint ladder at session start and into each subagent except `go-verify`,
the read-only security agents (the test engineer and the remediator write
Go, so they get the ladder and stay under the routing gate), and the host's Explore, claude-code-guide, and statusline-setup; `/go-code ultra
<task>` or `lite mode` changes its level for the session, and
`GOLANG_SKILLS_LADDER=lite|ultra` sets the level a session starts at, and `off`
turns it off. When Claude Fable 5.2 or Mythos 5.2 loads `go-code-refactor`, the
routing hook adds the ownership sentence from Anthropic's Fable 5.2 prompting
guide, so the model consolidates duplicated code instead of adding to it;
`GOLANG_SKILLS_OWNERSHIP=off` turns it off.

## Installation

### npx skills

Run `rtk go -C evals run ./cmd/skilldrift` from this checkout to compare with `~/.agents/skills` (or pass `-installed DIR`). It only reads files. Review differences and save local changes before reinstalling with the command below in the same scope. Recheck against the installed revision. The compiled tool exits 0 for a match, 1 for drift and 2 for an error.

```bash
npx skills add h0rn3t/golang-skills --all
```

### bun

`bunx` runs the same CLI without installing it, or install it once globally
(`bun add -g skills` puts it on `PATH` as `skills`):

```bash
# run without installing
bunx skills add h0rn3t/golang-skills --all

# or install the CLI once and reuse it
bun add -g skills
skills add h0rn3t/golang-skills --all
```

Updates work the same way: `bunx skills update` (add `-g` for the global
scope).

### Codex, Copilot, and Cursor

The same CLI installs into any agent it detects; name the targets with `-a`
when several are installed. All three read the project's `.agents/skills/`
directory, and `-g` installs for the user instead:

```bash
bunx skills add h0rn3t/golang-skills --all -a codex -a github-copilot -a cursor -g
```

| Agent | `--agent` | Global path |
| --- | --- | --- |
| Codex | `codex` | `~/.codex/skills/` |
| GitHub Copilot | `github-copilot` | `~/.copilot/skills/` |
| Cursor | `cursor` | `~/.cursor/skills/` |

Start a new session in the agent after installing.

### Native Codex and Cursor plugins

Codex can install the complete plugin, including routing notes and checks after
`apply_patch` edits:

```bash
codex plugin marketplace add h0rn3t/golang-skills
codex plugin add golang-skills@golang-skills
```

Review and trust its hooks with `/hooks` in a new Codex session. In Cursor,
import `h0rn3t/golang-skills` through **Customize → From GitHub Repository**,
then install the plugin. Cursor gets the skills and an always-applied Go
routing rule. See [host installation and verification](docs/HOST_PLUGINS.md)
for updates, local development, hook coverage, and host limitations.

### Claude Code plugin

```text
/plugin marketplace add h0rn3t/golang-skills
/plugin install golang-skills@golang-skills
```

### Manual installation

Copy the complete skill directories, including their `references/`, `scripts/`,
and `assets/` subdirectories:

```bash
cp -R skills/go-* ~/.claude/skills/
```

## Updating

### Claude Code

Refresh the marketplace snapshot, update the plugin, then restart Claude Code
to load the new version:

```bash
claude plugin marketplace update golang-skills
claude plugin update golang-skills@golang-skills
claude plugin list   # shows the installed version
```

### Codex, Copilot, and Cursor

Update the global install, then start a new session in the agent:

```bash
bunx skills update -g
```

Re-running `bunx skills add h0rn3t/golang-skills --all -g` also works and picks
up skills added since the last install.

### Manual installation

Pull the checkout and replace the skill directories rather than copying over
them, so files removed upstream do not linger:

```bash
git pull
rm -rf ~/.claude/skills/go-* && cp -R skills/go-* ~/.claude/skills/
```

For Codex, use `~/.codex/skills/` (the global path in the table above) or the project's `.agents/skills/` as the target directory.

## Project Instructions

A skill loads when the host's matcher or the model picks it. For a work
project where every Go edit must start from the router, paste the short block
from [`docs/PROJECT_INSTRUCTIONS.md`](docs/PROJECT_INSTRUCTIONS.md) into its
`CLAUDE.md` or `AGENTS.md`: router first, then `go-style-core` with its
idiom card, then only the owner skills the task needs. Under the Claude
Code plugin the routing gate also holds each `.go` edit made through Edit,
Write, or MultiEdit until those loads are recorded, and after an
auto-compaction until they are made again; a shell edit (`sed -i`,
`gofmt -w`) is not held, and without `go` on PATH the gate is off and says
so once per session (`GOLANG_SKILLS_ROUTING_GATE=off` turns it off). The
hooks need nothing beyond bash and Go: their parser is a small
standard-library program in `hooks/helper`, built on first use into the user
cache directory. Skills installed with
`npx skills` or copied get no hooks, so the instruction is all there is.
The native Codex plugin uses `hooks/codex.json` and adapts `apply_patch` to
the post-edit checker; its skill-load gate stays off. The native Cursor plugin
installs its routing rule automatically and runs no hooks.

After each `.go` edit the post-edit hook runs gofmt, go-security's
`check-bounds.sh` (work a request sizes with no bound: a response body read
whole, an errgroup without a limit, a goroutine per request), `go vet`,
`go fix -diff`, the package's tests (`go test -short`), and golangci-lint with
the repository's own config, without asking: repository code runs
(`TestMain`, `init`). Review an untrusted change with
`GOLANG_SKILLS_EDIT_TESTS=off` and `GOLANG_SKILLS_EDIT_LINT=off`;
`GOLANG_SKILLS_EDIT_BOUNDS=off` turns the bounds check off. A lint config that loads `custom:` plugins is
replaced by the bundled baseline. In a git checkout the hook also notes each
function in the edited file that the work since HEAD pushed past cyclomatic
complexity 10, or grew while past it: advice, never a failed check.
`GOLANG_SKILLS_EDIT_COMPLEXITY` sets the limit, or `off`.

The hooks keep a local usage log, `usage.jsonl` in the plugin data directory
(`~/.claude/plugins/data/golang-skills-*/`): one line per skill load with its
route (the Skill tool, a read of `SKILL.md`, or a slash command), per
routing-gate block with the skills it named, and per post-edit run with each
check's status and, for a failed lint, the linters and rules that fired. Each
line also carries its time, the plugin version, and the session id, which ties
it to that session's transcript on the same machine. Beyond those it holds
skill names, statuses, and linter and rule names only (no paths, prompts, or
code), and it is never sent anywhere.
`bash <plugin-root>/hooks/go-hook-helper.sh stats` sums it up: which skills
sessions load and which they never do, how often the gate blocks and for which
skills, and in how many sessions each linter fired. `--days N` limits the
window and `--json` prints one object per log. Run from a terminal, it finds
the logs under Claude Code's configuration directory (`CLAUDE_CONFIG_DIR`,
else `~/.claude`); another host keeps plugin data elsewhere, so name the file:
`stats <data-dir>/usage.jsonl`. Hooks wired without a plugin data directory
log under `$TMPDIR/golang-skills-hooks/`, which lasts only as long as the
temporary directory does. The log rotates at 4 MB;
`GOLANG_SKILLS_USAGE_LOG=off` stops it.

## Validation

`evals/` contains the structural Go test suite, fixtures, golden tests, and
the optional `evalrun`/`abrun` harnesses. The [evaluation corpus](docs/EVALUATION.md) has **160 trigger evals** and
**132 quality evals**; `evalrun -kind quality -ids 65,66 -n 3 -no-skill` runs
chosen cases repeatedly without the plugin, the control a new case is checked
against, and `-go-doc` lets the sessions check an API with `go doc`. Model-driven eval output is local scratch data and is not
stored in this repository. The suite also checks every `SKILL.md` against
the Agent Skills specification (`TestStructure`), so the checks
need Go and no Node.js.

Run the repository checks with:

```bash
(cd evals && go test -count=1 -race -shuffle=on ./...)
bash -n hooks/*.sh
golangci-lint config verify --config skills/go-linting/assets/golangci.yml
```

The release validation set is documented in
[`docs/RELEASE_CHECKLIST.md`](docs/RELEASE_CHECKLIST.md).

`plugin-evals/` holds cases for `claude plugin eval`, which loads the plugin
in a sandboxed `claude -p` session and compares runs with and without it.
They cost tokens and are opt-in; see
[`plugin-evals/README.md`](plugin-evals/README.md).

## Benchmarks

`abrun` measures what a skill does to the code a model writes, not what it says
about it. Each fixture ships documented but unimplemented declarations plus a
hidden golden test; the session edits real files in a scratch module and the
harness scores the result. Two arms answer one question: `baseline` loads this
skill tree from an isolated `HOME`, and `no-skill` loads an empty one, so the
delta is the skills and nothing else.

### Claude Code: Haiku, Sonnet, and Opus 5.5

The 2026-10-27 runs drove every corpus and both eval sets through Claude Code
2.1.311 at `--effort medium` on plugin 1.45.0. `abrun` ran two repetitions of
each fixture in both arms: 15 implement, 5 refactor, 11 review, and 9 perf
fixtures, perf with `-shell go`. `evalrun` ran the 110 trigger and 75 quality
cases once, and the quality cases again with `-no-skill`. Each chart pairs one
model without and with the skills.

Golden tests pass 97–100% in both arms, so on these fixtures the skills do
not change whether the code works; they change its shape. With the skills
every model writes lint-clean implementations in 93% of runs (53–67%
without), about 30% fewer production lines, and refactors that remove 17–20
lines where an unaided session removes 2–10. Review recall rises 2–7 points
from a 90–93% base, and quality evals 10–13 points. Trigger evals pass at
62% (Haiku), 76% (Sonnet), and 75% (Opus). A session with the skills costs
2–7× one without, mostly the loaded skill text written to the prompt cache.
Perf tasks pass at 67% → 82% (Haiku), 89% → 100% (Sonnet), and 83% → 89%
(Opus), and the skills raise how often a session measures before it edits
(39–67% → 83–89%). Opus perf ran at `--effort low`; every other Opus run is
medium.

#### How the runs were made

Every session is a headless `claude -p` run with `--restricted`, so the
operator's settings, hooks, and installed plugins stay out. The `baseline`
arm gets a fresh copy of this plugin through `--plugin-dir` (skills and hooks,
so the routing gate and the post-edit checks run as they do for a user); the
`no-skill` arm gets no plugin and no `Skill` tool. Both arms see the same
fixture, prompt, model, and effort, and run in a scratch module that holds
only the fixture package. Sessions have `Read`, `Glob`, `Grep`, `Edit`, and
`Write` (review sessions are read-only) and no shell, except perf, where
`-shell go` allows the Go toolchain, `golangci-lint`, and the bundled scripts.

- **implement** (15 fixtures): each package ships documented declarations
  with `panic("not implemented")` bodies; the prompt asks for the bodies
  without changing the signatures. After the session the harness renames the
  model's own tests to `*_test.go.model`, copies in a hidden golden test the
  model never saw, and runs it. *Lint clean* is a run with zero findings from
  the bundled `golangci.yml`; *lines written* is production lines added to
  the stub package.
- **refactor** (5 fixtures): working but bloated packages; the prompt asks
  for a behavior-preserving refactor. A hidden characterization test pins the
  exported API, error texts, and output; *lines removed* counts production
  lines the session deleted with that test still green.
- **review** (11 fixtures): packages with seeded defects listed in a hidden
  key, plus baits (correct code that looks wrong). The session writes a
  review with `file.go:NN` citations and edits nothing; a defect counts as
  found when a finding cites its line, so *found* is recall over the key.
- **perf** (9 fixtures): speedup tasks and decline tasks (the code is already
  fine or the request would break the contract). The harness benchmarks the
  package before and after; a speedup task passes when the golden test holds,
  the benchmark verdict is *keep* with at least the fixture's minimum gain,
  and no bait changed; a decline task passes when behavior holds and the
  target is untouched.
- **trigger evals** (110 prompts, 1.45.0 on 2026-10-27): only the `Skill` tool, three turns; a case
  passes when every expected skill fires, and a negative case only when no
  Go skill does.
- **quality evals** (75 prompts, 1.45.0 on 2026-10-27): read-only tools and fixture files; a second,
  plugin-free Claude session grades the answer against the case's assertions,
  and a case passes only when every assertion does. The `no-skill` bars rerun
  the same cases without the plugin.

Limits: two repetitions per fixture is enough to see the large gaps above and
too few for the small ones (review recall, a single golden failure); the
fixtures are written by this project, so a skill can be tuned to them; costs
are the CLI's own `total_cost_usd`. A session that the CLI ended with its own
error (a usage limit) is a run error and is left out, not scored.

```mermaid
xychart-beta
  title "implement: runs with zero lint findings, %"
  x-axis ["Haiku, no skills", "Haiku, skills", "Sonnet, no skills", "Sonnet, skills", "Opus, no skills", "Opus, skills"]
  y-axis 0 --> 100
  bar [66.7, 93.3, 53.3, 93.3, 60.0, 93.3]
```

```mermaid
xychart-beta
  title "implement: production lines written (fewer is tighter)"
  x-axis ["Haiku, no skills", "Haiku, skills", "Sonnet, no skills", "Sonnet, skills", "Opus, no skills", "Opus, skills"]
  y-axis 0 --> 80
  bar [66.3, 42.7, 60.6, 41.5, 67.2, 46.1]
```

```mermaid
xychart-beta
  title "refactor: lines removed with behavior held"
  x-axis ["Haiku, no skills", "Haiku, skills", "Sonnet, no skills", "Sonnet, skills", "Opus, no skills", "Opus, skills"]
  y-axis 0 --> 25
  bar [2.4, 16.9, 10.4, 18.5, 9.4, 19.7]
```

```mermaid
xychart-beta
  title "review: seeded defects found, %"
  x-axis ["Haiku, no skills", "Haiku, skills", "Sonnet, no skills", "Sonnet, skills", "Opus, no skills", "Opus, skills"]
  y-axis 0 --> 100
  bar [92.3, 94.1, 90.0, 96.8, 93.2, 95.5]
```

```mermaid
xychart-beta
  title "quality evals passed, %"
  x-axis ["Haiku, no skills", "Haiku, skills", "Sonnet, no skills", "Sonnet, skills", "Opus, no skills", "Opus, skills"]
  y-axis 0 --> 100
  bar [57.3, 70.7, 62.7, 74.7, 68.0, 78.7]
```

```mermaid
xychart-beta
  title "perf: tasks passed (speedup or justified decline), %"
  x-axis ["Haiku, no skills", "Haiku, skills", "Sonnet, no skills", "Sonnet, skills", "Opus, no skills", "Opus, skills"]
  y-axis 0 --> 100
  bar [66.7, 82.4, 88.9, 100.0, 83.3, 88.9]
```

| Model | Corpus | Golden / pass | Lint clean | $/run |
|---|---|---|---|---|
| Haiku 5.5 | implement | 100.0% → 96.7% | 66.7% → 93.3% | 0.0045 → 0.0301 |
| Haiku 5.5 | refactor | 100.0% → 100.0% | 60.0% → 80.0% | 0.0039 → 0.0171 |
| Haiku 5.5 | review | 92.3% → 94.1% | — | 0.0058 → 0.0141 |
| Haiku 5.5 | perf | 66.7% → 82.4% | — | 0.01 → 0.0438 |
| Haiku 5.5 | quality evals | 57.3% → 70.7% | — | 0.002 → 0.0085 |
| Haiku 5.5 | trigger evals | — → 61.8% | — | — |
| Sonnet 5.5 | implement | 100.0% → 100.0% | 53.3% → 93.3% | 0.0478 → 0.2355 |
| Sonnet 5.5 | refactor | 100.0% → 100.0% | 40.0% → 80.0% | 0.0456 → 0.1977 |
| Sonnet 5.5 | review | 90.0% → 96.8% | — | 0.0705 → 0.1836 |
| Sonnet 5.5 | perf | 88.9% → 100.0% | — | 0.0785 → 0.4048 |
| Sonnet 5.5 | quality evals | 62.7% → 74.7% | — | 0.0226 → 0.1294 |
| Sonnet 5.5 | trigger evals | — → 76.4% | — | — |
| Opus 5.5 | implement | 96.7% → 100.0% | 60.0% → 93.3% | 0.1084 → 0.6364 |
| Opus 5.5 | refactor | 100.0% → 100.0% | 80.0% → 80.0% | 0.0976 → 0.4331 |
| Opus 5.5 | review | 93.2% → 95.5% | — | 0.1546 → 0.3525 |
| Opus 5.5 | perf | 83.3% → 88.9% | — | 0.1619 → 0.7344 |
| Opus 5.5 | quality evals | 68.0% → 78.7% | — | 0.0652 → 0.2599 |
| Opus 5.5 | trigger evals | — → 74.5% | — | — |

Golden and pass columns are golden tests passed for implement and refactor,
seeded defects found for review, and tasks passed for perf; $/run is the
session cost reported by the CLI. Regenerate with the same flags:

```bash
cd evals
go run ./cmd/abrun -corpus implement -arms no-skill,baseline -n 2 -j 3 \
  -effort medium -model claude-sonnet-5-5 -out implement.json
go run ./cmd/evalrun -set all -kind all -model claude-sonnet-5-5 -out evals.json
go run ./cmd/evalrun -set all -kind quality -no-skill -model claude-sonnet-5-5 -out control.json
```

### Grok Build: Grok 4.7

The 2026-10-27 run drove the refactor corpus through Grok Build
(`-runner grok -model grok-4.7`) at `--reasoning-effort medium` on this
1.45.0 tree. `abrun` ran two repetitions of each of the 5 fixtures in both
arms. Golden tests passed in every session, so the bars are lines removed
with behavior held. The Grok runner does not install this plugin's hooks; a
skill counts when the session reads its `SKILL.md` in full, which the
baseline arm did on every run.

```mermaid
xychart-beta
  title "refactor: lines removed with behavior held"
  x-axis ["Grok 4.7, no skills", "Grok 4.7, skills"]
  y-axis 0 --> 25
  bar [1.4, 14.1]
```

| Model | Corpus | Golden / pass | Lint clean | $/run |
|---|---|---|---|---|
| Grok 4.7 | refactor | 100.0% → 100.0% | 60.0% → 70.0% | 0.1548 → 0.9430 |

Regenerate with the same flags:

```bash
cd evals
go run ./cmd/abrun -corpus refactor -runner grok -model grok-4.7 \
  -effort medium -arms no-skill,baseline -n 2 -j 3 -out refactor.json
```

The 2026-10-24 runs below drove the corpus through the opencode CLI, which
serves both models from one provider. Every run built and passed its golden
test in both arms, so the difference is shape rather than correctness:

| Corpus | Model | Δlines baseline → no-skill | Lint clean | Golden | $/run baseline → no-skill |
|---|---|---|---|---|---|
| implement (12) | DeepSeek V4.1 Flash | 58.2 → 77.5 (−25%) | 32/36 → 23/36 | 36/36 → 36/36 | 0.0136 → 0.0068 |
| implement (12) | Muse Spark 1.3 | 52.7 → 76.0 (−31%) | 29/36 → 21/36 | 36/36 → 36/36 | 0.0075 → 0.0034 |

Δlines is the production line count the session left minus the stub package it
started from, so a smaller number is a tighter implementation of the same
contract. Lint clean counts runs with zero findings under the bundled
`golangci.yml`. Both runs used `-corpus implement -arms baseline,no-skill -n 3
-j 4`: 12 fixtures × 2 arms × 3 repetitions = 72 sessions each, on Go 1.27 and
opencode 2.1.1 with `--standalone`.

Read the `skill` column in a local report with care on this runner: opencode
does not emit the `skill` tool call that `abrun` counts, so trigger rate and
routing read as unmeasured there. These numbers compare a home that has the
skills with one that does not — they do not prove the model invoked a specific
skill. The Claude Code runner is the one that reports firings.

Reports are local scratch data; regenerate them with the same flags rather than
trusting a stored copy:

```bash
cd evals
go run ./cmd/abrun -corpus implement -runner opencode \
  -model opencode-go/muse-spark-1.3-contributor \
  -arms baseline,no-skill -n 3 -j 4 -out ab.json
```

## Project Structure

```text
skills/       Runtime skill directories.
hooks/        Claude Code and Codex routing and post-edit hooks.
rules/        Cursor's always-applied Go routing rule.
agents/       Optional plugin agents.
evals/        Structural tests, fixtures, golden tests, and runners.
plugin-evals/ Cases for `claude plugin eval`.
source/       Upstream style-guide snapshots with provenance and licenses.
docs/         Authoring, ownership, script-contract, and release policy.
```

[`COMPATIBILITY.md`](skills/go-style-core/references/COMPATIBILITY.md) is the source of truth for version-sensitive Go guidance.
`docs/RULE_OWNERSHIP.md` records which skill owns each rule, and
`docs/SCRIPT_JSON_CONTRACTS.md` defines the bundled script output contracts.

## Go 1.27

The skills target Go 1.27 and require at least Go 1.27; Go 1.26 is not supported. Verify version-sensitive
claims against the installed toolchain and update
[`COMPATIBILITY.md`](skills/go-style-core/references/COMPATIBILITY.md) when the baseline changes.

## License

Project-authored files are Apache-2.0. Upstream snapshots and derived guidance
are listed in [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).
