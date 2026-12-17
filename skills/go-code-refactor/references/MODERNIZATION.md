# Modernization Catalog

> Sources: `$GOROOT/api/go1.2*.txt`; `go tool fix help`; Go spec; package docs; JetBrains go-modern-guidelines `guidelines.json` at `155dc7c` (all 54 items cross-checked 2026-09-13; the write-time card is go-style-core's Current Go Idiom Card)
> Authority: normative for tier placement; project policy for what may ride in a refactor
> Last verified: 2026-10-26

Check version claims against the installed toolchain using [COMPATIBILITY.md](../../go-style-core/references/COMPATIBILITY.md).
For existing code, work Tier 1, then conditional Tier 2; report Tier 3 changes
separately. For new code, use the [stdlib table](OVER-ENGINEERING.md#reach-for-what-go-ships)
and the required contract rather than refactor equivalence.

## Contents

- [Start with `go fix`](#start-with-go-fix)
- [Tier 1 — safe swaps](#tier-1--safe-swaps)
- [Tier 2 — safe with a condition](#tier-2--safe-with-a-condition)
- [Tier 3 — report, don't apply](#tier-3--report-dont-apply)
- [Deprecated APIs and replacements](#deprecated-apis-and-replacements)
- [Toolchain shifts that break tests on their own](#toolchain-shifts-that-break-tests-on-their-own)
- [Tools worth running once](#tools-worth-running-once)

## Start with `go fix`

Check the [scope](../SKILL.md#3-scope-mechanical-modernization) before applying default `go fix` hunks.

- Tier 2 — Keep `hostport` only if IPv6 cannot reach the code. Otherwise use `-hostport=false`.
- Tier 2 — Keep `omitzero` only if every marshaler for the type uses `encoding/json` v1. Otherwise use `-omitzero=false`.
- Tier 3 — Flag `waitgroupgo` if a `return`, recovered panic or `runtime.Goexit` can skip a trailing `wg.Done()`. The old `Wait` hung. The new one returns.
- Tier 3 — Flag `slicessort` for floats that can include NaN. `slices.Sort` puts NaN first. `sort.Slice` with `<` could leave the slice unsorted.

Use `go tool fix help` as the authority. The table supplements the
[idiom card](../../go-style-core/SKILL.md#current-go-idiom-card).

| Analyzer | Rewrites to |
|---|---|
| `newexpr` | A `&v` pointer helper (`func intPtr(v int) *int { return &v }`) and its calls become `new(v)` / `new(4)`; a temp-then-address form stays a hand edit |
| `slicesbackward` | `for i, v := range slices.Backward(s)` instead of a backward index loop |
| `unsafefuncs` | `unsafe.Add(p, n)` instead of `unsafe.Pointer(uintptr(p) + n)` |
| `omitzero` | Deletes `omitempty` from a struct-typed field: a no-op under `encoding/json` v1, a wire change under `encoding/json/v2`, whose `omitempty` omits a struct that encodes as `{}`; the `omitzero` tag it offers instead omits a zero struct, a behavior change `go fix` does not apply |

The x/tools `modernize` suite has its own version. It includes `appendclipped` and
`slicesdelete`. Neither analyzer belongs to `go fix`. These changes can alter
nilness or zero the old slice tail. Never classify them as behavior-preserving
swaps. Check the installed tool's help before naming
flags. Report incorrect fixes; do not silently discard them.

## Tier 1 — safe swaps

The [idiom card](../../go-style-core/SKILL.md#current-go-idiom-card) gives each
form and its trap. Each entry below gives the conditions that preserve existing
behavior. It also names the `go fix` analyzer where one exists.

- **`new(expr)`**: a hand edit, only where the temp has no other use;
  `go fix -newexpr` rewrites only `func ptr(x T) *T { return &x }` helpers and
  their calls.
- **`errors.AsType[T]`** matches the same errors as `errors.As`.
  If the match fails, `errors.As` leaves the target unchanged.
  `errors.AsType[T]` returns the zero value.
  Replace the call directly only if both conditions hold.
  1. The code declares the target for this call.
  2. The code reads the target only after a match.

  If the code reads a prior value after a failed match, preserve it explicitly or keep `errors.As`.
  `T` must implement `error`. For a target such as `interface{ Timeout() bool }`,
  embed `error` or keep `errors.As`. Analyzer: `go fix -errorsastype`.
- **`wg.Go`**: preserve goroutine count and `Add`-before-start. If the old code
  calls `Add` inside the goroutine, fixing that race is Tier 3. The
  same applies if an early `return` skips a trailing `wg.Done()`. The `go fix`
  tool rewrites it anyway. `go fix -waitgroupgo`.
- **`strings.Cut`, `bytes.Cut`, and `CutLast`**: without the separator these
  functions return `(s, "", false)`. Check what the old `-1` branch returned
  before folding it into `ok`. Anything other than `(s, "")` needs an explicit `if
  !ok`. A last-segment split modeled on `filepath.Split`
  returned `("", s)`: unguarded, `CutLast` swaps the halves on an input
  without the separator.
- **Redundant type arguments in a conversion or a composite-literal
  element**: `Folder(combine[int])` becomes `Folder(combine)` and
  `S{f: combine[int]}` becomes `S{f: combine}`, as a call argument
  (`Fold(xs, combine)`) already infers.
- **`strings.SplitSeq`, `FieldsSeq`, `FieldsFuncSeq`**: only when the
  slice is not indexed, re-ranged, or kept — otherwise it is a rewrite, not a
  swap. `strings.Lines` is **not** a drop-in: it keeps each trailing newline.
- **`for i := range n`**: only when the body does not mutate `i` or
  `n`; `range n` evaluates `n` once. `go fix -rangeint`.
- **Delete `x := x`**. The `go fix -forvar` analyzer rewrites only `range` loops.
  In a three-clause loop, delete the copy only if the body never assigns to it.
  The copy protects the loop counter from those writes.
- **`min`, `max`, `clear`**: float helpers need a NaN and signed-zero
  check first. Replace a delete loop with `clear(m)` only if no key can contain a NaN. Check
  arrays, structs, and interfaces too. The loop cannot delete a NaN key, but
  `clear` can. That change is a Tier 3 fix. Neither shrinks
  the table ([go-data-structures](../../go-data-structures/SKILL.md#map-capacity-after-a-burst)). `go fix -minmax`.
- **`cmp.Or`**: not for expensive or side-effecting fallbacks.
- **Test-only conveniences**: `t.Context()`, `t.Chdir()`, `slog.DiscardHandler`,
  `b.Loop()`, `synctest.Sleep`. Preserve what the test observes — cancellation and cleanup timing, clock behavior.
  `httptest.NewTestServer` is Tier 2. See [go-testing](../../go-testing/SKILL.md).

### `url.URL.Clone` / `url.Values.Clone`

Use only when documented depth matches the contract; `url.Values.Clone` copies
its value slices, unlike `maps.Clone`. Treat a shallow-to-deep swap as a Tier 3
semantic fix with a contract test, not a behavior-preserving cleanup. `Clone`
returns nil for nil, where a copy loop over `make` returned a writable map:
`out := v.Clone(); if out == nil { out = url.Values{} }` keeps that. See the [go-defensive copy-depth rule](../../go-defensive/references/BOUNDARY-COPYING.md#copy-depth-is-part-of-the-contract).

### `slices` and `maps` over hand-rolled loops

```go
// before
keys := make([]string, 0, len(m))
for k := range m { keys = append(keys, k) }
sort.Strings(keys)

// after — nil result permitted
keys := slices.Sorted(maps.Keys(m))

// after — original non-nil empty result is observable
keys := slices.AppendSeq(make([]string, 0, len(m)), maps.Keys(m))
slices.Sort(keys)
```

Check nilness and capacity before replacing any collection loop or copy.
**Preserve sort stability.** Equal keys can expose a change in output order. Both
`sort.Slice` and `slices.SortFunc` are unstable. Use `slices.SortStableFunc` for a
stable sort.

## Tier 2 — safe with a condition

- **`errors.Join` over a text aggregate.** Verify error text, nil
  behavior, and the exposed error tree. Even with identical text, `Join` can
  make `errors.Is`/`errors.AsType` match causes previously hidden by the string.
  Apply only when all observable error behavior is preserved; otherwise Tier 3.
- **`errors.Is(err, X)` over `err == X`; `errors.AsType[*T](err)` over
  `err.(*T)`.** Identical only when no producer wraps `X` or the `*T` and no
  error in the chain has an `Is` or `As` method. Otherwise the swap starts
  matching errors the old comparison missed, which is a bug fix: Tier 3, as
  [PLAYBOOK.md](PLAYBOOK.md#5-error-handling-in-an-existing-codebase) lists it.
- **`net.JoinHostPort` over `fmt.Sprintf("%s:%d", host, port)`.** IPv4 addresses and
  hostnames give identical results. The old form produces an
  unusable IPv6 address. If IPv6 can reach this code, classify the swap as a Tier
  3 **bug fix**. By default, `go vet` and `go fix` (`hostport`) check addresses in `net.Dial` and
  `(*net.Dialer).Dial`. For `net.DialTimeout`, they catch a variable but miss an
  inline `fmt.Sprintf` argument. Search for `"%s:%d"` there and in `DialContext`,
  `net.Listen`, `http.Server.Addr`, and URLs.
- **`os.Root` over `os.Open` with path joining.** `os.Root` refuses paths that
  escape the directory, including via symlinks. That is the point, and it is a
  behavior change wherever an escaping path currently succeeds.
- **`runtime.AddCleanup` over `runtime.SetFinalizer`.** Better for new code, but
  cleanup timing and cycle behavior differ. Fine for a finalizer that only frees
  a resource; not fine when ordering is relied on.
- **`testing/synctest`** for concurrency tests. Additive, and it makes flaky
  time-based tests deterministic — but it virtualizes the clock inside the
  bubble, so a test that measured real durations behaves differently.
- **`httptest.NewTestServer(t, h)` over `httptest.NewServer(h)`.**
  The server is in memory and only `srv.Client()` reaches it. `srv.URL` is `""`
  until `Client()` runs and `http://example.com` afterward. Any
  other client sends the request to the real host. This includes clients that the
  code under test creates. Condition: every request goes through `srv.Client()`. Code that
  dials `srv.URL` with its own client calls `srv.Start()` first, which listens
  on loopback and sets `srv.URL` to that address.
- **Generic methods.** A package-level helper that conceptually belongs to one
  type can live on it: `stream.Map(s, f)` becomes
  `s.Map(f)`. Condition: the helper is unexported or the package is internal —
  moving or renaming an exported function is Tier 3. Generic methods still
  cannot satisfy interfaces ([go-interfaces](../../go-interfaces/SKILL.md)).
- **`(*big.Int).Divide(x, y, r, mode)`** over `QuoRem` plus a sign
  fix-up. Match the old rounding mode. `Trunc` matches `QuoRem`. For a positive divisor,
  `Floor` matches `DivMod`. The `big.Round` mode rounds half to even (5/2 gives 2,
  7/2 gives 4). Money usually requires half up.
- **`bytes.Buffer.Peek(n)`** over `buf.Bytes()[:n]`. Condition: the
  old code never ran with fewer than `n` bytes buffered, where the slice
  panicked and `Peek` returns the short slice with `io.EOF`.
- **`slog.GroupAttrs`** replacing a manually built group. Same output; verify
  the attribute order your handler emits.

## Tier 3 — report, don't apply

Genuinely better and genuinely observable. List them in the findings with a
one-line rationale so the user can schedule them.

- **`omitzero` over `omitempty`.** Clearer intent, finally omits a
  zero `time.Time` — and changes the JSON on the wire.
- **Migrating call sites to `encoding/json/v2`.** A saner API,
  not a speed change (v1 already runs on the v2 engine), and v2 defaults are
  stricter, so it changes what parses.
- **Stdlib `uuid`** replacing `github.com/google/uuid`. Deletes a
  dependency, but the APIs differ so every call site moves. Usually a small
  mechanical PR once approved. See [go-packages](../../go-packages/SKILL.md).
- **`slog.NewMultiHandler`** replacing a hand-rolled fan-out — log
  routing is observable.
- **Adding `context.Context` plumbing.** The single most common "improvement"
  that changes cancellation behavior end to end. Its own piece of work.
- **Bumping the `go` directive.** Enables new language semantics, new vet
  diagnostics, and every `GODEBUG` default that changed between the old and
  new version at once. Diff `go list -f '{{.DefaultGODEBUG}}' ./cmd/...`
  before and after; only main packages carry the field. Its own change, never
  a rider.

## Deprecated APIs and replacements

**Tier**: 1 apply, 2 apply if the stated condition holds, 3 report only.
The target module must support the replacement; report unproven Tier 2 swaps.

| Deprecated | Use instead | Tier |
|---|---|---|
| `math/rand.Seed` with a random seed (`time.Now().UnixNano()`) — the package itself is not deprecated | Delete the call: the generator seeds itself and `Seed` is a no-op (`randseednop`); Tier 2 where a `godebug randseednop=0` line restores it | 1 |
| `math/rand.Seed(k)` with a fixed `k` | `r := rand.New(rand.NewSource(k))`, which keeps the v1 sequence but is not safe for concurrent use (a generator shared by goroutines needs a mutex, or one per goroutine); the call is already a no-op, so code that relies on the sequence is a live bug and a finding | 3 |
| `math/rand.Read` | `crypto/rand.Read`; `(*rand.ChaCha8).Read` from `math/rand/v2` when the stream must be deterministic — `math/rand/v2` has no package-level `Read` | 3 |
| `crypto/elliptic` key-agreement helpers (`GenerateKey`, `Marshal`, `Unmarshal`, `Curve` arithmetic) | `crypto/ecdh`; custom-curve arithmetic has no replacement | 3 |
| `reflect.SliceHeader`, `reflect.StringHeader` | `unsafe.Slice`, `unsafe.String` — recheck what keeps the backing memory alive | 2 |
| `reflect.PtrTo` | `reflect.PointerTo` | 1 |
| `runtime.GOROOT()` | `go env GOROOT` — a subprocess, not an in-process constant | 2 |
| `crypto/cipher` `NewOFB`, `NewCFBEncrypter`, `NewCFBDecrypter` | AEAD modes, or `NewCTR` when the ciphertext size must not change | 3 |
| `golang.org/x/crypto/sha3` — not deprecated | `crypto/sha3`; verify constructor signatures and exposed types remain compatible; `NewLegacyKeccak256`/`512` stay in `x/crypto` | 2 |
| `golang.org/x/crypto/hkdf` — not deprecated | `crypto/hkdf`; replace streaming reads only when the total output length is known and read/error behavior is preserved; adapt the new error returns and `info` argument | 2 |
| `golang.org/x/crypto/pbkdf2` — not deprecated | `crypto/pbkdf2`; adapt argument order, password type, and the new error return; prove reachable inputs satisfy the new validation and preserve failure behavior | 2 |
| `ReverseProxy.Director` | `ReverseProxy.Rewrite` — different `X-Forwarded-*` defaults | 3 |
| `crypto/tls.Config.Rand` | nil in production; `testing/cryptotest.SetGlobalRandom` in tests | 2 |

## Toolchain shifts that break tests on their own

If the refactor coincides with a toolchain bump, some failures are not yours.
Attribute before rewriting. Verified against go1.27.0:

- **`encoding/json` v1 runs on the v2 engine** (the `jsonv2` GOEXPERIMENT is
  on), so JSON error text is v2's. To check whether the backend caused an
  error-string assertion to fail, try
  `GOEXPERIMENT=nojsonv2`. This switches backends and removes `encoding/json/v2`
  and `jsontext` from the build. Run it on packages that import only
  `encoding/json`.
- **Removed `GODEBUG` keys fail the build** (`asynctimerchan`, `gotypesalias`,
  `tlsunsafeekm`, `tlsrsakex`, `tls3des`, `tls10server`, `x509keypairleaf`).
  Delete a `godebug` line or `//go:debug` comment pinning one.
- **Platform floors.** Go requires macOS 13 Ventura or later; `linux/ppc64`
  builds ELFv2 binaries (Linux 3.13+); `windows/arm` (32-bit) is not in
  `go tool dist list`. A CI or release matrix naming another target fails or
  ships binaries that do not run.
- **Float results differ by architecture.** arm64 always fuses `a*b + c` into a
  single FMA, amd64 from `GOAMD64=v3`. An exact
  float compare can pass on amd64 CI and fail on an arm64 laptop. `float64(a*b) + c`
  prevents fusing. Relevant
  wherever money or aggregates are compared exactly.

Attribute suspected toolchain failures by rerunning the unchanged source
on that toolchain in an isolated checkout, preserving the user's working tree.

## Tools worth running once

To check leaks, write the `goroutineleak` profile in the tested process with `_ =
pprof.Lookup("goroutineleak").WriteTo(w, 1)` or use the existing `goleak` harness.
Writing the profile is what triggers detection. Thus `Count` alone and a passing
`go test` prove nothing. Read the stacks; an empty
profile still misses leaks that are blocked on a reachable channel or mutex.

| Tool | What it finds |
|---|---|
| `go vet ./...` | `waitgroup` (misplaced `wg.Add`), `hostport` (the IPv6 address bug), `stdversion` (stdlib symbols newer than the `go` directive), `buildtag` (misplaced or mismatched `//go:build` and `// +build` lines) |
| `go fix -diff -plusbuild <pkgs>` | `plusbuild`: deletes obsolete `// +build` lines the `//go:build` form made redundant — hygiene, not modernization; `go fix` prints fixes only, so `buildtag` findings come from `go vet` |
| `GODEBUG=checkfinalizers=1` | Finalizer and cleanup misuse |
| `golangci-lint run` | Expect the finding count to drop after the refactor; report before and after. A finding whose fix changes behavior, such as an `errorlint` report on `err == X`, stays a finding, not a hunk |
