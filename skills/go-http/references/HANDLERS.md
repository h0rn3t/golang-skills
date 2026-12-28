# Inbound HTTP

> Sources: Go 1.27 standard library and linked owner guidance.
> Authority: project policy and examples.
> Last verified: 2026-12-16

## Contents

- [Routing](#routing)
- [Handler Shape](#handler-shape)
- [Response streams](#response-streams)
- [Mapping errors to status codes](#mapping-errors-to-status-codes)

## Routing

Keep the existing framework. Apply these rules with that framework.
Consult [go-packages](../../go-packages/SKILL.md) before adding a router module.

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /users/{id}", s.handleGetUser) // serves GET and HEAD
mux.HandleFunc("GET /users", s.handleListUsers)
mux.HandleFunc("POST /users", s.handleCreateUser)
mux.HandleFunc("GET /{$}", s.handleIndex) // exact "/", not a subtree

id := r.PathValue("id")
```

- **A `GET` pattern also serves `HEAD`.** Both use the GET handler's
  status. Other unsupported methods receive 405 with `HEAD` in `Allow`.
- A pattern without a method matches every method.
- Conflicting patterns panic at registration. Overlap is valid when one
  pattern is more specific, as with `HEAD /users/{id}` and `GET /users/{id}`.
- A trailing `/` matches a subtree. Use `{$}` for an exact path.

Only when the contract makes `HEAD` a 405, apply one of these options to
each `GET` path. Include the health check and the index.

1. Register one package function twice per path, once for `HEAD` and once
   without a method. Return 405 with the same `Allow` for all unsupported
   methods. List only the methods this path serves.
2. For a GET-only path, register the handler without a method. Check
   `r.Method != http.MethodGet` first. Return 405 with `Allow: GET` on mismatch.

Test each `GET` path with `HEAD` and `POST`. Check `Allow` for each 405.
The example uses the first option.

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

Keep the existing handler structure. Avoid package-level state.
Limit the body before decoding. Validate input before calling the
domain with `r.Context()`. Map errors. Write a buffered response once. For [response streams](#response-streams), follow the stream contract.

The example uses the existing `Server` type and
`import json "encoding/json/v2"`. If new code has no such type, define
the handler as a function literal in the mux constructor. Capture the
store there ([go-code](../../go-code/SKILL.md#declaration-budget)).

```go
func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
    r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
    var req struct {
        Name string `json:"name"`
    }
    if err := json.UnmarshalRead(r.Body, &req, json.RejectUnknownMembers(true)); err != nil {
        if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
            http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
            return
        }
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
        slog.DebugContext(r.Context(), "create user: client gone", "err", err)
        return
    case errors.Is(err, ErrConflict):
        http.Error(w, "name already taken", http.StatusConflict)
        return
    case r.Context().Err() == nil && errors.Is(err, context.DeadlineExceeded):
        http.Error(w, "upstream timeout", http.StatusGatewayTimeout)
        return
    case err != nil:
        slog.ErrorContext(r.Context(), "create user", "err", err) // the cause stays on the server
        http.Error(w, "internal error", http.StatusInternalServerError)
        return
    }
    body, err := json.Marshal(struct { // the response names its fields; a stored one added later stays out
        ID   string `json:"id"`
        Name string `json:"name"`
    }{user.ID, user.Name})
    if err != nil { // before any header, so an encode error is still a 500
        slog.ErrorContext(r.Context(), "encode user", "err", err)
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
  store call. Declare the request type in the handler that reads it. Move it to package level
  when a second handler decodes the same document
  ([go-code](../../go-code/SKILL.md#declaration-budget)).
- If the package uses `encoding/json` v1, keep v1 and both decodes. Call
  `dec.DisallowUnknownFields()` before `dec.Decode(&req)`. Then require
  `dec.Decode(new(any))` to return `io.EOF`. The second decode rejects trailing
  data that `DisallowUnknownFields` alone accepts. It allows trailing whitespace
  within the size limit.
- v2 encodes a nil non-byte slice as `[]` and a nil map as `{}`. Byte slices
  default to base64 strings. If a filter finds no matches, write the list as is.
  Use `make([]T, 0, n)` only with v1 or `FormatNilSliceAsNull(true)`
  ([JSON-V2.md](JSON-V2.md#defaults-that-can-change-the-contract)).
- For buffered responses, call `json.Marshal` before the first header. v2 fails at encode time on a `time.Duration` field (no default representation),
  invalid UTF-8 in stored text, or a `MarshalJSON` error. If `json.MarshalWrite(w,
  v)` fails after `WriteHeader`, the client receives the status with a truncated
  body and nowhere to report the error.
- If you cannot report a final write error for a buffered response, discard it explicitly. Explain why on the
  same line, as in the last line of the example. `errcheck`
  reads a bare `w.Write`, `io.WriteString(w, …)`, `json.MarshalWrite(w, v)`,
  or `json.NewEncoder(w).Encode(v)` as a finding, and `//nolint:errcheck` is
  not a way out: `gosec` G104 reports the same line.

### Response streams

If the contract permits incremental output, trace the path from the source through the encoder to the client.

1. Bound each batch, queue and buffer. Check that no layer collects the entire result.
   Set a write deadline or an idle limit. A slow client can hold a database connection throughout the export.
2. Pass the request context to the source. For SQL, use `QueryContext` and explicit columns.
   Follow the [row lifecycle](../../go-database/SKILL.md#rows-close-and-check-err). Check `rows.Err()` before you signal success.
3. Before the first success status or body write, map source and encoding failures to HTTP errors.
   If possible, fetch and encode the first record before you commit the status.
4. Check each encode, write and explicit flush. On failure or cancellation, stop the producer and release its resources.
   If an iterator receives `false` from `yield`, return immediately.
5. After you commit the status, never append an HTTP error or signal successful completion on failure.
   Use the protocol's error record or trailer only if the contract defines one.
   Otherwise abort the stream so the client can detect truncation. Keep internal error details on the server.
6. Verify first output before the source finishes. Simulate a late source error, a failed write and a client disconnect.
   Check that the client detects incomplete output and that the producer stops and releases the connection.

### Mapping errors to status codes

Centralize shared error-to-status rules in `writeError`, using
`errors.Is`/`errors.AsType`; keep a single-handler mapping local. Apply each
row where that failure can occur:

| Error | Status | Body |
|---|---|---|
| Validation, malformed input | 400 | The validation message |
| `*http.MaxBytesError` from any body read | 413 | Generic |
| `ErrNotFound` sentinel | 404 | Generic |
| `ErrConflict`, version mismatch | 409 | Generic |
| Incoming `r.Context().Err()` is `context.Canceled` | 499-style: log at Debug, write nothing | — |
| Downstream `context.Canceled` while the incoming request is alive | 500 unless the endpoint specifies otherwise | Generic |
| `context.DeadlineExceeded` from downstream with a live request | 504 | Generic |
| Incoming deadline expired and the operation timed out | 500 unless the endpoint specifies otherwise | Generic |
| Anything else | 500 | Generic — **never** `err.Error()` |

The request ID reaches the 500 record only through the request-scoped logger
[go-logging](../../go-logging/SKILL.md#request-scoped-logging) sets up. If the
repository has one, use it for the example's `slog` calls. Keep secrets and
personal data out of the error where you create it
([go-logging](../../go-logging/SKILL.md#what-not-to-log)). Never drop `err`
from the record to hide them. Both logging and answering the same error here is
the handle-once exception owned by
[go-error-handling](../../go-error-handling/SKILL.md).
