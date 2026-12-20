# Zero-Allocation Hot Paths

> Sources: https://medium.com/@ksandeeptech07/zero-allocation-in-go-ce29e6a9ffdc (strategies, corrected below); https://go.dev/doc/gc-guide; https://go.dev/wiki/CompilerOptimizations; https://pkg.go.dev/testing#AllocsPerRun
> Authority: advisory; every allocation count below measured with `testing.AllocsPerRun` on Go 1.27.4
> Last verified: 2026-11-26

## Contents

- [When It Applies](#when-it-applies)
- [The Loop](#the-loop)
- [Reading the Escape Report](#reading-the-escape-report)
- [Why a Value Reaches the Heap](#why-a-value-reaches-the-heap)
- [Caller-Owned Buffers](#caller-owned-buffers)
- [Pooling](#pooling)
- [Traps That Add Allocations](#traps-that-add-allocations)

## When It Applies

Target one named path. Start only if one of these conditions applies.

- [Read the Profile](../SKILL.md#read-the-profile) identifies allocation
  and GC costs. Look for `runtime.mallocgc` above about 15% cumulative or
  GC assist and mark workers above about 5%.
- Latency exceeds the target and `GODEBUG=gctrace=1` shows collections in
  the tail.

Stop at the first `keep` that meets the target. Require measured benefit
before you reduce 2 allocs/op to zero.

## The Loop

Follow [Benchmarking and Profiling](../SKILL.md#benchmarking-and-profiling).

1. Run the benchmark with `b.ReportAllocs()`. Measure `allocs/op` on the
   caller's path. A helper's `B/op` measures something else.
2. Capture `-memprofile .perf-snap/mem.prof`. Run
   `go tool pprof -sample_index=alloc_objects -list '<func>' .perf-snap/mem.prof`
   to find objects that incur per-object GC work.
3. Run `go build -gcflags='-m' ./path/to/pkg 2>&1 | grep '<file>.go'`.
   Inspect heap moves in the profiled function. Use `-gcflags='-m=2'`
   for assignment chains.
4. Make [one change](#why-a-value-reaches-the-heap). Run the verdict.
   If only the count improves, report fewer allocations. Claim a speedup
   only if `sec/op` improves.
5. Guard the accepted count with an [allocation test](../SKILL.md#allocation-guard).

## Reading the Escape Report

| `-m` says | Meaning |
|---|---|
| `moved to heap: x` | the variable `x` itself lives on the heap |
| `<expr> escapes to heap` | the value built by that expression is heap-allocated, or boxed into an interface |
| `does not escape` | the compiler proved it can stay on the stack |
| `leaking param: p` | `p` is stored somewhere that outlives the call; the caller's argument escapes |
| `leaking param: p to result ~r0` | `p` flows into the result; whether it escapes is decided at the caller |
| `inlining call to f` | `f`'s body was copied into the caller, which re-runs escape analysis there |

The report is evidence of why, not a count. Two readings it gives wrong
when taken alone:

- **Escape is decided per call site after inlining.** A function returning `&d`
  reports `moved to heap: d`. A caller that inlines it and
  only reads a field allocates nothing. A caller that stores the pointer in a
  global allocates once. Read the report at the caller's line, not the callee's.
- **`does not escape` is not zero.** `make([]byte, n)` with a non-constant `n`
  reports `does not escape`. It still
  allocates when `n` exceeds 32 bytes. Only a small backing array fits the stack
  slot the compiler reserves.

`testing.AllocsPerRun` is the count; `-m` says which line to change.

## Why a Value Reaches the Heap

| Cause | Typical site | Fix that keeps it on the stack |
|---|---|---|
| Stored in an interface | `fmt` arguments, `any` fields, `slog` attrs, an `int` above 255 converted to `any` | a typed API (`strconv.AppendInt`, `slog.Int`), or formatting outside the hot path |
| Outlives the frame | a pointer returned from a function that is not inlined, stored in a struct field, map, global, or channel | return the value (`T`, not `*T`) for small structs; let the caller own the storage |
| Captured by a closure that outlives the call | `go func()`, a callback kept by the callee | pass the value as an argument |
| Size unknown at compile time | `make([]T, n)` above the stack slot; `append` past `cap` | a capacity known at the call site, or a caller-owned buffer |
| Converted across string and `[]byte` and kept | `[]byte(s)` passed to a writer the compiler cannot see; `string(b)` used as a key that is stored | `io.WriteString`; `m[string(b)]` for a lookup (no allocation), a copy only when stored |
| Called through an interface the compiler cannot devirtualize | `w.Write(p)` on an `io.Writer` parameter leaks `p` | accept; a concrete type helps only where the profile names this call |

## Caller-Owned Buffers

The allocation-free API shape in the standard library is append-style: the
function takes `dst []byte`, appends, and returns the extended slice
(`strconv.AppendInt`, `time.Time.AppendFormat`, `fmt.Appendf`). The caller
reuses one buffer across calls; the function allocates only when the
caller's capacity runs out. The function body, as it appears in an
append-style encoder:

```go
func AppendLine(dst []byte, id int, name string) []byte {
	dst = strconv.AppendInt(dst, int64(id), 10)
	dst = append(dst, ' ')
	dst = append(dst, name...)
	return append(dst, '\n')
}
```

The caller resets the length and keeps the array:
`buf = AppendLine(buf[:0], id, name)` followed by `w.Write(buf)` is 0
allocs/op once `buf` has grown to the line length.

Preserve the number and order of writes to a caller's `io.Writer`.
Reuse the buffer between writes for the header, each row and the trailer.
Streams and logs may expose intermediate output. A writer may fail on its
second call. One combined write hides that error even when output tests pass.

Combine writes only as a separate change when the code owns the file or
socket and the profile identifies the system call.

## Pooling

Consider a pool only for short-lived request objects that are large or costly to
build. First try moving the buffer to the caller or outside the loop. The pattern,
the size cap on return, and the copy-out
before `Put` are owned by
[BUFFER-POOLING.md](../../go-concurrency/references/BUFFER-POOLING.md#production-alternative).
Two allocation-specific rules:

- **Pool pointers, never slices.** `pool.Put(buf)` with a `[]byte` boxes the
  slice header into `any`: 1 alloc/op on every `Put`, the cost the pool
  existed to remove (staticcheck SA6002). Store `*bytes.Buffer` or
  `*[]byte` and write back `*bp = buf[:0]` before `Put`.
- **Nothing obtained from the pool is used after `Put`.** The next `Get` can expose
  live data. Check for a returned slice, a string made
  with `unsafe.String` over the buffer, or a request body the transport still
  reads.

## Traps That Add Allocations

Each was measured on 1.27 against the version it was meant to improve:

- **`strings.Builder` followed by `[]byte(b.String())`.** Compare the costs of writing `"Hello, " + name` in this example.

  | Implementation | Allocations per operation |
  |---|---:|
  | `strings.Builder` followed by `[]byte(b.String())` | 2 |
  | String concatenation with `+` | 1 |
  | Two `io.WriteString` calls | 0 |

  Use a builder for many pieces in a loop. Avoid it for two pieces or when you convert the result back to bytes.
- **`sync.Pool` of `[]byte`**: see [Pooling](#pooling).
- **A fixed buffer can truncate input.** With a 1024-byte buffer, `copy(buf, input)` drops all bytes after byte 1024.
  Use `append(buf[:0], input...)` to reuse the buffer. It keeps the existing capacity and grows when necessary.
- **`fmt` in a loop declared allocation-free.** `fmt.Printf("%d", n)` boxes
  `n` into `any` and allocates for values above 255.
- **`r.URL.Query()` in a handler.** It parses the whole query into a fresh
  `url.Values` map on every call; the concatenation beside it is not the cost.
  Call it once per request, and only where the profile names it.
- **Preallocating where the size is a guess.** An oversized capacity retains
  memory the workload never uses; the rule is in
  [Prefer Specifying Container Capacity](OPTIMIZATIONS.md#prefer-specifying-container-capacity).
