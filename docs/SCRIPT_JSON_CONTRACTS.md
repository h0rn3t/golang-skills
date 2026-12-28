# Script JSON Contracts

Shell scripts keep their current command-line UX and emit stable JSON when
called with `--json`. Exit codes are part of the contract: `0` means no
findings or successful generation, `1` means findings or tool-reported issues,
and `2` means usage/environment errors (a helper that does not build included) or,
for `check-naming.sh`, `check-docs.sh`, `check-errors.sh`, and `check-bounds.sh`,
a file that does not parse.

## Findings Scripts

`go-naming/scripts/check-naming.sh`:

```json
{"violations":[{"file":"path","line":1,"rule":"rule-id","message":"text"}],"total":1,"truncated":false}
```

`go-documentation/scripts/check-docs.sh`:

```json
{"missing":[{"file":"path","line":1,"kind":"type","name":"Name"},{"file":"internal/x/path","line":4,"kind":"function","name":"Open","advisory":true}],"total":2,"truncated":false}
```

Both skip generated files (a `// Code generated ... DO NOT EDIT.` line,
`go/ast.IsGenerated`), as the go-linting gate does, and accept `--limit N` or
`--limit=N`. `check-naming.sh` skips a `_test.go` file even when it is named as
the path. `check-docs.sh` counts a comment that holds only directives or only a
`Deprecated:` paragraph as missing, and counts a package comment only when it
starts `Package <name>`; for a command, the directory name must appear in its
first three words. `advisory` is `true`, and otherwise absent, on a finding
under an `internal` or `cmd` directory of the module, which the lint gate's
revive excludes; it does not change the exit code. Like revive, the check
skips `Len`, `Less`, and `Swap` on a type that declares all three. A file
path reports that file's declarations only, and reads its package comment and
the type's other methods from every non-test file of its directory: a comment
in `doc.go` counts.

`go-error-handling/scripts/check-errors.sh`:

```json
{"findings":[{"file":"path","line":1,"rule":"rule-id","message":"text"}],"total":1,"truncated":false}
```

It skips `_test.go` and generated files and, as `go ./...` does, vendor,
testdata, and names beginning with `.` or `_`; it exits 2 when its helper does
not build.

`go-security/scripts/check-bounds.sh` has the same shape:

```json
{"findings":[{"file":"path","line":1,"rule":"readall-response-body","message":"text"}],"total":1,"truncated":false}
```

`rule` is one of `readall-response-body`, `readall-decompressed`,
`csv-readall`, `xlsx-getrows`, `xlsx-unzip-limit`, `errgroup-unbounded`,
`goroutine-per-request`, `make-unchecked-size`, `multipart-part-close`, and
`suppression-without-reason`. A `// check-bounds:ok <reason>` comment removes
the findings on its own line and the next; one without a reason removes
nothing and is itself a finding. It skips what `check-errors.sh` skips and
exits 2 when its helper does not build.

`go-code-refactor/scripts/check-debt.sh` — exit 1 counts only `no-trigger`
markers, since a marker naming a ceiling and a fix is tracked debt, not a
finding:

```json
{"markers":[{"file":"path","line":1,"ceiling":true,"upgrade":true,"rule":"tracked","note":"text"}],"total":1,"no_trigger":0,"truncated":false}
```

`go-interfaces/scripts/check-interface-compliance.sh`:

```json
{"interfaces":[{"name":"Reader","file":"path","line":1},{"name":"Store","file":"path","line":9}],"missing":[{"name":"Reader","file":"path","line":1},{"name":"Store","file":"path","line":9,"returned_by":"NewStore"}],"count_interfaces":2,"count_missing":2,"truncated":false}
```

A file path is analyzed with every Go file of its directory, where the
implementations and conversions live, and lists only the interfaces that file
declares.
A `missing` entry is an exported interface implemented in its own package that
nothing there converts to (assignment, return, argument, composite-literal
element, send, conversion, or a type argument its constraint checks); a
generic interface counts through the instantiations the package names. An
alias and an interface with a type set (a constraint only) are not listed. An
entry with `returned_by` is one that the
named exported function of the same package returns while no function or method
there takes it as a parameter. Its `file` and `line` are the interface's.
`--limit N` bounds `missing` only: `interfaces` lists every exported interface
scanned, and `count_missing` is the total before the limit. Generated files and
what `go ./...` skips (`testdata`, `vendor`, names beginning with `_` or `.`)
are not scanned. Go files with no exported interface are a successful scan with
an empty `interfaces` array and `"status":"no_exported_interfaces"`. A
candidate pair whose method signatures hold a type from an import without
export data (no module, a dependency not in the module cache) is left
undecided, never counted as implemented: the result then carries
`"status":"incomplete_types"` and the package directories in `incomplete`.
Nested modules and `go.work` modules under the target are resolved from their
own roots. The script exits 1 when `missing` is non-empty, and 2 when its
helper does not build or a scanned file does not parse; an unscanned test file
that does not parse is skipped.

