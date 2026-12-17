---
name: go-http
description: Use when implementing or reviewing production Go HTTP or gRPC behavior — handlers, ServeMux routing, middleware, REST or JSON endpoints, request decoding, responses, timeouts, shutdown, and clients calling external services. Test-only stubs, recorders and fake clocks belong exclusively to go-testing. Load both only when the task also covers production behavior. Request logging belongs to go-logging.
---

# Go HTTP Servers and Clients

## Resource Routing

Select by production role before editing or reviewing. Handler only reads
HANDLERS.md, client only reads CLIENTS.md. Mixed work reads both.
Test scaffolding alone belongs to [go-testing](../go-testing/SKILL.md).
Use [go-security](../go-security/SKILL.md) for changed trust boundaries.

- `references/HANDLERS.md` — For handlers and routes read before choosing request and response behavior.
- `references/CLIENTS.md` — For client calls read before choosing transport, timeouts, retries or response limits.
- `references/WEB-SERVER.md` - Read when assembling a complete server: routing, handler, and graceful shutdown in one `main`.
- `references/JSON-V2.md` - Read when choosing a JSON API, decoding a bounded document with v2, migrating wire formats, or testing exact JSON bytes.
- `references/GRPC.md` - Read when writing a gRPC server or client: status codes, generated-server embedding, `grpc.NewClient`, bounded `GracefulStop`, and bufconn tests.

## Routing

Keep the current framework. For ServeMux, GET includes HEAD. Check Allow,
trailing slashes, exact roots and pattern conflicts. If HEAD is disallowed,
test every GET path with HEAD and an ordinary unsupported method.
See [registrations](references/HANDLERS.md#routing).

## Handler Shape

Use [the handler procedure](references/HANDLERS.md#handler-shape) before
changing request or response behavior. Keep state local, bound bodies with
`http.MaxBytesReader`, decode one complete document into writable fields,
validate required values, pass `r.Context()` downstream, map errors and write
once. Preserve the project's JSON version and wire semantics. Marshal before
committing headers. Distinguish incoming cancellation from downstream errors.
Keep internal errors out of responses.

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

Apply [client rules](references/CLIENTS.md#clients) before outbound calls.
Reuse clients and transports. Use request contexts and a finite timeout
for ordinary requests, cancellation and an idle policy for streams.
Keep upload bytes immutable across independent retry readers. Close every
response, check status and bound the entire body before decoding.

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
validation.

Here stored tags are always non-nil. Omission keeps them, `[]` clears them,
and `null` is forbidden for tags. If stored tags can be nil, track presence
separately before applying the update.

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
if req.Tags == nil {
    http.Error(w, "tags cannot be null", http.StatusBadRequest)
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
