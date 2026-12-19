// Package banned holds a print call in library code.
package banned

import (
	"fmt"
	"io"
)

// Report prints to stdout.
func Report(n int) {
	fmt.Println("count", n)
}

// ReportTo writes to the writer the caller gives.
func ReportTo(w io.Writer, n int) error {
	_, err := fmt.Fprintln(w, "count", n)
	return err
}