```json
{"interfaces":[{"name":"Finder","file":"path","line":19}],"missing":[],"count_interfaces":1,"count_missing":0,"truncated":false,"status":"incomplete_types","incomplete":["store"]}
```

```json
{"interfaces":[],"missing":[],"count_interfaces":0,"count_missing":0,"truncated":false,"status":"no_exported_interfaces"}
```

`go-code-refactor/scripts/check-architecture.sh` — exit 1 on any violation,
including `stale`, `duplicate`, and `unexplained` entries in the `known` list
of `architecture.json`; paths are module-relative:

```json
{"module":"example.com/shop","layout":"modules","checked":["Imports"],"violations":[{"rule":"ownership","from":"internal/billing/services","to":"internal/order/repositories","message":"text"}],"total":1,"suppressed":0,"truncated":false}
```

A module with nothing under `internal/` is a successful empty check:

```json
{"module":"example.com/shop","layout":"modules","checked":["Imports"],"violations":[],"total":0,"suppressed":0,"truncated":false,"status":"no_internal_packages"}
```

`--limit 0` lists every violation; a checker that does not build exits 2.
It also exits 2, with no JSON, when the module root has no `go.mod` (checked
before the config is read; the message names the parent module's directory
when there is one) and when `architecture.json` is missing, in which case
stderr carries a minimal starter file for each layout.

No-Go-file targets are successful empty scans and include a status marker:

```json
{"violations":[],"total":0,"truncated":false,"status":"no_go_files"}
{"missing":[],"total":0,"truncated":false,"status":"no_go_files"}
{"findings":[],"total":0,"truncated":false,"status":"no_go_files"}
{"markers":[],"total":0,"no_trigger":0,"truncated":false,"status":"no_go_files"}
{"interfaces":[],"missing":[],"count_interfaces":0,"count_missing":0,"truncated":false,"status":"no_go_files"}
```

A file that does not parse does not stop `check-naming.sh`, `check-docs.sh`,
`check-errors.sh`, or `check-bounds.sh`:
the other files are still checked and their findings reported, the JSON adds
`"status":"parse_error"` and a `parse_errors` list, and the run exits `2`:

```json
{"violations":[{"file":"path","line":1,"rule":"rule-id","message":"text"}],"total":1,"truncated":false,"status":"parse_error","parse_errors":[{"file":"path","message":"path:3:14: expected ')', found '{'"}]}
{"missing":[{"file":"path","line":1,"kind":"type","name":"Name"}],"total":1,"truncated":false,"status":"parse_error","parse_errors":[{"file":"path","message":"path:3:14: expected ')', found '{'"}]}
{"findings":[{"file":"path","line":1,"rule":"rule-id","message":"text"}],"total":1,"truncated":false,"status":"parse_error","parse_errors":[{"file":"path","message":"path:3:14: expected ')', found '{'"}]}
```

`evals/cmd/skill-lint --json` (maintainer command, not part of a skill):

```json
{"findings":[{"file":"path","line":1,"rule":"MW002","severity":"Warning","message":"text","candidate":false}],"total":1}
```

`severity` is `Error`, `Warning` or `Info`. `candidate` is `true` if a person must
decide. Only a finding with `candidate=false` and severity `Error` or `Warning`
gives exit 1. On exit 2, stdout is empty and stderr has the reason. `total`
counts all findings. `MW011` findings come last.

## Tool Scripts

`go-code-review/scripts/pre-review.sh`:

```json
{"gofmt":{"status":"pass","files":[]},"govet":{"status":"pass","output":""},"golangci_lint":{"status":"pass","config":"baseline","output":""},"bar":{"status":"fail","findings":[{"rule":"test-skipped","file":"calc_test.go","line":6,"text":"t.Skip(\"flaky\")"}]},"passed":false,"result":"fail"}
```

The script takes one package pattern; a second exits 2. `govet.status` is
`pass`, `fail` (output naming a file position, or a `vet:` line),
`no_go_files` (the pattern matched no package), or `unavailable` (any other
failure: no `go.mod`, a module that cannot load; `--strict` turns it into
exit 2). `passed` is false only when a check failed; `result` is `pass`,
`fail`, or `incomplete` (nothing failed, but go vet, golangci-lint, or the bar
was unavailable), matching the text mode's last line. Exit codes follow
`passed`.

`golangci_lint.status` is `pass`, `fail` (golangci-lint exit 1), or
`unavailable` (not installed, or any other non-zero exit; `output` carries its
message). Without a project golangci-lint config the script lints with
`go-linting/assets/golangci.yml`. `--strict` turns `unavailable` into exit 2.
When golangci-lint is not installed, and only then, `golangci_lint.hint` is
the pinned install command, which the script never runs:

```json
{"status":"unavailable","config":"","output":"","hint":"install: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 (this script does not run it)"}
```

`golangci_lint.config` is `project`, `baseline` (`go-linting/assets/golangci.yml`
beside the skill), or `defaults` (neither: golangci-lint's own linter set,
without revive, godot, gosec, or modernize); it is empty when golangci-lint is
not installed. Paths in `golangci_lint.output` under the working directory are
relative to it under all three. `--new-from-rev REV` limits golangci-lint to
issues new since REV and gofmt to the .go files changed since REV, untracked
files included; a revision git does not resolve exits 2. Every comparison is
against the merge base of REV and HEAD, so a branch behind REV is not charged
with what REV gained after the branch point. The pattern may be an import
path of the module; gofmt and the diff then read the directory behind it.

