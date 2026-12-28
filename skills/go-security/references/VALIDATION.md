# Validating Audit Candidates

> Sources: [AUDIT.md](AUDIT.md) (phases, ledger, families); [REVIEW.md](REVIEW.md) (evidence markers, ranks); Anthropic Claude Security README and [scan verifier](https://github.com/anthropics/claude-plugins-official/blob/795e7de78ce245afe553d299be32b3eac3e741f0/plugins/claude-security/agents/scan-verifier.md) (refutation, build inclusion, validation focus, severity capped by confirmers); CWE
> Authority: advisory; the evidence markers and ranks stay normative in [REVIEW.md](REVIEW.md)
> Last verified: 2026-12-10

During validation in a deep audit ([AUDIT.md](AUDIT.md)), assign each
vote to a context independent of discovery. Start by trying to disprove
the claim. Use this file for votes, candidate statuses, the decision rule
and fingerprint vocabulary.

## Contents

- [The task a validator gets](#the-task-a-validator-gets)
- [Procedure](#procedure)
- [Focus](#focus)
- [Candidate statuses](#candidate-statuses)
- [Evidence level](#evidence-level)
- [Decision rule](#decision-rule)
- [Resolving a conflict](#resolving-a-conflict)
- [How a validation ran](#how-a-validation-ran)
- [Fingerprint vocabulary](#fingerprint-vocabulary)

---

## The task a validator gets

For each candidate, give the validator the claim and location,
audit scope, snapshot and assigned [focus](#focus). Exclude the
discoverer's status and severity. Exclude other votes. As validator,
ignore and report any such information in the prompt.

Return exactly one vote for the assigned claim.

- `confirm` — Include the reconstructed path and a critical-to-low rank
  from [REVIEW.md](REVIEW.md).
- `refute` — Identify the decisive control or false premise. Supply
  file:line and symbol. Without this anchor the vote is invalid.
- `unresolved` — Name the fact you could not settle.

Report a different defect only as a note to the coordinator.
Never turn it into a vote or candidate.

## Procedure

1. Identify a supported build or execution variant in scope that includes the
   path. Cite the relevant build tags, platform file suffixes, `GOOS`/`GOARCH`,
   cgo settings, command or library entry point, or build, packaging or CI
   configuration. Include test or tooling paths when the audit scope covers
   them. If every applicable variant excludes the path, vote `refute` and
   cite what excludes it. If inclusion is unknown, vote `unresolved` and
   name the missing fact.
   Record unknown facts about the actual deployment separately as preconditions.
2. Rebuild *entry → control → effect* yourself: the caller role, the
   preconditions, the target resource, and whose resource it is.
3. Look for the counterexample: sanitization, an authorization check, a transaction
   or conditional write. Also check for a type that cannot carry the input, a
   framework default, or a deployment assumption. Read the registered
   middleware chain. When a permission refusal blocks a decisive check, vote
   `unresolved` and record the file and the missing fact.
4. If you have shell permission and isolation, write the [local
   test](REVIEW.md#validate-the-effect) with dummy records. Compare an allowed
   case with a denied case. Check protected state or returned data in addition to
   the status code. Without one, write the
   regression-test intent instead; never report a result that did not run.

## Focus

| Focus | The vote checks first | Used by |
|---|---|---|
| `reachability` | Who can reach the operation | one of three votes in `deep` |
| `impact` | What that caller gains | one of three votes in `deep` |
| `controls` | Whether a safeguard stops the effect | one of three votes in `deep` |
| `resolve` | Whether one cited path passes through one cited control | [a conflict](#resolving-a-conflict) |
| `inventory` | Which registrations the map lacks | the coverage review in [ORCHESTRATION.md](ORCHESTRATION.md#coverage-review) |

Assign each of the three independent votes in `deep` a different one of the
first three. Every validator still checks build inclusion and the full path
before voting. A single vote in `quick`, `full`, or `self-review` has no
focus and covers all three areas.

## Candidate statuses

| Status | Meaning |
|---|---|
| `verified` | As [REVIEW.md](REVIEW.md) defines it: a local test you ran shows the effect |
| `plausible` | As [REVIEW.md](REVIEW.md) defines it: grounded in source, with a named condition still unverified |
| `rejected` | Refuted by a cited control or a wrong premise |
| `not-reachable` | No path from an input within the stated build model and scope |
| `hardening` | A missing layer behind a working one; no boundary crossed |
| `pending` | Validation not finished; never published as verified or rejected |

A discovery task returns candidates with no status at all; `pending` is what
the coordinator records until the rule below has run. The status is not the
severity: rank with [REVIEW.md](REVIEW.md)'s critical to low table, and keep
a CVSS score out unless a justified vector exists.

## Evidence level

`evidence_level` records how strong the proof is, apart from the status:

| Level | The proof |
|---|---|
| `source` | Read in code |
| `instrumented-static` | Backed by a type-aware tool such as gopls or a call graph |
| `local-test` | A test that ran |

A source-only path stays `plausible` however convincing it reads.

## Decision rule

The coordinator decides the status from the votes by this rule, not by its
own reading of the case:

1. **Check every `refute`.** The coordinator opens the cited anchor. A
   citation that does not hold there counts as `unresolved`.
2. **A conflict goes to a `resolve` vote.** Check for a `refute` that held in step 1
   and a `confirm` whose path bypasses the
   cited control. This conflict can involve another route, another build variant,
   or a batch operation with the same effect. Keep the candidate `pending` until
   [the resolve vote](#resolving-a-conflict)
   returns. If the control covers the path, mark the candidate `rejected`.
   Otherwise remove that `refute` from the count if the control lies off the path.
   For an `unresolved` vote, mark the candidate `plausible`, cap its rank at
   `medium`, and name the conflict.
3. **A `refute` that held, with no conflict,** makes the candidate
   `rejected`, with two exceptions. Use `not-reachable` when it cites build or
   scope exclusion. Use `hardening` when it cites a working control and
   `missing_control` names another layer behind that control. Add the
   [vocabulary fields](#fingerprint-vocabulary) to a `hardening` candidate.
   The store computes its fingerprint.
4. **Enough confirmations** require one vote in `quick` and `full` or 2 of 3 in
   `deep`. Keep the candidate `plausible`, or `verified` when a local test ran. Its
   rank is the lowest rank among the confirming votes.
5. **Otherwise**, with no refutation, the candidate stays `plausible`,
   ranked no higher than `medium`, with the unresolved facts named. An
   unresolved vote never becomes a rejection.

The same rule decides an attack path and the re-validation of a fix. The
report gives each finding its votes as `confirm/total` (`1/1`, `2/3`), and a
resolve vote on its own line.

## Resolving a conflict

A resolve vote answers one question: does the path the `confirm` traced pass
through the control the `refute` cited? Its task carries the claim and both
anchors — the control, and the alternative path — and neither vote's verdict,
rank, or reasoning. Return `confirm` if the path reaches the effect without passing the control. If
the control lies on the path, return `refute` with the anchor where the path
enters it. Otherwise return `unresolved`.

The resolve vote runs in a context that cast none of the earlier votes.
Where the host cannot start one, the coordinator answers the question itself,
marks the decision `self-review`, and ranks the candidate no higher than
`medium`.

## How a validation ran

Record the validation method. Use `independent-contexts` for a separate context
that saw only the claim. Use `self-review` when the same context found the
candidate. For self-review, step 4 requires only one vote. Record the agent and the model behind
each vote, or `unknown`. Use `multi-model` only if different models voted on the
same candidate. Multiple
contexts with one model do not qualify. The label says nothing about providers.

## Fingerprint vocabulary

A finding's fingerprint is computed from five fields
(the store script in [ORCHESTRATION.md](ORCHESTRATION.md#the-run-store)
computes it). Two audits agree only when they name the mechanism and the
control the same way, so both come from the lists below, lower-case and
hyphenated. If no value fits, add one in the same format. Use a noun for the mechanism or
control. Never name the fix. List the new value in the report's limitations so the
next audit can reuse it.

| Field | Value |
|---|---|
| `module` | The module path from `go.mod` |
| `affected_symbol` | `pkg.Func` or `pkg.(*Type).Method` where the control is missing, not the line |
| `vulnerability_mechanism` | One value from the family's row below |
| `violated_control` | One value from the control list below |
| `protected_resource` | The singular noun for what is reached: `payout`, `invoice`, `tenant-config` |

| Family | `vulnerability_mechanism` |
|---|---|
| `AUTHN` | `missing-authentication`, `weak-credential-check`, `signature-not-verified`, `session-not-revoked`, `token-claims-not-checked` |
| `AUTHZ` | `missing-object-authorization`, `missing-function-authorization`, `tenant-from-client`, `cross-tenant-cache`, `excessive-service-privilege` |
| `INJECT` | `sql-injection`, `command-injection`, `template-injection`, `xss`, `path-traversal`, `ssrf`, `open-redirect`, `unsafe-upload` |
| `SECRETS` | `hardcoded-secret`, `secret-in-log`, `weak-hash`, `weak-tls`, `predictable-token`, `timing-compare`, `detail-disclosure` |
| `PROTOCOL` | `missing-limit`, `middleware-order`, `proxy-trust`, `csrf`, `cors-misconfiguration`, `debug-endpoint-exposed` |
| `CONCURRENCY` | `data-race`, `toctou`, `aliasing`, `unsafe-memory` |
| `LOGIC` | `invariant-violation`, `replay`, `non-atomic-update`, `invalid-state-transition` |
| `RESOURCES` | `unbounded-work`, `decompression-bomb`, `missing-cancellation`, `missing-rate-limit` |
| `SUPPLY` | `vulnerable-dependency`, `untrusted-replace`, `build-time-execution`, `unpinned-build-input` |

`violated_control`: `authentication`, `object-authorization`,
`function-authorization`, `tenant-filter`, `least-privilege`,
`parameterized-query`, `argv-exec`, `contextual-escaping`,
`path-confinement`, `egress-allowlist`, `redirect-allowlist`, `size-limit`,
`signature-verification`, `constant-time-compare`, `password-hashing`,
`tls-verification`, `secret-redaction`, `csrf-protection`,
`origin-allowlist`, `idempotency-key`, `conditional-write`,
`state-machine`, `synchronization`, `cancellation`, `rate-limit`,
`dependency-pinning`, `build-isolation`.

Candidates merged in dedup share one fingerprint; two defects that differ in
any of the five fields have two. The fingerprint ignores letter case. If two
symbols differ only in case (`store.Get`, `store.get`) and the other fields
match, record one finding and list the second symbol as a variant.
