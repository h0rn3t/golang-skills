# Switch Patterns

> Sources: https://go.dev/ref/spec#Switch_statements; source/effective-go/effective_go.html (Switch)
> Authority: normative
> Last verified: 2026-10-01

## No Automatic Fallthrough

Each Go `switch` case ends with an implicit break. Use `fallthrough` only
if the next case body must run.

## Expression-less Switch

A `switch` with no expression switches on `true`. Use it for clean if-else-if
chains when comparing a single variable against multiple conditions.

## Break with Labels

Inside a `switch` nested in a `for` loop, a plain `break` exits the switch.
To exit the loop from a case, use a labeled break.

```go
Loop:
    for _, v := range items {
        switch v.Type {
        case "done":
            break Loop
        }
    }
```

## Type Switches

Type switches (`switch v := x.(type)`) belong to go-interfaces, with
[type assertions](../../go-interfaces/SKILL.md#type-assertions-comma-ok-idiom).
