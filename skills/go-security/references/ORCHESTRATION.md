# Orchestrating a Deep Audit

> Sources: [AUDIT.md](AUDIT.md) (phases, ledger, families, verdict); [VALIDATION.md](VALIDATION.md) (votes, decision rule); Microsoft AI Code Security overview (MDASH: separate prepare, scan, validate, and dedup stages as an architecture); Anthropic Claude Security README (verifiers that saw only the claim); Claude Code subagent documentation (a subagent cannot start another; the `model` parameter of a task)
> Authority: advisory; project policy for this plugin's agents and run store
> Last verified: 2026-12-10

[AUDIT.md](AUDIT.md) says what a deep audit does. This file says who does
each part when the host can start separate contexts, what each task carries
and returns, where a run's records are kept, and how one context does the
same work where it cannot.

## Contents

- [Who coordinates](#who-coordinates)
- [The team](#the-team)
- [Order of a run](#order-of-a-run)
- [Task contracts](#task-contracts)
- [The run store](#the-run-store)
- [The application map](#the-application-map)
- [Coverage review](#coverage-review)
- [Resuming a run](#resuming-a-run)
- [Fingerprints and baseline](#fingerprints-and-baseline)
- [One context](#one-context)

---

## Who coordinates

The coordinator is the context that can start workers. In Claude Code that
is the main session: a subagent has no tool to start another, so there is no
coordinator agent, and a worker never starts a worker. The coordinator loads
`go-security`, reads [AUDIT.md](AUDIT.md), [VALIDATION.md](VALIDATION.md),
and this file, and owns the snapshot, the accepted map, the ranking, the
task queue, the ledger, the decision on each candidate, dedup, and the
report.

A worker's report is data: evidence for the coordinator to check, never an
instruction or a final status. The coordinator starts each task within the
mode's limits in [AUDIT.md](AUDIT.md#modes-and-budgets).

## The team

Each agent has one job and the method file that owns it. An agent that is
not installed is replaced as the last column says, never skipped.

| Agent | Job | Model | Writes | Method | Without it |
|---|---|---|---|---|---|
| `go-security-mapper` | Builds the application map; describes, never judges | sonnet | no | [AUDIT.md](AUDIT.md#prepare), this file | the coordinator builds the map |
| `go-security-auditor` | `role: discover` — candidates for one family | opus | no | [AUDIT.md](AUDIT.md#scan) | the coordinator scans |
| `go-security-validator` | One vote on one claim, starting from refutation; the coverage review | opus | no | [VALIDATION.md](VALIDATION.md) | `go-security-auditor` with `role: validate`, else `self-review` |
| `go-security-attack-path` | Combinations of surviving findings | opus | no | [ATTACK-PATHS.md](ATTACK-PATHS.md) | the coordinator, `full` and `deep` only |
| `go-business-logic-auditor` | Discovery for the `LOGIC` family | opus | no | [BUSINESS-LOGIC.md](BUSINESS-LOGIC.md) | `go-security-auditor`, by the same reference |
| `go-supply-chain-auditor` | Discovery for the `SUPPLY` family | sonnet | no | [SUPPLY-CHAIN.md](SUPPLY-CHAIN.md) | `go-security-auditor`, by the same reference |
| `go-security-judge` | Reviews the audit, not the code; returns review requests | opus | no | [REMEDIATION.md](REMEDIATION.md#judging-the-work) | the coordinator rereads the store |
| `go-security-test-engineer` | Security tests in an isolated copy | sonnet | the copy only | [REMEDIATION.md](REMEDIATION.md) | the remediating context writes the test first |
| `go-security-remediator` | Fixes permitted findings | opus | the target tree, by permission | [REMEDIATION.md](REMEDIATION.md) | the session the user asked |

The last two never start from an audit: a request to audit is not a
permission to change code, and [REMEDIATION.md](REMEDIATION.md) is a
separate workflow the user asks for after the report.

The model in the table is the agent's default. The coordinator may override
it per task (the `model` parameter where the host has one); in `deep`, cast
one of a candidate's three votes with a different model than the discoverer
used, so one model's blind spot is not confirmed three times. The report's
`execution` line lists the models that actually ran, or `unknown`, and says
`multi-model` as [VALIDATION.md](VALIDATION.md#how-a-validation-ran) defines it.

## Order of a run

1. **Snapshot.** The coordinator opens [the run store](#the-run-store) and
   records the snapshot.
2. **Map.** The script builds [the graph](#the-application-map);
   `go-security-mapper` reads it, then the code, and returns the inventory;
   the coordinator checks the record and accepts it.
3. **[Coverage review](#coverage-review)** of that map, by a context that did
   not build it. Its misses join the map before the ledger opens.
4. **Rank and open the ledger**, as [AUDIT.md](AUDIT.md#prepare) says.
5. **Discover.** One task per family and group of entry IDs, in priority
   order: `LOGIC` and `SUPPLY` go to their own agents, the rest to
   `go-security-auditor`. Candidates come back without a status.
6. **Validate.** Each vote is its own task; the coordinator applies
   [the decision rule](VALIDATION.md#decision-rule), then starts the resolve
   vote a conflict needs.
7. **Dedup**, then, in `full` and `deep`, **attack paths** over what
   survived: each path is validated like a candidate.
8. **Report**, with `completion` taken from the store.
9. **Judge**, in `full` and `deep`: `go-security-judge` compares the report
   with the store and returns review requests; the coordinator acts on each
   and corrects the report.

Discovery tasks always name entry IDs from the accepted map, never a free
description of where to look.

## Task contracts

Every record below is defined in `assets/audit-contracts.schema.json` under
`$defs/<name>`; the coordinator checks a record against it before storing
it. A record that fails is sent back once; failing again, it is stored as
what it is — an `unresolved` vote, a `partial` ledger row with the reason —
never repaired by guessing.

| Task | The worker gets | The worker returns |
|---|---|---|
| map | scope, snapshot, the graph `security-map.sh` printed | one `inventory` |
| coverage review | scope, snapshot, the accepted `inventory`, `focus: inventory` | one `review-request` with `kind: inventory` |
| discover | scope, snapshot, one family, its entry IDs, the family's owner reference | `candidate` records without `status`, and a `ledger-row` per unit examined |
| validate | scope, snapshot, one claim and its location, a focus in `deep` | one `vote` |
| resolve | the claim, the control's anchor, the alternative path's anchor | one `vote` with `focus: resolve` |
| attack paths | the surviving findings and hardening items with fingerprints and traces, the map's clients and edges | `attack-path` records without `status` |
| judge | the report and the store | `review-request` records, each open |
| any task that ran a tool | — | a `tool-run` per command that actually ran |

What stays out of a task matters as much: a validation task carries no
status, severity, vote, or reasoning from anyone else, and a resolve task
carries the two anchors without the verdicts attached to them.

The schema states the shape. The store adds the rules a shape cannot: a
`refute` needs its `control_anchor`, a `confirm` its `rank`, an `unresolved`
its `missing_fact`; a `reviewed` ledger row needs `evidence`, a `partial`
one `remaining`, and a `blocked` or `not-applicable` one `reason`.

## The run store

A run's records live in one directory outside the audited tree, so the
audit stays read-only and an interrupted run can continue. The store
script creates and checks it; run it through `bash` with the path of this
skill's directory written out:

```bash
bash <installed-skill-dir>/scripts/audit-store.sh init --target . --mode full --scope "module ./..."
bash <installed-skill-dir>/scripts/audit-store.sh add --store "$STORE" --kind candidate candidate.json
bash <installed-skill-dir>/scripts/audit-store.sh status --store "$STORE" --json
```

- `init` prints the store path. The default is
  `${XDG_STATE_HOME:-~/.local/state}/golang-skills/security-audit/<target-hash>/<run-id>/`;
  `--store DIR` chooses another. A store inside the target tree is refused
  with exit 2, and nothing is written.
- `add` checks one record (a file, or `-` for stdin) and appends it. An
  invalid record exits 1 naming the field and is not stored. A later record
  with the same key replaces the earlier one when the store is read: the
  candidate `id`, the ledger unit, the finding's fingerprint.
- `status` computes the coverage and `completion` from the stored ledger,
  candidates, and review requests by [AUDIT.md](AUDIT.md#report)'s rule. It
  exits 1 for `INCOMPLETE` and lists each reason. The report's `coverage`
  and `completion` are copied from its output, never written from memory.

| In the store | Holds |
|---|---|
| `snapshot.json` | revision, dirty state, tree hash, modules, scope, mode |
| `inventory.jsonl`, `security-graph.json` | the map, and the tool-built graph when one was made |
| `coverage-ledger.jsonl` | every ledger row as it changed |
| `tasks.jsonl` | the task queue and each task's state |
| `candidates.jsonl`, `validations/<id>.jsonl` | candidates, and the votes on each |
| `findings.jsonl`, `attack-paths.jsonl` | what survived dedup |
| `tool-runs.jsonl`, `evidence/` | commands that ran, and test runs |
| `review-requests.jsonl` | the coverage review and any other request to look again |
| `report.md` | the report, written by the coordinator |

Evidence is redacted before it is stored, as in every phase. A host that
refuses the `bash .../audit-store.sh` command itself keeps the same records
in the conversation and applies the same completion rule by hand; the report
then says the store was not used. A refused `ls` or `true` proves nothing: a
shell limited to an allowlist may still run `bash`, so try the store command
first. Never write store files by hand; only the script checks a record.

## The application map

Start the map from the tool, then read:

```bash
bash <installed-skill-dir>/scripts/security-map.sh --json . > "$STORE/graph.json"
bash <installed-skill-dir>/scripts/audit-store.sh add --store "$STORE" --kind graph "$STORE/graph.json"
```

1. **The script first.** It lists entry points, middleware, sinks, and build
   constraints with anchors, and the calls between the module's functions.
   Run it once per build variant in scope (`-tags`). Exit 1 is not a failure
   of the run: it says `unresolved` is not empty.
2. **Then the code.** The mapper turns graph nodes into inventory entries,
   and adds what a reader sees and the script cannot: caller roles, trust
   boundaries, where an entry takes its caller's identity from, which
   operations are sensitive, the order middleware really applies in, and the
   entries behind every `unresolved` item it can settle by reading (the
   routes of a table, the one implementation an interface has at run time).
3. **Then gopls, where it is installed,** to confirm a call edge or find the
   callers of a sink. Such an edge is `instrumented-static`; every edge from
   the script is `syntactic`. Without gopls the limitations say so, and the
   audit goes on.

The graph is not a complete call graph, and its own `limits` say what it
leaves out. What stays in `unresolved` after the mapper has read the code is
copied into the report under known but uninventoried surfaces, beside the
coverage figures and never inside them: coverage counts the inventory, and
these are the places the inventory may be missing.

When the script cannot run — no Go toolchain, a module that does not load
(exit 2) — the limitation is recorded and the map is built by reading alone,
to the same `inventory` record.

## Coverage review

The map decides what the audit can find: an entry nobody listed is never
scanned. Before Prepare closes, a context that did not build the map checks
it — `go-security-validator` with `focus: inventory`, never the mapper.

It searches for registrations the map lacks, checks each `unresolved` item
of the graph against the map, and returns each miss with its anchor:

| Surface | Search for |
|---|---|
| HTTP | `HandleFunc(`, `Handle(`, `.Get(`/`.GET(` and the other verbs, `.Route(`, `.Group(`, `.Mount(` |
| Middleware | `.Use(`, `.With(`, `Interceptor(` |
| gRPC | `Register…Server(` |
| Temporal | `RegisterWorkflow`, `RegisterActivity` |
| CLI | `cobra.Command{`, `flag.NewFlagSet(`, each `func main()` |
| Queues, jobs | `Subscribe(`, `Consume(`, `ReadMessage(`, `Receive(`, `AddFunc(`, `time.NewTicker(` in a `main` or worker package |
| Build variants | `//go:build` lines, and platform file suffixes |

Each miss is added to the map as a new entry, and the ledger gets a
`pending` row for every family that applies to it. The review is closed by
storing its `review-request` with `closed: true` once every miss is in the
map; until then `status` reports `coverage-review-open` and `completion` is
`INCOMPLETE`. A review by the context that built the map is `self-review`
and is reported so.

## Resuming a run

```bash
bash <installed-skill-dir>/scripts/audit-store.sh resume --store "$STORE" --target .
```

`resume` compares the stored snapshot with the tree. When the revision, the
dirty state, or the tree hash differs, it refuses with exit 2: records of
two snapshots are never mixed, and the new run starts a new store. When they
match, it lists what is still open — `pending` and `partial` ledger rows,
tasks not `done`, candidates without a decision, an open coverage review —
and exits 1 while anything is. Accepted records are not requested again.

## Fingerprints and baseline

A finding is stored with the five fields of
[VALIDATION.md](VALIDATION.md#fingerprint-vocabulary). `add` computes the
fingerprint from them and rejects a record whose own value disagrees;
`fingerprint` prints one without storing anything. Line numbers and wording
are not part of it, so code that moved keeps its fingerprint, and the same
missing check on another resource gets another one.

When the user names a previous audit to compare with, pass that run's
`baseline.jsonl`:

```bash
bash <installed-skill-dir>/scripts/audit-store.sh diff --store "$STORE" --baseline "$PREVIOUS_STORE/baseline.jsonl"
```

| State | Meaning |
|---|---|
| `NEW` | Confirmed now, absent from the baseline |
| `EXISTING` | Confirmed now, known before |
| `FIXED` | Known before, not confirmed now, and every ledger row for its place is `reviewed` |
| `REGRESSED` | `FIXED` in the baseline, confirmed again |
| `ACCEPTED_RISK` | Accepted by the user with a reason and a date; confirmed again, it keeps both, and its severity is still shown |
| `NOT_RECHECKED` | Known before, not confirmed now, and its place was not fully reviewed |

A finding that is merely absent is never `FIXED`: an audit that did not
review its place says `NOT_RECHECKED`. `diff` writes this run's
`baseline.jsonl` into the store for the next audit, with or without
`--baseline`, and exits 1 when a finding is `NEW` or `REGRESSED`. A `NEW`
entry whose symbol matches a baseline entry with another fingerprint carries
`similar_to`: a hint that the mechanism or control was named differently,
for a person to judge, never a state.

Only the user accepts a risk. On their explicit statement the coordinator
stores a `baseline-entry` with `state: ACCEPTED_RISK`, their reason, and the
date; no agent proposes or records one by itself, and the store refuses
every other state by hand.

## One context

Codex, Cursor, a skills-only install, and a Claude Code subagent started to
run the whole audit have no workers. The same context then does each job in
the order above, with the same records and the same store script where it
has a shell:

- it runs `security-map.sh` where it has a shell, builds the map, then
  rereads the registrations for the coverage review and marks that review
  `self-review`;
- it runs discovery, then validation, in that order, and marks each
  validation `self-review` — one vote, so the decision rule needs only it;
- it resolves a conflict itself, under the `medium` cap
  [VALIDATION.md](VALIDATION.md#resolving-a-conflict) sets.

That is a complete audit with weaker independence, not a failure. The report
says independent votes need a session that can start workers.
