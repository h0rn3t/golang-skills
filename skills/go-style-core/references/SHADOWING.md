# Variable Shadowing

> Sources: https://go.dev/ref/spec#Declarations_and_scope; golang.org/x/tools/go/analysis/passes/shadow
> Authority: normative
> Last verified: 2026-09-10

> **Normative**: Be aware that `:=` in inner scopes creates a new variable that shadows the outer one.

### The Trap

```go
// Bug: err in the inner scope shadows the outer err
var err error
if condition {
    val, err := someFunc()  // new err — outer err stays nil
    if err == nil {
        use(val)
    }
}
return err  // always nil!
```

### Fix: Declare Before the Block

When a value must outlive the block, declare it before the block and assign
it with `=`.

### Detection

Name each variable for its role. Avoid hiding predeclared names such as
`error`, `string`, `len`, `new`, `make` and `any`.

Check outer variables with the optional shadow analyzer or the repository's
lint checks. Plain `go vet` does not generally detect shadowing.

With the `shadow` analyzer installed, invoke it via `go vet`:

```bash
go vet -vettool=$(which shadow) ./...
```

Or add `govet` with shadow check enabled in `.golangci.yml`.