`bar.status` is `skipped` without `--new-from-rev`, `pass`, `fail`, or
`unavailable` (git could not diff against REV). Each finding is a move since
REV that turns a check green without fixing the code; `rule` is one of
`suppression-added` (`//nolint`, `//lint:ignore`, `#nosec`), `test-skipped`
(`t.Skip`, `testing.Short()`), `test-deleted` (a test file, or test functions
removed from one that stays), `assertions-dropped` (more assertion lines
removed than added in a test file that stays), `stub-added`
(`panic("not implemented")`), `golden-changed` (a `testdata/*.golden` file),
`lint-config-changed` (a `.golangci.*` file changed or added, untracked
included), or `race-dropped` (`-race` gone
from a Makefile, CI, or shell file). `line` is the new line number for an added
line and 0 for a whole-file finding. Any finding sets `passed` to false and
exits 1; `--limit` caps `findings` and adds `"truncated":true`.

`go-linting/scripts/setup-lint.sh`:

```json
{"config_path":".golangci.yml","local_prefix":"","created":true,"lint_issues":false,"lint_output":"0 issues."}
{"config_path":".golangci.yml","local_prefix":"","created":false,"dry_run":true,"config":"version: \"2\"\n…"}
```

`config_path` is the file written and linted (`golangci-lint run --config`):
`.golangci.yml`, or an existing `.golangci.yaml` under `--force`. `lint_output`
is golangci-lint's text, `0 issues.` on a clean run. The second shape is
`--dry-run --json`, which writes nothing. It exits 2 with no JSON when any
`.golangci.{yml,yaml,toml,json}` exists without `--force`, when a `.toml` or
`.json` config exists even with `--force` (golangci-lint reads it before
YAML), on a second positional argument, when golangci-lint is missing
(checked before the config is written; stderr names the pinned `go install`
command, which the script never runs), or when `golangci-lint run` exits
with anything but 0 or 1, for example 5 for no Go files; a config written by
then stays.

`go-performance/scripts/bench-compare.sh`:

```json
{"count":1,"package":"./...","filter":".","benchmarks_found":1,"baseline":"","save":"","status":"ok","exit_code":0,"go_exit_code":0,"output":"Benchmark..."}
```

`status` is `ok`, `no_benchmarks` (go test passed but no `Benchmark` line
matched the filter; the script exits 1), or `error` (go test failed; exit 1).
`exit_code` is the script's own exit code, the one the process returns;
`go_exit_code` is go test's, which is 0 in the `no_benchmarks` case.
`benchmarks_found` counts `Benchmark` result lines in the go test output: one
per benchmark per `--count` run, so two benchmarks at `-n 3` give 6.
`--limit N` keeps the first N of those lines in `output` and in the human
output, and sets `truncated` when it cut any. `save` is the path written; it
stays empty unless `status` is `ok`, because `--save` never stores a failed or
benchmark-less run. With `--baseline`, the comparison runs `go tool benchstat`
when `go.mod` declares the tool, else a `benchstat` on `PATH`, and is printed
to stderr; with neither, stderr says the comparison was skipped and the exit
code does not change. Control characters in `output` are escaped as `\u00XX`.
It exits 2 with no JSON, before any benchmark runs, for a usage error: an
option missing its value, a bad `--count` or `--limit`, an existing `--save`
target without `--force`, or a `--baseline` file that is missing or has no
`Benchmark` lines.

`--snapshot DIR` and `--verdict DIR` print one shape each. A snapshot:

```json
{"mode":"snapshot","package":"./join","import_path":"m/join","snapshot":"/abs/snap","go_version":"go1.27.1","filter":".","benchmarks":["BenchmarkLine"],"status":"ok","exit_code":0,"go_exit_code":0,"output":""}
```

It writes `base.test` (`go test -c`), a copy of every `*_test.go` in the
package under `tests/`, and `meta` (import path and `go env GOVERSION`) into
`DIR`, which is made absolute in `snapshot`. `benchmarks` lists the top-level
names `-test.list` matches with `--filter` up to its first `/`, since
`-test.list` sees no sub-benchmarks. `status` is `ok`, `error` (the
build failed; `output` carries it), or `no_benchmarks` (no test files, or no
benchmark matches); both exit 1 and remove `base.test`, so a failed snapshot
cannot be compared against. A verdict:

```json
{"mode":"verdict","package":"./join","import_path":"m/join","snapshot":"/abs/snap","go_version":"go1.27.1","count":10,"filter":".","threshold_pct":5,"benchtime":"","new_env":[],"status":"ok","verdict":"keep","exit_code":0,"go_exit_code":0,"comparison":{"verdict":"keep","reason":"improved: BenchmarkLine-8 sec/op -97.11%","threshold_pct":5,"alpha":0.05,"rows":[{"name":"BenchmarkLine-8","unit":"sec/op","base":5.3e-06,"new":1.5e-07,"base_ci_pct":25,"new_ci_pct":38,"delta_pct":-97.11,"p":0.002,"n_base":6,"n_new":6,"significant":true,"change":"better"}],"unmatched":[]},"output":""}
```

