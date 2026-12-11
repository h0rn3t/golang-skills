// Package bounds holds one case of each check-bounds.sh rule; the comment at
// the end of a line names the rule the script reports there.
package bounds

import (
	"compress/gzip"
	"context"
	"encoding/csv"
	"io"
	"net/http"
	"strconv"

	"github.com/xuri/excelize/v2"
	"golang.org/x/sync/errgroup"
)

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
	return io.ReadAll(resp.Body) // readall-response-body
}

func inflate(r io.Reader) ([]byte, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr) // readall-decompressed
}

func importCSV(r io.Reader) ([][]string, error) {
	cr := csv.NewReader(r)
	return cr.ReadAll() // csv-readall
}

func importXLSX(r io.Reader) ([][]string, error) {
	f, err := excelize.OpenReader(r) // xlsx-unzip-limit
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.GetRows("Sheet1") // xlsx-getrows
}

func notifyAll(ctx context.Context, ids []string) error {
	g, ctx := errgroup.WithContext(ctx)
	for _, id := range ids {
		g.Go(func() error { return notify(ctx, id) }) // errgroup-unbounded
	}
	return g.Wait()
}

func handleAudit(w http.ResponseWriter, r *http.Request) {
	go audit(r.URL.Path) // goroutine-per-request
	w.WriteHeader(http.StatusNoContent)
}

func handlePage(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("size"))
	if err != nil {
		http.Error(w, "bad size", http.StatusBadRequest)
		return
	}
	items := make([]string, 0, n) // make-unchecked-size
	_ = items
}

func fetchQuiet(resp *http.Response) ([]byte, error) {
	// check-bounds:ok
	return io.ReadAll(resp.Body) // readall-response-body, and the directive above it: suppression-without-reason
}

func notify(context.Context, string) error { return nil }

func audit(string) {}
