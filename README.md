<h1 align="center">Agent Skills for Go</h1>

<p align="center">
  <strong>26 <a href="https://agentskills.io/">skills</a> to help your coding agent write, debug and review Go.</strong><br>
  Claude Code · Codex · Cursor · GitHub Copilot · OpenCode
</p>

<p align="center">
  <strong>English</strong> · <a href="README.uk.md">Українська</a>
  &nbsp; | &nbsp;
  <a href="#installation">Install</a> ·
  <a href="#skill-selection">Skills</a> ·
  <a href="#project-instructions">Hooks</a> ·
  <a href="#running-a-security-audit">Security audits</a> ·
  <a href="#updating">Updates</a> ·
  <a href="#benchmarks">Benchmarks</a>
</p>

## Quick start

**1. Install the skills** from your project root. Choose the agent you use.
Your toolchain and the `go` directive in `go.mod` both need [Go 1.27 or later](skills/go-style-core/references/COMPATIBILITY.md).

```bash
npx skills add h0rn3t/golang-skills --skill '*'
```

**2. Start a new session** in your Go project. Try a read-only review of your local changes.

> Use `go-code-review` to review my diff against `main`. For each bug, show the
> file, line and input that triggers it. Leave the files unchanged.

**3. Choose what to fix.** If the review found a handler that fails on an empty request, try this follow-up.

> Fix only the empty request bug. Add a regression test and run the package tests.

## Installation

The quick start installs **skills only**. Choose a plugin below if you want
automatic checks or editor rules. Each native plugin includes the skills.

| Setup | How the agent selects skills | Automatic checks after Go edits |
|---|---|---|
| Skills only | Prompt or project instructions | None |
| Claude Code plugin | Requires relevant skills before editing | `Edit`, `Write`, `MultiEdit` |
| Codex plugin | Suggests skills at session start and on prompts | `apply_patch` after hook approval |
| Cursor plugin | Always applies a Go routing rule | None |
| OpenCode 2 with adapter | Requires relevant skills before editing | `edit`, `write` |

> [!IMPORTANT]
> Hooks need Bash and Go. Package tests run repository code automatically,
> including `init` and `TestMain`. For an untrusted checkout, use skills only
> or set `GOLANG_SKILLS_EDIT_TESTS=off` and `GOLANG_SKILLS_EDIT_LINT=off` before starting the session.

<details>
<summary><strong>npx skills or Bun</strong> · Choose an agent and installation directory</summary>

Use `-a` to select an agent and `-g` to install for your user across projects.
For example, to install all Go skills for GitHub Copilot, run

```bash
npx skills add h0rn3t/golang-skills --skill '*' -a github-copilot -g
```

| Agent | `-a` | Project | User (`-g`) |
|---|---|---|---|
| Claude Code | `claude-code` | `.claude/skills/` | `~/.claude/skills/` |
| Codex | `codex` | `.agents/skills/` | `~/.codex/skills/` |
| Cursor | `cursor` | `.agents/skills/` | `~/.cursor/skills/` |
| GitHub Copilot | `github-copilot` | `.agents/skills/` | `~/.copilot/skills/` |
| OpenCode | `opencode` | `.agents/skills/` | `~/.config/opencode/skills/` |

