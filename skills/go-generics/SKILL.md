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

Prefer generics when multiple types share the same algorithm, such as sorting,
filtering or map/reduce. Consider generics for a reusable container or to
replace `any` and a type switch.

Keep a concrete type when only one type is needed. Use an interface if it already expresses
the shared behavior. Avoid a generic version that makes the code harder to read.

---

## Generic Methods

Declare method type parameters independently of the receiver's parameters.
You can put the operation on the receiver instead of passing the receiver
to a package-level generic function.

```go
type Store struct{ data map[string]any }

// the type parameter belongs to the method
func (s *Store) Get[T any](key string) (T, bool) {
    v, ok := s.data[key].(T)
    return v, ok
}

n, ok := store.Get[int]("count")
```

Before adding a method type parameter, check the callers.

- If an interface requires the method, keep the method non-generic.
  See [go-interfaces](../go-interfaces/SKILL.md#generic-methods-cannot-satisfy-interfaces)
  for the compile-time assertion.
- Keep the receiver's type parameters on the receiver. Do not redeclare them.
- If `text/template`, `html/template` or RPC calls the method by name,
  keep it non-generic. Reflection (`MethodByName`, `NumMethod`) cannot see
  generic methods. Otherwise a template fails at run time.
- Add the parameter only when a second type needs it.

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

Use `hash/maphash.Hasher[K]` to pair a hash function with its equality rule.
If keys can be non-comparable or equality differs from `==`, constrain the
container key to `any`. Supply a custom `Hasher` with two methods.
For ordinary comparable keys, use `maphash.ComparableHasher[K]{}`.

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

Keep the `Hasher` logically stateless. If `Equal(x, y)` is true, the hashes
must match. Use `ComparableHasher` only for concrete comparable keys or a
type parameter constrained to `comparable`. In a `K any` container, declare
the field as `Hasher[K]`.

---

## Type Aliases vs Type Definitions

Use an alias such as `type Old = new.Name` to preserve type identity during
package migration or gradual API refactoring. A generic alias can also name
a specialization, as in `type Set[T comparable] = map[T]struct{}`.
Define a new type for distinct semantics or new methods.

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

**Choose the least restrictive constraint.** For equality alone, use
`comparable` instead of `interface{ ~int | ~string }`. Check interface inputs.
If a caller passes `any` holding a slice or map, `==` or a map key operation
can panic at run time.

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

Supply type arguments explicitly only when the compiler has no arguments
to infer from, infers the wrong type, or the explicit type improves readability.
Check the inferred type of untyped constants.

## Related Skills

- [go-interfaces](../go-interfaces/SKILL.md): whether an interface already models the shared behavior.
- [go-style-core](../go-style-core/SKILL.md): declaration and scope mechanics for new types.
- [go-documentation](../go-documentation/SKILL.md): doc comments and examples for generic APIs.
