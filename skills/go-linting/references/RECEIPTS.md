# Hook Receipts

> Sources: project policy ([go-linting](../SKILL.md#verification-gate)); `hooks/go-check-receipt.sh`; `hooks/helper/receipt.go`; `hooks/go-verification-routing.sh`
> Authority: normative — when an edit-hook receipt may stand in for a gate check, and how the report labels it
> Last verified: 2026-12-25

Where the plugin's edit hook runs, it leaves one receipt per check. A receipt
can satisfy only the selected check with the same command/flags, canonical
target, config, toolchain and inputs.

## The Verifier

If the plugin hook runs and a shell is available, load go-linting.
After the latest edit or group of edits, run the latest verifier first.

`bash <plugin-dir>/hooks/go-check-receipt.sh --gate <receipt-dir> <package-dir>`

Copy the command from the edit hook or from the gate message. Both quote a path
with spaces, for example
`bash '/opt/my plugins/go/hooks/go-check-receipt.sh' --gate '/tmp/my state/run.1' '/work/my pkg'`.

Change files, verify the receipt and run the checks in separate Bash calls, in
this order. If the gate blocks a call, nothing in that call ran:

1. Repeat the file change on its own, if the call had one.
2. Run the verifier alone. A file change through Bash makes the receipt stale,
   so the verifier can credit nothing. The attempt still allows direct checks.
3. Run the checks that have no credit.

Display-only redirection and pipes (`2>&1`, `| tail`, `| head`) are allowed.
The plugin finds a check anywhere in a call: after `;` or `if`, in `$(…)`, or in
text that the call hands to a shell. Text that a call only writes or prints,
such as a script in a here-document, is not a check. It needs no verifier and
proves no result.
The verifier checks package receipts together and lists `required_direct`.
Use absolute paths and the expected cwd and argv. No plugin variable is required.
For example, select `go vet .` in `/project/pkg` with
`bash <plugin-dir>/hooks/go-check-receipt.sh <receipt-dir>/vet.json /project/pkg go vet .`.

- Require exit 0 **and `hook_credit=true`**. Credit only the reported scope.
- On batch exit 1, credit nothing. Inspect the JSON and run selected checks directly.
- If the verifier is unavailable or rejects a receipt, run the selected check
  directly or report it unavailable. State-only `valid=true` cannot grant credit.

The plugin requires a current verifier attempt before direct verification.
Repeat the attempt before verification if another Go edit intervenes. `GOLANG_SKILLS_VERIFICATION_GATE=off`
disables this workflow guard without granting credit or restricting the shell.

### OpenCode package confirmation

For grouped writes, use the last receipt directory for each affected package.
When the adapter offers `--finish`, run it separately after `--gate` if the
package baseline applies. It checks formatting, build, vet, race tests and
bundled lint. It can reuse current matching vet and lint receipts. A package
without a passing test event remains unconfirmed. Inspect the exit status
and report unresolved findings. Run the repository gate and any required
checks outside this scope separately. Do not repeat a matching successful
check until its inputs change.

## What A Receipt Never Covers

- A later edit to any input, config, dependency or build environment
  invalidates it; completion order alone never selects a receipt.
- File-only gofmt and check-bounds, and package vet, do not satisfy a wider repository gate;
  new-findings-only lint does not satisfy full lint.
- Hook tests use `-short` without `-race`. Run build, the required race check,
  broader fix/lint and applicable govulncheck whenever matching evidence is
  absent.
- A host that runs no plugin hooks (OpenCode without the adapter, a copied skill) leaves no hook
  evidence; use the normal gate there.

## Report Labels

Hook output with `reuse=unverified` is not a final pass. Without a shell,
report the hook's observed status and scope as
`observed (hook, reuse unverified)`; required gate checks lacking current
matching verification are unavailable. Silence, skipped checks and
unavailable tools are never passes.

A disclaimer does not turn `lint pass (receipt, reuse=unverified)` into an
observed-only status. Write `lint unavailable (receipt not verified)` or
`lint observed (hook, reuse unverified)`, not `lint pass`. The plugin checks
hook-sourced pass claims at Stop against the current verifier credits;
correct unsupported labels rather than repeating them.
