# Attack Paths Across Findings

> Sources: [AUDIT.md](AUDIT.md) (phases, dedup); [VALIDATION.md](VALIDATION.md) (decision rule); [ACCESS-CONTROL.md](ACCESS-CONTROL.md) (service identity, every door); OWASP API Security Top 10 (2023) API5 and API10 (function-level authorization, unsafe consumption of APIs); CWE-441 (confused deputy), CWE-269 (privilege management); MITRE ATT&CK privilege escalation and lateral movement, as a vocabulary only
> Authority: advisory; ranks stay normative in [REVIEW.md](REVIEW.md)
> Last verified: 2026-12-10

In `full` and `deep` audits, validate each candidate independently.
After deduplication, check whether one weakness supplies the prerequisite
for another. Two low-ranked findings can combine to cross a boundary.
A finding and a hardening item can do the same.

## Contents

- [What a path is](#what-a-path-is)
- [What the pass gets](#what-the-pass-gets)
- [Method](#method)
- [Between services](#between-services)
- [Validating a path](#validating-a-path)
- [Severity](#severity)
- [Record and report](#record-and-report)

---

## What a path is

Classify a chain as an attack path only if all three conditions hold.

1. It contains at least two surviving findings or hardening items in total.
2. Each effect supplies the next step's precondition.
3. The complete chain crosses a boundary that no single part crosses.

| Boundary | The chain ends with |
|---|---|
| `within-service` | An effect in the same service that no single part reaches: a low-privilege write that a privileged job later trusts |
| `between-services` | An effect in another service, reached through the call the first service makes to it |
| `service-account` | An effect authorized by a service's own identity on behalf of a caller that identity never checked |

Reject chains that meet any of these conditions.

- Two independent findings share an entry point but no effect feeds the next.
- The chain only restates the trace of one finding.
- A middle step assumes access or capability that no earlier part of the
  chain provides. The first step starts from the caller's own rights.

## What the pass gets

For each validated finding and hardening item, collect the fingerprint, trace,
caller role, preconditions, and affected resource. Include the inventory's
outbound clients and trust boundaries. Include graph edges between the modules
that contain these parts. It gets no rejected candidate and no
vote: a path is built only from what the audit already stands behind.

`quick` audits skip the pass, and the report says `not analyzed (quick mode)`.

## Method

1. **Write each part as a gain and a need.** The gain describes what the caller has
   after this part. Examples include an
   identity or role, control of a stored value, or a queued message. Other gains
   include a request from an internal address, a secret or token, or a file at a
   path. The need is the part's precondition: the role,
   the knowledge, or the position it requires. A hardening item has no gain
   of its own — it is a need that something else may satisfy.
2. **Join gains to needs.** For each gain, look for a part whose need it
   meets:

   | Gain | Look for a part that |
   |---|---|
   | A stored value the caller controls | reads that value later as trusted: a template, a query fragment, a path, a URL, a role field |
   | A queued or scheduled message | is a consumer acting under the identity or tenant the message names |
   | A request from inside the network | trusts the source address, an internal header, or an unauthenticated internal route |
   | A leaked token, key, or session | accepts it, and what it authorizes there |
   | An identity in another tenant or role | checks only that a session exists |
   | A write to a file or cache | serves, executes, or deserializes what is there |

3. **Follow the join in code.** A join is a claim that the first part's
   effect reaches the second part's entry. Find the store, topic, client, or
   header that carries it, with an anchor on each side. A join you cannot
   anchor on both sides is an unresolved fact, not a step.
4. **Check the hardening items again.** A missing second layer was harmless
   because the first layer held. If a finding now bypasses the first layer,
   the hardening item is the path's last step.
5. **Stop at the boundary.** The path ends where it crosses one of the three
   boundaries above. What an attacker could do next is impact, not more
   steps.

## Between services

Read every outbound client in the inventory as a question about identity:
who does the called service believe is asking?

- **The service's own identity.** The call carries a service account token
  or a client certificate. The called service then authorizes the service,
  not the end user. Check whether the calling service skips a tenant or owner check. If its account
  can also act for every tenant, the first finding inherits the second service's
  full authority. This is a confused deputy.
- **The end user's identity, forwarded.** The call forwards the user's token
  or a header naming them. A header the calling service builds from request
  input is the user's claim, not their identity.
- **No identity.** The called service trusts the network. Any part that lets
  a caller send a request from inside (an SSRF, a webhook target they choose)
  reaches it.

Excess privilege of a service account is rarely a finding alone — nothing
crosses a boundary while every caller of that service is checked. Record it as
hardening when you find it. Include it here because it can extend the
effect of a missing check across services.

When the called service is outside the audit scope, its side of the join is
a precondition the code in scope cannot show. The path is at most
`plausible`, and it names that fact.

## Validating a path

Apply the [candidate decision rule](VALIDATION.md#decision-rule) to each path.
Give each voter the claim and the steps with their anchors. Say only that the
audit includes these parts. Withhold their verdicts. Ask each voter to challenge
the weakest join.

- A join the validator cannot establish leaves the path `plausible` with the
  unresolved fact named, or `rejected` when a control on the join refutes it.
- A rejected or unresolved path changes nothing about its parts: their
  statuses and ranks were decided on their own evidence.
- A path is never `verified` on the strength of its parts being verified.
  That needs a local test that walks the chain.

## Severity

A path has its own rank, by [REVIEW.md](REVIEW.md)'s table, from the caller
role at its first step and the boundary at its last. It can rank above every
part: that is the reason to look for it. Keep each part's original rank. A low
finding stays low in its own block even when
a higher-ranked path lists it as a step.

## Record and report

Store each path as an `attack-path` record (`$defs/attack-path` in
`assets/audit-contracts.schema.json`). Include the parts' fingerprints, the
boundary, and one step per join. Give each step an anchor and an effect. The report lists
paths in their own section, after the findings, each with its votes and the
fact that keeps it `plausible`, if any. A pass that found none says
`none found`, and names what it joined.
