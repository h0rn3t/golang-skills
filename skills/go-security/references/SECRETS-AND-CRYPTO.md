# Secrets, Credentials, and Cryptography

> Sources: `crypto/*`, `crypto/tls`, `crypto/subtle`, `net/http` package docs; go.dev/blog/fips140; OWASP Password Storage Cheat Sheet
> Authority: normative for stdlib API choices; project policy for the argon2 default
> Minimum Go: 1.24 for `crypto/pbkdf2`, `crypto/hkdf`, `crypto/sha3`, `crypto/mlkem`, `rand.Text`; 1.26 for `crypto/hpke`
> Last verified: 2026-10-26

Rule zero: **do not invent cryptography**. Every primitive below is a stdlib
or Go-team-maintained call. The job is choosing the right one and handling the
key material around it.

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

Environment variables or a mounted file, read once at startup, absent from
the binary and the repository. A flag *default* is a literal in the binary.

- Prefer a file (`/run/secrets/...`) to an env var where the platform offers
  one: env vars leak through `/proc/<pid>/environ`, crash dumps, and child
  processes (`exec.Command` inherits `os.Environ()` unless `cmd.Env` is set).
- Rotate without redeploy: hold the secret behind a small accessor that
  re-reads on `SIGHUP` or a timer only if the service actually needs it —
  otherwise the restart *is* the rotation.
- A key written to disk goes to `os.CreateTemp` in the target directory
  (mode 0o600), then `os.Rename`: `os.WriteFile(p, key, 0o600)` keeps the mode
  of a file that already exists.

---

## Comparing secrets

`==` on strings returns at the first differing byte; a remote attacker with
enough samples recovers the prefix. Compare anything secret in constant time
(`subtle.ConstantTimeCompare(got, want) == 1`).

Applies to API keys, HMAC tags, session IDs, and password-reset tokens. Hash
both sides first (`sha256.Sum256`) when the reference value has variable
length and you want to hide even that.

### Inbound webhook signatures

The MAC covers the bytes the sender wrote. Verify it on the raw body before
any decoding: re-encoded JSON is a different message. Sign and check the
timestamp too, because a valid request captured once can otherwise be replayed
forever. Header names, the signed-string format, and the tolerance are the
provider's; the order of checks is not:

```go
// ✗ Bad — hex.EncodeToString(mac.Sum(nil)) == header, or a MAC over json.Marshal(decoded)
const webhookTolerance = 5 * time.Minute

func verifyWebhook(w http.ResponseWriter, r *http.Request, secret []byte, now time.Time) ([]byte, error) {
    body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
    if err != nil {
        return nil, err
    }
    tsHeader := r.Header.Get("X-Webhook-Timestamp")
    ts, err := strconv.ParseInt(tsHeader, 10, 64)
    if err != nil {
        return nil, errors.New("webhook: bad timestamp")
    }
    if d := now.Sub(time.Unix(ts, 0)); d > webhookTolerance || d < -webhookTolerance {
        return nil, errors.New("webhook: timestamp outside tolerance")
    }
    got, err := hex.DecodeString(r.Header.Get("X-Webhook-Signature"))
    if err != nil {
        return nil, errors.New("webhook: bad signature")
    }
    mac := hmac.New(sha256.New, secret)
    mac.Write([]byte(tsHeader + ".")) // the timestamp is signed, so it cannot be swapped
    mac.Write(body)
    if !hmac.Equal(got, mac.Sum(nil)) {
        return nil, errors.New("webhook: signature mismatch")
    }
    return body, nil // decode these bytes; r.Body is spent
}
```

The window bounds replay; a delivery repeated inside it is a duplicate, and
deduplicating by event ID is [go-resilience](../../go-resilience/SKILL.md)'s.

---

## Passwords

A password hash must be **slow and memory-hard**; SHA-256 (with or without a
salt) is neither and falls to GPU brute force at billions per second.

| Option | Where | When |
|---|---|---|
| `argon2.IDKey` (argon2id) | `golang.org/x/crypto/argon2` | Default. `x/crypto` is Go-team maintained; the module is already indirect in most services |
| `bcrypt.GenerateFromPassword` | `golang.org/x/crypto/bcrypt` | Existing bcrypt stores; above 72 bytes `GenerateFromPassword` returns `ErrPasswordTooLong`, so a longer policy pre-hashes to a fixed encoding (base64 of HMAC-SHA256) |
| `pbkdf2.Key` | `crypto/pbkdf2` (Go 1.24+) | Stdlib-only constraint or FIPS 140 mode; ≥600 000 iterations with SHA-256 |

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

---

## Tokens, IDs, and nonces

