# Adding and Auditing Dependencies

> Sources: https://go.dev/ref/mod; https://pkg.go.dev/cmd/go; https://go.dev/doc/toolchain; `go help mod`
> Authority: advisory
> Last verified: 2026-12-09

The one-module-per-bump rule and checksum mismatches stay in
[SKILL.md](../SKILL.md#adding-and-auditing-dependencies).

## Which API does this build use?

Run from the consuming package with the target build environment and flags.
Use the import path for package queries and the module path for version queries.

| Question | Check |
|---|---|
| Which source files are compiled? | `go env GOWORK` identifies the workspace. Inspect `Dir`, `GoFiles` and `CgoFiles` in `go list -json <package>`, including vendored or local source. |
| Which module supplies them? | For a module dependency, inspect `Module.Path` above, then `go list -m -json <module>` for `Version` and `Replace`. A local replacement can override the source even when the original version is listed. `go.sum` records checksums. |
| Does a symbol exist here? | Check `go doc <package>.<Symbol>` and the selected files. Use graft for indexed callers or gopls for semantic references and renames when available. |
| What could an upgrade provide? | Use `go list -m -versions <module>` and the candidate version on pkg.go.dev for published APIs. |

If public docs disagree with a workspace fork, follow the selected source. Compile
or test the consumer with the target flags before relying on the API.

## Module changes

**New modules**

- After `go mod init`, check the generated `go` directive against local and
  CI toolchains. Go 1.27.1 writes `go 1.27.1`, which can trigger a toolchain
  download on CI running 1.27.0.
- Set `go mod edit -go=1.27.0` for a new module. Avoid incidental changes to
  existing modules. Do not infer the directive from the installed version.
- Check the effective file version. `go test ./...` runs `stdversion` and
  rejects standard library APIs newer than the effective file version. `go fix` also filters by version.
  An empty preview cannot establish a 1.27 target.
- Before adding a module, check the [Dependency Ladder](../SKILL.md#dependency-ladder),
  license compatibility and maintenance status.
  Follow [go-style-core](../../go-style-core/SKILL.md#house-style-wins) for approval.

**Replacements and exclusions**

- Only main modules supply replacements and exclusions from `go.mod`.
  An active `go.work` can override replacements.
- For a library, publish a dependency version bump. Importers ignore the
  library's directives and cannot use a local replacement path from a tag.
- Before committing application changes, inspect `go mod edit -json`.
  For each `Replace` entry where `New` lacks a `Version`, check the path.
  Flag paths outside the repository. They break other machines and CI.
  Keep local cross-module development in an uncommitted `go.work`.

**Tools and release checks**

- **Pin executable tools with `go get -tool <package>@<version>`**,
  then run them via `go tool <name>`. Tool dependencies share the module graph.
  For golangci-lint, prefer a version-pinned release binary; if using `go tool`,
  isolate it in a dedicated module or modfile to avoid dependency conflicts
  ([upstream guidance](https://golangci-lint.run/docs/welcome/install/local/)).
  This replaces the legacy `tools.go` blank-import file.
- **Before you commit dependency changes**, run `go mod tidy -diff`. If tidy would
  change files, the command prints the diff and exits non-zero. It leaves module
  files untouched and ignores unrelated Git changes. Then run `go mod tidy`.
  Tidy also merges duplicate `require` blocks down to two — direct and
  indirect — so a first run can produce a large diff that changes no
  dependency.
  `go mod tidy && git diff --exit-code` is the clean-checkout form for CI.
- **Scan before releasing**: `govulncheck ./...`, pinned through the `tool`
  directive above. The gate lives in [go-linting](../../go-linting/SKILL.md);
  finding triage routes to [go-security](../../go-security/SKILL.md).

## Workspace and platform checks

List the modules in go.work and map changed files to module roots. Run
the repository checks from each affected module with its actual tags.
For a separately shipped module also test with `GOWORK=off` to catch
workspace-only replacements. Record GOOS, GOARCH and CGO_ENABLED.
A cross-compiled test binary proves compilation only. Run on the target
platform before claiming path, case sensitivity or signal behavior.

## CLI contracts

Test stdout and stderr separately. Keep data on stdout, diagnostics on
stderr and document exit codes for usage, failure and success. Pass a
signal-aware context to the command, unwind resources before returning
the status to main, and test interruption in a subprocess on supported systems.
