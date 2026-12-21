# Comparing supplied reports

> Sources: [Cloudflare security-audit-skill](https://github.com/cloudflare/security-audit-skill) (reporting and baseline concepts), project compliance policy
> Authority: Project convention for supplied Go compliance evidence
> Last verified: 2026-12-12

Assess each current obligation before you read the prior verdict.
A prior verdict is not evidence for this revision.
Match the project, scope, ID and criterion. If the policy changed,
check that the obligation still has the same meaning.

Set `previous` for each obligation.

- For a reliable match, use the old status.
- For a proven addition, use `absent`. A missing row in an incomplete
  baseline cannot establish an addition.
- For ambiguous matches, duplicate prior IDs, changed criteria or no
  reliable baseline, use `incomparable`.

Apply the first matching rule below.

| Current evidence and previous status | Change |
| --- | --- |
| Check skipped, regardless of history | not-reviewed |
| Previous incomparable | uncompared |
| Previous absent | new |
| Unknown because earlier evidence expired or belongs to another revision | stale |
| Same status | unchanged |
| unmet to met | resolved |
| met to unmet | regressed |
| Any other transition, including unknown to met | changed |

A stale artifact cannot override current direct proof. Explain stale evidence
in the reason even without a baseline. If an old ID disappears, list it with
the scope exclusions and explain removal or uncertainty. Never count it as
resolved. Keep each prior report separate when comparing several baselines.
