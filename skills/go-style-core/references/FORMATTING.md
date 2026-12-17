# Formatting Reference

> Sources: source/effective-go/effective_go.html (Formatting); source/google-go-styleguide/guide.md (Formatting, Line length); source/uber-go-style/style.md (Line Length)
> Authority: advisory; gofmt conformance is normative
> Last verified: 2026-09-10

## gofmt is Required

All Go source files **must** conform to `gofmt` output. No exceptions.

## Line Length

Apply repository limits first. Go has no fixed line length limit.
Uber suggests a soft limit of 99 characters.

- Try to simplify a long expression before wrapping it.
- Avoid breaks just before indentation changes in declarations and conditions.
- Keep long strings such as URLs intact.
- Follow [go-functions](../../go-functions/SKILL.md#function-signatures) for signatures and arguments.
- Leave the line long if you cannot shorten it further without losing clarity.

## Semicolons and Local Consistency

Go inserts semicolons at specified line endings. Keep an opening control-block
brace with its statement; let `gofmt` handle layout. Explicit semicolons are
normally needed only to separate if/switch initializers or for clauses.
