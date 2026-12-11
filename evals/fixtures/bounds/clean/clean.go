// Package boundsclean holds the bounded twin of each check-bounds.sh rule;
// the script reports nothing here.
package boundsclean

import (
	"compress/gzip"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/xuri/excelize/v2"
	"golang.org/x/sync/errgroup"
)

const (
	maxBody = 64 << 10
	maxRows = 10_000
	maxSize = 100
)

var errTooLarge = errors.New("too large")

func fetch(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBody {
		return nil, errTooLarge
	}
	return body, nil
}

func inflate(r io.Reader) ([]byte, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(io.LimitReader(zr, maxBody+1))
}

// handleEcho reads its own request body: the cap on it is the server's
// middleware, which the script cannot see, so r.Body is not reported.
func handleEcho(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	_, _ = w.Write(body) // headers are sent; a failed write is the client's disconnect
}

func importCSV(r io.Reader) ([][]string, error) {
	cr := csv.NewReader(r)
	var rows [][]string
	for len(rows) < maxRows {
		row, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return nil, errTooLarge
}

func importXLSX(r io.Reader) (int, error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 32 << 20})
	if err != nil {
		return 0, err
	}
	defer f.Close()
	rows, err := f.Rows("Sheet1")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() && n < maxRows {
		n++
	}
	return n, nil
}

func notifyAll(ctx context.Context, ids []string) error {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(8)
	for _, id := range ids {
		g.Go(func() error { return notify(ctx, id) })
	}
	return g.Wait()
}

func handlePage(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("size"))
	if err != nil || n < 1 || n > maxSize {
		http.Error(w, "bad size", http.StatusBadRequest)
		return
	}
	items := make([]string, 0, n)
	_ = items
}

func fetchInternal(resp *http.Response) ([]byte, error) {
	// check-bounds:ok internal service; the proxy in front of it caps the body
	return io.ReadAll(resp.Body)
}

func notify(context.Context, string) error { return nil }