The new binary is built with `go test -overlay` mapping each current test
file to its snapshot copy and every test file added since to nothing, so it
runs the snapshot's benchmarks against the current production code. Both
binaries run `--count` times in the current package directory, one after
the other with the first alternating, each with `-test.count 1
-test.benchmem` and `--benchtime`; `--new-env` entries go to the new side
only. `base.txt`, `new.txt`, `new.test`, and `overlay.json` in `DIR` are
rewritten by every verdict. `comparison` is the object
`scripts/bench-verdict.go --json` prints, `null` unless `status` is `ok`.
`status` is `ok`, `error` (the current code does not build with the
snapshot's test files, which happens when an API the benchmarks call
changed, or a binary failed; `output` says which), or `no_benchmarks`.

`verdict` is `keep` (exit 0), `revert`, or `noisy` (exit 1), and empty unless
`status` is `ok`. Each row is one benchmark and unit present on both sides:
`base` and `new` are medians (`ns/op` becomes `sec/op`), `*_ci_pct` the
half-width of the median's 95% interval in percent (`null` when undefined),
`delta_pct` the change of the median (`null` from zero to non-zero), and `p`
the two-sided Mann-Whitney U p-value, exact without ties up to 50 samples
and normal-approximated with the tie correction otherwise. `significant`
means `p` is below `alpha` divided by the number of judged rows whose runs are
not all one value (Bonferroni: any of them can decide the verdict, and at
`alpha` per row 20 unchanged benchmarks came out `keep` in about one verdict
in five). `change` is `better` or `worse` for a significant row whose change
is at least `threshold_pct` (a change from zero, whose `delta_pct` is `null`,
always counts); a fix that drops `sec/op` by 89% and adds 7 allocations to
6000 is kept.
Other units are `unjudged`: they need no minimum run count, where a judged
unit with fewer than 6 samples on a side is an error. A sample that is NaN or
infinite (a `b.ReportMetric` of `0/0`) is dropped before anything is
computed. Any `worse` `sec/op` or `allocs/op` row makes the
verdict `revert`; otherwise any `better` row makes it `keep`; otherwise a
`sec/op` interval wider than the threshold makes it `noisy`; otherwise
`revert`. `unmatched` lists rows present on one side only.

A verdict exits 2 with no JSON for a missing snapshot, a snapshot of another
package or built by another toolchain, `--count` below 6, a pattern that is
not one package, a malformed `--threshold` or `--new-env`, `--new-env`
outside `--verdict`, mixing modes, or a helper that does not build; a
`comparison` the helper cannot compute has `status` `error` and exits 2.

`go-code-refactor/scripts/verify-refactor.sh` — one shape per mode.
`baseline` and `after`:

```json
{"mode":"after","target":"./...","toolchain":"go1.27.1","go_directive":"1.27","gofmt":"pass","race":"pass","summary_path":".refactor-verify/after.summary","fix_pending_lines":"0","lint_findings":"0","lint_status":"pass","lint_exit_code":0,"lint_log_path":".refactor-verify/after.lint.raw","passed":true}
```

`race` is the summary's `race:` line: `pass`, `fail`, `skip (no test passed)`, `skip (cgo unavailable)`
(the go command printed `go: -race requires cgo`; outside macOS the race
detector needs cgo), or `skip (unsupported platform)` (`-race is not supported
on GOOS/GOARCH`). A skip leaves `passed` true and is reported as skipped, not
as a pass.
`GO_TEST_TIMEOUT` (default `5m`) is the `-timeout` of every `go test` run.

`diff` (exit 1 when `identical` is false or `tests_passed` is 0):

```json
{"mode":"diff","identical":true,"tests_passed":12,"diff":"","truncated":false,"fix":"pass","fix_new_hunks":0}
```

`tests_passed` counts the after run's `test <package> <name>: pass` lines. A
run with none (every test called `t.Skip`, or there are none) records
`test: skip (no test passed)` and the same `race` value, leaves `passed`
true, and its `diff` exits 1 even when `identical` is true.

`truncated` reports whether `--limit` actually shortened the `diff` field.
The summaries open with a `target:` line, record a `package <path>: <action>`
line per package, and key each test as `test <package> <name>: <action>`
from `go test -json`, so another pattern or a test that moved between
packages is a difference. `fix` compares the `go fix -diff` hunks the two
runs saved, keyed by file and `-`/`+` lines without line numbers or context:
`fail` when a hunk occurs more often after than at baseline (it is appended
to `diff`, `fix_new_hunks` counts it, and `identical` is false), `pass` when
none does, `unavailable` when either run recorded no usable `go fix -diff`.

