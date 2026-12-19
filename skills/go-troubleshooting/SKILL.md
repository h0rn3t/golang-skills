---
name: go-troubleshooting
description: Use when investigating a Go failure or ticket whose cause is unknown. Examples include wrong or missing results, tenant-specific behavior, a regression, stage/prod/CI differences, a panic, hang, deadlock, leak, unexplained CPU/RSS growth, or a flaky test. Also use when a build or test breaks or a user asks why an inline diff or function failed, even if the cause looks obvious. Use for pasted compiler diagnostics, assertion failures, stack traces, profiles, logs, or requests to find a Go issue's root cause, even without the word debug. Does not cover rewriting ticket text, implementing an already-diagnosed fix alone (use go-code), or optimizing a known bottleneck (see go-performance).
---

# Go Troubleshooting

Identify the mechanism behind the failure. Treat the ticket's explanation
as a hypothesis. Tie each conclusion to a request, data, code version and
a check that could disprove it.

## Resource Routing

- `references/TICKET-INVESTIGATION.md` - Read for tickets, regressions, tenant-specific failures, environment differences, a failed reproduction, or an incomplete report.
- `references/DATA-FLOW-TRACING.md` - Read for wrong/missing results or a failure crossing layers.
- `references/DIAGNOSTIC-TOOLS.md` - Read before capturing profiles, stacks, or traces, using `GODEBUG`/`GOTRACEBACK`, or choosing `pprof`, `dlv`, or the race detector.
- `references/SYMPTOM-CATALOG.md` - Read for latency regressions, unexpected test failures, unclear runtime/build symptoms or edits that do not affect behavior.

## Scope and Starting Evidence

Start with a pasted ticket or the available repository. If a resource is
unavailable, name the missing evidence. Continue independent work.

- **Investigate / explain / review only** — Inspect artifacts. Reproduce
  within the authorized environment. Report findings. Do not edit source,
  change configuration or data, deploy, or post or close a ticket.
