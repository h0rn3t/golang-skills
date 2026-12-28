# Fixing Audit Findings

> Sources: [AUDIT.md](AUDIT.md) (the audit is read-only); [VALIDATION.md](VALIDATION.md) (decision rule, re-validation); [ORCHESTRATION.md](ORCHESTRATION.md) (agents, run store, baseline); [go-code](../../go-code/SKILL.md) (the routing and the gate every Go edit follows); [go-testing](../../go-testing/SKILL.md); [go-linting](../../go-linting/SKILL.md#verification-gate); Anthropic Claude Security README (fixes proposed apart from the scan and verified again); project policy
> Authority: advisory; project policy for this plugin's remediation agents
> Last verified: 2026-12-10

Keep the audit read-only. Fix findings only with separate authorization.
Prove each fix and have someone independent of the author check it.
Use this workflow for remediation and for judging audit quality.

## Contents

- [A separate request](#a-separate-request)
- [What may be fixed](#what-may-be-fixed)
- [Who does what](#who-does-what)
- [One finding, in order](#one-finding-in-order)
- [The isolated copy](#the-isolated-copy)
- [The fix](#the-fix)
- [Re-validation](#re-validation)
- [States](#states)
- [The remediation report](#the-remediation-report)
- [Judging the work](#judging-the-work)
- [One context](#one-context)

---

## A separate request

Begin remediation only after the user reads the report, requests fixes
and identifies the findings. An audit request never starts remediation.
For "audit this and tell me what to fix," stop after reporting the findings and remediation intent. Leave files
unchanged.

Before the first edit, add a `remediation` record with `state: permitted`.
Include the authorized fingerprints, who granted permission and the date.

```bash
bash <installed-skill-dir>/scripts/audit-store.sh add --store "$STORE" --kind remediation permission.json
```

Fix only authorized fingerprints. If the user selects two of five findings,
keep the other three unchanged in the report. If there is no run store,
use the user's message naming the findings as permission. Quote that
message in the remediation report.

## What may be fixed

- Findings whose status is `verified` or `plausible` after the decision
  rule. "Fix everything in the report" means these.
- A `hardening` item only when the user names it. It crossed no boundary;
  adding the layer is a design decision, not a repair.
- Never a `pending`, `rejected`, or `not-reachable` candidate. A user who
  wants one fixed is disagreeing with the audit: that candidate goes back to
  validation first.

## Who does what

| Step | Agent | Without it |
|---|---|---|
| The test that shows the effect, before and after | `go-security-test-engineer`, in an isolated copy | the remediating context writes it first, before the fix |
| The fix | `go-security-remediator`, in the target tree, by permission | the session the user asked |
| The check of the fix | `go-security-validator`, with the diff and the claim | a context that did not write the fix; else `self-review` |
| The review of the audit and of this report | `go-security-judge` | the coordinator rereads the store |

The session the user asked coordinates, as in an audit. The remediator and the test
engineer write Go. The plugin's routing gate and edit
hook apply to both.

## One finding, in order

1. **Test before.** Write the [validation test](REVIEW.md#validate-the-effect) with synthetic records.
   Exercise both the allowed and denied cases through the entry point. Check the
   protected state or returned data. A status code alone is insufficient. Run it
   against the unfixed code. It must
   fail on the denied case — that failure is the finding, shown.
2. **If it passes, stop.** A test that does not reproduce the effect means
   the finding or the test is wrong. The finding is not fixed in this pass:
   it returns to validation with that fact, and its state is `not-fixed`.
3. **Fix** the root cause, as [The fix](#the-fix) bounds it.
4. **Test after.** Apply the fix's diff to the isolated copy. There the same
   test passes, and the package's own tests still pass.
5. **Gate.** The verification gate
   [go-linting](../../go-linting/SKILL.md#verification-gate) owns, at the
   scope of the changed packages.
6. **[Re-validation](#re-validation)** by a context that did not write the
   fix.
7. **State** the result, by [States](#states).

Each run is stored as a `test-run` with its phase (`before` or `after`), the
command, and what it showed. If the user has not permitted execution, mark both runs
`ran: false` and give the
reason. Provide the tests as text and explain their intent. Never claim
verification or report a result you did not observe.

## The isolated copy

Write and run security tests in a temporary copy outside the user's tree. Use a
`git worktree` only on request. A worktree adds repository metadata. A copy leaves
the repository unchanged. The copy holds synthetic data only — no production value,
credential, or personal record is ever copied into a test.

A test moves into the target tree, beside the fix, only when the user
accepts the changes. Until then the target tree contains the fix and nothing
else of this workflow. This overrides go-code's rule to keep new tests in the
final diff.

## The fix

- **Fix the root cause.** List every variant in the finding.
  Fix the problem where all affected paths meet. If any variant remains open, list it in the report.
  Explain why it remains open. A guard in one handler leaves the problem unresolved if the batch route bypasses it.
- **Keep the diff focused.** Include only changes that the security fix requires.
  Skip unrelated renaming, formatting, modernization, and cleanup.
- **Contracts hold.** Exported signatures, wire formats, status codes for
  the allowed case, and error text a caller matches stay as they are. When
  the root cause cannot be removed without changing one — an exported
  function must take a tenant it did not take — stop and ask. That finding's
  state is `needs-decision` until the user answers.
- **Through the Go workflow.** The remediator loads and follows `go-code`,
  `go-security`, and `go-testing`. Load
  owner skills before the first edit. Check security at the changed boundary. Run
  the gate at the end.
- **No commit, push, or pull request** unless the user asks for one.

## Re-validation

The check of a fix is a vote by [VALIDATION.md](VALIDATION.md)'s procedure,
with the claim turned around: *the effect is still reachable*. The validator
gets the original claim and the diff. It does not get the remediator's
explanation of why the fix works — that is the thing being tested.

Recheck every route to the effect. If a batch route remains open after a handler
fix, keep the finding open. Name the remaining entry in the report. A `confirm` on the turned claim,
or an `unresolved`, keeps the finding open.

## States

| State | Meaning |
|---|---|
| `permitted` | The user's permission to fix the listed fingerprints, recorded before any edit |
| `fixed` | The test before showed the effect, the test after passes, the gate is clean, and re-validation did not find the effect |
| `not-fixed` | Any of those did not hold; the record says which |
| `needs-decision` | The fix needs a contract change or a choice only the user can make |

`fixed` here is this workflow's claim. The next audit that takes this run as
its baseline classifies the finding `FIXED` only after reviewing the place
itself ([ORCHESTRATION.md](ORCHESTRATION.md#fingerprints-and-baseline)).

## The remediation report

One block per finding the permission named:

| Field | Value |
|---|---|
| Fingerprint | and the title from the audit report |
| State | `fixed` / `not-fixed` / `needs-decision` |
| Files changed | each path; `none` when nothing was changed |
| Test before | the command and what it showed, or `not run (<reason>)` |
| Test after | the command and what it showed, or `not run (<reason>)` |
| Gate | each selected check with its result, as go-linting reports them |
| Re-validation | the vote, who cast it, and the entries it walked |
| Left open | variants or entries not covered, with the reason |

Findings the permission did not name are listed last, unchanged.

## Judging the work

A judge reviews the audit, not the code: whether the report's claims are
backed by what the run recorded. It runs after the audit report in `full`
and `deep`, and again after a remediation report. It reads the report and
the store and returns `review-request` records, each addressed to one thing:

| Kind | The judge asks when |
|---|---|
| `inventory` | An entry the report or a trace mentions is not in the map |
| `evidence` | A finding's status claims more than its evidence level and votes support |
| `coverage` | A ledger row is `reviewed` with no anchor, or the report's coverage differs from the store's |
| `phase` | A phase the mode requires left no record: no coverage review, no vote on a candidate, no attack-path pass |
| `conflict` | Two records disagree and no resolve vote settled it |
| `severity` | A rank is above what its confirming votes allow, or a path raised the rank of a part |
| `tool-run` | The report cites a tool result that has no `tool-run` record |
| `remediation` | A fix is called `fixed` without a test before, a test after, a gate, or a re-validation |

A judge changes nothing: no status, no rank, no record but its requests. The
coordinator addresses each issue. Reopen the ledger row, run the missing vote,
withdraw the claim, or repeat the tool run as appropriate. If a status is in
question, apply the decision rule again. A request is stored again with
`closed: true` once acted on, and the report lists the ones still open.
Disagreeing with a `plausible` is a request with a reason, never a new
status.

## One context

Without agents, use one context. Run the test before the fix. Apply the fix, rerun
the test, then run the gate. With the diff in hand, review every route to the
effect again. Mark this step `self-review`. The
judge's questions become a final pass over the report against the store.
Independence is weaker, and the report says so; the order and the proof are
the same.
