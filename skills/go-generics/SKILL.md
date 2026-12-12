---
name: go-generics
description: Use when choosing or writing Go generics, constraints, type aliases versus definitions, or utilities for multiple types. Non-generic interface design belongs to go-interfaces.
---

# Go Generics and Type Parameters

## Resource Routing

Use [constraints](#constraints) for numeric operations and [type inference](#type-inference) for calls.


## When to Use Generics

Start with concrete types. Generalize only when a second type appears.

```
Do multiple types share identical logic?
├─ No  → concrete types
└─ Yes → Do they share a useful interface?
         ├─ Yes → interface
         └─ No  → generics
```

**Prefer generics when**: multiple types share identical logic (sort, filter,
map/reduce); the alternative is `any` plus type switching; you are building a
reusable container.

**Avoid generics when**: only one type is ever instantiated; an interface
already models the shared behavior; the generic version is harder to read.

---

## Generic Methods

Methods may declare their own type parameters, independent of the receiver's.
This removes the old workaround of a package-level generic function taking the
receiver as its first argument.

```go
type Store struct{ data map[string]any }

// the type parameter belongs to the method
func (s *Store) Get[T any](key string) (T, bool) {
    v, ok := s.data[key].(T)
    return v, ok
}

n, ok := store.Get[int]("count")
```

Constraints:

- A generic method cannot satisfy an interface; [go-interfaces](../go-interfaces/SKILL.md#generic-methods-cannot-satisfy-interfaces)
  owns that rule and the assertion that catches it.
- The receiver's own type parameters stay on the receiver; do not redeclare them.
- Reflection does not see a generic method (`MethodByName`, `NumMethod`): a
  method that `text/template`, `html/template`, or RPC calls by name stays
  non-generic, or the template fails at run time.
- Same restraint as generic functions: add the parameter when a second type
  actually appears, not in anticipation.

Function type inference covers all assignments and conversions to matching
function types, composite-literal elements included (`S{f: id}`,
`[]func(int) int{id}`). Prefer inference when the call site remains clear.

---

## Constraints

Prefer standard-library constraints over hand-written ones:

| Need | Use |
|---|---|
| `<`, `>` ordering | `cmp.Ordered` — not `constraints.Ordered` |
| Numeric union | Write a local union; the `constraints` module is still `x/exp` |

```go
type Numeric interface {
    ~int | ~int8 | ~int16 | ~int32 | ~int64 |
        ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr | ~float32 | ~float64
}
```

Use `~` for underlying types so named types (`type Celsius float64`) satisfy the
constraint, and `|` for unions.

### Self-referential constraints

A type parameter may appear in its own constraint, so a constraint can require
that a type combines with, compares to, or produces its own kind:

```go
type Adder[A Adder[A]] interface{ Add(A) A }

func Sum[A Adder[A]](zero A, xs ...A) A {
    for _, x := range xs {
        zero = zero.Add(x)
    }
    return zero
}
```

Reach for it only when the method genuinely takes or returns the implementing
type; `comparable` or `cmp.Ordered` covers equality and ordering.

### Hashing generic keys

`hash/maphash.Hasher[K]` is the seam between a hash-based container
and its keys: one hash function plus the matching equivalence relation. It buys
what the built-in map cannot do — keys that are not `comparable`, or an equality
other than `==` — so constrain the container to `any`, not `comparable`.
`maphash.ComparableHasher[K]{}` is the ready-made implementation for ordinary
keys; a custom `Hasher` is a two-method type.

```go
type table[K, V any] struct {
    hasher maphash.Hasher[K] // maphash.ComparableHasher[string]{} at an ordinary call site
    seed   maphash.Seed      // maphash.MakeSeed() per table; a zero Seed panics in SetSeed
}

func (t *table[K, V]) hash(k K) uint64 {
    var h maphash.Hash
    h.SetSeed(t.seed)
    t.hasher.Hash(&h, k)
    return h.Sum64()
}
```

A `Hasher` must be logically stateless, and `Equal(x, y)` must imply an equal
hash — the container relies on both. `ComparableHasher` is itself constrained to
`comparable`, so it accepts concrete comparable keys or a type parameter constrained to comparable: inside a
`K any` container the field stays the `Hasher[K]` interface.

---

## Type Aliases vs Type Definitions

Type aliases (`type Old = new.Name`) are rare — use for package migration or
gradual API refactoring. Generic type aliases are legal
(`type Set[T comparable] = map[T]struct{}`) and carry the same caution: an alias
preserves type identity. It can also name a useful specialization. Define a type for distinct semantics or new methods.

---

## Common Pitfalls

**Don't wrap standard library types.** A single-use generic is indirection:

```go
// Bad
type Set[T comparable] struct{ m map[T]struct{} }

// Better
seen := map[string]struct{}{}
```

**Don't use generics for interface satisfaction.** If `T` is only used to
satisfy an interface, accept the interface — unless `T` is a slice element:

```go
// Bad
func Process[T io.Reader](r T) error

// Good
func Process(r io.Reader) error

// Good: a []*os.File is not a []io.Reader, so the slice keeps T
func ProcessAll[T io.Reader](rs []T) error
```

**Don't over-constrain.** `comparable` beats `interface{ ~int | ~string }` when
you only need `==`, but it admits interface types: `==` or a map key on `T`
panics at run time when a caller passes `any` holding a slice or map.

---

## Iteration and Pointer Methods

Use a zero value for an absent result and stop iterating on the first match.
Constrain a second parameter to the pointer when initializing a fresh value.

```go
func first[T any](seq iter.Seq[T]) (T, bool) {
    for v := range seq {
        return v, true
    }
    var zero T
    return zero, false
}

func initialize[T any, PT interface{ *T; M() }]() T {
    var v T
    PT(&v).M()
    return v
}
```

Constraints define what operations a type parameter supports. Choose the
loosest constraint that permits the operations the body uses.

---

## Composing and Writing Constraints

> **Advisory**: Define a custom constraint only when no standard one fits.

Constraints can require methods alongside type elements:

```go
type Stringer interface {
    comparable
    String() string
}
```

A type satisfying `Stringer` must be comparable **and** have a `String()` method.

## Type Inference

> **Advisory**: Let the compiler infer type arguments when unambiguous.

The compiler infers type parameters from function arguments:

```go
result := slices.Contains[[]string](names, "alice") // explicit — unnecessary
result := slices.Contains(names, "alice")           // inferred — preferred
```

Supply type arguments explicitly only when there are no function arguments to
infer from, the inferred type is wrong (e.g., untyped constant promotes to the
wrong type), or readability benefits from making the type visible.

## Related Skills

- [go-interfaces](../go-interfaces/SKILL.md): whether an interface already models the shared behavior.
- [go-style-core](../go-style-core/SKILL.md): declaration and scope mechanics for new types.
- [go-documentation](../go-documentation/SKILL.md): doc comments and examples for generic APIs.
