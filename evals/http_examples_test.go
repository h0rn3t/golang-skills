package evals_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestHTTPClientExampleEnforcesWholeResponseLimit(t *testing.T) {
	code := exampleBlock(t, "skills/go-http/references/CLIENTS.md", "### Bounded Response Bodies")
	runExampleTest(t, `package example
import ("encoding/json"; "fmt"; "io"; "net/http"; "strings"; "testing")
func decodeResponse(resp *http.Response, dst any) error {
`+code+`
}
func TestResponseLimit(t *testing.T) {
 const object = "{\"state\":\"ready\"}"
 for _, tt := range []struct { name, body string; wantErr bool }{
  {"small", object, false},
  {"exact limit", object + strings.Repeat(" ", (64<<10)-len(object)), false},
  {"one byte over", object + strings.Repeat(" ", (64<<10)-len(object)+1), true},
  {"second object", object + " {}", true},
  {"trailing junk", object + " junk", true},
 } {
  t.Run(tt.name, func(t *testing.T) {
   resp := &http.Response{Body: io.NopCloser(strings.NewReader(tt.body))}
   defer resp.Body.Close()
   var got struct { State string }
   err := decodeResponse(resp, &got)
   if (err != nil) != tt.wantErr { t.Errorf("decodeResponse(%d bytes) error = %v, want error presence %t", len(tt.body), err, tt.wantErr) }
   if !tt.wantErr && got.State != "ready" { t.Errorf("state = %q, want ready", got.State) }
  })
 }
}
`)
}

