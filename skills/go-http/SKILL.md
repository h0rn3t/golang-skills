---
name: go-http
description: Use when implementing or reviewing production Go HTTP or gRPC behavior. This includes handlers, ServeMux routing, middleware, REST or JSON endpoints, request decoding, responses, timeouts, shutdown, and clients calling external services. Test-only stubs, recorders and fake clocks belong exclusively to go-testing. Load both only when the task also covers production behavior. Request logging belongs to go-logging.
---

# Go HTTP Servers and Clients

## Resource Routing

Select by production role before editing or reviewing. Handler only reads
HANDLERS.md, client only reads CLIENTS.md. Mixed work reads both.
Test scaffolding alone belongs to [go-testing](../go-testing/SKILL.md).
Use [go-security](../go-security/SKILL.md) for changed trust boundaries.

- `references/HANDLERS.md` - Read before you choose request or response behavior for a handler or route.
- `references/CLIENTS.md` - Read before you choose the transport, timeouts, retries or response limits for a client call.
- `references/WEB-SERVER.md` - Read when assembling a complete server: routing, handler, and graceful shutdown in one `main`.
- `references/JSON-V2.md` - Read for JSON API selection, bounded v2 decoding, wire format migration or exact JSON bytes.
- `references/GRPC.md` - Read when writing a gRPC server or client: status codes, generated-server embedding, `grpc.NewClient`, bounded `GracefulStop`, and bufconn tests.

## Routing

Keep the current framework. For ServeMux, GET includes HEAD. Check Allow,
trailing slashes, exact roots and pattern conflicts. If HEAD is disallowed,
test every GET path with HEAD and an ordinary unsupported method.
See [registrations](references/HANDLERS.md#routing).

## Handler Shape

Follow [the handler procedure](references/HANDLERS.md#handler-shape).
Preserve the project's JSON version and wire semantics. Keep state local.

1. Limit the body with `http.MaxBytesReader`. If a read fails with
   `*http.MaxBytesError`, respond 413 instead of 400.
2. Decode one complete document into writable fields.
3. Validate required values before calling the domain with `r.Context()`.
4. Map errors. If the domain call fails and `r.Context().Err()` is
   `context.Canceled`, log at Debug and return without a response.
   Map every other failure, including a downstream cancellation, to a status.
   Keep internal errors out of responses.
5. For buffered responses, marshal before committing headers. Write once. For incremental output, follow [response streams](references/HANDLERS.md#response-streams).

## Middleware

Use `func(next http.Handler) http.Handler`. Order layers from the outside
inward. Request ID and logging first, then recover, then auth and the mux.
In this order a panic record carries the request ID
([logging layer](../go-logging/references/LOGGING-PATTERNS.md#http-request-logging-middleware)).
If a handler panics after the header was sent, abort the connection instead of
writing a 500 ([recoverer](../go-defensive/references/PANIC-RECOVER.md#recover-in-goroutines-and-middleware)).
Wrap `http.ResponseWriter` only to capture status. Preserve its behavior.
Use `http.NewResponseController(w)` for deadlines and flushing.
Avoid assertions on optional interfaces.

Apply the body cap **before every body reader**. Include request logging,
audit, telemetry and any reader registered with `app.Use` before route
groups. Even a call to fasthttp's `PostBody()` to build an agent request
reads the body. Keep bodies out of traces
([go-logging](../go-logging/references/OBSERVABILITY.md)).
If a group exempts a `Content-Type` such as multipart uploads from the
API cap, give that group its own cap.

## Server Construction

Construct an `http.Server`. Bare `http.ListenAndServe` sets no timeouts.

| Field | Action |
|---|---|
| `ReadHeaderTimeout` | Set a nonzero timeout to limit Slowloris attacks. |
| `ReadTimeout`, `WriteTimeout` | Bound slow clients. Allow the slowest ordinary handler to finish. |
| `IdleTimeout` | Reclaim keep-alive connections. |
| `MaxHeaderBytes`, `MaxHeaderValueCount` | Set only to change the defaults of 1 MiB and 500 values. `MaxHeaderBytes: 1 << 20` restates zero. |
| `Handler: http.NewCrossOriginProtection().Handler(mux)` | Use one CSRF guard per server. For CORS, use the instance that go-security's `withCORS` configures with trusted origins. A second empty guard rejects every cross-origin POST with 403. |
| `BaseContext` | To drain requests, keep `signal.NotifyContext` out of this field. It cancels requests before `Shutdown` waits. If handlers need a shutdown signal, cancel a separate context when the shutdown timeout expires. |

For a slow or streaming route, extend only its deadline with
`http.NewResponseController(w).SetWriteDeadline(t)`.
`http.TimeoutHandler(h, d, msg)` can only shorten a deadline. At `d` it
cancels `r.Context()` and returns 503. If `d` exceeds a nonzero `WriteTimeout`,
the 503 is lost. An HTTP/1 client waits until `d` and gets EOF. An HTTP/2 stream
is reset when `WriteTimeout` expires. `TimeoutHandler` buffers the response
and provides no `Flusher`.

For graceful shutdown, use `signal.NotifyContext` for server lifetime.
Run `ListenAndServe` in one goroutine with a buffered error channel.
Give `srv.Shutdown(ctx)` its own timeout.

## Clients

Apply [client rules](references/CLIENTS.md#clients) before outbound calls.
Reuse clients and transports. Use request contexts and a finite timeout
for ordinary requests, cancellation and an idle policy for streams.
Keep upload bytes immutable across independent retry readers. Close every
response and check its status. Read at most the size limit plus one byte.
If the body exceeds the limit, return an error that names the limit before you decode.
For retries, close each body before the next attempt. Follow the
[client cleanup rule](references/CLIENTS.md#clients) for rejected responses.

## Partial Updates

For PATCH, distinguish a required stored value from a required request field.
Keep omitted values when the contract allows partial changes.
Test a change to one field. Check that other required values stay unchanged.
Test explicit `null` and empty values separately.

For JSON v2, validate the merged record before saving it.

1. Load the record. Copy only client-writable fields into the request.
2. Copy every shared slice, map and pointer with `slices.Clone`,
   `maps.Clone` or a new value. Check nested structs and slice elements.
   A struct copy still shares its maps. v2 can write into an existing
   array, merge into a map or follow a pointer before validation fails.
   If a deep copy is impractical, decode into a fresh value and apply
   only the supplied fields after validation.
3. Decode over the copy. Use `RejectUnknownMembers(true)` to reject
   fields such as `password_hash` outside the request type. Reject a
   top-level `null`, which leaves the pointer nil.
4. Validate before saving. Missing members keep their values. In v2,
   `null` sets a member to its zero value. In v1, `null` leaves a
   scalar unchanged and sets a slice, map or pointer to nil.
5. If two requests can change one record, save only over the version you loaded.
   Otherwise the later save restores fields that the earlier request changed.
   Follow the [conditional write](../go-database/SKILL.md#transactions). Return 409 on a conflict.

Here stored tags are non-nil. Omission keeps the tags, `[]` clears them
and `null` is invalid. If stored tags can be nil, track presence separately.

```go
r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
req := &struct {
    Email string   `json:"email"`
    Phone string   `json:"phone"` // "phone": null clears it
    Tags  []string `json:"tags"`
}{acct.Email, acct.Phone, slices.Clone(acct.Tags)} // never acct.Tags: v2 writes into its array
if err := json.UnmarshalRead(r.Body, &req, json.RejectUnknownMembers(true)); err != nil || req == nil {
    if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
        http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
        return
    }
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
// Step 5: save WHERE version = the loaded version. Zero changed rows → 409.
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
