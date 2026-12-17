# Test Organization Reference

> Sources: source/google-go-styleguide/best-practices.md (Test Doubles, Test Structure); source/google-go-styleguide/decisions.md (Test packages); `testing` and `github.com/stretchr/testify` docs (Assertion Objects in Subtests)
> Authority: advisory
> Last verified: 2026-10-30

---

## Contents

- [Test Double Types](#test-double-types)
- [Test Double Naming Conventions](#test-double-naming-conventions)
- [Standalone Test Helper Packages](#standalone-test-helper-packages)
- [Test Packages](#test-packages)
- [Setup Scoping](#setup-scoping)
- [Assertion Objects in Subtests](#assertion-objects-in-subtests)

## Test Double Types

| Double | Purpose | State? | Verifies calls? |
|--------|---------|--------|-----------------|
| Stub   | Returns canned data | No | No |
| Fake   | Working but simplified implementation | Yes | No |
| Spy    | Records calls for later inspection | Yes | Yes |

Prefer fakes over mocks for readability and to avoid mock frameworks.
Use spies only for side effects such as an analytics event.

Match the real store's contract in each fake. A weaker fake can hide an
integration failure.

- Return the same sentinel errors (`ErrNotFound` below, never `nil, nil`).
- Populate fields such as ID and `CreatedAt` even if this test ignores them.
- Preserve copy and ordering semantics.

```go
// Fake: Working in-memory implementation
type FakeUserStore struct {
    users map[string]User
}

func (f *FakeUserStore) GetUser(id string) (*User, error) {
    u, ok := f.users[id]
    if !ok {
        return nil, ErrNotFound
    }
    return &u, nil // a copy: an edit reaches the store only through SaveUser
}

func (f *FakeUserStore) SaveUser(u *User) error {
    f.users[u.ID] = *u
    return nil
}

// Spy: Records calls for later assertion
type SpyEmailSender struct{ Sent []string }

func (s *SpyEmailSender) Send(to, body string) error {
    s.Sent = append(s.Sent, to)
    return nil
}
```

---

## Test Double Naming Conventions

> **Advisory**: Follow consistent naming for test doubles (stubs, fakes, spies).

**Package naming**: Create a `*test` package alongside production code (e.g.,
`creditcardtest` for package `creditcard`, `fakeauthservice` for a standalone
fake service).

```go
// Good: In package creditcardtest

// Single double — use simple name
type Stub struct{}
func (Stub) Charge(*creditcard.Card, money.Money) error { return nil }

// Multiple behaviors — name by behavior
type AlwaysCharges struct{}
type AlwaysDeclines struct{}

// Multiple types — include type name
type StubService struct{}
type StubStoredValue struct{}
```

**Local variables**: Prefix test double variables with the double type for
clarity at the call site:

```go
// Good: Double type is immediately visible
spyCC := &creditcardtest.Spy{}
stubDB := &dbtest.Stub{Balance: 100}

// Bad: Ambiguous — is this real or a double?
cc := &creditcardtest.Spy{}
db := &dbtest.Stub{Balance: 100}
```

---

## Standalone Test Helper Packages

Create a standalone test helper package if any condition applies.

- Several packages use the same double.
- The helper contains enough logic to need its own tests.
- Interface implementers need a shared acceptance suite.

| Pattern | When to use | Example |
|---------|-------------|---------|
| `footest` | General test helpers for package `foo` | `creditcardtest`, `usertest` |
| `fakeX` | Standalone fake service package | `fakeauthservice`, `fakestorage` |

```go
package usertest

func NewFakeStore(t *testing.T, users ...*user.User) *FakeUserStore {
	t.Helper()
	store := &FakeUserStore{users: make(map[string]user.User)}
	for _, u := range users {
		store.users[u.ID] = *u
	}
	return store
}
```

Export constructors that accept `*testing.T` so they can call `t.Helper()` and
`t.Cleanup()`.

---

## Test Packages

If a black-box test (`package foo_test`) needs an unexported symbol, create
`export_test.go` in `package foo` (not `foo_test`) that exposes it. Use this
sparingly.

---

## Setup Scoping

Use `TestMain` only as a last resort (see [INTEGRATION.md](INTEGRATION.md)).

## Assertion Objects in Subtests

An `assert.New(t)` or `require.New(t)` bound to the parent `t` and used inside `t.Run` fails the
wrong test. Through `assert` the failure lands on the parent and the subtest
stays green; the tell in `-v` output is a parent FAIL over subtests that all
PASS. A `require` through it calls `FailNow` on the parent from the
subtest's goroutine; the tell is `subtest may have called FailNow on a
parent test`; under `t.Parallel` subtests the binary dies instead with
`panic: test executed panic(nil) or runtime.Goexit`. Build it from the
subtest's own `t`.
