# Injection and Untrusted Input

> Sources: `os/exec`, `html/template`, `net/netip`, `net/url` package docs; OWASP Go-SCP
> Authority: normative for the stdlib defenses; advisory for the allowlist shapes
> Last verified: 2026-10-26

## Contents

- [SQL](#sql)
- [Command execution](#command-execution)
- [HTML and templates](#html-and-templates)
- [File paths](#file-paths)
- [Outbound URLs (SSRF)](#outbound-urls-ssrf)
- [Redirects and headers](#redirects-and-headers)
- [Decoding untrusted structures](#decoding-untrusted-structures)

---

## SQL

Follow [go-database](../../go-database/SKILL.md) for query syntax.
Use placeholders only for **values**. Select every part of the SQL grammar
from a closed set: table names, column names, sort directions, operators
and keywords. Check the range of a numeric
`LIMIT` before the query. Pass it as a parameter (`LIMIT $2` in PostgreSQL).

```go
var sortCols = map[string]string{"created": "created_at", "name": "name"}

col, ok := sortCols[r.URL.Query().Get("sort")]
if !ok {
    col = "created_at"
}
limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
if err != nil || limit < 1 || limit > 100 {
    limit = 50 // range-checked before it reaches the query
}
q := "SELECT id, name FROM users WHERE org_id = $1 ORDER BY " + col + " LIMIT $2"
rows, err := db.QueryContext(ctx, q, orgID, limit) // col is ours; orgID and limit are placeholders
```

`gosec` G201/G202 flag `fmt.Sprintf` and `+` feeding a query function. A
`//nolint:gosec` there needs the allowlist visible in the same function.

Authorization sits on the same boundary. When you select a row by ID, include the
caller's tenant in the `WHERE` clause. A foreign ID then returns `sql.ErrNoRows`.
This avoids relying on a later `if`.

```go
// ✗ Bad — the row is loaded first; the ownership check lives in each handler, until one skips it
row := db.QueryRowContext(ctx, "SELECT org_id, body FROM notes WHERE id = $1", id)

// ✓ Good — ownership is part of the query; a foreign id is sql.ErrNoRows, mapped to 404
row := db.QueryRowContext(ctx, "SELECT body FROM notes WHERE id = $1 AND org_id = $2", id, caller.OrgID)
```

---

## Command execution

`exec.Command` passes each argument as one `argv` element; no shell is
involved, so metacharacters are inert. Injection only appears when a shell is
reintroduced (`sh -c`, `bash -c`, `cmd /C`) or when the **program name** comes
from input.

```go
// ✗ Bad — shell parses the string; input can add commands
exec.Command("sh", "-c", "convert "+name+" out.png")

// ✗ Bad — input chooses the binary
exec.Command(r.FormValue("tool"), "--version")

// ✓ Good — fixed program, input is data, "--" stops option parsing
cmd := exec.CommandContext(ctx, "gzip", "--keep", "--", name) //nolint:gosec // G204: fixed program, argv, "--" before input
cmd.Env = []string{"PATH=/usr/bin"} // do not inherit secrets from os.Environ()
```

`--` ends option parsing only where the program's documentation says so
(getopt-style tools like `gzip`); otherwise use `./`+name or stdin. A program
with its own file-name grammar (ImageMagick `msl:`, `ffmpeg` protocols) stays
injectable: normalize to `./`+`filepath.Base(name)`, allow-list the extension. Also:

- Set `cmd.Dir` explicitly; inherit nothing from the request.
- Passing a path to a subprocess bypasses `os.Root`. The child resolves the name
  itself. In a writable directory, an attacker can substitute a symlink between
  your check and the child's open.
  [go-defensive](../../go-defensive/SKILL.md#confine-filesystem-access) has
  the form that hands the child the open file instead.

---

## HTML and templates

The template *source* is code. `template.New("").Parse(text)` on text a client wrote
lets it call every exported method reachable from the data (`{{.Store.DeleteAll}}`)
and loop without bound. `html/template` escapes the output, not the template.
A user-editable message keeps the template fixed and takes named placeholders:

```go
// ✗ Bad — template.Must(template.New("msg").Parse(user.Template)).Execute(w, page)
msg := strings.NewReplacer("{name}", customer.Name, "{order}", orderID).Replace(user.Template)
var buf bytes.Buffer
if err := page.Execute(&buf, map[string]string{"Message": msg}); err != nil { // a fixed html/template escapes {{.Message}}
    return err // nothing sent yet: Execute straight into w leaves a truncated 200
}
_, err := buf.WriteTo(w)
```

The `html/template` escape hatches — `template.HTML`, `template.JS`, `template.URL`,
`template.HTMLAttr` — tell the engine "trust this". Wrapping input in one is
the vulnerability; they exist for content **you** produced (a sanitizer's
output, a constant snippet).

Set `Content-Type` yourself: without one, `net/http` sniffs the first 512
bytes, and client text that starts with markup is served as `text/html`. Add
`X-Content-Type-Options: nosniff` in middleware.

Determine the file type from its bytes (`http.DetectContentType` or the format's
signature) and an extension allowlist. Ignore the client's `Content-Type`. Treat
uploaded files as untrusted even on download. The stored `Content-Type` can
come from the uploader. If you serve uploaded `text/html` inline from your origin,
it runs with your cookies. Serve it as an attachment with a type you derived,
or from a separate origin that holds no session:

```go
w.Header().Set("X-Content-Type-Options", "nosniff")
w.Header().Set("Content-Type", "application/octet-stream") // or http.DetectContentType(head); never the stored one
w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
```

---

## File paths

[go-defensive](../../go-defensive/SKILL.md#confine-filesystem-access) owns
the `os.Root` form, the archive loop, and `filepath.IsLocal`. The threat-model
half: a lexical check does not confine a path. No lexical check
(`filepath.Clean`, `strings.Contains(p, "..")`, `filepath.IsLocal`) sees a
symlink inside the directory that points outside it. `os.OpenRoot` resolves
every component inside the directory, so a `..` escape and an escaping
symlink return an error instead of a file. Two more sinks:

- **Archive extraction** (`archive/zip`, `archive/tar`). Attackers control entry
  names, types, and sizes. Check for `../`, absolute names, and symlinks that
  later entries write through. A 1 MB zip can expand to a gigabyte. go-defensive's
  archive loop checks all three.
- **Deletes**. If `{id}` resolves to the directory or its parent,
  `os.RemoveAll(filepath.Join(dir, id))` can delete either. Check `ws/..` from
  `ws%2F..`, `.` from `%2E`, and `..` from `%2E%2E`. Although `os.Root` rejects
  `.` and `..`, `root.RemoveAll("ws/..")` still empties the root if `ws` exists
  ([go-defensive](../../go-defensive/SKILL.md#deletes-name-what-they-remove)).

---

## Outbound URLs (SSRF)

Fetching a client URL lets an attacker send requests from **inside** your network.
Targets include cloud metadata (`169.254.169.254`), `localhost` admin ports, and
internal services without authentication. `url.Parse` validates
syntax, not intent.

If you know the legitimate hosts, **allowlist** the scheme, host by whole label,
and port. For a proxy, also require an exact path from a fixed set. Check the first
request, every redirect, and any second URL from the same record.
Put the check in the client's transport to cover all three.

```go
func allowedHost(host, domain string) bool {
    return host == domain || strings.HasSuffix(host, "."+domain)
}

type partnerTransport struct {
    domain string
    next   http.RoundTripper
}

func (t partnerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
    u := req.URL
    if u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") || !allowedHost(u.Hostname(), t.domain) {
        if req.Body != nil {
            _ = req.Body.Close() // RoundTrip owns the body even when it refuses the request
        }
        return nil, fmt.Errorf("fetch %s: destination not allowlisted", u.Redacted())
    }
    return t.next.RoundTrip(req)
}

func partnerClient(domain string) *http.Client {
    return &http.Client{Timeout: 10 * time.Second, Transport: partnerTransport{domain, http.DefaultTransport}}
}
```

`strings.HasSuffix(host, domain)` without the dot accepts `evilpartner.example`
for `partner.example`; `strings.Contains` accepts it anywhere in the name.
The suffix trusts every subdomain, even one a partner gives its customers:
use `host == domain` when one host is legitimate. A hostname does not guarantee a
safe address. If you do not control DNS, use the
`publicClient` transport below as `next`. It also checks the address at connect
time.

### Arbitrary public destinations

When any public host is legitimate — webhooks, link previews — check the
address the client dials. `net.Dialer.Control` runs after DNS resolution and before the connect on every
connection. A rebinding answer and a redirect to `127.0.0.1` fail the same check:

```go
// blockedPrefixes are the special-purpose ranges the netip.Addr methods below
// miss. The IPv6 transition prefixes embed an IPv4 address, metadata included.
var blockedPrefixes = []netip.Prefix{
    netip.MustParsePrefix("0.0.0.0/8"),
    netip.MustParsePrefix("100.64.0.0/10"), // CGNAT; 100.100.100.200 is Alibaba Cloud metadata
    netip.MustParsePrefix("192.0.0.0/24"),
    netip.MustParsePrefix("198.18.0.0/15"),
    netip.MustParsePrefix("240.0.0.0/4"),     // reserved, but some private networks route it
    netip.MustParsePrefix("::/96"),           // IPv4-compatible
    netip.MustParsePrefix("::ffff:0:0:0/96"), // IPv4-translated
    netip.MustParsePrefix("64:ff9b::/96"),    // NAT64
    netip.MustParsePrefix("64:ff9b:1::/48"),  // local NAT64
    netip.MustParsePrefix("2001::/32"),       // Teredo
    netip.MustParsePrefix("2002::/16"),       // 6to4
    netip.MustParsePrefix("fec0::/10"),       // former site-local
}

func publicClient() *http.Client {
    dialer := &net.Dialer{
        Timeout: 5 * time.Second,
        Control: func(_, address string, _ syscall.RawConn) error {
            ap, err := netip.ParseAddrPort(address)
            if err != nil {
                return err
            }
            a := ap.Addr().Unmap().WithZone("") // Prefix.Contains never matches a zoned address
            if a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsUnspecified() || a.IsMulticast() ||
                slices.ContainsFunc(blockedPrefixes, func(p netip.Prefix) bool { return p.Contains(a) }) {
                return fmt.Errorf("dial %s: blocked address range", address)
            }
            return nil
        },
    }
    t := http.DefaultTransport.(*http.Transport).Clone() // keeps MaxIdleConns and IdleConnTimeout: a literal leaves both unlimited, and the caller picks the hosts
    t.Proxy = nil                                        // through a proxy Control would see the proxy's address, not the target's
    t.DialContext = dialer.DialContext
    return &http.Client{Transport: t, Timeout: 10 * time.Second}
}
```

Resolving and checking the hostname before the request instead leaves a gap:
the dial resolves again, and the attacker's DNS can answer differently then.
`gosec` G704 reports the fetch through either client; with the defense in place, [suppress it on that line](../SKILL.md#a-taint-finding-on-a-defended-line).

---

## Redirects and headers

`net/http` rejects CR and LF in header values, so classic header injection is
closed; mail headers are not ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#keeping-secrets-out-of-output)). What remains:

- **Host header**: absolute URLs built from `r.Host` (password-reset links)
  follow whatever the client sent. Use a configured canonical host.

### Local redirects

Require a single leading slash and reject backslashes, spaces, and ASCII
control characters. Browsers interpret `/\host` and `/` + TAB + `/host` as
external destinations; checking only for a `//` prefix misses both.

```go
func localRedirect(next string) bool {
    return strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") &&
        !strings.ContainsFunc(next, func(r rune) bool {
            return r == '\\' || r <= ' ' || r == '\x7f'
        })
}
```

Check the exact value passed to `http.Redirect`; do not decode or rebuild it
after validation. Percent-encoded spaces may remain encoded. Test rejected
browser-normalized destinations alongside valid local paths, queries, and
fragments. See the [WHATWG URL parser](https://url.spec.whatwg.org/#relative-slash-state). `gosec` G710 reports the redirect even so: [suppress it on that line](../SKILL.md#a-taint-finding-on-a-defended-line).

---

## Decoding untrusted structures

Decoder size bounds are in [RESOURCES.md](RESOURCES.md#decoder-bounds). Decode into
a request type with only client-writable fields. Never decode into the
storage model. Otherwise a client could set `Role`, `OrgID`, or `IsAdmin`. Writable
fields depend on the action and record state. A shared upsert type can
expose fields that only one action allows. Use a separate request type per action
or check a per-state field allowlist before each write.

If you encode a storage record, `json.Marshal` can expose exported fields added
later. Examples include `PasswordHash`, `ResetToken`, and `OrgID`. Encode a response type that names
the public fields, as the [go-http handler](../../go-http/SKILL.md#handler-shape)
does, never the storage model.

Never pass untrusted bytes to `encoding/gob` or any format that instantiates types
from the wire. This risks denial of service in Go and deserialization RCE in other
languages.
