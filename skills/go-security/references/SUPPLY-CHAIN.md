# Supply-Chain Review

> Sources: [AUDIT.md](AUDIT.md) (the `SUPPLY` family); [go-packages DEPENDENCIES.md](../../go-packages/references/DEPENDENCIES.md) (the rules for `replace`, `exclude`, tool pinning, tidy); [go-linting](../../go-linting/SKILL.md) (the vulnerability scan in the gate, the CI pipeline shape); https://go.dev/ref/mod (authentication of modules, `GOSUMDB`, `GOFLAGS`); govulncheck documentation (symbol, package, and module results); SLSA v1.0 (provenance); OpenSSF Scorecard checks (pinned dependencies, token permissions, dangerous workflows); CWE-494, CWE-829, CWE-1104
> Authority: advisory; the dependency rules and the gate are owned by the linked skills
> Last verified: 2026-12-10

The code in the repository is not all the code in the binary, and the binary
is not built only from the repository. The `SUPPLY` family of a deep audit
asks who else can put code into what ships: a dependency, a fork, a
generator, a C library, a CI job, a base image. A scanner answers one of
those questions. This file is the discovery method for the rest.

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

The family's ledger units are scope items, not entry points. Open one row per
module for each line below that exists in scope, and close each on its own
evidence:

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

A clean scanner run closes `vulnerable-symbols` and nothing else. The other
rows stay `pending` until they are read, and a row whose files are outside
the audit scope is `not-applicable` with that reason, never `reviewed`.

## Known vulnerabilities

The scan itself — the command, when the gate requires it, how its result is
reported — is [go-linting's](../../go-linting/SKILL.md#verification-gate).
The audit adds how to read it:

- A result at **symbol** level names a vulnerable function the module's code
  reaches, with a call trace. That is a candidate: the trace's first frame is
  where the audit's own entry points must be connected to it.
- A result at **package** or **module** level says the vulnerable code is
  imported or required and no call to the vulnerable symbol was found. It is
  hardening, not a finding, unless the audit finds the call the scanner did
  not — through reflection, a plugin, or a build variant the scan did not
  cover.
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
database. Search the repository — Makefiles, scripts, CI files, Dockerfiles,
`.envrc`, editor settings — for what turns that off or narrows it:
`GOFLAGS` with `-mod=mod` or `-insecure`, `GONOSUMCHECK`, `GONOSUMDB`,
`GOSUMDB=off`, `GOINSECURE`, `GOPROXY` pointing at an unauthenticated
mirror, and `GOPRIVATE` or `GONOSUMDB` patterns broad enough to cover public
modules. Each is a candidate when it applies to a build that ships, and
hardening when it is confined to a developer convenience target. A `go.sum`
missing entries for modules in the build list means some build fetched code
nothing verified.

## Code that runs at build time

Build-time code runs with the developer's or the pipeline's credentials,
before any test.

- **`//go:generate` lines** name commands. A command that downloads and runs
  (`curl … | sh`, `go run module@latest`, an unpinned `npx`) executes
  whatever is at that address on the day it runs. The audit reads the
  directives; it never runs `go generate`.
- **Generated files** that are committed: do they still match their
  generator and its pinned version, or could a hand edit hide in a file
  nobody reviews?
- **Tool dependencies** (`tool` directives, a `tools.go`, binaries installed
  in a Makefile): pinned to a version and verified, or `@latest`?
- **Build scripts and Makefile targets** that fetch binaries or archives:
  is there a checksum, and is it checked before execution?
- **`-ldflags` and `-tags` assembled from the environment**: who controls
  those variables in the release job?

## cgo and linked code

`import "C"` extends the trusted code to C sources, system libraries, and
whatever the linker is told to pull in. Read the `#cgo` lines: `LDFLAGS`
naming libraries by a path a build environment controls, `pkg-config` names
resolved on the build host, and vendored C or assembly whose origin and
version nobody recorded. Memory safety at the boundary is the `CONCURRENCY`
family's `unsafe` and cgo row; this row asks where the linked code comes
from and whether the release build and the tested build link the same thing.

## CI configuration

The pipeline shape a Go project should have is
[go-linting's](../../go-linting/references/CONFIGURATION.md#cicd-integration).
The audit reads each job for who can make it run what, with which secrets:

- **Third-party actions and images pinned by a tag** can change under the
  repository. Where a job holds a secret or write permission, that is a
  candidate; in a read-only job it is hardening.
- **Jobs triggered by untrusted input** — `pull_request_target`, issue and
  comment events, a workflow that checks out the pull request's head — that
  also hold secrets or a writable token.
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
  layer, stay in the image history.
- `COPY . .` without a `.dockerignore` brings `.git`, local environment
  files, and credentials into the build context.
- The final stage: which user it runs as, and whether the binary in it was
  built in a stage from the same sources the tests ran on.

## Provenance and SBOM

Can a consumer of the release tell what it was built from? Look for
reproducible-build settings (`-trimpath`, VCS stamping left on), a signature
or attestation on the artifacts, and a bill of materials (`go version -m`
output or a generated SBOM) published with them. Their absence is hardening,
or a limitation when release tooling lives outside the scope. It becomes a
candidate when the project claims a control — a verified-release badge, a
signature check in an installer — that the release job does not perform.

## The candidate

A `SUPPLY` candidate keeps the shape of every candidate. The caller is
whoever controls the upstream thing: the owner of a fork, a pull-request
author, a registry, a compromised action. The input is the code or artifact
they supply; the sink is the build step or the binary that takes it; the
missing control is the pin, checksum, review, or permission boundary; and
the affected resource is what that step can reach — the pipeline's secrets,
the release, production. A directive or setting with no path to a build that
ships is hardening.
