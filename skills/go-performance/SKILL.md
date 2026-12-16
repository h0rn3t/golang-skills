---
name: go-performance
description: Use when optimizing slow or performance-critical Go code, allocations, string concatenation in loops, or benchmarks. Also use when writing or reviewing a cache, including implementing one from a stub — its key, its expiry, and how a miss loads. Concurrent code patterns belong to go-concurrency.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Performance Patterns

## Resource Routing

- `references/OPTIMIZATIONS.md` — Read when interpreting a profile, targeting measured conversion, retention or allocation costs, or evaluating runtime tuning.
- `references/ALLOCATIONS.md` — Read for allocation changes and regression guards.
- `references/CACHING.md` — Read before adding or changing a cache.
- `scripts/bench-compare.sh` - Run when comparing benchmark results, saving baselines, or producing JSON benchmark metadata.
- `scripts/bench-verdict.go` - The statistics helper `bench-compare.sh --verdict` builds and calls; `scripts/bench-verdict_test.go` holds its unit tests. Neither is run or read directly.
- `references/BENCHMARKS.md` - Read when writing benchmarks, comparing workloads, recording experiments, using benchstat, or profiling with pprof.
- `references/ZERO-ALLOCATION.md` - Read when the profile shows allocation and GC, or a hot path must reach 0 allocs/op: reading `-gcflags=-m`, escape causes, append-style APIs, pooling traps.

Apply performance-specific guidance to measured bottlenecks, including retained
memory. Don't add allocations or complexity without evidence that it helps.

---

