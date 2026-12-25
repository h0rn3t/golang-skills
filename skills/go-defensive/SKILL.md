---
name: go-defensive
description: Use when hardening Go API boundaries. Also use when checking slice/map copies, aliasing, typed nils, cleanup/defer, narrowing overflow, float equality, nil channels, time.Time and Duration values, globals, or filesystem/crypto safety. Error strategy belongs to go-error-handling.
---

# Go Defensive Programming Patterns

## Resource Routing

- `references/BOUNDARY-COPYING.md` - Read when copying slices/maps across API boundaries.
- `references/GLOBAL-STATE.md` - Read when introducing or removing package globals.
- `references/MUST-FUNCTIONS.md` - Read when deciding whether a panic-on-error helper is acceptable.
- `references/PANIC-RECOVER.md` - Read when evaluating panic, recover, or crash containment.
- `references/ARCHIVES.md` - Read when extracting a tar or zip archive.
- `references/TIME-ON-THE-WIRE.md` - Read when a `time.Duration` or `time.Time` field crosses JSON or another wire format.
- `../go-http/references/JSON-V2.md` - Read when JSON v2 changes nil collections, tags, accepted input, or compatibility at an API boundary.

## Partial initialization

Track each owned resource immediately after acquisition. Leave borrowed
resources with the caller. Start workers after setup succeeds when possible.
On failure, cancel started workers. Unblock I/O that ignores cancellation
before joining. For example, close an owned listener to release Accept.
Use a borrowed resource's agreed interrupt mechanism or arrange one before
starting work. Join workers before releasing dependencies they still use.
Release remaining owned resources once in reverse dependency order.
Continue after a close error and preserve the startup error alongside cleanup
errors. On success, transfer cleanup to the application shutdown path.

