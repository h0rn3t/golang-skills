# Compliance report

> Sources: [Cloudflare security-audit-skill](https://github.com/cloudflare/security-audit-skill) (reporting and baseline concepts), project compliance policy
> Authority: Project convention for supplied Go compliance evidence
> Last verified: 2026-12-12

Name the scope, policy revision and target revision. Record the supplied
baseline ID, skill version, model, effort and start time (UTC) when available.
Use null for unavailable metadata. Never infer the model from the host.
For a large checklist, state the number of checks up front. Estimate time
or cost only from known rates and a stated workload when requested.

Start the human report with counts of met, unmet, unknown and not-reviewed.
Their sum equals the number of distinct in-scope obligations. List exclusions
with reasons outside that total. State when the inventory itself is partial.

Use one row per stable ID. Preserve the original ID when splitting a rule,
adding a stable suffix for each clause. Include criterion, evidence locator
with artifact revision, status, reason or missing proof, and any comparison.
Cite direct evidence for both met and unmet. A missing record alone cannot
establish a violation. For skipped work record the reason and next check.

Group open questions by owner. Retain every affected ID.
Use a role from the supplied material. If no role fits, leave the owner
unassigned. State the condition and the evidence you need.

For example, a policy covers only public releases. If the distribution
channel is unclear, mark applicability unknown. Ask for the release
channel record. Keep proposed fixes separate.

For JSON, derive counts and the owner queue from rows. Check IDs for
uniqueness before returning the object. Schema uniqueness compares whole
rows and cannot detect two different rows with the same ID. Use null
for absent optional facts. No prose, markdown fences or extra summary fields.
Never include raw logs, personal identifiers or private links in locators.
