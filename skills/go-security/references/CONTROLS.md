# Operation-specific controls

> Sources: [Go Security](../SKILL.md#quick-reference) and the linked control owners.
> Authority: project policy and examples.
> Last verified: 2026-12-16

| Threat | Defense | Caught by |
|---|---|---|
| SQL injection | Pass values as `QueryContext(ctx, q, args...)` parameters. Select identifiers with a `switch` over known names. | `gosec` G201/G202 and G701 for a request value in query text |
| Foreign row by ID | Bind the caller's tenant beside the ID with `AND org_id =` ([INJECTION.md](INJECTION.md#sql)). Return `sql.ErrNoRows` for a foreign ID. | review |
| Tenant from the client | Use the tenant that middleware checked. Exclude `OrgID` from the request type ([ACCESS-CONTROL.md](ACCESS-CONTROL.md#the-tenant-the-check-saw)). | review |
| Route outside the auth wrapper | Wrap the whole mux once. List public patterns in the wrapper ([ACCESS-CONTROL.md](ACCESS-CONTROL.md#authenticate-the-whole-mux)). | review |
| Auth that fails open | Respond and return on each failure. Return `503` for store or verifier errors. Never fall back to anonymous access. Deny access for an empty allowlist. | review |
| Batch, export, import, background job | Authorize each item as the requesting principal when the effect happens ([ACCESS-CONTROL.md](ACCESS-CONTROL.md#every-door-to-the-same-effect)). | review |
| Cache shared across tenants | Include the tenant and ID in the key, e.g. `struct{ org, id string }`. | review |
| Write depends on quota, balance, one-time code, state, membership or active account | Put the precondition in `WHERE` or lock the row within the transaction ([go-database](../../go-database/SKILL.md#transactions)). | review. `-race` cannot detect races between transactions. |
| Model output, tool-call arguments | Treat these as untrusted. In the tool handler, authorize as the user the agent represents ([ACCESS-CONTROL.md](ACCESS-CONTROL.md#model-output-and-tool-calls)). | review |
| Command injection | `exec.CommandContext(ctx, "gzip", "--keep", "--", name)`: argv, no shell, `--` before input where the program honors it | `gosec` G204, which fires on this safe form too: suppress it on that line with the reason, as in [Injection](../SKILL.md#injection) |
| XSS | `html/template` (contextual escaping) | review — `gosec` G203 sees an unsafe `template.HTML` conversion and G705 a request value written to the response, not a stored value or a hand-built `Content-Type` |
| Template written by a client | Never `Parse` client text: it calls any exported method on the data; fixed placeholders ([INJECTION.md](INJECTION.md#html-and-templates)) | review — `gosec` G708 sees a request value in `text/template`'s `Parse` only, not `html/template`'s |
| Path traversal | `root.Open(name)` on an `os.Root` opened once at startup ([go-defensive](../../go-defensive/SKILL.md#confine-filesystem-access) owns the form) | review — `gosec` G703 reports a request value in `os.Open` and passes `root.Open`; G304 fires on every variable path, so the bundled config excludes it |
| Upload served inline | `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, a `Content-Type` you derived; or a separate origin. At intake the type comes from the bytes and an extension allowlist, never the client's `Content-Type` ([INJECTION.md](INJECTION.md#html-and-templates)) | review |
| Mail recipients and headers | Keep unrelated addresses out of visible headers. Use provider `Bcc` or blind SMTP envelope recipients. Reject CR and LF in input header values ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#keeping-secrets-out-of-output)) | review |
| SSRF | One check on the first request and every redirect, in the client's `RoundTripper`: `https`, the default port, host by whole label (`host == d` or `strings.HasSuffix(host, "."+d)`) ([INJECTION.md](INJECTION.md#outbound-urls-ssrf)); else a `net.Dialer.Control` that rejects, on the dialed address, `netip.Addr.IsPrivate()`/loopback and the CGNAT and NAT64 prefixes those methods miss ([INJECTION.md](INJECTION.md#arbitrary-public-destinations)) | review — `gosec` G704 reports the request either way ([below](../SKILL.md#a-taint-finding-on-a-defended-line)) |
| Decompression bomb | Limit compressed input with `MaxBytesReader`. Apply `io.LimitReader` to the `gzip.Reader` and cap fetched response bodies too. | review. `gosec` G110 detects `io.Copy` from the reader but misses `io.ReadAll`. |
| Duration or count from input | Parse the value. Clamp it to server limits [min, max]. Guard against zero and huge values. | review |
| Collection from input or from use | Cap IDs, split cells and bulk items at decode time. Page growing collections and children with a cursor. Stream exports under a cap ([RESOURCES.md](RESOURCES.md#decoder-bounds), [go-database](../../go-database/SKILL.md#bounded-reads)). | review |
| Import file (XLSX, CSV) | Limit upload and expanded sizes. Stream rows. Reject the first row over the limit without reading the rest. Limit cell count and length ([RESOURCES.md](RESOURCES.md#decoder-bounds)). | review |
| CSV export with text from users | A spreadsheet runs a cell that starts with `=`, `+`, `-`, `@`, tab or CR as a formula. Prefix such a text cell with `'` before `csv.Writer.Write`. Leave numeric columns unchanged. If a program must read back the exact text, keep it and report the risk. Quoting by `encoding/csv` does not help. | review |
| Message the server sends per request | For email, one-time codes, calls and push messages, check and reserve the cooldown in one statement before sending. Scope it by recipient and purpose ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#messages-a-request-sends)). | review |
| Open redirect | Require one leading `/`. Reject `//`, `\` and control characters. Alternatively, allow only approved hosts. | review. `gosec` G710 reports the redirect even when it is defended ([details](../SKILL.md#a-taint-finding-on-a-defended-line)). |
| Predictable tokens | `crypto/rand.Text()` / `rand.Read` | `gosec` G404 |
| Timing leak on compare | `subtle.ConstantTimeCompare(a, b) == 1` | review |
| Webhook signature | Verify HMAC over raw body bytes and signed timestamp with `hmac.Equal`. Check timestamp tolerance. Decode only after both checks ([SIGNATURES.md](SIGNATURES.md#inbound-webhook-signatures)). | review |
| Client signature or certificate | Before changing state, verify the signature over the server's copy of the document. Verify the chain to trusted roots at signing time. Check revocation. Match the subject ID to the authenticated user. Display fields only from the verified certificate ([SIGNATURES.md](SIGNATURES.md#signatures-the-client-submits)). | review |
| Account enumeration at login | Use a dummy hash for unknown users. Return one error for both failures. Limit concurrent hashes with a semaphore ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#passwords)). | review |
| Weak password hash | argon2id (or `crypto/pbkdf2` when stdlib-only) | review — G401 and the G501/G505 import blocklists catch MD5/SHA1 only, not `sha256.Sum256(password)` |
| `InsecureSkipVerify: true` | Never outside a test against a local self-signed server; `RootCAs` for a private CA | `gosec` G402 |
| `MinVersion` | Leave unset (1.2 is the default) unless the service is TLS 1.3-only | `gosec` G402 |
| `CurvePreferences` | No list: the default has `X25519MLKEM768`, `SecP256r1MLKEM768`, and `SecP384r1MLKEM1024`. A list with no hybrid is a finding. A list with only some hybrids is hardening. Fix either by deleting the list, not reordering it (order is ignored); only opt-in `MLKEM1024` needs a list ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#tls)) | review |
| CSRF | `http.NewCrossOriginProtection().Handler(mux)`; it passes `GET`, `HEAD`, and `OPTIONS`, so those methods never change state, and a cookie-authenticated WebSocket checks `Origin` itself at the handshake | review |
| CORS with credentials | Exact-origin allowlist, `Vary: Origin`; the same list in `AddTrustedOrigin` ([HTTP Surface](../SKILL.md#http-surface)) | review |
| Secret in a log, `fmt`, or JSON | The secret type in [go-logging](../../go-logging/SKILL.md#what-not-to-log), which covers an exported struct field; a struct with the secret in an unexported field prints itself without it (same section) | review |
| Detail returned in an error, a generated file, or a message | On every channel the client sees — the response, an import report or export, an email, a notification — a validation error stays specific and any other error becomes generic text; its detail goes to the server log, never `err.Error()` into the channel | review |
| Known CVE in deps | `govulncheck ./...` (gate) | gate |
