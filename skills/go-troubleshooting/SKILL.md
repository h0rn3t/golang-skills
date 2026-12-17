---
name: go-troubleshooting
description: Use when investigating a Go failure or ticket whose cause is unknown — wrong or missing results, tenant-specific behavior, a regression, stage/prod/CI differences, a panic, hang, deadlock, leak, unexplained CPU/RSS growth, or a flaky test. Also use when a build or test breaks or a user asks why an inline diff or function failed, even if the cause looks obvious. Use for pasted compiler diagnostics, assertion failures, stack traces, profiles, logs, or requests to find a Go issue's root cause, even without the word debug. Does not cover rewriting ticket text, implementing an already-diagnosed fix alone (use go-code), or optimizing a known bottleneck (see go-performance).
---

# Go Troubleshooting

Find the mechanism that explains the observed failure. Treat the ticket's
proposed cause as a hypothesis; tie conclusions to an affected request, data,
code version, and a check that could disprove them.

## Resource Routing

- `references/TICKET-INVESTIGATION.md` - Read for tickets, regressions, tenant-specific failures, environment differences, a failed reproduction, or an incomplete report.
- `references/DATA-FLOW-TRACING.md` - Read for wrong/missing results or a failure crossing layers.
- `references/DIAGNOSTIC-TOOLS.md` - Read before capturing profiles, stacks, or traces, using `GODEBUG`/`GOTRACEBACK`, or choosing `pprof`, `dlv`, or the race detector.
- `references/SYMPTOM-CATALOG.md` - Read for latency regressions, unexpected test failures, unclear runtime/build symptoms or edits that do not affect behavior.

## Scope and Starting Evidence

- **Investigate / explain / review only:** inspect available artifacts, reproduce
  within the authorized environment, and report findings. Do not edit source,
  change configuration/data, deploy, or post/close a ticket.
