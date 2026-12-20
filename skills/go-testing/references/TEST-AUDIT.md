# Audit overlapping tests

> Sources: [Test audit](https://github.com/Djarvur/go-ultimate/blob/dd7d5c774dd77d24c6cfd04624ffafcb62422ef4/skills/test-audit/references/audit.md), project policy
> Authority: advisory
> Last verified: 2026-12-20

Start read-only. Group cases by observable behavior. For each candidate,
record its name, entry point, plausible defect and failing assertion.
Trace callers, fixtures, build tags and CI jobs. Check history for the
regression that led to the test. Look for production hooks used only by tests
and check public consumers before proposing removal.

## Same input, different risks

| Invalid order reaches | Defect caught | Decision |
|---|---|---|
| Domain validator | Accepts a negative quantity | Keep the boundary case |
| Service mock | Returns the rejection supplied by the mock | Check whether the service adds a guarantee |
| HTTP endpoint | Maps the rejection to 500 instead of 422 | Keep the transport check |
| Database integration | Writes an order despite rejection | Keep the persistence check |

A service case that also proves no payment was initiated protects a distinct
effect. Keep it even if every layer returns the same error.

## Check assertions

Read the assertion independently of the test name. Try two counterexamples.

- **Vacuous**. Skip the operation. A loop checking every returned row passes
  on zero rows. For a known nonempty fixture, prove the expected rows exist.
  For a deletion, first establish that the target exists.
- **Weak**. Perform only part of the operation. A smaller count passes after
  deleting one of three targets. Check every target is gone and an unrelated
  record survives. Compare exact membership and multiplicity when promised.
  Assert order only when the contract guarantees it.

For a rejection, make earlier guards pass. Check the intended error and the
absence of forbidden side effects. Pair with a valid control that reaches
the effect. If a mock supplies the asserted result, identify what production
behavior the test can still detect. Repair misleading names and assertions
only within authorized scope. For a suite, use the [campaign](TEST-AUDIT-CAMPAIGN.md).

## Before removal

Only remove tests when explicitly authorized. Document one of these reasons.

- For duplication, name the surviving test and show how it catches the same
  defect in the relevant CI job. When feasible, run both against a known
  regression and confirm the intended failure.
- For a retired contract, cite the approved retirement and verify no supported
  consumer, version or rollback path still relies on it. No replacement
  test is required for that obsolete behavior.

If evidence is missing, retain the case and report the gap. Preserve independent
platform, protocol and migration checks, even if slow. A failing baseline
requires investigation.

After an authorized consolidation, run affected packages and consumers with
the original tags and fixtures. Report what still catches each regression,
which checks ran and which were skipped. Do not target a deletion count.
