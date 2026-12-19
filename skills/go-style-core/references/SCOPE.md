# Variable Scope and Declaration Patterns

> Sources: source/uber-go-style/style.md (Reduce Scope of Variables, Local Variable Declarations); source/google-go-styleguide/decisions.md (Declarations)
> Authority: advisory
> Last verified: 2026-09-10

## Top-Level Declarations

Group related `var`, `const` and `type` declarations in blocks.
Keep unrelated top-level declarations separate. Group adjacent local
declarations only if the group improves readability.
Follow [go-naming](../../go-naming/references/VARIABLES.md#unexported-globals)
for global names, including the `_` prefix.

Use `var` for top-level variables. Specify the type only if it differs
from the expression's type.

## Reducing Scope

### Redeclaration versus reassignment

Reuse an existing variable with `:=` only if all three conditions hold.

- The declaration is in the same block.
- At least one other non-blank variable is new.
- The reused variable keeps its type.

```go
info, err := os.Stat(name)
if err != nil {
    return err
}
data, err := os.ReadFile(name) // new data, same err
```

An inner block instead declares a new variable with that name. See
[SHADOWING.md](SHADOWING.md) before changing assignment across a block boundary.

### If-init pattern

Move declarations as close to usage as possible. Use if-init to limit scope.

### When NOT to reduce scope

Don't reduce scope if it forces deeper nesting or if you need the result after
the `if`.

### Scope constants to functions

Move constants into functions when only used there.

## Decision Tree: var vs :=

```
Is it top-level?
├── Yes → use var
└── No (local)
    ├── Assigning a value? → use :=
    ├── Intentional zero value? → use var
    └── Type differs from RHS? → use var with type
```
