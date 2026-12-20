# Reporting and hook evidence

> Sources: project workflow, Go 1.27 standard library and linked owner guidance.
> Authority: project policy for examples and workflow.
> Last verified: 2026-12-12

Follow the host's reporting cadence. State the outcome, evidence and
material limitations. Never claim a skipped check passed. Keep routine
work inline and delegate only when authorized.

### The Edit Hook Record

When the Claude Code plugin hook runs, it records `pass`, `fail`, `skipped`
or `unavailable` for each check after a `.go` edit. It cannot block a completed edit.

- **Edited file.** Read `gofmt -l` and go-security's `check-bounds.sh` results.
- **Package.** Read the full `go vet` and `go test -short` results.
  The hook omits `-race`.
- **Package changes.** Check `go fix -diff` and `golangci-lint`.
  The hook gives counts for fixes and lint findings in other files.
  In a Git checkout, lint counts only issues new since HEAD.

Fix findings in touched code before the next step. Report pre-existing findings
in untouched code without editing it. Apply [go-linting's reuse rules](../../go-linting/SKILL.md#verification-gate)
before crediting any result. Silence provides no evidence of success.
