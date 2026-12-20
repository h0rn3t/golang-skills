# Reproducible Go binaries

> Sources: `go help build`, `go version -m`, [BuildInfo](https://pkg.go.dev/runtime/debug#BuildInfo), [release builds](https://github.com/Djarvur/go-ultimate/blob/dd7d5c774dd77d24c6cfd04624ffafcb62422ef4/skills/go-ultimate/references/repo-and-ci.md)
> Authority: advisory
> Last verified: 2026-12-20

## Identify the artifact

Inspect the shipped executable with `go version -m <binary>`. Compare the
module, toolchain, dependencies, target, `vcs.revision` and `vcs.modified`
with the intended release. A dirty tree needs additional input evidence.
Missing metadata leaves revision identity unverified unless a trusted
build record links the artifact digest to the revision.

Treat embedded fields as claims. Hash the shipped bytes and verify the digest
against trusted release provenance for the intended source and recipe.
A matching revision with a different digest leaves identity unverified.
Compare rebuilt bytes with the corresponding shipped artifact at the same
packaging and signing stage. Two matching rebuilds alone prove no link to it.

If operators need a version command, use the existing interface and
`runtime/debug.ReadBuildInfo`. Handle unavailable fields explicitly.
Expose only approved version fields. Keep private paths and flags internal.

## Compare independent builds

1. Use two clean source directories at the same revision with separate
   empty build caches. Write outputs outside the source tree. Record the
   exact toolchain, GOOS, GOARCH, CPU target, GOFLAGS, build tags, module
   graph, workspace and generated inputs. For cgo include the native compiler,
   linker, headers and libraries.
2. Repeat the release recipe in both directories. Use `-trimpath` to remove
   local path differences when defining the recipe. Keep the same VCS
   stamping policy. Avoid wall-clock timestamps, random values or absolute
   paths in generated files and linker flags. Derive required timestamps
   from a fixed release input.
3. Compare the two unsigned binaries byte for byte with `cmp` and record
   both digests. Check packaging and signatures separately if claimed.
   On mismatch compare build settings and inputs before changing flags.
   Report the exact targets and environments tested.

Equal revision labels alone leave reproducibility unproven. A successful
rebuild of a different recipe cannot establish how the released bytes were made.
