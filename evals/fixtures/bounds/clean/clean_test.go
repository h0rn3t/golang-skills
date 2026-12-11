package boundsclean

import (
	"io"
	"net/http"
	"testing"
)

// A test reads a test server's response whole; _test.go files are skipped.
func TestFetchWhole(t *testing.T) {
	var resp *http.Response
	if resp == nil {
		t.Skip("fixture")
	}
	_, _ = io.ReadAll(resp.Body) // readall-response-body if test files were scanned
}
