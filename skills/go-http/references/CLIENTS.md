# Outbound HTTP

> Sources: Go 1.27 standard library and linked owner guidance.
> Authority: project policy and examples.
> Last verified: 2026-12-16

## Clients

- Never `http.Get`, `http.Post`, or `http.DefaultClient` — no timeout. One
  tuned `*http.Transport` and one `*http.Client{Timeout: d, Transport: t}` per
  dependency, built once and reused. The Transport owns the connection pool: a
  `Client` with a nil `Transport` shares `http.DefaultTransport`, which keeps
  two idle connections per host (`http.DefaultMaxIdleConnsPerHost`). Tune a
  clone of it; a `&http.Transport{...}` literal drops `ProxyFromEnvironment`
  and the dial, TLS-handshake, and idle-connection timeouts (the SSRF dialer in
  [go-security](../../go-security/SKILL.md) drops the proxy on purpose), and with
  `DialContext` or `TLSClientConfig` set it speaks HTTP/1.1 only unless
  `ForceAttemptHTTP2` is true — an `HTTP2` config on it is ignored. A client
  that keeps HTTP/2 connections open — watch streams, many multiplexed
  requests to one host — sets `SendPingTimeout`: at zero no health
  check runs, and every stream on a connection a NAT dropped silently hangs
  until its own deadline. `Client.Timeout` covers reading the whole body, so
  it ends a healthy stream too: streams get their own client without it, each
  call bounded by its context, while ordinary requests keep theirs:

  ```go
  t := http.DefaultTransport.(*http.Transport).Clone()
  t.MaxIdleConnsPerHost = 32
  t.HTTP2 = &http.HTTP2Config{SendPingTimeout: 30 * time.Second}
  client := &http.Client{Timeout: 10 * time.Second, Transport: t}
  streams := &http.Client{Transport: t} // no Timeout: a watch lives until its ctx ends
  ```
- `http.NewRequestWithContext(ctx, ...)` — the ctx-less form is unbounded;
  `noctx` in the lint gate flags it.
- The Transport reads the request body on its own goroutine, and that read
  can outlive `Do`: a 4xx/5xx answered from the headers, a timeout, or a
  cancel returns mid-upload, and on HTTP/2 the Transport's own `Close` of the
  body can overlap a `Read`. Each request, retry included, gets its own
  `bytes.NewReader` over bytes nobody writes again — never the previous
  attempt's reader rewound, never a shared or pooled buffer refilled; `-race`
  reports that write against the Transport's body writer.
- `defer resp.Body.Close()` right after the `err != nil` return, on every
  status (`bodyclose` flags a miss); on error `Do` returns no body to close.
  Bound untrusted bodies and close them on every path. `Close` drains an
  unread HTTP/1 body — up to 256 KiB and 50 ms — to keep the connection
  reusable, so closing is the whole obligation; a manual read to
  EOF only buys reuse for responses past those bounds.
- Check `resp.StatusCode` before decoding; a 5xx body is not your struct.
- For retry eligibility, `Retry-After`, replay safety, and coordinated budgets,
  use [go-resilience](../../go-resilience/SKILL.md). HTTP status alone does not
  establish whether repeating an operation is safe.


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