`crypto/rand` for anything an attacker must not predict; `math/rand/v2` for
everything else (jitter, sampling, shuffles), where `gosec` G404 still fires:
suppress it on that line with the reason, as
[go-linting](../../go-linting/SKILL.md#nolint-directives) shows.
[go-defensive](../../go-defensive/SKILL.md) owns the form; the choice table:

| Need | Call |
|---|---|
| URL-safe secret string (session ID, reset token) | `rand.Text()` (Go 1.24+, 128 bits, base32) |
| Raw key material | `rand.Read(buf)`, no error check ([go-defensive](../../go-defensive/SKILL.md#crypto-rand) owns the contract) |
| UUID | stdlib `uuid` on the dependency ladder ([go-packages](../../go-packages/SKILL.md)) |
| Nonce for AES-GCM | `cipher.NewGCMWithRandomNonce` (Go 1.24+) for new formats; explicit nonces only when the protocol requires them |

A token that must expire carries its expiry server-side (a store lookup) or
inside a signed payload (HMAC) — never trust a client-supplied expiry. When
the payload is a signed token the client presents (JWT, PASETO, a cookie you
signed), verification takes a fixed algorithm allowlist and keys you already
hold. `kid` only chooses among those keys, each bound to one algorithm, and
never names a file, URL, or query; `alg`, `jku`, and `x5u` in the token never
select a key or turn verification off (`alg: none`). A token without `exp`
is rejected — libraries accept one unless told to require it — `exp` is
checked against the server clock, and `iss` and `aud` against fixed values,
so a token minted for another service fails. A token that must be revocable
before `exp` carries an ID looked up server-side.

---

## Encryption at rest

Authenticated encryption only. `AES-GCM` (`cipher.NewGCMWithRandomNonce`,
Go 1.24+, for a new format) or
`chacha20poly1305` (`x/crypto`); unauthenticated modes (`NewCBCEncrypter`,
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

Derive per-purpose keys from one master with `hkdf.Key` (`crypto/hkdf`, Go
1.24+) instead of reusing a key across purposes. GCM's 96-bit nonce limits a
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
- **`CurvePreferences`**: the default already negotiates the post-quantum
  hybrids — `X25519MLKEM768` (Go 1.24+), `SecP256r1MLKEM768` and
  `SecP384r1MLKEM1024` (Go 1.26+) — so an explicit list is needed only to add
  standalone `MLKEM1024` (Go 1.27+), which is opt-in (`defaultCurveEnabled` in
  `crypto/tls` returns false for it). The review finding is a list that
  **omits** the hybrids: one written before 1.24 downgrades every handshake to
  classical key exchange. A list that includes them is deliberate hardening;
  keep it.
- `GODEBUG=tlsrsakex=1`-style knobs re-enable removed weak options; treat
  their presence as a finding. `tlsrsakex`, `tls3des`, `tls10server`, and
  `tlsunsafeekm` were removed in Go 1.27: a `godebug` line in `go.mod` or a
  `//go:debug` directive naming one fails the build, while an environment
  pin (`GODEBUG=tlsrsakex=1` in a Dockerfile) makes the binary refuse to
  start — neither weakens TLS quietly, but the second one is a crash loop
  discovered at deploy.
- Go 1.27 makes `x509.SystemCertPool` honor `SSL_CERT_FILE` and `SSL_CERT_DIR`
  on Windows and macOS as well as Linux: an environment variable can now
  replace the platform trust store. Audit it wherever the environment is not
  yours; `GODEBUG=x509sslcertoverrideplatform=0` restores the platform store.
- mTLS: `ClientAuth: tls.RequireAndVerifyClientCert` with `ClientCAs`; identity
  comes from `r.TLS.VerifiedChains[0][0]`
  ([ACCESS-CONTROL.md](ACCESS-CONTROL.md#service-identity)), never from a header.
- FIPS 140-3: `GODEBUG=fips140=on` enables runtime FIPS mode; it does not
  select a validated module snapshot. Select a currently validated version
  with build-time `GOFIPS140`, check its supported algorithms and deployment
  requirements, and verify the binary with `go version -m`. See the
  [Go FIPS documentation](https://go.dev/blog/fips140).
- Post-quantum *signatures*: Go 1.27 advertises the `tls.MLDSA44`/`MLDSA65`/
  `MLDSA87` schemes by default, but they are used only once a chain is issued
  with `x509.MLDSA` keys (`crypto/mldsa`, FIPS 204) — the certificate, not
  `tls.Config`, is the opt-in. Public CAs do not issue ML-DSA certificates
  yet, so this is a private-PKI and internal-mTLS option today.
  `crypto/mldsa` returns an error under FIPS 140-3 module v1.0.0 — v1.26.0 or
  later is required.

---

## Cookies and sessions

- Regenerate the session ID on login and privilege change (fixation).
- Invalidate server-side on logout; clearing the cookie is cosmetic.
- A password change or reset, an MFA change, and an account disable revoke
  every other session and refresh token of that account.
- A reset token is `rand.Text()`, stored hashed, bound to one user and one
  purpose, valid for minutes, consumed by one conditional delete, and revoked
  when a newer one is issued.
- CSRF for state-changing requests: `http.NewCrossOriginProtection` (Go 1.25+)
  in [go-http](../../go-http/SKILL.md). Without `Sec-Fetch-Site` it compares
  `Origin` with `Host`, and it allows a request that carries neither; add a
  per-session token in a hidden field only when state-changing requests can
  arrive with neither `Sec-Fetch-Site` nor `Origin`.

---

## Keeping secrets out of output

| Sink | Defense |
|---|---|
| Logs, `fmt`, JSON — including a struct field holding the secret | The secret type in [go-logging](../../go-logging/SKILL.md#what-not-to-log) |
| Panics and crash dumps | Keep secrets out of panic values and errors that reach one: the report goes to stderr, and `debug.SetCrashOutput` only adds a file beside it. Whatever collects stderr is a log sink, governed like the logs |

---

## Deprecated and replaced

| Avoid | Use | Since |
|---|---|---|
| `cipher.NewOFB`, `NewCFB*` | AEAD (`NewGCMWithRandomNonce`, or `NewGCM` for an existing nonce format) or `NewCTR` + HMAC | Go 1.24 deprecates |
| `rsa.EncryptPKCS1v15` for new designs | `rsa.EncryptOAEP` for an existing RSA format; for a new one, `crypto/hpke` (Go 1.26+) `Seal`/`Open` with `hpke.MLKEM768X25519()`, never a hand-built KEM + KDF + AEAD | Go 1.26 |
| `golang.org/x/crypto/{sha3,hkdf,pbkdf2}` | `crypto/{sha3,hkdf,pbkdf2}` | Go 1.24 |