func TestHTTPHandlerExampleRejectsTrailingJSON(t *testing.T) {
	code := exampleBlock(t, "skills/go-http/references/HANDLERS.md", "## Handler Shape")
	runExampleTest(t, `package example
import ("cmp"; json "encoding/json/v2"; "fmt"; "errors"; "log/slog"; "net/http"; "net/http/httptest"; "strings"; "testing"; "context")
var ErrConflict = errors.New("conflict")
type store struct { calls int; err error; id string }
type User struct { ID, Name, PasswordHash string }
func (s *store) Create(_ context.Context, name string) (User, error) { s.calls++; return User{cmp.Or(s.id, "u1"), name, "secret"}, s.err }
type Server struct { store *store }
`+code+`
func TestUnexpectedErrorIsLoggedNotSent(t *testing.T) {
 var logs strings.Builder
 previous := slog.Default()
 slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
 defer slog.SetDefault(previous)
 const cause = "dial db.internal:5432: refused"
 for name, st := range map[string]*store{
  "store failure":  {err: errors.New(cause)},
  "encode failure": {id: "\xff"},
 } {
  logs.Reset()
  w := httptest.NewRecorder()
  (&Server{store: st}).handleCreateUser(w, httptest.NewRequest("POST", "/users", strings.NewReader("{\"name\":\"ok\"}")))
  if w.Code != 500 || w.Body.String() != "internal error\n" {
   t.Errorf("%s: status=%d body=%q, want 500 with generic text", name, w.Code, w.Body.String())
  }
  if !strings.Contains(logs.String(), "err=") || st.err != nil && !strings.Contains(logs.String(), cause) {
   t.Errorf("%s: log %q lacks the cause", name, logs.String())
  }
 }
}
func TestResponseFields(t *testing.T) {
 s := &Server{store: &store{}}
 w := httptest.NewRecorder()
 s.handleCreateUser(w, httptest.NewRequest("POST", "/users", strings.NewReader("{\"name\":\"ok\"}")))
 if got, want := w.Body.String(), "{\"id\":\"u1\",\"name\":\"ok\"}"; w.Code != 201 || got != want {
  t.Errorf("handler: status=%d body=%s, want 201 and %s (the stored record's PasswordHash stays out)", w.Code, got, want)
 }
}
func TestStoreErrors(t *testing.T) {
 for _, tt := range []struct { err error; status int }{
  {ErrConflict, 409},
  {fmt.Errorf("child: %w",context.DeadlineExceeded),504},
  {context.Canceled,500},
  {errors.New("disk full"), 500},
 } {
  s := &Server{store: &store{err: tt.err}}
  w := httptest.NewRecorder()
  s.handleCreateUser(w, httptest.NewRequest("POST", "/users", strings.NewReader("{\"name\":\"ok\"}")))
  if w.Code != tt.status || strings.Contains(w.Body.String(), tt.err.Error()) {
   t.Errorf("handler with store error %v: status=%d body=%q, want %d without the error text", tt.err, w.Code, w.Body.String(), tt.status)
  }
 }
}
func TestClientGone(t *testing.T) {
 var logs strings.Builder
 previous := slog.Default()
 slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
 defer slog.SetDefault(previous)
 ctx, cancel := context.WithCancel(t.Context())
 cancel()
 s := &Server{store: &store{err: context.DeadlineExceeded}}
 w := httptest.NewRecorder()
 s.handleCreateUser(w, httptest.NewRequestWithContext(ctx, "POST", "/users", strings.NewReader("{\"name\":\"ok\"}")))
 if w.Body.Len() != 0 || w.Header().Get("Content-Type") != "" {
  t.Errorf("handler after client disconnect wrote status=%d body=%q, want nothing", w.Code, w.Body.String())
 }
 if !strings.Contains(logs.String(), "level=DEBUG") || strings.Contains(logs.String(), "level=ERROR") {
  t.Errorf("handler after client disconnect logged %q, want one Debug record", logs.String())
 }
 dctx, dcancel := context.WithTimeout(t.Context(), 0)
 defer dcancel()
 <-dctx.Done()
 s = &Server{store: &store{err: context.DeadlineExceeded}}
 w = httptest.NewRecorder()
 s.handleCreateUser(w, httptest.NewRequestWithContext(dctx, "POST", "/users", strings.NewReader("{\"name\":\"ok\"}")))
 if w.Code != 500 || w.Body.Len() == 0 {
  t.Errorf("handler under an expired request deadline: status=%d body=%q, want a written 500", w.Code, w.Body.String())
 }
}
func TestBody(t *testing.T) {
 for _, tt := range []struct { body string; status, calls int }{
  {"{\"name\":\"ok\"}", 201, 1},
  {"{\"name\":\"ok\"} \n\t", 201, 1},
  {"{\"name\":\"ok\"} garbage", 400, 0},
  {"{\"name\":\"ok\"}]", 400, 0},
  {"{\"name\":\"ok\"}}", 400, 0},
  {"{\"name\":\"ok\"} {}", 400, 0},
  {"{\"name\":\"ok\",\"x\":1}", 400, 0},
  {"{\"Name\":\"ok\"}", 400, 0},
  {"{\"name\":\"ok\",\"name\":\"dup\"}", 400, 0},
  {"null", 400, 0},
  {"{}", 400, 0},
  {"{\"name\":\"ok\"}" + strings.Repeat(" ", 1<<20), 413, 0},
 } {
  t.Run(tt.body[:min(len(tt.body), 30)], func(t *testing.T) {
   s := &Server{store: &store{}}
   w := httptest.NewRecorder()
   s.handleCreateUser(w, httptest.NewRequest("POST", "/users", strings.NewReader(tt.body)))
   if w.Code != tt.status || s.store.calls != tt.calls {
    t.Errorf("handler: status=%d calls=%d, want %d and %d", w.Code, s.store.calls, tt.status, tt.calls)
   }
  })
 }
}
`)
}

