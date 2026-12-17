---
name: go-security
description: Use when writing or reviewing Go code that touches untrusted input, secrets, or credentials, or decides who may act on what — authentication, authorization, tenant isolation in handlers, exports, and background jobs, OAuth or gRPC identity — and for SQL, shell, or template injection, path traversal, SSRF, cookies and security headers, password hashing, TLS settings, token comparison, or what may appear in a log line. Also use when a handler accepts a file name, URL, or command argument from a client, or when asked to find "vulnerabilities", even if the user never says "security". Does not cover the os.Root and crypto/rand mechanics (see go-defensive) or the dependency CVE scan in the gate (see go-linting).
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Security

For new or changed trust boundaries, identify the input, the protected
operation and affected data before implementation or review.

## Resource Routing

- `references/CONTROLS.md` — Read for authorization, storage, credentials, sensitive output, resource-intensive processing, external destinations or audit review.
- `references/INJECTION.md` - Read when untrusted data reaches SQL, `os/exec`, a template or a template's source, a file path, an outbound URL, a redirect, or a decompressor, or is served back as a download.
- `references/RESOURCES.md` - Read when a request decodes a body, file, or archive, sends a list the server loops or queries over, reads or exports a collection that grows, imports a spreadsheet, starts background work, or sends a message; and when auditing the `RESOURCES` family.
- `references/SECRETS-AND-CRYPTO.md` - Read when handling passwords, a login or reset flow, tokens, API keys, TLS configuration, or choosing a hash or cipher.
- `references/SIGNATURES.md` - Read when verifying a signature someone else made: an inbound webhook, or a signed document, signature, or certificate a client submits.
- `references/ACCESS-CONTROL.md` - Read when code decides who may act: auth middleware and route registration, the tenant a query uses, batch, export, import, or background jobs, a cache, model tool calls, mTLS, gRPC, or queue identity, an OAuth login, or CORS with credentials.
- `references/REVIEW.md` - Read for the security check on a changed trust boundary in `go-code`, when asked to audit or find vulnerabilities, or when ranking a security finding in a review.
- `references/AUDIT.md` - Read when explicitly asked for a deep or full security audit of a repository, module, package, or diff: the phases, inventory, coverage ledger, families, dedup, and the verdict. It routes to the two files below.
- `references/VALIDATION.md` - Read with AUDIT.md before validating an audit candidate or deciding its status: the vote, its focus, the candidate statuses, the decision rule and conflict resolution, and the fingerprint vocabulary.
- `references/ORCHESTRATION.md` - Read with AUDIT.md when coordinating a deep audit or running one in a single context: the agents and their models, what each task gets and returns, the run store, the coverage review of the inventory, and resuming a run.
- `references/ATTACK-PATHS.md` - Read after dedup in a full or deep audit, or when asked how separate findings combine: chains of validated findings and hardening items that cross a boundary inside one service, between services, or through a service account.
- `references/BUSINESS-LOGIC.md` - Read when auditing the `LOGIC` family or hunting a business-logic flaw: deriving invariants and the sequences that break them — repeated delivery, retries, concurrent requests, check-then-act across transactions, Temporal activities, queue consumers.
- `references/SUPPLY-CHAIN.md` - Read when auditing the `SUPPLY` family or a project's build trust: reading a vulnerability scan, `replace` and `exclude`, switched-off module verification, `go:generate` and build scripts, cgo, CI configuration, container builds, provenance.
- `references/REMEDIATION.md` - Read when the user asks to fix findings of a deep audit, or to review an audit's quality: the separate permission, the test before and after in an isolated copy, the bounds of a fix, re-validation of the diff, the remediation report, and what a judge asks.
- `assets/audit-report.md` - The deep-audit report structure `references/AUDIT.md` fills in.
- `assets/audit-contracts.schema.json` - The record shapes a deep audit exchanges and stores (`$defs/candidate`, `$defs/vote`, …); read the definition of the record you are about to write, not the whole file.
- `scripts/audit-store.sh` - Run as `bash <installed-skill-dir>/scripts/audit-store.sh <init|add|status|fingerprint|diff|resume>` to keep a deep audit's records outside the audited tree, check each against the schema, and compute coverage and `completion`; `references/ORCHESTRATION.md` says when.
- `scripts/audit-store.go` - Implementation helper built and run by `audit-store.sh`; `scripts/audit-store_test.go` holds its unit tests. Neither is run or read directly.
- `scripts/security-map.sh` - Run from the audited module as `bash <installed-skill-dir>/scripts/security-map.sh [--json] [-tags a,b] [path]` at the start of a deep audit's Prepare phase: entry points, middleware, sinks, build constraints, and call edges, with the surfaces the graph does not cover listed under `unresolved` (exit 1 when there are any).
- `scripts/security-map.go` - Implementation helper built and run by `security-map.sh`; not run or read directly.
- `scripts/check-bounds.sh` - Run from the project as `bash <installed-skill-dir>/scripts/check-bounds.sh [--json] [path]` on code that reads a body, a decompressed stream, or an import file, or fans out per request or item: the bounds of [RESOURCES.md](references/RESOURCES.md#decoder-bounds) a syntax check can see. The plugin's edit hook runs it on each edited file.
- `scripts/check-bounds-ast.go` - Implementation helper built and run by `check-bounds.sh`; not run or read directly.

## Quick Reference

Apply controls at the changed boundary before editing and verify them
again on the resulting diff. Follow Resource Routing for [operation-specific checks](references/CONTROLS.md).

- Derive identity and tenant from verified credentials. Fail closed. Check
  ownership per item, including background work and cached data. Enforce
  state and membership at the write. Scope reads and writes to that tenant.
- Accept only writable fields, reject invalid input before effects, and
  return only authorized data. Bound bytes, decoded collections, durations,
  fan-out and repeated actions. Limit expanded data independently.
- Use parameterized queries and explicit identifier choices. Separate code
  from data for commands and templates. Confine paths, validate destinations
  and redirects, and apply appropriate download and header handling.
- Verify signatures before writes. Keep credentials out of output, errors
  and logs. Use secure randomness and appropriate password and token handling.
  Keep TLS verification and defaults. Check cookies and origins.
- Keep non-validation failures generic across all client-visible channels.
  Verify dependency checks with [go-linting](../go-linting/SKILL.md).

`gosec` is in the baseline `.golangci.yml`; a finding it raises is a gate
failure, not advice. See [go-linting](../go-linting/SKILL.md). A row marked
`review` has no tool, or a tool that sees one shape of it; a clean `gosec`
run clears no row, marked `review` or not.

### A taint finding on a defended line

`gosec`'s taint rules (G701–G710) follow a request value to a sink and cannot
see the check in between: G704 reports a client URL fetched after the
allowlist or through `publicClient`, G710 a redirect after `localRedirect`,
and G120 a `ParseMultipartForm` under `MaxBytesReader`. Once the defense is
in the code, suppress on the reported line with that defense as the reason —
a fragment of three handlers; never suppress first and defend later:

```go
req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil) //nolint:gosec // G704: client dials through a Control that rejects private ranges
resp, err := client.Do(req)                                              //nolint:gosec // G704: the same client
http.Redirect(w, r, next, http.StatusSeeOther)                           //nolint:gosec // G710: next passed localRedirect
err := r.ParseMultipartForm(1 << 20)                                     //nolint:gosec // G120: body capped by MaxBytesReader above
```

## Injection

The defense is always the same shape: hand data to an API that knows it is
data. String assembly is what turns data into code.

```go
// ✗ Bad — the shell re-parses ref; "main; rm -rf /" is one argument to sh
out, err := exec.Command("sh", "-c", "git log "+ref).Output()

// ✓ Good — argv, no shell; option parsing ends before ref, so "--output=x" stays a revision
out, err := exec.CommandContext(ctx, "git", "log", "--end-of-options", ref, "--").Output() //nolint:gosec // G204: fixed program, argv, options end before ref
```

`--end-of-options` is git's spelling, because `--` already separates
revisions from paths there. `--` ends option parsing only in programs that
parse it that way (getopt-style ones such as `gzip`); others treat it as an
operand or keep parsing past it. Check the program's own contract before
counting `--` as protection; without one, pass the value where it cannot read
as an option — `./` before a file name, or stdin.

## Secrets

- Read secrets from the environment or a mounted file at startup; never from
  a literal, a flag default, or a committed config. Fail fast when missing.
- Verify a signed token the client presents (JWT, a signed cookie) with a
  fixed algorithm allowlist and keys you already hold: `kid` only chooses
  among those keys, and `alg`, `jku`, or `x5u` inside the token never choose
  either. Reject a token without `exp`, check `exp` against the server clock,
  and check `iss` and `aud` against fixed values.
- Keep secrets out of errors: never `fmt.Errorf("auth %s: %w", token, err)`.

Key derivation, TLS defaults, and cookie flags in
[SECRETS-AND-CRYPTO.md](references/SECRETS-AND-CRYPTO.md).

## HTTP Surface

[go-http](../go-http/SKILL.md) owns the server construction; the security
items it carries are `ReadHeaderTimeout`, `MaxBytesReader` on every decoded
body, `MaxHeaderValueCount`, and `http.NewCrossOriginProtection`. Add here:

```go
http.SetCookie(w, &http.Cookie{
    Name: "__Host-session", Value: id, // the prefix: browsers enforce Secure, Path=/, no Domain
    HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
    Path: "/", MaxAge: 3600,
})
```

`gosec` G124 reports a cookie missing any of `Secure`, `HttpOnly`, or
`SameSite`.

CORS relaxes the same-origin policy, so the allowlist is the whole defense:
exact origins, never a reflected `Origin` or `"null"` beside
`Allow-Credentials`, and the same list trusted in `CrossOriginProtection`
([ACCESS-CONTROL.md](references/ACCESS-CONTROL.md#cors-with-credentials) has
the middleware).

- `net/http/pprof` and `expvar` register on `http.DefaultServeMux` in `init`,
  so one blank import anywhere in the binary publishes them on every server
  whose `Handler` is nil. Serve the public listener from your own mux and
  mount the debug handlers on a separate internal listener — they leak heap
  contents and goroutine stacks. `gosec` G108 reports the `pprof` blank
  import wherever it is, the internal listener included: suppress it there
  with the listener as the reason.
- The client address starts at `r.RemoteAddr`. `X-Forwarded-For` counts
  only when that address is one of your own proxies; otherwise the client
  wrote it, directly or past a proxy that does not strip it. Then join every
  `r.Header.Values("X-Forwarded-For")` line, walk right to left past your
  proxies, and take the first other entry; `r.Header.Get` returns only the
  first line, which the client wrote. Which proxies append and which
  overwrite is ingress configuration: confirm it, never assume it
  ([REVIEW.md](references/REVIEW.md)).

## Review Mode

An audit traces data flow from every input to its first sink, checks every
[control](references/CONTROLS.md) that flow reaches, with `gosec` output as evidence beside
the reading, and ranks each finding critical to low by
what the evidence shows: [REVIEW.md](references/REVIEW.md).

An explicit request for a deep audit — every entry point inventoried,
coverage reported, candidates validated apart from discovery — follows
[AUDIT.md](references/AUDIT.md), which keeps REVIEW.md's evidence markers
and ranks.

## Related Skills

- [go-database](../go-database/SKILL.md): placeholder queries, identifier allowlists.
- [go-logging](../go-logging/SKILL.md): `LogValuer` and what never reaches a log line.
- [go-resilience](../go-resilience/SKILL.md): rate limits, duplicate delivery, and idempotency keys.
- [go-troubleshooting](../go-troubleshooting/SKILL.md): a crash or hang rather than a known vulnerability.
