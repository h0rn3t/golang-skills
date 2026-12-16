# Test patterns

> Sources: Go 1.27 standard library and linked owner guidance.
> Authority: project policy and examples.
> Last verified: 2026-12-16

### Golden files

When exact bytes are the contract and too long for a literal (a rendered
report, generated code, a command's output), `want` lives in
`testdata/<name>.golden` and is rewritten only behind a flag:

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

`go test -update` records what the code does, so the first golden file is
checked by hand like any other `want`, and each later rewrite is a change to
expected output reviewed in the diff
([Holding the Bar](../../go-linting/SKILL.md#holding-the-bar)). When an old
implementation still runs beside the new one (a port, a rewrite), a fuzz target
that feeds both the same input and compares the results is the stronger oracle.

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
