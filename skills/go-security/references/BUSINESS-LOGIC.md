# Business-Logic Discovery

> Sources: [AUDIT.md](AUDIT.md) (the `LOGIC` family); [go-database](../../go-database/SKILL.md) (transactions, uniqueness by constraint); [go-resilience](../../go-resilience/SKILL.md) (idempotency and delivery); [go-concurrency](../../go-concurrency/SKILL.md); OWASP API Security Top 10 (2023) API6 (unrestricted access to sensitive business flows); CWE-841 (workflow enforcement), CWE-837 (single unique action), CWE-362 and CWE-367 (race, TOCTOU), CWE-294 (replay); Temporal documentation (activities run at least once)
> Authority: advisory; the controls named here are owned by the linked skills
> Last verified: 2026-12-10

A logic defect has no dangerous function to search for. The code does what
each line says; the service still pays twice, sells stock it does not have,
or moves an order to a state nobody may reach from where it was. The only
way to find one is to know what must stay true, and then look for the path
that makes it false. This file is the discovery method for the `LOGIC`
family of a deep audit.

## Contents

- [Deriving invariants](#deriving-invariants)
- [Paths that break an invariant](#paths-that-break-an-invariant)
- [The control that should be there](#the-control-that-should-be-there)
- [Workflows, queues, and jobs](#workflows-queues-and-jobs)
- [The candidate](#the-candidate)
- [When the rule is not in the code](#when-the-rule-is-not-in-the-code)
- [What belongs to another family](#what-belongs-to-another-family)

---

## Deriving invariants

An invariant is a sentence about state that every entry point must leave
true. Derive each one from evidence in the repository, and keep the anchor:
an invariant you cannot anchor is a guess about the business.

| Kind | Reads like | Where the code states it |
|---|---|---|
| Conservation | A balance never goes below zero; stock sold never exceeds stock held; a transfer debits what it credits | Column and field names (`balance`, `quantity`, `reserved`), `CHECK` constraints, a guard in one entry |
| Single effect | One payout per request; a coupon is spent once; a one-time code works once | `status` checks before an effect, unique keys, names such as `once`, `claimed`, `redeemed`, `idempotency_key` |
| State machine | An order goes `pending → paid → shipped`, never back, never around | A status enum, a transition function, a `switch` over the current state |
| Ownership over time | A tenant's record stays that tenant's through every job that copies, exports, or restores it | Tenant columns, the filter in the primary read path |
| Monotonic | A version, sequence, or timestamp only grows; an older event never overwrites a newer one | `version` columns, `updated_at`, sequence fields in messages |
| Bound | A quota, a rate, a maximum per period | Limit constants, counters, a check before an expensive or paid action |

Three places state invariants more reliably than comments do: the schema
(constraints, unique indexes, `NOT NULL`), the tests (what they assert after
an operation), and the *strictest* entry point — when one handler checks a
condition before an effect and another reaches the same effect without it,
the first handler is evidence of the rule.

## Paths that break an invariant

For each invariant, walk every path to the state it is about — every door,
as [REVIEW.md](REVIEW.md) puts it — under each of these, and record each walk
in the ledger:

| Path | The question |
|---|---|
| Repeated delivery | The same message or webhook arrives twice. Does the second one repeat the effect? |
| Retry after a lost answer | The effect happened and the reply was lost; the caller retries. Is the retry recognized? |
| Two requests at once | Two calls read the same state before either writes. Do both pass the check? |
| Check then act across transactions | The check and the write are separate statements or transactions. What happens between them? |
| Partial failure | Step two fails after step one committed. Is step one undone, or left as the new truth? |
| Out of order | An older event arrives after a newer one. Which one wins? |
| A side door to the state | A second entry (admin, import, batch, restore, a direct setter) writes the state without the transition function |
| A skipped step | The caller invokes step three directly. Does it verify that steps one and two happened, for this record? |
| Values at the edge | A negative amount, a zero quantity, a huge count, a currency or unit mismatch. Does arithmetic turn a debit into a credit? |

A `-race` run answers none of these: two transactions interleaving in the
database share no Go memory.

## The control that should be there

Name the control the path lacks; its form belongs to the skill that owns it,
and this file does not repeat it:

| The path needs | Owner |
|---|---|
| The check and the write as one statement, or a locked row; uniqueness decided by a constraint | [go-database](../../go-database/SKILL.md#transactions) |
| A repeat recognized: an idempotency key, a dedup record, a claim before the effect | [go-resilience](../../go-resilience/SKILL.md#idempotency-and-delivery) |
| Shared memory guarded across the whole check-and-update | [go-concurrency](../../go-concurrency/SKILL.md#mutexes) |
| The effect authorized as the requesting principal when it happens, not when it was queued | [ACCESS-CONTROL.md](ACCESS-CONTROL.md#every-door-to-the-same-effect) |

A control that exists and is applied to the wrong unit is still missing: a
mutex in one replica does nothing for two replicas, and an idempotency key
the client chooses freely dedups nothing an attacker does not want deduped.

## Workflows, queues, and jobs

Code that runs later runs under conditions the request handler never saw.

- **Temporal activities** run at least once: a worker that crashes after the
  effect and before the completion is recorded runs the activity again. An
  activity that pays, sends, or decrements is a single-effect invariant with
  repeated delivery built in. Workflow code replays; an effect placed in
  workflow code instead of an activity is its own defect.
- **Signals, updates, and queries** to a workflow are entry points. Who may
  send one, and does the handler check that the sender may act on this
  workflow's record?
- **Queue consumers** see at-least-once delivery, redelivery after a
  visibility timeout, and messages out of order. The identity and tenant a
  consumer acts under come from the message — trace where the producer took
  them from.
- **Scheduled jobs** can overlap themselves when one run outlasts the
  interval, and a job that processes "everything pending" processes records
  a concurrent request is in the middle of changing.
- **Compensations** (refund on failure, release on timeout) are effects too:
  can one be triggered twice, or for an operation that then succeeds?

## The candidate

A `LOGIC` candidate has the shape every candidate has, with three parts that
must be explicit:

- the **invariant**, as one sentence, with the anchor it was derived from;
- the **path** that breaks it, as a sequence a real caller can produce — two
  requests, a redelivered message, a retried call — with an anchor per step;
- the **missing control**, by the owner's name for it.

The affected resource is the state the invariant protects. A candidate
without the breaking sequence ("this looks racy") is not a candidate, and
the ledger row stays `partial`.

The local test, where running code is permitted, is the sequence itself on
dummy records: the same message handled twice, or two calls released
together, then a read of the protected state — not of a status code.

## When the rule is not in the code

Sometimes nothing in scope says which behavior is intended: may a refund
exceed the charge when a partial refund already exists? Is a second
subscription for the same account a bug or a feature? Do not decide for the
owner. Record the question as a limitation — the two behaviors, the anchor
where they diverge, and what each would mean — and raise no candidate. A
candidate claims a violated control; here no control was established.

## What belongs to another family

- One request reading or changing another principal's record through a
  missing check is `AUTHZ`. It becomes `LOGIC` when the check exists on the
  synchronous path and the invariant fails over time or across jobs.
- A data race on Go memory is `CONCURRENCY`; an interleaving of two
  transactions is `LOGIC`.
- Unbounded work a caller can trigger is `RESOURCES`, unless the bound is a
  business rule — a quota someone pays for — that a sequence defeats.
