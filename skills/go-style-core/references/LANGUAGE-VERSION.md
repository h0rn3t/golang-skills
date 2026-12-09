# Language Version Checks

> Sources: https://go.dev/ref/mod#go-mod-file-go; https://go.dev/doc/toolchain; https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/stdversion
> Authority: normative
> Last verified: 2026-12-09

The skills assume `go 1.27` or later in the module's `go.mod`
([COMPATIBILITY.md](COMPATIBILITY.md)). Read the directive with
`go list -m -f '{{.GoVersion}}'` from the module directory; a `go.mod` with no
`go` line counts as 1.16, and a `go.work` directive does not raise a member
module. A `toolchain` line, `GOTOOLCHAIN`, or a newer installed Go chooses the
compiler only and never makes a newer form legal.

Below the baseline, a language form fails to compile with `requires go1.NN or
later (-lang was set to go1.MM; check go.mod)`, and a newer library symbol
builds while `go vet` (`stdversion`) reports `requires go1.NN or later (module
is go1.MM)`. A file whose `//go:build` line names a lower version is checked at
that version, and the same errors follow.

Do not answer either by writing older forms. Report the directive as the
blocker and propose `go mod edit -go=1.27.0` as its own change, made only with
the user's agreement (`../../go-code-refactor/references/MODERNIZATION.md`,
Tier 3); drop a lowering `//go:build go1.NN` line in the same change when
nothing else depends on it.
