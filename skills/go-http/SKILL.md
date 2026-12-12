---
name: go-http
description: Use when implementing or reviewing production Go HTTP or gRPC behavior — handlers, ServeMux routing, middleware, REST or JSON endpoints, request decoding, responses, timeouts, shutdown, and clients calling external services. Test-only stubs, recorders and fake clocks belong exclusively to go-testing. Load both only when the task also covers production behavior. Request logging belongs to go-logging.
---

# Go HTTP Servers and Clients

## Resource Routing

- `references/WEB-SERVER.md` - Read when assembling a complete server: routing, handler, and graceful shutdown in one `main`.
- `references/JSON-V2.md` - Read when choosing a JSON API, decoding a bounded document with v2, migrating wire formats, or testing exact JSON bytes.
- `references/GRPC.md` - Read when writing a gRPC server or client: status codes, generated-server embedding, `grpc.NewClient`, bounded `GracefulStop`, and bufconn tests.

## Routing

A package already on a framework keeps it, and the rules below still apply;
[go-packages](../go-packages/SKILL.md) owns adding a router module.

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /users/{id}", s.handleGetUser) // serves GET and HEAD
mux.HandleFunc("GET /users", s.handleListUsers)
mux.HandleFunc("POST /users", s.handleCreateUser)
mux.HandleFunc("GET /{$}", s.handleIndex) // exact "/", not a subtree

id := r.PathValue("id")
```

- **A `GET` pattern also serves `HEAD`.** A method pattern answers every other
  method on its path with 405 and an `Allow` header that lists `HEAD`; `HEAD`
  is the one it lets through, with the `GET` handler's status. Under a
  contract that makes every method but `GET` a 405, every `GET` path gets a
  `HEAD` pattern and a pattern without a method, both answered with the
  methods that path serves — the health check and the index as much as the
  resource routes, so the file registers as many `HEAD` patterns as `GET`
  patterns — or a `GET`-only path registers its handler without a method and
  opens it with an `r.Method != http.MethodGet` check that answers 405 with
  `Allow: GET`; the test file sends
  `HEAD` and `POST` to each `GET` path and reads `Allow`. A pattern without a
  method matches every method.
- Conflicting patterns panic at registration; overlapping patterns are valid
  when one is more specific, which is why `HEAD /users/{id}` registers beside
  `GET /users/{id}`.
- Trailing `/` is a subtree; `{$}` pins the exact path.

Only when the contract makes `HEAD` a 405, one package function builds the
answer, registered twice per `GET` path — as `HEAD` and without a method, so
`POST` and `DELETE` get the same `Allow` — the index included:

```go
// methodNotAllowed answers every method its path does not serve, HEAD among
// them; allow lists the methods the path does serve.
func methodNotAllowed(allow string) http.HandlerFunc {
    return func(w http.ResponseWriter, _ *http.Request) {
        w.Header().Set("Allow", allow)
        http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
    }
}

