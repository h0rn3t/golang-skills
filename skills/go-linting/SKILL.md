---
name: go-linting
description: Use when configuring Go linting, golangci-lint, static analysis, or CI checks, or choosing linters for a new project. Reviewing code belongs to go-code-review. Use for requests to run the gate.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*) Bash(bash ${CLAUDE_PLUGIN_ROOT}/hooks/go-check-receipt.sh *)
---

# Go Linting

Use the verification gate to assess Go changes.

> Compatibility: see [COMPATIBILITY.md](../go-style-core/references/COMPATIBILITY.md).
> Analyzer and linter names are checked against go1.27.2 and golangci-lint
> 2.16.0.

<!-- compact-owner -->
Use the repository gate. Otherwise check affected packages and consumers
with gofmt -l, go build, go vet, go test -race -json, go fix -diff and
golangci-lint run (use the bundled config if none exists). Inspect output
and test events. Run govulncheck and go mod tidy -diff for dependency changes
including staged files, release or request. Report omissions. Change files
and run checks in separate Bash calls. After the last edit run the hook
receipt verifier alone first if applicable. Credit only matching
hook_credit=true checks on exit zero. Then run missing checks. If a hook
blocks a call, nothing in it ran. Repeat its file change first.
<!-- /compact-go -->

## Resource Routing

- `scripts/setup-lint.sh` - Run `bash <installed-skill-dir>/scripts/setup-lint.sh [local-prefix]` in the target module to generate `.golangci.yml`, check the first lint pass or emit JSON metadata.
- `assets/golangci.yml` - Use the v2 baseline for established projects or when the gate lacks a repository config.
- `references/CONFIGURATION.md` - Read for any linter configuration, CI, or first-lint setup task.
- `references/GO-FIX.md` - Read before applying `go fix` or when a preview reports skipped fixes.
- `references/RECEIPTS.md` - Read before crediting an edit-hook receipt or writing a `pass (hook)` or `pass (receipt)` label.

## Verification Gate

> **Normative**: Complete the repository's required checks. Use these defaults
> when it has no gate.
> A question or documentation-only edit does not require a Go runtime gate.

```bash
gofmt -l .            # inspect output even on exit 0, excluding vendor/ and testdata/
go build ./...
go vet ./...          # includes stdversion, printf, lostcancel, waitgroup
go test -race -json ./...
go fix -diff <changed packages>   # preview only; exits 1 whenever it prints a hunk
golangci-lint run ./...   # no repository config: add --config <installed-skill-dir>/assets/golangci.yml
govulncheck ./...     # dependency CVEs
go mod tidy -diff     # go.mod/go.sum drift; prints the change, writes nothing
```

### Select the checks

