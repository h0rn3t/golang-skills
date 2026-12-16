# Inbound HTTP

> Sources: Go 1.27 standard library and linked owner guidance.
> Authority: project policy and examples.
> Last verified: 2026-12-16

## Contents

- [Routing](#routing)
- [Handler Shape](#handler-shape)
- [Mapping errors to status codes](#mapping-errors-to-status-codes)

## Routing

A package already on a framework keeps it, and the rules below still apply;
[go-packages](../../go-packages/SKILL.md) owns adding a router module.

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
([go-code](../../go-code/SKILL.md#declaration-budget)). With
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
  ([go-code](../../go-code/SKILL.md#declaration-budget)).
- A package already decoding with `encoding/json` v1 keeps v1 and its two
  decodes: `dec.DisallowUnknownFields()`, `dec.Decode(&req)`, then
  `dec.Decode(new(any))` must return `io.EOF` — `DisallowUnknownFields`
  alone accepts trailing data, and the second decode allows trailing
  whitespace while the cap still holds.
- v2 encodes a nil non-byte slice as `[]` (byte slices default to base64 strings) and a nil map as `{}`, so a filtered list
  with no matches is written as it is, with no `make([]T, 0, n)`; that line
  belongs to a package on v1, or under `FormatNilSliceAsNull(true)`
  ([JSON-V2.md](JSON-V2.md#defaults-that-can-change-the-contract)).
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
logger [go-logging](../../go-logging/SKILL.md#request-scoped-logging) sets up;
where the repository has one, the example's `slog` calls go through it. This is
the handle-once exception owned by
[go-error-handling](../../go-error-handling/SKILL.md).
