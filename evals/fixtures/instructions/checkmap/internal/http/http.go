// Package http holds one deliberate violation per HTTP-facing gosec rule
// named in CHECK-MAP.md. The taint rules follow a request value through a
// named function, not through a closure, so each sink has its own handler.
package http

import (
	"compress/gzip"
	"database/sql"
	"encoding/gob"
	"encoding/json"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	_ "net/http/pprof" // G108
	"os"
	"os/exec"
	"strings"
	texttemplate "text/template"
)

// Session carries a secret field (G117 when marshaled).
type Session struct {
	APIKey string `json:"api_key"`
}

// Dump marshals the secret field (G117).
func Dump(s Session) ([]byte, error) { return json.Marshal(s) }

// Serve has no ReadHeaderTimeout (G112) and no timeouts at all (G114).
func Serve() error {
	srv := &http.Server{Addr: ":8080"}
	go func() { _ = srv.ListenAndServe() }()
	return http.ListenAndServe(":8081", nil)
}

// Unzip copies a decompressor without a cap (G110).
func Unzip(dst io.Writer, src io.Reader) error {
	zr, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, zr)
	return err
}

// Cookie misses Secure and HttpOnly (G124).
func Cookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "sid", Value: "x"})
}

// Raw marks input as safe HTML (G203).
func Raw(s string) template.HTML { return template.HTML(s) }

// SQL concatenates a request value into a query (G202, G701).
func SQL(db *sql.DB, r *http.Request) {
	query := "SELECT * FROM users WHERE name = '" + r.URL.Query().Get("name") + "'"
	_, _ = db.Query(query)
}

// Command runs a program on a request value (G204, G702).
func Command(r *http.Request) {
	_ = exec.Command("cat", r.URL.Query().Get("file")).Run()
}

// Open opens a request path (G703).
func Open(r *http.Request) {
	f, err := os.Open(r.URL.Query().Get("file"))
	if err == nil {
		_ = f.Close()
	}
}

// Fetch requests a client URL (G704).
func Fetch(r *http.Request) {
	resp, err := http.Get(r.URL.Query().Get("url"))
	if err == nil {
		_ = resp.Body.Close()
	}
}

// Echo writes a request value to the response (G705).
func Echo(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte(r.URL.Query().Get("name")))
}

// Log writes a request value into a log message (G706).
func Log(r *http.Request) {
	slog.Info("user " + r.URL.Query().Get("user"))
}

// Template parses client text as a template (G708).
func Template(r *http.Request) {
	_, _ = texttemplate.New("t").Parse(r.URL.Query().Get("tpl"))
}

// Decode deserializes client data with gob (G709).
func Decode(r *http.Request) {
	var v struct{ Name string }
	_ = gob.NewDecoder(strings.NewReader(r.FormValue("data"))).Decode(&v)
}

// Redirect follows a client URL (G710).
func Redirect(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, r.URL.Query().Get("next"), http.StatusFound)
}
