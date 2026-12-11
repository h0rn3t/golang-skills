# Attack Paths Across Findings

> Sources: [AUDIT.md](AUDIT.md) (phases, dedup); [VALIDATION.md](VALIDATION.md) (decision rule); [ACCESS-CONTROL.md](ACCESS-CONTROL.md) (service identity, every door); OWASP API Security Top 10 (2023) API5 and API10 (function-level authorization, unsafe consumption of APIs); CWE-441 (confused deputy), CWE-269 (privilege management); MITRE ATT&CK privilege escalation and lateral movement, as a vocabulary only
> Authority: advisory; ranks stay normative in [REVIEW.md](REVIEW.md)
> Last verified: 2026-12-10

A deep audit validates each candidate alone. Two weaknesses that are each
ranked low — or one finding and one hardening item that crossed no boundary —
can still combine into a breach neither is: the first hands the caller
exactly what the second required them not to have. This file is the pass that
looks for those combinations, after dedup, in `full` and `deep` audits.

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

An attack path is a chain of two or more parts, each a surviving finding or a
hardening item, in which the effect of one part is the precondition of the
next, and the chain as a whole crosses a boundary none of its parts crosses
alone.

| Boundary | The chain ends with |
|---|---|
| `within-service` | An effect in the same service that no single part reaches: a low-privilege write that a privileged job later trusts |
| `between-services` | An effect in another service, reached through the call the first service makes to it |
| `service-account` | An effect authorized by a service's own identity on behalf of a caller that identity never checked |

These are not paths:

- two findings on one entry that do not feed each other — they are two
  findings;
- one finding retold with more steps — its trace already has them;
- a chain whose middle step is "an attacker who already has X", when no part
  gives them X.

## What the pass gets

The fingerprint, trace, caller role, preconditions, and affected resource of
every finding that survived validation and of every hardening item; the
inventory's outbound clients and trust boundaries; and the graph's edges
between the modules those parts sit in. It gets no rejected candidate and no
vote: a path is built only from what the audit already stands behind.

`quick` audits skip the pass, and the report says `not analyzed (quick mode)`.

## Method

1. **Write each part as a gain and a need.** The gain is what the caller has
   after the part: an identity or role, a value they control inside a stored
   record, a message on a queue, a request from an internal address, a secret
   or token, a file at a path. The need is the part's precondition: the role,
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
  not the end user. If the calling service skips a tenant or owner check, and
  its account is allowed to act for every tenant, the first finding borrows
  the second service's whole authority: a confused deputy.
- **The end user's identity, forwarded.** The call forwards the user's token
  or a header naming them. A header the calling service builds from request
  input is the user's claim, not their identity.
- **No identity.** The called service trusts the network. Any part that lets
  a caller send a request from inside (an SSRF, a webhook target they choose)
  reaches it.

Excess privilege of a service account is rarely a finding alone — nothing
crosses a boundary while every caller of that service is checked. Record it
as hardening when you meet it, and bring it here: it is what turns a missing
check in one service into an effect in another.

When the called service is outside the audit scope, its side of the join is
a precondition the code in scope cannot show. The path is at most
`plausible`, and it names that fact.

## Validating a path

A path is a claim like any candidate, and the same rule decides it
([VALIDATION.md](VALIDATION.md#decision-rule)): each vote gets the path's
claim and its steps with anchors, without the verdicts on its parts beyond
their being part of the audit, and tries to break the weakest join.

- A join the validator cannot establish leaves the path `plausible` with the
  unresolved fact named, or `rejected` when a control on the join refutes it.
- A rejected or unresolved path changes nothing about its parts: their
  statuses and ranks were decided on their own evidence.
- A path is never `verified` on the strength of its parts being verified.
  That needs a local test that walks the chain.

## Severity

A path has its own rank, by [REVIEW.md](REVIEW.md)'s table, from the caller
role at its first step and the boundary at its last. It can rank above every
part: that is the reason to look for it. It never raises the rank of a part —
a low finding stays low in its own block and is named as a step of a higher
path.

## Record and report

Each path is stored as an `attack-path` record (`$defs/attack-path` in
`assets/audit-contracts.schema.json`): the fingerprints of its parts, the
boundary, and one step per join with its anchor and effect. The report lists
paths in their own section, after the findings, each with its votes and the
fact that keeps it `plausible`, if any. A pass that found none says
`none found`, and names what it joined.