`loc-baseline` and `loc-diff` print indented JSON. Each count object is
`{"root":"/abs/dir","physical":9,"code":8,"files":2,"test_files":0,"generated_files":0,"scan_errors":0,"detail":[{"path":"sum.go","physical":8,"code":7,"sha256":"…"}]}`:

```json
{"mode":"loc-baseline","counts":{…},"record":"/abs/.refactor-verify/loc.baseline.json","convention":"physical: …\ncode: …"}
{"mode":"loc-diff","root":"/abs/dir","before":{…},"after":{…},"delta":{"physical":2,"code":0,"files":0},"added":null,"removed":null,"gate_pass":false,"convention":"physical: …\ncode: …"}
```

`loc-diff` exits 0 when `gate_pass` is true and 1 when a count grew. It exits 2,
with an error on stderr and no JSON, when no record exists or the record's
`root` is not this run's directory. `added` and `removed` list production files
by relative path, or are `null` when none changed. The count skips what `./...`
skips: `vendor/`, `testdata/`, directories and files whose names start with `.`
or `_`, nested modules, and generated files (counted in `generated_files`). The
result directory carries a `.gitignore` of `*`.

`fix_pending_lines` is the line count of the `go fix -diff` output, which exits
1 when that diff is non-empty; it is `"n/a"` when a package fails to load or
the tool fails (anything on stderr beyond package headers and
skipped-alternative-fix notices).

Both `baseline` and `after` use the project lint configuration when present.
Otherwise they pass [the bundled configuration](../skills/go-linting/assets/golangci.yml)
explicitly. An invalid project config or a missing fallback makes lint
`unavailable`. Findings use exit code 1 even if the project sets another code.

- `lint_status`: `pass` after exit 0, `fail` after exit 1 with parsed findings,
  otherwise `unavailable`; failures without usable diagnostics are not clean.
- `lint_exit_code`: actual exit code, or `null` if the executable is absent.
- `lint_findings`: count of parsed text diagnostics, or `"n/a"` when unavailable.
- `lint_log_path`: captured output for inspection, or empty if lint did not run.
  When golangci-lint is not installed, the text mode prints the pinned
  `go install` command; the script never runs it.

Lint and modernization are excluded from the summaries that `diff` compares;
`diff` judges modernization through `fix`, and lint stays informational. In `baseline`/`after`, `passed` covers the core checks,
not lint; callers must inspect `lint_status` and honor their repository gate.

## Audit Store

`go-security/scripts/audit-store.sh` keeps a deep audit's records in a
directory outside the audited tree. It takes a subcommand; options come
before a record file. Exit 2 always prints one `error:` line on stderr and no
JSON: an unknown subcommand, option, or `--kind`, a missing or uninitialized
`--store`, a store inside the audited tree, an invalid `--mode` or `--limit`,
a changed snapshot on `resume`, or a schema that does not load. `--limit N`
caps the one list a subcommand prints; `total` stays the full count and
`truncated` says the list was cut.

`init` — exit 0. Without `--json` it prints the store path alone:

```json
{"store":"/home/u/.local/state/golang-skills/security-audit/3f2a9c1d0b7e/20261210T114353Z","snapshot":{"target":"/src/app","revision":"f3ecd2e…","dirty":false,"tree_hash":"9d1c…","modules":["example.com/app"],"scope":"module ./...","mode":"full","created":"2026-12-10T11:43:53Z"}}
```

`revision` is `none` outside a git checkout. `tree_hash` covers the content
of every `.go`, `go.mod`, `go.sum`, and `go.work` file `./...` would visit
and, in a checkout, the revision and `git status --porcelain`; `modules` is
`[]` for a tree with no `go.mod`.

`add --kind KIND` — exit 0 when the record, or every record of a JSON array,
passes `$defs/KIND` of `assets/audit-contracts.schema.json` and the rules
below; exit 1 otherwise, with nothing stored:

```json
{"valid":true,"kind":"ledger-row","stored":2,"file":"coverage-ledger.jsonl","errors":[],"total":0,"truncated":false}
{"valid":false,"kind":"candidate","stored":0,"errors":[{"field":"/sink","message":"required field is missing"}],"total":1,"truncated":false}
```

`field` is a JSON pointer into the record; `index` is added when the input
was an array. Beyond the schema: a `vote` of `refute` needs `control_anchor`,
`confirm` needs `rank`, `unresolved` needs `missing_fact`; a `ledger-row`
that is `reviewed` needs `evidence`, `partial` needs `remaining`, `blocked`
or `not-applicable` needs `reason`; a `test-run` with `ran: true` needs
`exit`, otherwise `reason`; an `attack-path` needs two `fingerprints`; a
`remediation` that is `permitted` needs `granted_by`, `not-fixed` or
`needs-decision` needs `reason`; a `baseline-entry` is accepted only as
`ACCEPTED_RISK` with `reason` and `date`. A `finding` is stored with the
fingerprint computed from its five vocabulary fields, and one that states a
different value is invalid. A `candidate` with `status: hardening` follows the
same rule and needs the vocabulary fields. A `candidate` whose `id` already
names one with another `family`, `module` or `sink` (`file`, `line` or
`symbol`) is an error on `/id`, in the store and within one array. Records are JSON Lines; a later record with the
same key (candidate or task `id`, ledger unit, finding `fingerprint`,
review-request `kind` and `target`) replaces the earlier one when the store
is read, and `graph` replaces the whole `security-graph.json`.