// The PATCH recipe keeps absent members as stored, clears a member sent as
// null, and refuses a top-level null, an unknown or storage-only member, and
// a null required member without touching the record — a slice field
// included, which v2 would decode into the record's own array.
func TestHTTPExamplePartialUpdate(t *testing.T) {
	code := exampleBlock(t, "skills/go-http/SKILL.md", "## Partial Updates")
	runExampleTest(t, `package example
import (json "encoding/json/v2"; "net/http"; "net/http/httptest"; "errors"; "reflect"; "slices"; "strings"; "testing")
type Account struct { Email, Phone, PasswordHash string; Tags []string }
func patch(w http.ResponseWriter, r *http.Request, acct *Account) {
`+code+`
}
func TestPatch(t *testing.T) {
 for _, tt := range []struct { body string; status int; want Account }{
  {"{\"phone\":\"+2\"}", 200, Account{"a@x", "+2", "hash", []string{"go"}}},
  {"{\"phone\":null}", 200, Account{"a@x", "", "hash", []string{"go"}}},
  {"{\"tags\":[]}", 200, Account{"a@x", "+1", "hash", []string{}}},
  {"{\"phone\":\"+2\",\"tags\":null}", 400, Account{"a@x", "+1", "hash", []string{"go"}}},
  {"{}", 200, Account{"a@x", "+1", "hash", []string{"go"}}},
  {"{\"tags\":[\"db\"]}", 200, Account{"a@x", "+1", "hash", []string{"db"}}},
  {"null", 400, Account{"a@x", "+1", "hash", []string{"go"}}},
  {"{\"email\":null}", 400, Account{"a@x", "+1", "hash", []string{"go"}}},
  {"{\"password_hash\":\"x\"}", 400, Account{"a@x", "+1", "hash", []string{"go"}}},
  {"{\"phone\":\"+3\",\"x\":1}", 400, Account{"a@x", "+1", "hash", []string{"go"}}},
  {"{\"tags\":[\"admin\"],\"x\":1}", 400, Account{"a@x", "+1", "hash", []string{"go"}}},
  {"{\"phone\":\"+4\"}" + strings.Repeat(" ", 1<<20), 413, Account{"a@x", "+1", "hash", []string{"go"}}},
 } {
  acct := Account{"a@x", "+1", "hash", []string{"go"}}
  w := httptest.NewRecorder()
  patch(w, httptest.NewRequest("PATCH", "/accounts/1", strings.NewReader(tt.body)), &acct)
  if w.Code != tt.status || !reflect.DeepEqual(acct, tt.want) {
   t.Errorf("PATCH %.40s: status=%d account=%+v, want %d and %+v", tt.body, w.Code, acct, tt.status, tt.want)
  }
 }
}
`)
}

// The HEAD-as-405 recipe runs on the routes the Routing example registers:
// every method a path does not serve is a 405 whose Allow lists what it does
// serve, HEAD included, and the served methods still reach their handlers.
func TestHTTPExampleHeadNotAllowed(t *testing.T) {
	routing := exampleBlock(t, "skills/go-http/references/HANDLERS.md", "## Routing")
	recipe := exampleBlock(t, "skills/go-http/references/HANDLERS.md", "Only when the contract makes `HEAD` a 405")
	handler := regexp.MustCompile(`s\.handle\w+`)
	var routes []string
	for line := range strings.SplitSeq(routing, "\n") {
		if strings.HasPrefix(line, "mux.HandleFunc(") {
			routes = append(routes, handler.ReplaceAllString(line, "served"))
		}
	}
	decl, registrations, ok := strings.Cut(recipe, "\nmux.HandleFunc(")
	if !ok || len(routes) == 0 {
		t.Fatalf("routing example registers %d routes; HEAD recipe registrations found: %t", len(routes), ok)
	}
	runExampleTest(t, `package example
import ("net/http"; "net/http/httptest"; "testing")
`+decl+`
func served(http.ResponseWriter, *http.Request) {}
func newMux() *http.ServeMux {
 mux := http.NewServeMux()
`+strings.Join(routes, "\n")+`
mux.HandleFunc(`+registrations+`
 return mux
}
func TestMethods(t *testing.T) {
 mux := newMux()
 for _, tt := range []struct { method, path, allow string; code int }{
  {"GET", "/users/1", "", 200}, {"HEAD", "/users/1", "GET", 405}, {"POST", "/users/1", "GET", 405}, {"DELETE", "/users/1", "GET", 405},
  {"GET", "/users", "", 200}, {"POST", "/users", "", 200}, {"HEAD", "/users", "GET, POST", 405}, {"DELETE", "/users", "GET, POST", 405},
  {"GET", "/", "", 200}, {"HEAD", "/", "GET", 405}, {"POST", "/", "GET", 405},
 } {
  rec := httptest.NewRecorder()
  mux.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
  if rec.Code != tt.code || rec.Header().Get("Allow") != tt.allow {
   t.Errorf("%s %s = %d Allow=%q, want %d Allow=%q", tt.method, tt.path, rec.Code, rec.Header().Get("Allow"), tt.code, tt.allow)
  }
 }
}
`)
}