Use strconv for primitive conversions. Preallocate for known final sizes.
Consult [measured optimizations](references/OPTIMIZATIONS.md) for loop costs,
retained strings and output buffers. Keep short-lived substrings unless
retention is demonstrated. [go-functions](../go-functions/SKILL.md#pointers-to-interfaces)
owns pointer versus value decisions.

## Caching

Measure cost and tolerance for stale data first. Check [keys, expiry, invalidation and loads](references/CACHING.md).

## Benchmarking and Profiling

A request to make Go code faster runs these steps in order, from the project.
The defaults above (`strconv` for a lone value, a capacity known at the call
site, `strings.Builder` in a loop) need none of them.

Before measuring, name the target metric and check prior attempts in the
issue or PR. Repeat a rejected idea only if the workload, implementation or
evidence changed. [Match the workload](references/BENCHMARKS.md#match-the-workload)
on both sides and establish which behavior tests pass before editing.

1. **A benchmark of the path the caller runs**, before any production edit:
   an existing `Benchmark*` that covers it, or a new one in
   `*_bench_test.go`. Its inputs have production's size and variety — a cache
   benchmark with one key measures only hits — and it uses `b.RunParallel`
   when requests run concurrently. The benchmark is a sample of the workload,
   not the specification: nothing the change adds is keyed to its inputs or
   kept between its iterations.
2. **Freeze the baseline** after step 1 and before the first production edit,
   one package at a time; the snapshot keeps the test binary and the test
   files as they are now. `--filter` names the step 1 benchmark:

   ```bash
   bash "<installed-skill-dir>/scripts/bench-compare.sh" --snapshot .perf-snap/1 --filter '^BenchmarkX$' ./path/to/pkg
   ```

   Use the same project root for both runs. Keep the snapshot through the
   verdict and remove it after reporting.

3. **Profile the benchmark and name where the time is**, as
   [Read the Profile](#read-the-profile) says. The function a request names
   ("X looks slow", "speed up X") is a guess this step checks, not the
   target. For CPU-bound work, under 5% of representative CPU samples is a
   prioritization heuristic only. Check indirect effects and measure the result.
   For tail latency use request traces and percentiles, for blocking use a
   block or mutex profile, for memory compare live heap and allocation profiles.
   A small CPU share does not exclude a bottleneck on those paths.
4. **One change, from the cheapest class** in [Fix Order](#fix-order).
5. **The verdict decides the measured gain.** Run serially, never beside another benchmark.

   ```bash
   bash "<installed-skill-dir>/scripts/bench-compare.sh" --verdict .perf-snap/1 --filter '^BenchmarkX$' ./path/to/pkg
   ```

   Keep the filter and environment fixed. Allow time for all matched
   sub-benchmarks and verify that the intended benchmark ran.

   **Check correctness before accepting `keep` (exit 0).** The verdict runs
   benchmarks with ordinary tests disabled. Run the affected behavior tests
   separately and retain the project's verification gate. Reject a new
   regression even on `keep`. Preserve validation, errors, required writes
   and freshness. Never weaken or skip a test to retain a gain. If checks
   cannot run, report the measurement with correctness unverified and leave
   acceptance pending.

   `revert` drops the experiment. On `noisy`, raise `--count` or
   `--benchtime` and retry once. Never keep a change on `noisy`. After a second
   `noisy`, report no measurable change. Report a `keep` on `allocs/op` or
   `B/op` alone as fewer allocations or bytes per operation.

   After a kept change, profile again and name the next
   hotspot; chase it only within the request, and snapshot the kept code into
   a new directory (`.perf-snap/2`) before that next change: against the first snapshot, a
   second change that is slower still reads `keep` on the first one's gain.
   A last verdict against the first snapshot gives the total.
6. **Guard the original metric.** Use an [allocation test](#allocation-guard)
   for allocations. For time per operation retain the benchmark and compare repeated
   samples in CI where available. For fewer round trips assert query or
   upstream call counts as input grows. For coalescing synchronize overlapping
   misses and assert one load per key. For streaming verify the first chunk
   arrives while the source is still open. Avoid elapsed-time assertions in
   unit tests. For a service SLO also check
   [production latency](../go-logging/references/OBSERVABILITY.md#verify-a-service-optimization).
7. **Report** [each attempt](references/BENCHMARKS.md#experiment-record), with its
   verdict line. Include production lines added for each kept change and
   the reason for each rejection. "Faster" needs a `keep` on `sec/op`;
   without a verdict the comparison is reported as skipped. Limit the claim
   to the measured path. A serializer's `sec/op` or a `RunParallel` result
   cannot establish endpoint p95 or production throughput. Mark production
   impact unverified when comparable service measurements are unavailable.

A behavior-preserving refactor asks a different question — did anything get
slower — and keeps `--save`/`--baseline` with `benchstat`
([go-code-refactor](../go-code-refactor/SKILL.md)).
[BENCHMARKS.md](references/BENCHMARKS.md) reads benchstat output and profiles.

State Go version, workload, platform and measurement conditions with every
numeric claim. Service timing needs representative request telemetry. Keep
instrumentation changes within the requested scope.

### Read the Profile

Use the [profile table](references/OPTIMIZATIONS.md#read-the-profile) to
choose by measured cost. Low CPU sampling can indicate waiting. Decline
changes when the profile shows only irreducible work.

### Fix Order

Take the first class that reaches the speedup asked for, and stop:

1. Do less: work repeated per call moved to where its input changes, a
   quadratic scan replaced by a set, one round trip per batch.
2. Allocate less with what ships: a struct in place of `map[string]any`, one
   reused `Encoder` or buffer, `strconv.Append*`, a capacity known at the
   call site; [Allocation Traps](#allocation-traps) before the change.
3. Contend less: a shorter critical section, atomics for independent counters.
4. More CPUs per request, only where CPUs sit idle under the real load — a
   batch job, not a server where every CPU already serves a request: there a
   fan-out is faster in a one-call benchmark and no faster in `RunParallel`.
5. Hand-written replacements for the standard library (an encoder, an
   escaper, a hash table), shards, cache-line padding, `unsafe`: each takes its
   own verdict against the best change from the classes above, and the report
   names the lines it added.

### Allocation Traps

Check [allocation traps](references/ALLOCATIONS.md#allocation-traps) for the actual toolchain and input.

### Allocation Guard

Use a [measured guard](references/ALLOCATIONS.md#allocation-guard) for stable allocation budgets.

### Benchmark discipline

- Keep benchmarks in a file of their own beside the source, ordered to mirror
  the functions they measure. Go only requires some `_test.go` file; the
  `*_bench_test.go` suffix is this pack's convention, and an existing project
  layout outranks it.
- Implement competing variants in isolation, so each run measures one of them.
- A comparison that straddles a toolchain bump measures the toolchain, not the
  code — re-run the baseline on the new toolchain first.

### Before reaching for a faster library

Check the standard library first — the iterator variants (`strings.SplitSeq`,
`maps.Keys`) skip the intermediate slice without a new dependency. Benchmark JSON changes on representative payloads under the same toolchain.
Verify wire compatibility first. At the call site consider passing
a pointer (`json.Marshal(&v)`, `enc.Encode(&v)`) — a struct passed by value
costs one more allocation — one reused
`Encoder` or buffer, a struct in place of `map[string]any`. See [go-packages](../go-packages/SKILL.md) for the
dependency ladder.

---

## Runtime Settings

Keep GC and CPU settings process-owned. Before changing deployment limits,
automaxprocs or PGO, check the [runtime conditions](references/OPTIMIZATIONS.md#runtime-settings)
and measure on representative workloads.

## Related Skills

- [go-data-structures](../go-data-structures/SKILL.md): slices, maps, arrays and their allocation semantics.
- [go-concurrency](../go-concurrency/SKILL.md): parallel work, `sync.Pool` for buffers.
- [go-database](../go-database/SKILL.md): a query per row, pools, and batching when the time is a round trip.
- [go-http](../go-http/SKILL.md): client reuse and timeouts when the time is waiting on a service.
- [go-style-core](../go-style-core/SKILL.md): whether an optimization is worth its readability cost.
- [go-troubleshooting](../go-troubleshooting/SKILL.md): a slow, leaking, or hanging program with no named hot path yet; profile capture and the symptom catalog live there.
