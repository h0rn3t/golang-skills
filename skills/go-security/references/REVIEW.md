# Security Review Mode

> Sources: OWASP Go-SCP, OWASP API Security Top 10 (2023), Cloudflare security-audit skill (MIT; every-door and finding-gate method), [Claude-BugHunter triage-validation](https://github.com/elementalsouls/Claude-BugHunter/blob/main/skills/triage-validation/SKILL.md) and [evidence-hygiene](https://github.com/elementalsouls/Claude-BugHunter/blob/main/skills/evidence-hygiene/SKILL.md) (controls and evidence handling)
> Authority: advisory
> Last verified: 2026-11-19

1. Trace each input to its first sensitive sink. Include `r.Form`,
   `r.Body`, `r.PathValue`, headers, cookies, `os.Args`, `os.Getenv`,
   queue messages, webhook bodies, shared rows, model output and tool calls.
2. For each handler in scope, check all applicable
   [Quick Reference](CONTROLS.md) rows, including those without `review`.
   Use `gosec` as additional evidence. A clean run clears no row.
   G705 detects request values in responses but can miss stored values
   or inline uploads. Report if `gosec` did not run.
3. State the lower-trust caller's existing rights. Record
   *caller → controlled input → sink → missing control → affected resource*.
   Identify the resource owner. A caller exercising its own rights over
   its own data crosses no boundary.

- **Every door.** Compare the checks on each route to the effect.
  Include legacy, batch, export and background paths, gRPC streams and
  unary methods. The weakest route determines the effective control.
- **Trace back from the effect.** Follow callers from the sensitive read,
  write or disclosure to each entry point. At each step, verify the source
  of the principal, tenant and resource ID. Compare the values used with
  the authorized values. Include deferred work, cached and exported copies.
  Review retrieval separately if it has a separate check.
- **Variants.** Search the package for other instances of the defect.
  Report each reachable copy.
- **Hardening.** If a working control already blocks the effect, list
  a missing additional layer as hardening. For example, a CSRF check may
  already protect a cookie without `SameSite`. Keep unreachable cases
  such as constant `sh -c` arguments in the report as `not reachable`.
- **Outside the repository.** Never assume that proxy header replacement,
  ingress authentication or IdP audience checks exist or are missing. Mark a conditional finding
  `plausible`. Name the fact the owner must verify. Rank the effect if true.
- **Comments.** Verify each safety claim.

Keep each rank within the available evidence.

| Rank | The finding demonstrates |
|---|---|
| critical | Code execution, a whole-store read, or any account taken over, without authentication |
| high | An explicit control fully defeated: auth bypass, another tenant's read or write, stored script run by other users, authenticated code execution, one request ending the shared process (an input-reachable panic in a goroutine) |
| medium | A real boundary crossed with a narrow blast radius or uncommon preconditions |
| low | Non-secret internals disclosed |

Between high and medium, use high when the control is fully defeated and
medium when it is only weakened.
A panic recovered by `net/http` ends one connection. It leaves the
service running. For [go-code-review](../../go-code-review/SKILL.md),
use its template and mark each finding `verified` or `plausible`.
List boundary crossings under Must Fix in rank order. Put low findings
and hardening under Should Fix. Use `verified` only for an effect you
demonstrated in a local test. Never test a running deployment.

## Check an implementation

1. Before editing, identify the caller, protected operation or data and
   required control.
2. In the Contract Table for new code, include allowed and denied cases
   for new or changed access paths. Check rejection for new or changed
   input controls. Reuse cases that exercise the affected entry point.
3. In the [Reader Pass](../../go-code/SKILL.md#workflow), check the final diff, alternate entry points and error paths.
   At the sensitive operation, compare the principal, tenant and resource
   with the authorized values.
4. With a shell, run applicable cases with the gate. Verify the effect
   below. Fix confirmed security defects introduced by the task. Recheck the fix.
   If tests cannot run, state what you inspected and what remains unverified.

## Validate the effect

- Use dummy data locally. For HTTP, use `httptest` with the registered
  router and middleware. Check the order of parsing, authorization and
  execution. A parser can return `400` before authorization.
- Compare allowed and denied cases with the same operation, well-formed
  input and resource. Vary only the caller, membership or permission.
- Inspect returned data for reads. Check protected state after an attempted
  write. Status alone cannot prove a finding. If a source-grounded claim
  depends on an unverified condition, name it and mark the claim `plausible`.
- Report observed results, source locations and controls verified only
  in source. Redact secrets and personal data from all evidence.

> **Validation**: add `go test -fuzz=^FuzzDecode$ -fuzztime=30s` on any
> hand-written parser at a boundary, with that parser's fuzz target in place
> of `FuzzDecode`. Report a skipped check as skipped.
