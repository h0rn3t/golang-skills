# Test patterns

> Sources: Go 1.27 standard library and linked owner guidance.
> Authority: project policy and examples.
> Last verified: 2026-12-24

### Golden files

If exact bytes are required and too long for a literal, store `want` in
`testdata/<name>.golden`. Examples include rendered reports, generated code
and command output. Require an explicit flag for writes.

```go
var update = flag.Bool("update", false, "rewrite testdata/*.golden from current output")

func TestRender(t *testing.T) {
	got := Render(order)
	golden := filepath.Join("testdata", "order.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("Render(order) differs from %s:\n got: %q\nwant: %q", golden, got, want)
	}
}
```

Use `go test -update` to record current output. Check the first recording
by hand. Treat every later rewrite as a change to expected output.
[Review the diff](../../go-linting/SKILL.md#holding-the-bar).

If both implementations still run during a port or rewrite, prefer a fuzz
target. Give both implementations the same input. Compare the results.

---

### Parallel comparisons

When go-cmp is already available, use a literal oracle for independent cases.

```go
func TestFields(t *testing.T) {
    for _, tc := range []struct {
        name, input string
        want        []string
    }{
        {"spaces", "a  b", []string{"a", "b"}},
        {"tabs", "a\tb", []string{"a", "b"}},
    } {
        t.Run(tc.name, func(t *testing.T) {
            t.Parallel()
            if diff := cmp.Diff(tc.want, strings.Fields(tc.input)); diff != "" {
                t.Errorf("Fields(-want +got)\n%s", diff)
            }
        })
    }
}
```

### Fake time

```go
func TestDeadline(t *testing.T) {
    synctest.Test(t, func(t *testing.T) {
        ctx, cancel := context.WithTimeout(t.Context(), time.Second)
        defer cancel()
        synctest.Sleep(time.Second)
        if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
            t.Fatalf("deadline error = %v", ctx.Err())
        }
    })
}
```

### Partial failure

If an operation makes two writes without a transaction, make the second write
fail. Check the returned error, the state after the first write and the data of
another owner. Take the expected state from the contract. If the contract does
not define it, report that gap instead of copying what the code does.

Here the contract stores the new password first and then ends the sessions.

```go
func TestChangePasswordSessionsDown(t *testing.T) {
	errDown := errors.New("sessions down")
	db := newMemDB() // ann and bob each have password "old" and one session
	db.endErr = errDown
	err := NewAccounts(db).ChangePassword(t.Context(), "ann", "old", "new")
	if !errors.Is(err, errDown) {
		t.Errorf("ChangePassword() error = %v, want %v: ann must learn that old sessions remain", err, errDown)
	}
	if got := db.password["ann"]; got != "new" {
		t.Errorf("ann's password = %q, want %q", got, "new")
	}
	if got := db.sessions["bob"]; got != 1 {
		t.Errorf("bob's sessions = %d, want 1", got)
	}
}
```