- **Investigate and fix** — Once evidence supports the mechanism, make a
  minimal correction. Before editing, switch to [go-code](../go-code/SKILL.md#workflow)
  with `go-testing` and the relevant rule owners. Verify the regression.
  Rerun the original reproduction. Routine implementation decisions need
  no further approval. Keep unrelated findings out of the diff.

Separate observed behavior, intended contract and reporter interpretation.
If an ambiguous contract changes the fix, ask a focused question alongside
the next capture. Keep collecting evidence. Wait for an answer only when
no independent capture remains.

## Investigation Loop

1. **Record the failure.** Save the first sanitized diagnostic, command,
   relevant diff and seed. Do this before retries, cache resets, regeneration,
   dependency updates or settings changes.
   - Record expected and actual behavior, an input or request ID, time,
     affected tenant, role, data, frequency and scope.
   - If the error changes, track both errors until the original case passes
     its failure point and satisfies the contract.
   - Preserve the triggering concurrency, load or state. Once the case fails,
     remove one input, caller, config value, data row or step at a time.
     Keep an element only if removing it stops the failure.
2. **Match the environment.** Verify the running image or revision.
   Check effective config, flags, schema, migrations and dependencies.
   The checkout alone cannot identify deployed code. Compare a working
   case with the same input.
   - For a regression, identify the last working and first failing revisions
     or deployments. Compare source, `go.mod`, effective config and schema.
   - Bisect only if workspace policy and the user both authorize checkout
     changes. Otherwise compare saved artifacts or revision diffs.
     Preserve local changes. Reset bisect afterward.

   Use this probe for an authorized bisect.

   ```bash
   out=$(go test -count=1 -v -run '^TestName$' ./pkg) && rc=0 || rc=$?
   case "$rc:$out" in
     0:*"--- PASS: TestName "*) exit 0 ;;
     1:*"--- FAIL: TestName "*) exit 1 ;;
     0:*|1:*) exit 125 ;; # missing, skipped or unbuildable
     *) exit 128 ;; # abort on harness failure
   esac
   ```

   Keep a new investigation test in a separate untracked file during bisect.
   A test committed only at HEAD disappears at earlier revisions and causes
   skipped steps. Use `go version -m` on both binaries to compare dependencies.
3. **Locate the first divergence.** If the report names no package, find the
   entry point that receives the failing input. Trace the execution or data path, or
   capture the relevant artifact below. List all callers of the diverging
   function. Check values at each boundary before editing.
   - Without a reproduction, inspect historical evidence or propose the
     smallest targeted capture. Avoid speculative fixes and broad instrumentation.
   - Before adding probes or proposing a permanent signal, apply
     [go-logging](../go-logging/SKILL.md#production-observability).
     Use one searchable prefix such as `[DEBUG-a4f2]` for every temporary log.
4. **Test a hypothesis.** State the mechanism and supporting evidence.
   Predict the outcome if each plausible cause is true or false before
   testing any cause. Choose the cheapest check that distinguishes the
   likeliest cause from the others. Vary one factor at a time.
   Record the observed result separately from the planned check.
   For nondeterministic behavior, predict allowed outcomes or an invariant.
   A different row or order in one repeat may still fit the hypothesis.
5. **Reassess.** Track remaining explanations. If patches repeatedly fail,
   revisit assumptions and boundaries. Avoid speculative edits. Do not ask
   for approval solely because of the attempt count. If each patch moves
   the failure, identify the common state or ownership problem. Report it
   and route restructuring to [go-code-refactor](../go-code-refactor/SKILL.md).
6. **Finish in scope.** For investigation only, report the evidence below.
   For an authorized fix, correct the responsible boundary. Add regression
   coverage where tests can reach the mechanism. Run applicable repository
   checks through `go-linting`. In either mode, remove temporary logs.
   Confirm that a search for the debug prefix returns no matches.

## Stop Signals

Each action below treats a symptom and shows that the mechanism is still
unknown. Return to step 3 before you take one.

- `recover()` around the panicking call, or a nil check at the faulting line
  before the nil's origin is known.
- A longer `time.Sleep`, a wider `-timeout`, or a retry loop in a flaky test.
- A mutex or channel added without naming the two racing accesses.
- A retry, restart, cache flush, flag change, or `GOMEMLIMIT` that makes the
  ticket go quiet.
- A re-run with `-count=1` or a cleared cache that passes once.
- "It is probably X" followed by an edit, with no check that could disprove X.

If you use one of these actions as mitigation, label it as mitigation.
Record the cause as unknown.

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
- Before a requested restart, capture the available goroutine dump, heap
  profile and flight-recorder snapshot. The restart destroys the process state.

## Fix and Regression Proof

1. Identify the earliest responsible boundary. Plan the smallest attributable
   change. If the shared function's contract is wrong for all affected
   callers, fix that function. Otherwise fix the caller that violates its own
   contract. Do not change correct callers only to centralize a ticket's special case.
2. Preserve user changes. Compare in an isolated copy or worktree, or use a
   reversible local comparison. Never stash or discard user work by default.
3. Cover the trigger and a nearby working case, such as colliding IDs across
   tenants and a control with distinct IDs.
   - If a test can reach the mechanism, write it before the fix. Use the
     failing call site or the shared function whose contract needs correction.
     Confirm failure for the original reason. Confirm a pass after the fix.
   - If a test cannot reach the mechanism, explain why. A single caller may
     miss a multi-caller failure. A unit test may omit a required call chain.
     Compare before/after observations of the original trigger.
     State what remains uncertain. Missing evidence leaves the fix unverified.
4. Preserve nearby behavior. When adding a default for missing input,
   check explicit empty, zero, negative and invalid inputs.
   Change their handling only when evidence requires it.
5. After the fix, rerun the full, unreduced reproduction if available.
   For nondeterminism, report runs, failures and seed or workload details.
   A lower failure rate cannot prove elimination.
6. Run required checks through [go-linting](../go-linting/SKILL.md).
   Reuse applicable unchanged evidence.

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
