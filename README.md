<h1 align="center">Agent Skills for Go</h1>

<p align="center">
  <strong>26 <a href="https://agentskills.io/">skills</a> to help your coding agent write, debug and review Go.</strong><br>
  Claude Code · Codex · Cursor · GitHub Copilot · Antigravity CLI · OpenCode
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
| VS Code + GitHub Copilot | Go routing instruction | None |
| Antigravity CLI plugin | Always applies a Go routing rule | `edit_file`, `write_file` |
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
<summary><strong>Antigravity CLI</strong> · Go routing rule and checks after edits</summary>

```bash
agy plugin install https://github.com/h0rn3t/golang-skills
```

Start a new `agy` session. The [Go rule](rules/go-skills.md) guides skill selection.
The [hook](hooks.json) checks Go files changed by `edit_file` and `write_file`
and adds its findings to the tool result.

</details>

<details>
<summary><strong>VS Code + GitHub Copilot</strong></summary>

1. In VS Code with Agent Plugins 1.0 support, select Copilot and run
   `Chat: Install Plugin from Source` from the Command Palette.
2. Enter the path to this checkout's root or use `https://github.com/h0rn3t/golang-skills`
   once it contains [plugin.json](plugin.json). Skip the separate `npx skills` install.
3. Find `go-code-review` in `Chat: Configure Skills`. In a new chat, try
   “Use go-code-review to review my Go changes. Leave files unchanged.”

The [Copilot instruction](com.github.copilot/rules/go-skills.instructions.md)
guides skill selection. Checks after edits are manual.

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
prompt and check results to tool output. After edits, the next request lists
checks needing attention. OpenCode has no `Stop` event for the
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
| Compare supplied evidence against a policy | [`go-compliance-review`](skills/go-compliance-review/SKILL.md) | Read-only compliance report, changes or JSON. No scans or agents. |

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
| Testing and security | [`go-testing`](skills/go-testing/SKILL.md) · [`go-linting`](skills/go-linting/SKILL.md) · [`go-security`](skills/go-security/SKILL.md) · [`go-compliance-review`](skills/go-compliance-review/SKILL.md) |
| Project maintenance | [`go-packages`](skills/go-packages/SKILL.md) · [`go-documentation`](skills/go-documentation/SKILL.md) · [`go-project-instructions`](skills/go-project-instructions/SKILL.md) |

</details>

## Project instructions