`status` — exit 0 for `COMPLETE`, 1 for `INCOMPLETE`:

```json
{"completion":"INCOMPLETE","coverage":{"reviewed":1,"partial":1,"blocked":0,"pending":0,"not_applicable":0,"denominator":2,"ratio":0.5},"groups":[{"by":"family","key":"AUTHZ","reviewed":0,"partial":1,"blocked":0,"pending":0,"not_applicable":0,"denominator":1,"ratio":0}],"candidates":{"total":1,"decided":0,"undecided":1},"coverage_review":"open","reasons":[{"code":"ledger-partial","ref":"example.com/app E1 AUTHZ default","detail":"the batch route was not traced"}],"total":3,"truncated":true}
```

`ratio` is `reviewed / denominator`, and `null` when the denominator
(`reviewed + partial + blocked + pending`) is zero. `groups` repeats the
counts `by` `module`, `family`, and `variant`. `reasons[].code` is
`ledger-pending`, `ledger-blocked`, `ledger-partial`, `ledger-empty`,
`candidate-undecided` (no `status`, or `pending`), or `coverage-review-open`
(no `review-request` of `kind: inventory`, or one with `closed: false`);
`completion` is `COMPLETE` only when there is none.

`fingerprint` — exit 0; without `--json` the 16 hex digits alone:

```json
{"fingerprint":"96b48ea85997c54c"}
```

`diff [--baseline FILE]` — exit 1 when a finding is `NEW` or `REGRESSED`.
`FILE` is a previous run's `baseline.jsonl`; this run's is written to
`baseline`, one `entries` element per line:

```json
{"baseline":"/…/20261210T114353Z/baseline.jsonl","counts":{"NEW":1,"EXISTING":0,"FIXED":1,"REGRESSED":0,"ACCEPTED_RISK":0,"NOT_RECHECKED":0},"entries":[{"fingerprint":"96b48ea85997c54c","state":"NEW","title":"Invoice read without an owner check","severity":"high","family":"AUTHZ","module":"example.com/app","affected_symbol":"main.getInvoice","vulnerability_mechanism":"missing-object-authorization","violated_control":"object-authorization","protected_resource":"invoice","entry_names":["http GET /invoices/{id}"],"similar_to":"0c1d2e3f4a5b6c7d"}],"total":2,"truncated":true}
```

A baseline entry absent from this run's findings is `FIXED` only when every
ledger row of its module and family whose entry matches `entry_names` (every
row of that module and family when it has none) is `reviewed`, and there is
at least one; otherwise `NOT_RECHECKED`. An entry already `FIXED` stays
`FIXED` until it is confirmed again, which makes it `REGRESSED`.
An `ACCEPTED_RISK` entry keeps its state, `reason` and `date` when it is
confirmed again or its place is not fully reviewed. If it is absent after a
full review, it becomes `FIXED` without them. `similar_to` names a baseline
entry with the same module and symbol and another fingerprint.

`resume` — exit 0 when nothing is open, 1 otherwise; `open` holds the
`status` reasons plus `task-open` and `task-failed` for tasks not `done`:

```json
{"snapshot":"match","open":[{"code":"ledger-partial","ref":"example.com/app E1 AUTHZ default","detail":"the batch route was not traced"}],"total":1,"truncated":false}
```

## Security Map

`go-security/scripts/security-map.sh [-tags a,b] [path]` prints a security
graph of the packages under `path` — the record `$defs/graph` of
`assets/audit-contracts.schema.json`, so `audit-store.sh add --kind graph`
accepts its output unchanged. It exits 0 when `unresolved` is empty, 1 when it
is not, and 2 with an `error:` line and no JSON when `go` is missing, the path
is not a directory, an option is invalid, or `go list` loads no package (a Go
file outside any module). It downloads nothing (`GOPROXY=off`), runs no
repository code, and writes no file.

```json
{"modules":["example.com/app"],"variant":"default","tags":[],"nodes":[{"id":"N1","kind":"build-constraint","type":"go:build","name":"admin","file":"admin.go","line":3,"variants":["admin"],"excluded":["default"]},{"id":"N2","kind":"entry","type":"http","name":"DELETE /admin/users/{id}","symbol":"registerAdmin","handler":"a.deleteUser","framework":"net/http","file":"admin.go","line":8,"variants":["admin"],"excluded":["default"]},{"id":"N3","kind":"sink","type":"sql","name":"s.db.QueryRowContext","symbol":"(*example.com/app.store).owner","file":"store.go","line":18}],"edges":[{"from":"(*example.com/app.server).get","to":"(*example.com/app.store).owner","kind":"syntactic","file":"server.go","line":26}],"unresolved":[{"kind":"table-registration","file":"main.go","line":65,"symbol":"example.com/app.main","detail":"routes are registered in a loop from rt.pattern; read the table for the entries"}],"limits":["call edges are syntactic: …"],"total_nodes":3,"total_edges":1,"total_unresolved":1,"truncated":false}
```