func TestLoggingResponseWriterExample(t *testing.T) {
	code := exampleBlock(t, "skills/go-logging/references/LOGGING-PATTERNS.md", "## HTTP Request Logging Middleware")
	_, wrapper, ok := strings.Cut(code, "type responseWriter struct")
	if !ok {
		t.Fatal("logging example has no responseWriter declaration")
	}
	runExampleTest(t, `package example
import ("net/http"; "net/http/httptest"; "testing")
type responseWriter struct`+wrapper+`
func TestStatus(t *testing.T) {
 for _, tt := range []struct { name string; write func(*responseWriter); want int }{
  {"explicit", func(w *responseWriter) { w.WriteHeader(201); w.WriteHeader(500) }, 201},
  {"implicit", func(w *responseWriter) { _, _ = w.Write([]byte("ok")); w.WriteHeader(500) }, 200},
  {"flush", func(w *responseWriter) {
   if err := http.NewResponseController(w).Flush(); err != nil { t.Errorf("Flush: %v", err) }
   w.WriteHeader(500)
  }, 200},
 } {
  t.Run(tt.name, func(t *testing.T) {
   rec := httptest.NewRecorder()
   w := &responseWriter{ResponseWriter: rec, status: http.StatusOK}
   tt.write(w)
   if rec.Code != tt.want || w.status != tt.want { t.Errorf("wire=%d log=%d, want %d", rec.Code, w.status, tt.want) }
  })
 }
}
// A real server is needed for informational responses; ResponseRecorder
// treats its first WriteHeader as final even for 103.
func TestInformational(t *testing.T) {
 for _, final := range []int{200, 201} {
  t.Run(http.StatusText(final), func(t *testing.T) {
   srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}
    rw.WriteHeader(103)
    if final == 200 { _, _ = rw.Write([]byte("ok")) } else { rw.WriteHeader(final) }
    if rw.status != final { t.Errorf("log status=%d, want %d", rw.status, final) }
   }))
   defer srv.Close()
   resp, err := srv.Client().Get(srv.URL)
   if err != nil { t.Fatal(err) }
   defer resp.Body.Close()
   if resp.StatusCode != final { t.Errorf("wire status=%d, want %d", resp.StatusCode, final) }
  })
 }
}
`)
}

func TestLoggingFanOutExample(t *testing.T) {
	code := exampleBlock(t, "skills/go-logging/references/LOGGING-PATTERNS.md", "### Multi-Handler (Fan-Out)")
	// Substitute only the output destinations so the documented setup itself runs.
	code = strings.NewReplacer("os.Stdout", "&stdout", "os.Stderr", "&stderr").Replace(code)
	runExampleTest(t, `package example
import ("bytes"; "encoding/json"; "log/slog"; "strings"; "testing")
func TestFanOut(t *testing.T) {
 var stdout, stderr bytes.Buffer
`+code+`
 logger = logger.With("service", "orders").WithGroup("request")
 logger.Debug("hidden")
 logger.Info("accepted", "id", 1)
 logger.Error("failed", "id", 2)
 dec := json.NewDecoder(&stdout)
 for _, want := range []string{"INFO", "ERROR"} {
  var record struct { Level, Service string; Request struct { ID int } }
  if err := dec.Decode(&record); err != nil { t.Fatal(err) }
  if record.Level != want || record.Service != "orders" || record.Request.ID == 0 { t.Errorf("record=%+v, want %s with shared fields", record, want) }
 }
 if got := stderr.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "level=ERROR") || !strings.Contains(got, "service=orders") || !strings.Contains(got, "request.id=2") {
  t.Errorf("stderr=%q, want only error with shared fields", got)
 }
}
`)
}