Want the same workflow for every Go edit? Copy the [block for your agent](docs/PROJECT_INSTRUCTIONS.md)
into `AGENTS.md` or `CLAUDE.md`. For a documented function like Double(n int) in one
package, go-code includes style, contract tests and verification. Check the
contract before editing. For synchronization or integration tests, load
go-testing in full. If a client HTTP handler appears, load go-http and
go-security before changing it. When scope or delivery is uncertain, load
go-style-core and all [matching owners](skills/go-code/SKILL.md#route-before-the-first-edit).
Use go-code-refactor for behavior-preserving work.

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

See [Codex, Cursor, VS Code and Antigravity setup](docs/HOST_PLUGINS.md) for hook coverage and verification.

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
| VS Code + Copilot | Run `Chat: Update Plugins` for Git installs. |
| Cursor | Update the marketplace plugin in **Customize**. |
| Antigravity CLI | Run `agy plugin install https://github.com/h0rn3t/golang-skills` again. |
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

**OpenCode 2.6.4 and Claude Code 2.1.353** · 2026-12-21 · Go 1.27.
Each group ran 12 implementation tasks three times each. The `skill` groups
used the skills and hooks. The `no-skill` groups used neither. OpenCode
requires `-opencode-hooks`. Muse Ember 1.1 used commit `a7149f4` for its skill group.

Haiku 5.5 ran at medium effort without Bash. The [cost comparison](docs/MAINTAINER_GUIDE.md#claude-implementation-costs)
used the pre-change snapshot (`ae98ec0e`) and the compact routing candidate
(plugin SHA-256 prefix `9f2a12c82fec`). The `+ tests` prompts explicitly asked
the model to write and keep contract tests. USD/run is the mean cost reported
by Claude Code. A dash indicates no reported cost.

| Model | Agent | Group | Lines added per implementation | Runs with no lint findings | Hidden tests passed | Runs that loaded a skill | Runs with passing tests written by the model | Model steps per run | USD/run |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|
| DeepSeek V4.1 Flash | OpenCode | no-skill | 69.5 | 23/36 | 36/36 | 0/36 | 0/36 | 5.7 | — |
| DeepSeek V4.1 Flash | OpenCode | skill | 56.4 | 31/36 | 36/36 | 35/36 | 30/36 | 11.4 | — |
| Muse Ember 1.1 | OpenCode | no-skill | 87.7 | 24/36 | 36/36 | 0/36 | 0/36 | 15.2 | — |
| Muse Ember 1.1 | OpenCode | skill | 58.0 | 33/36 | 36/36 | 36/36 | 35/36 | 28.5 | — |
| Haiku 5.5 | Claude Code | no-skill | 71.7 | 22/36 | 36/36 | 0/36 | 0/36 | 5.0 | 0.0294 |
| Haiku 5.5 | Claude Code | skill (before) | 49.2 | 33/36 | 36/36 | 36/36 | 35/36 | 8.5 | 0.2112 |
| Haiku 5.5 | Claude Code | skill (after) | 49.8 | 33/36 | 36/36 | 36/36 | 36/36 | 8.1 | 0.2008 |
| Haiku 5.5 | Claude Code | no-skill + tests | 76.1 | 25/36 | 36/36 | 0/36 | 33/36 | 7.1 | 0.0555 |
| Haiku 5.5 | Claude Code | skill (after) + tests | 51.4 | 33/36 | 36/36 | 36/36 | 36/36 | 9.0 | 0.2128 |

With the original prompt, Haiku's mean cost fell **4.9%** to **$0.2008**
per run, above the $0.10 target. Both skill profiles had zero new lint
findings. The table counts all findings, including those in unchanged code.
Hooks confirmed embedded rules in 6 of 36 candidate runs, all on `ledger`
and `roster`.

Without hooks, DeepSeek V4.1 Flash loaded a skill in only 3 of 36 runs.
It then added 73.0 lines on average, and 25 of 36 runs had no lint findings.

Across the two DeepSeek groups in the hook experiment, 26/36 and 34/36 runs respectively
left no new lint findings. Both groups had 36 findings in total. Unchanged
legacy code accounted for 18 per group. One `fetch` run with hooks added 17.
The mean increase in branch count was 12 versus 10.

### Refactoring

**Claude Code 2.1.354 and OpenCode 2.6.4** · 2026-12-22 · Sonnet 5.6 ran at low effort
without Bash. DeepSeek V4.1 Flash ran at default effort with `-opencode-hooks` and a shell.
Each group ran 5 refactoring tasks once each, with skills at version 1.73.0.
One run per task is exploratory: treat small differences as noise.

| Model | Agent | Group | Mean change in code lines | Runs without code growth | Hidden tests passed | Lint findings per run (6.8 before) | Mean test cases added | Model turns per run | USD/run |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|
| Sonnet 5.6 | Claude Code | no-skill | -7.4 | 4/5 | 5/5 | 0.6 | 0 | 4.0 | 0.45 |
| Sonnet 5.6 | Claude Code | skill | -18.2 | 5/5 | 5/5 | 0.2 | 8.6 | 4.8 | 0.63 |
| DeepSeek V4.1 Flash | OpenCode | no-skill | -8.2 | 4/5 | 5/5 | 0.6 | 0 | 5.0 | — |
| DeepSeek V4.1 Flash | OpenCode | skill | -16.8 | 5/5 | 5/5 | 0.2 | 15.4 | 17.0 | — |


<details>
<summary><strong>Run comparisons locally</strong> · Optional, uses paid model sessions</summary>

Run from this repository. These examples use the checked-out version and save
reports in a temporary directory.

```bash
cd evals
out=$(mktemp -d)
go run ./cmd/abrun -corpus implement -arms no-skill,baseline -n 2 -j 3 \
  -effort medium -model claude-sonnet-5-6 -out "$out/implement.json"
go run ./cmd/evalrun -set all -kind all -model claude-sonnet-5-6 -out "$out/evals.json"
go run ./cmd/evalrun -set all -kind quality -no-skill -model claude-sonnet-5-6 -out "$out/control.json"
go run ./cmd/abrun -corpus refactor -runner grok -model grok-4.7 \
  -effort medium -arms no-skill,baseline -n 2 -j 3 -out "$out/refactor.json"
go run ./cmd/abrun -corpus implement -runner opencode \
  -model opencode-go/deepseek-v4.1-flash -opencode-hooks \
  -tasks account,catalog,feed,fetch,gateway,ledger,lintfix,pool,profile,purge,roster,signup \
  -arms no-skill,baseline -n 3 -j 4 -out "$out/ab.json"
```

For the full implementation corpus (26 tasks), omit `-tasks` from the OpenCode
command. Add `-mutants 8 -race-tests` to probe the model's tests with up to
eight injected defects and run original and hidden tests under the race detector.
Use `-prove-tests` to replay retained tests on the original code. Compare
`-arms baseline,without-go-testing` to [measure one skill’s instructions](docs/MAINTAINER_GUIDE.md#compare-skill-bodies).
These additional checks were outside the reported comparison.

</details>

## Project structure

[`skills/`](skills/) contains **26 modular skills**, **108 reference files**,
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

The [evaluation suite](docs/EVALUATION.md) contains **171 trigger evals** and
**142 quality evals**. Model runs are optional and consume tokens. Keep reports outside the repository.

## License

Original project files are licensed under [Apache-2.0](LICENSE). Guidance draws on
[Effective Go](https://go.dev/doc/effective_go),
[Google Go Style Guide](https://google.github.io/styleguide/go/),
[Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md) and
[Go Code Review Comments](https://github.com/golang/go/wiki/CodeReviewComments).
See [third-party notices](THIRD_PARTY_NOTICES.md) for attribution and licenses.
