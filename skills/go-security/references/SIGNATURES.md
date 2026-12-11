# Signatures Made by Someone Else

> Sources: `crypto/hmac`, `crypto/x509`, `crypto/ecdsa`, `crypto/sha256` package docs; OWASP Webhook Security; CWE-295, CWE-345, CWE-347
> Authority: normative for the order of checks; the provider's documentation decides header names and formats
> Last verified: 2026-12-11

A signature the service receives is a claim about who wrote which bytes.
The check answers both halves before anything acts on the message: the
bytes are the ones the server holds, and the signer is the one the operation
needs.

## Contents

- [Inbound webhook signatures](#inbound-webhook-signatures)
- [Signatures the client submits](#signatures-the-client-submits)

---

## Inbound webhook signatures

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

## Signatures the client submits

A signed document, an approval with a qualified electronic signature, a
certificate pasted into a form: the client sends a signature and the
certificate that should verify it. Stored as received, they prove nothing —
the client chose both. The server verifies before the state changes:

```go
func verifySubmittedSignature(doc, sig, certDER []byte, roots, intermediates *x509.CertPool, signedAt time.Time, userID string) (*x509.Certificate, error) {
    cert, err := x509.ParseCertificate(certDER)
    if err != nil {
        return nil, fmt.Errorf("signature certificate: %w", err)
    }
    if _, err := cert.Verify(x509.VerifyOptions{
        Roots:         roots,
        Intermediates: intermediates,
        CurrentTime:   signedAt,                                // the signing time, not the time of this check
        KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageAny}, // the default asks for server auth
    }); err != nil {
        return nil, fmt.Errorf("signature certificate chain: %w", err)
    }
    if cert.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
        return nil, errors.New("signature certificate: not issued for signing")
    }
    if cert.Subject.SerialNumber != userID { // the identifier stored at registration, not a display name
        return nil, errors.New("signature certificate: issued to another person")
    }
    pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
    if !ok {
        return nil, errors.New("signature certificate: key algorithm not allowed")
    }
    digest := sha256.Sum256(doc) // the document the server holds, never a digest the client sent
    if !ecdsa.VerifyASN1(pub, digest[:], sig) {
        return nil, errors.New("signature: does not match the document")
    }
    return cert, nil
}
```

- **What was signed** is the server's copy: the stored document, or the hash
  the server computed and handed to the signing client. A digest the request
  carries is the client's claim about the document.
- **When** is a time the client did not choose: a timestamp token from a
  trusted timestamp authority inside the signature, or the time the server
  received it.
- **Revocation** is not in `Verify`: it checks the chain and the validity
  period only. Check OCSP or the CRL as of the signing time through the
  provider, and record the answer beside the signature.
- **Who** is the identifier the provider puts in the certificate — a subject
  serial number, a tax or personal ID in an extension — compared with the one
  stored for the authenticated user. A name is not an identifier.
- **Algorithms and formats** outside `crypto/*` — national curves, CAdES or
  XAdES containers — go through the provider's verifier SDK or service with
  the same order of checks. A stub verifier never sets the signed state: an
  unavailable verifier leaves the request unsigned and says so.

The signature, the certificate, and the state change go into one
transaction, after the check returns. A stamp or report that shows the
signer's name reads it from the verified certificate, never from a field the
client sent beside it.
