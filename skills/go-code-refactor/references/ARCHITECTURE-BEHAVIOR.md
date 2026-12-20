# Behavior Contracts Across Layers

> Sources: [Executing transactions](https://go.dev/doc/database/execute-transactions); [Working with Errors in Go](https://go.dev/blog/go1.13-errors); `database/sql` package documentation
> Authority: project policy for the rules; the `database/sql` mechanics are normative Go documentation
> Last verified: 2026-09-13

For each package move in [ARCHITECTURE.md](ARCHITECTURE.md), preserve
atomicity, error identity and authorization. See the compilable
[fixture](../testdata/architecture/README.md) for all three contracts.

### Preserve atomicity before changing packages

Specify in the service which changes must succeed together. Keep storage
mechanics in repositories. Preserve isolation, locks, commit and rollback
boundaries, and visible outcomes of partial failures.

- For a small atomic action, consider one repository method such as
  `CreateWithAudit`. Keep `*sql.Tx`, `*gorm.DB` and driver transactions
  out of the service.
- For several operations in one transaction, use a narrow transaction
  callback with transaction-bound stores or the existing equivalent.
  Require a demonstrated need before introducing a universal Unit of Work.
- Execute all atomic statements through the same transaction. Pool or DB
  calls can run outside it. Preserve cancellation. Return commit failures.
  See [Executing transactions](https://go.dev/doc/database/execute-transactions).
- Check that success commits and a later write failure rolls back earlier
  writes. Check error propagation, cancellation, retries and idempotency.
  The fixture's `database/sql` driver-double rollback test verifies control
  flow only. Test actual isolation, constraints, locking and failure recovery
  against a real database when the change depends on them.

Avoid accidentally holding a transaction across remote calls. A database
write and message publication can fail independently. If loss or duplicates
matter, specify delivery and idempotency explicitly. Consider a transactional
outbox with an idempotent consumer only where needed. For distributed
workflows use the relevant specialist reference.

### Errors are contracts

Define expected errors at the consuming business boundary. Include missing
objects, conflicts, invalid transitions and unavailable dependencies as needed.

1. Translate expected storage errors in the repository. The fixture maps
   `sql.ErrNoRows` to the module's `ErrNotFound`.
2. Apply use-case semantics in the service.
3. Map results to the existing HTTP, gRPC or message contract in the handler.

Check every `%w` for unintended exposure of a driver error through
`errors.Is` or `errors.As`. Even callers that never import the repository
can observe it. Preserve cancellation identity where required. Keep
operational diagnostics in the project's error and logging conventions.
Never expose raw database details to a client. See
[Working with Errors in Go](https://go.dev/blog/go1.13-errors).

### Authentication is not use-case authorization

- In the handler, authenticate or use middleware identity. Validate request structure.
- In the service, check the actor's permission and operation invariants.
  Keep transport checks as additional protection where applicable.
- Verify that a CLI, worker or second handler cannot bypass authorization.
  Preserve identity and tenant propagation. Keep unrelated authorization
  frameworks out of the package move.

## Network to in-process calls

When replacing HTTP or RPC with a local call, trace the actual client,
codec, middleware and handler. List the guarantees each supplied and the
new owner of each retained guarantee. Record intentional changes explicitly.

- Check authenticated identity, tenant isolation, authorization, validation,
  admission limits and tracing. Do not trust caller-supplied identity fields.
  Preserve cancellation and deadline budgets. Check for new call cycles.
- Compare omitted, null, empty and default values after the old codec with
  the local inputs. Compare error categories and retry decisions. Check
  transaction boundaries and partial failure after a write.
- Serialization used to isolate memory. Check both inputs and results for
  shared pointers, maps and slice backing arrays. Mutate a nested value on
  one side and verify the other side stays unchanged when isolation matters.
  Copy only to the depth required by the contract.

Run paired cases through the original transport and local entry point.
Include success, cross-tenant denial, cancellation and dependency failure.
Compare results, durable effects and rejected writes. Exercise concurrent
access under the race detector. If the old path is unavailable, identify
recorded fixtures and list any middleware behavior they cannot establish.
