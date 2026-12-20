# Outbound HTTP

> Sources: Go 1.27 standard library and linked owner guidance.
> Authority: project policy and examples.
> Last verified: 2026-12-16

## Clients

- Build one tuned `*http.Transport` and one ordinary
  `*http.Client{Timeout: d, Transport: t}` per dependency. Reuse both.
  Avoid `http.Get`, `http.Post` and `http.DefaultClient`. They have no timeout.
- Clone `http.DefaultTransport` and tune its connection pool. Clients
  with nil `Transport` share that pool, which keeps two idle connections
  per host (`http.DefaultMaxIdleConnsPerHost`).
- A `&http.Transport{...}` literal loses `ProxyFromEnvironment` and the
  dial, TLS-handshake and idle-connection timeouts. The SSRF dialer in
  [go-security](../../go-security/SKILL.md) intentionally omits the proxy.
  With `DialContext` or `TLSClientConfig` set on that literal, enable
  `ForceAttemptHTTP2` for HTTP/2. Otherwise it uses HTTP/1.1 and ignores
  the `HTTP2` config.
- For persistent HTTP/2 connections, set `SendPingTimeout`. Zero disables
  health checks. If a NAT silently drops a connection, every multiplexed
  request or watch stream can hang until its deadline.
- Keep `Client.Timeout` for ordinary requests. It covers the entire body.
  Give streams a separate client without that timeout. Bound each stream
  with its request context.

  ```go
  t := http.DefaultTransport.(*http.Transport).Clone()
  t.MaxIdleConnsPerHost = 32
  t.HTTP2 = &http.HTTP2Config{SendPingTimeout: 30 * time.Second}
  client := &http.Client{Timeout: 10 * time.Second, Transport: t}
  streams := &http.Client{Transport: t} // no Timeout: a watch lives until its ctx ends
  ```
- Use `http.NewRequestWithContext(ctx, ...)`. The `noctx` linter flags
  the unbounded form.
- Give each attempt a fresh `bytes.NewReader` over immutable bytes.
  Never rewind the previous reader or refill a shared or pooled buffer.
  The Transport can read after `Do` returns on a 4xx/5xx from headers,
  timeout or cancellation. On HTTP/2, `Close` can overlap `Read`.
  Rewriting the bytes races with the Transport's body writer (`-race`).
- After the `err != nil` return, call `defer resp.Body.Close()` for
  every status. `bodyclose` flags omissions. On error, `Do` leaves no
  body to close.
- Bound untrusted bodies. Close on every path. `Close` drains up to
  256 KiB and 50 ms of unread HTTP/1 data for connection reuse.
  For a rejected response, avoid copying an unbounded body to
  `io.Discard`. Close it in the function handling one attempt. If the
  contract requires reading error details, limit the read and handle its
  error. Keep cleanup in one place across status branches.
  Follow [cleanup error handling](../../go-error-handling/SKILL.md)
  when a close fails.
- Check `resp.StatusCode` before decoding. A 5xx body can have another format.
- Use [go-resilience](../../go-resilience/SKILL.md) for retry eligibility,
  `Retry-After`, replay safety and coordinated budgets. Status alone
  cannot establish replay safety.

### Bounded Response Bodies

For a strict response-size limit, read at most the limit plus one byte,
reject an oversized result, then decode the complete buffer into `dst`.
A decoder can finish its first object before `io.LimitReader` reaches its
limit; that alone does not enforce the size of the whole response.

```go
const maxBody = 64 << 10
body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
if err != nil {
    return fmt.Errorf("read response: %w", err)
}
if len(body) > maxBody {
    return fmt.Errorf("response exceeds %d bytes", maxBody)
}
return json.Unmarshal(body, dst)
```

`bash <installed-skill-dir>/../go-security/scripts/check-bounds.sh` reports
`io.ReadAll` of a body without the limit (`readall-response-body`).