mux.HandleFunc("HEAD /users/{id}", methodNotAllowed("GET"))
mux.HandleFunc("/users/{id}", methodNotAllowed("GET"))
mux.HandleFunc("HEAD /users", methodNotAllowed("GET, POST"))
mux.HandleFunc("/users", methodNotAllowed("GET, POST"))
mux.HandleFunc("HEAD /{$}", methodNotAllowed("GET"))
mux.HandleFunc("/{$}", methodNotAllowed("GET"))
```

## Handler Shape

Preserve the existing handler structure. No package-level state.

Bound and decode → validate → call the domain with `r.Context()` → map the
error → write once. `Server` below stands for the type the repository already
has; in new code without one, the handler is a function literal in the
constructor that builds the mux, capturing the store
([go-code](../go-code/SKILL.md#declaration-budget)). With
`import json "encoding/json/v2"`:

```go
func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
    r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
    var req struct {
        Name string `json:"name"`
    }
    if err := json.UnmarshalRead(r.Body, &req, json.RejectUnknownMembers(true)); err != nil {
        http.Error(w, "invalid JSON body", http.StatusBadRequest)
        return
    }
    if req.Name == "" {
        http.Error(w, "name is required", http.StatusBadRequest)
        return
    }
    user, err := s.store.Create(r.Context(), req.Name)
    switch {
    case err != nil && errors.Is(r.Context().Err(), context.Canceled):
        return
    case errors.Is(err, ErrConflict):
        http.Error(w, "name already taken", http.StatusConflict)
        return
    case r.Context().Err() == nil && errors.Is(err, context.DeadlineExceeded):
        http.Error(w, "upstream timeout", http.StatusGatewayTimeout)
        return
    case err != nil:
        slog.ErrorContext(r.Context(), "create user", "category", "dependency")
        http.Error(w, "internal error", http.StatusInternalServerError)
        return
    }
    body, err := json.Marshal(struct { // the response names its fields; a stored one added later stays out
        ID   string `json:"id"`
        Name string `json:"name"`
    }{user.ID, user.Name})
    if err != nil { // before any header, so an encode error is still a 500
        http.Error(w, "internal error", http.StatusInternalServerError)
        return
    }
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusCreated)
    _, _ = w.Write(body) // headers are sent; a failed write is the client's disconnect
}
```

- Bound every decoded body with `http.MaxBytesReader`. `{}` and `null` still
  decode, leaving `req` zero, so required fields are validated before the
  store call. The request type is declared in the handler that reads it; a second
  handler decoding the same document is what moves it to package level
  ([go-code](../go-code/SKILL.md#declaration-budget)).
- A package already decoding with `encoding/json` v1 keeps v1 and its two
  decodes: `dec.DisallowUnknownFields()`, `dec.Decode(&req)`, then
  `dec.Decode(new(any))` must return `io.EOF` — `DisallowUnknownFields`
  alone accepts trailing data, and the second decode allows trailing
  whitespace while the cap still holds.
- v2 encodes a nil non-byte slice as `[]` (byte slices default to base64 strings) and a nil map as `{}`, so a filtered list
  with no matches is written as it is, with no `make([]T, 0, n)`; that line
  belongs to a package on v1, or under `FormatNilSliceAsNull(true)`
  ([JSON-V2.md](references/JSON-V2.md#defaults-that-can-change-the-contract)).
- A response body is marshalled with `json.Marshal` before the first header,
  as above. v2 fails at encode time on a `time.Duration` field (no default
  representation), invalid UTF-8 in stored text, or a `MarshalJSON` error;
  `json.MarshalWrite(w, v)` after `WriteHeader` sends the status with a
  truncated body and nowhere to report the error.
- A write whose error has nowhere to go is discarded in the open with its
  reason on the line, as the example's last line is, never bare. `errcheck`
  reads a bare `w.Write`, `io.WriteString(w, …)`, `json.MarshalWrite(w, v)`,
  or `json.NewEncoder(w).Encode(v)` as a finding, and `//nolint:errcheck` is
  not a way out: `gosec` G104 reports the same line.

### Mapping errors to status codes

Centralize shared error-to-status rules in `writeError`, using
`errors.Is`/`errors.AsType`; keep a single-handler mapping local. Apply each
row where that failure can occur:

| Error | Status | Body |
|---|---|---|
| Validation, malformed input | 400 | The validation message |
| `ErrNotFound` sentinel | 404 | Generic |
| `ErrConflict`, version mismatch | 409 | Generic |
| Incoming `r.Context().Err()` is `context.Canceled` | 499-style: log at Debug, write nothing | — |
| Downstream `context.Canceled` while the incoming request is alive | 500 unless the endpoint specifies otherwise | Generic |
| `context.DeadlineExceeded` from downstream with a live request | 504 | Generic |
| Incoming deadline expired and the operation timed out | 500 under this endpoint contract | Generic |
| Anything else | 500 | Generic — **never** `err.Error()` |

