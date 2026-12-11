---
name: go-performance
description: Use when optimizing slow or performance-critical Go code, allocations, string concatenation in loops, or benchmarks. Also use when writing or reviewing a cache, including implementing one from a stub — its key, its expiry, and how a miss loads. Concurrent code patterns belong to go-concurrency.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Performance Patterns

## Resource Routing

- `scripts/bench-compare.sh` - Run when comparing benchmark results, saving baselines, or producing JSON benchmark metadata.
- `scripts/bench-verdict.go` - The statistics helper `bench-compare.sh --verdict` builds and calls; `scripts/bench-verdict_test.go` holds its unit tests. Neither is run or read directly.
- `references/BENCHMARKS.md` - Read when writing benchmarks, comparing workloads, recording experiments, using benchstat, or profiling with pprof.
- `references/STRING-OPTIMIZATION.md` - Read when optimizing concatenation or memory retained by substrings.
- `references/ZERO-ALLOCATION.md` - Read when the profile shows allocation and GC, or a hot path must reach 0 allocs/op: reading `-gcflags=-m`, escape causes, append-style APIs, pooling traps.
- `references/RUNTIME.md` - Read when setting `GOMAXPROCS`, `GOGC`, `GOMEMLIMIT`, or a PGO profile, or removing `automaxprocs`.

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

## Caching

> **Normative**: Cache what a profile shows is expensive and read far more
> often than it changes. A cached fast call buys nothing and adds a staleness
> bug.

- **The key is every input the answer depends on**: the tenant, caller,
  locale, or permissions it was computed for, including those that arrive in
  `ctx`. A key of the user ID alone serves one tenant's record to another.
  A loader that dedups within one request (a GraphQL DataLoader) is built per
  request; shared by the process, it is a cache with no tenant in its key.
- **One expiry rule, stated.** The TTL is the staleness the caller accepts. A
  balance, a permission, or stock at checkout is not cached. A failed load is
  returned and not kept. A write deletes the key after its transaction
  commits and never stores the value it was handed: two writers that commit
  in one order and set the cache in the other keep the older value until the
  TTL. Only a load fills.
- **Concurrent misses share one load**, or a cold hot key sends every waiting
  request to the origin at once. Use `golang.org/x/sync/singleflight` where the
  module already requires `golang.org/x/sync`, otherwise the in-flight entry
  below. The lock guards the map and is never held across the load, so one
  slow key does not stall the rest. The load takes the first caller's `ctx`
  values but not its cancellation (`context.WithoutCancel`), so a caller that
  leaves fails no other waiter, and `load` sets its own deadline; the entry is
  finished in a `defer`, so a panicking `load` does not leave its key loading
  for good.