- `status` is `no_go_files`, with empty lists and exit 0, when the path holds
  no Go file; it is absent otherwise.
- `variant` is `default`, or `tags:a,b` under `-tags`. A node from a file
  with a `//go:build` line carries the constraint in `variants`; when the
  file is outside the mapped variant, `excluded` names that variant, and the
  node was found without type information (its `handler` is source text).
- `nodes[].kind` is `entry`, `middleware`, `sink`, or `build-constraint`.
  An entry's `type` is `http`, `grpc`, `temporal-workflow`,
  `temporal-activity`, `cli`, `consumer`, or `cron`; a sink's is `sql`,
  `exec`, `file`, `http-client`, `network`, `template`, `unsafe`, or `cgo`.
  `symbol` is the function the node sits in and `handler` the function it
  registers, both spelled as `go/types` spells a function
  (`(*pkg/path.Type).Method`); `wrappers` lists the calls around a route's
  handler, outermost first; `generated` marks a node from a generated file.
- Every edge the script writes has `kind: "syntactic"`.
  `instrumented-static` is for an edge a type-aware tool confirmed, which a
  mapper adds to its `inventory`, never this script.
- `unresolved[].kind` is `table-registration` (a route registered in a loop),
  `dynamic-route` (a route pattern that is not a literal),
  `interface-dispatch` (a call through an interface of the module with no
  single implementation in it), `func-value` (a call through a field,
  package variable, or parameter of function type), `ambiguous-method`
  (several methods of that name and no type for the receiver), `reflection`,
  or `plugin`.
- `limits` states what the graph leaves out by construction, plus one line
  per package whose types were incomplete. `--limit N` cuts `nodes`,
  `edges`, and `unresolved` to `N` each; the three `total_*` counts stay
  complete and `truncated` says a list was cut.

## Edit-hook Receipts

`hooks/go-vet-on-edit.sh` creates one unique `checks/run.*` directory beneath
`CLAUDE_PLUGIN_DATA` (temporary hook storage otherwise). Each of the five
checks has an atomic JSON record written after execution, including skips:

```json
{"version":1,"check":"vet","status":"pass","exit_code":0,"command":["go","vet","."],"cwd":"/abs/module/pkg","file":"/abs/module/pkg/file.go","scope":{"kind":"package","target":"/abs/module/pkg"},"config":"","filter":"all","tool_version":"go version go1.27.1 ...","toolchain":{"GOVERSION":"go1.27.1"},"started":"...","ended":"...","inputs_before":"sha256...","inputs_after":"sha256...","reusable":true,"reason":"","snapshot_errors":[],"diagnostic":""}
```

- `check`: `gofmt`, `vet`, `fix`, `test`, or `lint`. `status`: `pass`, `fail`,
  `skipped`, or `unavailable`. `exit_code` is the actual tool/wrapper exit,
  including zero with formatting findings; `null` means it did not run.
  Skips retain their planned command. Infrastructure failures cannot pass.
- Scope is file-only for gofmt and the canonical package directory otherwise.
  Commands retain actual flags: tests are `-short -count=1` without `-race`;
  lint records `new-since-HEAD` when that filter runs, and the chosen config.
  `toolchain` records Go version, target OS/architecture, CGO, experiments,
  toolchain selection and GOROOT. Diagnostics are retained in the JSON;
  model-facing findings remain capped as before.
- Input hashes cover module trees (including tests, assets and dependency
  manifests), workspace members and local replacements, external selected lint
  config, workspace files, Go settings, execution environment and tool binaries.
  Values that might contain credentials are hashed, not stored. Hook storage,
  `.git` internals and shell/hook bookkeeping variables are excluded; the lint
  filter's resolved HEAD is included. Generated Go build-directory names in
  `GOGCCFLAGS` are normalized. Content and file metadata catch rewritten inputs.
- Unreadable inputs, directory symlinks, nonregular files or a snapshot over
  20,000 files / 128 MiB prevent reuse. The hook has a 135-second internal
  deadline under the host's 150-second cap; check process groups are terminated
  on expiry and incomplete checks stay unavailable. Metadata probes are bounded.
  Module-cache and GOROOT contents use Go's managed immutability assumptions;
  external services, mutable unmanaged caches and other undeclared test inputs
  require fresh checks. Digests are endpoint evidence, not continuous monitoring.
- Each hook invocation keeps separate records; completion order never selects
  the current result. Aborted checks leave no completed receipt. Corrupt or
  incomplete records are rejected; persistence failure is visible.
- Hook/Bash bookkeeping fields `AI_AGENT`, `CLAUDE_CODE_EXECPATH`,
  `CLAUDE_PROJECT_DIR` and `GIT_EDITOR` are excluded from the environment hash:
  live diagnosis showed that the host changes them between hook and shell.
  Go/build flags, dependency/test environment, tool binaries and checked cwd
  remain part of verification.

