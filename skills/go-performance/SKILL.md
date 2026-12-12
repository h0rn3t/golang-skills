---
name: go-performance
description: Use when optimizing slow or performance-critical Go code, allocations, string concatenation in loops, or benchmarks. Also use when writing or reviewing a cache, including implementing one from a stub — its key, its expiry, and how a miss loads. Concurrent code patterns belong to go-concurrency.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Performance Patterns

## Resource Routing

- `references/ALLOCATIONS.md` — Read for allocation changes and regression guards.
- `references/CACHING.md` — Read before adding or changing a cache.
- `scripts/bench-compare.sh` - Run when comparing benchmark results, saving baselines, or producing JSON benchmark metadata.
- `scripts/bench-verdict.go` - The statistics helper `bench-compare.sh --verdict` builds and calls; `scripts/bench-verdict_test.go` holds its unit tests. Neither is run or read directly.
- `references/BENCHMARKS.md` - Read when writing benchmarks, comparing workloads, recording experiments, using benchstat, or profiling with pprof.
- `references/ZERO-ALLOCATION.md` - Read when the profile shows allocation and GC, or a hot path must reach 0 allocs/op: reading `-gcflags=-m`, escape causes, append-style APIs, pooling traps.

Apply performance-specific guidance to measured bottlenecks, including retained
memory. Don't add allocations or complexity without evidence that it helps.

---

## Prefer strconv over fmt

For direct primitive conversions, prefer `strconv` by default; choosing it
needs no benchmark:

```go
s := strconv.Itoa(n)
```

---

## Avoid Repeated String-to-Byte Conversions

For a measured repeated-conversion cost, reuse the bytes outside the loop.
The compiler may already eliminate the conversion allocation for a concrete
writer, so compare the actual call site:

```go
data := []byte("Hello world")
for b.Loop() {
    w.Write(data)
}
```

---

## Prefer Specifying Container Capacity

Preallocate when the final size is known at the call site (`len(files)`, a fixed loop bound); otherwise measure before guessing a capacity — an oversized estimate retains memory the workload never uses.

---

## Pass Values

A pointer parameter is not a speed fix: value versus pointer parameters belong to [go-functions](../go-functions/SKILL.md#pointers-to-interfaces).

---

## String Concatenation

Build in a loop with `strings.Builder`, calling `Grow(n)` first when the final size is known.

---

## Retained Substrings

A long-lived substring can keep a large input allocation alive. When profiling
shows this retention, copy just the part that must survive the operation:

```go
id := strings.Clone(record[:cut])
```

Keep a plain substring for short-lived use; cloning every parsed string adds
allocations and can make memory use worse. Copy at the retention boundary,
not at every intermediate step. `strings.Clone` returns equal text in its own
allocation (except the empty string), so the small retained value no longer
keeps the large input alive. See [strings.Clone](https://pkg.go.dev/strings#Clone).

### Writing to an existing destination

When writing to an `io.Writer`, use `fmt.Fprintf` directly instead of building a
temporary string with `fmt.Sprintf`. When appending to a `[]byte` already in
hand, `buf = fmt.Appendf(buf, ...)` skips the string as well.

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

`go test -run '^$' -bench <name> -o .perf-snap/pkg.test -cpuprofile .perf-snap/cpu.prof ./path/to/pkg`
(step 2's `.perf-snap/` keeps the test binary and the profile out of the
packages, with paths resolved from the project root), then
`go tool pprof -top -cum .perf-snap/cpu.prof`; the row decides the class of
fix:

| The profile shows | The time goes to | First move |
|---|---|---|
| a package function and what it calls: `slices.Index`, `strings.Fields`, `regexp.Compile`, a parse per call | repeated or superlinear work | do it once where its input changes; a set in place of a scan |
| `runtime.mallocgc` above about 15% cumulative, or `gcBgMarkWorker` and `gcAssistAlloc` above about 5% | allocation and GC | `-memprofile`, then `pprof -sample_index=alloc_space`; fewer values on the heap per call |
| `runtime.gcDrain` (`scanObject`, `scanSpan` under it) high while allocs/op is low | marking a large, pointer-dense live heap | values instead of `*T` in long-lived slices and maps, indexes instead of pointer links |
| `sync.(*Mutex).Unlock` at the top of a `-mutexprofile`, or `sync.(*Mutex).Lock` in a `-blockprofile`, of a `RunParallel` benchmark | contention | a shorter critical section; per-key state behind a read-mostly map ([go-concurrency](../go-concurrency/SKILL.md)) |
| total samples far below the profile's duration | waiting on I/O, a round trip per item, or a lock | an existing batch API; [go-database](../go-database/SKILL.md) for a query per row |
| a syscall (`syscall.Write`, `Syscall6`) at the top | one system call per small read or write | count calls per op: a `bufio.Writer`/`bufio.Reader` or one batched call is class 1; decline only when each unit of work already makes one call |
| `crypto/*` or `compress/*` doing the payload's own work, set up once | work the platform already does at speed | nothing in this code: report the share and decline |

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

`GOMAXPROCS` follows the cgroup CPU limit, so `go.uber.org/automaxprocs` is a
dependency to remove, as its own change
([MODERNIZATION.md](../go-code-refactor/references/MODERNIZATION.md)). The
removal changes the value under a small or fractional limit: the runtime
rounds the limit up and stays at 2 or more on a machine with two CPUs or
more, where `automaxprocs` rounded down to at least 1 — a 1.5-CPU container
goes from 1 to 2. The runtime reads the CPU limit, not the request, and a
`GOMAXPROCS` variable or call turns its automatic updates off
(`go doc runtime.GOMAXPROCS`).

The garbage collector's settings belong to the process, not to a package:
library code never calls `debug.SetGCPercent`, `debug.SetMemoryLimit`,
`runtime.GOMAXPROCS`, or `runtime.GC`. A `GOGC` value is a deployment
recommendation, measured against the unchanged snapshot with
`--verdict DIR --new-env GOGC=200`. `GOMEMLIMIT` goes where the process owns
its container's memory, 5–10% under the limit, and never to avoid an
out-of-memory kill in a process already close to that limit: it trades the
kill for a severe slowdown, where a higher limit or a lower `GOGC` does not
([gc-guide](https://go.dev/doc/gc-guide)). Inherited tuning is re-measured
against the current collector, not carried over.

Profile-guided optimization is a build input, not a code change: a merged
CPU profile from production saved as `default.pgo` in the main package's
directory is used by `go build` (`-pgo=auto`, the default),
typically for 2–14%. A microbenchmark's profile is a poor source: it
exercises one small part of the program
([go.dev/doc/pgo](https://go.dev/doc/pgo)).

## Related Skills

- [go-data-structures](../go-data-structures/SKILL.md): slices, maps, arrays and their allocation semantics.
- [go-concurrency](../go-concurrency/SKILL.md): parallel work, `sync.Pool` for buffers.
- [go-database](../go-database/SKILL.md): a query per row, pools, and batching when the time is a round trip.
- [go-http](../go-http/SKILL.md): client reuse and timeouts when the time is waiting on a service.
- [go-style-core](../go-style-core/SKILL.md): whether an optimization is worth its readability cost.
- [go-troubleshooting](../go-troubleshooting/SKILL.md): a slow, leaking, or hanging program with no named hot path yet; profile capture and the symptom catalog live there.
