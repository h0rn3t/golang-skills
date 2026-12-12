# Comparing supplied reports

> Sources: [Cloudflare security-audit-skill](https://github.com/cloudflare/security-audit-skill) (reporting and baseline concepts), project compliance policy
> Authority: Project convention for supplied Go compliance evidence
> Last verified: 2026-12-12

Decide each current status first. A prior verdict alone proves nothing about
this revision. Compare the same project, scope, ID and criterion. If a policy
changed, verify that the obligation still means the same thing. Ambiguous
matches, duplicate prior IDs and changed criteria are incomparable. A missing
row in an incomplete baseline does not prove a new requirement.

Set previous to the old status for a match, absent for a proven addition,
or incomparable when no reliable comparison exists (including no baseline).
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
