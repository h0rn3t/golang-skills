# Godoc Formatting Reference

> Sources: https://go.dev/doc/comment (doc comment syntax)
> Authority: normative
> Last verified: 2026-10-01

## Godoc Formatting

Use the [doc comment syntax](https://go.dev/doc/comment) that `go doc`
and pkg.go.dev render. Run `gofmt` to normalize the comments.

**Paragraphs** — separate with a blank `//` line:

```go
// LoadConfig reads a configuration out of the named file.
//
// See [ParseConfig] for the file format.
```

**Headings** — a line that starts with `# `, alone in its paragraph:

```go
// # Using headings
//
// A heading gets an anchor on pkg.go.dev; keep it short, no trailing period.
```

**Lists** — Indent each item. Start it with `-`, `*` or `1.`.
Separate the next paragraph with a blank `//` line. The formatter normalizes
markers and indentation and inserts the blank line.

```go
// LoadConfig treats these keys specially:
//   - "import" makes this configuration inherit from the named file.
//   - "env" is populated with the process environment.
```

**Code blocks** — indent by one tab (or two spaces) after a blank line:

```go
// Update runs the function in an atomic transaction:
//
//	if err := db.Update(func(s *State) { s.Foo = bar }); err != nil {
//		return err
//	}
```

**Doc links** — `[Name]`, `[Type.Method]`, or `[pkg.Name]` render as links to
the symbol; `[text]: URL` at the end of the comment defines a named link.
Bare URLs are linked automatically:

```go
// Process returns [ErrNotFound] if the input references a missing item.
// See [io.Writer] and the [design note].
//
// [design note]: https://example.com/design
```

Check old comments after formatting. A single capitalized line without
final punctuation between blank `//` lines still renders as a heading.
`gofmt` rewrites it to `// # Heading`. Add markers to indented lists.
Without markers, Godoc displays the list as code.

---

## Signal Boosting

A comment inside a function that flags an easily-missed form, such as
`err == nil` where `!= nil` is usual, is an internal comment:
[go-style-core PRINCIPLES.md](../../go-style-core/references/PRINCIPLES.md#3-concision)
owns it.

---

## Documentation Preview

> **Advisory**: Preview documentation before and during code review.

```bash
go doc -all .    # terminal rendering
go doc -http     # the pkg.go.dev view in a browser, pkgsite pinned by the toolchain
```

Both render the syntax above.
