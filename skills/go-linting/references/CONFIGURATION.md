# Linter Configuration and CI

> Sources: golangci-lint v2 configuration schema and linter catalogue; source/uber-go-style/style.md (Linting); GitHub Actions docs; `go help testflag`
> Authority: project policy for the baseline config and the CI pipeline shape; tool behavior follows golangci-lint 2.15.0 and go1.27.2
> Last verified: 2026-12-09

## Contents

- [Setup Procedure](#setup-procedure)
- [Baseline Linters](#baseline-linters)
- [Linters That Enforce the Skills](#linters-that-enforce-the-skills)
- [Example Configuration](#example-configuration)
- [CI/CD Integration](#cicd-integration)

## Setup Procedure

1. Create `.golangci.yml` from the target module with `bash <installed-skill-dir>/scripts/setup-lint.sh`, or copy `assets/golangci.yml`
2. `golangci-lint config verify --config .golangci.yml` — validate the schema first
3. `golangci-lint run ./...`
4. Fix category by category (formatting, vet, style); re-run until clean

## Baseline Linters

`assets/golangci.yml` enables `errcheck`, `govet`, `revive`, and `staticcheck`
as the minimum, adds `bodyclose`, `gocyclo`, `gosec`, `ineffassign`, and
`misspell` for production code, and turns on the skill-enforcing set below; the
comment beside each entry names the rule it enforces. `goimports` runs as a
formatter under `formatters`, not as a linter. `run.relative-path-mode: gomod`
resolves the `exclusions` paths from the target's `go.mod`: under the default
they resolve from the config file, so a baseline passed with `--config` from the
skill directory matches the project's own ancestors, and a module under any
`cmd/` or `internal/` directory lost revive's `exported` check.

## Linters That Enforce the Skills

The baseline config turns these on so the gate checks what the `go-*` skills
teach instead of leaving it to review attention; the comments in
`assets/golangci.yml` name the skill rule behind each linter and setting.

Opt-in, not in the baseline: `contextcheck` (context lost mid-chain; noisy on
deliberate breaks) and `testifylint` (only in repositories that use testify).
`revive` runs only the rules listed under `settings.revive.rules`: a rules list
replaces revive's default set, so its other defaults — `context-as-argument`,
`package-comments`, `unexported-return`, and `blank-imports` among them — do
not run in the baseline (staticcheck covers dot imports, error-return order,
`errors.New(fmt.Sprintf(...))`, and built-in context-key types). Left out after
a noise check on five codebases: `revive`'s `unused-parameter`, which fires on
the `w, r` a handler type fixes, and `iface`'s `unused` and `identical`, which
fire on exported interfaces a library offers its callers.
`recvcheck`, `containedctx`, and `predeclared` joined after the same check on
`x/sync`, `x/oauth2`, `x/vuln`, `x/perf`, and this repository's tools: each
finding was a rule a skill states, and `recvcheck`'s built-in exclusions plus
`*.Scan` and `*.UnmarshalJSONFrom` keep the pointer decoders on a value type
that [go-interfaces](../../go-interfaces/SKILL.md#receiver-type) exempts. Left out
after it: `thelper`, which cannot tell a setup helper from a shared test body
(where `t.Helper()` would hide the failing line), and `revive`'s `deep-exit`,
which reports `log.Panicf` and the `usage()` that exits in package `main`.
`nilerr` joined after a check on `x/sync`, `x/oauth2`, `x/net`, `x/crypto`, and
this repository's tools: four findings, three a `return v, err` where `err` is
known nil (write `nil`) and one a REPL that logs the error and continues, which
takes a `//nolint:nilerr // <reason>`.
Left off because it contradicts a skill: `prealloc`, which reports every
`var out []T` filled by `append` in a loop, hot path or not, and whose fix
turns a nil result (`null` under `encoding/json` v1) into an empty one —
[go-performance](../../go-performance/SKILL.md) measures first, and
[go-data-structures](../../go-data-structures/SKILL.md) owns nil against empty.

`govulncheck` is not a golangci-lint linter. Track it as a tool dependency so
local runs and CI share one pin — `go get -tool golang.org/x/vuln/cmd/govulncheck@vX.Y.Z`,
then `go tool govulncheck ./...` ([go-packages](../../go-packages/SKILL.md#adding-and-auditing-dependencies)
owns the directive).

## Example Configuration

`assets/golangci.yml` is the maintained example and the only copy —
`setup-lint.sh` emits it verbatim. It targets golangci-lint v2.

```bash
# Pin the version this skill is verified against
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
```

## CI/CD Integration

Run the verification gate in CI, pinning every tool version so local and
release behavior do not drift. Use `golangci/golangci-lint-action` on GitHub
Actions.

A minimal Go pipeline runs test and lint on every PR:

- **Matrix** covers the version in the `go` directive plus `stable`, with
  `fail-fast: false` so one version never cancels the rest. While the directive
  names the current release those two resolve to the same toolchain — the
  second entry earns its minutes when the next minor ships.
- **Test flags**: `go test -race -shuffle=on ./...`, plus `-count=1` for
  suites that touch real services so caching cannot hide flakes.
- **Hygiene**: the tidy check [go-packages](../../go-packages/SKILL.md#adding-and-auditing-dependencies)
  owns.
- **Caching**: `actions/setup-go` (v4+) caches the build and module caches by
  default. The key hashes `go.sum` through v5 and `go.mod` from v6, so set
  `cache-dependency-path` to name the files: every `go.sum` of a multi-module
  repository. Do not add an `actions/cache` step for the same
  directories: it stores and restores them twice under different keys. Each
  distinct `-tags`, `-gcflags`, or `-race` combination builds its own cache
  entries, so keep the jobs to one or two flag sets. `-trimpath` belongs on
  release builds, where it strips local paths from the binary.
- **Vulnerability scan**: the gate's `govulncheck` triggers plus a scheduled
  run, since a new advisory lands against code that did not change.
- **Pinning**: pin each GitHub Action to a full commit SHA. A `@vN` tag moves,
  so it is a compatibility marker, not a supply-chain control — GitHub's
  hardening guidance treats the SHA as the only immutable reference. Pin tool
  versions to the ones local runs use, `govulncheck` included: its
  vulnerability database is fetched at run time, so a pinned binary still
  reports today's advisories.
- **Permissions**: least-privilege `permissions:` on each job; only release
  jobs get `contents: write`.
