# Read for new implementations and stub bodies only

> Sources: project workflow, Go 1.27 standard library and linked owner guidance.
> Authority: project policy for examples and workflow.
> Last verified: 2026-12-12

## Contents

- [Contract Table](#contract-table)
- [Plain Code](#plain-code)
- [Delete Pass](#delete-pass)
- [Declaration Budget](#declaration-budget)
- [Business Rules](#business-rules)

### Contract Table

Write package tests first. Cover each clause and prohibited effect, including
ordering, nil, empty, invalid inputs, error identity and promised text.
Correct expectations only against the contract. For complex cases use
[go-testing](../../go-testing/SKILL.md#what-earns-a-test).
Test ordinary and exceptional library behavior (POST and HEAD on each GET path).
For [PATCH](../../go-http/SKILL.md#partial-updates) verify omitted fields retain
stored values, explicit empty and null follow the contract and rejection causes no write.
Decode an empty array into a fresh nil slice. Require no error and
`got != nil && len(got) == 0`. Compare bytes only for fixed representations.

### Plain Code

Follow documented order. Keep effects visible. Name results that clarify decisions.

### Delete Pass

After tests pass, remove redundant paths and wrappers. Rerun the cases.

### Declaration Budget

Start at zero beyond required declarations. Count production package additions
and named noncapturing closures. Keep only two uses, an external need, a
distinct algorithm or a different abstraction level. Report count and callers.
For additions read [detailed rules](NEW-CODE-EXAMPLES.md#declaration-budget).

### Business Rules

For value objects or state transitions read [domain invariants](NEW-CODE-EXAMPLES.md#domain-invariants).
For dependent decisions follow [business rules](NEW-CODE-EXAMPLES.md#business-rules).
