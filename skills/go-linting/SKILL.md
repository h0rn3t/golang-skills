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
including staged files, release or request. Report omissions. After the last
edit run the hook receipt verifier first if applicable. Credit only matching
hook_credit=true checks on exit zero. Run missing checks directly.
<!-- /compact-go -->

## Resource Routing

- `scripts/setup-lint.sh` - Run `bash <installed-skill-dir>/scripts/setup-lint.sh [local-prefix]` in the target module to generate `.golangci.yml`, check the first lint pass or emit JSON metadata.
- `assets/golangci.yml` - Use the v2 baseline for established projects or when the gate lacks a repository config.
- `references/CONFIGURATION.md` - Read for any linter configuration, CI, or first-lint setup task.
- `references/RECEIPTS.md` - Read before crediting an edit-hook receipt or writing a `pass (hook)` or `pass (receipt)` label.

## Verification Gate

> **Normative**: Verify the requested work with observed results. Complete the
> repository's required checks; use the defaults below when it has no gate.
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
   Keep the required scope. Label narrower requests such as build-only.
   Run documentation checks for documentation changes.
2. Work in the target module or workspace. If the repository has no gate,
   start with affected packages. Include consumers of shared APIs.
   Expand the scope for cross-package risk or release.
3. Check `golangci-lint config path`. If the repository has no config,
   specify the bundled baseline. Default linters omit required checks.
   If the user asks about lint configuration and the repository config does not
   enable `revive`, advise the user to enable it.
   Check with `golangci-lint linters | sed '/^Disabled/q' | grep -q '^revive:'`.
   Do not edit the config without a request.
4. Default to `-race`. For concurrency changes, inspect the repository gate.
   If it omits race detection, run the changed packages with `-race` and the same setup.
5. Run `govulncheck` and `go mod tidy -diff` before release, on request,
   or for dependency changes in the requested diff. Include staged changes
   and any edit to `go.mod` or `go.sum`. Otherwise report each check as
   `skipped (no dependency change)`.
   Run tidy in each changed or released module directory. Never run it once
   from a workspace root. A tidy hunk is `fail`.
   Apply `go mod tidy` and rerun per [go-packages](../go-packages/references/DEPENDENCIES.md).

### Collect evidence

- If the plugin hook runs, follow [receipt verification](references/RECEIPTS.md)
  after the latest Go edit or group of edits, before direct checks. Require exit zero and
  `hook_credit=true` for the exact scope. Hook output alone earns no credit.
  Without a verifier, run the checks directly or report them unavailable.
- After `go build` passes, run the remaining checks that write no files as
  separate calls in one message. Without parallel calls, run them in sequence.
  If the host cancels a call because another failed, run that check again.
- Preserve each exit status. Run unpiped or use `set -o pipefail`.
  Avoid `head` because it can interrupt later packages.
- Require evidence that tests ran. Look for `--- PASS: TestX` under `-v`
  or an `"Action":"pass"` event with a nonempty `Test` field under `-json`.
  Exit 0 alone cannot prove execution. Check for these cases.
  - `ok … [no tests to run]` can indicate an unmatched `-run` pattern or missing `//go:build` tag.
  - `[no test files]`, all tests calling `t.Skip`, or a
    [`TestMain` that returns before `m.Run`](../go-testing/references/INTEGRATION.md#returning-before-mrun)
    can also produce exit 0.
  - An `Example` without `// Output:` compiles but never runs.
- For `go fix -diff`, identify existing packages from the task diff.
  Include relevant staged and untracked files. Quote explicit package
  arguments (for example `go fix -diff ./internal/store`). If the list is
  empty, skip the check. Never default to the current package or `./...`.
  Exit 1 can indicate hunks. Inspect stderr and the diff.
  - A build, load or analysis error means `fail`, even with an empty diff.
  - After a clean run, any hunk on lines the task wrote or changed means `fail`.
    Otherwise report `pass`. Count other hunks as pre-existing.
    Leave unrelated code unchanged.

### Resolve failures

1. At the first unexpected failure, [preserve the diagnostic](../go-troubleshooting/SKILL.md#investigation-loop)
   before another run or edit. Investigate an unknown cause immediately.
2. Fix attributable failures in the code. Never weaken the
   [check](#holding-the-bar).
   Rerun affected checks. Reuse passes for unchanged code and configuration
   across checklist items. Repeat or broaden only for new edits, failures,
   unresolved concerns or required gates.
3. If a check fails the same way after two targeted fixes, stop patching.
   Run the [go-troubleshooting](../go-troubleshooting/SKILL.md) loop from
   the first diagnostic. If unresolved, report `fail` and both attempts.

### Report the result

Label each selected check `pass`, `fail` or `unavailable (reason)`.
Use `skipped (reason)` for explicit omissions.

- With a finding report FAIL and list missing evidence separately.
- Without a finding, missing required evidence (even a deliberate omission)
  means `INCOMPLETE`.
- Report `PASS` only when all required checks pass.

Report missing tools, unsupported toolchains and infrastructure failures.
Never count them as `pass`.
Verify the cause before attributing a gap to the environment. Error text alone
is insufficient. Unless requested, do not run `go install` or `go get`,
edit `go.mod` or switch toolchains to enable a check.

---

## Modernization: `go fix`

Use the package scope you selected for the gate.
Preview changes with `go fix -diff <packages>` before applying `go fix <packages>`.

Run `go tool fix help` to list the modernizers. Check the
[idiom card](../go-style-core/SKILL.md#current-go-idiom-card) for common changes.
See [MODERNIZATION.md](../go-code-refactor/references/MODERNIZATION.md#start-with-go-fix)
for other changes, renamed analyzers and changes that affect behavior.

Select one analyzer with `go fix -rangeint ./...` or exclude one with
`-NAME=false`. Review the diff: the analyzers apply fixes, not only
diagnostics, and a few change allocation behavior.

If two fixes overlap, `go fix -diff` shows neither. It exits 1 and prints only
`fix: N of M fixes skipped (e.g. due to conflicts)`. Even a reported
application may leave files unchanged ([compatibility notes](../go-style-core/references/COMPATIBILITY.md#patch-observations)).
Preview and apply one analyzer at a time (`go fix -diff -rangeint ./pkg`).
Confirm the write with `git diff --stat`. Build the affected packages.
Check for unused imports or variables and lost comments in rewritten loops.
Run the gate once on the final code.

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

Require a reason a reviewer can check on the line or in the report.
Examples include a [directive rationale](#nolint-directives), missing
infrastructure for a skipped test or a changed requirement for a golden file.
Without that evidence, keep the failure and report `fail`. A tightened check needs no such reason.
Use `pre-review.sh --new-from-rev <base>` for the first four rows
([go-code-review](../go-code-review/SKILL.md)). Read the diff for the last row.

---

## Related Skills

- [go-code-review](../go-code-review/SKILL.md): linter output alongside the manual checklist.
- [go-error-handling](../go-error-handling/SKILL.md): what to do with an `errcheck` finding.
- [go-testing](../go-testing/SKILL.md): linters and tests in one CI pipeline.
