# Production service runbook

> Sources: [Production readiness](https://github.com/Djarvur/go-ultimate/blob/dd7d5c774dd77d24c6cfd04624ffafcb62422ef4/skills/go-ultimate/references/production-readiness.md#the-runbook), project policy
> Authority: advisory
> Last verified: 2026-12-20

When creating a production service or updating recovery procedures, follow
the existing operations documentation. If none exists, use RUNBOOK.md.
Scope the instructions to the service, environment and deployed revision.
Link the deployment definition and escalation owner. Mark missing evidence
as unverified and name the source or owner needed to resolve it.

## Diagnose

- Link directly to [dashboards and logs](../../go-logging/references/OBSERVABILITY.md)
  and traces. Give the service filter, comparison window and expected baseline.
- For each leading alert, record the user impact, what the signal cannot
  establish, first safe mitigation and when to escalate.
- For production profiles, document the approved private access path,
  authorization, capture duration, storage and teardown. If unavailable,
  record the gap. Never expose a public profiling endpoint.

## Recover

1. Identify the last healthy revision, prerequisites and last safe rollback
   point. Check schema compatibility, queued messages and partial migrations.
   If rollback is unsafe, identify the approved forward recovery or escalation.
2. Quote the verified rollback command or link the exact pipeline job with
   its required inputs. For partial migrations, identify the checkpoint,
   how to verify it and when to resume or halt.
3. For credential rotation, link the secret manager procedure. Describe how
   to switch consumers, verify access and retire the old credential.
   Omit secret values.
4. After deployment or recovery, verify readiness, a representative operation,
   error rate, latency and backlog against the baseline. Specify the observation
   window and the stop condition if symptoms persist.

Check commands against deployment files and links against the target environment.
Record the last rehearsal and any untested steps. A runbook does not
authorize a deployment, rollback, profiling session or credential change.
