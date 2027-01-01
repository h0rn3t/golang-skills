---
name: go-performance
description: Use when optimizing slow or performance-critical Go code, allocations, string concatenation in loops, or benchmarks. Also use when writing or reviewing a cache, including implementing one from a stub — its key, its expiry, and how a miss loads. Slow SQL queries belong to go-database. Concurrent code patterns belong to go-concurrency.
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
- `references/ZERO-ALLOCATION.md` - Read for allocation and GC profiles or a hot path that requires 0 allocs/op. Covers `-gcflags=-m`, escapes, append-style APIs and pooling traps.

Apply performance-specific guidance to measured bottlenecks, including retained
memory. Do not add allocations or complexity without evidence that it helps.

---

Use `strconv` for primitive conversions. Preallocate for known final sizes.
Consult [measured optimizations](references/OPTIMIZATIONS.md) for loop costs,
retained strings and output buffers. Keep short-lived substrings unless
retention is demonstrated. [go-functions](../go-functions/SKILL.md#pointers-to-interfaces)
owns pointer versus value decisions.

## Caching

Measure cost and tolerance for stale data first. Check [keys, expiry, invalidation and loads](references/CACHING.md).
If callers share one load, finish its entry once, even after a panic. Remove a
failed entry before you wake the waiters. If the contract promises an error
after a panic, recover around the load alone. Otherwise state the policy.

## Benchmarking and Profiling

For an optimization request, follow these steps from the project directory.
Skip this process for routine choices. Examples include `strconv` for a single
value, known capacity and `strings.Builder` in a loop.

Name the target metric. Check the issue or PR for previous attempts. Repeat
a rejected idea only if the workload, implementation or evidence changed.
[Match the workload](references/BENCHMARKS.md#match-the-workload) across runs.
Record passing behavior tests before editing.

1. **Benchmark the caller's path before production edits.** Use an existing
   `Benchmark*` or add one in `*_bench_test.go`. Match production input size
   and variety. A one-key cache benchmark measures only hits.
   Use `b.RunParallel` for concurrent requests. Never key production
   code to benchmark inputs. Never add state to production
   code only to speed up later benchmark iterations.
2. **Freeze the baseline** before the first production edit. Snapshot one
   package at a time to preserve the current test files and test binary.
   Set `--filter` to the benchmark from step 1.

   ```bash
   bash "<installed-skill-dir>/scripts/bench-compare.sh" --snapshot .perf-snap/1 --filter '^BenchmarkX$' ./path/to/pkg
   ```

   Use the same project root for both runs. Keep the snapshot through the
   verdict and remove it after reporting.

3. **Profile the benchmark.** [Read the Profile](#read-the-profile) to check
   whether the suspected function causes the delay.
   - For CPU-bound work, use a share below 5% of representative CPU samples
     only as a prioritization heuristic. Check indirect effects and measure.
   - For tail latency, use request traces and percentiles.
   - For blocking, use a block or mutex profile.
   - For memory, compare live heap and allocation profiles.
   - A small share of CPU samples cannot rule out these bottlenecks.
4. **Make one change.** Start with the cheapest option in [Fix Order](#fix-order).
5. **Run the verdict.** Never run another benchmark at the same time.

   ```bash
   bash "<installed-skill-dir>/scripts/bench-compare.sh" --verdict .perf-snap/1 --filter '^BenchmarkX$' ./path/to/pkg
   ```

   Keep the filter and environment fixed. Allow time for all matched
   sub-benchmarks and verify that the intended benchmark ran.

   - **`keep` (exit 0).** The verdict disables ordinary tests. Run affected
     behavior tests separately and keep the project verification gate.
     Reject a new regression, even on `keep`. Preserve validation, errors, required writes and freshness.
     Never weaken or skip tests to retain a gain. If checks cannot run,
     report correctness as unverified and leave acceptance pending.
     For `allocs/op` or `B/op` alone, report only fewer allocations or bytes.
   - **`revert`.** Drop the experiment.
   - **`noisy`.** Never keep this result. Increase `--count` or `--benchtime`.
     Retry once. On a second `noisy`, report no measurable change.

   After each accepted change, profile again. Name the next hotspot.
   Stop when the target metric is met. If the request names no target, stop
   after the first `keep` and report the next hotspot. Otherwise continue
   only within scope. Snapshot the accepted code in a new directory
   (`.perf-snap/2`) before the next edit. Earlier gains can hide a later
   slowdown. Use the first snapshot for the final combined verdict.

6. **Guard the original metric.** Avoid elapsed-time assertions in unit tests.
   - Allocations — add an [allocation test](#allocation-guard).
   - Time per operation — retain the benchmark. Compare repeated samples in CI where available.
   - Round trips — assert query or upstream call counts as input grows.
   - Coalescing — synchronize overlapping misses. Assert one load per key.
   - Streaming — verify that the first chunk arrives while the source remains open.
     For HTTP, check [response streams](../go-http/references/HANDLERS.md#response-streams) under backpressure.
   - Service SLO — also check [production latency](../go-logging/references/OBSERVABILITY.md#verify-a-service-optimization).
7. **Report [each attempt](references/BENCHMARKS.md#experiment-record).**
   Include the verdict line, production lines added per accepted change and
   reasons for rejections. Without a verdict, report the comparison as skipped.
   Claim "faster" only for a `keep` on `sec/op` and only on the measured path.
   Serializer timing and `RunParallel` cannot establish endpoint p95 or
   production throughput. Without comparable service data, mark production
   impact unverified.

For a behavior-preserving refactor, check for slowdowns with
`--save`/`--baseline` and `benchstat`
([go-code-refactor](../go-code-refactor/SKILL.md)).
See [BENCHMARKS.md](references/BENCHMARKS.md) for benchstat and profiles.

Include Go version, workload, platform and conditions with each numeric claim.
Use representative telemetry for service timing. Keep instrumentation in scope.

### Read the Profile

Use the [profile table](references/OPTIMIZATIONS.md#read-the-profile) to
choose by measured cost. Low CPU sampling can indicate waiting. Decline
changes when the profile shows only irreducible work.

### Fix Order

Stop at the first option that meets the target.

1. Reduce work. Compute when inputs change, replace quadratic scans with
   sets or use one round trip per batch.
2. Reduce allocations. Check [Allocation Traps](#allocation-traps) first.
   Try a struct for `map[string]any`, a reused `Encoder` or buffer,
   `strconv.Append*` or known capacity.
3. Reduce contention. Shorten critical sections or use atomic counters for
   independent values.
4. Use more CPUs per request only if CPUs sit idle under real load.
   On a saturated server, fan-out can improve an isolated call without
   improving `RunParallel`.
5. Test each custom encoder, escaper, hash table, sharding scheme,
   cache-line padding or `unsafe` change separately. Compare each against
   the best earlier option. Report its verdict and added lines.

### Allocation Traps

Check [allocation traps](references/ALLOCATIONS.md#allocation-traps) for the actual toolchain and input.

### Allocation Guard

Use a [measured guard](references/ALLOCATIONS.md#allocation-guard) for stable allocation budgets.

### Benchmark discipline

- Follow project layout. Otherwise, put benchmarks in a separate
  `*_bench_test.go` file beside the source, in function order.
  Go itself requires only the `_test.go` suffix.
- Isolate variants so each run measures one.
- After a toolchain upgrade, rerun the baseline before comparing code.

### Before reaching for a faster library

Check the standard library first. Iterators such as `strings.SplitSeq` and
`maps.Keys` avoid an intermediate slice. For JSON, verify wire compatibility.
Benchmark representative payloads on the same toolchain.

Consider `json.Marshal(&v)` or `enc.Encode(&v)`. Passing a struct by value can
cost an extra allocation. Also try reusing an `Encoder` or buffer or replacing
`map[string]any` with a struct. Follow the
[go-packages](../go-packages/SKILL.md) dependency ladder.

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
- [go-troubleshooting](../go-troubleshooting/SKILL.md) covers slow programs, leaks and hangs without a known hot path. Use its symptom catalog and profile capture steps.
