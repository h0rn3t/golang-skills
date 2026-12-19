# Language Version Checks

> Sources: https://go.dev/ref/mod#go-mod-file-go; https://go.dev/doc/toolchain; https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/stdversion
> Authority: normative
> Last verified: 2026-12-09

Check the module's `go` directive against the [Go 1.27 baseline](COMPATIBILITY.md).

1. From the module directory, run `go list -m -f '{{.GoVersion}}'`.
   A missing `go` line means 1.16. A `go.work` directive cannot raise a
   member module's version. The `toolchain` line, `GOTOOLCHAIN` and the
   installed Go version select the compiler only.
2. Check the affected file for a lower `//go:build go1.NN` version.
   That file uses the lower version.
3. Distinguish the two diagnostics.
   - A newer language form fails to compile with
     `requires go1.NN or later (-lang was set to go1.MM; check go.mod)`.
   - A newer library symbol can compile while `go vet` (`stdversion`)
     reports `requires go1.NN or later (module is go1.MM)`.
4. Report the blocking directive. Do not rewrite the code into older forms.
   Propose `go mod edit -go=1.27.0` as a separate change. Apply it only with
   the user's agreement (`../../go-code-refactor/references/MODERNIZATION.md`,
   Tier 3). In that change, remove a lowering `//go:build go1.NN` line only
   if nothing else depends on it.
