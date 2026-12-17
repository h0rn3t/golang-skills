---
name: go-functions
description: Use when designing or reviewing Go function APIs, parameters, returns, ordering, Printf helpers, or constructor configuration via parameters, structs, or functional options. Routine body edits alone do not qualify.
---

# Go Function Design

## Resource Routing

- `references/SIGNATURES.md` - Read when designing parameters or signature readability.
- `references/PRINTF-STRINGER.md` - Read when using fmt verbs, Stringer, GoStringer, Formatter, or Printf-style function naming.
- `references/OPTIONS-VS-STRUCTS.md` - Read when choosing or implementing constructor configuration: config structs, functional options, defaults, validation, and caller ergonomics.

Follow existing API conventions and preserve signatures unless changing them
is in scope.

---

## Function Grouping and Ordering

1. Group methods by receiver.
2. Put exported functions first after `struct`, `const` and `var` definitions.
3. Put each `NewXxx` or `newXxx` constructor directly after its type.
4. Follow rough call order within each group.
5. Put plain utility functions near the end of the file.

---

## Function Signatures

Keep the signature on one line when possible. If it must wrap, put each
parameter group on its own line. End each group with a comma.

```go
func (r *SomeType) SomeLongFunctionName(
    foo1, foo2, foo3 string,
    foo4, foo5, foo6 int,
) {
    bar(foo1)
}
```

Prefer a named type for an ambiguous `bool` parameter. If an argument
remains unclear, add a `/* name */` comment.

Put `ctx context.Context` first. Never store it.
See [go-context](../go-context/SKILL.md) for placement and values.

| How the caller uses the result | Return |
|---|---|
| Consumes once, in order, possibly large or lazily produced | `iter.Seq[T]`; loop form in [CONTROL-FLOW.md](../go-style-core/references/CONTROL-FLOW.md) |
| Stores, indexes, sorts, or re-reads | `[]T` |

---

## Pointers to Interfaces

Pass an interface by value. Its dynamic value can still be a pointer.

- For read-only parameters, pass strings, slices, maps, `time.Time` and
  small structs by value. Never pass a pointer only to save a copy.
- Use a pointer if the callee writes through it or the type contains a lock.
  The `go vet` copylocks check reports copied locks.
- Use a pointer for types with pointer receivers, including large structs.
  See [RECEIVER-TYPE.md](../go-interfaces/references/RECEIVER-TYPE.md).
- **Decoder exception.** If only decoders use pointer receivers, pass the
  value directly. An example is `time.Time`.

```go
func greet(name string) string { ... } // not *string: only read
func drain(q *Queue) { ... }           // *Queue: Queue has pointer receivers
```

---

## Printf and Stringer

### Printf-style Function Names

End a function name in `f` when callers supply a format string.
If a wrapper forwards the format to `fmt`, `go vet` detects it under any name.
If a recorder or deferred logger stores the format, add the `printf` analyzer
marker below. Run `go vet ./...` to check calls.

```go
func Recordf(format string, args ...any) {
    if false {
        _ = fmt.Sprintf(format, args...) // enable printf checking
    }
    entries = append(entries, entry{format, args})
}
```

Declare format strings as `const` when used outside `Printf` calls. A message
that is not a constant is not a format: `go vet` reports `fmt.Errorf(msg)` as
`non-constant format string`.

```go
return errors.New(msg) // or fmt.Errorf("%s", msg); never fmt.Errorf(msg)
t.Fatal(msg)           // the non-f form, not t.Fatalf(msg)
```

Prefer `%q` over `%s` with manual quoting when formatting strings for logging
or error messages — it safely escapes special characters and wraps in quotes:

```go
return fmt.Errorf("unknown key %q", key) // produces: unknown key "foo\nbar"
```

## Constructors and Optional Configuration

Choose the API from caller needs. The number of options alone cannot justify
functional options.

| Caller needs | Starting point |
|---|---|
| A few required inputs | Ordinary parameters; meaningful types for ambiguous values |
| Settings usually supplied together, especially internal APIs | Config struct with documented zero values/defaults |
| Public API with independently optional settings and useful defaults | Consider functional options; weigh caller clarity against added types and helpers |

1. Separate required inputs from optional settings.
2. Apply defaults first. Then apply caller settings.
3. Validate the final configuration, including interdependent fields.
4. Check omitted, explicit zero or nil, and repeated settings against the
   documented contract. Correct known mismatches before presenting the code.
   A caveat does not fix a contradictory invariant.

If zero differs from the default, track whether the caller supplied the setting.
For example, `Timeout: 0` may disable a 30s default. Use a `*time.Duration`
field with `new(0 * time.Second)` or record that the option ran.
A plain duration cannot distinguish these cases.

Keep the existing API and option convention. Avoid migrations solely to add
`With*` helpers. If functional options fit and the repository has no convention,
use function-valued options for simple updates. Use an interface and concrete options only for capabilities callers
need. See the constructor reference above.

---

## Changing an Exported API

For a module at v1 or later, keep existing callers compilable.
These changes look additive but break existing callers. Do not make them.
Use a compatible extension below.

| Change | What stops compiling |
|---|---|
| A required parameter appended | Existing calls missing the argument fail |
| A trailing variadic parameter added to a fixed signature | Direct calls with the original arguments compile. The old function type no longer matches — `var dial func(string) (*Conn, error) = Open`, a func-typed field, an interface method it satisfied |
| A method added to an exported interface | Implementations whose method set lacks the exact method |
| A slice, map, or func field added to a comparable struct | `==` on the type and every map keyed by it |
| A field added to a struct callers build unkeyed | `T{a, b}` literals |
| A method or field added to a type others embed | A type embedding it beside another type with that name: the selector, and a keyed literal setting the promoted field (`Rec{Label: x}`), becomes ambiguous |

Choose a compatible extension when possible.

- Add a function. Keep `Open` and let it call `OpenWith(addr string, opts ...Option)`.
  See also `Query` and `QueryContext` in `database/sql`.
- For a new constructor, accept a config struct or `...Option` from the start.
  Add settings later as fields or `With*` functions.
- Add a separate interface. Let callers detect it with a type assertion.

If a change must break callers, release a new major version.
Include `/vN` in the module path
([STRUCTURAL.md](../go-code-refactor/references/STRUCTURAL.md#changing-an-exported-api)).

---

## Related Skills

- [go-error-handling](../go-error-handling/SKILL.md): error returns in multi-return functions.
- [go-naming](../go-naming/SKILL.md): function, method, and getter names.
- [go-interfaces](../go-interfaces/SKILL.md): consumer-side interface placement and compile-time assertions; option types, the `Option` interface included, stay here.
- [go-documentation](../go-documentation/SKILL.md): constructors, defaults, `With*` functions.
- [go-style-core](../go-style-core/SKILL.md): general formatting and line length; signature wrapping is owned here.