1. Follow [local instructions](../go-style-core/SKILL.md#house-style-wins).
   Keep the requested scope and label a narrower request such as build-only.
2. Work in the target module. If the repository has no gate, start with the
   affected packages. Add consumers of shared APIs. Widen for a release.
3. If `golangci-lint config path` finds no config, pass the bundled baseline.
   Default linters omit required checks.
4. Default to `-race`. If the repository gate omits it for a concurrency change,
   run the changed packages with `-race` and the same setup.
5. Run `govulncheck` and `go mod tidy -diff` before a release, on request, or
   if the diff changes dependencies, including staged files.
   Otherwise report each as `skipped (no dependency change)`.
   Run tidy in each changed module directory. A tidy hunk is `fail`. Apply
   `go mod tidy` and rerun per [go-packages](../go-packages/references/DEPENDENCIES.md).

### Collect evidence

- If the plugin hook runs, change files, run the verifier and run the checks in
  three separate Bash calls, in that order. Follow [receipt verification](references/RECEIPTS.md)
  after the last Go edit. Credit a check only on exit zero
  and `hook_credit=true` for the exact scope. Hook output alone earns no credit.
- After `go build` passes, run the remaining checks that write no files as
  separate calls in one message. If the host cancels a call because another
  failed, run that check again.
- Preserve each exit status. Run unpiped or use `set -o pipefail`.
- Require a `--- PASS: TestX` line or an `"Action":"pass"` event with a nonempty
  `Test` field. Exit 0 also covers `[no tests to run]`, `[no test files]`,
  skipped tests, a [`TestMain` that returns before `m.Run`](../go-testing/references/INTEGRATION.md#returning-before-mrun)
  and an `Example` without `// Output:`.
- For `go fix -diff`, pass the packages in the task diff, including staged and
  untracked files. If there are none, skip the check. Never default to `./...`.
  A build or load error is `fail`. A hunk on lines the task wrote or changed is
  `fail`. Count other hunks as pre-existing and leave that code unchanged.

### Resolve failures

1. At the first unexpected failure, [preserve the diagnostic](../go-troubleshooting/SKILL.md#investigation-loop)
   before another run or edit.
2. Fix the code. Never weaken the [check](#holding-the-bar). Rerun affected
   checks. Reuse passes for unchanged code and configuration.
3. If a check fails the same way after two targeted fixes, run the
   [go-troubleshooting](../go-troubleshooting/SKILL.md) loop from the first
   diagnostic. If unresolved, report `fail` and both attempts.

### Report the result

Label each selected check `pass`, `fail`, `unavailable (reason)` or
`skipped (reason)`. Never count a missing tool or an infrastructure failure as `pass`.

- With a finding report FAIL and list missing evidence separately.
- Without a finding, missing required evidence (even a deliberate omission)
  means `INCOMPLETE`.
- Report `PASS` only when all required checks pass.

Verify the cause before you blame the environment. Unless requested, do not run
`go install` or `go get`, edit `go.mod` or switch toolchains to enable a check.

---

## Modernization: `go fix`

Before you apply `go fix`, or if a preview reports skipped fixes, read
[GO-FIX.md](references/GO-FIX.md). The preview above needs no reference.

---

## Nolint Directives

```go
return rand.N(d) //nolint:gosec // G404: retry jitter, not a secret
```

Place each directive on the finding's line. Name the linter and give a
reason. The baseline `nolintlint` check rejects a bare `//nolint`, a missing
reason or a directive with no matching finding.

For `_ = f()`, omit the directive. The `errcheck` linter accepts explicit
discards. Explain the discard on that line. An unexplained discarded error
is a [go-code-review](../go-code-review/SKILL.md) finding.

---

## Holding the Bar

> **Normative**: Fix the code that fails the check. Never weaken the check to make it pass.

Check the diff for changes that hide failures.

| Move | In the diff |
|---|---|
| Silence a checker | a new `//nolint`, `//lint:ignore`, or `#nosec`; a `.golangci.yml` edit that disables a linter, adds an exclusion, or raises a threshold |
| Make a test easier | Add a `t.Skip` or `testing.Short()` guard. Delete a test file or test function. |
| Weaken a test | Remove an assertion, `// Output:` line or table case from a test that stays. |
| Change expected output | Rewrite a `testdata/*.golden` file to match the new output. |
| Drop a check | `-race` removed from the `Makefile`, CI, or a script |
| Leave the work unfinished | `panic("not implemented")` where the behavior should be |
| Quiet the compiler | `_` on an error a changed signature now returns; `return nil, nil` or a zero value added for `missing return`; `n, _ := strconv.Atoi(s)`: the build passes and the behavior is invented |

Require a reason a reviewer can check on the line or in the report, such as a
[directive rationale](#nolint-directives) or a changed requirement for a golden
file. Without it, keep the failure and report `fail`. A tightened check needs none.
Use `pre-review.sh --new-from-rev <base>` for every row except the last
([go-code-review](../go-code-review/SKILL.md)). Read the diff for the last row
and for a removed table case, which the script does not report.

---

## Related Skills

- [go-code-review](../go-code-review/SKILL.md): linter output alongside the manual checklist.
- [go-error-handling](../go-error-handling/SKILL.md): what to do with an `errcheck` finding.
- [go-testing](../go-testing/SKILL.md): linters and tests in one CI pipeline.