// The redaction type in go-logging's What NOT to Log is the form go-security
// routes to: no stdlib handler, attribute form, group, nested value, format
// verb, or JSON encoder may print the secret — nor a struct that holds it in
// an unexported field, where fmt cannot reach the type's methods.
func TestLoggingExampleRedaction(t *testing.T) {
	code := exampleBlock(t, "skills/go-logging/SKILL.md", "## What NOT to Log")
	runExampleTest(t, `package example
import ("bytes"; jsonv1 "encoding/json"; json "encoding/json/v2"; "fmt"; "log/slog"; "strings"; "testing")
`+code+`
type Config struct { Host string; Token Token }
func TestRedacted(t *testing.T) {
 tok := Token("s3cr3t")
 cfg := Config{Host: "db", Token: tok}
 c := client{baseURL: "https://api", token: tok}
 var buf bytes.Buffer
 for _, h := range []slog.Handler{slog.NewJSONHandler(&buf, nil), slog.NewTextHandler(&buf, nil)} {
  logger := slog.New(h)
  logger.Info("login", "token", tok)
  logger.With("token", tok).Info("with")
  logger.Info("group", slog.Group("auth", "token", tok))
  logger.Info("config", "cfg", cfg)
  logger.Info("tokens", "tokens", []Token{tok})
  logger.Info("denied", "err", fmt.Errorf("login with %s: denied", tok))
  logger.Info("client", "client", c)
 }
 fmt.Fprintf(&buf, "%v %#v\n", cfg, cfg)
 fmt.Fprintf(&buf, "%v %+v %#v %v\n", c, c, c, fmt.Errorf("call %v: denied", c))
 for _, marshal := range []func(any) ([]byte, error){jsonv1.Marshal, func(v any) ([]byte, error) { return json.Marshal(v) }} {
  b, err := marshal(cfg)
  if err != nil { t.Fatal(err) }
  buf.Write(b)
 }
 if got := buf.String(); strings.Contains(got, "s3cr3t") || strings.Count(got, "[REDACTED]") != 16 {
  t.Errorf("output leaks the token or misses a redaction:\n%s", got)
 }
 if string(tok) != "s3cr3t" { t.Errorf("string(tok) = %q, want the secret for the one site that sends it", string(tok)) }
}
`)
}

// The context-reading handler in LOGGING-PATTERNS.md keeps its field on every
// logger derived with With and WithGroup, not only on the root logger.
func TestLoggingContextHandlerExample(t *testing.T) {
	code := exampleBlock(t, "skills/go-logging/references/LOGGING-PATTERNS.md", "### Context Attributes")
	runExampleTest(t, `package example
import ("bytes"; "context"; "log/slog"; "strings"; "testing")
`+code+`
func TestTraceID(t *testing.T) {
 var buf bytes.Buffer
 ctx := context.WithValue(t.Context(), traceIDKey{}, "abc123")
 logger := slog.New(traceHandler{slog.NewJSONHandler(&buf, nil)})
 logger.InfoContext(ctx, "root")
 logger.With("request_id", "r1").InfoContext(ctx, "with")
 logger.WithGroup("req").InfoContext(ctx, "group")
 if got := buf.String(); strings.Count(got, "abc123") != 3 {
  t.Errorf("trace_id missing from a derived logger:\n%s", got)
 }
}
`)
}

func exampleBlock(t *testing.T, path, heading string) string {
	t.Helper()
	text := readFile(t, filepath.Join(repoRoot(t), path))
	_, section, ok := strings.Cut(text, heading)
	if !ok {
		t.Fatalf("%s missing %q", path, heading)
	}
	_, code, ok := strings.Cut(section, "```go\n")
	if !ok {
		t.Fatalf("%s has no Go example after %q", path, heading)
	}
	code, _, ok = strings.Cut(code, "```")
	if !ok {
		t.Fatalf("%s has an unclosed Go example", path)
	}
	rememberExampleBlock(t, path, heading, code)
	return code
}

