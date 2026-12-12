// Package style holds one deliberate violation per golangci-lint linter
// named in CHECK-MAP.md.
package style

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync"
)

// Color is an enum.
type Color int

// Colors.
const (
	Red Color = iota
	Green
)

// Holder stores a context (containedctx).
type Holder struct {
	ctx context.Context
}

// Ctx returns it.
func (h Holder) Ctx() context.Context { return h.ctx }

// Ignore drops an error (errcheck).
func Ignore(b []byte) {
	var v any
	json.Unmarshal(b, &v)
}

// IsEOF compares with == (errorlint).
func IsEOF(err error) bool { return err == io.EOF }

// Swallow returns nil after a failed check (nilerr).
func Swallow() error {
	if _, err := os.Stat("x"); err != nil {
		return nil
	}
	return errors.New("exists")
}

// Get leaves the body open (bodyclose) and has no context (noctx).
func Get() (int, error) {
	resp, err := http.Get("https://example.com")
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}

// Rows never closes rows (sqlclosecheck) or checks rows.Err (rowserrcheck).
func Rows(ctx context.Context, db *sql.DB) (int, error) {
	rows, err := db.QueryContext(ctx, "SELECT 1")
	if err != nil {
		return 0, err
	}
	n := 0
	for rows.Next() {
		n++
	}
	return n, nil
}

// Print writes to stdout (forbidigo).
func Print() { fmt.Println("debug") }

// Suppressed hides a finding without a reason (nolintlint).
func Suppressed() int {
	return 1 //nolint:all
}

// Lock copies a mutex (govet copylocks).
func Lock(mu sync.Mutex) { _ = mu }

// Log uses a dynamic message (sloglint).
func Log(user string) { slog.Info("user " + user) }

// Name misses a case (exhaustive).
func Name(c Color) string {
	switch c {
	case Red:
		return "red"
	}
	return ""
}

// Branchy is complex (gocyclo).
func Branchy(a, b, c, d int) int {
	if a > 0 && b > 0 {
		return 1
	}
	if c > 0 || d > 0 {
		return 2
	}
	return 3
}

func ExportedNoDoc() {} // revive exported

// userId breaks initialisms (revive var-naming) and its comment has no period (godot)
var userId = 1

// StyleClient repeats the package name.
type StyleClient struct{}

// Lookup puts the context last and discards it on the next call.
func Lookup(db *sql.DB, ctx context.Context) error {
	if err := db.PingContext(context.Background()); err != nil {
		return fmt.Errorf("ping: %v", err)
	}
	slog.Info("connected", "requestID", "example")
	return nil
}
