# Incremental Implementation

> Sources: [go-code](../SKILL.md#workflow) and [Addy Osmani’s incremental implementation](https://github.com/addyosmani/agent-skills/blob/main/skills/incremental-implementation/SKILL.md)
> Authority: advisory
> Last verified: 2026-12-12 against the go-code workflow

Use the [workflow](../SKILL.md#workflow) within the host's current task.
Choose the first check by what could force a different implementation.

| Situation | First evidence |
|---|---|
| Several independent behaviors | One complete request and its observable effect |
| Uncertain infrastructure behavior | A test through the component that could invalidate the design |
| Shared contract | Compatibility cases for the actual producer and consumers |
| Local correction | One regression case that fails before the fix and passes after |

## One behavior at a time

For Create, List and Export on shared storage, write the [Contract Table](../SKILL.md#contract-table)
for all known clauses before production edits. Include rejected requests
and promised absence of side effects. Keep the test package compilable.
If later entry points do not exist yet, exercise the existing router or
public surface where possible. A test filter cannot hide a compile error.

1. Complete Create through storage. Check the response and read back the
   persisted record. Verify that rejected input leaves storage unchanged.
2. Complete List. Check that it returns the created record. Rerun affected
   Create cases if a shared query or mapping changed.
3. Complete Export. Check the real route, including cancellation and any
   delivery guarantees. Run the final gate on the integrated change.

A pending List case can fail for the expected missing behavior while Create
passes. A failing Create case after the shared mapping changes blocks work
that relies on that mapping. Follow [step 5](../SKILL.md#workflow). Keep all
cases enabled for the final gate. Report unavailable checks as gaps.

## Prove the assumption first

If Export must stream and middleware might buffer the response, test the
middleware before implementing Export.

1. Install the middleware on a real HTTP server. Connect a real HTTP client.
2. Flush one chunk. Keep the producer open.
3. Require the client to read the chunk before you release the producer.
   Limit the wait. Release the producer even on failure.
4. If the test fails, isolate the buffering layer before extending Export.
   Continue independent work on Create.
5. Repeat the test through the completed Export route. The middleware test
   alone cannot prove that Export flushes. A complete body after close
   proves only that the content arrived.

## Shared contracts and staged rollouts

For a message format change, capture old and new payloads and the values
each consumer must observe. Check the real codec. A new Go interface is
unnecessary when existing entry points expose the behavior.

1. Verify the updated consumer reads both formats before switching writers.
2. Check the new producer against that consumer. During mixed deployment,
   retain old writes until every active reader can accept the new format.
3. Identify the last safe rollback point. Once new messages are queued,
   reverting the reader may strand them even if the writer rolls back.
   Retire old reads only when authorized and old messages can no longer replay.

When rollout requires a switch, prefer an existing flag. Preserve the current
default unless the contract changes it. Test both states and state when
to remove the switch. A local implementation step alone needs no flag.
Follow [go-database](../../go-database/SKILL.md) for schema changes.

## Persisted state across versions

When changing stored JSON, configuration, queued events, cache entries or
job checkpoints, identify supported versions, replay windows and the last
safe rollback point. Use actual readers and writers on isolated data.
Keep fixtures from the released writer with their provenance.

| Writer | Reader | Evidence |
|---|---|---|
| Old | Old | Establish the original values and effects |
| Old | New | Preserve meaning after upgrade, including missing fields |
| New | Old | Check rollback or mixed deployment if supported |
| New | New | Round-trip the new state and verify effects |
| Interrupted | Restarted | Resume from durable state without lost or duplicate effects |

For restart, interrupt before and after a durable effect, including after
commit but before acknowledgement. Start a fresh instance against the same
store. Replay the work and check the final record, external effects and
checkpoint. Follow [delivery guarantees](../../go-resilience/SKILL.md#idempotency-and-delivery).

For each affected format, report exercised pairs, unsupported directions
and missing evidence separately. If an old reader cannot safely consume
new writes, gate the writer until old readers retire and document forward
recovery before crossing the rollback boundary.
