# Operation-specific controls

> Sources: [Go Security](../SKILL.md#quick-reference) and the linked control owners.
> Authority: project policy and examples.
> Last verified: 2026-12-16

| Threat | Defense | Caught by |
|---|---|---|
| SQL injection | `QueryContext(ctx, q, args...)` placeholders; identifiers from a `switch` over known names | `gosec` G201/G202, and G701 for a request value in the query text |
| Foreign row by ID | `AND org_id =` the caller's tenant, a parameter beside the ID ([INJECTION.md](INJECTION.md#sql)); a foreign ID is `sql.ErrNoRows` | review |
| Tenant from the client | The tenant the middleware checked is the one the query uses; no `OrgID` in the request type ([ACCESS-CONTROL.md](ACCESS-CONTROL.md#the-tenant-the-check-saw)) | review |
| Route outside the auth wrapper | Wrap the whole mux once and list the public patterns in the wrapper ([ACCESS-CONTROL.md](ACCESS-CONTROL.md#authenticate-the-whole-mux)) | review |
| Auth that fails open | Every branch answers and returns: a store or verifier error is `503`, never anonymous; an empty allowlist denies | review |
| Batch, export, import, background job | Authorize each item as the requesting principal when the effect happens ([ACCESS-CONTROL.md](ACCESS-CONTROL.md#every-door-to-the-same-effect)) | review |
| Cache shared across tenants | The tenant in the key: `struct{ org, id string }`, not the ID alone | review |
| Precondition checked, then written: a quota, balance, or one-time code; a record's state; membership; an active account | The precondition in the write's `WHERE`, or a row locked in its transaction ([go-database](../../go-database/SKILL.md#transactions)) | review — `-race` sees no race between two transactions |
| Model output, tool-call arguments | Untrusted input; the tool handler authorizes as the user the agent acts for ([ACCESS-CONTROL.md](ACCESS-CONTROL.md#model-output-and-tool-calls)) | review |
| Command injection | `exec.CommandContext(ctx, "gzip", "--keep", "--", name)`: argv, no shell, `--` before input where the program honors it | `gosec` G204, which fires on this safe form too: suppress it on that line with the reason, as in [Injection](../SKILL.md#injection) |
| XSS | `html/template` (contextual escaping) | review — `gosec` G203 sees an unsafe `template.HTML` conversion and G705 a request value written to the response, not a stored value or a hand-built `Content-Type` |
| Template written by a client | Never `Parse` client text: it calls any exported method on the data; fixed placeholders ([INJECTION.md](INJECTION.md#html-and-templates)) | review — `gosec` G708 sees a request value in `text/template`'s `Parse` only, not `html/template`'s |
| Path traversal | `root.Open(name)` on an `os.Root` opened once at startup ([go-defensive](../../go-defensive/SKILL.md#confine-filesystem-access) owns the form) | review — `gosec` G703 reports a request value in `os.Open` and passes `root.Open`; G304 fires on every variable path, so the bundled config excludes it |
| Upload served inline | `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, a `Content-Type` you derived; or a separate origin. At intake the type comes from the bytes and an extension allowlist, never the client's `Content-Type` ([INJECTION.md](INJECTION.md#html-and-templates)) | review |
| Mail recipients and headers | Bcc only in the envelope, never a header; CR and LF rejected in a header value from input ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#keeping-secrets-out-of-output)) | review |
| SSRF | One check on the first request and every redirect, in the client's `RoundTripper`: `https`, the default port, host by whole label (`host == d` or `strings.HasSuffix(host, "."+d)`) ([INJECTION.md](INJECTION.md#outbound-urls-ssrf)); else a `net.Dialer.Control` that rejects, on the dialed address, `netip.Addr.IsPrivate()`/loopback and the CGNAT and NAT64 prefixes those methods miss ([INJECTION.md](INJECTION.md#arbitrary-public-destinations)) | review — `gosec` G704 reports the request either way ([below](../SKILL.md#a-taint-finding-on-a-defended-line)) |
| Decompression bomb | `io.LimitReader` on the `gzip.Reader`, not only `MaxBytesReader` on the body; the same cap on a fetched response body | review — `gosec` G110 sees `io.Copy` from the reader, not `io.ReadAll` |
| Duration or count from input | Parse, then clamp to a server [min, max]; 0 and huge are both attacks | review |
| Collection from input or from use | A maximum length at decode for a list the client sends (IDs, a split cell, bulk items); a page and a cursor for a collection that grows, a record's children included; an export streamed under a cap ([RESOURCES.md](RESOURCES.md#decoder-bounds), [go-database](../../go-database/SKILL.md#bounded-reads)) | review |
| Import file (XLSX, CSV) | Cap the upload and the unzipped size; a row iterator stopping at the row cap, never the whole sheet in a slice; caps on cells and cell length ([RESOURCES.md](RESOURCES.md#decoder-bounds)) | review |
| Message the server sends per request | Email, one-time code, call, push: a cooldown per recipient and purpose, checked and reserved in one statement before the send ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#messages-a-request-sends)) | review |
| Open redirect | One leading `/`; reject `//`, `\`, and control characters; or an allowlist of hosts | review — `gosec` G710 reports the redirect either way ([below](../SKILL.md#a-taint-finding-on-a-defended-line)) |
| Predictable tokens | `crypto/rand.Text()` / `rand.Read` | `gosec` G404 |
| Timing leak on compare | `subtle.ConstantTimeCompare(a, b) == 1` | review |
| Webhook signature | HMAC over the raw body bytes and the signed timestamp, `hmac.Equal`, a tolerance window, decode only after ([SIGNATURES.md](SIGNATURES.md#inbound-webhook-signatures)) | review |
| Signature or certificate the client submits | Verify before the state changes: over the server's copy of the document, chained to trusted roots at the signing time, revocation checked, the subject's identifier equal to the authenticated user's; display fields from the verified certificate only ([SIGNATURES.md](SIGNATURES.md#signatures-the-client-submits)) | review |
| Account enumeration at login | A dummy hash for an unknown user, one error for both failures, a semaphore on concurrent hashes ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#passwords)) | review |
| Weak password hash | argon2id (or `crypto/pbkdf2` when stdlib-only) | review — G401 and the G501/G505 import blocklists catch MD5/SHA1 only, not `sha256.Sum256(password)` |
| `InsecureSkipVerify: true` | Never outside a test against a local self-signed server; `RootCAs` for a private CA | `gosec` G402 |
| `MinVersion` | Leave unset (1.2 is the default) unless the service is TLS 1.3-only | `gosec` G402 |
| `CurvePreferences` | No list: the default has `X25519MLKEM768`, `SecP256r1MLKEM768`, and `SecP384r1MLKEM1024`. A list that omits any is a finding, fixed by deleting it, not reordering it (order is ignored); only opt-in `MLKEM1024` needs a list ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#tls)) | review |
| CSRF | `http.NewCrossOriginProtection().Handler(mux)`; it passes `GET`, `HEAD`, and `OPTIONS`, so those methods never change state, and a cookie-authenticated WebSocket checks `Origin` itself at the handshake | review |
| CORS with credentials | Exact-origin allowlist, `Vary: Origin`; the same list in `AddTrustedOrigin` ([HTTP Surface](../SKILL.md#http-surface)) | review |
| Secret in a log, `fmt`, or JSON | The secret type in [go-logging](../../go-logging/SKILL.md#what-not-to-log), which covers an exported struct field; a struct with the secret in an unexported field prints itself without it (same section) | review |
| Detail returned in an error, a generated file, or a message | On every channel the client sees — the response, an import report or export, an email, a notification — a validation error stays specific and any other error becomes generic text; its detail goes to the server log, never `err.Error()` into the channel | review |
| Known CVE in deps | `govulncheck ./...` (gate) | gate |
