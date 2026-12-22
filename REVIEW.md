# Review instructions

A failure in this repository is a skill that teaches wrong Go, or a hook that
blocks valid work or credits a check that did not run. Mark these as Important.

- For a claim about behavior, cite a file and a line as evidence.
- If a defect repeats, name the pattern and list each location.
- If a rule changes, check its owner in `docs/RULE_OWNERSHIP.md`. Report copies
  that now disagree, because agents load several skills together.
- If a hook or a script changes, check its exit codes, JSON output and fixtures.
- If a Go example or an API claim changes, check it against Go 1.27.
- If text claims better model results, require the `abrun` comparison.
- Skip `source/` and everything that CI already checks.
- Treat wording and style as a Nit. Report at most five Nits.
