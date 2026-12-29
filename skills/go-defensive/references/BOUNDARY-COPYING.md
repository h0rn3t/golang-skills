# Copying Slices and Maps at API Boundaries

> Sources: source/uber-go-style/style.md; https://pkg.go.dev/slices, https://pkg.go.dev/maps
> Authority: advisory
> Last verified: 2026-08-29

Slices and maps contain references to their underlying data. Copy them at API
boundaries so callers cannot mutate internal state, or vice versa.

## Use the stdlib clone functions

Prefer `slices.Clone` and `maps.Clone` if they preserve the contract.
An unconditional `make` returns a non-nil result even for nil input.
Keep the allocation if a caller needs a writable map, observable slice
capacity or a JSON array from an encoder that maps nil to null.

```go
// Good: snapshot under the lock, clone before releasing it
func (s *Stats) Snapshot() map[string]int {
  s.mu.Lock()
  defer s.mu.Unlock()
  return maps.Clone(s.counters)
}
```

For a JSON array contract with v1 or v2's `FormatNilSliceAsNull(true)`, keep the
copy non-nil even when the input is nil:

```go
// Good: still encodes as [], not null, for a nil input under JSON v1
func (q *Queue) Items() []Item { return append(make([]Item, 0, len(q.items)), q.items...) }
```

For a writable map, ensure a non-nil result. `maps.Clone` preserves nil,
so the first write to a clone of a nil map panics.

## Copy depth is part of the contract

1. Identify the nested data each owner can mutate independently.
2. Check the copy operation. A shallow copy shares nested references.
   This includes `slices.Clone`, `maps.Clone` and assignments of structs
   containing reference fields.
3. For independent ownership, copy mutable data to the required depth.
   Go has no general deep-copy operation. Check each `Clone` contract.
   For example, `url.Values.Clone` copies both the map and its `[]string` values.

| Source | Operation | Copy depth |
|---|---|---|
| `[]int`, `map[string]int` | `slices.Clone`, `maps.Clone` | Independent outer data; elements/values are scalars |
| `[]*Trip` | `slices.Clone` | New slice; the `*Trip` values are shared |
| `map[string][]string` | `maps.Clone` | New map; the `[]string` values are shared |
| `url.Values` | `v.Clone()` | New map and independent value slices |

```go
// Bad: the maps.Clone copy shares every []string with the caller
params := maps.Clone(userParams)

// Good
params := userParams.Clone() // url.Values.Clone
```

A struct's `Clone` method must still copy to the required depth. Its name
does not make it deep. Copy each nested mutable field only when the
ownership contract requires it.

Preserve copy depth during style cleanup. Changing depth changes aliasing
and cost. Document ownership changes in the API contract and tests.

## When copies are not needed

Defensive copies have a cost. Skip them when:

- The data is **immutable by convention** and the doc comment says so
- The slice/map is **created fresh** for the caller and never stored internally
- Profiling shows the copy is a real hot-path cost (measure, do not assume)

Copy mutable data if its owner is unknown or a caller can change it after the
handoff. Skip the copy if you have proved a single owner or immutability.
