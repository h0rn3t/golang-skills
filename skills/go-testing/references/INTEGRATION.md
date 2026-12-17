# Go Testing: Integration and Advanced Patterns

> Sources: source/google-go-styleguide/best-practices.md (Test Structure, Test Doubles); https://pkg.go.dev/testing#hdr-Main
> Authority: advisory
> Last verified: 2026-10-01

TestMain, acceptance testing, real transports, and a real database in tests.

## Contents

- [TestMain](#testmain)
- [Acceptance Testing](#acceptance-testing)
- [Use Real Transports](#use-real-transports)
- [Real Databases](#real-databases)
- [Common Mistakes](#common-mistakes)

---

## TestMain

> **Source**: Google Go Style Guide (best-practices)

Prefer scoped helpers or `t.Cleanup`. Use `func TestMain(m *testing.M)`
only if all package tests need the same setup and teardown, such as a shared database.

```go
var db *sql.DB

func TestInsert(t *testing.T) { /* uses db */ }
func TestSelect(t *testing.T) { /* uses db */ }

func TestMain(m *testing.M) {
    d, err := setupDatabase(context.Background())
    if err != nil {
        log.Fatal(err)
    }
    defer func() {
        if err := d.Close(); err != nil {
            log.Fatalf("close database: %v", err)
        }
    }()
    db = d
    m.Run()
}
```

- Return from `TestMain`. Let deferred `Close` run. The test wrapper then
  passes the result of `m.Run` to `os.Exit` (`go doc testing`).
- Write setup failures to stderr with `log.Fatal`.
- Reset global state after each test that changes it.

---

## Acceptance Testing

A reusable suite that checks an implementation of your interface as a black
box (`chesstest.ExercisePlayer`) is a validation API:
[VALIDATION-APIS.md](VALIDATION-APIS.md) owns the pattern.

---

## Use Real Transports

> **Source**: Google Go Style Guide (best-practices)

When testing component integrations over HTTP or RPC, prefer real transport
round-trips over hand-implemented client mocks:

```go
func TestAPIIntegration(t *testing.T) {
    srv := httptest.NewTestServer(t, newFakeHandler())
    httpClient := srv.Client() // starts the in-memory server and fills srv.URL
    client := api.NewClient(httpClient, srv.URL)
    result, err := client.GetUser(t.Context(), "user-123")
    if err != nil {
        t.Fatalf("GetUser(%q) error = %v", "user-123", err)
    }
    if result.Name != "Test User" {
        t.Errorf("GetUser(%q).Name = %q, want %q", "user-123", result.Name, "Test User")
    }
}
```

Use the production client with a test server. `httptest.NewTestServer`
registers cleanup in both modes.

- Prefer a constructor that accepts an `*http.Client`. Pass `srv.Client()`.
  Only that client reaches the in-memory network inside or outside a
  `synctest` bubble. The URL alone can send another client to the real
  `http://example.com`.
- If the code creates its own client, call `srv.Start()` immediately after
  `NewTestServer`. Pass the loopback URL (`127.0.0.1`).
  Do this before any `srv.Client()` call. Once `Client()` starts the
  in-memory server, `Start` panics with `Server already started`.

---

## Real Databases

A test that needs a database runs against a real one — a container or a CI
service — in a file behind the `integration` build tag, and skips when no
database is configured:

```go
//go:build integration

package store_test

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // registers "pgx" in this test binary; main's import does not reach it
)

// openTestDB opens the database named by TEST_DATABASE_URL and skips the test
// when it is unset.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	if err := db.PingContext(t.Context()); err != nil {
		t.Fatalf("ping the test database: %v", err)
	}
	return db
}
```

Run it with `go test -tags integration -race ./...`. The packages' test
binaries run in parallel (`-p` defaults to GOMAXPROCS) against the one
`TEST_DATABASE_URL`: give each test its own schema or keys only it writes, or
run the set with `-p 1`. A skip is not a pass:
`go test -v` prints `--- SKIP` with the reason. Without `-v`, a package whose
tests all skipped prints `ok` (and a package `"Action":"pass"`): report the run
as skipped unless `-v` shows `--- PASS` for the database tests.

---

## Common Mistakes

### Calling os.Exit directly in TestMain

`os.Exit` terminates the process immediately — deferred cleanup functions never
run. Return from `TestMain` instead; the test wrapper exits with the code
`m.Run` returned:

```go
// Bad: defers won't run
func TestMain(m *testing.M) {
    setup()
    defer cleanup()
    os.Exit(m.Run()) // cleanup() never executes
}

// Good: cleanup runs, then the wrapper exits with m.Run's code
func TestMain(m *testing.M) {
    setup()
    defer cleanup()
    m.Run()
}
```

### Returning before m.Run

A `TestMain` that returns without calling `m.Run` runs no test, and the
package still reports `ok` with exit 0; `go vet` says nothing. When setup is
missing, `log.Fatal` fails the package; when the tests may skip without it,
record the reason and let each test call `t.Skip`:

```go
var (
    db    *sql.DB
    dbErr error // a test that needs db calls t.Skip(dbErr) when it is set
)

func TestMain(m *testing.M) {
    db, dbErr = openSharedDB()
    m.Run()
}
```
