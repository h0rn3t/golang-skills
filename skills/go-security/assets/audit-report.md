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
findings: <n> (verified <n>, plausible <n>) · rejected <n> · hardening <n> · pending <n>
```

`NO_FINDINGS_IN_REVIEWED_SCOPE` means nothing survived in the reviewed
units; it does not mean the code is secure and is not a gate `PASS`.

## Findings

One block per root cause, ordered by severity, then priority.

### F1 — <title: the mechanism, not the CWE name>

| Field | Value |
|---|---|
| Severity | critical / high / medium / low (rank from REVIEW.md) |
| Status | verified / plausible |
| Votes | `confirm/total` (`1/1`, `2/3`), or `self-review` |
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

## Coverage Ledger

| Module | Entry / scope item | Family | Build variant | Priority | Status | Evidence or reason |
|---|---|---|---|---|---|---|
| `example.org/app` | `E1 POST /transfers` | `AUTHZ` | default | 14 | reviewed | `transfer.go:41` tenant from session |

Totals per module, family, and build variant:

| Group | reviewed | partial | blocked | pending | not-applicable | coverage |
|---|---|---|---|---|---|---|

**Known but uninventoried surfaces.** Entry points or handlers known to
exist and not mapped, with the reason.

## Rejected Candidates

| Claim | Location | Refuting control or premise |
|---|---|---|

## Hardening

| Missing layer | Location | The control already in place |
|---|---|---|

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
