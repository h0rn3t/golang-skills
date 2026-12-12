---
name: go-interfaces
description: Use when designing or implementing Go interfaces, abstractions, mockable boundaries, embedding, assertions, type switches, pointer versus value receiver types, or interface versus concrete API types. Generics belong to go-generics.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Interfaces and Composition

## Resource Routing

- `scripts/check-interface-compliance.sh` - Run as a heuristic; [Interface Satisfaction Checks](#interface-satisfaction-checks) says what it lists.
- `scripts/check-interface-compliance.go` - Implementation helper built and run by `check-interface-compliance.sh`; not run or read directly.
- `references/EMBEDDING.md` - Read when embedding a type in a public struct.
- `references/RECEIVER-TYPE.md` - Read when choosing pointer or value receivers.

---

## Accept Interfaces, Return Concrete Types

Interfaces belong in the package that **consumes** values, not the package that
**implements** them. Return concrete (usually pointer or struct) types from
constructors so new methods can be added without refactoring.

```go
// Good: consumer defines the interface it needs
package consumer

type Thinger interface { Thing() bool }

func Foo(t Thinger) string { ... }
```

```go
// Good: producer returns concrete type
package producer

type Thinger struct{ ... }
func (t Thinger) Thing() bool { ... }
func NewThinger() Thinger { return Thinger{ ... } }
```

```go
// Bad: producer defines and returns its own interface
package producer

type Thinger interface { Thing() bool }
type defaultThinger struct{ ... }
func NewThinger() Thinger { return defaultThinger{ ... } }
```

**Do not define interfaces before they are used.** Identify the consumer and
the substitution it needs, including a test double. One production
implementation neither requires nor rules out an interface.

---

## Generality: Hide Implementation, Expose Interface

Return an interface from a constructor only when it is a **pre-existing** one
owned by the consumer or the standard library, and the type has no exported
methods beyond it:

```go
func NewHash() hash.Hash32 {
    return &myHash{}  // unexported type; hash.Hash32 is the stdlib's interface
}
```

An interface declared beside the constructor in order to be returned is the
Bad case above, whatever the type's method set.

---

## Type Assertions: Comma-Ok Idiom

Without checking, a failed assertion panics. Use the comma-ok idiom whenever
the dynamic type is data-dependent; a bare `x.(T)` is acceptable only where a
mismatch is a programming error that should panic — a value the package
itself stored under a key only it writes. A recover guard is not one: a bare
assertion replaces a foreign panic value with a `*runtime.TypeAssertionError`,
so it uses comma-ok and re-panics `p` unchanged
([PANIC-RECOVER.md](../go-defensive/references/PANIC-RECOVER.md)).
Reflection code uses `reflect.TypeAssert[T]` instead of
`v.Interface().(T)`.

---

## Generic Methods Cannot Satisfy Interfaces

A method may declare its own type parameters, but an interface method
cannot. A type whose only implementation of `Do` is `Do[T any]()` does
**not** satisfy `interface{ Do() }` — the compile-time assertion
`var _ I = (*T)(nil)` is how you find out. When callers dispatch through an
interface, keep a non-generic method (or a free generic function) as the entry
point. See [go-generics](../go-generics/SKILL.md).

---

## Embedding

Avoid embedding types in public structs — the inner type's full method set
becomes part of your public API, so adding, removing, or replacing the embedded
type is a breaking change. Use an unexported field and forward the methods you
mean to export; [EMBEDDING.md](references/EMBEDDING.md#dont-embed-in-public-structs)
has the before/after. This skill owns the rule; go-defensive routes here.

---

## Interface Satisfaction Checks

Use a blank identifier assignment to verify a type implements an interface at
compile time:

```go
var _ json.Marshaler = (*RawMessage)(nil)
```

This causes a compile error if `*RawMessage` doesn't implement `json.Marshaler`.

Use this pattern when:
- There are no static conversions that would verify the interface automatically
- The type must satisfy an interface for correct behavior (e.g., custom JSON
  marshaling)
- Interface changes should break compilation, not silently degrade

**Don't** add these checks for every interface — only when no other static
conversion would catch the error.

Before changing an interface's method set, list its implementations: the
build reports each one assigned or passed as the interface, but a type
matched only through a type assertion or a type switch stops matching at run
time, and nothing fails to compile.

> **Validation**: Run `bash <installed-skill-dir>/scripts/check-interface-compliance.sh`
> from the project once, at the end of a task that added or changed an
> exported interface or a constructor's return type. It lists an exported interface implemented in its own
> package when nothing in the package converts a value to the interface (an
> assignment, return, argument, composite-literal element, send, or
> conversion), and one an exported function returns while no function or
> method in the package takes it as a parameter (the Bad case above;
> `returned_by` in `--json`). A generic interface is matched through the
> instantiations the package names; generated files and what `go ./...` skips
> (`testdata`, `vendor`, `_` and `.` names) are not scanned. Ask first whether
> a consumer needs the interface, then review the conditions above. A finding
> is not a requirement to add an assertion.

---

## Receiver Type

Default to a pointer receiver. Don't mix receiver types on a single type
(`recvcheck` in the gate reports it) — if any method needs a pointer, use
pointers for all methods. Value
receivers fit maps, funcs, channels, slices that are not resliced or
reallocated, and small immutable structs or basic types;
[RECEIVER-TYPE.md](references/RECEIVER-TYPE.md) has the full decision list.

One exception: a value type whose only pointer methods are decoders keeps its
encoders and `String` on the value, as `time.Time` and `netip.Addr` do. Moved
to `*T`, they are skipped for a value that is not addressable — a field of a
struct passed by value, a map element — and `encoding/json` v1 and `fmt`
print the raw value with no error and no `vet` finding:

```go
func (c Celsius) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) } // value
func (c *Celsius) UnmarshalJSON(b []byte) error { ... }                            // writes *c
var _ json.Marshaler = Celsius{} // a value: (*Celsius)(nil) passes even when values are skipped
```

---

## Reflection

Prefer a typed contract for known inputs. Reserve reflection for runtime
schemas. Check validity and kind before accessing a value and test nil,
unexported and unsupported fields without relying on panic recovery.

## Type Switches

Use a type switch when the boundary deliberately accepts a closed set of
representations. Handle nil and unsupported inputs explicitly. For an
open family with common behavior, prefer an interface over a growing switch.

## Related Skills

- [go-naming](../go-naming/SKILL.md): the `-er` suffix, receiver names.
- [go-error-handling](../go-error-handling/SKILL.md): implementing `error`, custom error types, `errors.As` matching.
- [go-generics](../go-generics/SKILL.md): whether generics are needed or an interface suffices.
- [go-functions](../go-functions/SKILL.md): interface-based Option patterns for constructors.
- [go-defensive](../go-defensive/SKILL.md): a typed nil stored in an interface and the other API-boundary pitfalls; compile-time assertions stay here.
