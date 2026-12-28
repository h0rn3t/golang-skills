# Security Audit Report Template

Copy this structure for the final answer of a deep audit
([AUDIT.md](../references/AUDIT.md)). Write it in the language the user is
writing in; the headings are placeholders. Every field that has no value says
`unknown` or `none`, never a zero that was not measured. Redact credentials,
personal data, and production values in every quoted line.

---

## Summary

```text
result: FINDINGS | NO_FINDINGS_IN_REVIEWED_SCOPE
completion: COMPLETE | INCOMPLETE
scope: <repository | workspace | module | package | diff> <paths or base..head>
snapshot: <revision>, dirty: <true|false>, workdir: <path>, modules: <list>
mode: <quick | full | deep>
execution: delegation <independent-contexts | self-review>, models <list or unknown>
coverage: <reviewed>/<denominator> = <percent | null>
findings: <n> (verified <n>, plausible <n>) · rejected <n> · not reachable <n> · hardening <n> · pending <n>
attack paths: <n | not analyzed (<reason>)>
store: <path outside the audited tree | not used (<reason>)>
baseline: <previous run compared with | none> · new <n> · existing <n> · fixed <n> · regressed <n> · accepted risk <n> · not rechecked <n>
```

`completion` is `COMPLETE` only by AUDIT.md's rule; with a run store,
`coverage` and `completion` are copied from its `status` output.

`NO_FINDINGS_IN_REVIEWED_SCOPE` means nothing survived in the reviewed
units; it does not mean the code is secure and is not a gate `PASS`.

## Findings

One block per root cause, ordered by severity, then priority.

### F1 — <title: the mechanism, not the CWE name>

| Field | Value |
|---|---|
| Fingerprint | 16 hex digits from the store script; `F1` is only this report's label |
| Baseline state | `NEW` / `EXISTING` / `REGRESSED` / `ACCEPTED_RISK` (with the user's reason and date), or `none` without a baseline |
| Severity | critical / high / medium / low (rank from REVIEW.md) |
| Status | verified / plausible |
| Votes | `confirm/total` (`1/1`, `2/3`), or `self-review`; the agent and model of each vote; a resolve vote on its own line |
| Evidence level | source / instrumented-static / local-test |
| Family, CWE | `AUTHZ`, CWE-639 (or `unknown`) |
| Location | `module` · `pkg.Symbol` · `file.go:NN` |
| Caller role | who acts and what they can already do |
| Preconditions | what must hold for the effect |
| Affected resource | whose data or state is reached |
| Violated control | the check that is missing or bypassed |
| Existing controls | controls on the path that were considered, with anchors |
| Origin (diff audit) | introduced / pre-existing / undetermined |

**Trace**

1. Entry `E3` — `file.go:NN` `Handler` — input `<field>` from `<source>`
2. Control — `file.go:NN` — what it checks and what it does not
3. Sink — `file.go:NN` — the sensitive operation

**Impact.** What the lower-trust caller gains, in one or two sentences.

**Validation.** Method (`independent-contexts` / `self-review`), each
vote with its reason, the counterexamples looked for and why they fail, the test command and its
observed result or `not run (<reason>)`, and any fact still unresolved.

**Variants.** Every other entry or location with the same root cause.

**Remediation.** The fix at the boundary, as a recommendation.

**Regression test intent.** The allowed and denied cases that would fail
before the fix and pass after it.

## Attack Paths

One block per combination that crosses a boundary none of its parts crosses
alone; `none found` or `not analyzed (<reason>)` otherwise.

### AP1 — <title: the boundary crossed>

| Field | Value |
|---|---|
| Severity | its own rank; it never raises the rank of a part |
| Status | verified / plausible, decided by the same votes as a finding |
| Votes | `confirm/total` |
| Parts | the fingerprint of each finding or hardening item it combines |
| Boundary | within one service / between services / through a service account |

**Trace.** Each step with its anchor: what the previous step's effect gives
the next one.

**Unresolved.** The fact that keeps it `plausible`, if any.

## Compared With The Baseline

Only when a previous audit was given; the states are the store script's.

| Fingerprint | State | Title | Note |
|---|---|---|---|
| `96b48ea85997c54c` | FIXED | <title in the previous audit> | every ledger row for its place is `reviewed` in this audit, or `fixed earlier, not rechecked` |
| `0c1d2e3f4a5b6c7d` | NOT_RECHECKED | <title> | the rows left open, so absence here says nothing |

A finding that is merely absent is `NOT_RECHECKED`, never `FIXED`. An entry the
baseline already calls `FIXED` keeps that state; its note says whether this
audit reviewed its place. An `ACCEPTED_RISK` entry confirmed again stays in
Findings with its severity. If it is absent after a full review of its place, it
is `FIXED`. If its place was not fully reviewed, it stays `ACCEPTED_RISK` and
its note says so. Only the user accepts a risk.

## Coverage Ledger

| Module | Entry / scope item | Family | Build variant | Priority | Status | Evidence or reason |
|---|---|---|---|---|---|---|
| `example.org/app` | `E1 POST /transfers` | `AUTHZ` | default | 14 | reviewed | `transfer.go:41` tenant from session |

Totals per module, family, and build variant:

| Group | reviewed | partial | blocked | pending | not-applicable | coverage |
|---|---|---|---|---|---|---|

**Known but uninventoried surfaces.** Entry points or handlers known to
exist and not mapped, with the reason.

**Coverage review.** Who checked the inventory (`independent-contexts` /
`self-review`), what it added, and whether it is closed.

## Rejected Candidates

| Claim | Status | Location | Refuting control, false premise or build exclusion |
|---|---|---|---|

Status is `rejected` or `not-reachable`.

## Hardening

| Fingerprint | Missing layer | Location | The control already in place |
|---|---|---|---|

## Tool Runs

| Tool | Version | Command (redacted) | Workdir | Exit | Result or limitation |
|---|---|---|---|---|---|

A row exists only for a command that actually ran; a tool that did not run
goes under Limitations.

## Limitations

- Tools unavailable or not run, and what they would have covered.
- Build variants, packages, or modules not examined.
- Facts outside the repository that a finding depends on.
- Budget exhaustion: the tasks left `pending`.
