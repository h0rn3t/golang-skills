# Audit a Go test suite

> Sources: [Test campaign](https://github.com/Djarvur/go-ultimate/blob/dd7d5c774dd77d24c6cfd04624ffafcb62422ef4/skills/test-audit/CAMPAIGN.md), project policy
> Authority: advisory
> Last verified: 2026-12-20

Use this procedure for an explicit package, subsystem or repository audit.
Start read-only. Apply [test audit](TEST-AUDIT.md) to each candidate.

## Inventory

List test files, examples, fuzz seeds, shared fixtures and CI jobs in scope.
Record the revision, build tags, platform, services and baseline results.
Distinguish failures, skipped checks and unavailable environments.
Group by production owner. Assign a shared test once and link other consumers.
Track unreviewed cases as pending. Never claim full coverage while any remain.

## Classify by assertion

Record the test name, contract, counterexample, decision, evidence and next
action. Split table rows when they require different decisions.

| Code | Decision | Required evidence |
|---|---|---|
| R | Retain | A distinct defect this test catches |
| F | Fix | A defect that escapes the current assertion and the missing observation |
| C | Consolidate | Destination test and assertions to move before retirement |
| D | Delete candidate | Surviving evidence or proof that the contract is obsolete |

Keep uncertain cases pending. A baseline failure alone never justifies D.
For example, retain an HTTP status check alongside a domain test. Mark a
deletion check that accepts partial success F even if its name matches a
stronger test. Group true duplicates only after comparing actual assertions.

## Reconcile

Return the inventory and recommendations for a read-only request. Only edit
when authorized, with explicit permission for removals. Work one owner at a
time. Move assertions and update CI selection before retiring an old test.
Recheck the original failure against the surviving test where possible.
Rerun the same jobs and affected consumers. Report product defects separately.

Reconcile R + F + C + D + pending with the original inventory using the same
counting unit. Map each moved or removed case to surviving coverage or verified retirement. Report any
lost guarantee, changed baseline or skipped environment.
