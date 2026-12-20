# Printf, Stringer, and Custom Formatting

> Sources: https://pkg.go.dev/fmt; `go tool vet help printf` and the analyzer's doc.go; source/uber-go-style/style.md (Printf-style Functions)
> Authority: normative for `fmt` verb semantics; naming advice advisory
> Last verified: 2026-10-01

Deep reference for Go's `fmt` printing verbs, the `Stringer` and `GoStringer`
interfaces, custom `Format()` methods, and common pitfalls.

## Contents

- [Printf Verbs](#printf-verbs)
- [Use `%q` for Strings](#use-q-for-strings)
- [Format Strings Outside Printf](#format-strings-outside-printf)
- [Naming Printf-style Functions](#naming-printf-style-functions)
- [The `fmt.Stringer` Interface](#the-fmtstringer-interface)
- [The `fmt.GoStringer` Interface](#the-fmtgostringer-interface)
- [Custom Formatting with `fmt.Formatter`](#custom-formatting-with-fmtformatter)
- [The Infinite Recursion Trap](#the-infinite-recursion-trap)

## Printf Verbs

Check `go doc fmt` for verbs, flags, width and precision. Match the
argument type and run vet on format strings and wrappers.

## Use `%q` for Strings

The `%q` verb prints strings inside double quotes, making empty strings and
control characters visible:

```go
fmt.Printf("value %q looks like English text", someText)

// Bad: manually adding quotes
fmt.Printf("value \"%s\" looks like English text", someText)
```

Prefer `%q` in output intended for humans where the value could be empty or
contain control characters.

---

## Format Strings Outside Printf

When declaring format strings outside a `Printf`-style call, use `const`. This
enables `go vet` to perform static analysis:

```go
// Bad: variable format string — go vet can't check it
msg := "unexpected values %v, %v\n"
fmt.Printf(msg, 1, 2)

// Good: const format string — go vet can validate
const msg = "unexpected values %v, %v\n"
fmt.Printf(msg, 1, 2)
```

A message that is not a constant is not a format: a `%` inside it misformats.
`go vet` reports `fmt.Errorf(msg)` as `non-constant format string in call to
fmt.Errorf`:

```go
return errors.New(msg) // or fmt.Errorf("%s", msg); never fmt.Errorf(msg)
```

---

## Naming Printf-style Functions

Use the `f` suffix to tell callers to supply a format string.
The `go vet` check detects wrappers that forward the format and arguments
to `fmt` regardless of the name.

If a recorder or deferred logger stores the format, add the `printf`
analyzer marker below. The gate's `go vet ./...` command can then check calls.

```go
func Wrapf(err error, format string, args ...any) error
```

A function that keeps the format instead of forwarding it — a recorder, a
deferred logger — is invisible to that detection. Give it the marker the
`printf` analyzer documents; a plain `go vet ./...`, the gate's own command,
then checks every call:

```go
func Recordf(format string, args ...any) {
    if false {
        _ = fmt.Sprintf(format, args...) // enable printf checking
    }
    entries = append(entries, entry{format, args})
}
```

The legacy `go vet -printf.funcs=Recordf` flag does the same only on runs that
pass it. Vet treats names ending in `f` as `Printf`-like. It treats other listed
names as `Print`-like.

---

## The `fmt.Stringer` Interface

Implement `fmt.Stringer` (`String() string`) to control how your type appears with `%v` and `%s`:

```go
type Point struct{ X, Y int }

func (p Point) String() string {
    return fmt.Sprintf("(%d, %d)", p.X, p.Y)
}

// fmt.Println(Point{1, 2})           → "(1, 2)"
// fmt.Sprintf("point: %v", p)        → "point: (1, 2)"
// fmt.Sprintf("point: %s", p)        → "point: (1, 2)"
```

### When to Implement Stringer

- Your type will appear in log messages or user-facing output
- The default `%v` output (field values only) isn't meaningful
- You need a human-friendly representation separate from serialization

---

## The `fmt.GoStringer` Interface

Implement `fmt.GoStringer` (`GoString() string`) to control `%#v` output. This
is useful for types where the default Go-syntax representation is misleading
or too verbose:

```go
type Color struct{ R, G, B uint8 }

func (c Color) GoString() string {
    return fmt.Sprintf("Color(%#02x, %#02x, %#02x)", c.R, c.G, c.B)
}

// fmt.Sprintf("%#v", Color{255, 128, 0})
// → "Color(0xff, 0x80, 0x00)"   instead of  "main.Color{R:0xff, G:0x80, B:0x0}"
```

`GoString()` output should be valid Go syntax or close to it — it's meant for
debugging, not user-facing display.

---

## Custom Formatting with `fmt.Formatter`

For full control over all format verbs, implement `fmt.Formatter`
(`Format(f fmt.State, verb rune)`):

```go
type Point struct{ X, Y int }

func (p Point) Format(f fmt.State, verb rune) {
    switch verb {
    case 'v':
        if f.Flag('#') {
            // %#v — Go-syntax representation
            _, _ = fmt.Fprintf(f, "Point{X: %d, Y: %d}", p.X, p.Y)
            return
        }
        if f.Flag('+') {
            // %+v — verbose with field names
            _, _ = fmt.Fprintf(f, "X:%d Y:%d", p.X, p.Y)
            return
        }
        // %v — default
        _, _ = fmt.Fprintf(f, "(%d, %d)", p.X, p.Y)
    case 's':
        _, _ = fmt.Fprintf(f, "(%d, %d)", p.X, p.Y)
    case 'q':
        _, _ = fmt.Fprintf(f, `"(%d, %d)"`, p.X, p.Y)
    default:
        _, _ = fmt.Fprintf(f, "%%!%c(Point=%d,%d)", verb, p.X, p.Y)
    }
}
```

### `fmt.State` Methods

| Method | Returns |
|--------|---------|
| `Flag(c int) bool` | Whether flag (`+`, `-`, `#`, `0`, ` `) is set |
| `Width() (int, bool)` | Width value and whether it was specified |
| `Precision() (int, bool)` | Precision value and whether it was specified |
| `Write(b []byte) (int, error)` | Writes output bytes |

Use `fmt.Formatter` only if `String()` cannot express the required output.
Examples include different forms for `%v`, `%+v` and `%#v`, or support for
width and precision flags.

---

## The Infinite Recursion Trap

**Calling `fmt.Sprintf` on the receiver inside `String()` with a verb that
calls `String()` — `%v`, `%s`, `%q`, `%x`, `%X` — causes infinite recursion:**

```go
type MyString string

// BUG: infinite recursion — Sprintf calls String(), which calls Sprintf...
func (m MyString) String() string {
    return fmt.Sprintf("MyString: %s", m)  // CRASH: stack overflow
}
```

The fix — convert the receiver to its underlying type to break the method set:

```go
func (m MyString) String() string {
    return fmt.Sprintf("MyString: %s", string(m))  // Safe: string has no String()
}
```

This trap also applies to:
- Types whose underlying type is a string, []byte, or another Stringer
- Any `String()` method that formats `self` using one of those verbs
- `GoString()` methods that format `self` using `%#v`

```go
type IPAddr [4]byte

// Safe: the arguments are bytes, not the IPAddr receiver.
func (ip IPAddr) String() string {
    return fmt.Sprintf("%v.%v.%v.%v", ip[0], ip[1], ip[2], ip[3])
}
```

**Rule of thumb**: inside `String()`, never pass the receiver (or the receiver
directly re-typed as its own type) to `%v`, `%s`, `%q`, `%x`, or `%X`. Convert
to the underlying primitive type first. `go vet` reports the call:
`fmt.Sprintf format %s with arg m causes recursive (pkg.MyString).String method call`.

---
