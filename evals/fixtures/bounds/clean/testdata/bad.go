package bad

import (
	"io"
	"net/http"
)

func whole(resp *http.Response) ([]byte, error) {
	return io.ReadAll(resp.Body) // readall-response-body if this directory were scanned
}