`bash hooks/go-check-receipt.sh --gate <receipt-dir> <package-dir>` verifies
the five records together and emits `checks` and `required_direct`. Only
current, exact package vet/fix and full-config unfiltered package lint may
get `hook_credit=true`. File gofmt, short tests, missing checks and
new-since-HEAD lint get no wider default-gate credit. Exit 1 means no credited
check; inspect JSON and run required checks directly. Build, required race and
applicable govulncheck still need their own evidence.

The edit hook records a session generation under plugin state. The Bash
PreToolUse hook acts only for an editing Go-router session after a Go edit:
before known runtime checks, it requires go-linting and a current verifier
attempt. A failed/no-credit attempt permits direct checks; a subsequent edit
requires another attempt, and an old generation cannot release the new one.
Inventory commands and no-edit/review sessions are outside this prerequisite.
Until an attempt is recorded, the current verifier must run separately from
runtime checks; the guard does not infer sequencing from `&&`, `||` or `&`.
An invalid, stale or trailing verifier mention cannot release other commands.
At Stop, an explicit hook-sourced pass claim is compared with the current
generation's accumulated per-check credits and freshly captured receipt inputs.
Invalid/stale inputs revoke credit; batch results replace the set, while a
matching per-check success preserves earlier current-generation checks.
Unsupported claims receive one corrective
continuation; a repeated unsupported claim ends with an explicit incomplete
reason rather than continuing indefinitely. It does not force code changes
or mistake a direct passing rerun for hook credit.
`GOLANG_SKILLS_VERIFICATION_GATE=off` opts out without granting credit.
In the same sessions, a `bench-compare.sh --verdict` command seen at
PreToolUse is recorded and never blocked. At Stop after an edit of a non-test
Go file, a line that
claims a speedup (`faster`, `speedup`, `sec/op −N%`, `latency −N%`) and does
not call the comparison skipped or unmeasured is blocked when no verdict ran in
the session, with the same one-continuation limit.
`GOLANG_SKILLS_SPEED_GATE=off` disables only this check.
This is workflow routing for supported command forms, not a shell sandbox.

`bash hooks/go-check-receipt.sh <receipt.json> <expected-cwd> <command> [args...]`
is the shell-profile entry point. It requires an explicit selected check;
canonical cwd and complete argv must match the record. Exit 0 and
`hook_credit=true` require a reusable pass whose before/after hashes still
match freshly captured inputs. It prints `valid`, `hook_credit`, command,
cwd, scope, config, filter and reason. A wider command or different cwd is
rejected even when the receipt is current. Exit 1 means stale, nonpassing or
mismatched evidence; exit 2 means usage/environment/unusable evidence.

`bash hooks/go-hook-helper.sh receipt verify <receipt.json>` remains a
state-only check: exit 0 / `valid=true` grants **no hook credit**, and
`hook_credit=false` is explicit. The Bash entry passes expected cwd/argv to
the same Go helper (`hooks/helper`) for matched verification. A lint receipt
credits only a command whose `--config` is the receipt's `config`: where a
repository config declares custom linters, the hook lints with the bundled
baseline, records the repository config and the reason, and earns no credit.
The caller still must select the gate and report the record's exact scope;
the verifier does not choose a gate or broaden it.

On a clean hook run, stdout is one JSON object with
`hookSpecificOutput.hookEventName=PostToolUse` and compact `additionalContext`.
Reuse is labelled unverified; stable passes include concrete Bash verification
commands with absolute paths, selected cwd and argv. No plugin environment
variable is required in the model shell. Copying the recorded `pass` status
without executing a matching verifier is not `pass (hook)`.
Findings use stderr and exit 2, with the same explicit Skill/Bash next step
before the findings and receipt directory. Passing checks still offer matched
verification even if another check failed. This follows
the [Claude hook output contract](https://code.claude.com/docs/en/hooks#posttooluse-decision-control);
it does not prove live host delivery. Without Go (the helper)/writable storage,
legacy checks still run and evidence unavailability is explicit. Hook results
are reusable only under the `go-linting` gate's freshness/scope rules.

## Migration Note

Keep shell wrappers as the public interface. The findings scripts —
documentation, interface compliance, naming, and error flow — are Go AST
helpers behind a wrapper that builds them once into the user cache, keyed by
the helper's source checksum and `go env GOVERSION`, so a toolchain upgrade
rebuilds the parser that reads the target. A change to what a finding means
(a naming violation, an error-flow defect, a missing doc comment, a
producer-side interface) is made in the helper, with its fixture in
`evals/fixtures/<area>/`; the skills tell the model the helper is built and
run by its script and is not run or read directly. The
remaining regex-based scripts (`check-debt.sh`, `pre-review.sh`,
`verify-refactor.sh`, `bench-compare.sh`, `setup-lint.sh`) orchestrate tools
or match fixed markers, where regex is the right tool;
`bench-compare.sh --verdict` builds `bench-verdict.go` the same way, for the
statistics a shell should not compute.

A single `go/analysis` multichecker across skills was considered and rejected:
each skill directory must stay installable on its own, so a shared module
outside `skills/go-*/` would break single-skill installs.
