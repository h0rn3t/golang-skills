# Catalog: Smell, Transform, Tool, Risk

> Sources: Fowler, *Refactoring* (2nd ed.); Feathers, *Working Effectively with Legacy Code*; `go tool fix help inline`; golang/go#20744
> Authority: advisory — the transform inventory; behavior rules stay in SKILL.md
> Last verified: 2026-10-01

Use [PLAYBOOK.md](PLAYBOOK.md) to delete, flatten, extract, rename or name
magic values. Use this catalog for changes across functions, types or packages.
Apply the [restraint ladder](LADDER.md) first. Check the
[risk tier](../SKILL.md#risk-tiers) before each move. Justify any new type
or layer in the report.

---

## Contents

- [Inline function](#inline-function)
- [Change function declaration](#change-function-declaration)
- [Introduce parameter object](#introduce-parameter-object)
- [Move function, field, or type](#move-function-field-or-type)
- [Split or merge a package](#split-or-merge-a-package)
- [Replace repeated switch with polymorphism](#replace-repeated-switch-with-polymorphism)
- [Hide delegate and remove middle man](#hide-delegate-and-remove-middle-man)
- [Sprout and wrap](#sprout-and-wrap)
- [Replace temp with query](#replace-temp-with-query)
- [Smell to transform](#smell-to-transform)

## Inline function

- **Candidate** — A one-line forwarding function or an indirection with
  no behavior of its own.
- **Preview** — Mark the function `//go:fix inline`. Run
  `go fix -inline -diff ./...`. Apply with `go fix -inline ./...`.
- **Inspect** — Check remaining calls in this package and other packages.
  To preserve evaluation order, `go fix` can skip calls that require
  `var params = args` (off by default) or a function literal (a body with
  `defer`). It also skips interface methods, function values and calls from
  the function's own test (`TestF` keeps calling `F`).
- **Finish** — Inline remaining calls manually. First bind each argument
  with side effects to a local, as for `next()` in `Old(next(), 2)`.
  Delete the function only when no calls remain.
- **Risk** — Low for automatic inlining. Medium for manual inlining.

## Change function declaration

- **Smell**: a parameter list that outgrew what the function needs, or one
  parameter that stopped being relevant to its job.
- **In Go**: no single action changes a signature at every call site. Write the new function beside the old one. Replace the old body with a single call
  to the new function. Mark the old function `//go:fix inline` so `go fix`
  rewrites its callers. If the body cannot express the change, use the `eg`
  template in [MECHANICAL.md](MECHANICAL.md). Verify the change. Delete the old
  function only when no callers remain.
  That keeps a wide signature change mechanical and reviewable rather than
  scattered by hand.
- **Tool**:

```bash
go fix -inline ./...         # the old function marked //go:fix inline
eg -t template.go -w ./...   # a migration the old body cannot express
```

- **Risk**: medium for one parameter and a handful of call sites; high when the
  signature moves across many callers with no one-shot action. An **exported**
  signature is an API change — findings list, not the diff (PLAYBOOK §3).

## Introduce parameter object

- **In Go**: no tool performs it — a manual struct plus the signature change
  above.
- **Risk**: medium. Whether the struct should instead configure construction is
  [go-functions](../../go-functions/SKILL.md)'s call, not this file's.

## Move function, field, or type

- **In Go**: no tool moves a symbol across a package boundary. Use the
  type-alias gradual repair sequence in [STRUCTURAL.md](STRUCTURAL.md). Moving
  declarations into another file *inside the same package* changes nothing a
  caller sees and is often enough on its own, with two exceptions. Files
  initialize in name order, so an `init()` or a package-level `var` whose
  initializer has a side effect runs earlier or later after the move. And the
  new file's name can be a build constraint: one ending in `_test`,
  `_windows`, or `_arm` leaves the declaration out of some builds.
- **Risk**: high across packages; low for a same-package file split.

## Split or merge a package

- **In Go**: package boundaries encode API and ownership decisions that tools
  cannot infer. Move the declarations manually in either direction. If the move
  creates a cycle, first try to break it with a consumer-side interface
  ([STRUCTURAL.md](STRUCTURAL.md))
- **Risk**: high. Target layout belongs to
  [go-packages](../../go-packages/SKILL.md).

## Replace repeated switch with polymorphism

- **Smell**: the **same** switch over a type tag or state value recurs at several
  call sites. Each new case requires the same change at every site.
- **In Go**: an interface with one method per varying behavior, one implementing
  type per case, and callers invoking the method instead of switching.
- **Risk**: medium — and this is the entry most often reached for too early. One switch in one place is not this smell. PLAYBOOK §8 lists the interface added
  for a single implementation as an anti-pattern. The ladder in
  [LADDER.md](LADDER.md) outranks this entry. The honest
  form of the trigger is three or more existing sites, today, that must change
  together. Anticipated future cases are not sites.

A table of data usually beats both shapes. If only values differ, use a map or slice of structs. Examples include a rate, a
prefix, or a format string. This removes repeated switches without adding an
interface or a named type.
[Remove Duplication to the End](../SKILL.md#remove-duplication-to-the-end)
owns that fold and says when it is finished.

## Hide delegate and remove middle man

- **In Go**: embedding is the usual mechanism for hiding a delegate — it
  promotes the delegate's methods onto the outer type.
- **Tool**: manual for the embedding decision; `//go:fix inline` on the
  pass-through and `go fix -inline ./...` mechanize the removal once callers
  are ready.
- **Risk**: low to medium. Embedding has costs of its own —
  [go-interfaces](../../go-interfaces/SKILL.md) owns that call.

## Sprout and wrap

- **In Go**:
  - **Sprout** — write the new behavior as a new, fully tested function and call
    it from the one site that needs it. The old code is untouched.
  - **Wrap** — rename the original (`Save` → `saveInternal`), then add a method
    with the old name that calls it and adds the new behavior around it.
- **Risk**: low by construction — that is the point.
  [SAFETY-NET.md](SAFETY-NET.md) says when coverage makes this the right move
  instead of an in-place edit.

## Replace temp with query

- **Smell**: a local assigned once from an expression and read several times
  later, where the name reads like an input rather than a derived value.
- **In Go**: only replace it with a small unexported function when the expression
  is pure, stable, and cheap. Each read becomes a fresh evaluation, so time,
  randomness, I/O, counters, mutable state, allocation identity, and expensive
  computation must keep the temp's evaluate-once semantics.
- **Risk**: low only under that guard, and reversible at any time.

---

## Smell to transform

| Smell | Transform |
|---|---|
| Mixed abstraction levels | Extract meaningful operations (PLAYBOOK §2); length alone is not a reason |
| The same switch repeated at several sites | Data table first, polymorphism second |
