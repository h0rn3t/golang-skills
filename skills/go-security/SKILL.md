---
name: go-security
description: Use when handling Go trust boundaries and vulnerabilities, including untrusted input, secrets, credentials, authentication, authorization, tenant isolation, exports, jobs, OAuth, gRPC identity, SQL/shell/template injection, file paths, SSRF, client URLs or commands, cookies, headers, password hashing, TLS, token comparison and safe logging. See go-defensive for os.Root and crypto/rand, go-linting for dependency CVEs.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Security

Before implementing or reviewing a changed or new trust boundary,
identify the input, protected operation and affected data.

## Resource Routing

- `references/CONTROLS.md` - Read for authorization, storage, credentials, sensitive output, resource-intensive processing, external destinations or audit review.
- `references/INJECTION.md` - Read for untrusted input to SQL, `os/exec`, templates, template sources, paths, outbound URLs, redirects, decompressors or downloads.
- `references/RESOURCES.md` - Read for body, file, archive, CSV or spreadsheet input. Include multipart uploads. Also read for client lists in loops or queries, growing collections, exports, background work and outbound messages. Use for the `RESOURCES` audit family.
- `references/SECRETS-AND-CRYPTO.md` - Read for mail recipients and headers, passwords, login, reset, tokens, API keys, TLS, hashes or ciphers.
- `references/SIGNATURES.md` - Read to verify inbound webhooks or client-submitted signed documents, signatures and certificates.
- `references/ACCESS-CONTROL.md` - Read for auth middleware, route registration, tenant queries, batches, exports, imports, jobs or caches. Include model tool calls, mTLS, gRPC, queue identity, OAuth login and credentialed CORS.
- `references/REVIEW.md` - Read for changed trust boundaries in `go-code`, audits, vulnerability searches or finding severity.
- `references/AUDIT.md` - Read for explicit deep or full audits of a repository, module, package or diff.
- `references/VALIDATION.md` - Read with AUDIT.md before validating or assigning status to a candidate. Use its vote, focus, decision, conflict and fingerprint rules.
- `references/ORCHESTRATION.md` - Read with AUDIT.md to coordinate a deep audit or run one in a single context. Follow its rules for agents, models, task records, run storage, inventory coverage and resumption.
- `references/ATTACK-PATHS.md` - Read after deduplication in a full or deep audit or when asked how findings combine. Check chains of validated findings and hardening items within one service, across services or via a service account.
- `references/BUSINESS-LOGIC.md` - Read for the `LOGIC` family or business-logic flaws. Check invariants under repeated delivery, retries, concurrent requests, checks across transactions, Temporal activities and queue consumption.
- `references/SUPPLY-CHAIN.md` - Read for the `SUPPLY` family or build trust. Check vulnerability scans, `replace`, `exclude`, disabled module verification, `go:generate`, build scripts, cgo, CI, container builds and provenance.
- `references/REMEDIATION.md` - Read to fix deep audit findings or review audit quality. Check separate authorization, tests before and after in isolation, fix scope, diff validation, reporting and judgment criteria.
- `assets/audit-report.md` - Use this structure for the deep audit report in `references/AUDIT.md`.
- `assets/audit-contracts.schema.json` - Read only the definition of the record you will write, such as `$defs/candidate` or `$defs/vote`.
- `scripts/audit-store.sh` - Follow `references/ORCHESTRATION.md`. Run `bash <installed-skill-dir>/scripts/audit-store.sh <init|add|status|fingerprint|diff|resume>` to store records outside the audited tree, validate the schema and compute coverage and `completion`.
- `scripts/audit-store.go` - `audit-store.sh` builds and runs this helper. `scripts/audit-store_test.go` contains its unit tests. Do not read or run either directly.
- `scripts/security-map.sh` - At the start of Prepare, run `bash <installed-skill-dir>/scripts/security-map.sh [--json] [-tags a,b] [path]` from the audited module. Inspect entry points, middleware, sinks, build constraints and call edges. Check `unresolved` for gaps in the graph. Any gap causes exit 1.
- `scripts/security-map.go` - `security-map.sh` builds and runs this helper. Do not read or run it directly.
- `scripts/check-bounds.sh` - From the project, run `bash <installed-skill-dir>/scripts/check-bounds.sh [--json] [path]` for body, decompressed stream and import readers or per-request or per-item fan-out. It checks the syntactically visible [bounds](references/RESOURCES.md#decoder-bounds). The plugin hook runs it on each edited file.
- `scripts/check-bounds-ast.go` - `check-bounds.sh` builds and runs this helper. Do not read or run it directly.

## Quick Reference

Select [operation-specific checks](references/CONTROLS.md) before editing.
Verify them on the final diff once, in the [Reader Pass](../go-code/SKILL.md#workflow).

- Derive identity and tenant from verified credentials. Fail closed.
  Check ownership per item, including background work and cached data.
  Scope reads and writes to that tenant. Enforce state and membership
  at the write.
- Accept only writable fields. For patch maps, distinguish a missing key from a key with a nil value.
  Validate all supplied keys and values before changing the destination.
  Reject invalid input before any effect.
  Return only authorized data.
- Limit bytes, decoded collections, durations, fan-out and repetitions.
  Set separate limits for expanded data.
  For [CSV imports](references/RESOURCES.md#decoder-bounds), stream rows with
  `csv.Reader.Read` and stop at the first excess row. Never call `io.ReadAll` on
  the upload first: the byte cap would then hide the promised row limit error.
  Cap the upload bytes too. A row limit does not bound one quoted field.
- Check [recipient visibility](references/SECRETS-AND-CRYPTO.md#keeping-secrets-out-of-output)
  whenever a change combines messages or changes the address list.
- Parameterize queries. Select identifiers from known values. Separate
  code from data in commands and templates. Confine paths. Validate
  destinations and redirects. Check download handling and headers.
- Verify signatures before writes. Keep credentials out of output, errors
  and logs. Use secure randomness. Check password and token handling.
  Preserve TLS verification and defaults. Check cookies and origins.
- Keep non-validation errors generic on every client-visible channel.
  Verify dependency checks with [go-linting](../go-linting/SKILL.md).

The baseline `.golangci.yml` includes `gosec`. Treat each finding as
a gate failure ([go-linting](../go-linting/SKILL.md)).
A `review` row has limited or no tool coverage. A clean `gosec` run
clears no row, including those without a `review` label.

### A taint finding on a defended line

`gosec` taint rules (G701–G710) can follow request data to a sink
without recognizing a check along the path. Verify the defense first.

- G704 can report a client URL after an allowlist check or with `publicClient`.
- G710 can report a redirect after `localRedirect`.
- G120 can report `ParseMultipartForm` under `MaxBytesReader`.

Only after the defense is in place, suppress the finding on the reported
line. Cite the defense there. These fragments come from three handlers.

```go
req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil) //nolint:gosec // G704: client dials through a Control that rejects private ranges
resp, err := client.Do(req)                                              //nolint:gosec // G704: the same client
http.Redirect(w, r, next, http.StatusSeeOther)                           //nolint:gosec // G710: next passed localRedirect
err := r.ParseMultipartForm(1 << 20)                                     //nolint:gosec // G120: body capped by MaxBytesReader above
```

## Injection

Pass data to an API that handles it as data. String concatenation can
turn data into executable code.

```go
// ✗ Bad — the shell re-parses ref; "main; rm -rf /" is one argument to sh
out, err := exec.Command("sh", "-c", "git log "+ref).Output()

// ✓ Good — argv, no shell; option parsing ends before ref, so "--output=x" stays a revision
out, err := exec.CommandContext(ctx, "git", "log", "--end-of-options", ref, "--").Output() //nolint:gosec // G204: fixed program, argv, options end before ref
```

Check how the program ends option parsing. Git uses `--end-of-options`
because `--` separates revisions from paths. Getopt-style programs such
as `gzip` use `--`. Others treat it as an operand or continue parsing.
Without a reliable delimiter, prevent option parsing. Prefix relative file names with `./` or use stdin.

## Secrets

- Load secrets from the environment or a mounted file at startup.
  Fail fast if missing. Never use literals, flag defaults or committed config.
- If a secret reached a commit or a CI log, tell the user to revoke it.
  Removing the line leaves the secret in the Git history. Check earlier
  commits of the branch too. Report the file and commit, never the value.
- For a private module in an image build, use `RUN --mount=type=secret`
  ([container builds](references/SUPPLY-CHAIN.md#container-builds)).
- For signed tokens such as JWTs or signed cookies, use a fixed algorithm
  allowlist and keys you already hold. Allow `kid` to select only from
  those keys. Never let `alg`, `jku` or `x5u` select algorithms or keys.
- Require `exp`. Check it against the server clock. Check `iss` and `aud`
  against fixed values.
- Keep secrets out of errors. Never use `fmt.Errorf("auth %s: %w", token, err)`.

See [SECRETS-AND-CRYPTO.md](references/SECRETS-AND-CRYPTO.md)
for key derivation, TLS defaults and cookie flags.

## HTTP Surface

Follow [go-http](../go-http/SKILL.md) for server construction.
Check `ReadHeaderTimeout`, `MaxBytesReader` on every decoded body,
`MaxHeaderValueCount` and `http.NewCrossOriginProtection`.

If you read an upload part by part with `NextPart`, never call or defer `Close`
on a part. It reads the rest of the part past your limit and releases nothing.
For part limits, see [decoder bounds](references/RESOURCES.md#decoder-bounds).

Set session cookies with the following protections.

```go
http.SetCookie(w, &http.Cookie{
    Name: "__Host-session", Value: id, // the prefix: browsers enforce Secure, Path=/, no Domain
    HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
    Path: "/", MaxAge: 3600,
})
```

`gosec` G124 reports a cookie missing any of `Secure`, `HttpOnly`, or
`SameSite`.

CORS relaxes the same-origin policy. Allow only exact origins.
With `Allow-Credentials`, never reflect `Origin` or allow `"null"`.
Use the same list in `CrossOriginProtection`. See the middleware in
[ACCESS-CONTROL.md](references/ACCESS-CONTROL.md#cors-with-credentials).

Serve the public listener from a dedicated mux. Mount debug handlers
on a separate internal listener. They can expose heap contents and
goroutine stacks. A blank import of `net/http/pprof` or `expvar` anywhere
registers handlers on `http.DefaultServeMux` in `init`. Every server
with a nil `Handler` exposes them. Suppress `gosec` G108 on the internal
`pprof` import only with the internal listener as the reason.

To determine the client address, follow these steps.

1. Start with `r.RemoteAddr`. Ignore `X-Forwarded-For` unless a trusted
   proxy sent the request. Clients can supply the header themselves.
2. Confirm which ingress proxies append and which overwrite
   ([REVIEW.md](references/REVIEW.md)).
3. Join all `r.Header.Values("X-Forwarded-For")` lines. `r.Header.Get`
   returns only the first line, which the client can control.
4. Read right to left. Skip trusted proxies. Use the first other entry.

## Review Mode

Trace every input to its first sensitive sink. Check each applicable
[control](references/CONTROLS.md). Include `gosec` results as supporting
evidence. Rank each finding from critical to low using
[REVIEW.md](references/REVIEW.md).

For an explicit deep audit, follow [AUDIT.md](references/AUDIT.md).
Inventory all entry points. Validate candidates separately from discovery.
Report coverage. Keep REVIEW.md's evidence markers and ranks.

## Related Skills

- [go-database](../go-database/SKILL.md): placeholder queries, identifier allowlists.
- [go-logging](../go-logging/SKILL.md): `LogValuer` and what never reaches a log line.
- [go-resilience](../go-resilience/SKILL.md): rate limits, duplicate delivery, and idempotency keys.
- [go-troubleshooting](../go-troubleshooting/SKILL.md): a crash or hang rather than a known vulnerability.
