// Package missed holds violations that the checks named in CHECK-MAP.md do
// not report. TestCheckMapMissedForms fails when a check starts to see one.
package missed

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// ServeAll listens on every interface: G102 reads only net.Listen.
func ServeAll(h http.Handler) error {
	srv := &http.Server{Addr: ":8080", Handler: h, ReadHeaderTimeout: time.Second}
	return srv.ListenAndServe()
}

// ListenAll listens on every interface through net.ListenConfig.
func ListenAll(ctx context.Context) (net.Listener, error) {
	var lc net.ListenConfig
	return lc.Listen(ctx, "tcp", ":8080")
}

// Debug exposes pprof by an explicit route: G108 reads only the blank import.
func Debug(mux *http.ServeMux) {
	mux.HandleFunc("/debug/pprof/", pprof.Index)
}

// Find builds SQL by concatenation: G202 does not read PrepareContext.
func Find(ctx context.Context, db *sql.DB, name string) (*sql.Stmt, error) {
	return db.PrepareContext(ctx, "SELECT id FROM users WHERE name = '"+name+"'")
}

// Create makes a file with mode 0666 before umask: G302 and G306 read a mode argument.
func Create(path string) (*os.File, error) {
	return os.Create(path) // #nosec G304
}

// Count drops an error with the blank identifier, which errcheck accepts.
func Count(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// Run hides a finding with a bare directive that nolintlint does not read.
func Run(ctx context.Context, name string) error {
	return exec.CommandContext(ctx, name).Run() // #nosec
}
