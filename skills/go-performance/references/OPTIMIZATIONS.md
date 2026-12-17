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

Preallocate when the caller knows the final size (`len(files)`, fixed loop
bound). Otherwise measure first. Excess capacity retains unused memory.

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

Use a plain substring for short-lived values. Copy only at the retention boundary.
Cloning intermediate strings adds allocations. `strings.Clone` gives nonempty
text its own storage and allows the large input to become unreachable.
See [strings.Clone](https://pkg.go.dev/strings#Clone).

### Writing to an existing destination

When writing to an `io.Writer`, use `fmt.Fprintf` directly instead of building a
temporary string with `fmt.Sprintf`. When appending to a `[]byte` already in
hand, `buf = fmt.Appendf(buf, ...)` skips the string as well.

## Read the Profile

`go test -run '^$' -bench <name> -o .perf-snap/pkg.test -cpuprofile
.perf-snap/cpu.prof ./path/to/pkg`. Step 2's `.perf-snap/` keeps the test binary
and the profile out of the packages, with paths resolved from the project root.
Then run `go tool pprof -top -cum .perf-snap/cpu.prof`. The row decides the class
of fix:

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

**CPU limits**

Remove `go.uber.org/automaxprocs` as a separate change
([MODERNIZATION.md](../../go-code-refactor/references/MODERNIZATION.md)).
`GOMAXPROCS` follows the cgroup CPU limit. Check small or fractional quotas.

- The runtime rounds up and stays at 2 or more on machines with at least two
  CPUs. `automaxprocs` rounded down to at least 1. A 1.5-CPU quota moves
  from 1 to 2.
- The runtime reads the CPU limit, independently of the CPU request.
  Setting `GOMAXPROCS` by environment or function disables automatic updates.
  See `go doc runtime.GOMAXPROCS`.

**Garbage collection**

- Keep tuning in the process. Never call `debug.SetGCPercent`,
  `debug.SetMemoryLimit`, `runtime.GOMAXPROCS` or `runtime.GC` from a library.
- Remeasure inherited settings with the current collector. To recommend a
  deployment value for `GOGC`, compare against the unchanged snapshot with
  `--verdict DIR --new-env GOGC=200`.
- If the process owns its container memory, allow 5–10% headroom when
  setting `GOMEMLIMIT`. Never set `GOMEMLIMIT` to avoid an out-of-memory kill
  when memory use already approaches the container limit. It replaces the
  kill with a severe slowdown. Raise the container limit or lower `GOGC`
  instead ([gc-guide](https://go.dev/doc/gc-guide)).

**Profile-guided optimization**

Merge production CPU profiles into `default.pgo` in the main package directory.
The default `go build` option `-pgo=auto` uses this build input.
Typical gains are 2–14%. Avoid a microbenchmark profile because it covers
only a small part of the program ([go.dev/doc/pgo](https://go.dev/doc/pgo)).
