# Constants and iota Patterns

> Sources: source/uber-go-style/style.md (Start Enums at One); source/google-go-styleguide/decisions.md (Constant naming)
> Authority: advisory
> Last verified: 2026-10-01

## Start Enums at One

Start enums at one so the zero value represents an invalid/unset state. This
catches uninitialized variables:

```go
type Operation int

const (
    Add Operation = iota + 1
    Subtract
    Multiply
)
```

### When Zero Makes Sense

Start at zero only if the zero value is a valid, useful default.

## Bitmask Patterns

Use bit-shifting with `iota` for flag/bitmask enums:

```go
type Permission int

const (
    Read Permission = 1 << iota
    Write
    Execute
)

perms := Read | Write
```

## String Representation

If the enum appears in logs or `%v` output, implement `String()`.

- If `go.mod` tracks `tool golang.org/x/tools/cmd/stringer` or the task
  requests it, use `stringer`. The tracked tool replaces blank imports in
  `tools.go`. Run `go generate ./...` to write `operation_string.go`.
- Otherwise, write a switch. Running `go get -tool` adds `golang.org/x/tools`
  to `go.mod`. Follow the [dependency ladder](../../go-packages/SKILL.md#dependency-ladder).

```go
//go:generate go tool stringer -type=Operation
type Operation int
```

Write the switch by hand too when the text differs from the constant names.

## Unknown Members Fail Loudly

For a closed set, return an error that identifies the unknown member.
Panic only if reaching that member indicates a programming error.
Check enum cases, table keys such as currencies, and types in a type switch.

A `default:` that returns `0`, `""` or a plausible answer can hide a new
member. The `exhaustive` linter accepts any `default` under
`default-signifies-exhaustive`. Check `m[k]` and `v, _ := x.(T)` for the same risk.

```go
func seatLimit(p Plan) (int, error) {
    switch p {
    case Free:
        return 1, nil
    case Team:
        return 10, nil
    default:
        return 0, fmt.Errorf("seat limit: unknown plan %v", p)
    }
}

price, ok := pricePerSeat[currency]
if !ok {
    return 0, fmt.Errorf("no seat price in %s", currency)
}
```

A `default` that is the documented answer for every other member — "any other
method is a 405" — is not this case.

## Grouping Rules

- Each enum type gets its own `const` block — `iota` resets to 0 in each block
- Unrelated constants go in separate blocks
- Document the enum type, not each individual constant (unless behavior is
  non-obvious)
