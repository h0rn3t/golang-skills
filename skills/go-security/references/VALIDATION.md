# Validating Audit Candidates

> Sources: [AUDIT.md](AUDIT.md) (phases, ledger, families); [REVIEW.md](REVIEW.md) (evidence markers, ranks); Anthropic Claude Security README and [scan verifier](https://github.com/anthropics/claude-plugins-official/blob/795e7de78ce245afe553d299be32b3eac3e741f0/plugins/claude-security/agents/scan-verifier.md) (refutation, build inclusion, validation focus, severity capped by confirmers); CWE
> Authority: advisory; the evidence markers and ranks stay normative in [REVIEW.md](REVIEW.md)
> Last verified: 2026-12-10

Validation is the phase of a deep audit ([AUDIT.md](AUDIT.md)) that decides
what a candidate becomes. A vote is cast by a context that did not find the
candidate and starts from the position that the claim is wrong. This file
owns the vote, the candidate statuses, the rule that turns votes into a
status, and the vocabulary a finding's fingerprint is built from.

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

For each material candidate, a validator gets the claim and its location, the
audit scope and snapshot, and any assigned [focus](#focus). The discoverer's
status and severity and every other vote stay out of the task; a validator
that finds one in its prompt ignores it and says so.

It answers with one vote:

- `confirm` with a rank ([REVIEW.md](REVIEW.md)'s critical to low) and the
  path it rebuilt;
- `refute` with the decisive control or wrong premise and its anchor
  (file:line and symbol) — a refutation without an anchor is not a vote;
- `unresolved` with the fact it could not settle.

A validator judges the claim it was given. A different defect noticed on the
way goes back as a note for the coordinator, never as a vote or a candidate.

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
3. Look for the counterexample: sanitization, an authorization check, a
   transaction or conditional write, a type that cannot carry the input, a
   framework default, or a deployment assumption. Read the registered
   middleware chain. When a permission refusal blocks a decisive check, vote
   `unresolved` and record the file and the missing fact.
4. With a permitted shell and isolation, write the local test
   [REVIEW.md](REVIEW.md#validate-the-effect) describes, on dummy records,
   comparing an allowed and a denied case, and check the protected state or
   returned data, not only a status code. Without one, write the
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
2. **A conflict goes to a `resolve` vote.** A conflict is a `refute` that
   held in step 1 beside a `confirm` whose traced path does not pass the
   control the `refute` cites — another route, another build variant, a
   batch door to the same effect. The candidate stays `pending` until
   [the resolve vote](#resolving-a-conflict) returns: control on the path
   makes it `rejected`, control off the path removes that `refute` from the
   count, and an `unresolved` answer leaves the candidate `plausible`,
   ranked no higher than `medium`, with the conflict named.
3. **A `refute` that held, with no conflict,** makes the candidate
   `rejected`, or `not-reachable` when what it cites is build or scope
   exclusion.
4. **Enough confirmations** — the one vote in `quick` and `full`, 2 of 3 in
   `deep` — keep the candidate as `plausible`, or `verified` when a local
   test ran. Its rank is the lowest rank among the confirming votes.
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
rank, or reasoning. It returns `confirm` (the path reaches the effect without
passing the control), `refute` (the control is on the path, with the anchor
where the path enters it), or `unresolved`.

The resolve vote runs in a context that cast none of the earlier votes.
Where the host cannot start one, the coordinator answers the question itself,
marks the decision `self-review`, and ranks the candidate no higher than
`medium`.

## How a validation ran

Record how each validation ran: `independent-contexts` (a separate context
that saw only the claim), or `self-review` (the same context that found it;
one vote, so step 4 needs only it). Record the agent and the model behind
each vote, or `unknown`. `multi-model` is added only when the votes on one
candidate came from different models; one model in several contexts is not
`multi-model`, and it never means different providers.

## Fingerprint vocabulary

A finding's fingerprint is computed from five fields
(the store script in [ORCHESTRATION.md](ORCHESTRATION.md#the-run-store)
computes it). Two audits agree only when they name the mechanism and the
control the same way, so both come from the lists below, lower-case and
hyphenated. Where nothing listed fits, write a new value in the same shape —
the noun for the mechanism or the control, never the fix — and name it in the
report's limitations so the next audit reuses it.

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
| `INJECT` | `sql-injection`, `command-injection`, `template-injection`, `xss`, `path-traversal`, `ssrf`, `open-redirect`, `unsafe-upload`, `decompression-bomb` |
| `SECRETS` | `hardcoded-secret`, `secret-in-log`, `weak-hash`, `weak-tls`, `predictable-token`, `timing-compare`, `detail-disclosure` |
| `PROTOCOL` | `missing-limit`, `middleware-order`, `proxy-trust`, `csrf`, `cors-misconfiguration`, `debug-endpoint-exposed` |
| `CONCURRENCY` | `data-race`, `toctou`, `aliasing`, `unsafe-memory` |
| `LOGIC` | `invariant-violation`, `replay`, `non-atomic-update`, `invalid-state-transition` |
| `RESOURCES` | `unbounded-work`, `missing-cancellation`, `missing-rate-limit` |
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
any of the five fields have two.
