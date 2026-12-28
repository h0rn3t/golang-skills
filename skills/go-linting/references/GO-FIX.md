# Apply go fix

> Sources: `go help fix`; `go tool fix help`
> Authority: advisory for applying fixes; the preview belongs to the [gate](../SKILL.md#verification-gate)
> Last verified: 2026-12-24

Use the package scope you selected for the gate.
Preview changes with `go fix -diff <packages>` before applying `go fix <packages>`.

Run `go tool fix help` to list the modernizers. Check the
[standard replacements](../../go-code-refactor/references/OVER-ENGINEERING.md#reach-for-what-go-ships) for common changes.
See [MODERNIZATION.md](../../go-code-refactor/references/MODERNIZATION.md#start-with-go-fix)
for other changes, renamed analyzers and changes that affect behavior.

Select one analyzer with `go fix -rangeint ./...` or exclude one with
`-NAME=false`. Review the diff: the analyzers apply fixes, not only
diagnostics, and a few change allocation behavior.

If two fixes overlap, `go fix -diff` shows neither. It exits 1 and prints only
`fix: N of M fixes skipped (e.g. due to conflicts)`. Even a reported
application may leave files unchanged ([compatibility notes](../../go-style-core/references/COMPATIBILITY.md#patch-observations)).
Preview and apply one analyzer at a time (`go fix -diff -rangeint ./pkg`).
Confirm the write with `git diff --stat`. Build the affected packages.
Check for unused imports or variables and lost comments in rewritten loops.
Run the gate once on the final code.
