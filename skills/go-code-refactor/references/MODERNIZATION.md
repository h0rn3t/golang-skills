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
[standard replacements](OVER-ENGINEERING.md#reach-for-what-go-ships).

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

The [standard replacements](OVER-ENGINEERING.md#reach-for-what-go-ships) give each
form and its trap. Each entry below gives the conditions that preserve existing
behavior. It also names the `go fix` analyzer where one exists.

- **`new(expr)`**. Replace a temporary variable by hand only if it has no other use.
  `go fix -newexpr` rewrites only helpers like `func ptr(x T) *T { return &x }` and their calls.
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
- **Redundant type arguments.** Go can infer the type argument in a call such as `Fold(xs, combine)`.
  It can also infer it in these cases.
  - In a conversion, replace `Folder(combine[int])` with `Folder(combine)`.
  - In a composite literal, replace `S{f: combine[int]}` with `S{f: combine}`.
- **`strings.SplitSeq`, `FieldsSeq`, `FieldsFuncSeq`**. Use these iterators only for a single pass.
  Keep the slice if the caller indexes it, iterates again, or stores it.
  `strings.Lines` keeps each trailing newline, so it can change the result.
- **`for i := range n`**. Use `go fix -rangeint` only if the body changes neither `i` nor `n`.
  `range n` evaluates `n` once.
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

Check the documented copy depth against the contract. `url.Values.Clone` copies the value slices.
`maps.Clone` shares them. Treat a change from a shallow copy to a deep copy as a Tier 3 semantic fix.
Include a contract test. See the [go-defensive copy-depth rule](../../go-defensive/references/BOUNDARY-COPYING.md#copy-depth-is-part-of-the-contract).

For nil input, `Clone` returns nil. A loop that uses `make` can return a writable map.
If callers need a writable map, use `out := v.Clone(); if out == nil { out = url.Values{} }`.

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
- **Error matching.** Consider `errors.Is(err, X)` for `err == X` and `errors.AsType[*T](err)` for `err.(*T)`.
  The replacement preserves behavior only if both conditions hold.
  - No producer wraps `X` or the `*T` value.
  - No error in the chain implements `Is` or `As`.

  Otherwise, the replacement can match additional errors. Classify it as a Tier 3 bug fix.
  See [PLAYBOOK.md](PLAYBOOK.md#5-error-handling-in-an-existing-codebase).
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
- **`runtime.AddCleanup` over `runtime.SetFinalizer`.** For new wrappers, check [fallback cleanup](../../go-defensive/SKILL.md#fallback-cleanup).
  Cleanup timing and cycle behavior differ. Replace a finalizer only if it just frees a resource and order does not matter.
- **`testing/synctest`** can make time-based concurrency tests deterministic.
  The bubble uses a virtual clock. Tests that measure real durations can change behavior.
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
- **`bytes.Buffer.Peek(n)`**. Replace `buf.Bytes()[:n]` only if the buffer always contains at least `n` bytes.
  With fewer bytes, the slice returns bytes past the content if `n` fits the capacity.
  It panics only beyond the capacity. `Peek` returns the available bytes and `io.EOF`.
- **`slog.GroupAttrs`**. When you replace a manually built group, check that the handler emits attributes in the same order.

## Tier 3 — report, don't apply

Genuinely better and genuinely observable. List them in the findings with a
one-line rationale so the user can schedule them.

- **`omitzero` over `omitempty`.** Clearer intent, finally omits a
  zero `time.Time` — and changes the JSON on the wire.
- **Migrating to `encoding/json/v2`.** The stricter v2 defaults change which inputs the parser accepts.
  The migration changes the API. The v1 package already uses the v2 engine, so do not assume a speedup.
- **Stdlib `uuid`** replacing `github.com/google/uuid`. Deletes a
  dependency, but the APIs differ so every call site moves. Usually a small
  mechanical PR once approved. See [go-packages](../../go-packages/SKILL.md).
- **`slog.NewMultiHandler`**. Replacing custom fan-out can change where logs go.
- **Adding `context.Context`** can change cancellation behavior across the entire call chain. Propose it separately.
- **Raising the `go` directive.** Propose this change separately. It can change all three of the following.
  - Language semantics
  - `go vet` diagnostics
  - Every `GODEBUG` default that changed between the two versions

  Compare the output of `go list -f '{{.DefaultGODEBUG}}' ./cmd/...` before and after the change.
  Only main packages have this field.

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
- **Tracebacks print goroutine labels.** A test that compares the
  `goroutine N [running]:` line can fail when the goroutine has `runtime/pprof`
  labels. Keep [sensitive values out of labels](../../go-security/references/SECRETS-AND-CRYPTO.md#keeping-secrets-out-of-output).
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