- **Investigate and fix:** continue through a minimal correction and regression
  verification once evidence supports the mechanism. Before the first edit,
  switch to [go-code](../go-code/SKILL.md#workflow) with `go-testing` and the
  owners of that mechanism. Rerun the original reproduction. Routine implementation
  choices do not require another approval. Keep unrelated findings out of the diff.
- A pasted ticket or the available repository is enough to start. If a
  resource is unavailable, name the missing evidence and continue independent work.
- Preserve the distinction between observed behavior, the intended contract,
  and the reporter's interpretation. If the contract is ambiguous in a way that
  changes the fix, ask a focused question in the same message as the next
  capture and keep collecting; end the turn on it only when no capture is left.

## Investigation Loop

1. **Pin the failure.** Before retrying, clearing caches, regenerating files or
   changing dependencies or settings, keep the first sanitized diagnostic,
   command, relevant diff and seed. If the error changes, track both until
   the original case runs past its failure point and satisfies its contract.
   Record expected vs actual, a concrete input/request ID,
   time, affected tenant/role/data, frequency, and scope. Shrink a reproduction
   without deleting the condition that triggers it (concurrency, load, or state).
   Once it fails, remove one remaining input, caller, config value, data row, or
   step at a time; keep a piece only when dropping it makes the failure stop.
2. **Match the environment.** Establish the running image/revision and relevant
   effective config, flags, schema/migrations, and dependencies. The checkout
   is not evidence of deployed code. Compare a working case with the same input.
   For a regression, name the last working revision or deployment and diff
   what changed up to the first failing one: source, `go.mod`, effective
   config, schema. Only bisect when the workspace policy and user authorize checkout changes.
   Otherwise compare saved artifacts or inspect revision diffs. Preserve local
   changes and reset bisect afterwards. Use this probe for an authorized bisect:

   ```bash
   out=$(go test -count=1 -v -run '^TestName$' ./pkg) && rc=0 || rc=$?
   case "$rc:$out" in
     0:*"--- PASS: TestName "*) exit 0 ;;
     1:*"--- FAIL: TestName "*) exit 1 ;;
     0:*|1:*) exit 125 ;; # missing, skipped or unbuildable
     *) exit 128 ;; # abort on harness failure
   esac
   ```

   Keep a test written for this investigation uncommitted, in its own new
   file: an untracked file stays at every revision bisect checks out; one
   committed only at HEAD is absent from all of them and every step is
   skipped. Compare dependency versions with `go version -m` on both binaries, not on
   the checkout.
3. **Locate the first divergence.** Follow the relevant execution/data path or
   capture the artifact below. List the callers of the diverging function; each
   caller is a path the same input may take. Inspect values at boundaries
   before changing code. If no reproduction exists, use historical evidence or
   propose the smallest targeted capture; do not guess a patch or instrument
   everything. Tag every temporary log with one prefix for the investigation,
   such as `[DEBUG-a4f2]`, so removing them is a single search. Apply
   [go-logging](../go-logging/SKILL.md#production-observability) before
   adding probes or proposing a permanent signal.
4. **Test a hypothesis.** State mechanism, supporting evidence, and an experiment
   with different predicted outcomes if it is right or wrong. When more than one
   cause is still plausible, write down each one's prediction before testing
   any, then run the cheapest check that separates the likeliest from the rest.
   Vary one factor at a time. Record the observed result separately from the proposed check.
   For nondeterministic behavior, predict allowed outcomes or an invariant; a
   single repeat choosing a different row/order need not refute the mechanism.
5. **Reassess.** A failed hypothesis narrows the search. Repeated failed patches
   call for revisiting assumptions and boundaries, not another speculative fix
   or an arbitrary attempt-count approval stop. Track plausible alternatives.
   When each fix moves the failure to a new place, the shared state or
   ownership behind those places is the finding: name it and route the
   restructuring to [go-code-refactor](../go-code-refactor/SKILL.md) instead
   of patching the next site.
6. **Finish in scope.** Investigation ends with the evidence report below.
   An authorized fix corrects the responsible boundary, adds regression coverage
   where a test can reach the original mechanism, and runs the applicable
   repository verification through `go-linting`. Either way, no temporary log
   stays behind: a search for the investigation's debug prefix matches nothing.

## Stop Signals

Each of these is a patch on the symptom and means the mechanism is still
unknown. Return to step 3 before writing it:

- `recover()` around the panicking call, or a nil check at the faulting line
  before the nil's origin is known.
- A longer `time.Sleep`, a wider `-timeout`, or a retry loop in a flaky test.
- A mutex or channel added without naming the two racing accesses.
- A retry, restart, cache flush, flag change, or `GOMEMLIMIT` that makes the
  ticket go quiet.
- A re-run with `-count=1` or a cleared cache that passes once.
- "It is probably X" followed by an edit, with no check that could disprove X.

Any of these can be the right mitigation once the cause is recorded as
unknown. It is not a fix, and the report says which of the two it is.

## Live Capture Boundaries

- `SIGQUIT` normally prints stacks **and exits a Go process**. Use an existing
  admin dump first; termination is only an option within authorized scope.
- Use access-controlled debug listeners. Dumps/profiles can expose internal
  details; retain only relevant sanitized evidence, including in ticket drafts.
- Profiling overhead varies by workload and capture type. Bound captures,
  check available headroom, and avoid concurrent profiles that distort results.
  Enabling endpoints, verbose logging, or attaching a stopping debugger changes
  service behavior; do not treat these as passive reads.
- `runtime/trace.FlightRecorder` retains recent trace data when already
  enabled, allowing a snapshot after a spike. Capture still has a cost.
- Before a requested restart of the failing process, take the goroutine dump,
  heap profile, and flight-recorder snapshot it allows: the restart destroys
  the only evidence of the state.

## Fix and Regression Proof

Correct the earliest responsible boundary with the smallest attributable change.
Use a shared function when its contract is wrong for all affected callers;
otherwise fix the caller that violates its own contract. Do not change correct
callers merely to centralize a ticket's special case. Preserve neighboring
behavior outside the defect: a default for a missing input must not silently
redefine explicit empty, zero, negative, or invalid inputs without evidence.

The regression should fail for the original mechanism and pass after the fix.
Write that failing test before the fix when it can reach the original
mechanism: at the call site that failed, or at the shared function whose
contract the fix corrects. A test that cannot — one caller when the bug needs
several, or a unit that cannot rebuild the chain — does not lock the mechanism
down. Explain the gap, compare before/after observations of the original
trigger, and state what remains uncertain. Missing evidence leaves the fix
unverified. Cover the trigger and a
nearby working case (for example, colliding IDs across tenants). After the fix,
re-run the reproduction from before it was shrunk, when one exists. For
nondeterminism, report runs/failures and seed or workload details; a lower
failure rate is not proof of elimination. Preserve user changes: use an
isolated copy/worktree or a reversible local comparison, never stash/discard
the user's work by default. Run required checks through
[go-linting](../go-linting/SKILL.md), reusing applicable unchanged evidence.

## Investigation Result

Lead with **confirmed**, **probable**, or **unresolved**, and the mechanism or
remaining question. Include only what makes it assessable:

- Expected/actual behavior and the affected version/environment.
- Evidence chain with request IDs, source locations, query/profile observations;
  distinguish supplied artifacts, static deductions, and executed checks.
- Disproved hypotheses, relevant alternatives, and the next discriminating check
  if unresolved. Missing access or a non-reproduction is not proof of absence.
- In fix mode: change, regression before/after (including the reproduction from
  before it was shrunk, when one exists), and required-check results. When no
  test can reach the original mechanism, say so. Report unrun/unavailable checks honestly; a
  proposed patch is not a verified fix.

An investigation can be complete with an unresolved cause if the evidence limit
and next useful check are explicit. Report length follows
[go-style-core](../go-style-core/SKILL.md#how-much-to-say); no mandatory dossier
for a one-line bug. Ticket publication requires the user's requested scope.

## Symptom → First Capture

Match the symptom to a [first capture](references/SYMPTOM-CATALOG.md).
Preserve the original failure before rerunning.

## Reading Runtime Evidence

Use [diagnostic tools](references/DIAGNOSTIC-TOOLS.md) for panic stacks,
hangs, memory growth and flaky tests. Correlate with the failing input
and the [first divergence](references/DATA-FLOW-TRACING.md).

## Related Skills

- [go-resilience](../go-resilience/SKILL.md): retries, overload, fallback.
- [go-database](../go-database/SKILL.md): query, tenant-filter, pool fixes.
- [go-http](../go-http/SKILL.md): request, response, client, server fixes.
- [go-concurrency](../go-concurrency/SKILL.md) and [go-context](../go-context/SKILL.md): races, leaks, deadlocks.
- [go-data-structures](../go-data-structures/SKILL.md) and [go-defensive](../go-defensive/SKILL.md): aliasing, cleanup.
- [go-performance](../go-performance/SKILL.md): a located bottleneck.
- [go-testing](../go-testing/SKILL.md): the regression test.
- [go-security](../go-security/SKILL.md): debug endpoint exposure; [go-linting](../go-linting/SKILL.md): the gate.