Inject failure at each acquisition and during close. Check the order and
count of releases, including a failure before the first acquisition.
Check that success keeps resources usable until shutdown. Follow
[startup deadlines](../go-context/SKILL.md#service-startup).

## Common Pitfalls

| Pitfall | Rule |
|---|---|
| Typed nil in an interface | An interface holding `*T(nil)` is non-nil. For an error, `err != nil` is true. Dereferencing the receiver panics. Declare the result as `error` and return literal `nil` on success ([go-error-handling](../go-error-handling/SKILL.md#error-types)). |
| Bare `x.(T)` assertion | Use [comma-ok](../go-interfaces/SKILL.md#type-assertions-comma-ok-idiom) unless a mismatch is a programming error that should panic. For reflection, prefer `reflect.TypeAssert[T]`. |
| `append` aliasing | Within capacity, both slices share the array. `s[:len(s):len(s)]` forces the next growing append to allocate. Existing elements still alias. Use `slices.Clone(s)` to copy ([go-data-structures](../go-data-structures/SKILL.md)). |
| Narrowing `int64` to `int32` | Check `math.MinInt32` and `math.MaxInt32` first. Out-of-range values wrap silently. |
| Float `==` | Check for nonfinite values first. Combine absolute and relative tolerances as shown below. |
| `time.Time` equality | Use `t.Equal(u)`. The `==` operator also compares the location and monotonic reading. These can differ after a JSON or database round trip or `t.In(loc)`. |
| Time as a map key | Use `t.UTC()` for insertion and lookup. It also drops the monotonic reading. Check the range before using `t.UnixNano()`. Outside 1678–2262, including `time.Time{}`, the result can be undefined and keys can collide. |
| `defer` in a loop | Extract the [loop body](../go-code-refactor/references/BEHAVIOR-TRAPS.md) for per-iteration cleanup. Deferred calls run at function exit. |
| Nil channel | Initialize channels before use. Sends and receives block forever on nil. In a `select`, use nil to disable a case deliberately ([go-concurrency](../go-concurrency/SKILL.md)). |
| Division by zero | Guard integer and float divisors. Integer division panics. Float behavior depends on the implementation. Under gc, nonzero finite values yield `±Inf` and `0/0` yields `NaN`. Comparisons with NaN except `!=` return false, so a limit check can fail silently. |
| Elapsed time | Use `start := time.Now()` and `time.Since(start)`. Calling `.UTC()`, `.In`, `.Local` or `.Round(0)` drops the monotonic reading. Wall-clock changes can then affect `end.Sub(start)`. |

**Float comparisons.** Reject `math.IsNaN` and `math.IsInf` first, or define
an infinity policy. With positive relative tolerance the formula below
accepts `1` as equal to `+Inf` and rejects `+Inf` against itself.

For finite values use
`math.Abs(a-b) <= max(absTol, relTol*max(math.Abs(a), math.Abs(b)))`.
Set `absTol` to the domain's threshold for zero. Relative tolerance alone
misses rounding near zero (`0.1+0.2-0.3`). Fixed epsilon alone fails at scale.

For money use integer minor units or `big.Rat`. Never use `float64` or
`big.Float`. In binary arithmetic ten `0.1` values can fail to sum to `1`.

---

## Copy Slices and Maps at Boundaries

Copy slices and maps at API boundaries to prevent unintended changes.
Use standard clones if their nil and capacity behavior fits the contract.

```go
d.trips = slices.Clone(trips)        // receiving; a nil argument stays nil
d.tags = append([]string{}, tags...) // receiving, when d.tags must encode as []
return maps.Clone(s.counters)        // returning; a nil map stays nil
return u.Clone()                     // *url.URL
return params.Clone()                // url.Values (deep-copies values)
```

- **Check depth.** `slices.Clone` and `maps.Clone` are shallow. Copies of
  `[]*T` and `map[K][]V` still share data. Check the documented depth of
  each type's `Clone`. Preserve that depth during style changes.
- **Check nil.** Both standard clones preserve nil. JSON v1 encodes nil as
  `null`. Keep a non-nil `append` or `make` copy for required `[]` or `{}`.

See [BOUNDARY-COPYING.md](references/BOUNDARY-COPYING.md#copy-depth-is-part-of-the-contract).

## Defer to Clean Up

Join a written file's `Close` error into a named result. It can report a
late write failure.

```go
func save(name string, r io.Reader) (err error) {
    f, err := os.Create(name)
    if err != nil {
        return err
    }
    defer func() { err = errors.Join(err, f.Close()) }()
    _, err = io.Copy(f, r)
    return err
}
```

For read-only files that fit in memory, use `os.ReadFile` or `root.ReadFile`.
For streams, defer the same `errors.Join`.

### Fallback cleanup

Use explicit `Close` for resources you own. The runtime can delay cleanup or skip it entirely.
If a new wrapper needs a fallback, prefer `runtime.AddCleanup` over `runtime.SetFinalizer`.
Keep the wrapper unreachable from both the callback and its argument, even through indirect references.
Share a concurrency-safe release operation that frees the resource at most once.
Call `Cleanup.Stop` on explicit close. It cannot cancel a callback already in the queue.
Use `runtime.KeepAlive(wrapper)` after the last underlying operation and after `Stop` to prevent premature cleanup.
Verify single release without relying on garbage collection timing.

## Struct Field Tags

> **Advisory**: Add explicit field tags to structs that are marshaled or unmarshaled.

```go
type User struct {
    Name  string `json:"name"  yaml:"name"`
    Email string `json:"email" yaml:"email"`
}
```

JSON v2 tag options (`embed`, not the experimental `inline`) are in
[JSON-V2.md](../go-http/references/JSON-V2.md).

## Time

Use `time.Time` for instants and `time.Duration` for spans in process.
Do not use raw integers in process. On the wire, use an integer with a unit in the field
name or a string parsed with `time.ParseDuration`. By default,
`encoding/json/v2` cannot marshal a duration.
See [TIME-ON-THE-WIRE.md](references/TIME-ON-THE-WIRE.md#json-fields).

### Overlap of Half-Open Periods

For periods `[From, To)`, compute the common part before you build gaps or write.
Periods that only touch have no common part.

```go
func overlap(a, b Period) (Period, bool) {
	if b.From.After(a.From) {
		a.From = b.From
	}
	if b.To.Before(a.To) {
		a.To = b.To
	}
	return a, a.From.Before(a.To)
}
```

Build each gap from the clipped edges. Test the classes the caller can receive:
apart, touching, nested and partly overlapping. Check that no write is empty,
reversed or outside the requested period.

## Avoid Mutable Globals

Inject dependencies instead of mutating globals, so tests need no global
save and restore. Prefer an argument as the smallest injection.
Pass `time.Now()` in production and a fixed instant in tests. For code that
sleeps, use the fake clock in `synctest.Test`
([GLOBAL-STATE.md](references/GLOBAL-STATE.md#injecting-time)).

## Crypto Rand

Do not use `math/rand` or `math/rand/v2` to generate keys.

```go
token := rand.Text() // crypto/rand: at least 128 bits, base32
```

Use `rand.Read(buf)` for raw key material. It never returns an error.
It crashes the program if the OS source fails.

## Confine Filesystem Access

Open paths from callers, requests, configuration or archives through
`os.Root`. Avoid `filepath.Join` plus `os.Open`. The root confines resolution
of each component. It rejects `../../etc/passwd` and escaping symlinks.
On a server, open the root once at startup. Store it on the server struct.

```go
type server struct {
    uploads *os.Root // opened once, held for the server's lifetime
}

func newServer(dir string) (*server, error) {
    uploads, err := os.OpenRoot(dir)
    if err != nil {
        return nil, err
    }
    return &server{uploads: uploads}, nil
}

func (s *server) upload(name string) ([]byte, error) {
    return s.uploads.ReadFile(name) // cannot escape dir
}

// Close releases the root's descriptor; call it after http.Server.Shutdown
// returns, or from t.Cleanup when a test builds the server.
func (s *server) Close() error {
    return s.uploads.Close()
}
```

- Check mount points, bind mounts, `/proc` and devices if the tree can contain
  them. They remain reachable inside the root. Use OS isolation if needed.
- For names you only store or compare (object keys, manifest entries), use
  `filepath.IsLocal(name)`. This check is lexical. Open files through the root.
  `filepath.Clean` keeps leading `..` components. For example,
  `filepath.Join(dir, filepath.Clean("../../etc/passwd"))` can escape `dir`.
- A child process resolves paths itself. Pass a file opened through the root
  via `cmd.Stdin` or `cmd.ExtraFiles`. Keep it open until the child exits.
  If the child needs a path, use trusted staging or OS isolation.
  `cmd.Dir` provides no confinement.

### Deletes Name What They Remove

Parse the identifier. Rebuild the name so it selects exactly one entry.

- `os.RemoveAll(filepath.Join(dir, name))` deletes `dir` for `""` or `"a/.."`.
  Even `filepath.IsLocal("a/..")` returns true.
- `root.RemoveAll` rejects `.` and `..`. If `ws` exists,
  `root.RemoveAll("ws/..")` deletes the root's contents before returning
  `invalid argument` ([compatibility notes](../go-style-core/references/COMPATIBILITY.md#patch-observations)).
- A `{id}` wildcard decodes `ws%2F..`, `%2E` and `%2E%2E` to
  `ws/..`, `.` and `..` respectively.

```go
id, err := uuid.Parse(r.PathValue("id"))
if err != nil {
    http.Error(w, "invalid workspace id", http.StatusBadRequest)
    return
}
err = s.workspaces.RemoveAll(id.String()) // a canonical UUID is one entry
```

### Archive Entries

Check each entry's name, type and size. Create parents with `root.MkdirAll`.
Reject links from the archive. Cap the total size and the entry count.
See [ARCHIVES.md](references/ARCHIVES.md) for the `archive/tar` loop and `archive/zip` checks.

## Panic and Recover

- Return errors for bad input and environmental failures, including malformed
  requests, missing files and refused connections.
- Only programming errors may panic across a package boundary. Examples
  include a forbidden argument, initialization with `MustX` or an unreachable
  `default` in a closed enum switch.
- Recover internal control-flow panics at the package boundary. Return an error.
- `net/http` only recovers in the handler goroutine. Recover in a deferred
  function in each new goroutine if its panic must not end the process.
- If callers share one external call and the contract promises them an error
  after a panic, recover around that call only, in the goroutine that makes it.
  A wider `recover` hides bugs of the cache itself. Without that promise, state
  the precondition that the call must not panic.

See [PANIC-RECOVER.md](references/PANIC-RECOVER.md).

## Must Functions

Use panic-on-error `Must` functions **only** at initialization with values
fixed at build time. Examples include `regexp.MustCompile` on a literal and
`template.Must` on an embedded template. Never call a `Must` function on runtime
files, environment values or request data. See [MUST-FUNCTIONS.md](references/MUST-FUNCTIONS.md)
for examples and exceptions.

---

## Related Skills

- [go-error-handling](../go-error-handling/SKILL.md): wrapping, sentinels, and typed errors at boundaries; this skill owns panic versus return.
- [go-interfaces](../go-interfaces/SKILL.md): compile-time interface assertions.
- [go-style-core](../go-style-core/SKILL.md): the `iota` block and whether zero is a valid member.
- [go-security](../go-security/SKILL.md): untrusted values: injection, SSRF, secrets, TLS; this skill owns the `os.Root` and `crypto/rand` forms.
