# Initialization and Composite Literals

> Sources: source/google-go-styleguide/decisions.md; source/uber-go-style/style.md; [COMPATIBILITY.md](COMPATIBILITY.md)
> Authority: project policy for preferred forms; language semantics follow Go
> Last verified: 2026-09-10

## Structs

Prefer keyed fields for local structs. For external types, `go vet` flags
unkeyed literals subject to its exceptions. Follow repository practice
for small, obvious test rows and types with a documented positional convention.

- Use `var user User` for an intentional zero value.
- Omit redundant zero fields when the result stays clear.
- For an initialized pointer, prefer `&T{Field: value}`.
  For a pointer to a zero value, use `&T{}` or `new(T)`.

### Promoted Fields in Keyed Literals

Set an unambiguous promoted field directly if nesting adds no information.
Keep the embedded type.

```go
type Audit struct { CreatedBy string }
type Document struct {
    Audit
    Name string
}

doc := Document{CreatedBy: owner, Name: name}
```

The literal initializes `doc.Audit.CreatedBy`. Never combine `Audit: ...` and
`CreatedBy: ...` in the same literal. Do not use this shorthand through an
embedded pointer. Keep explicit nesting for ambiguous names or when nesting
clarifies the value. Preserve evaluation order in existing code.
Preview the scoped `embedlit` modernizer through [go-linting](../../go-linting/SKILL.md).

## Pointers to Optional Values

`new(expr)` allocates and initializes a value in one expression:

```go
// Before
n := computeLimit()
cfg.Limit = &n

// After
cfg.Limit = new(computeLimit())
```

Use this form when nil means unset and zero has a separate meaning.
Replace a temporary and its address manually. The [shared gate](../../go-linting/SKILL.md)
can preview `go fix -diff -newexpr ./...` for pointer helpers only.

## Maps

| Need | Form |
|---|---|
| Intentional nil map | `var m map[string]int` |
| Empty map that will receive entries | `m := make(map[string]int)` |
| Known initial entries | `m := map[string]int{"a": 1}` |

This reference owns
declaration form; [go-data-structures](../../go-data-structures/SKILL.md) owns
collection choice and aliasing, and [go-performance](../../go-performance/SKILL.md)
owns capacity decisions.
