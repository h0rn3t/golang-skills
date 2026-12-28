# Moving Code Across Package Boundaries

> Sources: Go spec (package initialization, type identity); [Go 1.9 type alias proposal](https://go.googlesource.com/proposal/+/master/design/18130-type-alias.md); Go Modules Reference (semantic import versioning); `go doc` deprecation convention
> Authority: advisory — the mechanics; target layout belongs to `go-packages`
> Last verified: 2026-09-06

Move code in stages. Keep both old and new names usable while callers
migrate. Use [go-packages](../../go-packages/SKILL.md) to choose the destination.

---

## Contents

- [Breaking an import cycle](#breaking-an-import-cycle)
- [Moving a type: alias for gradual repair](#moving-a-type-alias-for-gradual-repair)
- [Changing an exported API](#changing-an-exported-api)
- [Common mistakes](#common-mistakes)

## Breaking an import cycle

Four fixes, in preference order:

| # | Strategy | Call-site cost | Best when |
|---|---|---|---|
| 1 | Consumer-side interface | None, anywhere | The consumer calls one or two methods on the producer's type |
| 2 | Extract the shared type to a leaf package | Import path changes on both sides | Both packages need the same *concrete type*, not just its behavior |
| 3 | `internal/` package | Import path changes for the shared code | The shared code must never become public API |
| 4 | Mediator package | A new package both sides delegate to | 1–3 do not fit the shape of the coupling |

**1 is the idiomatic first move and costs nothing at any call site.**
[go-interfaces](../../go-interfaces/SKILL.md) owns the shape of that interface.
**4** is a last resort — confirm a consumer-side interface cannot express the
relationship first; it usually can.

## Moving a type: alias for gradual repair

Use `type A = B` to preserve type identity while callers migrate.
Code using either name works without a wrapper or runtime cost.
Check the name separately. After a move, `%T`, `reflect.Type.String`,
`PkgPath` and the default `gob.Register` name can reflect `newpkg.NewName`.

Before moving the type, search for `%T`, `reflect.TypeOf` and `gob.Register`.
If a persisted or peer-decoded gob stream depends on the old name, preserve
its exact registration form.

- For a value, use `gob.RegisterName("<old import path>.OldName", newpkg.NewName{})`.
- For a pointer, use `gob.RegisterName("*oldpkg.OldName", &newpkg.NewName{})`.
  Gob uses the package name for pointers. Using the import path breaks decoding.

```go
// Step 1 — the new home carries the real definition.
package newpkg

type NewName struct {
	// real fields
}
```

```go
// Step 2 — the old home keeps the name working, and says it is going away.
package oldpkg

// OldName is the former name of [newpkg.NewName].
//
// Deprecated: use newpkg.NewName instead.
type OldName = newpkg.NewName
```

3. Migrate callers to the new import path incrementally — one commit, one
   package at a time. Both names stay valid and interchangeable throughout, so
   there is no window where some callers are broken and others are fixed.
4. Delete the alias once nothing references the old name.

Aliases take type parameters, so the recipe is unchanged for a generic type. A moved function can keep its old API through a thin forwarding function.
There is no cross-package alias for a mutable variable: `var Old = newpkg.New`
copies the current value, so later assignments diverge. Keep one storage owner
and expose accessors, or treat the move as a breaking API migration.

> **Normative**: The `=` is the whole mechanism. `type OldName NewName` without
> it declares a distinct type, and every existing value of the old type stops
> assigning to the new one — precisely the break the alias exists to avoid.

## Changing an exported API

- **Deprecate before deleting.** A `Deprecated:` paragraph after the doc
  comment's summary line
  ([go-documentation](../../go-documentation/references/CONVENTIONS.md#deprecation-notices))
  is recognized by tooling and editors and shows up at every call site. Deleting an
  exported identifier outright breaks every downstream module at its next build
  with no warning beforehand.
- **Check compatibility before adding to an API.** A new top-level function
  or type is usually compatible. Check [go-functions](../../go-functions/SKILL.md#changing-an-exported-api)
  for additions that break importers. From v1 onward, release breaking
  changes in a new major version. Add `/vN` to the module path and to each
  caller's import path. This allows v1 and v2 in the same build.

For a behavior-preserving refactor, list proposed export changes as findings
(PLAYBOOK section 3). Apply them only if the user requested them.

## Common mistakes

| Mistake | Fix | Why |
|---|---|---|
| Breaking a cycle by moving the producer's concrete type into the consumer | Declare the interface in the consumer, leave the type where it is | Moving the type usually relocates the cycle to whatever else that type depends on |
| Splitting a god struct by moving fields without the mutex that guards them, or the mutex without its fields | Move the state, its lock, and the methods that touch it in one step; keep the fields unexported behind the new constructor | A field separated from its lock compiles cleanly and races; `-race` sees it only when a test drives both sides |
| Renaming a struct field during the move | Leave the field name alone, or list it as a finding | A field without a tag name takes its wire key from the Go name, so the rename changes the format and the build stays clean. A named tag keeps the key |