With Bun, replace `npx` with `bunx`. To install the CLI once, use `bun add -g skills`.
Use `--all` only to install every skill for **all agents** without prompts.
[Check for local changes](#updating) before reinstalling.

</details>

<details>
<summary><strong>Claude Code</strong> · Hooks, go-verify and security agents</summary>

Run both commands inside Claude Code, then restart it.

```text
/plugin marketplace add h0rn3t/golang-skills
/plugin install golang-skills@golang-skills
```

The plugin registers skills as `golang-skills:<name>`, for example
`golang-skills:go-code-review`. It also includes [`go-verify`](agents/go-verify.md)
and [security agents](agents/).

</details>

<details>
<summary><strong>Codex</strong> · Routing hints and checks for apply_patch</summary>

```bash
codex plugin marketplace add h0rn3t/golang-skills
codex plugin add golang-skills@golang-skills
```

Start a new Codex session and review the hooks with `/hooks`. Approve the ones
you trust. The [Codex hooks](hooks/codex.json) check Go files changed by
`apply_patch`. They leave skill selection to the agent.

</details>

<details>
<summary><strong>Cursor</strong> · Go routing rule</summary>

Open **Customize → From GitHub Repository**, enter `h0rn3t/golang-skills` and
install `golang-skills`. Check the [Go rule](rules/go-skills.mdc) in a new chat.

</details>

<details>
<summary><strong>OpenCode 2</strong> · Connect the hook adapter</summary>

Run these commands from the root of a local clone of this repository. Keep the
clone in place so the link continues to resolve.

```bash
mkdir -p ~/.config/opencode/skills ~/.config/opencode/plugins
cp -R skills/go-* ~/.config/opencode/skills/
ln -s "$PWD/hooks/opencode/golang-skills.ts" ~/.config/opencode/plugins/
```

The [adapter](hooks/opencode/golang-skills.ts) calls `go-hook-helper.sh opencode`
([Go helper](hooks/helper/opencode.go)). It adds routing guidance to the system
prompt and check results to tool output. OpenCode has no `Stop` event for the
final message check. To measure sessions with hooks, use `abrun -runner opencode -opencode-hooks`.

</details>

<details>
<summary><strong>Manual installation</strong> · Copy skills from a local clone</summary>

Copy each skill directory in full, including `references/`, `scripts/` and `assets/`.
For Claude Code, run these commands from the root of this repository.

```bash
mkdir -p ~/.claude/skills
cp -R skills/go-* ~/.claude/skills/
```

</details>

## Skill selection

Describe your task in plain language or name a skill directly. Start with
the immediate task. For a read-only request, stop at the report.

| What you need | Start with | What to check |
|---|---|---|
| Add a feature or fix a known bug | [`go-code`](skills/go-code/SKILL.md) | New behavior and regression tests |
| Simplify code | [`go-code-refactor`](skills/go-code-refactor/SKILL.md) | Behavior matches the original |
| Diagnose a failure, leak or slowdown | [`go-troubleshooting`](skills/go-troubleshooting/SKILL.md) | Reproduction and root cause |
| Review a diff | [`go-code-review`](skills/go-code-review/SKILL.md) | Evidence for each finding |
| Fix findings from a review | `go-code` or `go-code-refactor` | Recheck each finding after the fix |
| Optimize a known bottleneck | `go-code` + [`go-performance`](skills/go-performance/SKILL.md) | Correctness and before/after measurements |
| Update dependencies, `go.mod`, `go.sum` or `go.work` | `go-code` + [`go-packages`](skills/go-packages/SKILL.md) | Resolved dependency versions |
| Update `AGENTS.md` or `CLAUDE.md` | [`go-project-instructions`](skills/go-project-instructions/SKILL.md) | Commands match the module layout and CI |
| Audit code for security issues | [`go-security`](skills/go-security/SKILL.md) | [Scope and coverage](#running-a-security-audit) |
| Compare supplied evidence against a policy | [`go-security-audit`](skills/go-security-audit/SKILL.md) | Read-only compliance report, changes or JSON. No scans or agents. |

**“Find and fix the goroutine leak.”** Reproduce it with `go-troubleshooting`.
If a worker ignores cancellation, use `go-code` with `go-concurrency`,
`go-context` and `go-testing`. Run the same reproduction after the fix.

**“Review and fix.”** Finish the review first. Use `go-code` for behavior
changes and `go-code-refactor` for cleanups that preserve behavior.

<details>
<summary><strong>Browse all 26 skills by topic</strong></summary>

| Topic | Skills |
|---|---|
| Everyday tasks | [`go-code`](skills/go-code/SKILL.md) · [`go-code-refactor`](skills/go-code-refactor/SKILL.md) · [`go-code-review`](skills/go-code-review/SKILL.md) · [`go-troubleshooting`](skills/go-troubleshooting/SKILL.md) |
| Go idioms | [`go-style-core`](skills/go-style-core/SKILL.md) · [`go-naming`](skills/go-naming/SKILL.md) · [`go-error-handling`](skills/go-error-handling/SKILL.md) · [`go-defensive`](skills/go-defensive/SKILL.md) |
| API design | [`go-functions`](skills/go-functions/SKILL.md) · [`go-interfaces`](skills/go-interfaces/SKILL.md) · [`go-generics`](skills/go-generics/SKILL.md) · [`go-data-structures`](skills/go-data-structures/SKILL.md) |
| Services | [`go-http`](skills/go-http/SKILL.md) · [`go-database`](skills/go-database/SKILL.md) · [`go-logging`](skills/go-logging/SKILL.md) · [`go-resilience`](skills/go-resilience/SKILL.md) |
| Concurrency and speed | [`go-concurrency`](skills/go-concurrency/SKILL.md) · [`go-context`](skills/go-context/SKILL.md) · [`go-performance`](skills/go-performance/SKILL.md) |
| Testing and security | [`go-testing`](skills/go-testing/SKILL.md) · [`go-linting`](skills/go-linting/SKILL.md) · [`go-security`](skills/go-security/SKILL.md) · [`go-security-audit`](skills/go-security-audit/SKILL.md) |
| Project maintenance | [`go-packages`](skills/go-packages/SKILL.md) · [`go-documentation`](skills/go-documentation/SKILL.md) · [`go-project-instructions`](skills/go-project-instructions/SKILL.md) |

</details>

## Project instructions

Want the same workflow for every Go edit? Copy the [block for your agent](docs/PROJECT_INSTRUCTIONS.md)
into `AGENTS.md` or `CLAUDE.md`. The agent starts with `go-code` or
`go-code-refactor`, loads `go-style-core`, then picks the
[topic skills](skills/go-code/SKILL.md#route-before-the-first-edit) needed for the change.

<details>
<summary><strong>Hooks</strong> · What runs before and after an edit</summary>

- **Before editing.** Claude Code and the OpenCode adapter can pause a `.go` edit
  until the agent loads the required skills. Claude Code checks again after
  automatic context compaction. Shell edits bypass this check. The helper builds
  in the user cache on first use. Without `go` on `PATH`, the gate is inactive.
- **After editing.** The hook checks formatting with `gofmt`, looks for unbounded
  resource use with `check-bounds.sh` and runs `go vet`, `go fix -diff`,
  `go test -short` and `golangci-lint` when available. It reports suggested fixes
  without applying them. If the project loads `custom:` lint plugins, the hook
  uses the [bundled configuration](skills/go-linting/assets/golangci.yml).
- **In Git.** The hook flags functions whose cyclomatic complexity crossed 10
  or increased above that limit since `HEAD`. This is advisory.

See [Codex and Cursor setup](docs/HOST_PLUGINS.md) for hook coverage and verification.

</details>

<details>
<summary><strong>Settings</strong> · Control checks and the scope of changes</summary>

Use `/go-code ultra <task>` to keep optional additions out of the change.
Switch back with `full mode` or relax the guidance with `lite mode`.
[Intensity levels](skills/go-code/references/INTENSITY.md) apply for the session.

| Environment variable | Effect |
|---|---|
| `GOLANG_SKILLS_LADDER` | Set initial guidance to `lite`, `full` (default), `ultra` or `off` |
| `GOLANG_SKILLS_ROUTING_GATE=off` | Allow edits before skills load |
| `GOLANG_SKILLS_EDIT_TESTS=off` | Skip package tests |
| `GOLANG_SKILLS_EDIT_LINT=off` | Skip `golangci-lint` |
| `GOLANG_SKILLS_EDIT_BOUNDS=off` | Skip `check-bounds.sh` |
| `GOLANG_SKILLS_EDIT_COMPLEXITY` | Set the complexity threshold or `off` |
| `GOLANG_SKILLS_OWNERSHIP=off` | Skip the extra refactoring prompt for Fable 5.2 and Mythos 5.2 |
| `GOLANG_SKILLS_USAGE_LOG=off` | Disable local usage logging |

</details>

<details>
<summary><strong>Local usage log</strong> · See which skills and checks ran</summary>

Hooks record skill loads, blocked edits, check results and lint rule names in
`usage.jsonl`. Entries include the time, plugin version and session ID. The log
stays local, excludes paths, prompts and code, and rotates at 4 MB.

From the plugin root, summarize the last week of Claude Code sessions.

```bash
bash hooks/go-hook-helper.sh stats --days 7
```

`stats` searches `~/.claude/plugins/data/golang-skills-*/` or the equivalent under
`CLAUDE_CONFIG_DIR`. For other hosts, pass the path to `usage.jsonl` after `stats`.
Without a plugin data directory, hooks use `$TMPDIR/golang-skills-hooks/`.
Add `--json` for one object per log.

</details>

## Running a security audit

Ask explicitly for a **read-only audit** and name a diff, package or module.

> Run a quick security audit of the diff against `main`. Report what you checked
> and what you skipped. Leave the code unchanged.

| Mode | Coverage | Validation per candidate |
|---|---|---|
| `quick` | Highest-risk entry points in a diff or package | 1 vote |
| `full` (default) | All relevant issue categories and a coverage log | 1 vote |
| `deep` | Full audit plus build variants and backward call tracing | 3 votes |

Start with one package. [Deep mode](skills/go-security/references/AUDIT.md#modes-and-budgets) can
run up to 72 validation tasks. Check `completion` and `coverage` alongside
`result` to see what the report covers. **Fixes require a separate request**,
such as “Fix only F1 and F3 from the audit.”

<details>
<summary><strong>Audit workflow</strong> · Validation, saved runs and fixes</summary>

The Claude Code plugin uses [specialist agents](skills/go-security/references/ORCHESTRATION.md)
to map entry points, review business logic and dependencies, test claims against
[evidence](skills/go-security/references/VALIDATION.md) and check the final report.
Other clients follow the [same workflow in one context](skills/go-security/references/ORCHESTRATION.md#one-context).

The report names the run directory outside the audited tree, normally under
`${XDG_STATE_HOME:-~/.local/state}/golang-skills/security-audit/`. From this repository,
set `STORE` to that directory, `TARGET` to the audited project and `PREVIOUS` to
an earlier run directory. Inspect coverage, list unfinished work or compare runs.

```bash
audit=skills/go-security/scripts/audit-store.sh
bash "$audit" status --store "$STORE"
bash "$audit" resume --store "$STORE" --target "$TARGET"
bash "$audit" diff --store "$STORE" --baseline "$PREVIOUS/baseline.jsonl"
```

For [requested fixes](skills/go-security/references/REMEDIATION.md), the agent first
reproduces the issue with a test in an isolated copy, fixes the cause and
checks whether the issue can still occur.

</details>

## Updating

Use the same installation method and scope, then start a new session.

| Installation | Update |
|---|---|
| npx or Bun | `npx skills update -p` for the project or `npx skills update -g` for your user. Bun users can substitute `bunx`. |
| Claude Code | `claude plugin marketplace update golang-skills` then `claude plugin update golang-skills@golang-skills`. Check `claude plugin list`. |
| Codex | `codex plugin marketplace upgrade golang-skills` then `codex plugin add golang-skills@golang-skills`. Review changed hooks with `/hooks`. |
| Cursor | Update the marketplace plugin in **Customize**. |
| Manual or OpenCode adapter | Update the clone. Back up local changes and replace only the skill directories from this pack. |

<details>
<summary><strong>Check for local changes before reinstalling</strong></summary>

From this repository, compare the checkout with `~/.agents/skills` or supply
another directory with `-installed DIR`. The comparison is read-only.

```bash
go -C evals run ./cmd/skilldrift
```

The compiled tool exits with `0` for a match, `1` for differences and `2` for
an error. Save local edits before repeating the install command to pick up new skills.

</details>

## Benchmarks

On 15 implementation tasks, all three Claude models produced lint-clean code
in **93% of runs with the plugin**, up from 53–67%. Hidden tests passed in
97–100% of runs in both groups. Sessions with the plugin cost about 2–7× as much.

**Without → with** · Claude Code 2.1.311 · Plugin 1.45.0 · 2026-10-27

| Metric | Haiku 5.5 | Sonnet 5.5 | Opus 5.5 |
|---|---:|---:|---:|
| Runs with no lint findings | 66.7% → 93.3% | 53.3% → 93.3% | 60.0% → 93.3% |
| Lines added per implementation | 66.3 → 42.7 | 60.6 → 41.5 | 67.2 → 46.1 |
| Lines removed per refactor | 2.4 → 16.9 | 10.4 → 18.5 | 9.4 → 19.7 |
| Seeded bugs found in review | 92.3% → 94.1% | 90.0% → 96.8% | 93.2% → 95.5% |

These are historical results on this project’s own examples. Each example ran
twice per group. Small differences may be noise.

<details>
<summary><strong>Claude Code</strong> · Full results, costs and scoring</summary>

`abrun` ran the same prompts in isolated Go modules. The `baseline` group loaded
the plugin with hooks. The `no-skill` group had neither the plugin nor the
`Skill` tool. Runs used `claude -p --restricted` at medium effort, except Opus
performance tasks at low effort. Only performance tasks had shell access
(`-shell go`). Costs come from `total_cost_usd`. CLI errors were excluded.

| Model | Task | Score | Lint clean | USD/run |
|---|---|---:|---:|---:|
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

- **implement (15)** and **refactor (5)** score hidden tests for new code and
  preserved behavior. Line counts exclude tests.
- **review (11)** counts seeded defects the agent identified by file and line.
- **perf (9)** requires a measured speedup with behavior preserved or a justified
  decision to leave code unchanged.
- **trigger (110)** checks skill selection. **quality (75)** requires every
  assertion to pass in a separate Claude grading session. Each case ran once per group.

</details>

<details>
<summary><strong>Grok Build and OpenCode</strong> · Refactoring and implementation</summary>

**Grok Build** · 2026-10-27 · Five refactoring tasks, two runs per group,
version 1.45.0 without hooks. Grok removed an average of **1.4 → 14.1 lines**
while preserving behavior. It read `SKILL.md` in full in every run with skills.

| Model | Task | Tests passed | Lint clean | USD/run |
|---|---|---:|---:|---:|
| Grok 4.7 | refactor | 100.0% → 100.0% | 60.0% → 70.0% | 0.1548 → 0.9430 |

**OpenCode 2.1.1** · 2026-10-24 · Twelve implementation tasks, three runs per
group on Go 1.27 with `--standalone`. Both models passed all 36 hidden test
runs in each group. These runs measured skill availability. They could not
confirm which skills the model invoked.

| Model | Lines added | Lint clean | USD/run |
|---|---:|---:|---:|
| DeepSeek V4.1 Flash | 77.5 → 58.2 | 23/36 → 32/36 | 0.0068 → 0.0136 |
| Muse Spark 1.3 | 76.0 → 52.7 | 21/36 → 29/36 | 0.0034 → 0.0075 |

</details>

<details>
<summary><strong>Run comparisons locally</strong> · Optional, uses paid model sessions</summary>

Run from this repository. These examples use the checked-out version and save
reports in a temporary directory. The current evaluation set has grown since the runs above.

```bash
cd evals
out=$(mktemp -d)
go run ./cmd/abrun -corpus implement -arms no-skill,baseline -n 2 -j 3 \
  -effort medium -model claude-sonnet-5-5 -out "$out/implement.json"
go run ./cmd/evalrun -set all -kind all -model claude-sonnet-5-5 -out "$out/evals.json"
go run ./cmd/evalrun -set all -kind quality -no-skill -model claude-sonnet-5-5 -out "$out/control.json"
go run ./cmd/abrun -corpus refactor -runner grok -model grok-4.7 \
  -effort medium -arms no-skill,baseline -n 2 -j 3 -out "$out/refactor.json"
go run ./cmd/abrun -corpus implement -runner opencode \
  -model opencode-go/muse-spark-1.3-contributor \
  -arms baseline,no-skill -n 3 -j 4 -out "$out/ab.json"
```

</details>

## Project structure

[`skills/`](skills/) contains **26 modular skills**, **106 reference files**,
**13 bundled scripts** and **7 asset templates**.

| Directory | Contents |
|---|---|
| [`hooks/`](hooks/) · [`rules/`](rules/) · [`agents/`](agents/) | Client integrations and Claude Code agents |
| [`evals/`](evals/) · [`plugin-evals/`](plugin-evals/README.md) | Structural tests, sample tasks and model comparisons |
| [`docs/`](docs/) | [Rule ownership](docs/RULE_OWNERSHIP.md), [authoring](docs/SKILL_AUTHORING_TEMPLATE.md) and [releases](docs/RELEASE_CHECKLIST.md) |
| [`source/`](source/) | Licensed copies of upstream guides |

### Bundled scripts

**13 scripts automate** checks such as finding missing Go documentation and
comparing benchmarks. Use `--help` for options and `--json` for
[structured results and exit codes](docs/SCRIPT_JSON_CONTRACTS.md).

### Validation

Run the repository checks from the root. `TestStructure` validates each `SKILL.md`.

```bash
(cd evals && go test -count=1 -race -shuffle=on ./...)
(cd hooks/helper && go test -count=1 -race -shuffle=on ./...)
bash -n hooks/*.sh
golangci-lint config verify --config skills/go-linting/assets/golangci.yml
```

The [evaluation suite](docs/EVALUATION.md) contains **170 trigger evals** and
**142 quality evals**. Model runs are optional and consume tokens. Keep reports outside the repository.

## License

Original project files are licensed under [Apache-2.0](LICENSE). Guidance draws on
[Effective Go](https://go.dev/doc/effective_go),
[Google Go Style Guide](https://google.github.io/styleguide/go/),
[Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md) and
[Go Code Review Comments](https://github.com/golang/go/wiki/CodeReviewComments).
See [third-party notices](THIRD_PARTY_NOTICES.md) for attribution and licenses.
