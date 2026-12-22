---
description: Select the installed Go skills for implementation, diagnosis and review
applyTo: "**"
---

For Go work, including changes to `go.mod`, `go.sum` or `go.work`, load the
installed skill that matches the request before editing or reviewing.

- To write or fix Go, use `go-code`.
- To refactor while preserving behavior, use `go-code-refactor`.
- To review, use `go-code-review`.
- To diagnose unexplained failures or slowness, start with `go-troubleshooting`.

Keep review and diagnosis read-only unless the user requests fixes.
Read the selected SKILL.md in full and follow its rules for loading
`go-style-core` and topic skills. Use the installed skill directories to
resolve references and scripts. Name the skills loaded before the first edit.
Run the required checks explicitly. This plugin has no automatic edit hooks.
