# Secrets, Credentials, and Cryptography

> Sources: `crypto/*`, `crypto/tls`, `crypto/subtle`, `net/http` package docs; go.dev/blog/fips140; OWASP Password Storage Cheat Sheet
> Authority: normative for stdlib API choices; project policy for the argon2 default
> Last verified: 2026-10-26

**Do not invent cryptography.** Select a primitive listed in this file.
Each one is in the standard library or a Go-team-maintained package. Protect the key material.

## Contents

- [Where secrets live](#where-secrets-live)
- [Comparing secrets](#comparing-secrets)
- [Passwords](#passwords)
- [Tokens, IDs, and nonces](#tokens-ids-and-nonces)
- [Encryption at rest](#encryption-at-rest)
- [TLS](#tls)
- [Cookies and sessions](#cookies-and-sessions)
- [Keeping secrets out of output](#keeping-secrets-out-of-output)
- [Deprecated and replaced](#deprecated-and-replaced)

---

## Where secrets live

- Load secrets at startup from a mounted file or environment variables.
  Keep secrets out of the repository and binary. Flag defaults are
  literals in the binary.
- Prefer a mounted file such as `/run/secrets/...` when available.
  Environment variables can leak through `/proc/<pid>/environ`, crash
  dumps and child processes. `exec.Command` inherits `os.Environ()`
  unless you set `cmd.Env`.
- For rotation on restart, read once. Only if the service must rotate
  without redeploying, use a small accessor to reload on `SIGHUP` or a timer.
- To save a key, create a temporary file with `os.CreateTemp` in the
  target directory (mode 0o600). Then use `os.Rename`.
  `os.WriteFile(p, key, 0o600)` preserves an existing file's mode.

---

## Comparing secrets

`==` on strings returns at the first differing byte; a remote attacker with
enough samples recovers the prefix. Compare anything secret in constant time
(`subtle.ConstantTimeCompare(got, want) == 1`).

Applies to API keys, HMAC tags, session IDs, and password-reset tokens.
`ConstantTimeCompare` returns at once if the lengths differ. If the format
fixes a public length, as for a MAC or a generated token, this reveals nothing.
Do not report it. If the length is secret, hash both sides with
`sha256.Sum256` before the comparison. Never verify a password this way.
Use [Passwords](#passwords).

An inbound webhook's MAC is a signature someone else made; its check, from
the raw body to the replay window, is in
[SIGNATURES.md](SIGNATURES.md#inbound-webhook-signatures).

---

## Passwords

A password hash must be **slow and memory-hard**. SHA-256 (with or without a salt)
is neither and falls to GPU brute force at billions per second.

| Option | Where | When |
|---|---|---|
| `argon2.IDKey` (argon2id) | `golang.org/x/crypto/argon2` | Default. `x/crypto` is Go-team maintained; the module is already indirect in most services |
| `bcrypt.GenerateFromPassword` | `golang.org/x/crypto/bcrypt` | Existing bcrypt stores; above 72 bytes `GenerateFromPassword` returns `ErrPasswordTooLong`, so a longer policy pre-hashes to a fixed encoding (base64 of HMAC-SHA256) |
| `pbkdf2.Key` | `crypto/pbkdf2` | Stdlib-only constraint or FIPS 140 mode; ≥600 000 iterations with SHA-256 |

```go
salt := make([]byte, 16)
rand.Read(salt)
// OWASP baseline: 19 MiB memory, 2 iterations, 1 thread, 32-byte tag
hash := argon2.IDKey([]byte(pw), salt, 2, 19*1024, 1, 32)
```

Store `salt`, the parameters, and `hash` together (the PHC string format
`$argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>`) so parameters can be raised
later and old hashes re-verified. Verify with `subtle.ConstantTimeCompare`.

The login around the hash leaks what the hash protects. An early return for
an unknown email answers in microseconds instead of the hash's tens of
milliseconds, which lists the accounts that exist. Each argon2id run holds
19 MiB, so unbounded concurrent logins exhaust memory. The fragment below has
`verify` as the argon2id-and-compare step above and `a.slots` as a
`chan struct{}` sized to `runtime.GOMAXPROCS(0)`:

```go
func (a *Auth) login(ctx context.Context, email, pw string) (string, error) {
    cred, err := a.store.Credential(ctx, email)
    switch {
    case errors.Is(err, ErrNoUser):
        cred = a.dummy // production parameters, random salt and hash made at startup
    case err != nil:
        return "", err
    }
    select {
    case a.slots <- struct{}{}:
    case <-ctx.Done():
        return "", ctx.Err()
    }
    ok := verify(cred, pw)
    <-a.slots
    if !ok || cred.UserID == "" {
        return "", ErrBadCredentials // one error and one response text for both failures
    }
    return cred.UserID, nil
}
```

Registration and password reset answer the same way: "if the address is
registered, an email is on its way". Per-account and per-client throttling of
attempts is [go-resilience](../../go-resilience/SKILL.md)'s rate limiting.

### Messages a request sends

Reset forms and logins can send one-time codes, place calls, or email set-password
links. Each request costs money and reaches a person's inbox or phone. Attempt throttling
counts requests, not messages, so it does not bound these. Before each send, check
and reserve a cooldown per recipient and purpose in one
statement. Use an insert with a unique constraint on recipient, purpose, and
window. A second request then fails the constraint. Alternatively, use `UPDATE …
SET last_sent = ?
WHERE user_id = ? AND purpose = ? AND (last_sent IS NULL OR last_sent < ?)` that
must change one row. Without the `IS NULL` branch the first message is never sent.
The row must exist beforehand
([go-database](../../go-database/SKILL.md#transactions) owns the form). A
`COUNT` of recent sends followed by an `INSERT` lets two concurrent requests
both count zero. During the cooldown, send nothing new. Return the usual response so it does not
reveal the last send time.

---

## Tokens, IDs, and nonces

Use `crypto/rand` for anything an attacker must not predict. Use `math/rand/v2`
for other purposes such as jitter, sampling, and shuffles. If `gosec` G404 still
fires there, suppress it on that line with the reason. See
[go-linting](../../go-linting/SKILL.md#nolint-directives).
[go-defensive](../../go-defensive/SKILL.md) owns the form; the choice table:

| Need | Call |
|---|---|
| URL-safe secret string (session ID, reset token) | `rand.Text()` (128 bits, base32) |
| Raw key material | `rand.Read(buf)`, no error check ([go-defensive](../../go-defensive/SKILL.md#crypto-rand) owns the contract) |
| UUID | stdlib `uuid` on the dependency ladder ([go-packages](../../go-packages/SKILL.md)) |
| Nonce for AES-GCM | `cipher.NewGCMWithRandomNonce` for new formats; explicit nonces only when the protocol requires them |

A token that must expire carries its expiry server-side (a store lookup) or
inside a signed payload (HMAC) — never trust a client-supplied expiry. For
client-supplied signed tokens, use a fixed algorithm allowlist and keys you
already hold. This includes JWT, PASETO, and cookies you signed. Bind each key to
one algorithm. Use `kid` only to select among those keys. Never
treat it as a file, URL, or query. Never let `alg`, `jku`, or `x5u` select a key
or disable verification (`alg: none`). Explicitly require `exp`. Libraries may
accept tokens without it by default. Check
`exp` against the server clock. Check `iss` and `aud` against fixed values to
reject tokens for other services. A token that must be revocable
before `exp` carries an ID looked up server-side.

---

## Encryption at rest

Authenticated encryption only. `AES-GCM` (`cipher.NewGCMWithRandomNonce`
for a new format) or `chacha20poly1305` (`x/crypto`); unauthenticated modes (`NewCBCEncrypter`,
`NewCTR`, the deprecated `NewOFB`/`NewCFB*`) let an attacker flip bits
undetected.

```go
block, err := aes.NewCipher(key)
if err != nil { return nil, err }
aead, err := cipher.NewGCMWithRandomNonce(block)
if err != nil { return nil, err }
ct := aead.Seal(nil, nil, plaintext, additionalData) //nolint:gosec // G407: this AEAD draws the nonce itself and takes nil
```

The random-nonce AEAD prefixes the nonce itself: `NonceSize()` is zero; pass
nil for the nonce to both `Seal` and `Open`. Retain `cipher.NewGCM` when an
existing protocol requires explicit nonces, and preserve its format and
uniqueness rules. Never reuse a nonce with the same key.

Derive per-purpose keys from one master with `hkdf.Key` (`crypto/hkdf`)
instead of reusing a key across purposes. GCM's 96-bit nonce limits a
single key to ~2³² messages before the birthday bound matters — rotate or use
`chacha20poly1305.NewX` (192-bit nonce) for high-volume streams. Prefix each
stored ciphertext with a key ID, so rows written before a rotation still open.

---

## TLS

The `crypto/tls` defaults are safe: TLS 1.2 minimum, curated cipher suites,
post-quantum key exchange negotiated automatically. Configure only what you
must:

```go
cfg := &tls.Config{
    MinVersion: tls.VersionTLS13, // a TLS 1.3-only service; otherwise leave it unset
}
```

It goes in `http.Server.TLSConfig`; the rest of that server, `ReadHeaderTimeout`
included, is [go-http](../../go-http/SKILL.md#server-construction)'s.

- `InsecureSkipVerify: true` outside a test with a local self-signed server is
  a finding, always. For a private CA, set `RootCAs`.
- **`CurvePreferences`**: the default already negotiates the post-quantum hybrids,
  `X25519MLKEM768`, `SecP256r1MLKEM768`, and `SecP384r1MLKEM1024`. Use an explicit
  list only to add standalone `MLKEM1024`. This requires opt-in
  (`defaultCurveEnabled` in `crypto/tls` returns false for it).
  A list with **no** hybrid is a finding, even if it has `MLKEM1024`: a peer
  with the default list gets classical key exchange or a failed handshake. A
  list with only some hybrids is hardening: a peer that offers only a missing
  one gets the same result. Keep a list that has them all.
- `GODEBUG=tlsrsakex=1`-style knobs no longer re-enable weak options. Report
  one as a build or startup failure, not as weak TLS. Go removed `tlsrsakex`, `tls3des`, `tls10server`, and
  `tlsunsafeekm`. A `godebug`
  line in `go.mod` or a `//go:debug` directive naming one fails the build. An
  environment pin such as `GODEBUG=tlsrsakex=1` in a Dockerfile prevents startup
  and can cause a crash loop at deployment.
- `x509.SystemCertPool` honors `SSL_CERT_FILE` and `SSL_CERT_DIR` on Windows
  and macOS as well as Linux: an environment variable can replace the platform trust store. Audit it wherever the environment is not
  yours; `GODEBUG=x509sslcertoverrideplatform=0` restores the platform store.
- mTLS: `ClientAuth: tls.RequireAndVerifyClientCert` with `ClientCAs`; identity
  comes from `r.TLS.VerifiedChains[0][0]`
  ([ACCESS-CONTROL.md](ACCESS-CONTROL.md#service-identity)), never from a header.
- FIPS 140-3: `GODEBUG=fips140=on` enables runtime FIPS mode; it does not
  select a validated module snapshot. Select a currently validated version
  with build-time `GOFIPS140`, check its supported algorithms and deployment
  requirements, and verify the binary with `go version -m`. See the
  [Go FIPS documentation](https://go.dev/blog/fips140).
- Post-quantum *signatures*: `crypto/tls` advertises the `tls.MLDSA44`/`MLDSA65`/
  `MLDSA87` schemes by default. To use them, issue a chain with `x509.MLDSA` keys
  (`crypto/mldsa`, FIPS 204). The certificate enables signatures independently of
  `tls.Config`. Public CAs do not issue ML-DSA certificates
  yet, so this is a private-PKI and internal-mTLS option today.
  `crypto/mldsa` returns an error under FIPS 140-3 module v1.0.0 — v1.26.0 or
  later is required.

---

## Cookies and sessions

- Regenerate the session ID on login and privilege change (fixation).
- Invalidate server-side on logout; clearing the cookie is cosmetic.
- A password change or reset, an MFA change, and an account disable revoke
  every other session and refresh token of that account. When an admin or inactivity
  job disables an account, revoke its unused reset,
  invite, and set-password tokens. Links sent before the disable must still fail
  after reactivation.
- Generate a reset token with `rand.Text()`. Store its hash. Bind it to one user
  and one purpose. Limit its lifetime to minutes. Consume it with one conditional
  delete. Revoke it when you issue a newer token. Consuming it checks the account is still active
  in the same statement that writes the password.
- CSRF for state-changing requests: `http.NewCrossOriginProtection` in
  [go-http](../../go-http/SKILL.md). Without `Sec-Fetch-Site` it compares `Origin`
  with `Host`, and it allows a request
  that carries neither. Add a per-session token in a hidden field only when
  state-changing requests can arrive with neither `Sec-Fetch-Site` nor `Origin`.

---

## Keeping secrets out of output

| Sink | Defense |
|---|---|
| Logs, `fmt`, JSON — including a struct field holding the secret | The secret type in [go-logging](../../go-logging/SKILL.md#what-not-to-log) |
| Mail recipients and headers | Keep blind recipients in the `smtp.SendMail` envelope only. Never write their addresses into message headers. Reject CR and LF in input header values. Encode non-ASCII text with `mime.QEncoding`. |
| Panics and crash dumps | Keep secrets out of panic values and errors that reach one: the report goes to stderr, and `debug.SetCrashOutput` only adds a file beside it. Whatever collects stderr is a log sink, governed like the logs |
| Goroutine labels (`pprof.Do`, `pprof.SetGoroutineLabels`) | A panic traceback prints them as `goroutine 7 [running] {route: "/orders"}`, and goroutines inherit them. Use bounded values such as a route or a job name, never an email or a token. If a dependency sets sensitive labels, run with `GODEBUG=tracebacklabels=0` |

When combining messages for unrelated recipients, use the provider's `Bcc`
field or separate deliveries. Keep private addresses out of `To` and `Cc`.
Preserve direct addressing for a single recipient when the caller expects it.
Test delivery and visibility separately. Check who receives each message
and which addresses each recipient can see.

---

## Deprecated and replaced

| Avoid | Use |
|---|---|
| `cipher.NewOFB`, `NewCFB*` | AEAD (`NewGCMWithRandomNonce`, or `NewGCM` for an existing nonce format) or `NewCTR` + HMAC |
| `rsa.EncryptPKCS1v15` for new designs | `rsa.EncryptOAEP` for an existing RSA format; for a new one, `crypto/hpke` `Seal`/`Open` with `hpke.MLKEM768X25519()`, never a hand-built KEM + KDF + AEAD |
| `golang.org/x/crypto/{sha3,hkdf,pbkdf2}` | `crypto/{sha3,hkdf,pbkdf2}` |
