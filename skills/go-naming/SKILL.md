---
name: go-naming
description: Use when naming Go packages, types, functions, methods, variables, constants, or receiver names, including new types and exported APIs. Package organization belongs to go-packages.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Naming Conventions

## Resource Routing

- `scripts/check-naming.sh` - Run when checking SCREAMING_SNAKE_CASE constants, `Get`-prefixed methods with no parameters, generic package names, or receivers named `this`/`self`.
- `scripts/check-naming-ast.go` - Implementation helper built and run by `check-naming.sh`; not run or read directly.
- `references/IDENTIFIERS.md` - Read for the conventions themselves — package, interface, receiver, constant, initialism, getter and type-suffix names — when a choice for an exported identifier or package-level symbol is in doubt.
- `references/REPETITION.md` - Read when names repeat package, receiver, type, or local context.
- `references/VARIABLES.md` - Read when choosing local variable names, receiver names, or loop identifiers.

## Core Principle

A name is read where it is used, never where it is declared: it does not
repeat the package, the receiver, or the surrounding context, and its length
grows with the distance between declaration and use. Go names are shorter
than in most languages. The reader knows the conventions — MixedCaps,
lowercase packages, `-er` interfaces, short consistent receivers, no `Get`
prefix, initialisms in one case — so this skill carries the decisions and
`references/` the rules. A package name is short, lowercase, and a single
word. Prefer singular package names. Preserve established layer directory
conventions where repository policy requires them.

---

## Error Names

> **Normative**: Sentinel errors are `ErrNotFound` when exported and
> `errNotFound` when not; error types end in `Error` (`NotFoundError`), never
> `ErrNotFoundError`. `errname` in the lint baseline enforces the `Err`/`err`
> prefix and the `Error` suffix; it accepts `ErrNotFoundError`, so a name with
> both is a review item.

---

## Where Review Sends Names Back

- **Repetition against context.** `widget.New()` not `widget.NewWidget()`;
  `p.Name()` not `p.ProjectName()`; in package `sqldb`, `Connection` not
  `DBConnection`. A generic package name — `util`, `common`, `helper`, and the
  rest of [the list](references/IDENTIFIERS.md#avoid-uninformative-names) — is
  a finding; name the package for what it provides (`httpauth`, `stringutil`).
  [REPETITION.md](references/REPETITION.md) has the cases.
- **`_` prefix on unexported globals** (Uber only; Google style does not use
  it): new code writes `defaultPort`, not `_defaultPort`, including new code
  with no neighbor to match. Only a package that already prefixes its globals
  keeps doing so ([VARIABLES.md](references/VARIABLES.md#unexported-globals)).
- **Type in the name.** `users` not `userSlice`, `name` not `nameString`;
  when functions differ only by type, the type goes at the end (`ParseInt`,
  `ParseInt64`).
- **A predeclared identifier as a name.** `error`, `string`, `len`, `cap`,
  `append`, `copy`, `new`, `make` as a variable, parameter, or type name
  compiles and hides the built-in for the rest of the scope (`predeclared` in
  the gate reports it); [SHADOWING.md](../go-style-core/references/SHADOWING.md) owns detection.

---

## Validation

> **Validation**: `bash <installed-skill-dir>/scripts/check-naming.sh`, run from the project, reports the four patterns its Resource Routing line names. Error names are `errname`'s, and revive `exported` reports a type or function whose name starts with the package's (`widget.WidgetThing`), both in the [go-linting](../go-linting/SKILL.md) gate; `widget.NewWidget` and the rest of the repetition above have no check. Run the script once at the end of the task, beside that gate, which does not run it.

## Related Skills

- [go-interfaces](../go-interfaces/SKILL.md): pointer versus value receivers; their names are [IDENTIFIERS.md](references/IDENTIFIERS.md#receiver-names)'s Receiver Names.
- [go-packages](../go-packages/SKILL.md): splitting packages, import collisions; package names are [IDENTIFIERS.md](references/IDENTIFIERS.md#package-names)'s Package Names.
- [go-style-core](../go-style-core/SKILL.md): shadowing of built-ins, clarity against concision; name length by scope is [VARIABLES.md](references/VARIABLES.md#length-proportional-to-scope).
