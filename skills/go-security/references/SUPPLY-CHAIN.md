# Supply-Chain Review

> Sources: [AUDIT.md](AUDIT.md) (the `SUPPLY` family); [go-packages DEPENDENCIES.md](../../go-packages/references/DEPENDENCIES.md) (the rules for `replace`, `exclude`, tool pinning, tidy); [go-linting](../../go-linting/SKILL.md) (the vulnerability scan in the gate, the CI pipeline shape); https://go.dev/ref/mod (authentication of modules, `GOSUMDB`, `GOFLAGS`); govulncheck documentation (symbol, package, and module results); SLSA v1.0 (provenance); OpenSSF Scorecard checks (pinned dependencies, token permissions, dangerous workflows); CWE-494, CWE-829, CWE-1104
> Authority: advisory; the dependency rules and the gate are owned by the linked skills
> Last verified: 2026-12-10

For the `SUPPLY` family, identify who can add code to the shipped
artifact. Include dependencies, forks, generators, C libraries, CI
jobs and base images. A vulnerability scanner covers only one part
of this review.

## Contents

- [Rows of the SUPPLY family](#rows-of-the-supply-family)
- [Known vulnerabilities](#known-vulnerabilities)
- [Module directives](#module-directives)
- [Verification switched off](#verification-switched-off)
- [Code that runs at build time](#code-that-runs-at-build-time)
- [cgo and linked code](#cgo-and-linked-code)
- [CI configuration](#ci-configuration)
- [Container builds](#container-builds)
- [Provenance and SBOM](#provenance-and-sbom)
- [The candidate](#the-candidate)

---

## Rows of the SUPPLY family

For each module, create one ledger row for each applicable scope item.
Group by scope item rather than entry point. Close each row using its
own evidence.

| Scope item | Exists when | Closed by |
|---|---|---|
| `vulnerable-symbols` | The module has dependencies | A scanner run with its database date, read as below |
| `module-directives` | `go.mod` or `go.work` has `replace`, `exclude`, or a local path | Reading every directive |
| `verification-settings` | Any file sets Go module environment variables | Reading the settings and where they apply |
| `build-time-code` | `//go:generate`, tool dependencies, a Makefile or build script | Reading what each runs and where it comes from |
| `linked-code` | `import "C"`, `#cgo` lines, vendored C or assembly | Reading the directives and the sources |
| `ci-configuration` | Workflow or pipeline files are in scope | Reading each job that builds, tests, or releases |
| `container-build` | A Dockerfile or image definition is in scope | Reading each stage |
| `provenance` | The repository releases artifacts | Reading the release job |

A clean scan closes only `vulnerable-symbols`. Keep other applicable
rows `pending` until you read the evidence. If the required files are
outside the audit scope, mark the row `not-applicable` and record why.
Never mark an excluded row `reviewed`.

## Known vulnerabilities

The scan itself — the command, when the gate requires it, how its result is
reported — is [go-linting's](../../go-linting/SKILL.md#verification-gate).
The audit adds how to read it:

- A result at **symbol** level names a vulnerable function the module's code
  reaches, with a call trace. That is a candidate: the trace's first frame is
  where the audit's own entry points must be connected to it.
- A result at **package** or **module** level says the vulnerable code is
  imported or required and no call to the vulnerable symbol was found. Treat this as
  hardening unless the audit finds a call the scanner missed. Check
  reflection, plugins, and build variants outside the scan.
- The scan covers one build configuration. Tags, `GOOS`, and `GOARCH` in
  scope that it did not run under are a limitation.
- A missing scanner, or one that could not reach its database, leaves the row
  `blocked`. It is never installed by the audit, and its absence never reads
  as "no known vulnerabilities".

## Module directives

[DEPENDENCIES.md](../../go-packages/references/DEPENDENCIES.md) owns what a
`replace` or `exclude` may be. The audit reads each one as a claim about
whose code is built:

- **A `replace` to a fork.** The module path in `import` statements is the
  original; the code is someone else's. Record the directive as a candidate
  with its anchor, and find out what the fork changed against the version it
  replaces. Without network access that comparison cannot be made: the row is
  `partial`, and the limitation names the fork and the version.
- **A `replace` to a local path.** Inside the repository, the audited code
  now includes that directory — is it in scope? Outside it, the build
  depends on a directory the audit cannot see.
- **An `exclude`.** Which version does it skip, and does the version selected
  instead contain the fix the excluded one had?
- **A committed `go.work`** changes what every build in the repository
  resolves to, including the release build.
- **A `vendor/` directory** is the code that builds. `vendor/modules.txt`
  disagreeing with `go.mod` means one of them is not what was reviewed.
- **Pseudo-versions and `+incompatible`** point at a commit, not a release:
  note which repository and whether that commit is on a reviewed branch.

## Verification switched off

The `go` command checks every module against `go.sum` and the checksum
database. Search Makefiles, scripts, CI files, Dockerfiles, `.envrc`, and editor settings
for overrides that disable or narrow verification. Check `GOFLAGS` for `-mod=mod`.
Look for `GONOSUMDB`, `GOSUMDB=off`, `GOINSECURE`,
and `GOPROXY` pointing at an unauthenticated mirror. Check whether `GOPRIVATE` or
`GONOSUMDB` patterns cover public modules. Each is a candidate when it applies to a
build that ships, and
hardening when it is confined to a developer convenience target. If `go build`
or `go mod verify` reports a missing or mismatched `go.sum` entry, record a
candidate. A module in the build list that supplies no package can have no
entry. That alone is not a finding.

## Code that runs at build time

Build-time code runs with the developer's or the pipeline's credentials,
before any test.

- **`//go:generate` lines** name commands. A command that downloads and runs
  (`curl … | sh`, `go run module@latest`, an unpinned `npx`) executes
  whatever is at that address on the day it runs. The audit reads the
  directives; it never runs `go generate`.
- **Committed generated files**. Do they match the output of the pinned generator
  version? Could manual changes escape review?
- **Tool dependencies** (`tool` directives, a `tools.go`, binaries installed
  in a Makefile): pinned to a version and verified, or `@latest`?
- **Build scripts and Makefile targets** that fetch binaries or archives:
  is there a checksum, and is it checked before execution?
- **`-ldflags` and `-tags` assembled from the environment**: who controls
  those variables in the release job?

## cgo and linked code

`import "C"` extends the trusted code to C sources, system libraries, and
whatever the linker is told to pull in. Read the `#cgo` lines. Check for `LDFLAGS`
paths the build environment controls
and `pkg-config` names the build host resolves. Check for vendored C or assembly
without a recorded origin and version. Memory safety at the boundary is the
`CONCURRENCY` family's `unsafe` and cgo row.
Here, trace the origin of linked code. Check that the release and test builds link
the same code.

## CI configuration

The pipeline shape a Go project should have is
[go-linting's](../../go-linting/references/CONFIGURATION.md#cicd-integration).
The audit reads each job for who can make it run what, with which secrets:

- **Third-party actions and images pinned by a tag** can change under the
  repository. Where a job holds a secret or write permission, that is a
  candidate; in a read-only job it is hardening.
- **Jobs triggered by untrusted input**. Check which jobs have secrets or a
  writable token. Include `pull_request_target`, issue and comment events, and
  workflows that check out the pull request's head.
- **Expression injection**: `${{ github.event.… }}` or its equivalent
  interpolated into a `run:` script puts a title or branch name into a shell.
- **Token scope**: no `permissions:` block means the repository default,
  which may be write-all.
- **Caches and artifacts shared across trust levels**: a cache written by a
  pull-request job and restored by the release job.
- **The release job**: does it build from the commit that was tested, and
  can a tag be pushed by someone who cannot merge?

## Container builds

- A base image by tag (`golang:1.27`, `alpine:latest`) is whatever the
  registry serves that day; a digest pins it.
- `curl | sh`, `ADD` of a remote URL, and `go install module@latest` inside a
  stage run or embed unpinned code.
- Secrets passed as `ARG` or `ENV`, or copied in and deleted in a later
  layer, stay in the image history. Use `RUN --mount=type=secret,id=<id>`.
  Within that `RUN`, pass Git credentials through `GIT_CONFIG_COUNT`,
  `GIT_CONFIG_KEY_0` and `GIT_CONFIG_VALUE_0`. `git config --global` writes the
  token to a layer.
- `COPY . .` without a `.dockerignore` brings `.git`, local environment
  files, and credentials into the build context.
- **Final stage**. Which user runs the binary? Did the build stage use the same
  sources as the tests?

## Provenance and SBOM

Can a consumer of the release tell what it was built from? Check reproducible-build
settings (`-trimpath` and VCS stamping left on). Look for
an artifact signature or attestation. Check for a published bill of materials (`go
version -m` output or a generated SBOM). Their absence is hardening,
or a limitation when release tooling lives outside the scope. If the project claims
a control that the release job omits, record a candidate.
Examples include a verified-release badge or an installer signature check.

## The candidate

A `SUPPLY` candidate keeps the shape of every candidate. The caller is
whoever controls the upstream thing: the owner of a fork, a pull-request
author, a registry, a compromised action. The input is the code or artifact they
supply. The sink is the build step or the
binary that takes it. The missing control is the pin, checksum, review, or
permission boundary. The affected resource is what that step can reach — the
pipeline's secrets, the release, production. A directive or setting with no path to a build that
ships is hardening.
