# SQL Server

> Sources: `github.com/microsoft/go-mssqldb` README and package docs (v1.11: Parameters, Important Notes, `mssql.Error`, `mssql.TVP`, `mssql.VarChar`); Microsoft Learn: Maximum capacity specifications for SQL Server, Table hints (Transact-SQL), OUTPUT clause, OPENJSON, CREATE SEQUENCE, Database Engine errors 1205, 2601, 2627, 8003
> Authority: advisory; checked against the documentation above, not against a running server
> Last verified: 2026-12-11

The rules in [SKILL.md](../SKILL.md) hold on SQL Server; their PostgreSQL
spellings — numbered placeholders, `RETURNING`, `FOR UPDATE`, `= ANY`, a
row-value comparison — do not. This file gives the SQL Server form of each,
with `github.com/microsoft/go-mssqldb` opened under the driver name
`sqlserver`.

## Contents

- [Parameters](#parameters)
- [The written row](#the-written-row)
- [Check, then write](#check-then-write)
- [Pages and cursors](#pages-and-cursors)
- [Long lists](#long-lists)
- [Numbers](#numbers)
- [Error numbers](#error-numbers)

---

## Parameters

`@p1` … `@pN` by position, or `@Name` with `sql.Named("Name", v)`; both may
appear in one statement. The `?` and numbered forms the `mssql` driver name
rewrites are deprecated.

- A Go `string` is sent as `nvarchar`. Against a `varchar` column the server
  converts the column, not the parameter. An
  index seek can become a scan of the table. The input then determines the cost. Pass
  `mssql.VarChar(s)` for a `varchar` column.
- An `int` is sent as `bigint` from a 64-bit build; pass `int32` for an `int`
  column so the types match.

## The written row

`Result.LastInsertId` is not supported. Return the row from the statement:

```sql
INSERT INTO requests (year, title) OUTPUT INSERTED.id VALUES (@p1, @p2);
UPDATE requests SET status = @p1 OUTPUT INSERTED.id
WHERE id = @p2 AND status = @p3;
```

`OUTPUT` can send rows before the statement fails and rolls back. Read either
statement with `QueryContext`. Call `Next` until it returns false. Use the
returned rows only if `rows.Err()` is nil. No row from an `UPDATE` means that
nothing matched. `QueryRowContext(…).Scan` reads one row and then closes the
result. Before go-mssqldb v1.10.0 that close drops a late error. Later versions
report only an error that has already arrived.

If a trigger is enabled for this action, plain `OUTPUT` fails.
Use `OUTPUT … INTO @t` and select from the table variable.
After an insert, you can also use `SELECT SCOPE_IDENTITY()`.

## Check, then write

If `READ_COMMITTED_SNAPSHOT` is on, a plain `SELECT` reads the last committed
version without a lock. Azure SQL Database enables this by default. SQL Server
offers it as an option. Two transactions that both read "active", "pending", or "no
token in the last five minutes" both pass, and both write. In order of
preference:

1. Include the precondition in the write. For example, use
   `UPDATE users SET password_hash = @p1 WHERE id = @p2 AND is_active = 1`.
   Check that exactly one row changed. Choose one method.
   - With `Exec`, require `RowsAffected() == 1`.
   - With `OUTPUT INSERTED.id`, read the updated ID. Treat `sql.ErrNoRows` as a failed precondition.
2. Read the row inside the transaction with `WITH (UPDLOCK, ROWLOCK)`. Under either
   isolation setting, SQL Server holds the update lock until the transaction ends.
   A second reader with the same hint waits.
3. To check that a row is absent and then insert it, read the range with `WITH
   (UPDLOCK, HOLDLOCK)`. `HOLDLOCK` is `SERIALIZABLE` for that table and locks the
   key range. A concurrent insert into it waits. A unique
   constraint on the same key — recipient, purpose, window — is the
   backstop, mapped from 2627 or 2601.

A fragment of the second form, inside the transaction that then writes:

```go
var active bool
err := tx.QueryRowContext(ctx,
    `SELECT is_active FROM users WITH (UPDLOCK, ROWLOCK) WHERE id = @p1`, userID).Scan(&active)
```

These hints make deadlocks possible where there were none. On 1205 rerun the
whole transaction at any isolation level ([retry rule](../SKILL.md#transactions)).

## Pages and cursors

`ORDER BY … OFFSET @p1 ROWS FETCH NEXT @p2 ROWS ONLY` reads every row it
skips. T-SQL has no row-value comparison, so the keyset cursor is written out,
served by an index on `(created_at, id)`:

```sql
SELECT TOP (@p3) id, created_at, body
FROM request_comments
WHERE request_id = @p4
  AND (created_at < @p1 OR (created_at = @p1 AND id < @p2))
ORDER BY created_at DESC, id DESC;
```

`TOP (@p3)` takes the server's clamped page size, never the client's number
unchecked ([Bounded Reads](../SKILL.md#bounded-reads)).

## Long lists

One request carries at most 2,100 parameters; past that the server answers
8003. An expanded `IN (@p1, …, @pN)` also compiles a separate plan for every
list length. Send the list as one parameter:

- a table-valued parameter, `mssql.TVP{TypeName: "dbo.IdList", Value: rows}`,
  against a user-defined table type created by a migration. `rows` is a non-nil
  slice of structs with a field per column, such as `struct{ ID int64 }`. The
  driver rejects a nil slice and a `[]int64` at run time;
- or a JSON array, `WHERE id IN (SELECT CAST(value AS bigint) FROM
  OPENJSON(@p1))`, which needs database compatibility level 130 or later.

Either way the list's length is capped when the request is decoded; the
parameter form removes the 2,100 ceiling, not the need for a bound.

## Numbers

`CREATE SEQUENCE dbo.request_number AS bigint START WITH 1`, and
`NEXT VALUE FOR dbo.request_number` in the `INSERT`. A sequence that does not cycle
and is not restarted never hands out one value
twice. Gaps can still occur. A number drawn in a transaction that rolls back is
spent. An unexpected shutdown discards the cached range.
If numbers must have no gaps or restart each year, use a counter row. In the
transaction that creates the record, read the counter `WITH (UPDLOCK, ROWLOCK)`
and increment it. Add a unique constraint on `(year, number)`.

## Error numbers

`mssql.Error` has a value receiver: match it with
`errors.AsType[mssql.Error](err)` and read `Number`; `All` holds every error
the batch returned.

| Number | Server message | Handling |
|---|---|---|
| 2627 | Violation of a `PRIMARY KEY` or `UNIQUE` constraint | The domain's conflict sentinel |
| 2601 | Duplicate key row in a unique index | The same sentinel: a unique index raises this one, not 2627 |
| 1205 | Chosen as the deadlock victim | Rerun the whole transaction, under the retry budget |
| 8003 | Too many parameters in the request | A list past its cap reached SQL: fix the decode bound, not the query |
