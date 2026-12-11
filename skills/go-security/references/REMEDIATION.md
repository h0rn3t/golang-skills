# Fixing Audit Findings

> Sources: [AUDIT.md](AUDIT.md) (the audit is read-only); [VALIDATION.md](VALIDATION.md) (decision rule, re-validation); [ORCHESTRATION.md](ORCHESTRATION.md) (agents, run store, baseline); [go-code](../../go-code/SKILL.md) (the routing and the gate every Go edit follows); [go-testing](../../go-testing/SKILL.md); [go-linting](../../go-linting/SKILL.md#verification-gate); Anthropic Claude Security README (fixes proposed apart from the scan and verified again); project policy
> Authority: advisory; project policy for this plugin's remediation agents
> Last verified: 2026-12-10

An audit changes nothing, and asking for one is not asking for changes.
Fixing what it found is a second piece of work with its own permission, its
own proof, and its own check by someone who did not write the fix — because
a security fix written in a hurry is where the next finding comes from. This
file is that workflow, and the review of the audit's own quality that a
judge runs.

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

Remediation starts only when the user, after reading the audit report, asks
for fixes and says which findings. An audit never continues into it:
"audit this and tell me what to fix" ends with the report and its
remediation intent, and no file changed.

The permission is recorded before the first edit, as a `remediation` record
with `state: permitted`, the fingerprints the user named, who granted it,
and the date:

```bash
bash <installed-skill-dir>/scripts/audit-store.sh add --store "$STORE" --kind remediation permission.json
```

A fingerprint that is not in a permission record is not fixed. A permission
for two findings of five changes code for those two; the other three stay in
the report as they were. Without a run store, the user's message that names
the findings is the permission, and the remediation report quotes it.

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

The session the user asked coordinates, as in an audit. The remediator and
the test engineer write Go, so the plugin's routing gate and edit hook apply
to them like to any session that edits Go.

## One finding, in order

1. **Test before.** Write the test [REVIEW.md](REVIEW.md#validate-the-effect)
   describes, on synthetic records: the allowed case and the denied case
   through the entry point, checking the protected state or the returned
   data, not only a status code. Run it against the unfixed code. It must
   fail on the denied case — that failure is the finding, shown.
2. **If it passes, stop.** A test that does not reproduce the effect means
   the finding or the test is wrong. The finding is not fixed in this pass:
   it returns to validation with that fact, and its state is `not-fixed`.
3. **Fix** the root cause, as [The fix](#the-fix) bounds it.
4. **Test after.** The same test passes; the package's own tests still pass.
5. **Gate.** The verification gate
   [go-linting](../../go-linting/SKILL.md#verification-gate) owns, at the
   scope of the changed packages.
6. **[Re-validation](#re-validation)** by a context that did not write the
   fix.
7. **State** the result, by [States](#states).

Each run is stored as a `test-run` with its phase (`before` or `after`), the
command, and what it showed. When the user has not permitted running code,
both runs are `ran: false` with the reason, the tests are delivered as text
with their intent, and no fix is called verified — a result that did not
happen is never reported.

## The isolated copy

Security tests are written and run away from the user's tree: a temporary
copy of the repository outside it, or a `git worktree` when the user asks
for one (a worktree adds an entry to the repository's own metadata; a copy
changes nothing). The copy holds synthetic data only — no production value,
credential, or personal record is ever copied into a test.

A test moves into the target tree, beside the fix, only when the user
accepts the changes. Until then the target tree contains the fix and nothing
else of this workflow.

## The fix

- **The root cause and every variant.** The finding lists its variants: the
  fix lands where all of them route through, or the report names each one
  left open and why. A guard in the one handler the trace started at, with
  the batch route untouched, is not a fix.
- **Nothing else.** No renaming, reformatting, modernization, or cleanup of
  neighboring code rides along. A reviewer of a security fix must be able to
  read the whole diff as the fix.
- **Contracts hold.** Exported signatures, wire formats, status codes for
  the allowed case, and error text a caller matches stay as they are. When
  the root cause cannot be removed without changing one — an exported
  function must take a tenant it did not take — stop and ask. That finding's
  state is `needs-decision` until the user answers.
- **Through the Go workflow.** The remediator loads `go-code`,
  `go-security`, and `go-testing` and follows them: owner skills before the
  first edit, the security check on the changed boundary, the gate at the
  end.
- **No commit, push, or pull request** unless the user asks for one.

## Re-validation

The check of a fix is a vote by [VALIDATION.md](VALIDATION.md)'s procedure,
with the claim turned around: *the effect is still reachable*. The validator
gets the original claim and the diff. It does not get the remediator's
explanation of why the fix works — that is the thing being tested.

It walks every door to the effect again, not only the one the diff touches:
a fixed handler beside an open batch route leaves the finding open, and the
report names the entry that is still open. A `confirm` on the turned claim,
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
coordinator acts on each one — reopens the ledger row, runs the missing
vote, withdraws the claim or repeats the tool run — and applies the decision
rule again where a status is in question. A request is stored again with
`closed: true` once acted on, and the report lists the ones still open.
Disagreeing with a `plausible` is a request with a reason, never a new
status.

## One context

A host without agents does the same steps in order in one context: the test
before the fix, the fix, the test after, the gate, then a second read of
every door to the effect with the diff in hand, marked `self-review`. The
judge's questions become a final pass over the report against the store.
Independence is weaker, and the report says so; the order and the proof are
the same.
