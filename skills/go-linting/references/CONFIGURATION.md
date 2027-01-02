# Linter Configuration and CI

> Sources: golangci-lint v2 configuration schema and linter catalogue; source/uber-go-style/style.md (Linting); GitHub Actions docs; `go help testflag`
> Authority: project policy for the baseline config and the CI pipeline shape; tool behavior follows golangci-lint 2.16.0 and go1.27.2
> Last verified: 2027-01-02

## Contents

- [Setup Procedure](#setup-procedure)
- [Baseline Linters](#baseline-linters)
- [Linters That Enforce the Skills](#linters-that-enforce-the-skills)
- [Example Configuration](#example-configuration)
- [CI/CD Integration](#cicd-integration)

## Setup Procedure

1. From the target module, run `bash <installed-skill-dir>/scripts/setup-lint.sh` or copy `assets/golangci.yml` to `.golangci.yml`.
2. Validate the schema with `golangci-lint config verify --config .golangci.yml`.
   Then run `git check-ignore -q .golangci.yml`. Exit 1 means that Git does not
   ignore the file. Exit 0 means that Git ignores it and CI runs the default linters.
   In that case, find the rule with `git check-ignore -v .golangci.yml`. Add
   `!.golangci.yml` after that rule in `.gitignore`. Require exit 1 from the `-q`
   command, because `-v` also prints the `!` rule and exits 0. Include the config
   in the change.
3. Run `golangci-lint run ./...`.
4. Fix findings within the authorized scope, one category at a time
   (formatting, vet, style). After each change, rerun only the affected checks.
   [Never weaken a check](../SKILL.md#holding-the-bar).
5. After the last change, run `golangci-lint run ./...` across the module.
   If it reports actionable findings within scope, return to step 4.
   Stop when the full run passes or every remaining finding is blocked or out
   of scope. Report each remaining finding and its blocker or scope limit.

## Baseline Linters

Use `errcheck`, `govet`, `revive` and `staticcheck` as the minimum.
The baseline adds `bodyclose`, `gocyclo`, `gosec`, `ineffassign`, `misspell`,
`asciicheck`, `bidichk`, `copyloopvar`, `gocritic` with its default checks
and the linters below. It adds the `nilness` and `unusedwrite` analyzers to
`govet`. Configure `goimports` under `formatters`.
If the user asks about lint configuration and the repository config does not
enable `revive`, advise the user to enable it. Do not edit the config without a request.
Leave `errchkjson` off. It rejects an explained `_` discard of a
`json.Marshal` error, and `errcheck` already reports an unassigned error.

Keep `run.relative-path-mode: gomod` so `exclusions` resolve from the target
module. The default resolves them from the config file. With an external
`--config`, that can match a project's ancestors and disable revive's
`exported` check for modules under `cmd/` or `internal/`.

## Linters That Enforce the Skills

Read the comments in `assets/golangci.yml` for the rule behind each setting.
Enable `testifylint` only for repositories that use testify. The baseline
omits `contextcheck`, which detects lost contexts but is noisy on deliberate
breaks. Enable it only on request.

Check which rules actually run. `settings.revive.rules` replaces revive's
defaults. The baseline omits `context-as-argument`, `package-comments`,
`unexported-return` and `blank-imports` among others. Staticcheck covers
dot imports, error-return order, `errors.New(fmt.Sprintf(...))` and built-in
context-key types.

Use the results from checks on `x/sync`, `x/oauth2`, `x/vuln`, `x/perf` and
this repository's tools when evaluating these settings.

- Keep `recvcheck`, `containedctx` and `predeclared`. Each finding matched
  a skill rule. Keep the built-in `recvcheck` exclusions plus `*.Scan` and
  `*.UnmarshalJSONFrom` for [pointer decoders on value types](../../go-interfaces/SKILL.md#receiver-type).
- Leave revive's `unused-parameter` off. It flags handler parameters such as
  `w, r`. Leave the `iface` rules `unused` and `identical` off. They flag
  exported library interfaces.
- Leave `thelper` off. It cannot distinguish setup helpers from shared test
  bodies where `t.Helper()` hides the failing line. Leave revive's `deep-exit`
  off. It flags `log.Panicf` and a `usage()` that exits in package `main`.

Keep `nilerr`. In checks on `x/sync`, `x/oauth2`, `x/net`, `x/crypto` and
this repository's tools, three findings returned `v, err` with a known nil
error. Write `nil` explicitly. The fourth was a REPL that logs the error and
continues. Document that exception with `//nolint:nilerr // <reason>`.

Leave `prealloc` off. It flags any `var out []T` filled by `append` in a loop.
Preallocation can turn a nil result (`null` under `encoding/json` v1) into
an empty one. [Measure first](../../go-performance/SKILL.md) and check
[nil versus empty](../../go-data-structures/SKILL.md).

Track `govulncheck` separately from golangci-lint. To share a version with CI,
run `go get -tool golang.org/x/vuln/cmd/govulncheck@vX.Y.Z`, then
`go tool govulncheck ./...` per [go-packages](../../go-packages/SKILL.md#adding-and-auditing-dependencies).

## Example Configuration

`assets/golangci.yml` is the maintained example and the only copy —
`setup-lint.sh` emits it verbatim. It targets golangci-lint v2.

```bash
# Pin the version this skill is verified against
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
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
  versions to the ones local runs use, `govulncheck` included. It fetches
  its vulnerability database at run time. A pinned binary still reports today's
  advisories.
- **Permissions**: least-privilege `permissions:` on each job; only release
  jobs get `contents: write`.