- **Bounded**: a cap on the entry count, or a sweep of expired entries; a key
  space the code does not bound (user IDs, query strings) needs one, since
  replacing an expired entry on its next read never frees a key that is not
  read again. A map that only grows is a leak, and a swept one keeps its
  peak table: [go-data-structures](../go-data-structures/SKILL.md#a-map-never-shrinks).
  Interning repeated values is `unique.Make`; a map of `weak.Pointer`
  is not a cache, since its entries die at the next
  GC and its keys stay unless `runtime.AddCleanup` deletes them.

```go
type rateKey struct{ tenant, pair string } // every input the rate depends on
type entry struct {
	done chan struct{} // closed once rate and err are set
	rate float64
	err  error
	at   time.Time // zero while loading
}
type Rates struct {
	load    func(ctx context.Context, key rateKey) (float64, error)
	ttl     time.Duration
	mu      sync.Mutex         // guards entries; never held across load
	entries map[rateKey]*entry // bounded: tenants times currency pairs
}
func (r *Rates) Get(ctx context.Context, key rateKey) (float64, error) {
	r.mu.Lock()
	e, ok := r.entries[key]
	if ok && (e.at.IsZero() || time.Since(e.at) < r.ttl) {
		r.mu.Unlock()
		select {
		case <-e.done:
			return e.rate, e.err
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	e = &entry{done: make(chan struct{}), err: errors.New("rates: load panicked")}
	r.entries[key] = e
	r.mu.Unlock()
	defer func() { // also after a panic in load: waiters wake, the key is retried
		r.mu.Lock()
		e.at = time.Now()
		if e.err != nil && r.entries[key] == e {
			delete(r.entries, key) // a failed load is not kept; a newer entry for key is not ours
		}
		r.mu.Unlock()
		close(e.done)
	}()
	e.rate, e.err = r.load(context.WithoutCancel(ctx), key) // its values, not its cancel
	return e.rate, e.err
}
```

---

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

   Run this and the verdict from the project root, each alone in its own Bash
   call: no `cd`, `&&`, shell variable, or `echo $?` — the host asks approval
   for those, and the script prints its own `verdict:` line. `.perf-snap/` is
   ignored by `go` patterns; delete it after the report.

3. **Profile the benchmark and name where the time is**, as
   [Read the Profile](#read-the-profile) says. The function a request names
   ("X looks slow", "speed up X") is a guess this step checks, not the
   target: under 5% of the profile it stays as it is however wasteful it
   reads — making it free saves less than 5% — and the report gives its share
   and where the time went instead.
4. **One change, from the cheapest class** in [Fix Order](#fix-order).
5. **The verdict decides the measured gain.** Run serially, never beside another benchmark.

   ```bash
   bash "<installed-skill-dir>/scripts/bench-compare.sh" --verdict .perf-snap/1 --filter '^BenchmarkX$' ./path/to/pkg
   ```

   With the same `--filter`, the verdict judges the path the request is
   about: every other benchmark of the package costs about 25 s at the
   defaults and raises the bar each row must clear. The cost is per matching
   row, sub-benchmarks included: N rows take about N × 25 s, so past four
   name one sub-benchmark in `--filter` or give the call a timeout above the
   host's default (120 s in Claude Code).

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

### Read the Profile

`go test -run '^$' -bench <name> -o .perf-snap/pkg.test -cpuprofile .perf-snap/cpu.prof ./path/to/pkg`
(step 2's `.perf-snap/` keeps the test binary and the profile out of the
packages, and a path with no shell variable needs no approval), then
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

Each looks like an allocation fix and adds one (`testing.AllocsPerRun`):

- `sync.Pool` of `[]byte`: every `Put` boxes the slice header, 1 alloc/op
  (staticcheck SA6002). Pool `*bytes.Buffer` or `*[]byte`.
- `strings.Builder` for two or three pieces, then `[]byte(b.String())`:
  2 allocs where `+` costs 1 and two `io.WriteString` calls cost 0.
- `-gcflags=-m` gives the reason, not the count: `does not escape` still
  allocates a `make([]byte, n)` over 32 bytes, and `moved to heap` in a callee
  is free in a caller that inlines it. `allocs/op` decides.
- The shape that allocates nothing is append-style,
  `AppendX(dst []byte, ...) []byte`, with the caller reusing `buf[:0]`. It
  removes allocations, not writes: on an `io.Writer` the caller passed in,
  the sequence of `Write` calls is behavior (a writer that fails on its third
  call gets the error at the third unit). Code that wrote the header, each
  row, and the trailer separately keeps those writes and reuses one buffer
  per write: `buf = appendRow(buf[:0], r)`, then `w.Write(buf)`.

[ZERO-ALLOCATION.md](references/ZERO-ALLOCATION.md) has the escape causes,
how to read `-m`, and the allocation loop.

### Allocation Guard

A kept allocation win stays won through a test of the count, not of time.
`AllocsPerRun` counts every goroutine's allocations, panics under parallel
tests, and the race detector drops pooled objects, so the test runs alone and
outside `-race`:

```go
//go:build !race

package ledger

import (
	"io"
	"testing"
)

func TestWriteReportAllocs(t *testing.T) {
	rows := sampleRows(t, 100)
	got := testing.AllocsPerRun(20, func() {
		if err := WriteReport(io.Discard, rows); err != nil {
			t.Fatal(err)
		}
	})
	if got > 1 {
		t.Errorf("WriteReport(100 rows) = %v allocs/op, want <= 1: one buffer, not one per row", got)
	}
}
```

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
`maps.Keys`) skip the intermediate slice without a new dependency. JSON is
not such a lever: `encoding/json` already runs on the v2 implementation, and
`encoding/json/v2.Marshal` runs at the same speed, so moving an import to
`encoding/json/v2` measures nothing. The JSON wins are in the call site: pass
a pointer (`json.Marshal(&v)`, `enc.Encode(&v)`) — a struct passed by value
costs one more allocation — one reused
`Encoder` or buffer, a struct in place of `map[string]any`. See [go-packages](../go-packages/SKILL.md) for the
dependency ladder.

---

## Runtime Settings

Process-wide knobs (`GOMAXPROCS` under a cgroup limit, `GOGC`/`GOMEMLIMIT`,
`default.pgo`) are in [RUNTIME.md](references/RUNTIME.md); library code never
calls `debug.SetGCPercent` or the other process-wide setters.

---

## Related Skills

- [go-data-structures](../go-data-structures/SKILL.md): slices, maps, arrays and their allocation semantics.
- [go-concurrency](../go-concurrency/SKILL.md): parallel work, `sync.Pool` for buffers.
- [go-database](../go-database/SKILL.md): a query per row, pools, and batching when the time is a round trip.
- [go-http](../go-http/SKILL.md): client reuse and timeouts when the time is waiting on a service.
- [go-style-core](../go-style-core/SKILL.md): whether an optimization is worth its readability cost.
- [go-troubleshooting](../go-troubleshooting/SKILL.md): a slow, leaking, or hanging program with no named hot path yet; profile capture and the symptom catalog live there.
