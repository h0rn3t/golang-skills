# Read for allocation changes and regression guards

> Sources: project workflow, Go 1.27 standard library and linked owner guidance.
> Authority: project policy for examples and workflow.
> Last verified: 2026-12-12

### Allocation Traps

Measure with `testing.AllocsPerRun`. Check these common causes of allocations.

- Pool `*bytes.Buffer` or `*[]byte`. With `sync.Pool` of `[]byte`, every
  `Put` boxes the slice header (1 alloc/op, staticcheck SA6002).
- For two or three pieces, `strings.Builder` followed by `[]byte(b.String())`
  costs 2 allocations. In this comparison `+` costs 1 and two
  `io.WriteString` calls cost 0.
- Use `-gcflags=-m` to explain the cost. Check `allocs/op` for the count.
  Even with `does not escape`, `make([]byte, n)` can allocate above 32 bytes.
  Inlining can eliminate a callee's `moved to heap` allocation.

Use `AppendX(dst []byte, ...) []byte` to reuse the caller's `buf[:0]`.
Preserve the number and order of calls to a caller's `io.Writer`.
A writer may fail on the third call. Keep separate writes for the header,
each row and the trailer. Reuse the buffer with `buf = appendRow(buf[:0], r)`
followed by `w.Write(buf)`.

[ZERO-ALLOCATION.md](ZERO-ALLOCATION.md) has the escape causes,
how to read `-m`, and the allocation loop.

### Allocation Guard

Test the allocation count after an accepted improvement. Run the test alone
without `-race`. `AllocsPerRun` counts allocations across goroutines and
panics in parallel tests. The race detector can drop pooled objects.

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
