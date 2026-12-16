# Measured optimization choices

> Sources: Go 1.27 standard library and linked owner guidance.
> Authority: project policy and examples.
> Last verified: 2026-12-16

## Contents

- [Prefer strconv over fmt](#prefer-strconv-over-fmt)
- [Avoid Repeated String-to-Byte Conversions](#avoid-repeated-string-to-byte-conversions)
- [Prefer Specifying Container Capacity](#prefer-specifying-container-capacity)
- [Pass Values](#pass-values)
- [String Concatenation](#string-concatenation)
- [Retained Substrings](#retained-substrings)
- [Writing to an existing destination](#writing-to-an-existing-destination)
- [Read the Profile](#read-the-profile)
- [Runtime Settings](#runtime-settings)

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

A pointer parameter is not a speed fix: value versus pointer parameters belong to [go-functions](../../go-functions/SKILL.md#pointers-to-interfaces).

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

## Read the Profile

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
| `sync.(*Mutex).Unlock` at the top of a `-mutexprofile`, or `sync.(*Mutex).Lock` in a `-blockprofile`, of a `RunParallel` benchmark | contention | a shorter critical section; per-key state behind a read-mostly map ([go-concurrency](../../go-concurrency/SKILL.md)) |
| total samples far below the profile's duration | waiting on I/O, a round trip per item, or a lock | an existing batch API; [go-database](../../go-database/SKILL.md) for a query per row |
| a syscall (`syscall.Write`, `Syscall6`) at the top | one system call per small read or write | count calls per op: a `bufio.Writer`/`bufio.Reader` or one batched call is class 1; decline only when each unit of work already makes one call |
| `crypto/*` or `compress/*` doing the payload's own work, set up once | work the platform already does at speed | nothing in this code: report the share and decline |

## Runtime Settings

`GOMAXPROCS` follows the cgroup CPU limit, so `go.uber.org/automaxprocs` is a
dependency to remove, as its own change
([MODERNIZATION.md](../../go-code-refactor/references/MODERNIZATION.md)). The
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
