# Check Map

> Sources: gosec v2.29.0 `RULES.md` and `testutils` samples, the gosec bundled in golangci-lint v2.15.0 (`go version -m "$(command -v golangci-lint)"`); [securego.io rule list](https://securego.io/docs/rules/rule-intro), which stops at G101–G107, G201/G202, and G304; golangci-lint v2 linter catalogue; govulncheck documentation; `evals/fixtures/instructions/checkmap/`, which probes the mapped linters (additional diagnostics tested on golangci-lint v2.16.0)
> Authority: project policy for mapping a guide's wording to a check; what each gosec rule means belongs to go-security, and the gate to go-linting
> Last verified: 2026-12-12

Use for each clause in [step 4](../SKILL.md#workflow). A row is a candidate, not a verdict: confirm that the rule's wording
and scope match the row before you classify it.

## Contents

- [Sparse Guides](#sparse-guides)
- [Reading a Row](#reading-a-row)
- [Converting a Rule](#converting-a-rule)
- [Security: gosec](#security-gosec)
- [Dependencies and Modules](#dependencies-and-modules)
- [Errors, Resources, and Context](#errors-resources-and-context)
- [Boundaries and Banned Calls](#boundaries-and-banned-calls)
- [Style, Documentation, and Logging](#style-documentation-and-logging)
- [Gate Commands](#gate-commands)
- [Rules No Tool Checks](#rules-no-tool-checks)

## Sparse Guides

Follow the guide's commands into CI and build scripts. Check module-local
lint configs, `.pre-commit-config.yaml`, tracked Git hooks, hook managers
and `core.hooksPath`. Distinguish checked-in hooks from local activation.
If evidence is missing, say what to inspect before proposing a new setup.

For each gap, give the file, working directory, suggested settings or
command and how to verify it. Reuse existing tooling. If both checks exist,
point to their entry points and avoid adding a second setup.

- **Lint missing.** Start from the [go-linting gate](../../go-linting/SKILL.md#verification-gate).
  Suggest a compatible pinned golangci-lint version and a small rule set
  justified by the code, for example `errcheck` for ignored errors and
  `staticcheck` for incorrect API use. For a standalone module in
  `services/worker`, propose `services/worker/.golangci.yml`, then
  `golangci-lint config verify` and `golangci-lint run ./...` there.
  Review existing findings before making the lint target mandatory in CI.
- **Pre-commit missing.** Suggest a fast, read-only check on staged Go
  content using the project's formatter. For example, a local hook in
  root `.pre-commit-config.yaml` can pass staged Go paths to a script
  that fails on formatter errors or nonempty `gofmt -l` output. Use the
  configured formatter when different. Verify a misformatted staged file
  blocks the commit and a clean one passes. Leave full lint and race tests
  to CI or pre-push unless project policy requires them earlier.

Keep proposals outside the guides. A guide request alone does not authorize
installing hooks, modifying Git settings or changing the gate.

## Reading a Row

- **full**: the check fails on every form of the violation the rule names,
  within the rule's scope. The rule is `enforced` when the project runs the
  check over that scope, and `convertible` when it does not.
- **partial**: the check sees one form and misses the one named after the
  colon. The rule keeps the class it would have without the check; the
  report names the check as a signal and the form it misses.
- A check disabled for part of the scope (an ID in `gosec.excludes`, a path
  in `exclusions.rules`, a threshold above the rule's) is not running there.
  Cite the line that disables it.
- An ID exists only from some gosec version on. Read the version the
  project's golangci-lint bundles with `go version -m` on its binary (CI's
  pinned install, else the one on PATH), then look the ID up in that
  version's `RULES.md`. If it is missing, do not propose it: report that
  golangci-lint v2.15.0 (gosec v2.29.0) has it. IDs were reused: G113 and
  G307 mean something else in older releases.

### Mixed rules and overlapping gates

Split by meaning before looking up a tool. For example, given a guide
with IDs cited in specs and a verified `make check` running lint and race tests:

- **CS-5** requires input structs above two non-context arguments and bans
  context fields. Transfer the field ban to `containedctx` once verified.
  Keep the input rule. A raw parameter limit counts context too and cannot
  require a struct. For exact enforcement, test a typed analyzer with two
  ordinary arguments plus context allowed and three ordinary arguments rejected.
- **CTX-1** repeats that ban and requires context first. Check `revive`
  context-as-argument separately. If both checks qualify, reference CS-5
  and CTX-1 once at the gate where IDs must survive.
- **T-2** requires race tests and cleanup via `t.Cleanup`. Fold race
  execution into the gate and retain the cleanup obligation under T-2.
  A passing race run cannot replace a shared-state ownership rule.
- **API-1** combines exported comments and a minimal public API. Check
  the configured documentation rules, including a separate docs lint
  invocation. Leave the API design decision for review.

Look beyond lint. Trace formatting, build flags, generation, spec validation
and commit checks to scripts and CI. A report-only command such as
`gofmt -l` needs a gate that rejects nonempty output. A broken architecture
configuration provides no enforcement. A local optional hook cannot replace
a required CI check. Keep advisory checks advisory.

## Converting a Rule

Change enforcement only when the request explicitly covers conversion or the gate.

1. Add the check to the configuration CI already runs (`.golangci.yml`, the
   CI step, the Makefile or Taskfile target), in the scope the rule covers.
2. Show it failing on a deliberate violation and passing without it, as in
   [step 2.1 of INSTRUCTION-ABLATION.md](INSTRUCTION-ABLATION.md#2-convert-and-build-candidates),
   then delete the violation.
   golangci-lint reports one finding per line by default
   (`issues.uniq-by-line`) and three of a kind (`issues.max-same-issues`):
   put the violation on its own line, and read a missing finding against
   those limits before calling the check dead. The gosec taint rules
   (G7xx) follow a value through named functions; a violation inside a
   closure handler can pass.
3. Run the check on the tree. Findings already there stop the conversion:
   keep the prose, leave the configuration unchanged, and report the count
   and the first findings. Never make the tree pass with
   `issues.new-from-rev`, a blanket `//nolint`, or a new exclusion unless
   the user chooses that.
4. Remove only the verified clause from every affected in-scope copy.
   Keep one command for the group and preserve required ID references.
   Re-run the combined gate after independent conversions.

## Security: gosec

Configuration: `gosec` in `linters.enable`, the ID absent from
`linters.settings.gosec.excludes`. What a finding means and how to fix it,
including suppressing a taint finding on a defended line, is in
[go-security's Quick Reference](../../go-security/SKILL.md#quick-reference).

| Guide says | Check | Coverage |
|---|---|---|
| Never hardcode a password, token, or API key in Go source | `gosec` G101 | partial: a name or format the pattern knows, with enough entropy; a weak literal, an unrelated name, or a non-Go file passes |
| Never listen on all interfaces | `gosec` G102 | full |
| No `unsafe` | `gosec` G103 | full |
| Never expose pprof | `gosec` G108 | full |
| Cap decompressed input | `gosec` G110 | partial: `io.Copy` from the reader; `io.ReadAll` passes |
| Servers set timeouts; no bare `http.ListenAndServe` | `gosec` G112, G114 | full |
| Bound integers before narrowing them | `gosec` G115 | full |
| Never serialize a secret field | `gosec` G117 | partial: field names matching the secret pattern |
| Cookies are `Secure`, `HttpOnly`, and `SameSite` | `gosec` G124 | full |
| Never build SQL with `Sprintf` or `+` | `gosec` G201, G202 | full |
| No SQL injection from request input | `gosec` G701 | partial: a closure handler passes |
| No shell; never run a command built from input | `gosec` G204, G702 | partial: G204 also fires on the safe argv form |
| No unescaped HTML from input | `gosec` G203, G705 | partial: a stored value or a hand-built `Content-Type` passes |
| File paths from clients stay inside a root | `gosec` G703, G304 | partial: `os.Root` passes; the bundled config excludes G304 |
| Files 0600, directories 0750 | `gosec` G301, G302, G306 | full |
| Temporary files through `os.CreateTemp` | `gosec` G303 | full |
| No MD5, SHA-1, DES, or RC4 | `gosec` G401, G405, G501, G502, G503, G505 | full |
| Passwords hashed with argon2id or bcrypt | `gosec` G401 | partial: `sha256.Sum256(password)` passes |
| TLS verification stays on | `gosec` G402 | full |
| RSA keys of 2048 bits or more | `gosec` G403 | full |
| Tokens from `crypto/rand` | `gosec` G404 | full |
| No fixed IV or nonce | `gosec` G407 | full |
| Outbound URLs from input are checked (SSRF) | `gosec` G704 | partial: also fires on a defended client |
| No request values in log messages | `gosec` G706 | partial: request values only, not other untrusted text |
| Never parse a template a client wrote | `gosec` G708 | partial: `text/template` only |
| No deserialization of untrusted data | `gosec` G709 | partial: decoders the rule knows |
| Redirects stay on this site | `gosec` G710 | partial: also fires on a checked target |

## Dependencies and Modules

| Guide says | Check | Coverage |
|---|---|---|
| No dependency with a known vulnerability | `govulncheck ./...` | full for vulnerable symbols the code reaches; add `-scan module` to the rule's wording if any listed module counts |
| `go.mod` and `go.sum` stay tidy | `go mod tidy -diff` | full |
| Module downloads are verified | `go mod verify` | full |
| Never use a named module (`github.com/pkg/errors`) | `depguard` | full |

`govulncheck` and the tidy check are gate steps owned by
[go-linting](../../go-linting/SKILL.md#verification-gate); the dependency
rules behind `depguard` lists belong to
[go-packages](../../go-packages/SKILL.md#adding-and-auditing-dependencies).
Configuration for `depguard`:

```yaml
linters:
  settings:
    depguard:
      rules:
        modules:
          deny:
            - pkg: github.com/pkg/errors
              desc: use fmt.Errorf with %w
```

## Errors, Resources, and Context

| Guide says | Check | Coverage |
|---|---|---|
| Handle every error | `errcheck` | full; its `exclude-functions` are the policy's exceptions |
| `errors.Is` and `errors.As`, never `==` or a type assertion | `errorlint` | full |
| Wrap errors with context | `errorlint` errorf | partial: detects non-wrapping verbs in fmt.Errorf, misses a bare return and cannot judge useful context |
| Propagate the parent context | `contextcheck` | partial: detects replacement with context.Background in checked calls, cannot prove cancellation or deadlines are honored |
| Context is the first parameter | `revive` context-as-argument | full for signatures covered by the configured rule, check allowed preceding types |
| An error checked non-nil is not turned into `nil` | `nilerr` | full |
| Close every response body | `bodyclose` | full |
| Outbound calls carry a context | `noctx` | full |
| A context is a parameter, never a struct field | `containedctx` | full |
| Close rows and statements; check `rows.Err` | `sqlclosecheck`, `rowserrcheck` | full |
| Never copy a mutex | `govet` copylocks | full |

## Boundaries and Banned Calls

| Guide says | Check | Coverage |
|---|---|---|
| Package A never imports package B | `depguard` | full |
| No `fmt.Print*` (or another named call) in library code | `forbidigo` | full for the identifiers listed |
| Every suppression names its linter and reason | `nolintlint` | full |

An import boundary is a `depguard` rule scoped by `files`:

```yaml
linters:
  settings:
    depguard:
      rules:
        http-boundary:
          files: ["**/internal/http/**"]
          deny:
            - pkg: example.com/app/internal/db
              desc: handlers go through internal/service
    forbidigo:
      forbid:
        - pattern: ^fmt\.Print.*$
```

## Style, Documentation, and Logging

| Guide says | Check | Coverage |
|---|---|---|
| Exported identifiers have doc comments | `revive` exported | full |
| Avoid package stutter in exported names | `revive` exported | partial: catches style.StyleClient, check disabled stutter diagnostics and naming exceptions |
| No mutable globals | `gochecknoglobals` | partial: flags package variables including legitimate ones, cannot prove config immutability |
| Use t.Parallel where safe | `paralleltest` | partial: flags missing calls, cannot decide whether shared fixtures permit parallelism |
| Initialisms keep one case (`userID`) | `revive` var-naming | full |
| Comments are full sentences | `godot` | partial: checks punctuation, misses incomplete sentences |
| `slog` messages are constant; keys are snake_case | `sloglint` | full |
| A switch covers every enum value | `exhaustive` | full |
| Functions stay under a stated complexity | `gocyclo` | full for the number in the rule; "keep functions simple" without one is generic |
| Tests use `t.Context`, `t.TempDir`, `t.Setenv` | `usetesting` | full |

`revive` runs only the rules listed under `settings.revive.rules`, so name
each rule the guide relies on.

## Gate Commands

| Guide says | Check | Coverage |
|---|---|---|
| Code is formatted | `gofmt -l .` | full for gofmt when output fails the gate, check stricter project formatters |
| Code passes vet | `go vet ./...` | full |
| Tests run with the race detector | `go test -race ./...` | full for execution across packages selected, partial for detecting races |
| Code uses current idioms | `go fix -diff ./...` | full for the modernizers it ships |

These belong to the [Verification Gate](../../go-linting/SKILL.md#verification-gate).
The guide keeps the one entry point that runs them (`make check`), not a
line per command.

## Rules No Tool Checks

Authorization on every handler, tenant isolation, idempotent consumers,
naming quality, and the size of a diff need judgment. Classify them by
step 4 of [SKILL.md](../SKILL.md#workflow) without this map; when a
security rule has no check, report that it lacks one instead of
strengthening its wording.
