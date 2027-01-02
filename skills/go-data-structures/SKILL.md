---
name: go-data-structures
description: Use when creating or manipulating Go slices, maps, arrays, or sets, including new/make, append, copies, and nil versus empty JSON collections. Copies at API boundaries belong to go-defensive. Thread safety belongs to go-concurrency.
---

# Go Data Structures

## Resource Routing

- `references/SLICES.md` - Read when managing slice capacity and aliasing, or when a subslice keeps a large backing array alive.

## Slices

### Reach for `slices` and `maps` First

Use `slices` and `maps` when they match the loop's contract. Flag equivalent
hand-written loops in review. Run `go fix -diff` on the edited package to
preview fixes (`slicescontains`, `slicesbackward`, `slicessort`, `mapsloop`,
`minmax`). Replace loops for `Equal`, `Concat`, `Insert` and `Delete` manually.

| Loop you were about to write | Use |
|---|---|
| Compare | `slices.Equal`, `maps.Equal` |
| Concatenate | `slices.Concat` |
| Insert/delete in the middle | `slices.Insert`, `slices.Delete` |
| Iterate in reverse | `slices.Backward` |

Array length is part of the type. Assignment copies elements, including
references. Slicing an array shares storage. Use `make` to initialize a
slice, map or channel. `new(T)` points to a zero value. If you use `new(map[string]int)`,
initialize the map before the first write.

Check the contract before replacing a loop.

- `slices.Max` and `slices.Min` panic on an empty slice. Check the length first.
- `slices.Clone` and `maps.Clone` preserve nilness. Initialized empty
  containers stay non-nil.
- `slices.Collect`, `slices.Sorted` and `slices.Concat` return nil for empty
  results, even if all inputs to `Concat` are non-nil empty slices.
- An unconditional `make` and copy returns a non-nil container even for nil
  input. Keep it if JSON, a later map write or observable capacity requires
  it. See [Declaring Empty Slices](#declaring-empty-slices).

```go
all := slices.Concat(a, b)
if all == nil {
    all = []Item{} // encoding/json v1 writes nil as null; this list's contract is []
}
```

These clones are shallow: references inside elements or map values remain
shared. Copy depth and type-specific `Clone` contracts belong to
[go-defensive](../go-defensive/references/BOUNDARY-COPYING.md#copy-depth-is-part-of-the-contract).

### Update and Filter an Existing Map

When updates must overwrite matching keys before filtering the resulting map:

```go
maps.Copy(dst, updates)
maps.DeleteFunc(dst, func(_ string, score int) bool { return score < minimum })
```

Both operations mutate `dst`, so existing aliases observe the changes.
The destination must be initialized if the source contains entries.

### Declaring Empty Slices

Prefer nil slices over empty literals:

```go
// Good: nil slice
var t []string

// Avoid: non-nil but zero-length
t := []string{}
```

Both slices have zero length and capacity. Avoid APIs that distinguish them.
Require non-nil values only if a caller or encoder needs them.

- `encoding/json` v1 writes nil slices and maps as `null`. It writes
  `[]string{}` as `[]` and `map[string]int{}` as `{}`.
- JSON v2 defaults to `[]` for nil non-byte slices and `{}` for nil maps.
  Use `FormatNilSliceAsNull(true)` or `FormatNilMapAsNull(true)` for null.
  See [JSON v2 defaults](../go-http/references/JSON-V2.md#defaults-that-can-change-the-contract).

---

## Maps

### Implementing a Set

Use `map[T]struct{}` when the map is only a set. The empty struct takes no
storage and makes membership intent explicit.

Use boolean map values only when the value carries a separate meaning beyond
presence.

### Visited Sets in Recursion

Choose the scope of the `seen` set from the question the walk answers.

| The walk | Scope of `seen` |
|---|---|
| Visits each node once (reachability, deletion) | One set for the whole walk |
| Expands a value and stops at a cycle (`$ref`, nested templates) | The current path only |

For the current path, remove the key when the call returns:

```go
if _, ok := seen[ref]; ok {
	return nil // cycle on this path
}
seen[ref] = struct{}{}
defer delete(seen, ref)
```

With one set for an expansion, the second sibling that uses the same `ref`
comes back empty. If the walk ranges over a map, the sibling that loses its
fields changes between runs. Test two siblings with the same `ref` and one real
cycle. Expansion repeats shared nodes, so for client input also
[cap the node count](../go-security/references/RESOURCES.md#what-grows).

### Map Capacity After a Burst

Deleting entries or clearing a map can leave capacity allocated. Treat
retention as a verified finding only when a representative post-burst heap profile
shows meaningful retained memory. If the code documents bursts far above the
normal size, report it as `plausible` and request that profile. Replace the map at a safe reset point
if aliases no longer need the original and measurement justifies the cost.

---

## Copying

Pass structs with pointer receivers or locks by pointer (`bytes.Buffer`,
`sync.Mutex`). Do not copy them. A value type such as `time.Time` is an
exception if its only pointer methods are decoders.
See [go-functions](../go-functions/SKILL.md#pointers-to-interfaces).

---

## Related Skills

- [go-defensive](../go-defensive/SKILL.md): copying slices and maps at API boundaries.
- [go-performance](../go-performance/SKILL.md): capacity hints for known workloads.
- [go-style-core](../go-style-core/SKILL.md): range forms and `new`/`make`/`var`/literal choices.
