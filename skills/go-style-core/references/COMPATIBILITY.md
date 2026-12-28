# Go Compatibility Policy

> Sources: Go release notes; `$(go env GOROOT)/api/go1.NN.txt`; `go tool fix help`; `go tool vet help`
> Authority: normative
> Last verified: 2026-12-09

Baseline for all skills in this repository: **Go 1.27**.

Require Go 1.27 or later for both the toolchain and the module's `go` directive.
The baseline provides every API and language form named in these skills.
Omit per-release markers, release history and fallbacks for older versions.

## Contents

- [Verifying a claim](#verifying-a-claim)
- [Which version governs](#which-version-governs)
- [Language features](#language-features)
- [Standard-library APIs](#standard-library-apis)
- [Fallback policy](#fallback-policy)
- [When a new Go release lands](#when-a-new-go-release-lands)

## Verifying a claim

Verify claims against the installed toolchain.

```bash
go version                                            # go1.27 or later
grep -rn "CutLast" "$(go env GOROOT)/api/go1.27.txt"  # an API is in the toolchain
go doc encoding/json/v2                               # whether it is reachable
go tool fix help                                      # available modernizers
go tool vet help                                      # available vet analyzers
```

## Which version governs

Read the `go` directive in the module's `go.mod` to determine the language version.
The `toolchain` line, `GOTOOLCHAIN` and the installed Go select the compiler only.

If the directive is below `go 1.27`, check for two failures.
The compiler rejects a newer language form with
`requires go1.NN or later (-lang was set to go1.MM; check go.mod)`.
The `go vet` analyzer `stdversion` reports a newer library symbol.

Do not rewrite code into older forms. Propose `go mod edit -go=1.27.0` as
a separate change. Get the user's agreement before raising the directive
(`skills/go-code-refactor/references/MODERNIZATION.md`, Tier 3).
For new or edited lines, follow Write Current Go in
`skills/go-style-core/SKILL.md` and the replacement table in
`skills/go-code-refactor/references/OVER-ENGINEERING.md`.

## Language features

| Feature | Notes |
|---|---|
| Generic methods (`func (s *S) Get[T any](...)`) | Methods may declare their own type parameters |
| Promoted fields in keyed struct literals | Direct initialization through embedded value fields; `go fix` analyzer `embedlit`; pointer embedding and overlapping enclosing/promoted fields are excluded |
| Function type inference in all assignments, conversions, and composite-literal elements | `S{f: id}` and `T(id)` infer `id`'s type arguments from the target |
| `new(expr)` — allocate and initialize in one expression | `p := new(compute())`; `go fix` analyzer `newexpr` rewrites `&v` pointer helpers and their calls |
| Generic type aliases | `type Set[T comparable] = map[T]struct{}` |
| `tool` directive in `go.mod`, run with `go tool <name>` | Tracked tool dependencies; replaces a `tools.go` of blank imports |
| Per-iteration loop variables | The `x := x` capture line in a `range` loop is dead and the `go fix` analyzer `forvar` removes it; in a three-clause loop it stays when the body assigns the copy |
| `range` over integer and over function iterators | `for i := range n`, `for v := range seq` |
| `min`, `max`, `clear` builtins | `go fix` analyzer `minmax` |
| `any` as the spelling of `interface{}` | Predeclared alias; `go fix` analyzer `any` |

## Standard-library APIs

Only entries a skill actually recommends are listed. Anything else is out of
scope for this repository.

| API | Replaces |
|---|---|
| `uuid` (`New`, `NewV4`, `NewV7`, `Parse`, `MustParse`, `Nil`, `Max`, `Compare`) | `github.com/google/uuid` for the common cases |
| `encoding/json/v2` + `encoding/json/jsontext` | `encoding/json` for new code that needs its semantics or streaming; `encoding/json` itself runs on the v2 implementation (a struct passed by value allocates once more than by pointer; `GOEXPERIMENT=nojsonv2` swaps in the old implementation and removes `encoding/json/v2` and `jsontext` from the build), so the import is not a speed change |
| `httptest.NewTestServer(tb, handler)` (in-memory through `srv.Client()`; loopback after `srv.Start()`; without `Start`, `srv.URL` is `http://example.com` once `Client()` runs, so any other client reaches the real host) | `httptest.NewServer` + `defer srv.Close()` |
| `synctest.Sleep` | Real sleeps inside `synctest.Test` bubbles |
| `strings.CutLast`, `bytes.CutLast` | `LastIndex` + manual slicing |
| `url.URL.Clone`, `url.Values.Clone` | Hand-written deep copies at boundaries |
| `http.Server.MaxHeaderValueCount` (default `DefaultMaxHeaderValueCount` = 500) | Custom header-count guards |
| `http.Server.DisableClientPriority` | A custom HTTP/2 write scheduler installed only to ignore client priority |
| `hash/maphash.ComparableHasher[T]`, `maphash.Hasher[T]` | Hand-rolled hash/equality pairs for generic containers |
| `math/rand/v2.(*Rand).N` | `rand.N` package function when you need an explicit source |
| `crypto/mldsa`, `crypto.MLDSAMu` | Post-quantum signatures |
| `database/sql/driver.RowsColumnScanner` | Per-column driver scanning |
| `database/sql.ConvertAssign` | Reimplementing `Rows.Scan`'s conversions in a custom `sql.Scanner` |
| `errors.AsType[T](err) (T, bool)` | `errors.As` with a declared target variable; `go fix` analyzer `errorsastype` |
| `slog.NewMultiHandler(handlers...)` | Hand-written fan-out handlers |
| `testing.TB.ArtifactDir()` | Ad-hoc temp dirs for test output that must survive the run |
| `bytes.Buffer.Peek` | Read-then-unread dances |
| `crypto/hpke` (`Seal`, `Open`, `MLKEM768X25519`) | A hand-assembled KEM + KDF + AEAD for public-key encryption; `rsa.EncryptPKCS1v15` in new formats |
| `sync.WaitGroup.Go(func())` | `wg.Add(1)` / `go func(){ defer wg.Done() }()`; `go fix` analyzer `waitgroupgo` |
| `testing/synctest.Test`, `synctest.Wait` | Sleep-based waits in concurrency tests |
| `slog.GroupAttrs(key, attrs...)` | `slog.Group` with `any` varargs |
| `http.NewCrossOriginProtection()` | Hand-rolled CSRF origin checks |
| `runtime.SetDefaultGOMAXPROCS()` | Manual `GOMAXPROCS` math; the default is cgroup-aware, rounds a fractional CPU limit up, and stays at 2 or more on a machine with two CPUs or more |
| `reflect.TypeAssert[T](v)` | `v.Interface().(T)`, which allocates |
| `os.Root.ReadFile`, `MkdirAll`, `RemoveAll` (and the other `Root` file methods) | Opening through the root and reading or walking by hand |
| `runtime/trace.FlightRecorder` | A continuous full trace kept only to catch a rare event |
| `testing.TB.Output()`, `TB.Attr()` | Output of a logger or command under test written to stdout/stderr (`slog.NewTextHandler(t.Output(), nil)`; `fmt.Println` in a test is `t.Log`), untyped metadata in failure text |
| `b.Loop()` | `for i := 0; i < b.N; i++`; the loop body is inlined as ordinary code; a benchmark that uses `b.N` inside the loop or sizes a fixture by it is restructured (`b.N` is 0 inside the loop) |
| `t.Context()` | `context.Background()` in tests; `go fix` analyzer `testingcontext` rewrites only `context.WithCancel` with `defer cancel()` |
| `crypto/rand.Text()` | Manual random-string generation |
| `cipher.NewGCMWithRandomNonce` | Manual random nonce generation/prefixing for AES-GCM in new formats |
| `os.Root`, `os.OpenRoot` | Path-traversal-prone `filepath.Join` + `os.Open` |
| `strings.SplitSeq`, `FieldsSeq`, `Lines` (and `bytes`) | `Split` followed by a `range` over the slice |
| `omitzero` struct tag option | A pointer field or custom marshaler used only to omit a zero struct (`omitempty` never calls `IsZero`); on an existing field the wire changes |
| `slog.DiscardHandler` | Hand-written no-op handlers |
| `t.Chdir()` | `os.Chdir` plus a restore in cleanup |
| `crypto/pbkdf2`, `crypto/hkdf`, `crypto/sha3` | `golang.org/x/crypto` for the same primitives |
| `rand.New(rand.NewPCG(...))` from `math/rand/v2` | A fixed sequence in new code. Top-level `math/rand.Seed` is a no-op (GODEBUG `randseednop`). To keep the sequence of an existing seed, use `math/rand.New(rand.NewSource(k))` |

Use these baseline features without a version note.

- **Language and types** — `any`, `sql.Null[T]`, `reflect.TypeFor`.
- **Text** — `strings.Cut`, `CutPrefix`, `CutSuffix`, `strings.Clone`,
  `bytes.Clone`, `fmt.Appendf` and the `strings` and `bytes` `*Seq` forms.
- **Concurrency** — `atomic.Bool`, `atomic.Int64`, `atomic.Pointer[T]`,
  `sync.OnceFunc`, `OnceValue` and `OnceValues`. The garbage collector
  can reclaim an unreferenced `time.Tick` ticker.
- **Errors and context** — `errors.Join`, `context.WithCancelCause`,
  `Cause`, `AfterFunc`, `WithoutCancel`, `WithTimeoutCause` and `WithDeadlineCause`.
- **Collections** — `cmp.Ordered`, `cmp.Compare`, `cmp.Or` and the `slices`
  and `maps` packages. These include `Index`, `Max`, `Min`, `Reverse`, `Compact`,
  `Clip`, `Concat`, `Backward` and `maps.DeleteFunc`. Iterator APIs include
  `All`, `Keys`, `Values`, `Collect`, `Sorted`, `AppendSeq` and `iter.Seq`.
- **HTTP** — `http.ServeMux` method and wildcard patterns with `r.PathValue`
  and `r.Pattern`, plus `http.ServeFileFS` and `http.FileServerFS`.
- **Random numbers** — `math/rand/v2` with `IntN`, `N` and `NewPCG`.
- **Diagnostics** — `log/slog`, `slogtest.Run` and `debug.SetCrashOutput`.

### Deprecated APIs and replacements

The [modernization catalog](../../go-code-refactor/references/MODERNIZATION.md#deprecated-apis-and-replacements)
owns the replacement table, deprecation versions, and risk conditions. It ships
inside the skill so these rules remain available in skill-only installations.

## Fallback policy

None below the baseline. For features available in Go 1.27 or earlier, omit version
qualifiers. Avoid "on
older Go, do X", "at a `go 1.NN` directive", and "(Go 1.NN+)". An API newer than the
baseline is the one exception: mark it `(Go 1.NN+)` inline and give the
baseline form beside it until the baseline moves.

## When a new Go release lands

1. `grep` the new `api/go1.NN.txt` in `GOROOT` for packages this repository
   recommends.
2. `go tool fix help` — new modernizers usually mean an obsolete pattern in a
   skill.
3. Until the baseline moves, a new API appears only with its `(Go 1.NN+)`
   marker. Moving the baseline updates the sentence above, drops those markers,
   and deletes any fallback they carried.
4. Bump `go-version` in `.github/workflows/validate-skills.yml` and the `go`
   directive in `evals/go.mod` and `hooks/helper/go.mod`.
5. Add a regression assertion in `evals/eval_test.go` so the new guidance
   cannot silently rot.

## Patch observations

These are historical observations from the skill examples. Recheck behavior
on the target patch before attributing a failure to the toolchain.

- go1.27.1 through at least go1.27.5: a noncanonical deletion target can
  affect contents before returning an error. Do not assume a later patch fixes
  it. Validate a single path component.
  See the [upstream Root implementation](https://go.dev/src/os/root.go).
- go1.27.1: conflicting fixes could be reported without a write. Verify
  the diff after applying one analyzer at a time
  ([upstream command](https://pkg.go.dev/cmd/go#hdr-Update_packages_to_use_new_APIs)).