func runExampleTest(t *testing.T, code string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"go.mod": "module example\n\ngo 1.27\n", "example_test.go": code} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	defer startExampleLint(t, dir)()
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-race", "./...")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("example go test: %v\n%s", err, out)
	}
}

func TestEmptyArrayContract(t *testing.T) {
	contract := guidanceSection(t, "go-code/SKILL.md", "### Contract Table", "### Declaration Budget")
	requireGuidance(t, contract, "#what-earns-a-test", "#partial-updates", "fresh nil slice", "got != nil && len(got) == 0")
	if strings.Contains(contract, "empty case is built from nil") {
		t.Fatal("unconditional nil substitution")
	}
	requireGuidance(t, guidanceSection(t, "go-testing/SKILL.md", "## What Earns a Test", "## "), "absent", "explicit `null` or nil", "equivalent cases on the same path")
	for body, want := range map[string]bool{"[]": true, "[ ]": true, "null": false, "[1]": false, "[": false} {
		var got []int
		err := json.Unmarshal([]byte(body), &got)
		if ok := err == nil && got != nil && len(got) == 0; ok != want {
			t.Errorf("%s accepted=%t, want %t", body, ok, want)
		}
	}
}

// TestMiddlewareChainExamples joins the logging and recovery examples in the
// order go-http gives, with an auth layer that passes on a copy of the request.
func TestMiddlewareChainExamples(t *testing.T) {
	const patterns = "skills/go-logging/references/LOGGING-PATTERNS.md"
	code := `package example
import ("bytes"; "cmp"; "context"; "encoding/json"; "errors"; "io"; "log/slog"; "net/http"; "net/http/httptest"; "runtime/debug"; "testing"; "time"; "uuid")
` + exampleBlock(t, patterns, "## HTTP Request Logging Middleware") +
		exampleBlock(t, patterns, "### Retrieving the Logger from Context") +
		exampleBlock(t, "skills/go-defensive/references/PANIC-RECOVER.md", "A recovery middleware") + `
type principal struct{}
func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principal{}, "ann")))
	})
}
func TestChain(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ok/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /panic/{id}", func(http.ResponseWriter, *http.Request) { panic("boom") })
	mux.HandleFunc("GET /late/{id}", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "partial"); panic("boom") })
	for _, tt := range []struct{ path, route string; status, records int; aborted bool }{
		{"/ok/7", "GET /ok/{id}", http.StatusNoContent, 1, false},
		{"/panic/7", "GET /panic/{id}", http.StatusInternalServerError, 2, false},
		{"/late/7", "GET /late/{id}", 0, 2, true},
		{"/none", "unmatched", http.StatusNotFound, 1, false},
	} {
		var logs bytes.Buffer
		slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
		srv := httptest.NewServer(loggingMiddleware(mux, recoverer(auth(mux))))
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+tt.path, nil)
		if err != nil { t.Fatal(err) }
		req.Header.Set("X-Request-ID", "req-1")
		resp, err := srv.Client().Do(req)
		status := 0
		if err == nil {
			if _, err = io.ReadAll(resp.Body); err == nil { status = resp.StatusCode }
			_ = resp.Body.Close()
		}
		srv.Close() // the deferred record is written before Close returns
		if status != tt.status { t.Errorf("%s: status = %d (%v), want %d", tt.path, status, err, tt.status) }
		var last map[string]any
		records := 0
		for dec := json.NewDecoder(&logs); ; records++ {
			var rec map[string]any
			if err := dec.Decode(&rec); errors.Is(err, io.EOF) { break } else if err != nil { t.Fatal(err) }
			if rec["request_id"] != "req-1" { t.Errorf("%s: record %v has no request_id", tt.path, rec) }
			last = rec
		}
		if records != tt.records || last["msg"] != "request completed" || last["route"] != tt.route || last["aborted"] != tt.aborted {
			t.Errorf("%s: %d records, last %v; want %d, route %q, aborted %t", tt.path, records, last, tt.records, tt.route, tt.aborted)
		}
	}
}
`
	runExampleTest(t, code)
}
