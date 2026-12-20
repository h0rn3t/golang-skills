# Style Principles Reference

> Sources: source/google-go-styleguide/guide.md (Style principles)
> Authority: advisory
> Last verified: 2026-09-10

## 1. Clarity

Make the purpose of the code and the reasons for each decision clear.

## 2. Simplicity

Choose the simplest implementation that meets the requirements.

### Least Mechanism

Use the first suitable option in this order.

1. Core language constructs (channel, slice, map, loop, struct)
2. Standard library (HTTP client, template engine)
3. Third-party library — only when (1) and (2) don't suffice

## 3. Concision

Use familiar idioms. Draw attention to an unusual condition.

```go
// Good: Common idiom, high signal
if err := doSomething(); err != nil {
    return err
}

// Good: Signal boost for unusual case
if err := doSomething(); err == nil { // if NO error
    // ...
}
```

## 4. Maintainability

Make the next change easy to understand and review.

## 5. Consistency

When two choices satisfy the preceding principles equally, use the local
convention. Give package conventions priority. Never override documented style rules for consistency.
Use the [current Go form](../SKILL.md#write-current-go) for the module's
`go` directive even beside older code (project policy, 2026-09-13).
