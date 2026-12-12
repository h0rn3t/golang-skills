# Read for allocation changes and regression guards

> Sources: project workflow, Go 1.27 standard library and linked owner guidance.
> Authority: project policy for examples and workflow.
> Last verified: 2026-12-12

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

[ZERO-ALLOCATION.md](ZERO-ALLOCATION.md) has the escape causes,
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
