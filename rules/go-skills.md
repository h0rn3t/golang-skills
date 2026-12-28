---
description: Route Go tasks through the installed golang-skills pack
trigger: always_on
---

For Go work, including changes limited to `go.mod`, `go.sum` or `go.work`,
select the entry skill by intent before editing or reviewing:

1. Load `go-code` to write or fix Go, `go-code-refactor` for a refactor that
   preserves behavior, or `go-code-review` for a review.
2. For documented local bodies use the complete embedded rules in go-code.
   For other edits or uncertain scope, load `go-style-core` in full.
3. Follow the router's conditions and load the matching owners together.
   For dependency resolution use `go-packages`. For unexplained slowness
   or failures start with `go-troubleshooting`. For a known bottleneck
   use `go-code` with `go-performance`.

Keep review and diagnosis read-only unless fixes are requested. Finish
the review or confirm the cause first, then route the edits by intent
and recheck the original findings or reproduction.

Use the installed skill entries to find their directories. Read each selected
`SKILL.md` whole, using the plugin-qualified name when the host provides one.
Name the skills loaded before the first edit. No hook enforces these loads.
If the task is not Go work, ignore this rule.
