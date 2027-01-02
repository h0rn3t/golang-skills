# Resource Bounds

> Sources: OWASP API Security Top 10 (2023) API4 (unrestricted resource consumption); CWE-400, CWE-405, CWE-407, CWE-409, CWE-770; `net/http`, `io`, `compress/gzip`, `encoding/xml`, `regexp`, `mime/multipart` package docs
> Authority: normative for the decoder bounds; advisory for the discovery method; the form of each other bound is owned by the linked skills
> Last verified: 2027-01-02

Identify what sets the size of each operation. Check client input,
accumulated data and event rates. Enforce a limit in code before
starting the work.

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
| `strconv.Atoi` into a size | Check the range before `make([]T, n)`. Before calculating `w*h*4`, check `0 < w <= maxW` and `0 < h <= limit/(4*w)`. A wrapped product can pass a later check. |
| Compressed input (`Content-Encoding: gzip`, a `.gz` upload) | `MaxBytesReader` limits only compressed bytes. Read the `gzip.Reader` through `io.LimitReader(zr, limit+1)`. Reject at `limit+1` bytes. |
| Outbound response | Use `io.LimitReader(resp.Body, limit+1)`. Reject at `limit+1` bytes as in go-http's Bounded Response Bodies. SSRF checks limit destinations only. |
| Multipart upload | Cap the body before `ParseMultipartForm`. For G120, [cite the cap when suppressing](../SKILL.md#a-taint-finding-on-a-defended-line). `maxMemory` only sets the memory/disk threshold. Check file count and sizes. For early rejection, use `MultipartReader` with per-part limits. |
| XLSX import | Cap the upload. Set `excelize.Options{UnzipSizeLimit: …}` for the ZIP of XML parts. The default is 16 GB. Use `Rows` and cap row indexes, including gaps. One cell in row 1,048,576 makes `GetRows` allocate a million rows. The iterator also crosses that gap. Limit cell count and cell length per row. |
| CSV import | Stream the capped input through `csv.Reader.Read`. Never use `ReadAll` on the upload or the CSV reader. Set `FieldsPerRecord` for the column count. Only the byte cap bounds a quoted multiline field. |
| Client collections | Check lengths and values during decoding, before loops or queries. Include ID lists, split cells, bulk items and maximum route steps. Count while splitting with `range strings.SplitSeq(cell, ",")`. Stop past the cap. Follow [go-database](../../go-database/SKILL.md#bounded-reads) for queries. |

For streaming multipart imports, limit each part before reading its contents.
Read at most one byte beyond the part limit to detect excess data.
Reject an oversized part immediately. After that, call neither `part.Close` nor
`NextPart`. Both read the rest of the current part. Never defer `part.Close`.
It releases nothing, so omit it on every path.
If the import must be atomic, validate the bounded input before any write.
Test the exact byte limit and one extra byte. Check that rejection leaves storage unchanged for atomic imports.

For CSV, count data rows separately from a required header. At the limit,
read once more. Accept `io.EOF`, return read errors and reject the first extra
record immediately. If rejection must leave storage unchanged, validate the
bounded batch before any write. Test the exact limit and one extra row.
Use a reader with a long tail and check that most of the tail stays unread.

`bash <installed-skill-dir>/scripts/check-bounds.sh` reports the rows a syntax
check can see. It detects compressed input read whole (`readall-decompressed`), an
outbound body read whole (`readall-response-body`), `csv-readall`, `xlsx-getrows`
and `xlsx-unzip-limit`. It also detects a size from `strconv.Atoi` with no range
check before `make` (`make-unchecked-size`) and `Close` on a multipart part
(`multipart-part-close`). The plugin's edit hook runs
it on every edited file.

---

## What grows

Use this checklist for the `RESOURCES` family of a deep audit
([AUDIT.md](AUDIT.md)) or to review a change's cost. Inventory each
source of growth. Trace every path to it. Check for missing limits such
as a missing query `LIMIT`. Searching for dangerous calls alone misses these cases.

| Source | Where it hides | The question |
|---|---|---|
| A collection that grows with use | A list or export query without a page; the children of one record (comments, history, versions, audit events, route steps) read whole; `rows.Next` appended into a slice that is returned whole | Who adds rows, and what stops one call from reading all of them? |
| Input-sized loops and allocations | An array in the body, a list split out of a cell, a number that sets a loop count, `make([]T, n)`, a nested loop over two lists the input sizes | What is the largest input the caller can send, and what runs per element and per pair? |
| A recursive walk or an expanded expression | A path with `..` or `*`, a schema with `$ref`, a filter tree: each step can multiply the nodes of the previous step | What is the node count for the longest expression on the deepest document, and which counter stops it? |
| Background work per request | A `go` statement in a handler or service, `context.WithoutCancel` work, a fan-out without `SetLimit` | How many run at once when requests arrive faster than they finish? |
| Messages the server sends | Email, a one-time code, an SMS or voice call, a push, an outbound webhook | How many can one caller trigger for one recipient per minute, and is the check atomic with the send? |
| Caches and per-key state | A map keyed by user, query, or URL; a limiter per key | What bounds the key space, and what evicts? |
| Body readers before the limit | Telemetry, request logging, or audit middleware registered before the body cap; a `Content-Type` exempted from it | Does anything read or copy the body before the cap applies? |
| Decoders and imports | Decompression, XLSX, CSV, multipart, JSON, XML | Each row of [Decoder bounds](#decoder-bounds) |
| Work without a deadline | An outbound call or query without a context deadline, a retry without a budget | What ends it when the caller is gone? |

For a recursive walk, count visited nodes in one counter for the whole request.
Return an error at the cap. A depth limit alone does not bound the work, because
each level can multiply it. A context deadline does not stop a CPU loop that
never checks `ctx.Err()`. Test a short expression that repeats the multiplying
step on a nested document. Require the cap error. A walk over data that only
the service writes needs no cap.

Check the UI list, export, admin route and background job separately
([REVIEW.md](REVIEW.md)). For one shared read, the weakest limit
determines the effective bound.

## The bound and its owner

Identify the missing limit. Use the owner's rules to implement it.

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

If a bound exists, close the ledger row without a candidate. Record its value in
code or cite the decision beside the query that identifies the contract clause
allowing a full read. Treat a limit as missing if it runs too late. Examples include a cap after slice
construction and limit middleware after telemetry copies the body.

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

If you can run local tests, send inputs at the bound and one unit above it.
Measure what grew. Examples include rows from a fake store,
`testing.AllocsPerRun`, `runtime.NumGoroutine`, or messages from a counting fake.
A status code alone is insufficient.

## What belongs to another family

- A bound that is a business rule — a paid quota — defeated by a sequence of
  requests is `LOGIC` ([BUSINESS-LOGIC.md](BUSINESS-LOGIC.md)).
- Throttling of login attempts and the hash semaphore are `AUTHN`
  ([SECRETS-AND-CRYPTO.md](SECRETS-AND-CRYPTO.md#passwords)); the messages a
  login or reset sends are this family's.
- A data race inside the bounded queue is `CONCURRENCY`.
