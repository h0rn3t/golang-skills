# Resource Bounds

> Sources: OWASP API Security Top 10 (2023) API4 (unrestricted resource consumption); CWE-400, CWE-405, CWE-407, CWE-409, CWE-770; `net/http`, `io`, `compress/gzip`, `encoding/xml`, `regexp`, `mime/multipart` package docs
> Authority: normative for the decoder bounds; advisory for the discovery method; the form of each other bound is owned by the linked skills
> Last verified: 2026-12-11

Every unit of work a request can cause has a size somebody chooses: the
client, the data that piles up over time, or the rate of events. A bound is
that size written down in code, checked before the work starts.

## Contents

- [Decoder bounds](#decoder-bounds)
- [What grows](#what-grows)
- [The bound and its owner](#the-bound-and-its-owner)
- [The candidate](#the-candidate)
- [What belongs to another family](#what-belongs-to-another-family)

---

## Decoder bounds

Decoders are parsers running on attacker bytes; bound them.

| Input | Bound |
|---|---|
| JSON | Require one complete bounded document; use the [HTTP decoding rules](../../go-http/SKILL.md#handler-shape) or [JSON v2 example](../../go-http/references/JSON-V2.md#one-bounded-request-document) |
| XML | a size cap before `xml.Unmarshal`; `encoding/xml` expands no entity a DTD declares (`&b;` is a syntax error), so billion-laughs does not apply |
| Regex on input | RE2 is linear — Go's `regexp` is safe; a third-party PCRE engine is not |
| `strconv.Atoi` into a size | range-check before `make([]T, n)`; a size multiplied from client values (`w*h*4`) is bounded factor by factor before the multiply (`0 < w <= maxW`, `0 < h <= limit/(4*w)`): a check on the wrapped product passes |
| Compressed input (`Content-Encoding: gzip`, a `.gz` upload) | `MaxBytesReader` caps the compressed bytes only; read the `gzip.Reader` through `io.LimitReader(zr, limit+1)` and reject at `limit+1` bytes |
| Body of an outbound fetch | `io.LimitReader(resp.Body, limit+1)` and reject at `limit+1` bytes, as go-http's Bounded Response Bodies does: the SSRF check bounds where the client connects, not how much it reads |
| Multipart upload | Cap the body before `ParseMultipartForm` (`gosec` G120 reports the call even so: [suppress it with the cap as the reason](../SKILL.md#a-taint-finding-on-a-defended-line)); `maxMemory` only sets the memory/disk threshold. Check file sizes and count; use `MultipartReader` with per-part limits when early rejection matters |
| XLSX import | A ZIP of XML parts: cap the upload, then open it with `excelize.Options{UnzipSizeLimit: …}`, whose default is 16 GB. Read with the `Rows` iterator and stop at the row cap: `GetRows` returns every row up to the last filled one, so one cell in row 1,048,576 yields a million-row slice, and the iterator walks that gap too, so the cap counts row indexes, not filled rows. Cap the cells of a row and the length of a cell as each row is read |
| CSV import | `csv.Reader.Read` in a loop that stops at the row cap, never `ReadAll`; `FieldsPerRecord` fixes the column count. The body cap is the only bound on one quoted field, which may span lines |
| A collection the client sends | An array of IDs, the list split out of one cell, the items of a bulk action, the highest step number of a route: a maximum length or value checked as the request or row is decoded, before any loop or query uses it. Count while splitting (`range strings.SplitSeq(cell, ",")` and stop past the cap), not after. The query side of the same list is [go-database](../../go-database/SKILL.md#bounded-reads)'s |

`bash <installed-skill-dir>/scripts/check-bounds.sh` reports the rows a
syntax check can see: compressed input read whole (`readall-decompressed`),
an outbound body read whole (`readall-response-body`), `csv-readall`,
`xlsx-getrows` and `xlsx-unzip-limit`, and a size from `strconv.Atoi` with no
range check before `make` (`make-unchecked-size`). The plugin's edit hook runs
it on every edited file.

---

## What grows

The rest of this file is the discovery method for the `RESOURCES` family of a
deep audit ([AUDIT.md](AUDIT.md)), and the checklist for a review that asks
what a change can cost. There is no dangerous call to search for: an
unbounded read looks like a bounded one without its `LIMIT`. Inventory each
source of growth, then walk every path that reaches it.

| Source | Where it hides | The question |
|---|---|---|
| A collection that grows with use | A list or export query without a page; the children of one record (comments, history, versions, audit events, route steps) read whole; `rows.Next` appended into a slice that is returned whole | Who adds rows, and what stops one call from reading all of them? |
| Input-sized loops and allocations | An array in the body, a list split out of a cell, a number that sets a loop count, `make([]T, n)`, a nested loop over two lists the input sizes | What is the largest input the caller can send, and what runs per element and per pair? |
| Background work per request | A `go` statement in a handler or service, `context.WithoutCancel` work, a fan-out without `SetLimit` | How many run at once when requests arrive faster than they finish? |
| Messages the server sends | Email, a one-time code, an SMS or voice call, a push, an outbound webhook | How many can one caller trigger for one recipient per minute, and is the check atomic with the send? |
| Caches and per-key state | A map keyed by user, query, or URL; a limiter per key | What bounds the key space, and what evicts? |
| Body readers before the limit | Telemetry, request logging, or audit middleware registered before the body cap; a `Content-Type` exempted from it | Does anything read or copy the body before the cap applies? |
| Decoders and imports | Decompression, XLSX, CSV, multipart, JSON, XML | Each row of [Decoder bounds](#decoder-bounds) |
| Work without a deadline | An outbound call or query without a context deadline, a retry without a budget | What ends it when the caller is gone? |

Every door counts, as in [REVIEW.md](REVIEW.md): the same read reached
through the UI list, the export, the admin route, and the background job is
one source with four doors, and the weakest bound is the bound.

## The bound and its owner

Name the bound the path lacks; its form belongs to its owner:

| The path needs | Owner |
|---|---|
| A page and a cursor, a streamed export under a cap, a length on the list a query takes | [go-database](../../go-database/SKILL.md#bounded-reads) |
| A maximum length at decode; a decoder cap | [Decoder bounds](#decoder-bounds) |
| A bounded queue instead of a goroutine per request or event | [go-concurrency](../../go-concurrency/SKILL.md#core-rules); its overflow policy and the outbox for events that must not be lost are [go-resilience](../../go-resilience/SKILL.md#overload-and-recovery)'s |
| A per-recipient cooldown checked and reserved in one step | [SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#messages-a-request-sends); the atomic write is [go-database](../../go-database/SKILL.md#transactions)'s |
| The body cap before every body reader | [go-http](../../go-http/SKILL.md#middleware); request bodies in traces, [go-logging](../../go-logging/references/OBSERVABILITY.md) |
| An index instead of a nested loop over input-sized lists | [go-performance](../../go-performance/SKILL.md#fix-order) |
| A bounded cache | [go-performance](../../go-performance/SKILL.md#caching) |
| A deadline on the call or query | [go-context](../../go-context/SKILL.md), [go-http](../../go-http/SKILL.md#clients) |

A bound that is present closes the ledger row without a candidate: its value
in code, or a decision beside the query that names the contract clause
allowing the full read. A bound set where the size cannot reach it — a cap
after the slice is built, a limit middleware after the telemetry that copied
the body — is missing.

## The candidate

A `RESOURCES` candidate has the shape every candidate has, and names its
growth source:

- **who sets the size** — the caller's input, data that accumulates, or the
  rate of events — and where it enters, with an anchor;
- **what scales with it** — rows read, bytes held, goroutines, messages sent,
  comparisons — with the anchor of the operation;
- **the missing bound**, by the owner's name for it.

"This could exhaust memory" without the growth source is not a candidate, and
the ledger row stays `partial`. Rank it by [REVIEW.md](REVIEW.md): what a
caller with the rights the path requires can make the service spend, and
whose service it degrades.

The local test, where running code is permitted, sends the size at the bound
and one past it and reads what scaled — rows the fake store returned,
`testing.AllocsPerRun`, `runtime.NumGoroutine`, messages a counting fake
sent — not only the status code.

## What belongs to another family

- A bound that is a business rule — a paid quota — defeated by a sequence of
  requests is `LOGIC` ([BUSINESS-LOGIC.md](BUSINESS-LOGIC.md)).
- Throttling of login attempts and the hash semaphore are `AUTHN`
  ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#passwords)); the messages a
  login or reset sends are this family's.
- A data race inside the bounded queue is `CONCURRENCY`.
