---
name: go-database
description: Use when writing or reviewing Go SQL queries, transactions, repositories, pools, connection strings, PgBouncer, JSON columns, migrations, or row mapping with database/sql, pgx, or an ORM. Also use for slow queries and queries in loops.
---

# Go Database Access

> Go examples use `database/sql`.

## Resource Routing

- `references/SQL-PATTERNS.md` - Read for row iteration, transaction helpers, nullable columns, batch lookups, keyset pagination or pool settings.
- `references/SQLSERVER.md` - Read for SQL Server (go-mssqldb). Use its syntax for parameters, returned IDs, `READ_COMMITTED_SNAPSHOT` writes, keyset pages, long ID lists, sequences and error codes. The PostgreSQL examples here do not run on SQL Server.
- [references/POSTGRESQL.md](references/POSTGRESQL.md) - Read for PostgreSQL schema design, constraints, indexes, upserts or live migrations. Check the target version. Apply these rules only to PostgreSQL.

## Stdlib First

> **Normative**: `database/sql` plus a driver covers most services. An ORM is
> a new module, the last rung of the dependency ladder in
> [go-packages](../go-packages/SKILL.md).

```
What does the repository already use?
├─ Nothing yet        → database/sql (+ pgx stdlib driver for Postgres)
├─ Needs typed, generated queries → sqlc over database/sql
├─ Postgres-only, hot path        → pgx native (batches, COPY, typed scans)
└─ An ORM already     → keep it; WithContext on every call, Select the columns,
                        Preload/Joins instead of a query per row
```

For native pgx, create one `*pgxpool.Pool` per process with `pgxpool.New(ctx, dsn)`.
Concurrent use of a `*pgx.Conn` is unsafe. Read rows with
`pgx.CollectRows(rows, pgx.RowToStructByName[T])`. It closes the rows and
returns their error.

---

## Every Query Carries a Context

> **Normative**: `QueryContext`, `QueryRowContext`, `ExecContext`, `BeginTx`.
> The ctx-less forms are unbounded and `noctx` in the lint gate flags them.

---

## `*sql.DB` Is a Pool

Open the pool once in `run()`. Call `PingContext` to fail fast.
Inject the pool into repositories. Never use a global or open a pool per request.
Configure these settings. By default, open connections and lifetime are unlimited.

| Setting | Why |
|---|---|
| `SetMaxOpenConns` | Per process: the server's `max_connections` minus admin headroom, divided by every process that shares it at peak — replicas during a rolling deploy, workers, migration jobs |
| `SetMaxIdleConns` | Same as max open, or connections churn under load |
| `SetConnMaxLifetime` | Rotate through load balancers and credential changes |
| `SetConnMaxIdleTime` | Release idle connections back to the server |

If all endpoints slow down and `db.Stats().WaitCount` rises, check for
pool exhaustion. Look for unclosed rows or transactions that span network
calls. Do not raise `SetMaxOpenConns` past the database budget to fix exhaustion.
That only moves the queue into the database.

For variable instance counts, share the budget through a pooler such as
PgBouncer. In transaction pooling mode, pgx's default named prepared
statements require PgBouncer 1.21+ with `max_prepared_statements` > 0.
Otherwise set `default_query_exec_mode=exec` in the DSN.

With `exec` or `simple_protocol`, pass JSON for a `json` or `jsonb` column as
`string` or `json.RawMessage`. In these modes pgx sends `[]byte` as `bytea`,
so the result of `json.Marshal` fails with SQLSTATE 22P02, even if the SQL casts
the placeholder to `jsonb`. Convert it with `string(b)`. Run the integration test of each
JSON write in the production mode, because the default modes accept `[]byte`.

If you build the DSN from parts, use `url.URL` with
`User: url.UserPassword(user, password)`. With `fmt.Sprintf`, a password that
contains `@` changes the host without an error. One that contains `/` fails to
parse or changes the host.
Test with the password `p@/s`.

Use the primary pool for reads that must see this request's writes.
Examples include create responses, idempotency-key checks and permission
checks. Replicas can return stale data.

