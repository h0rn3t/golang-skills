# Reporting and hook evidence

> Sources: project workflow, Go 1.27 standard library and linked owner guidance.
> Authority: project policy for examples and workflow.
> Last verified: 2026-12-12

Follow the host's reporting cadence. State the outcome, evidence and
material limitations. Never claim a skipped check passed. Keep routine
work inline and delegate only when authorized.

### The Edit Hook Record

Where the Claude Code plugin hook runs, it checks each edit of a `.go` file
and records `pass`, `fail`, `skipped` or `unavailable` per check; it never blocks
an edit that already happened. It runs `gofmt -l` and go-security's `check-bounds.sh` on
the file and `go vet`, `go fix -diff`, `go test -short` (no `-race`), and
`golangci-lint` on the file's package: vet and test output covers the whole
package, fix hunks and lint findings in other files of the package arrive as a
count, and in a git checkout lint counts only issues new since HEAD.
A finding in code the diff touched is fixed before the next step, not reported
around; one in code the diff did not touch is pre-existing: report it, do not
fix it. Reusing its results is
[go-linting](../../go-linting/SKILL.md#verification-gate)'s rule; silence is
never pass.
