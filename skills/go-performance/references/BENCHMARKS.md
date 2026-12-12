# Benchmark Methodology

> Sources: https://pkg.go.dev/testing#hdr-Benchmarks; https://pkg.go.dev/golang.org/x/perf/cmd/benchstat
> Authority: advisory; `testing.B` semantics normative
> Last verified: 2026-10-22

## Contents

- [Match the workload](#match-the-workload)
- [Experiment record](#experiment-record)
- [Writing Benchmarks](#writing-benchmarks)
- [Using benchstat for Comparison](#using-benchstat-for-comparison)
- [Profiles from Benchmarks](#profiles-from-benchmarks)
- [Common Mistakes](#common-mistakes)

## Match the workload

Keep the request mix, input sizes and distribution, concurrency, CPU quota,
memory limit and dependency state comparable. Match the measurement budget
and warm-up. Separate cold misses from warm hits and reset mutable fixtures
between runs. A snapshot freezes test files but cannot reset a database or
an external cache. Rebaseline if conditions drift.

Check completed work too. Count rows, writes and errors on both sides. A
faster run that stopped processing half the batch failed the comparison.

## Experiment record

Use the existing issue, PR draft or final report. Include the workload,
test result and verdict line for each experiment. For example, on the same
single-row parser with one worker, a summary might read

| Hypothesis | Before → after | Decision | Evidence |
|---|---|---|---|
| Pool scratch space | 840 → 825 ns/op | Drop | Second noisy verdict, tests pass |
| Reserve known capacity | 840 → 610 ns/op | Keep | Significant gain, tests pass |
| Skip malformed rows | 610 → 490 ns/op | Reject | Error contract test fails despite measured gain |

## Writing Benchmarks

Go benchmarks use the `testing.B` type and live in `_test.go` files. Function
names must start with `Benchmark`. Use `b.Loop()`: unlike `b.N` loops,
it keeps the loop body from being optimized away without blocking inlining in
the body, so the body compiles as the caller's code does.

```go
func BenchmarkStrconv(b *testing.B) {
    n := 123456789
    for b.Loop() {
        strconv.Itoa(n)
    }
}

func BenchmarkFmtSprint(b *testing.B) {
    n := 123456789
    for b.Loop() {
        _ = fmt.Sprint(n) //nolint:perfsprint // the slower form is the one measured; `_ =` because vet's unusedresult reports a bare fmt.Sprint
    }
}
```

Key rules:
- Use `b.Loop()`. You will still meet `for i := 0; i < b.N; i++` in existing
  benchmarks — read it, but do not write it in new code
- Inside `for b.Loop()` results stay live without a sink. A `b.N` loop or
  `RunParallel` needs a package-level sink (`var sink T`), not `_ = f(x)`,
  which lets the compiler delete an inlined call (see Compiler Elision below)
- Live is not heap-allocated: a result that never leaves the loop can stay on
  the stack, so store it where the real caller would (`sink = data`), and when
  B/op is 0 check `go test -gcflags=-m` for `does not escape`
- `b.Loop()` resets the timer on its first call, so setup before the loop is
  excluded automatically; `b.ResetTimer()` is for `b.N` loops, and a
  `b.StopTimer()` carried over before the loop fails the benchmark with
  `B.Loop called with timer stopped`
- `b.N` is 0 inside the loop and the iteration count only after `b.Loop()` has
  returned false, so a benchmark that sizes a fixture by `b.N` is restructured
  — a constant size, or a fixture built per iteration — not translated line by
  line
- Use `b.ReportAllocs()` or the `-benchmem` flag for allocation tracking

### Sub-benchmarks

```go
var sinkStr string

func BenchmarkConvert(b *testing.B) {
    for _, size := range []int{10, 100, 1000} {
        b.Run(fmt.Sprintf("size=%d", size), func(b *testing.B) {
            data := make([]byte, size)
            for b.Loop() {
                sinkStr = string(data) // _ = string(data) is 0 B/op at size=10
            }
        })
    }
}
```

---

## Using benchstat for Comparison

```bash
go get -tool golang.org/x/perf/cmd/benchstat@latest   # only when the task asks to add the tool: it edits go.mod
go tool benchstat old.txt new.txt
```

A verdict needs no benchstat: `bench-compare.sh --verdict` computes its own
statistics, and the gate never adds a tool to `go.mod` to make a check run.

`bench-compare.sh` runs `go tool benchstat` when `go.mod` declares the tool,
otherwise a `benchstat` on `PATH`; with neither it prints raw lines and says
the comparison was skipped.

### Interpreting benchstat Output

One table per unit (`sec/op`, then `B/op` and `allocs/op` with `-benchmem`);
the `sec/op` table from a go1.27.1 run where `Format` switched from
`fmt.Sprint` to `strconv.Itoa` and `Parse` did not change:

```
         │   old.txt    │               new.txt               │
         │    sec/op    │   sec/op     vs base                │
Format-8   106.85n ± 3%   44.18n ± 5%  -58.66% (p=0.000 n=10)
Parse-8     12.79n ± 6%   12.71n ± 4%        ~ (p=0.383 n=10)
geomean     36.97n        23.70n       -35.90%
```

- **Value ± %**: the median and its 95% confidence interval
- **vs base**: change of the median from the first file (negative = faster),
  with the p-value and the samples per file; `~` means no significant
  difference at p < 0.05, and the row gives no percentage
- **geomean**: geometric mean of the column across benchmarks

Tips:
- Always use `-count=10` or higher for reliable results
- A small p-value is evidence under the sampling assumptions; it does not
  exclude drift, biased inputs, or interference from other workloads
- Perf-only changes use a `perf(scope):` subject and paste the verdict or
  benchstat table plus hardware context (`goos`/`goarch`/`cpu`) in the body.

---

## Profiles from Benchmarks

A benchmark says how much; a profile says where. Capture both from the same
run, then read the profile with `go tool pprof`:

```bash
out=${TMPDIR:-/tmp}   # -o and absolute paths keep pkg.test and profiles out of the tree
go test -run '^$' -bench=BenchmarkHotPath -o "$out/pkg.test" -cpuprofile="$out/cpu.prof" -memprofile="$out/mem.prof" ./path/to/pkg
go tool pprof -top -cum "$out/cpu.prof"   # or: -sample_index=alloc_space "$out/mem.prof"
go test -run '^$' -bench=BenchmarkHotPath -o "$out/pkg.test" -mutexprofile="$out/mutex.prof" -blockprofile="$out/block.prof" ./path/to/pkg
```

The mutex profile records the holder's stack at `sync.(*Mutex).Unlock`; the
waiters' `sync.(*Mutex).Lock` appears only in the block profile.

The CPU profile's header gives `Duration` and `Total samples`. Samples well
below the duration on a single-goroutine benchmark mean the time is spent
off the CPU — I/O, a round trip, a lock — and the block profile, not the CPU
profile, says where. Contention shows only in a `RunParallel` benchmark, and
`-cpu=1,4,8` shows whether a fix holds as the CPUs grow.

Profiling a running service, `pprof` endpoints, execution traces, and reading
the output belong to
[go-troubleshooting](../../go-troubleshooting/references/DIAGNOSTIC-TOOLS.md).
After each change `bench-compare.sh --verdict` measures the gain
([the speed loop](../SKILL.md#benchmarking-and-profiling)); `benchstat` reads a
refactor's `--save`/`--baseline` comparison. Then re-profile for the next
bottleneck.

---

## Common Mistakes

| Shortcut | Check first |
|---|---|
| “A pointer saves a copy.” | Inspect escape decisions at the caller and compare allocations. |
| “More goroutines will help.” | Measure idle CPU and contention at realistic concurrency. |
| “Just cache it.” | Measure repeated load cost and establish acceptable staleness. |
| “Raise the pool limit.” | Separate pool waits from execution and find what holds connections. |
| “The benchmark passed.” | Check behavior tests and compare the metric behind the original request. |

### Compiler Elision with `b.Loop`

In the exact `for b.Loop() { ... }` form, the compiler keeps arguments and
results of calls, and variables assigned inside the loop, alive.

That guarantee does not cover manual `b.N` loops or `RunParallel`. In a `b.N`
loop assign the result to a package-level sink (`sink = expensiveFunc()`); in
`RunParallel` keep the sink per goroutine and store it once after the loop,
because goroutines writing one plain variable race:

```go
var sinkParallel atomic.Int64

func BenchmarkWorkParallel(b *testing.B) {
    b.RunParallel(func(pb *testing.PB) {
        var last int64
        for pb.Next() {
            last = expensiveFunc()
        }
        sinkParallel.Store(last)
    })
}
```

See [B.Loop](https://pkg.go.dev/testing#B.Loop).

## Match evidence to the target

For tail latency compare p95 and p99 at the same arrival rate and error
budget. Correlate slow requests with traces. For lock waits compare blocking
time per operation under the same contention. For memory distinguish peak
live heap after collection from total allocated bytes per request. A lower
CPU percentage alone establishes none of those outcomes.
