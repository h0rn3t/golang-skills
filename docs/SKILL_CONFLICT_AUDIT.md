# Go skill conflict audit

Reviewed the 26 entry files against the [ownership map](RULE_OWNERSHIP.md)
and searched their references for temporary tests, deletion and retention.
This table records how to resolve potential overlaps. It does not attribute
model behavior to a particular instruction.

The implementation workflow requires retained tests. The ladder's request
to minimize files and the testing skill's permission to omit redundant cases
can be misread as permission to discard useful evidence. The isolated-copy
exception in [remediation](../skills/go-security/references/REMEDIATION.md#the-isolated-copy)
applies only to that workflow. A diagnostic probe can be temporary.

| Skill | Decision | Resolution |
|---|---|---|
| [go-code](../skills/go-code/SKILL.md) | New bodies and diagnosed fixes | Keep contract or regression tests through the Delete Pass. A stub has no implementation to preserve. |
| [go-code-refactor](../skills/go-code-refactor/SKILL.md) | Restraint ladder and refactor baseline | Simplify within the contract. A smaller diff cannot justify dropping required evidence. |
| [go-code-review](../skills/go-code-review/SKILL.md) | Finding severity and prior defects | Separate inherited debt from regressions. Review alone grants no edits. |
| [go-concurrency](../skills/go-concurrency/SKILL.md) | Worker lifetime | Prefer synchronous work until the contract requires overlap. Cancellation still requires joining workers. |
| [go-context](../skills/go-context/SKILL.md) | Deadlines and propagation | Preserve request cancellation. Startup deadlines end before the application lifetime. |
| [go-data-structures](../skills/go-data-structures/SKILL.md) | Nil and empty defaults | Explicit wire and mutation contracts override nil defaults. |
| [go-database](../skills/go-database/SKILL.md) | Atomic writes | Keep constraints and transaction boundaries even if a precheck is shorter. |
| [go-defensive](../skills/go-defensive/SKILL.md) | Ownership and startup cleanup | Release acquired resources while preserving the primary failure. |
| [go-documentation](../skills/go-documentation/SKILL.md) | API guarantees | Shorten prose only after retaining conditions and failure behavior. |
| [go-error-handling](../skills/go-error-handling/SKILL.md) | Cause and cleanup | Handle actionable failures before considering suppression. Preserve public error matching. |
| [go-functions](../skills/go-functions/SKILL.md) | API compatibility | An existing signature takes precedence over optional parameter conventions. |
| [go-generics](../skills/go-generics/SKILL.md) | Shared algorithms | Keep concrete APIs unless real callers need a common algorithm. |
| [go-http](../skills/go-http/SKILL.md) | Wire behavior and body limits | Keep version, limits and per-attempt cleanup when simplifying handlers. |
| [go-interfaces](../skills/go-interfaces/SKILL.md) | Consumer contracts | A mock alone does not justify a new production abstraction. |
| [go-linting](../skills/go-linting/SKILL.md) | Verification evidence | Require a matching scope and current inputs. A passing short check cannot replace race tests. |
| [go-logging](../skills/go-logging/SKILL.md) | Diagnostics and redaction | Remove temporary probes. Keep required audit events and protect sensitive fields. |
| [go-naming](../skills/go-naming/SKILL.md) | Call-site clarity | Preserve published names unless a migration is in scope. |
| [go-packages](../skills/go-packages/SKILL.md) | Dependency and package choices | Use the existing boundary until a concrete ownership need justifies a split. |
| [go-performance](../skills/go-performance/SKILL.md) | Measurement | Keep correctness gates and require comparable samples before claiming speedups. |
| [go-project-instructions](../skills/go-project-instructions/SKILL.md) | Guide audits | Keep an audit read-only unless the user requests edits. Preserve project language. |
| [go-resilience](../skills/go-resilience/SKILL.md) | Retries | Retry only eligible operations within the caller's budget. Replay safety precedes availability. |
| [go-security](../skills/go-security/SKILL.md) | Trust boundaries | Keep validation during simplification. Temporary remediation proofs follow the dedicated workflow. |
| [go-compliance-review](../skills/go-compliance-review/SKILL.md) | Audit mode | An audit does not authorize remediation. Isolated proof rules apply only in that workflow. |
| [go-style-core](../skills/go-style-core/SKILL.md) | Local idioms | Follow established conventions within the language and behavior constraints. |
| [go-testing](../skills/go-testing/SKILL.md) | Case selection and retention | Collapse equivalent new cases only. Preserve distinct outcomes, existing assertions and required tests. |
| [go-troubleshooting](../skills/go-troubleshooting/SKILL.md) | Diagnosis before repair | Prove the cause first. After an authorized fix keep a reproducing regression test when feasible. |
