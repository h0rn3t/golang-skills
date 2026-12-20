# Access Control and Identity Binding

> Sources: `net/http`, `crypto/tls` package docs; `google.golang.org/grpc` v1.84 and `golang.org/x/oauth2` package docs; OWASP API Security Top 10 (2023); Cloudflare security-audit skill (MIT) for the every-door and finding-gate method
> Authority: normative for the stdlib forms; advisory for the gRPC and OAuth module forms
> Last verified: 2026-10-30

Authenticate the caller. On each path to the operation, check whether
**this principal** can perform **this action** on **this resource**.

## Contents

- [Authenticate the whole mux](#authenticate-the-whole-mux)
- [The tenant the check saw](#the-tenant-the-check-saw)
- [Every door to the same effect](#every-door-to-the-same-effect)
- [Caches and derived copies](#caches-and-derived-copies)
- [Model output and tool calls](#model-output-and-tool-calls)
- [Service identity](#service-identity)
- [OAuth and OIDC clients](#oauth-and-oidc-clients)
- [CORS with credentials](#cors-with-credentials)

---

## Authenticate the whole mux

Wrap the whole mux once. `ServeMux` lacks route groups. Wrapping each
handler separately can expose the next route by default.

List public patterns in the wrapper. Compare exact registered patterns
from `mux.Handler(r)`. Avoid path prefix checks. The service provides
`SessionStore`, `ErrNoSession` and `withPrincipal` in this example.

```go
func requireAuth(mux *http.ServeMux, sessions SessionStore, public ...string) http.Handler {
    open := make(map[string]bool, len(public)) // registered patterns: "GET /healthz"
    for _, p := range public {
        open[p] = true
    }
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if _, pattern := mux.Handler(r); open[pattern] {
            mux.ServeHTTP(w, r)
            return
        }
        c, err := r.Cookie("__Host-session")
        if err != nil {
            http.Error(w, "unauthorized", http.StatusUnauthorized)
            return
        }
        p, err := sessions.Lookup(r.Context(), c.Value)
        switch {
        case errors.Is(err, ErrNoSession):
            http.Error(w, "unauthorized", http.StatusUnauthorized)
            return
        case err != nil: // the store is down: deny, never continue as anonymous
            http.Error(w, "unavailable", http.StatusServiceUnavailable)
            return
        }
        mux.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), p)))
    })
}
```

The server's `Handler` is `requireAuth(mux, sessions, "GET /healthz")`: a
route registered later is private until someone lists it. Every branch of an auth check ends in a response and `return`, or in the next
handler with a principal. The shapes that fail open:

- Check for `if err != nil { log…; }` without a `return`. The request continues.
  Only the log records the error.
- Check what happens when the allowlist is empty.
  The condition `if len(allowed) > 0 && !allowed[role]` allows every role in that case.
  A configuration typo can disable the check.
- A missing environment variable or a feature flag that switches the check
  off. Refuse to start instead.
- A verifier error (the key set did not load, a certificate expired) that
  falls back to the unverified claims or to bearer-only.
- Authentication without authorization: the wrapper proves who; each handler
  that loads a resource still checks that this principal may do this action
  to it.

---

## The tenant the check saw

Use the principal from the auth wrapper's context to scope the query
(`AND org_id = $2` in [INJECTION.md](INJECTION.md#sql)).
A client ID can select a row within the tenant. Never let it select
the tenant.

- Exclude `OrgID`, `UserID` and `Role` from the request type
  ([decoding row](INJECTION.md#decoding-untrusted-structures)).
- If the route names a tenant (`/orgs/{org}/…`), verify membership in
  `r.PathValue("org")` inside the registered route. Wrap the handler at
  `mux.Handle` or start the handler with this check. An outer wrapper
  such as `requireAuth` can authenticate but sees an empty `PathValue`.
  `mux.Handler` reports the pattern without filling wildcards.
- Use the exact checked value in the query. Never substitute `body.OrgID`,
  a query parameter or a second path segment.
- Give foreign and missing IDs identical responses. A distinct `403`
  for a foreign row confirms its existence.

---

## Every door to the same effect

List every route to each sensitive operation. Compare all controls.
The weakest route determines the effective protection.

- **Batch, bulk, export and import.** Authorize each item after selection.
  Protect the finished export separately. Treat its download link as
  a bearer token with one owner and an expiry.
- **Legacy, admin and method-override routes.** Require the same check
  on every route.
- **Background jobs and queue consumers.** Read the tenant from the job
  record created by an authorized request. Recheck revocable membership
  at execution time. The job has no request principal.
- **Restore, undelete and re-import.** Apply current ACLs. Ignore old ACLs
  in the snapshot.
- **Write preconditions.** Check quotas, balances, coupons, one-time
  invites, state, group membership and active accounts at the write.
  Concurrent requests can both pass an earlier check. A removed member's
  decision could still count. Use a conditional `UPDATE … WHERE remaining >= $1`
  and check affected rows, or lock the row
  ([go-database](../../go-database/SKILL.md#transactions)).
  `go test -race` cannot detect a race between transactions.

---

## Caches and derived copies

- An in-process map, an LRU, or a Redis key built from an ID alone serves one
  tenant's entry to another. Key on a struct, `struct{ org, id string }`, or
  join with a separator neither part can contain.
- A cached principal or authorization decision outlives revocation: bound its
  TTL by the revocation delay the product promises, or drop it on role change.
- Soft delete: every path — lookup, list, search, export, job — carries the
  `deleted_at IS NULL` predicate. One raw query that skips the view is the
  finding.
- A search index or analytics copy carries the tenant and filters on it at
  query time, not only at ingestion.

---

## Model output and tool calls

Treat model output and tool arguments as untrusted input, just like a request
body. A retrieved document or fetched page can influence both, regardless of who
wrote the prompt.

- Decode tool arguments into a typed request struct that rejects unknown
  fields. Schema validation proves the shape and nothing else.
- The tool handler authorizes as the user the agent acts for, on the resource
  the arguments name. An agent that calls with a service credential the
  handler trusts is a confused deputy: it does for anyone what only some may.
- An approval binds the exact tool name and argument object the user saw. A
  retry or a later turn with changed arguments needs a new approval.
- Arguments that reach SQL, `os/exec`, a file path, or a URL get the defenses
  in [INJECTION.md](INJECTION.md); a model in between changes nothing.
- Retrieval and memory filter by the requesting user's tenant in the query.
  Content written to memory from a document is data in the next session, never
  an instruction.
- A per-request budget on tool calls and spend; the limiter is
  [go-resilience](../../go-resilience/SKILL.md)'s.

---

## Service identity

**mTLS.** With `ClientAuth: tls.RequireAndVerifyClientCert` and `ClientCAs`
set, the caller is `r.TLS.VerifiedChains[0][0]`. Map it to a principal by an exact
field (a URI SAN, a SPIFFE ID) through a fixed
table. Never match a substring of the subject. Under `RequestClientCert` or `RequireAnyClientCert`,
`PeerCertificates` is whatever the client sent, unverified. A tenant in the
request body never overrides the certificate's.

If a proxy terminates TLS and forwards identity in a header, check both conditions
before trusting the header. The backend must accept connections only from that
proxy. The proxy must overwrite the client's copy. Neither is visible in the service's
source: the finding is `plausible` and names that fact.

**gRPC.** `grpc.UnaryInterceptor` and `ChainUnaryInterceptor` cover unary
methods only; without `ChainStreamInterceptor` every streaming method is
open. Match the public allowlist on `info.FullMethod` exactly. A stream
authorized when it opens still checks each message that names a different
resource. `reflection.Register` lists every method: register it on an
internal server. The peer's verified chain is
`p.AuthInfo.(credentials.TLSInfo).State.VerifiedChains` after
`peer.FromContext(ctx)`.

**Queues and events.** For admin events and provider callbacks, verify a signature or the producer's
broker identity. Never trust a `type` field in the body as proof. A tenant in the payload is not
isolation: the consumer takes it from the subscription the broker
authenticated, or checks the payload against it. Dead-letter queues and error
topics carry whole payloads: the redaction rules for logs apply there.
Duplicate delivery and replay are
[go-resilience](../../go-resilience/SKILL.md)'s idempotency.

---

## OAuth and OIDC clients

With `golang.org/x/oauth2`, each login attempt gets a fresh `state` and PKCE
verifier, kept server-side or in a `__Host-` cookie. The fragment below shows
the two calls on either side of the redirect:

```go
state, verifier := rand.Text(), oauth2.GenerateVerifier()
http.Redirect(w, r, conf.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)), http.StatusFound)

// callback, after r.FormValue("state") equals the stored state, which is then deleted
tok, err := conf.Exchange(ctx, r.FormValue("code"), oauth2.VerifierOption(verifier))
```

- The callback rejects a `state` that is not the one stored for this browser,
  and uses it once.
- Verify the ID token with the provider's keys. Check `iss`, `exp`, and the
  `nonce` you sent. Require `aud` to match your client ID. Decoding alone proves
  no identity.
- With several providers, `state` also records which one was started, and
  the callback rejects a code from another.
- Linking a provider to an existing account needs a current session and the
  provider's verified subject. Merging accounts on an unverified email hands one
  to whoever registers that address first.
- The post-login redirect is a [local redirect](INJECTION.md#local-redirects).

## CORS with credentials

CORS relaxes the same-origin policy, so the allowlist is the whole defense.
Reflecting `Origin` with `Allow-Credentials` lets every site read every response
with the user's cookies. Any site can create a sandboxed iframe with the origin
`"null"`. A credentialed cross-origin `POST` that CORS
allows is still rejected by `CrossOriginProtection` unless the same origin is
trusted there:

```go
func withCORS(next http.Handler, origins ...string) (http.Handler, error) {
    cop := http.NewCrossOriginProtection()
    allowed := make(map[string]struct{}, len(origins)) // exact "https://app.example.com"; no suffix match
    for _, o := range origins {
        if err := cop.AddTrustedOrigin(o); err != nil {
            return nil, err
        }
        allowed[o] = struct{}{}
    }
    return cop.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Add("Vary", "Origin") // a cache must not serve one origin's answer to another
        origin := r.Header.Get("Origin")
        if _, ok := allowed[origin]; !ok {
            next.ServeHTTP(w, r) // no CORS headers: the browser withholds the response
            return
        }
        w.Header().Set("Access-Control-Allow-Origin", origin)
        w.Header().Set("Access-Control-Allow-Credentials", "true")
        if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
            w.Header().Set("Access-Control-Allow-Methods", "GET, POST") // every method and request header the mux serves
            w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
            w.WriteHeader(http.StatusNoContent)
            return
        }
        next.ServeHTTP(w, r)
    })), nil
}
```

`withCORS` replaces the server-level `CrossOriginProtection`; do not wrap it in
another.
