> Sources: https://pkg.go.dev/database/sql; https://go.dev/doc/database; https://pkg.go.dev/github.com/jackc/pgx/v5
> Authority: advisory
> Last verified: 2026-10-26 against go1.27.1

# SQL Patterns

## Contents

- [Opening the pool once](#opening-the-pool-once)
- [The repository boundary](#the-repository-boundary)
- [Transaction helper](#transaction-helper)
- [Batch lookup instead of a loop](#batch-lookup-instead-of-a-loop)
- [Keyset pagination](#keyset-pagination)
- [Nullable columns](#nullable-columns)
- [ORM rules when the repository already has one](#orm-rules-when-the-repository-already-has-one)

## Opening the pool once

```go
func openDB(ctx context.Context, dsn string) (*sql.DB, error) {
    db, err := sql.Open("pgx", dsn) // does not connect yet
    if err != nil {
        return nil, fmt.Errorf("open db: %w", err)
    }
    db.SetMaxOpenConns(25) // max_connections minus headroom, divided by the processes sharing the server
    db.SetMaxIdleConns(25)
    db.SetConnMaxLifetime(30 * time.Minute)
    db.SetConnMaxIdleTime(5 * time.Minute)

    pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
    defer cancel()
    if err := db.PingContext(pingCtx); err != nil {
        return nil, errors.Join(fmt.Errorf("ping db: %w", err), db.Close())
    }
    return db, nil
}
```

`sql.Open` only records the driver and DSN (pgx parses it on the first
connection); a bad DSN or an unreachable server surfaces at `PingContext`. Close the pool from `run()`, whose named `err` result takes the
close error: `defer func() { err = errors.Join(err, db.Close()) }()`.

## The repository boundary

```go
var ErrNotFound = errors.New("not found")

type OrderRepo struct{ db *sql.DB }

// ByID returns the customer's order. Another customer's order is ErrNotFound.
func (r *OrderRepo) ByID(ctx context.Context, customerID, id int64) (Order, error) {
    const q = `SELECT id, customer_id, total_cents FROM orders WHERE id = $1 AND customer_id = $2`
    var o Order
    err := r.db.QueryRowContext(ctx, q, id, customerID).Scan(&o.ID, &o.CustomerID, &o.TotalCents)
    if errors.Is(err, sql.ErrNoRows) {
        return Order{}, fmt.Errorf("order %d: %w", id, ErrNotFound)
    }
    if err != nil {
        return Order{}, fmt.Errorf("order %d: %w", id, err)
    }
    return o, nil
}
```

`QueryRowContext(...).Scan` closes the row for you. Wrap `ErrNotFound` with
`%w` so the handler's `errors.Is(err, ErrNotFound)` still matches.
If a row has an owner or tenant, include it in the `WHERE` clause. Take its value
from the authenticated caller
([go-security](../../go-security/references/ACCESS-CONTROL.md#the-tenant-the-check-saw)).

## Transaction helper

```go
func withTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) error {
    tx, err := db.BeginTx(ctx, nil)
    if err != nil {
        return fmt.Errorf("begin: %w", err)
    }
    defer tx.Rollback() // no-op after Commit; also runs when fn fails or panics
    if err := fn(tx); err != nil {
        return err
    }
    if err := tx.Commit(); err != nil {
        return fmt.Errorf("commit: %w", err)
    }
    return nil
}

var ErrInsufficientFunds = errors.New("insufficient funds")

func (r *AccountRepo) Transfer(ctx context.Context, from, to int64, cents int64) error {
    if cents <= 0 || from == to { // a negative amount would debit the receiver
        return fmt.Errorf("transfer %d cents from %d to %d: invalid amount or accounts", cents, from, to)
    }
    return withTx(ctx, r.db, func(tx *sql.Tx) error {
        // ORDER BY id takes both locks in one fixed order, so two opposite
        // transfers cannot deadlock each other.
        if _, err := tx.ExecContext(ctx, `SELECT id FROM accounts WHERE id IN ($1, $2) ORDER BY id FOR UPDATE`, from, to); err != nil {
            return fmt.Errorf("lock accounts: %w", err)
        }
        balance, err := move(ctx, tx, from, -cents)
        if err != nil {
            return fmt.Errorf("debit %d: %w", from, err)
        }
        if balance < 0 { // read under the lock; the rollback undoes the debit
            return fmt.Errorf("debit %d: %w", from, ErrInsufficientFunds)
        }
        if _, err := move(ctx, tx, to, cents); err != nil {
            return fmt.Errorf("credit %d: %w", to, err)
        }
        return nil
    })
}

// move applies a signed delta to one account and returns the new balance. It
// reports ErrNotFound when the account does not exist.
func move(ctx context.Context, tx *sql.Tx, id, delta int64) (int64, error) {
    const q = `UPDATE accounts SET balance_cents = balance_cents + $1 WHERE id = $2 RETURNING balance_cents`
    var balance int64
    err := tx.QueryRowContext(ctx, q, delta, id).Scan(&balance)
    if errors.Is(err, sql.ErrNoRows) {
        return 0, ErrNotFound
    }
    return balance, err
}
```

`accounts.id` is a primary key. Require one row from each `UPDATE ... RETURNING`.
If either account is missing, `Scan` returns `sql.ErrNoRows` and `withTx`
rolls back the transfer. With `ExecContext`, check `RowsAffected` to avoid
committing only one side. Check the overdraft inside the transaction. Two
concurrent transfers can both pass a balance check made before it.
Before the call, check that the caller may debit `from`.

For invariants across rows, set `sql.TxOptions{Isolation: sql.LevelSerializable}`.
On serialization failure (Postgres SQLSTATE `40001`), retry the entire
transaction. Repeat the reads that determined the writes. Limit retries
with [go-resilience](../../go-resilience/SKILL.md) time, attempt and replay
rules. Keep nontransactional external effects outside the retry.

## Batch lookup instead of a loop

```go
// One round trip, map in Go (pgx driver: pass the slice, ANY expands it)
ids := make([]int64, 0, len(orders))
for _, o := range orders {
    ids = append(ids, o.CustomerID)
}
rows, err := db.QueryContext(ctx, `SELECT id, name FROM customers WHERE id = ANY($1)`, ids)
// ... rows loop into map[int64]Customer, then assign
```

With a driver that does not expand slices, build the placeholder list
(`$1, $2, ...`) from `len(ids)` — still parameters, never values in the string.

A multi-row `INSERT ... VALUES` is capped at 65535 bind parameters by the
PostgreSQL protocol: chunk it at `65535/columns` rows or fewer. For thousands
of rows on pgx, `conn.CopyFrom(ctx, pgx.Identifier{"t"}, cols, pgx.CopyFromRows(rows))`
is one round trip with no parameter limit.

## Keyset pagination

```go
const q = `SELECT id, created_at, total_cents FROM orders
           WHERE customer_id = $1 AND id > $2
           ORDER BY id LIMIT $3`
rows, err := db.QueryContext(ctx, q, customerID, afterID, pageSize+1)
```

Fetch `pageSize+1` to know whether a next page exists without a `COUNT`.
`OFFSET n` reads and discards `n` rows on every page; it is fine for admin
screens and wrong for anything a client can walk.

## Nullable columns

```go
type Customer struct {
    ID    int64
    Email sql.Null[string] // Valid=false on NULL
    Phone *string          // pointer form; nil on NULL
}

err := row.Scan(&c.ID, &c.Email, &c.Phone)
if c.Email.Valid {
    send(c.Email.V)
}
```

Keep `NULL` when absence differs from an empty string or zero. Use `sql.Null[T]`
or a pointer to preserve that distinction; do not introduce `COALESCE` or
`NOT NULL DEFAULT ''` merely to simplify scanning.

For a column type of your own, implement `sql.Scanner` and `driver.Valuer`.
`sql.ConvertAssign(scanCtx driver.ScanContext, dest any, src driver.Value)`
exposes the conversion `Rows.Scan` applies. It is meant for drivers; a `Scan` method that defers to it passes `driver.ScanContext{}`
first: `sql.ConvertAssign(driver.ScanContext{}, &m.cents, src)`.

## ORM rules when the repository already has one

| Rule | gorm form |
|---|---|
| Context on every call | `db.WithContext(ctx).Find(...)` — no bare `db.Find` |
| Select the columns | `.Select("id", "name")` or a projection struct; the default is `SELECT *` |
| No query per row | `.Preload("Customer")` or `.Joins("Customer")` instead of touching the association in a loop |
| Bounded results | `.Limit(n)` plus a keyset `Where`, not `.Offset` |
| Transactions | `db.Transaction(func(tx *gorm.DB) error { ... })`; every call inside uses `tx` |
| Not-found | `errors.Is(err, gorm.ErrRecordNotFound)` → the domain sentinel at the repository |

Generated SQL is still SQL: read it with the logger at Debug during
development, and `EXPLAIN` the ones that show up in the slow-query log.
