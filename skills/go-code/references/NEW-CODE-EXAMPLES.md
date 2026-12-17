# New Code Examples

> Sources: project policy ([go-code](../SKILL.md#writing-new-code)); `go doc encoding/json/v2`
> Authority: advisory
> Last verified: 2026-12-02 against go1.27.4

Use these examples alongside the [parent skill](../SKILL.md).

## Contents

- [A Contract Table](#a-contract-table)
- [A Plain Code Body](#a-plain-code-body)
- [A Name Used Once](#a-name-used-once)
- [A Helper That Earns Its Line](#a-helper-that-earns-its-line)
- [A Business Rule Chain](#a-business-rule-chain)

## A Contract Table

Test each observable clause. For a class of inputs, include an ordinary
member and one that the library treats differently.

| Clause | Case | Expected |
|---|---|---|
| "an unknown id is a 404" | `GET /items/nope` | 404 |
| "returns the matching entries as a JSON array" | zero matches | decodes without error to a non-nil slice of length 0 (`[]` or `[ ]`, not `null`) |
| "any other value is an error naming the parameter" | `limit=abc` | error text contains `limit` |
| "any method other than `GET` is a 405" | `HEAD /healthz` | 405 |
| "any method other than `GET` is a 405" | `POST /healthz` | 405 |
| "largest names the largest listed file" | one file `empty.txt` of size 0 | `largest: "empty.txt"`, `total: 0` |

For the method clause, check the status code. A `GET /healthz` pattern on
`ServeMux` answers `HEAD` with 200. With `httptest.Server` the body arrives
empty. With `httptest.ResponseRecorder` the recorder keeps the `GET` body.
Test `POST` too. A handler that rejects only `HEAD` would pass a `HEAD`-only case.
Apply the same reasoning to `t` and `1` with `strconv.ParseBool` and the
bare path with a subtree pattern.

For the array clause, decode into a fresh nil `[]T`. Check both length and
nil status. `json.Unmarshal` leaves the slice nil for `null`. For `[]` and
`[ ]` it produces a non-nil empty slice. A length check alone accepts `null`.
Comparing trimmed text with `[]` rejects `[ ]`. Compare bytes only for a
fixed representation ([JSON in golden tests](../../go-http/references/JSON-V2.md#json-in-golden-tests)).

Use one case struct, one table and one `t.Run` loop. Format failures as
`Func(input) = got, want`. See [go-testing](../../go-testing/SKILL.md).

## A Plain Code Body

Use `import json "encoding/json/v2"` for this example.
Define the wire fields locally. Track the size of `doc.Largest` in `largest`.
Use one loop to collect entries, total sizes and find the largest file.

Test the empty-input rule. With v2, a nil `Files` encodes as `[]`, so the rule
needs a case in the contract test, not a line in the body.
With `encoding/json` v1, set `Files: []entry{}` in the literal.
Explain the default you override in one comment.
Two package-level types, an entry constructor and a `writeJSON` helper for
the same document are the growth that the
[Declaration Budget](../SKILL.md#declaration-budget) counts. Avoid them.

```go
func Manifest(build string, files []File) ([]byte, error) {
	if build == "" {
		return nil, errors.New("manifest: build is empty")
	}
	type entry struct {
		Path string `json:"path"`
		Size int64  `json:"size"`
	}
	doc := struct {
		Build   string  `json:"build"`
		Files   []entry `json:"files"`
		Largest string  `json:"largest"`
		Total   int64   `json:"total"`
	}{Build: build}
	var largest int64
	for _, f := range files {
		if f.Path == "" {
			continue
		}
		doc.Files = append(doc.Files, entry{Path: f.Path, Size: f.Size})
		doc.Total += f.Size
		if doc.Largest == "" || f.Size > largest {
			largest = f.Size
			doc.Largest = f.Path
		}
	}
	return json.Marshal(doc)
}
```

## A Name Used Once

With `time` imported, `expiresAt` names the boundary the comparison checks.
Inlining it saves a line but makes that boundary less visible:

```go
func expired(now, issuedAt time.Time, ttl time.Duration) bool {
	expiresAt := issuedAt.Add(ttl)
	return !now.Before(expiresAt)
}
```

## A Helper That Earns Its Line

Two handlers write the same JSON document, so the step has two call sites in
the diff and the report names both:

```text
added package-level declarations: 1 — writeJSON: handleList, handleGet
```

Keep `writeJSON` at package level. A named function literal in the
constructor captures nothing here. It counts against the same budget.

For a single caller, check whether the helper separates substantial work.
For example, let `listQuery(filter)` build SQL text, select an allowed sort
column and assemble placeholder arguments. Keep the domain rule in the
repository method. In a request handler, keep the size limit, decoding and
validation together as [go-http](../../go-http/SKILL.md#handler-shape) shows.
Inline helpers that only forward a call.

## A Business Rule Chain

In this entry-point fragment, `planZoneChanges` validates every snapshot and
computes changes in period order. Binding clears an uncovered period, while
unbinding leaves it as it is. A bad snapshot leaves the store untouched.

```go
	interval, ok, err := b.processingInterval()
	if err != nil || !ok {
		return false, err
	}
	snapshots, err := b.loadSnapshots(interval)
	if err != nil {
		return false, err
	}
	changes, err := planZoneChanges(interval, snapshots, data)
	if err != nil {
		return false, err
	}
	for _, change := range changes {
		if err := b.setZone(change); err != nil {
			return false, err
		}
	}
	return true, nil
```
