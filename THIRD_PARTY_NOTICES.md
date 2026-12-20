# Third-Party Notices

This repository is Apache-2.0 for project-authored skills, scripts, docs,
assets, and evals. The `source/` directory contains bundled upstream source
snapshots that retain their upstream licenses. Each source file also includes an
inline provenance header with source URL, license, and copyright.

## Bundled Source Snapshots

| Path | Upstream project | Snapshot source | License | Copyright |
|------|------------------|-----------------|---------|-----------|
| `source/google-go-styleguide/guide.md` | Google Go Style Guide | `https://github.com/google/styleguide/blob/cc72fb0f41906a53d8dbf7cd0097aa8aea5e584b/go/guide.md` | CC-BY 3.0 | Google LLC |
| `source/google-go-styleguide/decisions.md` | Google Go Style Guide | `https://github.com/google/styleguide/blob/cc72fb0f41906a53d8dbf7cd0097aa8aea5e584b/go/decisions.md` | CC-BY 3.0 | Google LLC |
| `source/google-go-styleguide/best-practices.md` | Google Go Style Guide | `https://github.com/google/styleguide/blob/cc72fb0f41906a53d8dbf7cd0097aa8aea5e584b/go/best-practices.md` | CC-BY 3.0 | Google LLC |
| `source/effective-go/effective_go.html` | Go website, Effective Go | `https://github.com/golang/website/blob/b81d4dff74797e7ace4b63097cf5b38fa8388019/_content/doc/effective_go.html` | BSD 3-Clause | The Go Authors |
| `source/golang-wiki/CodeReviewComments.md` | Go Wiki, CodeReviewComments | `https://github.com/golang/wiki/blob/09ea82f9c67d4ced287d5e60dea11ddeda821bd3/CodeReviewComments.md` | BSD 3-Clause | The Go Authors |
| `source/uber-go-style/style.md` | Uber Go Style Guide | `https://github.com/uber-go/guide/blob/e2c8a0ed5723473c68e4deb28361bdc605ba8e98/style.md` | Apache-2.0 | Uber Technologies, Inc. |

Snapshot dates are not recorded separately in this repository. The immutable
commit IDs in the snapshot URLs are the source-of-truth provenance markers.

## Attribution

The Google Go Style Guide files are licensed under Creative Commons Attribution
3.0 and are attributed to Google LLC.

The Effective Go and Go Wiki CodeReviewComments snapshots are from the Go
project and are attributed to The Go Authors under the BSD 3-Clause license.

The Uber Go Style Guide snapshot is attributed to Uber Technologies, Inc. under
the Apache License, Version 2.0.

## Derived Guidance

No files from the projects below are bundled in this repository. They are
recorded because guidance in this repository was written after reviewing them
and follows their selection of topics closely enough to warrant attribution.

| This repository | Upstream project | License | Copyright | What was drawn from it |
|---|---|---|---|---|
| `skills/go-code-refactor/references/CATALOG.md`, `SAFETY-NET.md`, `MECHANICAL.md`, `STRUCTURAL.md`, `MODERNIZATION.md`; the "When Not to Refactor" and "Risk Tiers" sections of `skills/go-code-refactor/SKILL.md`; the safety, observability, benchmark, dependency, CI, and routing additions in `go-defensive`, `go-logging`, `go-performance`, `go-packages`, `go-linting`, `go-testing`, and `go-code` | [samber/cc-skills-golang](https://github.com/samber/cc-skills-golang) `golang-refactoring`, `golang-design-patterns`, `golang-modernize`, `golang-safety`, `golang-observability`, `golang-benchmark`, `golang-dependency-management`, `golang-continuous-integration`, `golang-how-to`, and `golang-gopls` skills | MIT | Samuel Berthe (`samber`) | Topic selection: the risk-tier split, coverage-adaptive safety net, bulk-rewrite tool ladder, type-alias gradual repair, import-cycle strategy order, the not-to-refactor gate, modernization priority ordering, the deprecated-API table, safety pitfall tables, the observability definition of done, benchmark discipline, tool-directive and CI checklists, and skill routing boundaries. Text is this repository's own. |

`skills/go-database/references/POSTGRESQL.md` draws its topic selection
(constraint semantics, indexes, staged migrations, and defaults) from
[timescale/pg-aiguide](https://github.com/timescale/pg-aiguide/tree/acf42427fed507b7bfe98c4039fbacf0c4a69b65/skills),
licensed under Apache-2.0, copyright 2025 Timescale, Inc., d/b/a Tiger Data.
The guidance is independently written and checked against the linked PostgreSQL
manual; no upstream files are bundled.

The Go 1.27 additions for promoted-field literals, retained substring copying,
and in-place map operations, and the write-time idiom card in
`skills/go-style-core/SKILL.md` (Current Go Idiom Card) — its selection of idioms, the
frequency order, and the caveats on `new`, `t.Context`, `b.Loop`, `cmp.Or`,
typed atomics, and `time.Tick` — were selected after reviewing
[JetBrains/go-modern-guidelines at `155dc7c`](https://github.com/JetBrains/go-modern-guidelines/tree/155dc7ca10da5e1f6c841503086957b1b37f5815),
licensed under Apache-2.0. The guidance and examples here are independently
written and verified against the Go documentation and toolchain; no upstream
files are bundled.

The test audit procedure and its R/F/C/D classification in
`skills/go-testing/references/TEST-AUDIT.md` and `TEST-AUDIT-CAMPAIGN.md`, and
the topic selection of `skills/go-documentation/references/RUNBOOK.md`,
`skills/go-packages/references/REPRODUCIBLE-BUILDS.md`, the network-to-local
section of `skills/go-code-refactor/references/ARCHITECTURE-BEHAVIOR.md`, the
service startup guidance in `go-context` and `go-defensive`, and the final
simplification step in `go-code` were selected after reviewing
[Djarvur/go-ultimate at `dd7d5c7`](https://github.com/Djarvur/go-ultimate/tree/dd7d5c774dd77d24c6cfd04624ffafcb62422ef4),
licensed under MIT, copyright 2026 Djarvur. Text is this repository's own;
no upstream files are bundled.

## Provenance Policy

When updating files under `source/`:

1. Keep an inline header in every source snapshot with `Source`, `License`, and
   `Copyright`.
2. Use immutable upstream URLs when possible, preferably URLs pinned to a commit.
3. Update this notices file in the same change as any source snapshot addition,
   removal, or provenance change.
4. Treat `source/` as reference material. Synthesized skill guidance should cite
   the relevant source path or official Go documentation when the source affects
   a rule.
5. Verify version-sensitive standard-library guidance against official Go docs
   or release notes before changing skill recommendations.
