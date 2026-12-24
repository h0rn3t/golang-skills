# Signatures Made by Someone Else

> Sources: `crypto/hmac`, `crypto/x509`, `crypto/ecdsa`, `crypto/sha256` package docs; OWASP Webhook Security; CWE-295, CWE-345, CWE-347
> Authority: normative for the order of checks; the provider's documentation decides header names and formats
> Last verified: 2026-12-11

Before acting on a signed message, verify both the bytes and the signer.
Check the bytes against the server's copy. Check that the operation
permits this signer.

## Contents

- [Inbound webhook signatures](#inbound-webhook-signatures)
- [Signatures the client submits](#signatures-the-client-submits)

---

## Inbound webhook signatures

Use the provider's header names, signed-string format and tolerance.
Check the request in this order.

1. Read the bounded raw body. Re-encoding JSON can change the signed bytes.
2. Check the timestamp against the tolerance window to limit replay.
3. Verify the MAC over the signed timestamp and original body.
4. Decode only after verification succeeds.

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

The client sends a signature and a certificate to verify it. Examples include
signed documents, approvals with qualified electronic signatures, and certificates
pasted into forms. Stored as received, they prove nothing —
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
    const signing = x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment // qualified certificates can set only the second
    if cert.KeyUsage&signing == 0 {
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
- **When**. Use a time independent of the client. Accept a timestamp token from a
  trusted timestamp authority inside the signature or the server's receipt time.
- **Revocation** is not in `Verify`: it checks the chain and the validity
  period only. Check OCSP or the CRL as of the signing time through the
  provider, and record the answer beside the signature.
- **Who**. Compare the provider's certificate identifier with the identifier
  stored for the authenticated user. Examples include a subject serial number or a
  tax or personal ID in an extension. A name is not an identifier.
- **Algorithms and formats** outside `crypto/*` — national curves, CAdES or
  XAdES containers — go through the provider's verifier SDK or service with
  the same order of checks. A stub verifier never sets the signed state: an
  unavailable verifier leaves the request unsigned and says so.

The signature, the certificate, and the state change go into one
transaction, after the check returns. A stamp or report that shows the
signer's name reads it from the verified certificate, never from a field the
client sent beside it.
