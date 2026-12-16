# Refactor Report Template

Use only for [Apply](../SKILL.md#choose-the-mode).

Copy this structure for the final answer. Write it in the language the user is
writing in — the headings below are English placeholders, not fixed strings.
Keep the prose short: the table and the diff carry the information, and a
paragraph restating them is noise.

---

## Summary

One paragraph: what scope was covered, and what the code now reads like that it
did not before. No feature tour. End with the instrument the counter printed:
`net: -<N> physical, -<M> code` (and `-<K> deps` if any). `loc-diff` is a
signal, not a verdict: when it exits 1, name the declaration, layer, or
dependency that grew and why; unjustified growth is a finding. A number
nothing measured is not an instrument.

## Deleted

Dead code, unused parameters, redundant checks — lines removed and why each was
**provably** dead. Lead with this section: it is the part of the diff that
needed no design decision, and reviewers approve it at a glance.

## Changes

| Location | Before | After | Why |
|---|---|---|---|
| `file.go:120-160` | two copies of order validation | one shared validation helper | less code after counting the helper and its call sites |

One row per named transformation. Terse — the diff shows the detail.

## Architecture

Only when the smell was package-scale. A proposal uses the candidate card in
`references/ARCHITECTURE.md`: files, one-sentence problem, one-sentence
change, why not smaller, and strength (`Strong`, `Worth exploring`, or
`Speculative`). After a
move, also use the report contract in `references/ARCHITECTURE-CHECKS.md`:
observation with the measured edges, consequence, decision (keep the tree /
repair a seam / propose a move), why not smaller, what is preserved
(behavior, contracts, authorization, transaction boundaries), the changes
with what each line of growth buys, verification (`check-architecture.sh`
output, build scope, before/after findings), and exceptions or unexecuted
checks.

## Modernization

The `go` directive and toolchain version. What `go fix` did versus what you did
by hand. Which new APIs were adopted, and one clause each on why the swap is
behavior-identical. Anything from Tier 2 that needed a condition checked, and
what you checked.

## Behavior risk

Places where the refactor came close to changing semantics, and what keeps it
safe. Cross-reference the "Kept:" comments left in the code, so the reader can
find them without grepping.

## Verification

```
                 baseline    after
gofmt            pass        pass
build            pass        pass
vet              pass        pass
test             pass        pass   (42 tests, same names)
race             pass        pass
lint findings    17          4
diff             — empty —
```

Paste the real `verify-refactor.sh diff` result and explain material differences,
including new tests or resolved failures. An empty diff means matching records,
which may include failures; report baseline/after statuses and behavior covered
by the checks separately. **Report a skipped check as
skipped**, never as passed: if `golangci-lint` was not installed or a
build-tagged file could not be compiled here, say so on its own line.

Paste the `loc-diff` block as printed: both starting counts, both final counts,
and its exit status. A count taken after the first edit is not a starting
count, and a number the counter did not print is not a count.

## Findings — not applied

Bugs, races, ignored errors, Tier 3 modernizations, and a rejected
architecture candidate whose reason a later review would need. One line of
rationale each, with a location. These were deliberately left out of the
diff because fixing them would have changed behavior, or because the user
rejected the move; the user decides what happens next. "Not now" is not an
entry.

| Location | Finding | Why it was not fixed here |
|---|---|---|
| `store.go:88` | `err` discarded with no justifying comment | adding a check changes control flow |
| `api.go:31` | `omitempty` → `omitzero` would read better | changes the JSON on the wire |
