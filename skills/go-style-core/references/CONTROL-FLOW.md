# Loops and Iterators

> Sources: Go specification, For statements; Effective Go, For; [COMPATIBILITY.md](COMPATIBILITY.md)
> Authority: normative
> Last verified: 2026-09-10

## Choose the Loop by Its Semantics

Use `for i := range n` for a simple count. Keep the original loop when
the bound changes during iteration. Preview changes with scoped `go fix -diff`.

## Range Details That Affect Behavior

- Slice range values are copies. Use indices when changing the original elements.
- Map iteration order is unspecified. Sort keys explicitly when order is part
  of the result contract.
- String range produces a byte offset and a rune, not a byte value.
- A loop declaration creates a variable per iteration. Assignment to an
  existing variable reuses it. In the second case, keep a copy if a closure
  needs the value for that iteration.

## Iterator Functions

For a collection naturally consumed once, consider `iter.Seq[T]` or
`iter.Seq2[K, V]` instead of materializing a temporary slice.
Use slice results when callers need indexing, reuse, or an existing API contract.

```go
func (l *List[T]) All() iter.Seq[T] {
    return func(yield func(T) bool) {
        for n := l.head; n != nil; n = n.next {
            if !yield(n.val) {
                return
            }
        }
    }
}
```

Stop as soon as `yield` returns false. Never call it again.
Use `All` for the full collection. Use `Keys` and `Values` for specific views.
Use `iter.Pull` for explicit next/stop control, such as lockstep traversal.
If consumption ends early, call its stop function. Ordinary range needs no stop call.

## Conditional Scope and Exit Targets

In a switch nested inside a loop, an unlabeled `break` exits the switch.
Read [SWITCH-PATTERNS.md](SWITCH-PATTERNS.md) for labeled exits and fallthrough.
