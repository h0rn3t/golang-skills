---
name: go-packages
description: Use when creating or splitting Go packages, organizing imports or dependencies, or structuring a new Go project. Individual identifier naming belongs to go-naming. Include module upgrades, checksums, go:embed, reproducible builds and CLI flags.
---

# Go Packages and Imports

## Resource Routing

- `references/REPRODUCIBLE-BUILDS.md` - Read to identify a release binary or verify reproducible builds.
- `references/IMPORTS.md` - Read when grouping imports, using blank imports, dot imports, or import aliases.
- `references/PACKAGE-SIZE.md` - Read when splitting packages, avoiding `init`, structuring `main`, or designing CLI flags/subcommands.
- `references/DEPENDENCIES.md` - Read to check which API a build or workspace selects. Include `go mod init`, the `go` directive, new modules, `replace`, `exclude`, tool pinning, tidying and pre-release scans.

## Dependency Ladder

> **Normative**: Check the standard library before adding a module to `go.mod`.

Choose the first option that meets the contract at reasonable maintenance cost.

1. Check `go doc <pkg>` for a standard library API.
2. Look for a supported API in a module already in `go.mod`.
3. Consider a new module (including `golang.org/x/...`) only if earlier options
   lack required behavior or require substantially more maintenance or development.

Check semantics, supported versions and maintenance cost. Line count alone
cannot decide. Respect project dependency conventions. The ladder does
not require replacing a working dependency in neighboring code. A dependency
is a convention. A standard library idiom is not: follow
[Write Current Go](../go-style-core/SKILL.md#write-current-go).

For a new dependency, the standard library now covers these modules:

| Was | Use instead |
|---|---|
| `github.com/google/uuid` | `uuid` — `New`/`NewV4`/`NewV7`, `Parse`/`MustParse`, `Nil`/`Max`, `Compare`, text marshaling |
| A third-party JSON library kept for speed | `encoding/json`, which runs on the v2 implementation; `encoding/json/v2` + `encoding/json/jsontext` for v2 semantics or streaming |
| `github.com/sirupsen/logrus`, `go.uber.org/zap` | `log/slog` (see [go-logging](../go-logging/SKILL.md)) |
| `github.com/pkg/errors` | `fmt.Errorf` with `%w`, `errors.Is`, `errors.AsType` |
| `golang.org/x/exp/slices`, `.../maps` | `slices`, `maps` |
| A CSPRNG string helper | `crypto/rand.Text` |

Keep JSON v1 for existing wire formats. Use v2 for new code or `jsontext`
streaming. Check `omitempty`, case matching and error semantics before a
migration. Both versions ship without a build tag or `GOEXPERIMENT`.
See [JSON v2 at API boundaries](../go-http/references/JSON-V2.md).

Keep `github.com/google/uuid` for v1, v3, v5 or custom sources absent from
the standard library.

---

## Adding and Auditing Dependencies

1. **Plan one module upgrade per change.** Count modules that release together
   as one. This makes failures easier to isolate and revert.
2. Read release notes for every direct upgrade, including patches.
   Read migration notes for majors. Report unavailable notes.
   A `v0` minor upgrade can break callers.
3. Check changed defaults, encoding, errors and timeouts against the APIs in
   use. Identify missing coverage and name the required test.
4. Run tests before the upgrade. Use `go get <module>@<version>` for the
   upgrade. Avoid `go get -u ./...`.
5. Review `// indirect` and `go.sum` changes. Minimal version selection can
   raise indirect versions. Trace surprises with `go mod graph | grep <module>@`.
6. Rerun tests. Run `govulncheck` on new versions.

**Report checksum mismatches.** A `SECURITY ERROR` indicates a mismatch
with `go.sum` or the checksum database. Report the module, version and both
hashes. Never bypass the error by editing `go.sum` or setting `GOSUMDB`,
`GONOSUMDB` or `GOPRIVATE`. Use `go clean -modcache` only for
`dir has been modified` from `go mod verify`.

See [DEPENDENCIES.md](references/DEPENDENCIES.md) for `go mod init`, the `go`
directive, pre-add checks, `replace`, `exclude`, tool pinning, tidy and release scans.

---

## Package Organization

### Layout

- Put each `main` package in `cmd/<binary>`. Keep the packages it imports elsewhere.
- Put non-API packages in `internal/`. Avoid wrapping the module in `internal/pkg`.
- For one cohesive service, consider `internal/handlers`, `internal/services`,
  `internal/repositories` and `internal/models`. For independent domains,
  place layers under `internal/<module>/`.
- For oversized packages, shared layers or a monolith, read
  [go-code-refactor's ARCHITECTURE.md](../go-code-refactor/references/ARCHITECTURE.md).
  Use it for import analysis, target layout, staged moves and boundary tests.
- Flag generic names (`util`, `helper`, `common`, `shared`, `lib`) per
  [go-naming](../go-naming/references/IDENTIFIERS.md#avoid-uninformative-names).

### Package Size

**Don't split** just because a file is long, to create single-type packages, or
if it would create circular dependencies.

---

## Imports

| Rule | Guidance |
|------|----------|
| Blank imports (`import _`) | Only in `main` packages or tests |
| `import _ "embed"` | Any package, in the file whose `//go:embed` fills a `string` or `[]byte` — the compiler requires it |

---

## Avoid init()

Avoid `init()` where possible. When unavoidable, it must be:

1. Completely deterministic
2. Independent of other `init()` ordering
3. Free of environment state and I/O

---

## Exit in Main

In production, call `os.Exit` or `log.Fatal*` only in `main()`. Return errors elsewhere.
In tests, [TestMain](../go-testing/references/INTEGRATION.md) may terminate on
setup failure before cleanup is needed. Return normally after `m.Run()`.

Exit only at the end of `main()`. Early exits skip deferred calls and
make control flow hard to test. Move logic to a `run` function that returns
an error. `Parse` prints its own error and usage, so `main` prints only other errors.

```go
// errUsage marks a usage error that Parse already printed to stderr.
var errUsage = errors.New("usage error")

func main() {
    err := run(os.Args[1:], os.Stdout, os.Stderr)
    switch {
    case err == nil, errors.Is(err, flag.ErrHelp): // -h is a success
    case errors.Is(err, errUsage):
        os.Exit(2)
    default:
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}

func run(args []string, stdout, stderr io.Writer) error {
    fs := flag.NewFlagSet("greet", flag.ContinueOnError)
    fs.SetOutput(stderr)
    name := fs.String("name", "world", "who to greet")
    if err := fs.Parse(args); err != nil {
        return fmt.Errorf("%w: %w", errUsage, err)
    }
    _, err := fmt.Fprintln(stdout, "hello,", *name)
    return err
}
```

Pass `args []string, stdout, stderr io.Writer` to `run`. Build the flag set
or command tree inside `run`. A package-level `FlagSet` or cobra root leaks
state across tests.

---

## Command-Line Flags

> **Advisory**: Define flags only in `package main`.

- Follow local flag naming. Default to `snake_case` (`--output_dir`).
- Pass configuration to libraries as parameters. Keep flag parsing in the CLI.
- Prefer `flag`. It accepts `-v` and `--v` as the same flag. Use `pflag`
  only for required POSIX/GNU forms such as `-xvf` or `-v`/`--verbose`.

---

## Build Constraints and Embedded Files

- Use suffixes (`_linux.go`, `_windows.go`) or `//go:build linux` for
  platform code. Check `runtime.GOOS` at runtime only as a last resort.
  Provide a fallback for each constrained file so `go vet ./...` works on any GOOS.
- Embed templates, SQL and schemas with `//go:embed` in the consuming package.
  Never read assets from a relative path at run time. That breaks when the
  binary runs from a different directory.

```go
//go:embed schema/*.sql
var schemaFS embed.FS
```

---

## Related Skills

- [go-naming](../go-naming/SKILL.md): package names, stuttering, exported symbols.
- [go-error-handling](../go-error-handling/SKILL.md): `%w` versus `%v` at package boundaries.
- [go-linting](../go-linting/SKILL.md): goimports local prefixes, import grouping.
- [go-defensive](../go-defensive/SKILL.md): replacing `init()`, mutable globals.
