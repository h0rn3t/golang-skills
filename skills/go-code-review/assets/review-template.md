# Code Review: [PR Title]

Keep the prose short: the findings carry the information, and a paragraph
restating them is noise. No section is padded to look complete — an empty
severity is one line saying it is empty, and a severity the request filtered
out is one line counting its findings.

## Summary
Findings: N (Must Fix X, Should Fix Y, Nits Z) this round. Use
`Nothing to fix.` when N is 0 and no earlier blocker remains open or unverified.
Prior blockers: [finding ID or file:line, fixed | open | unverified | pre-existing, evidence].
Include this line when rechecking prior blockers, including ones on unchanged
code. State what evidence is missing for an unverified blocker.
Reviewed scope: [modules, programs and shared packages inspected within the request].
Limit the verdict to that scope.
[Goal and any unmet or unverified acceptance criteria, with evidence]
Needs a human: [changed CI workflows, auth, payment, release or installer
paths] — omit the line when the diff touches none; a review covers these but
does not stand in for a person's approval.
Net lines: +A / -B. Growth the change did not need is a finding below, not a footnote.
Verdict: approve | request changes. Request changes while a Must Fix the
change introduced or worsened stands, or a prior blocker is open or
unverified. A Must Fix with undetermined origin blocks until the base
comparison shows it is pre-existing or the defect is fixed.

## Findings

For inline snippets without locations, cite the hunk or symbol.
Every finding carries how it was established: `verified` names the run that
proved it, `plausible` admits it was only read. Mark a finding `pre-existing`
after its location when it was present on the base and the change did not
worsen it. Give the comparison evidence. It keeps its severity and
does not block the verdict. With inconclusive evidence use
`origin undetermined` and state what is missing.
Findings are numbered once across all severities, so the author can answer
"fix 2 and 5"; the count does not restart under a heading.

### Must Fix
1. [file:line] Description of critical issue
   Evidence: verified (how) | plausible (not proven)
   Fix: the concrete action

### Should Fix
2. [file:line] Description of recommended improvement
   Evidence: verified (how) | plausible (not proven)
   Fix: the concrete action
3. [file:line] delete: | reuse: | yagni: | stdlib: | dep: | shrink: what can stop existing
   Fix: the shorter form

### Nits
4. [file:line] Description of minor suggestion

## Verification Claims
Only for claims the author made. For each, give the claim, supporting or
contradictory evidence at the reviewed revision, and any gap. Distinguish
author or CI results from checks run during this review.

## Automated Checks
Use [go-linting](../../go-linting/SKILL.md#verification-gate) per module.
Separate own runs from supplied results. Give pass, fail, `skipped (reason)`
for deliberate omissions or `unavailable (reason)` for missing evidence.
PASS requires all required checks to pass. A required omission leaves
INCOMPLETE. A violation means FAIL even with missing evidence. List both.

## Not Reviewed
List each remaining in-scope module, program, package or check and its reason
(e.g. time limit, missing access or external contract).
