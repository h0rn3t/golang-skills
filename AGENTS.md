# Repository guidelines

This repository packages Go skills for coding agents. The root has no `go.mod`.
Run the structural tests in `evals/` and the hook helper tests in `hooks/helper/`.

## Check a change

Put Go 1.27, `gofmt` and `golangci-lint` on `PATH`. CI uses `golangci-lint` v2.16.0.
Without it, `TestScriptFunctional/SetupLintDryRun` fails.
The `TestRename*` tests need `gopls`. CI uses v0.25.0. Without it, they skip locally.

While you edit, run the test that covers your change. For example, run
`(cd evals && go test -count=1 -run 'TestSkillArchitecture' .)` from the root.

Before you open a pull request, run these checks from the root.

```bash
(cd evals && go test -count=1 -race -shuffle=on ./...)
(cd hooks/helper && go test -count=1 -race -shuffle=on ./...)
(for script in hooks/*.sh; do bash -n "$script" || exit 1; done)
golangci-lint config verify --config skills/go-linting/assets/golangci.yml
```

The structural suite checks frontmatter in `TestStructure`. It also compiles
Go examples, runs scripts and tests the hooks in scripted sessions.

Model runs cost tokens. Run them only on request. For commands and comparisons,
see [Model evaluations](docs/MAINTAINER_GUIDE.md#model-evaluations).
Keep reports, traces and scratch directories outside the repository.

## Edit skills

- Keep each `SKILL.md` in `skills/go-*/` with its `references/`, `scripts/` and `assets/`.
- Write in plain English. Put the condition first. Tell the agent what to do
  and how to check the result. Keep exceptions with the rule.
- Limit each `SKILL.md` to 400 lines and each reference to 300 lines.
  List every bundled resource in `## Resource Routing`. Use relative links.
- Give each rule one owner in [the ownership map](docs/RULE_OWNERSHIP.md).
  In other skills, link to the owner and say when to read the rule.
  Before you change a documented exception, update the map.
- Follow the [authoring template](docs/SKILL_AUTHORING_TEMPLATE.md).
  For test names and limits, see [Skill checks](docs/MAINTAINER_GUIDE.md#skill-checks).
- Write Go examples that compile. Format Go code with `gofmt`.
  Use portable Bash for hooks and scripts.

Go 1.27 is the minimum for both the toolchain and the module's `go` directive.
The directive sets the language version. For version claims, follow
[the compatibility guide](skills/go-style-core/references/COMPATIBILITY.md).
The release workflow reads its baseline sentence and `GOLANGCI_LINT_VERSION`
in `validate-skills.yml` by pattern. Preserve both spellings.

## Update tests and supporting files

Put structural tests in `evals/*_test.go`. Give each test a descriptive `Test...` name.
If you change scripts, hooks, routing, manifest counts or example behavior,
update the affected fixtures and golden cases.

For routing and checks, see [Claude Code hooks](docs/MAINTAINER_GUIDE.md#claude-code-hooks).
The optional `go-verify` agent and the security audit agents live in `agents/`.
For script output, follow [the JSON contracts](docs/SCRIPT_JSON_CONTRACTS.md).

Do not edit the upstream snapshots in `source/`. Keep their licenses and
provenance headers. List each snapshot in `THIRD_PARTY_NOTICES.md`.
The project's own files use Apache-2.0.

## Submit changes

Keep each commit focused. Follow the existing format, for example
`feat(go-http): ...`, `fix(hooks): ...` or `docs: ...`.

In the pull request, explain the purpose and list the affected files.
Record the checks you ran and any failures that already existed.

- For user-visible changes, update `## [Unreleased]` in `CHANGELOG.md`.
- If counts or versions change, update `README.md`, `README.uk.md`,
  `.claude-plugin/plugin.json` and `.claude-plugin/marketplace.json`.
- For a release, follow [the release checklist](docs/RELEASE_CHECKLIST.md).
  Use one `release: X.Y.Z` commit and an annotated `vX.Y.Z` tag.
  Do not bump versions in ordinary pull requests.
