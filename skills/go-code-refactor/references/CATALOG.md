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
- **In Go**. No single action changes a signature at every call site.
  1. Write the new function beside the old one.
  2. Replace the old body with one call to the new function.
  3. Mark the old function `//go:fix inline` so `go fix` rewrites its callers.
     If the body cannot express the change, use the `eg` template in
     [MECHANICAL.md](MECHANICAL.md).
  4. Verify the change. Check for remaining calls to the old function.
  5. Delete the old function only when no callers remain.
- **Tool**:

```bash
go fix -inline ./...         # the old function marked //go:fix inline
eg -t template.go -w ./...   # a migration the old body cannot express
```

- **Risk**. One parameter and a few call sites pose medium risk.
  The risk is high if no single action updates all affected callers across a large codebase.
  If the signature is exported, report the API change in Findings. Leave it out of the diff (PLAYBOOK §3).

## Introduce parameter object

- **In Go**. Create the struct manually. Change the signature as described above.
  No tool performs both steps.
- **Risk**. The risk is medium. Use [go-functions](../../go-functions/SKILL.md) to decide whether the struct should configure construction.

## Move function, field, or type

- **Across packages**. No tool moves a symbol across packages.
  Follow the gradual type-alias migration in [STRUCTURAL.md](STRUCTURAL.md). The risk is high.
- **Within a package**. A file split usually preserves caller behavior and has low risk.
  Check two exceptions before you move a declaration.
  - File name order can affect when `init()` or a package-level initializer runs. Check for side effects.
  - A file name can restrict builds. Suffixes such as `_test`, `_windows`, and `_arm` can exclude the declaration.

## Split or merge a package

- **In Go**: package boundaries encode API and ownership decisions that tools
  cannot infer. Move the declarations manually in either direction. If the move
  creates a cycle, first try to break it with a consumer-side interface
  ([STRUCTURAL.md](STRUCTURAL.md)).
- **Risk**: high. Target layout belongs to
  [go-packages](../../go-packages/SKILL.md).

## Replace repeated switch with polymorphism

- **Smell**: the **same** switch over a type tag or state value recurs at several
  call sites. Each new case requires the same change at every site.
- **In Go**: an interface with one method per varying behavior, one implementing
  type per case, and callers invoking the method instead of switching.
- **Risk**: medium — and this is the entry most often reached for too early. One
  switch in one place is not this smell. PLAYBOOK §8 lists the interface added
  for a single implementation as an anti-pattern. The ladder in
  [LADDER.md](LADDER.md) outranks this entry. The honest
  form of the trigger is three or more existing sites, today, that must change
  together. Anticipated future cases are not sites.

A table of data usually beats both shapes. If only values differ, use a map or slice
of structs. Examples include a rate, a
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

- **Sprout**. Write a new function for the new behavior. Test it fully.
  Call it from the one site that needs it. Leave the original function unchanged.
- **Wrap**. Rename the original method from `Save` to `saveInternal`.
  Add a new `Save` method. Call `saveInternal` inside it and add the new behavior around that call.
- **Risk**. Both changes have low risk. See [SAFETY-NET.md](SAFETY-NET.md) for when coverage favors these changes over an in-place edit.

## Replace temp with query

- **Smell**. A local variable stores an expression once, but callers read it several times.
  Its name suggests an input even though the code derives the value.
- **In Go**. Use a small unexported function only if the expression is pure, stable, and cheap.
  Each call evaluates the expression again. Keep the variable if evaluation depends on time, randomness, I/O, counters, or mutable state.
  Also keep it if allocation identity matters or the computation is expensive.
- **Risk**. The change has low risk only under these conditions. You can reverse it at any time.

---

## Smell to transform

| Smell | Transform |
|---|---|
| Mixed abstraction levels | Extract meaningful operations (PLAYBOOK §2); length alone is not a reason |
| The same switch repeated at several sites | Data table first, polymorphism second |
