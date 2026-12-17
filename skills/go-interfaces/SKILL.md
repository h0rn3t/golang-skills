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

Define the interface in the package that consumes the values.
Return a concrete type, usually a pointer or struct, from the constructor.
This lets you add methods without changing the interface.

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

Identify the consumer and the substitution it needs before defining an
interface. A test double can be that substitution. A single production
implementation alone does not decide whether you need an interface.

---

## Generality: Hide Implementation, Expose Interface

Return an interface from a constructor only if both conditions hold.

- The consumer or standard library already owns the interface.
- The concrete type has no other exported methods.

```go
func NewHash() hash.Hash32 {
    return &myHash{}  // unexported type; hash.Hash32 is the stdlib's interface
}
```

Do not declare an interface beside the constructor to return it, whatever
the type's method set.

---

## Type Assertions: Comma-Ok Idiom

Use comma-ok when data determines the dynamic type. A failed bare `x.(T)`
panics. Use that form only if a mismatch is a programming error that should
panic. One example is a value stored under a key only this package writes.

- In a recover guard, use comma-ok. For an unrelated panic, re-panic with
  `p` unchanged. A bare assertion can replace the original panic value with
  `*runtime.TypeAssertionError`. See [PANIC-RECOVER.md](../go-defensive/references/PANIC-RECOVER.md).
- In reflection code, use `reflect.TypeAssert[T]` in place of `v.Interface().(T)`.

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

Use an unexported field in a public struct. Forward only the methods you
intend to export. Embedding exposes the inner type's method set.
Adding, removing or replacing the embedded type can break the API.
See [EMBEDDING.md](references/EMBEDDING.md#dont-embed-in-public-structs).

---

## Interface Satisfaction Checks

Use a blank identifier assignment to verify a type implements an interface at
compile time:

```go
var _ json.Marshaler = (*RawMessage)(nil)
```

This fails to compile if `*RawMessage` does not implement `json.Marshaler`.

Add this check only when correct behavior depends on the interface and
no static conversion already enforces it. For example, a missing method can
silently disable custom JSON marshaling.

Before changing the method set, list all implementations.
The compiler checks assignments and arguments. Check type assertions and
type switches separately. An implementation can stop matching at run time
without a compile error.

**Validation**

If you add or change an exported interface or a constructor's return type,
run `bash <installed-skill-dir>/scripts/check-interface-compliance.sh`
once from the project at the end of the task. Review two types of findings.

- The package implements its exported interface but never converts a value to it.
  Conversions include assignments, returns, arguments, composite-literal
  elements, sends and explicit conversions.
- An exported function returns the interface, but no function or method in
  the package accepts it as a parameter (`returned_by` in `--json`).

For generic interfaces, the script checks instantiations named in the package.
It skips generated files and paths that `go ./...` ignores (`testdata`,
`vendor` and names starting with `_` or `.`). For each finding, identify
the consumer first. Add an assertion only if the criteria above apply.

---

## Receiver Type

Default to a pointer receiver. If one method requires a pointer, use pointers
consistently. The `recvcheck` linter flags mixed receivers.
Consider value receivers for maps, functions, channels, small immutable
structs and basic types. For slices, use values only when methods do not
reslice or reallocate. See [RECEIVER-TYPE.md](references/RECEIVER-TYPE.md).

**Decoder exception.** If only decoders need pointers, keep encoders and
`String` on the value, as in `time.Time` and `netip.Addr`. Pointer methods
are skipped for any value that is not addressable, such as a map element or
a field of a struct passed by value. For such a value `encoding/json` v1 and
`fmt` print the raw value without an error
or a `vet` finding.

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
