---
name: go-naming
description: Use when naming Go packages, types, functions, methods, variables, constants, or receiver names, including new types and exported APIs. Package organization belongs to go-packages.
allowed-tools: Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)
---

# Go Naming Conventions

## Resource Routing

- `scripts/check-naming.sh` - Run when checking SCREAMING_SNAKE_CASE constants, `Get`-prefixed methods with no parameters, generic package names, or receivers named `this`/`self`.
- `scripts/check-naming-ast.go` - Implementation helper built and run by `check-naming.sh`; not run or read directly.
- `references/IDENTIFIERS.md` - Read when unsure about an exported identifier or package-level symbol. Covers packages, interfaces, receivers, constants, initialisms, getters and type suffixes.
- `references/REPETITION.md` - Read when names repeat package, receiver, type, or local context.
- `references/VARIABLES.md` - Read when choosing local variable names, receiver names, or loop identifiers.

## Core Principle

Read a name at the call site. Omit information the package, receiver or
surrounding code already provides. Use longer names as the distance from
declaration to use increases.

- Use MixedCaps. Keep each initialism in one case.
- Use short, consistent receiver names. Follow the `-er` convention for
  one-method interfaces. Omit `Get` on getters.
- Use one short lowercase word for a package. Prefer singular names.
  In a layered tree, use `handlers`, `services`, `repositories` and `models`
  unless the repository already uses other names.

---

## Error Names

- Prefix exported sentinels with `Err` (`ErrNotFound`). Use `err` for unexported ones (`errNotFound`).
- End error type names in `Error`, as in `NotFoundError`.
- Never combine both, as in `ErrNotFoundError`. Report such a name in review. The `errname`
  linter checks prefixes and suffixes but accepts that combination.

---

## Where Review Sends Names Back

- **Repeated context.** Shorten `widget.NewWidget()` to `widget.New()`,
  `p.ProjectName()` to `p.Name()` and `sqldb.DBConnection` to `sqldb.Connection`.
  See [REPETITION.md](references/REPETITION.md).
- **Generic packages.** Flag `util`, `common`, `helper` and other
  [uninformative names](references/IDENTIFIERS.md#avoid-uninformative-names).
  Name the package for what it provides, such as `httpauth` or `stringutil`.
- **Unexported globals.** Use `defaultPort` in new code. Use Uber's
  `_defaultPort` convention only in a package that already uses it.
  See [VARIABLES.md](references/VARIABLES.md#unexported-globals).
- **Redundant types.** Shorten `userSlice` to `users` and `nameString` to
  `name`. If functions differ only by type, put the type last (`ParseInt`, `ParseInt64`).
- **Hidden built-ins.** Check variable, parameter and type names for `error`,
  `string`, `len`, `cap`, `append`, `copy`, `new` and `make`. These names
  hide the built-in for the rest of the scope. The gate uses `predeclared`.
  See [SHADOWING.md](../go-style-core/references/SHADOWING.md).

---

## Validation

Run `bash <installed-skill-dir>/scripts/check-naming.sh` once from the project
at the end of the task. It checks the four patterns in Resource Routing.
Run it separately from the [go-linting](../go-linting/SKILL.md) gate.

The gate uses `errname` for errors and revive `exported` for names prefixed
with the package name (`widget.WidgetThing`). Check other repetition such
as `widget.NewWidget` manually.

## Related Skills

- [go-code-refactor](../go-code-refactor/references/CATALOG.md#rename-a-symbol): read before you rename a symbol with uses outside one function.
- [go-interfaces](../go-interfaces/SKILL.md): pointer versus value receivers; their names are [IDENTIFIERS.md](references/IDENTIFIERS.md#receiver-names)'s Receiver Names.
- [go-packages](../go-packages/SKILL.md): splitting packages, import collisions; package names are [IDENTIFIERS.md](references/IDENTIFIERS.md#package-names)'s Package Names.
- [go-style-core](../go-style-core/SKILL.md): shadowing of built-ins, clarity against concision; name length by scope is [VARIABLES.md](references/VARIABLES.md#length-proportional-to-scope).