---

## Rows: Close and Check `Err`

```go
rows, err := db.QueryContext(ctx, q, customerID)
if err != nil {
    return nil, fmt.Errorf("list orders: %w", err)
}
defer rows.Close()

var orders []Order
for rows.Next() {
    var o Order
    if err := rows.Scan(&o.ID, &o.Total); err != nil {
        return nil, fmt.Errorf("scan order: %w", err)
    }
    orders = append(orders, o)
}
if err := rows.Err(); err != nil {
    return nil, fmt.Errorf("list orders: %w", err)
}
return orders, nil
```

- Call `defer rows.Close()` immediately after checking the query error.
  `sqlclosecheck` flags a missing close.
- Check `rows.Err()` after the loop. A dropped connection can end the loop
  like an empty result. `rowserrcheck` flags a missing check.
- For SQL exports over HTTP, check [response streams](../go-http/references/HANDLERS.md#response-streams) for slow clients and early exits.
- Name the columns. Adding a column during an expand-contract migration
  breaks `SELECT *` with positional `Scan` for every old binary.
  Each row can yield `sql: expected 6 destination arguments in Scan, not 5`.
- For lookups, match `sql.ErrNoRows` with `errors.Is`. Map it to the domain
  sentinel (`ErrNotFound`) at the repository boundary. For `RETURNING`,
  use the write contract to interpret a missing row. Keep `sql.ErrNoRows`
  out of handlers. Follow [go-error-handling](../go-error-handling/SKILL.md) for wrapping.
- Enforce uniqueness with a constraint. Concurrent requests can both pass
  a lookup before `INSERT`. Map the violation to the domain sentinel.
  With pgx, test `pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505"`.
  Identify the key with `pgErr.ConstraintName`. Alternatively use
  `ON CONFLICT DO NOTHING` and treat zero affected rows as a conflict.

---

## Transactions

```go
tx, err := db.BeginTx(ctx, nil)
if err != nil {
    return fmt.Errorf("begin: %w", err)
}
defer tx.Rollback() // no-op after Commit; the ErrTxDone it returns is expected

// every statement of the unit runs on tx

if err := tx.Commit(); err != nil {
    return fmt.Errorf("commit transfer: %w", err)
}
return nil
```

- Use `tx` for every statement. Calling `db` takes another connection and
  can deadlock an exhausted pool. Keep network calls, user waits and
  blocking logs outside the transaction.
- Lock rows in one order everywhere, including opposite transfers.
  Use `SELECT … WHERE id IN (…) ORDER BY id FOR UPDATE`.
  Locking the source first can cause a deadlock.
- For a required update, read `UPDATE … RETURNING id` with `Scan`.
  If a transfer account is missing, map `sql.ErrNoRows` to `ErrNotFound`.
  The deferred rollback undoes the other side. A bare `ExecContext`
  succeeds on zero rows and could commit only the debit.
  See [SQL-PATTERNS.md](references/SQL-PATTERNS.md#transaction-helper).
- Enforce state, membership, permission, active account and cooldown
  requirements in the write. Check them in the `WHERE`
  clause and require one changed row. Alternatively lock the relevant row
  inside the transaction before checking. A check before `BeginTx` or
  through `db` can become stale. Concurrent requests can both pass it.
- If you load a record, change it in Go and save the whole row, a concurrent
  save is lost. With a version column, set `version = version + 1` where `id` and
  the loaded `version` match. Map zero changed rows to `ErrConflict`. Without
  that column, load with `FOR UPDATE` and save in the same transaction.
  An `UPDATE` of only the supplied, independent columns needs neither.
  If the store offers only separate reads and saves and one process writes
  the record, [serialize the whole update](../go-concurrency/SKILL.md#check-and-act-in-one-step).
- Use a database sequence or identity column for sequential numbers.
  Alternatively enforce uniqueness and retry the insert on that violation.
  Concurrent calls to `SELECT MAX(number) + 1` can return the same number.
- Check the `Commit` error. Retry the whole transaction, within a
  [retry budget](../go-resilience/SKILL.md#retry-invariants), if a statement or
  commit fails with a deadlock (PostgreSQL 40P01, SQL Server 1205) at any
  isolation level, or with 40001 under Repeatable Read or Serializable
  ([SQL-PATTERNS.md](references/SQL-PATTERNS.md)).

---

## Parameters, Never Concatenation

> **Normative**: Use a placeholder (`$N`, `?`) for every value.
> Interpolating a value with `fmt.Sprintf` or `+` permits injection.

Choose variable identifiers such as sort columns or table suffixes from
a Go allowlist switch. Never copy identifiers from input. `gosec` flags
string-built queries. See [go-security](../go-security/SKILL.md) for the threat model.

---

## Queries in Loops

Replace a query per order in `for _, o := range orders` with one query.
Use `= ANY` with one array parameter (pgx), an expanded `IN (...)` or a
`JOIN`. Map results in Go. Keep the [list bounded](#bounded-reads).

Before restructuring, inspect the real database plan. Use the plan to
choose an index or a query rewrite. Plain `EXPLAIN` only plans.
`EXPLAIN (ANALYZE, BUFFERS)` runs the statement. An `INSERT`, `UPDATE`
or `DELETE` changes data and fires triggers. Analyze writes on a copy
inside a transaction that ends in `ROLLBACK`.
Follow [go-performance](../go-performance/SKILL.md) for benchmarks.

---

## Bounded Reads

> **Normative**: If results can grow, return at most one page.
> Use `LIMIT` and a keyset cursor even if the list is small today.

- Page child collections too. Include comments, history, versions,
  audit events and route steps. If the contract permits a full read
  of a fixed table, cite the clause beside the query.
- Clamp client limits and page numbers to server maxima before querying.
  Use `OFFSET` only for shallow, bounded admin lists. It reads every skipped
  row. For deep pages, use the last row's sort key as the cursor in
  `WHERE (created_at, id) < (?, ?) ORDER BY created_at DESC, id DESC LIMIT ?`.
- Stream exports from `rows.Next` to `csv.Writer` or a spreadsheet stream
  writer. Count rows as you read. At overflow, return an error naming
  the cap or use a background job. Authorize the resulting file as a
  separate resource ([go-security](../go-security/references/ACCESS-CONTROL.md#every-door-to-the-same-effect)).
  Avoid holding all rows and the entire file in memory.
- Limit client list lengths at decode time, before building SQL.
  Include IDs to check and rows to restore. Drivers limit statement
  parameters. For long lists, use one array or table-valued parameter
  instead of expanded placeholders.

---

## Nullable Columns and Migrations

- Use `NOT NULL` for required values. Use defaults only with domain meaning.
  Distinguish absent values from empty or zero values. Scan nullable columns
  into `sql.Null[T]` or a pointer. Scanning `NULL` into a `string` fails at runtime.
- Ship versioned forward-only migrations with `//go:embed`
  ([go-packages](../go-packages/SKILL.md)). Apply migrations at deploy time.
  Never run them from `init()`. State each rollback procedure or its absence.

---

## Testing

Run integration tests against a real database in a container or CI service.
A mock driver only verifies mock calls. Unit-test only row-to-struct mapping.
Follow [go-testing](../go-testing/SKILL.md) for the integration harness.
Use the build tag and read the DSN from the environment. Skip if unset
([`go-testing/references/INTEGRATION.md`](../go-testing/references/INTEGRATION.md#real-databases)).

> **Validation**: `golangci-lint run` with `rowserrcheck`, `sqlclosecheck`,
> `noctx`, and `gosec` from the [go-linting](../go-linting/SKILL.md) baseline,
> then `go test -tags integration -race ./...`. Report a skipped
> integration run as skipped.

---

## Related Skills

- [go-resilience](../go-resilience/SKILL.md): idempotency, replay budgets, atomicity across remote side effects.
- [go-context](../go-context/SKILL.md): query timeouts and what may outlive the request.
- [go-http](../go-http/SKILL.md): the handler that calls the repository and maps its errors to status codes.