The request ID reaches the 500 record only through the request-scoped
logger [go-logging](../go-logging/SKILL.md#request-scoped-logging) sets up;
where the repository has one, the example's `slog` calls go through it. This is
the handle-once exception owned by
[go-error-handling](../go-error-handling/SKILL.md).

## Middleware

`func(next http.Handler) http.Handler`. Outside in: recover → request ID +
logging → auth → mux. Wrap `http.ResponseWriter` only to capture status and
keep it transparent; use `http.NewResponseController(w)` for deadlines and
flushing instead of asserting optional interfaces.

The body cap comes before every layer that reads the body. Telemetry that
copies the body into a trace — or only reads it to build a request for the
agent, as fasthttp's `PostBody()` does — request logging, and audit sit
inside the cap, and so does any layer registered with
`app.Use` before the route groups. A group that exempts a `Content-Type`
(multipart, a file upload) from the API's cap gets a cap of its own, not none.
[go-logging](../go-logging/references/OBSERVABILITY.md) keeps bodies out of
traces.

## Server Construction

Construct an `http.Server`; bare `http.ListenAndServe` sets no timeouts.

| Field | Why |
|---|---|
| `ReadHeaderTimeout` | Slowloris defense; must never be zero |
| `ReadTimeout`, `WriteTimeout` | Bound slow clients; `WriteTimeout` exceeds the slowest handler |
| `IdleTimeout` | Reclaim keep-alive connections |
| `MaxHeaderBytes`, `MaxHeaderValueCount` | Only to change the defaults, 1 MiB and 500 values: `MaxHeaderBytes: 1 << 20` restates zero |
| `Handler: http.NewCrossOriginProtection().Handler(mux)` | CSRF for state-changing requests. One per server: with CORS it is the instance go-security's `withCORS` builds with the trusted origins; a second, empty one around it answers every cross-origin POST with 403 |
| `BaseContext` | Never the `signal.NotifyContext` context when in-flight requests should drain: it cancels every request at the signal, before `Shutdown` waits for them. Handlers that must see shutdown get a separate context, cancelled once `Shutdown`'s timeout expires |

One slow route does not raise `WriteTimeout` for all: that route extends its
own deadline with `http.NewResponseController(w).SetWriteDeadline(t)`, as a
streaming route does. `http.TimeoutHandler(h, d, msg)` only shortens: it
cancels `r.Context()` at `d` and answers 503, and with `d` above
`WriteTimeout` the connection is cut first, with no response at all. It
buffers the response and has no `Flusher`.

For graceful shutdown, `signal.NotifyContext` owns the lifetime;
`ListenAndServe` runs in one goroutine feeding a buffered error channel;
`srv.Shutdown(ctx)` gets its own timeout.

## Clients

- Never `http.Get`, `http.Post`, or `http.DefaultClient` — no timeout. One
  tuned `*http.Transport` and one `*http.Client{Timeout: d, Transport: t}` per
  dependency, built once and reused. The Transport owns the connection pool: a
  `Client` with a nil `Transport` shares `http.DefaultTransport`, which keeps
  two idle connections per host (`http.DefaultMaxIdleConnsPerHost`). Tune a
  clone of it; a `&http.Transport{...}` literal drops `ProxyFromEnvironment`
  and the dial, TLS-handshake, and idle-connection timeouts (the SSRF dialer in
  [go-security](../go-security/SKILL.md) drops the proxy on purpose), and with
  `DialContext` or `TLSClientConfig` set it speaks HTTP/1.1 only unless
  `ForceAttemptHTTP2` is true — an `HTTP2` config on it is ignored. A client
  that keeps HTTP/2 connections open — watch streams, many multiplexed
  requests to one host — sets `SendPingTimeout`: at zero no health
  check runs, and every stream on a connection a NAT dropped silently hangs
  until its own deadline. `Client.Timeout` covers reading the whole body, so
  it ends a healthy stream too: streams get their own client without it, each
  call bounded by its context, while ordinary requests keep theirs:

  ```go
  t := http.DefaultTransport.(*http.Transport).Clone()
  t.MaxIdleConnsPerHost = 32
  t.HTTP2 = &http.HTTP2Config{SendPingTimeout: 30 * time.Second}
  client := &http.Client{Timeout: 10 * time.Second, Transport: t}
  streams := &http.Client{Transport: t} // no Timeout: a watch lives until its ctx ends
  ```
- `http.NewRequestWithContext(ctx, ...)` — the ctx-less form is unbounded;
  `noctx` in the lint gate flags it.
- The Transport reads the request body on its own goroutine, and that read
  can outlive `Do`: a 4xx/5xx answered from the headers, a timeout, or a
  cancel returns mid-upload, and on HTTP/2 the Transport's own `Close` of the
  body can overlap a `Read`. Each request, retry included, gets its own
  `bytes.NewReader` over bytes nobody writes again — never the previous
  attempt's reader rewound, never a shared or pooled buffer refilled; `-race`
  reports that write against the Transport's body writer.
- `defer resp.Body.Close()` right after the `err != nil` return, on every
  status (`bodyclose` flags a miss); on error `Do` returns no body to close.
  Bound untrusted bodies and close them on every path. `Close` drains an
  unread HTTP/1 body — up to 256 KiB and 50 ms — to keep the connection
  reusable, so closing is the whole obligation; a manual read to
  EOF only buys reuse for responses past those bounds.
- Check `resp.StatusCode` before decoding; a 5xx body is not your struct.
- For retry eligibility, `Retry-After`, replay safety, and coordinated budgets,
  use [go-resilience](../go-resilience/SKILL.md). HTTP status alone does not
  establish whether repeating an operation is safe.


### Bounded Response Bodies

For a strict response-size limit, read at most the limit plus one byte,
reject an oversized result, then decode the complete buffer into `dst`.
A decoder can finish its first object before `io.LimitReader` reaches its
limit; that alone does not enforce the size of the whole response.

```go
const maxBody = 64 << 10
body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
if err != nil {
    return fmt.Errorf("read response: %w", err)
}
if len(body) > maxBody {
    return fmt.Errorf("response exceeds %d bytes", maxBody)
}
return json.Unmarshal(body, dst)
```

`bash <installed-skill-dir>/../go-security/scripts/check-bounds.sh` reports
`io.ReadAll` of a body without the limit (`readall-response-body`).

## Partial Updates

A PATCH body names only the members it changes, and a Go struct cannot tell a
missing member from a zero one: decoding into a fresh struct and saving it
zeroes every field the client left out. Load the record, copy its
client-writable fields into the request value, and unmarshal the body onto
that value. v2 leaves an absent member as loaded and sets one sent as `null`
to its zero value (v1 leaves it unchanged). `RejectUnknownMembers(true)`
refuses `password_hash` and any member the request type does not hold, and a
top-level `null` leaves the pointer nil. v2 decodes into what the request
value already holds — it writes a non-nil slice's array, merges into a
non-nil map, decodes through a non-nil pointer — at every depth the request
type reaches. Each slice, map, or pointer it shares with the record is copied
(`slices.Clone`, `maps.Clone`, a new value), including those inside a struct
or slice element: a struct field copied by value still shares its map, and
the record changes before the body is rejected. A type too deep to copy
decodes into a fresh request value whose members are applied after
validation:

```go
r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
req := &struct {
    Email string   `json:"email"`
    Phone string   `json:"phone"` // "phone": null clears it
    Tags  []string `json:"tags"`
}{acct.Email, acct.Phone, slices.Clone(acct.Tags)} // never acct.Tags: v2 writes into its array
if err := json.UnmarshalRead(r.Body, &req, json.RejectUnknownMembers(true)); err != nil || req == nil {
    http.Error(w, "invalid JSON body", http.StatusBadRequest)
    return
}
if req.Email == "" { // "email": null arrives as ""
    http.Error(w, "email is required", http.StatusBadRequest)
    return
}
acct.Email, acct.Phone, acct.Tags = req.Email, req.Phone, req.Tags // a rejected body never touched acct
```

## Related Skills

- [go-context](../go-context/SKILL.md): derived deadlines and request lifetime.
- [go-database](../go-database/SKILL.md): handler queries and transactions.
- [go-testing](../go-testing/SKILL.md): `httptest` and `synctest`.
- [go-concurrency](../go-concurrency/SKILL.md): server goroutine and shared state.
- [go-security](../go-security/SKILL.md): input naming files, URLs or commands;
  cookies, SSRF, and error disclosure.
- [go-data-structures](../go-data-structures/SKILL.md): nil versus empty slices
  and maps before they reach the encoder.
