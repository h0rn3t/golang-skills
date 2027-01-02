# Changelog

All notable changes to this repository are documented here.

## [Unreleased]

## [1.82.0] - 2027-01-02

### Added

- go-database says how to pass JSON in pgx `exec` and `simple_protocol` modes,
  where `[]byte` fails for `jsonb` with SQLSTATE 22P02. The skill recommended
  `exec` behind PgBouncer without this condition. It also builds a DSN with
  `url.UserPassword`.
- go-security caps visited nodes in recursive walks over client input. It asks
  for revocation of a secret that reached a commit and shows BuildKit secret mounts.
- go-data-structures chooses the scope of a visited set in recursion.
- go-concurrency covers a lock key read from a stored record and a missing record.
- go-linting checks that Git does not ignore `.golangci.yml`.
- go-testing mixes valid and failing items in tests of batch operations.
- The go-database description names connection strings, PgBouncer and JSON columns.
  go-code-review checks that every writer holds one stable lock key.

## [1.81.1] - 2027-01-01

### Changed

- Four skill descriptions name the neighbor that owns a shared topic.
  go-troubleshooting takes a diff only if it broke a test or build.
  go-performance leaves slow SQL to go-database, go-data-structures leaves
  copies at API boundaries to go-defensive and go-logging leaves secrets in
  logs to go-security. One run of 56 trigger evals on Opus 5.6 at low effort
  showed no measurable difference: 40 passed before and 41 after.

### Fixed

- Two trigger evals for request ID middleware now expect the same skills.
  The payments client with retries also expects go-resilience. Two cases with
  inline diffs forbid the neighboring skill.
- The prompt hook names the topic skill for more Go questions. Words such as
  "implement", `make` and "fixed-size" in a question no longer count as a
  request to edit. Advice such as "should I" gets the note even if it mentions
  "my" or "this" code. The hook also recognizes `slog` names, data race reports
  and reports of slow code. In one run on Haiku 5.5 at low effort, 19 trigger
  evals whose note changed went from 2 to 13 passes. All 19 loaded an expected
  skill, up from 2. The effect on questions that need no skill is unmeasured.
- Four trigger evals that mention a diff, loop or encoder now include the code.

## [1.81.0] - 2026-12-31

### Added

- `abrun study` compares saved reports offline. It estimates one rule from
  paired runs, separates skill selection, loading, rule execution and task
  outcome, and compares direct with delegated runs using both traces.
  Rejected pairs cannot contribute to hypotheses.
- `abrun -delegate` asks each Claude session to hand its task to one subagent.
  The standard `abrun protocol` rejects delegated reports.
- Trigger examples that both require and forbid a skill now fail the tests.
  Overlapping descriptions produce warnings.
- `skill-lint` reports `SK001` and `SK002` candidates for a description without
  a condition and a skill without a checkable action.
- go-code-refactor renames symbols with `gopls` if it is installed. It covers files
  that the host platform excludes and JSON keys taken from field names.
- go-security keeps sensitive values out of goroutine labels, which Go 1.27
  prints in panic tracebacks.
- go-performance stops when the target metric is met. If the request names no
  target, it stops after the first accepted change. The effect is unmeasured.
- go-project-instructions has rules for unrequested benchmarks, long tasks and
  missing progress updates.

### Fixed

- go-code-refactor runs only the benchmarks that cover the changed function.
  Before, its commands ran every benchmark in the package.

## [1.80.1] - 2026-12-29

### Fixed

- `skill-lint` recognizes more retry limits, negated instructions and requests
  for internal reasoning. It preserves link labels and respects indentation
  when closing Markdown fences.
- `MW003` now flags repeated checks for review without failing CI. `MW002`
  also reports retries until tests pass as candidates. `MW005` distinguishes
  questions about when or where from conditions on asking.

## [1.80.0] - 2026-12-29

### Added

- The maintainer command `skill-lint` reports wording in skills, agents and rules that
  asks for repeats without a limit, more thinking or unneeded questions. CI runs the same rules.

### Changed

- go-code-review, go-code-refactor and their report templates no longer ask for short
  prose. The required sections, evidence and rules for empty sections stay the same.
- The first-lint setup in go-linting limits fixes to the authorized scope and
  checks the full module after the last change.
- After an approved proposal, go-code-refactor rechecks findings against the current
  tree and records a new baseline.
- go-code-review recommends a different approach for systemic problems and asks only
  if it needs a decision. go-compliance-review puts all owner questions in one list.
- go-defensive states when to copy mutable data instead of "when in doubt".

## [1.79.1] - 2026-12-28

### Changed

- go-code-review goes through every function and test in scope a second time. It checks
  zero, negative and nil arguments, what an early exit used up, error messages and
  tests that can pass for another reason. Each defect gets its own finding.
- go-code-review cites the line that breaks the invariant and names the fix location
  separately. It checks for readers that can get partial data during a file write.
- A map that keeps its size after a burst documented in the code is a `plausible`
  finding without a heap profile.
- go-code-review no longer asks for a body drain before `Close`. go-security no
  longer treats a public fixed token length as a secret, and go-code-review does not report it.

## [1.79.0] - 2026-12-28

### Added

- The pack installs as an Antigravity CLI (`agy`) plugin with an always-on Go
  routing rule. A hook checks Go files after `edit_file` and `write_file` and adds
  its findings to the tool result.

### Changed

- The Cursor manifest names its rule file, so Cursor does not also load the
  Antigravity copy in `rules/`.
- `audit-store.sh add` refuses a candidate whose ID already names another candidate.
  Before, the later record silently replaced the first. Give each discovery task its
  own ID range.
- Security audits can now reach the `hardening` status. A hardening item gets a
  fingerprint, and the report lists `not-reachable` candidates separately.
- The HTTP examples put request logging outside panic recovery, so a panic record and
  the completion record share a request ID. The completion record names the route.
- The cache example loads in its own goroutine. Every caller can leave at its own
  deadline, and a panic in the load becomes an error.
- go-database retries a transaction after a deadlock at any isolation level.

### Fixed

- The go-troubleshooting bisect probe marks a hang, a fatal error and a panic in another
  goroutine as bad instead of skipping the revision.
- go-project-instructions marks seven checks as partial and names the forms they miss, so
  an agent keeps the matching rules in the guide.
- The CLI example exits 0 for `-h` and 2 for a usage error, and prints each error once.
- The cooldown example removes expired keys.
- The SQL Server guide passes a slice of structs to a table-valued parameter and reads
  `OUTPUT` rows to the end.
- Corrected claims about `go.sum`, `CurvePreferences`, `bytes.Buffer`, `math/rand.Seed`,
  `omitzero`, JSON v2, `TimeoutHandler`, request cancellation and `Root.RemoveAll`.
  Links that led to missing content now lead to it.

## [1.78.0] - 2026-12-27

### Added

- go-testing shows tests whose data exposes a wrong limit: a page size with more rows
  than the largest page and a repeated action just before, at and after the interval.
- go-testing shows how to test a shared load after a panic and after a caller leaves,
  including one that joined a running load, and a client whose context ends while
  the transport fails.

### Changed

- go-testing and go-code cover both ends of a range, the first two valid page
  sizes and repeated requests just before, at and after a cooldown expires.
- go-testing checks `Allow` on 405 and the media type on successful JSON
  responses, allowing optional parameters such as `charset=utf-8`.
- The go-testing HTTP examples check only what the contract promises: the decoded
  path segments of an allowed identifier, the maximum number of sends, the status number
  in an error and the media type without parameters.
- go-security tells an agent to stream a CSV import, so the byte cap does not hide the
  promised row limit error.

## [1.77.0] - 2026-12-25

### Added

- go-concurrency shows an atomic update of a stored record: one lock from the read to
  the save. go-database links to it for a store with separate reads and saves.
- go-code routes concurrent updates, shared requests, reservations and ending workers to
  go-concurrency. The prompt note names the skill before the first edit when a contract
  or the request describes concurrent callers.
- go-context, go-performance and go-defensive say what a panic in a shared request does:
  state the precondition, or recover around the external call alone.
- go-testing shows tests of limits, a zero interval, a wrong JSON type, a store that
  fails before the effect, a failed delete and the `Allow` header of a 405.
- Reference solutions and control defects for seven more implementation tasks.

### Changed

- The verification gate says that nothing in a blocked command ran and gives the order:
  the file change, the verifier, the remaining checks.
- The implementation tasks `account`, `profile`, `pool`, `gateway`, `newsletter` and
  `fetch` state more of their contract, and hidden tests check it. Reports from older
  corpus digests are not comparable.
- `abrun -mutants` keeps the result of each mutant. One uncertain mutant no longer hides
  the rest of the series. Reports list `attempts` with reasons, exclude proven equivalent
  boundary changes and say whether the sample is `complete`. The protocol credits only
  complete samples, so an older report leaves its mutation criterion unconfirmed.
- abrun reports the cause of each gate block apart from its call. `blocks.events` replaces
  `blocks.cause_unknown`.

## [1.76.0] - 2026-12-25

### Added

- go-database and go-http explain how to prevent a lost update when two requests
  load, change and save the same record.
- go-security covers formula injection in CSV exports.
- `check-bounds.sh` reports `Close` on a multipart part (`multipart-part-close`) and
  names the reference to read. The edit hook runs the check after each Go edit.
- go-code asks which invariants a state change must keep before the body is written:
  repeated calls, concurrent calls, other owners' data and partial failure.
- go-concurrency explains how to make a check and its write one step, and that a mutex
  covers one process only. go-defensive covers the overlap of half-open periods.
- go-context covers a request that several callers share: one caller leaves, the last
  caller leaves, the source hangs. See `SHARED-REQUESTS.md`.
- go-testing asks for expectations that hold for every implementation of the contract
  and shows a test of a partial failure.
- `abrun -cross-tests` runs the tests of each arm on the code of every other arm.
- `abrun protocol` prints the arguments of the quality comparison and judges its report offline.
- abrun reports count confirmed gate blocks and repeated calls, and separate zero from missing data.

### Changed

- The `resend` evaluation prompt states the limit that its hidden test checks. The test
  now counts messages from ten concurrent requests. Reports from older corpus digests
  are not comparable.
- The verification gate says to run the receipt verifier alone in its own Bash call.
- The mutation summary lists excluded mutants and unmeasured runs.

### Fixed

- The recovery middleware example breaks the connection if a handler panics after
  the header was sent. Before, it appended the error text to a complete 200 response.
- The SSRF example blocks `240.0.0.0/4`, Teredo, site-local and the remaining IPv6
  forms that embed an IPv4 address. Its allowlist transport closes a refused request's body.
- The tar example caps the entry count. Before, an archive of empty files passed the size cap.
- The cache example gives each load a deadline, so a hung load cannot block its key.
- The go-http and go-context handler examples log the error behind a 500. Before,
  they logged only a category, or nothing when encoding failed.
- The message cooldown query also sends the first message, when `last_sent` is `NULL`.
- The tar example counts skipped entries toward the size cap. Before, an entry of an
  unknown type passed the cap, and the reader still decompressed its data.
- The transfer example refuses overdrafts, amounts below one and transfers to the same
  account. It checks the overdraft on the locked row. Before, the text moved that check
  outside the transaction, where two concurrent transfers can both pass it.
- The repository example selects an order by ID and customer. Before, it returned any
  customer's order.
- The submitted-signature example accepts a certificate whose key usage is content
  commitment only, as qualified certificates can have.
- The text duration example rejects zero and negative values. Before, `"0s"` could
  remove an HTTP client's timeout.
- The go-http handler example logs a client disconnect at Debug, as its rule says.
- go-security says not to close a multipart part. `Close` reads the rest of an
  oversized upload.
- The hidden `zoning` test returns only the snapshots that overlap the period, as the
  fixture's contract promises. Before, it rejected correct solutions.
- The verification gate parses here-documents, substitutions and text handed to a shell.
  Before, it blocked a command that only wrote a script with a check in it, and it missed
  checks in `"$(…)"`, after `if` or `!`, and after a here-document with an apostrophe.

## [1.75.0] - 2026-12-24

### Added

- Three implementation tasks on which Haiku 5.5 can fail without skills:
  `credentials`, `resend` and `linkcard`. Each has a tested reference solution.

### Changed

- go-linting and go-testing are 21% shorter. The steps for applying `go fix`
  moved to `go-linting/references/GO-FIX.md`.
- The restraint ladder requires a control if the new code would expose another
  person's data, keep access alive after it must end, allow unlimited paid
  requests or messages, or let client input reach internal systems. Before,
  agents often listed such a control as skipped.

### Fixed

- The prompt note names go-error-handling for a stub that returns a function and
  an error, and for code that already calls `fmt.Errorf`.
- `setup-lint.sh` and `pre-review.sh` run beside another golangci-lint process.
  Before, the first script failed and the second reported lint as unavailable.
- Prompt routing recognizes «отрефактори» and «відрефактори», reported leaks and
  memory growth, and questions about a test that hangs or is flaky.
- The go-http examples answer an oversized request body with 413 instead of 400.

## [1.74.0] - 2026-12-23

### Added

- go-project-instructions explains how to adapt `CLAUDE.md` to a newer model:
  which old rules to cut, and which working rule to add for each observed problem.

### Changed

- go-linting runs the remaining read-only gate checks in parallel after
  `go build` passes and reruns any check that the host cancels.
- The README comparison examples use Sonnet 5.6.

## [1.73.3] - 2026-12-23

### Changed

- go-code-refactor describes its final diff review and the helper criteria in
  the skill. The refactor route no longer needs go-code for these steps.
- The refactor report template omits empty sections. Summary and Verification stay.
- go-linting recommends `revive` only if the user asks about lint configuration.
  go-verify no longer adds that advice to its report.
- go-http states in the skill how to handle a canceled request and how to
  reject an oversized response body.
- go-security requires a byte cap for CSV imports beside the row limit.

### Fixed

- go-verify states that `go fix -diff` exits 1 when it prints a hunk.
- The restraint ladder requires Contract Table coverage for new functions and
  stubs, and one small test for other nontrivial logic. New-code reports start
  with what changed.
- go-code states the Declaration Budget criteria in full sentences.
- The go-code examples share a table only for cases with the same setup and
  assertions. General rules are no longer nested under the business rule example.
- go-http reference triggers and the go-code-review readiness check read clearly.

## [1.73.2] - 2026-12-22

### Fixed

- go-linting no longer tells the agent to leave a tightened check out of the report.
- go-testing uses testify only if `go.mod` already requires it or the user asks
  for it. The old text allowed it in new projects and also banned the dependency.
- go-naming names the plural layer directories that go-packages and
  go-code-refactor already use by default.

## [1.73.1] - 2026-12-22

### Added

- VS Code Copilot can load all Go skills and a Go routing instruction from
  the repository root as an Agent Plugins 1.0 package.

### Changed

- go-code-refactor loads `go-testing` and, with a shell, `go-linting` before the
  first edit. The skill now matches the prompt hook and the verification gate.
- go-code splits the choice of route into local bodies, full route and no shell.
  Client data, file imports, mail recipients and partial updates load `go-security`
  and take the full route.
- go-code no longer has a Delete Pass. Its cuts belong to the Reader Pass.

## [1.73.0] - 2026-12-22

### Changed

- `go-security-audit` is now `go-compliance-review`. The skill compares supplied
  evidence with a policy. Security audits of code stay in `go-security`.
- go-code contains the rules for new code. The separate NEW-CODE.md is gone.
- Self-checks run once in the go-code Reader Pass, which covers security controls
  and added tests. go-code-review runs on request or before a pull request.
- go-style-core states in the skill what a final report must contain.
- The prompt hook names `go-error-handling` before the first edit when a stub
  returns an error. Such stubs load the full owners instead of the compact rules.
- CI, install hints and the check map use golangci-lint v2.16.0, which bundles
  gosec v2.30.0. The bundled config is unchanged.

## [1.72.0] - 2026-12-21

### Added

- Go skills cover domain invariants, state transitions, HTTP response streams
  and fallback cleanup with `runtime.AddCleanup`.

## [1.71.0] - 2026-12-21

### Changed

- go-code includes compact style, testing and verification rules for documented
  local bodies. Hooks require full owners when scope or evidence changes.
- abrun records Claude session usage and compares matched implementation costs offline.

## [1.70.0] - 2026-12-21

### Added

- The skill audit documents which rules take priority during simplification.
  OpenCode groups successive writes, warns about removed tests and keeps
  package checks pending until the optional `--finish` baseline is confirmed.
- Implementation comparisons support `without-go-*` arms, test replay with
  `-prove-tests`, changed-line mutation probes and cost per valid result.

- OpenCode routes multi-edit and patch operations, groups package checks
  within a patch and reminds agents about contract tests and final checks.
  Optional benchmark telemetry separates rejected edits from successful ones.
- `abrun` reports new production lint findings separately and accepts
  `-race-tests` for implementation tasks. Mutation scoring distinguishes
  test failures from missing evidence. Go guidance covers test overlap,
  response cleanup and verification after edits.

- Ten trigger cases and two executable implementation tasks cover new routing,
  blocking worker shutdown and replay after a committed charge.
- `evalrun` accepts a plugin snapshot, trigger filter and Claude effort level
  for paired comparisons with the same prompts.
- The Reader Pass now checks the full diff for unnecessary complexity.
  Test audits cover weak assertions, whole suites and overlapping cases
  across layers. New guidance covers local calls replacing network hops,
  persisted state across releases, reproducible Go binaries, partial startup
  cleanup, worker lifetimes and service runbooks. Ten validation cases
  exercise these decisions.
- A monthly read-only Source Watch reports changes to upstream guidance.
- opencode 2 plugin `hooks/opencode/golang-skills.ts` runs the Claude Code
  hooks through `go-hook-helper.sh opencode`: routing note, ladder,
  skill-load gate, edit checks and receipts. `abrun -opencode-hooks`
  installs it in every arm home.
- `abrun` reports OpenCode steps, shell calls, skills loaded before the first
  Go edit attempt and whether it targeted a test file. It records
  `-opencode-hooks` and shows total spend per valid run when all costs are known.
- `abrun` lists failed golden tests and subtests in `golden_failed_tests`
  alongside the full `go_failure` output. The implementation corpus adds
  provider email, multipart input, patch maps and request-scoped logging.

### Changed

- README: the old benchmark results are replaced with the 2026-12-21 OpenCode run
  of DeepSeek V4.1 Flash and Muse Ember 1.1 with hooks. Without hooks,
  DeepSeek V4.1 Flash loaded a skill in only 3 of 36 runs.
- The prompt hook names `go-testing` beside `go-code-review` for a review of
  tests. For a general Go question or a standalone document (runbook, README,
  design doc, ADR), it asks the agent to load the skill that owns the topic.
  Questions about the repository's code stay silent.
- Shorter descriptions cover five skills. Source Watch links both file versions.
  Plugin versions again match the latest tag until the next release.
- The bundled `golangci.yml` enables `asciicheck`, `bidichk`, `copyloopvar`
  and `gocritic`. It adds the `nilness` and `unusedwrite` checks to `govet`
  and sets `run.timeout: 5m`. `go-linting` and `go-verify` advise the user
  to enable `revive` if the repository config omits it.
- Simplified the Go implementation and refactoring instructions, including
  the session startup guidance. Clarified checks for security fixes, SQL Server
  updates, allocation costs, and project instructions.
- Simplified Go skill descriptions, reference instructions and the refactor
  report. Clarified when to keep a helper and how to classify project rules.

- `go-project-instructions` now puts conditions before actions when it writes
  `AGENTS.md` and `CLAUDE.md`. It checks that rewrites keep warnings,
  exceptions and the difference between required and optional steps.

- Keep contract tests in the final diff and identify cases that failed or
  could not run. Check each mail caller separately. Test partial updates
  against stored values and streaming uploads at the byte limit.
  Use the package’s context logger to preserve request and job fields.

- The routing note and edit gate now recognize mail recipients, CSV readers,
  upload parameters and HTTP request bodies. The Go workflow loads owners
  before editing. It covers recipient visibility, early rejection of oversized
  imports and omitted fields in partial updates. The gate also recognizes
  provider calls to `SendEmail` and `SendMail`, multipart readers and
  `patch map[string]any`. Security summaries must cite a test or trace.
- In the original 17-task implementation comparison, DeepSeek V4.1 Flash
  with OpenCode hooks passed 47/51 → 50/51 golden runs. Across eight
  newsletter runs per arm it passed 0/8 → 8/8. Sonnet 5.5 without shell
  access passed 50/51 in both arms. These runs changed both routing and
  skill text. With skill text held fixed at `34369a6`, Flash passed 10/10
  with each routing version on newsletter and casefile. On casefile,
  `go-security` loads rose from 0/5 to 5/5.

- Rewrote Go skill instructions in simplified technical English. The steps
  distinguish new implementations, diagnosed fixes and refactors, and state
  when to run checks and what evidence to report.

- Refactors now revisit lint findings and `go fix` suggestions in rewritten
  logic before reporting. The idiom card covers literal errors and string
  accumulation in loops.
- A single-package refactor loads `go-style-core` up front and the owner of
  each decision it changes; `go-testing` only for tests beyond an output
  table, `go-linting` only to read a failing check, references only on
  their trigger. opencode A/B (DeepSeek V4.1 Flash, refactor corpus, n=4):
  $/run 0.0102 → 0.0075 with Δlines and golden unchanged.
- Folding branches keeps each branch's exact output; a test pins it first.

- Go implementation and refactoring now check which behavior must stay
  unchanged for each caller of shared code. Reviews check callers outside
  the diff and both sides of changed limits.
- Over-engineering audits use `merge:` for duplicated policy and `split:`
  for independent responsibilities. New abstractions need a concrete use.
- Shortened seven skill descriptions and split HTTP client and handler
  guidance. Load detailed test examples, optimization advice, boundary
  controls and guide audit steps only for the corresponding decisions.
- Added scenario budgets and paired evaluation instructions for skill
  selection, review coverage, contract tests and refactor modes.

### Fixed

- Quality grading rejects duplicate, missing and invalid checklist results.
  Go instruction audits route to go-project-instructions. Refactoring loads
  go-testing before any test edit. Mutation probes stop on setup failure.
- Startup cleanup interrupts blocking I/O before the join. Test removals
  distinguish duplication from retired contracts. Binary checks verify the
  shipped digest against trusted provenance.
- `verify-refactor.sh` uses the project lint config or explicitly selects
  the bundled config for both `baseline` and `after`. This catches findings
  the default linters missed.
- `abrun` now counts completed OpenCode skill calls from both `input.id`
  and `input.name`. Runs using `input.id` previously showed 0% skill usage.
- Read-only refactor audits rank findings by maintenance cost and omit unmeasured
  savings. Only Apply reports measured changes.
- Refactor analysis and proposals stop at the reply. Only authorized Apply
  runs baseline and final checks, including applicable benchmarks.

- Repository reviews cover all entry points and shared packages, name gaps,
  and distinguish deliberate skips from unavailable evidence even on failure.
- Review regression tests against the original failure mechanism. Assess
  alternative evidence when a test cannot reproduce it.
- Contract tests distinguish omission, null and empty collections where
  observable. The PATCH example rejects null tags without modifying storage.

## [1.62.4] - 2026-12-15

### Fixed

- Review requests about changes pending production now route to
  `go-code-review` even from a clean monorepo root when committed Go files
  differ from the merge base with `origin/production` or local `production`.

## [1.62.3] - 2026-12-13

### Changed

- `go-project-instructions` reconciles an existing `AGENTS.md`/`CLAUDE.md`
  pair: shared rules move once into `AGENTS.md`, `CLAUDE.md` keeps
  `@AGENTS.md` plus Claude-only lines, and a rewrite request restructures
  the result while every original clause is accounted for. The skill checks
  imports and effective coverage for each host before removing copies.
- Guide rewrites retain externally cited or owner-required rule IDs.
  A numbering legend alone no longer justifies keeping unused IDs.
  Plain wording preserves priority and clarifies when to invoke tools.
- The audit looks for documented local constraints such as compatibility
  checks, latency budgets and production access rules. Above 200 expanded
  lines it reviews what can load on demand before recommending a split.

## [1.62.2] - 2026-12-13

### Changed

- `go-project-instructions` flags uncited rule IDs, severity labels and text
  that does not affect decisions. Guide edits preserve cited IDs and express
  required, recommended and optional actions in plain language.

## [1.62.1] - 2026-12-12

### Changed

- `go-security-audit` separates skipped checks from missing proof, lists questions for owners and compares supplied reports. Request JSON for a structured release review.

## [1.62.0] - 2026-12-12

### Added

- `go-security-audit` compares supplied Go compliance requirements with evidence on explicit request, without agents or scans.
- `evals/cmd/skilldrift` compares a checkout's skills with an installed copy.

### Changed

- Split on-demand guidance into new references: `go-code` NEW-CODE.md,
  `go-performance` ALLOCATIONS.md and CACHING.md, `go-style-core`
  REPORTING.md. `go-performance` RUNTIME.md and STRING-OPTIMIZATION.md and
  `go-generics` CONSTRAINTS.md are removed; their guidance moved into the
  skill bodies and the new references.
- New structural tests pin the context budget, guidance contracts, and
  review examples.

### Fixed

- Route test-only HTTP stubs and recorders to `go-testing`. Keep `go-http` for production behavior.
- Separate race and ordinary test evidence, align gate conditions, correct HTTP timeout and logging examples, and replace overlapping validation cases.

## [1.61.1] - 2026-12-12

### Changed

- `go-project-instructions` now checks each part of a compound rule,
  groups verified checks under their gate command and reports why any
  checkable requirements remain in AGENTS.md or CLAUDE.md. For sparse
  guides it also suggests missing lint and pre-commit checks.

- `go-documentation` preserves API promises when shortening comments and
  flags unsupported guarantees. `go-code-review` checks proposed fixes
  against caller contracts before recommending them.

### Fixed

- The prompt hook routes "why does it fail? fix it" (`Почему worker.go
  падает? Исправь это`) to `go-troubleshooting` instead of `go-code`: a
  fix request no longer skips the diagnosis it asks for. A pasted
  diagnostic with only "fix" still routes to `go-code`.

## [1.61.0] - 2026-12-12

### Changed

- Go routing starts with diagnosis for root-cause requests and unexplained
  slowdowns. Review and diagnosis now explain when to switch to a requested
  fix and how to recheck it. The prompt hook and client instructions include
  `go-packages` for module and workspace updates.

## [1.60.1] - 2026-12-12

### Changed

- Cursor now covers module and workspace edits explicitly. Go routing clarifies
  when retries need error handling and when a refactor changes behavior.
  Dependency guidance shows how to check the API a build actually uses.

## [1.60.0] - 2026-12-12

### Changed

- Go performance guidance separates benchmark gains from correctness checks
  and production impact. It covers comparable workloads, experiment records,
  regression tests and diagnosing latency before and after rollout.

- Go implementation checks uncertain assumptions early and verifies each
  completed behavior before extending it. New examples cover streaming,
  shared contracts and staged rollouts.

- Go reviews compare tests and code with acceptance criteria, check findings
  against callers and distinguish author claims from observed results.
  Short review questions with inline Go patches route to go-code-review.
  Refactor reviews trace state across files and dependency reviews check
  patch releases against the APIs in use.

- Go implementation pauses dependent steps on unexpected failures and retains
  the first diagnostic. Troubleshooting covers test attribution, failed
  reproductions and temporary probes. The prompt hook recognizes compiler
  and test output and questions about broken Go changes.

- go-project-instructions targets GPT-6.3 Astra and Claude Opus 5.5.
  It uses recurring mistakes to guide edits, preserves explicit policy
  when code diverges, and compares on-demand routing and cost per
  successful task after checking quality on both hosts.

- CI: `actions/checkout`, `actions/setup-go`, `actions/setup-node`, and
  `actions/upload-artifact` move to v7, which run on Node.js 24 instead of
  the deprecated Node.js 20; the `evals` job installs Claude Code on
  Node.js 26 (current LTS) instead of the end-of-life Node.js 20.

## [1.59.3] - 2026-12-11

### Added

- go-project-instructions: a `convertible` class for a guide rule that a
  tool the project does not yet run could check over the rule's whole
  scope (a golangci-lint linter, a `gosec` rule, `govulncheck`, a `go vet`
  analyzer, `go mod tidy -diff`). The audit lists such rules with the
  check, rule ID, and configuration line; a request to replace guide text
  with checks converts them, removing a rule only after its check fails on
  a deliberate violation and passes on the tree, and stopping when the
  tree already has findings. A check that sees one form of the violation
  leaves the rule as prose. `references/CHECK-MAP.md` maps common guide
  wording to checks, marked full or partial, with the gosec catalogue
  taken from the version golangci-lint v2.15.0 bundles (v2.29.0) rather
  than the securego.io rule page, which stops at seven rules.
  `TestCheckMapFires` runs golangci-lint over
  `evals/fixtures/instructions/checkmap/` and fails when a linter or gosec
  ID the map names reports nothing there.

## [1.59.2] - 2026-12-11

### Changed

- go-project-instructions: guides get shorter and harder to misread, per
  published context-file studies. A repository overview, directory tree,
  or README summary is generic and goes; a new guide is written from the
  traced evidence, not from `/init`, and keeps only locations a name or
  listing would mislead about. Rules are written as prohibitions or
  prescriptions with a reason, not conditionals. A new or rewritten root
  guide carries one line giving the existing code precedence over a stale
  guide. A slow full check gets a one-package command beside it. Security
  boundaries are reported as needing host permissions or a hook, since a
  guide is advice. Other agent rule files in scope (`.cursor/rules/`,
  `.github/copilot-instructions.md`, `GEMINI.md`) are checked for
  divergent rules. Quality eval 79 covers rewriting a stale `/init`
  guide.

## [1.59.1] - 2026-12-11

### Changed

- go-project-instructions: a new workflow step 4 classifies every rule in
  the guides in scope, not only checkable claims, as exactly one of false,
  conflicting, enforced, duplicate, generic, or project (first match wins),
  with evidence; when unsure, a rule is project. A copy counts as a
  duplicate only when the same host loads the other copy for the same
  scope: Codex stops at the git root, so a nested repository's
  `AGENTS.md` keeps rules the workspace guide above it also states.
  "Preserve explicit project policy" now covers project and conflicting
  rules only; an RFC-style keyword does not make a generic, enforced,
  false, or duplicate rule policy, and an update request authorizes
  removing them. An audit lists those rules in a table with class,
  location, and evidence, plus the always-loaded line count after the
  removals; an update that follows the audit covers them unless the user
  narrows it. Conflicting rules still wait for the user's choice. Steps
  4-6 become 5-7. Quality eval 78 covers the classification.

## [1.59.0] - 2026-12-11

### Added

- go-security `scripts/check-bounds.sh`: a syntax check, standard library
  only, for the bounds a request's work can lack — `io.ReadAll` of a response
  body or a decompressed stream without `io.LimitReader`, `csv.Reader.ReadAll`,
  excelize `GetRows` and a workbook opened without `UnzipSizeLimit`, an
  errgroup `Go` in a loop with no `SetLimit`, a `go` statement in an HTTP
  handler, and `make` sized by an unchecked `strconv` result. It shares the
  scripts' contract (`--json`, `--limit`, exit 0/1/2, `no_go_files`,
  `parse_error`) and takes `// check-bounds:ok <reason>`; a directive without
  a reason is itself a finding. gosec's G110 and G120 stay with the lint
  check. The edit hook runs it on each edited non-test file as a file-scoped
  `bounds` receipt, like gofmt (`GOLANG_SKILLS_EDIT_BOUNDS=off` turns it off);
  the gate summary lists it for a direct run, the Stop gate checks a
  `bounds: pass (hook)` claim, and the usage log counts its rules. RESOURCES.md,
  go-http, go-concurrency, and go-code's closing gate name the check beside
  the rules it covers; their text is unchanged. Fixtures:
  `evals/fixtures/bounds/`. The SKILL.md size ceiling rises from 26 KB to
  27 KB (`maxSkillBytes`): go-code had 16 bytes left for its gate line.
- Bounds on the work a request can cause. go-database `## Bounded Reads`: a
  collection that grows with use, the children of one record included, takes
  a page and a keyset cursor; a page number from input is clamped; an export
  streams under a row cap; a list the client sends has a maximum length
  before SQL is built; a full read the contract allows is recorded beside the
  query. go-security `RESOURCES.md` adds XLSX and CSV import bounds and the
  maximum length of a collection the client sends to the decoder table, and
  owns the discovery method of the `RESOURCES` audit family (what grows, the
  owner of each bound, the candidate's growth source); AUDIT.md routes the
  family to it. go-concurrency names a goroutine started per request or event
  as fan-out across requests; go-resilience states the overflow policy of
  that queue and the outbox for effects the contract requires.
  SECRETS-AND-CRYPTO `### Messages a request sends`: a per-recipient cooldown,
  checked and reserved in one statement, for every email, one-time code, call,
  or push a request makes the server send. go-http: the body cap comes before
  every layer that reads the body, and a `Content-Type` exempted from it gets
  its own; go-logging OBSERVABILITY: request bodies stay out of traces.
  go-code's Security Check asks what the input can cost; go-security's Quick
  Reference and go-code-review's checklist carry the same bound.
- Write-time preconditions. go-database `## Transactions`: any precondition
  of a write — the record's state, membership, an active account, a cooldown —
  sits in the write's `WHERE` with one changed row required, or is read under
  a row lock in the same transaction; a sequential number comes from a
  sequence or a unique constraint, never `MAX + 1`. New
  `references/SQLSERVER.md` (go-mssqldb): parameters, `OUTPUT` instead of
  `RETURNING`, `UPDLOCK`/`HOLDLOCK` under `READ_COMMITTED_SNAPSHOT`, keyset
  pages without row-value comparison, the 2,100-parameter ceiling and lists
  as one table-valued or JSON parameter, sequences, and error numbers 1205,
  2601, 2627, 8003. go-security: check-then-act in ACCESS-CONTROL and the
  Quick Reference covers state, membership, and an active account; an account
  disable revokes pending reset, invite, and set-password tokens, and a token
  is consumed only while the account is active; the writable fields of a
  request depend on its action and state. `SIGNATURES.md` adds the check of a
  signature and certificate a client submits — over the server's copy of the
  document, chained at the signing time, bound to the user's identifier —
  before the state changes, with a tested example. go-code's Security Check
  asks whether the precondition still holds at the write.
- What crosses the boundary outside the HTTP response. go-security's Quick
  Reference keeps error detail server-side on every channel the client sees —
  an import report or export, an email, a notification — not only the
  response. INJECTION.md: the server decides an upload's type at intake from
  its bytes and an extension allowlist, and an outbound proxy matches the
  whole path from a fixed set. SECRETS-AND-CRYPTO `Keeping secrets out of
  output`: Bcc addresses go only into the envelope, and a mail header value
  from input is rejected on CR or LF.
- evals: review fixture `approvals` seeds nine defects of these classes — an
  unbounded child-collection read, a precondition read before the write
  transaction, a recovery cooldown as `COUNT` then `INSERT`, set-password links
  that survive deactivation, a goroutine per audit event, Bcc in the `To`
  header, a CSV import read whole, database error text in the import report,
  and a client signature stored unverified — each beside a correct bait.
  Implement fixture `casefile`: hidden tests check the page bound and cursor
  of a comment list, an import rejected past its row cap before any write,
  one recovery mail for concurrent requests, a password refused when the
  account is deactivated before the write, and an import report without
  database detail. Measured with `abrun` on the opencode runner
  (`muse-ember-1.1-free`, `-n 3`, arms `no-skill`, `reference` = 1.58.0,
  `baseline` = this tree): on `approvals` every arm finds 0.96 of the defects,
  and either skill tree halves the bait hits (0.33 → 0.17); on `casefile` the
  hidden tests pass in 1 of 3 `no-skill` runs and in 3 of 3 for both skill
  trees. The new rules show no difference from 1.58.0 on these fixtures for
  this model, so no effect is claimed; the raw JSON is kept outside the
  repository.

### Changed

- go-security: inbound webhook signatures moved unchanged from
  `SECRETS-AND-CRYPTO.md` to the new `references/SIGNATURES.md`, which owns
  signatures made by someone else; the decoder size bounds (JSON, XML, regex,
  a size parsed from input, compressed input, fetched bodies, multipart) moved
  unchanged from `INJECTION.md` to the new `references/RESOURCES.md`.
  `INJECTION.md#decoding-untrusted-structures` keeps the struct-target rule,
  the response mirror, and `encoding/gob`, and links the moved table.
- go-code: the two go-style-core reference rows and the two go-packages rows
  of the routing table are merged, each pair into one row with the same owner;
  the Resource Routing pointer to `JSON-V2.md` is removed, since the routing
  table row and Plain Code already route there; the LADDER line's note on the
  session-start hook is shortened. The Security Check gains two questions
  within the file's size ceiling.

## [1.58.0] - 2026-12-11

### Added

- README: how to run a security audit — the request for each mode, what
  each runs, the report header, and the `audit-store.sh` commands that check
  a report, resume a run, and compare with a previous audit.
- go-security: `references/VALIDATION.md` owns the validation of a deep-audit
  candidate — what a validator gets and returns, the procedure, the focus of a
  vote, the candidate statuses, `evidence_level`, the decision rule, and the
  mechanism and control vocabulary a finding's fingerprint is built from.
  `references/ORCHESTRATION.md` owns who coordinates, the agent roster with
  models, what each task carries and returns, the run store outside the
  audited tree, the coverage review of the inventory, resuming a run, and the
  one-context path. AUDIT.md keeps the phases, the ledger, the families,
  dedup, and the verdict, and routes to both.
- go-security: `assets/audit-contracts.schema.json`, one JSON Schema (draft
  2020-12) for the records a deep audit exchanges — task, inventory, graph,
  ledger row, candidate, vote, finding, tool run, test run, attack path,
  review request, remediation, baseline entry — written in the subset of
  keywords the store checks. `scripts/audit-store.sh` keeps a run's records
  outside the audited tree (`init` refuses a store inside it), checks each
  record against the schema and the rules a shape cannot state before storing
  it (`add`), computes coverage and `completion` from the stored ledger,
  candidates, and coverage review (`status`), prints a finding's fingerprint
  (`fingerprint`), classifies findings against a previous run as `NEW`,
  `EXISTING`, `FIXED`, `REGRESSED`, `ACCEPTED_RISK`, or `NOT_RECHECKED`
  (`diff`), and refuses to continue a run whose tree changed (`resume`).
  `docs/SCRIPT_JSON_CONTRACTS.md` has its JSON; `TestScriptFunctional/AuditStore`
  and `TestAuditContractsSchema` pin it against `evals/fixtures/security/`.
- `agents/go-security-mapper.md` (Sonnet, read-only) builds the application
  map of a deep audit — entry points, middleware in registration order, trust
  boundaries, sensitive operations, build variants, outbound clients — and
  judges nothing. `agents/go-security-validator.md` (Opus, read-only) casts
  one vote on one claim from the position that the claim is wrong, without the
  discoverer's verdict; it also answers a resolve question and runs the
  coverage review of the map. Both are started only by an explicit deep-audit
  request or by name. The SubagentStart hooks stay silent for them, in both
  name forms. `TestSecurityTeam` pins each security agent's model, tools,
  trigger, and owner reference.
- abrun, review corpus: every result carries `precision`, `recall`, `f1`,
  `fp_rate` on baits, `validation_accuracy` (key defects kept as findings,
  baits listed under a rejected-candidates heading), and
  `cost_per_true_finding`; the report's `review_metrics` adds
  `reproducibility` per arm, the mean pairwise Jaccard of `found_ids` across
  repetitions. A metric with an empty denominator is `null`. `-arms tools`
  adds an arm that runs no model — gosec through golangci-lint and
  govulncheck on the fixture, scored by the same key; a missing tool is an
  error of the run, left out of the means. `-audit -team` (with `-shell go`)
  asks for an audit coordinated across the security agents, records
  `audit: "team"`, and counts agent starts by `subagent_type` in `steps`.
  With `-runner opencode`, `-vote-model <model>` adds
  `go-security-validator-alt`, the validator pinned to that model, since
  opencode's task tool takes no model, and asks the coordinator to cast the
  deep mode's different-model vote through it.
- abrun: `-remediate` (review corpus, claude runner, `-shell go`) hands the
  session the fixture's findings with permission to fix them and lets it
  edit; afterwards the fixture's own tests and hidden exploit tests from
  `_golden/<fixture>/` run against the tree it left. A result's `remediation`
  holds the defects whose exploit test now passes and whether the run
  regressed (the build, `go vet`, a test of the fixture, or the lint count);
  `remediation_rates` gives the success and regression rate per arm. The
  `payouts`, `console`, and new `tenantlink` fixtures carry exploit tests and
  a reference fix under `fixed/`; `TestExploitTestsFailThenPass` proves each
  test fails on the fixture and passes with that fix. `tenantlink` is a
  review fixture of two services — a gateway route that skips the tenant
  check and a reports service that reads with an all-tenants service
  identity — for the cross-service attack path.
- go-security: `scripts/security-map.sh` builds a security graph of a Go
  module with `go list`, `go/parser`, and `go/types` and no new module:
  entry points (net/http `ServeMux`, chi, gin, echo, fiber, gorilla/mux, gRPC
  `Register…Server`, Temporal workflows and activities, cobra commands and
  `main`, queue consumers, cron jobs), middleware and handler wrappers, sinks
  (SQL, `os/exec`, files, outbound HTTP, `template.HTML`, `unsafe`, cgo),
  `//go:build` constraints with the variants a node belongs to, and syntactic
  call edges. Routes registered from a table or a variable, calls through an
  interface with no single implementation in the module, function values,
  reflection, and plugins are listed under `unresolved`, and the script
  exits 1 when that list is not empty; `limits` states what the graph leaves
  out by construction. It downloads nothing and runs no repository code. The
  mapper agent and ORCHESTRATION.md start the application map from it;
  `TestScriptFunctional/SecurityMap` pins it against
  `evals/fixtures/security-map/`.
- go-security: three discovery methods for a deep audit, each with a
  read-only agent. `references/ATTACK-PATHS.md` and
  `agents/go-security-attack-path.md` (Opus) look, after dedup in `full` and
  `deep`, for chains of validated findings and hardening items that cross a
  boundary none crosses alone — inside one service, between services, or
  through a service account; a path is validated by the same decision rule
  and has its own rank. `references/BUSINESS-LOGIC.md` and
  `agents/go-business-logic-auditor.md` (Opus) derive invariants and walk the
  sequences that break them — repeated delivery, retries, concurrent
  requests, check-then-act across transactions, Temporal activities, queue
  consumers — and record an unsettled business rule as a limitation, not a
  candidate. `references/SUPPLY-CHAIN.md` and
  `agents/go-supply-chain-auditor.md` (Sonnet) open one ledger row per scope
  item — vulnerable symbols, module directives, verification settings,
  build-time code, linked code, CI, container builds, provenance — so a clean
  `govulncheck` closes only its own row. AUDIT.md's `LOGIC` and `SUPPLY` rows
  and a new attack-paths phase route to them; the SubagentStart hooks stay
  silent for all three agents.
- go-security: `references/REMEDIATION.md`, an opt-in workflow for fixing
  audit findings that never starts from an audit: a recorded permission
  naming the findings, only `verified` and `plausible` ones (a hardening item
  by name), a test that shows the effect before the fix and passes after it,
  in an isolated copy on synthetic data, a fix bounded to the root cause and
  its variants with exported contracts held and a contract change asked
  first, the verification gate, and re-validation of the diff by a context
  that did not write it. `agents/go-security-test-engineer.md` (Sonnet) and
  `agents/go-security-remediator.md` (Opus) carry it out; both write Go, so
  the SubagentStart hooks give them the routing note and the ladder and the
  routing gate applies. `agents/go-security-judge.md` (Opus, read-only)
  reviews an audit's or a remediation's report against the run's records and
  returns review requests; it changes no status.

### Changed

- Deep security audits: `completion: COMPLETE` now needs no `pending`,
  `blocked`, or `partial` ledger row, a decision for every material
  candidate, and a closed coverage review of the inventory; a `partial` row
  used to pass. A `refute` whose control holds no longer rejects a candidate
  that a `confirm` reached by a path around that control: the conflict goes to
  a separate resolve vote, and the candidate stays `pending` until it returns.
  A context that did not build the inventory reviews it before the ledger
  opens. Discovery returns candidates without a status: `go-security-auditor`
  with `role: discover` proposes, and its `role: validate` stays for sessions
  without the validator agent. The report template
  gains a fingerprint per finding, an attack-paths section, and the coverage
  review.
- abrun: `-shell go` now works with `-runner opencode`. The arm home's
  `opencode.json` limits bash to `go`, `gofmt`, `golangci-lint`,
  `govulncheck`, `cd`, and `bash`, the commands a claude `-shell go` session
  may run; without `-shell` an opencode session keeps opencode's own
  unrestricted bash, as before. opencode results now count shell calls in
  `commands` (tool `bash` in opencode 1.x, `shell` in 2.x).

## [1.57.1] - 2026-12-10

### Changed

- Deep security audits check whether a candidate's path is included in a
  supported build, give independent validators in `deep` distinct areas to
  emphasize, and record decisive files they were denied access to as unresolved
  evidence.

## [1.57.0] - 2026-12-09

### Added

- go-security: `references/AUDIT.md`, the workflow for an explicitly requested
  deep security audit — snapshot and scope, an entry-point inventory, risk
  ranking of the audit work, a coverage ledger (`pending`, `reviewed`,
  `partial`, `blocked`, `not-applicable`; coverage is `null` on an empty
  denominator), discovery by nine families routed to the existing owner
  references, validation apart from discovery — one validator vote per candidate in
  `quick` and `full`, three in `deep`, each trying to disprove the claim, with a quorum
  rule that sets the status and caps the rank at the lowest confirming vote —
  with the statuses `rejected`, `not-reachable`, `hardening`, and `pending`
  beside REVIEW.md's `verified` and `plausible`, an `evidence_level`,
  root-cause dedup with variants, and a verdict in two fields (`result`, `completion`). `assets/audit-report.md` is
  the report it fills in. REVIEW.md keeps the evidence markers and ranks.
- `agents/go-security-auditor.md`: a read-only Claude Code agent for an
  explicitly requested deep security audit, run as a worker: the requesting
  session coordinates by AUDIT.md (a subagent cannot start another) and
  starts it with `role: discover` or `role: validate` (one vote); without a
  role it audits alone with `self-review`. It has no Edit, Write, or Agent
  tool. go-code-review sends a deep-audit request to AUDIT.md;
  Codex, Cursor, and skills-only installs follow AUDIT.md
  (`docs/HOST_PLUGINS.md`). `TestSecurityAuditorAgent` and
  `TestSecurityAuditWorkflow` pin its contract and AUDIT.md's vocabulary.
- abrun: `-audit` runs the review corpus with a deep-audit prompt naming
  `go-security-auditor` and gives plugin sessions the Agent tool; the report
  is scored by the same keys and records `"audit": true`. It needs `-corpus
  review` and `-runner claude` or `-runner opencode` (exit 2 otherwise; under
  opencode each arm home gets the plugin's agents as subagents with edits
  denied), and replaces a fixture's own diff prompt, so such a fixture is
  audited as a whole package.
- abrun review scoring: a citation under a heading that lists what is not a
  finding (rejected candidates, controls checked and found sound, coverage,
  limits) counts toward no defect and no bait, and a bait is hit only by a
  finding's own location, not by a supporting reference to it, nor under a
  hardening heading (whose entries still count toward a defect). A heading
  that cites a location stays a finding's title.
- Review corpus: `payouts` (a retry route that re-queues another owner's
  payout for a worker to execute, a balance checked and debited in two steps
  by concurrent workers, a redelivered message paid twice) and `console` (a
  legacy batch door to an admin-only effect without the role check, a role
  lookup that fails open), each with baits: an owner check, an atomic fee
  hold, a parameterized query, a constant-time token compare, an export opened
  through `os.Root`.
- Review corpus: `shares`, built to separate a refuting validator from a
  single pass — an export job that loads any tenant's document behind a
  tenant-scoped route, a public share link that encodes the stored record
  where the owner's route answers a view, and a signed webhook that restores
  the document named in its unsigned query — with three baits that read as
  defects and are not: an allowlisted `ORDER BY` built with `fmt.Sprintf`, a
  handler whose tenant check sits in the middleware and the store, and a
  sessions map read without a lock after construction.

### Changed

- Hooks: the SubagentStart routing note and the restraint ladder skip the
  read-only `go-security-auditor` agent, as they skip `go-verify`.

## [1.56.0] - 2026-12-09

### Changed

- Go 1.27 is now the minimum for both the toolchain and the module's `go`
  directive; Go 1.26 is no longer supported. The skills drop everything that
  only served older Go: inline `(Go 1.NN+)` markers at or below 1.27,
  `> Minimum Go:` reference headers, "since Go 1.NN" history, and fallbacks for
  an older toolchain or directive (the `goroutineleakprofile` GOEXPERIMENT,
  `httptest.NewServer` at a `go 1.26` directive, per-directive `GOMAXPROCS`
  and timer caveats, among others). Old-idiom-to-current rewrites stay, without
  the version labels. COMPATIBILITY.md keeps one language-feature table and one
  API table with no per-release sections; LANGUAGE-VERSION.md now says to
  report a directive below 1.27 and propose `go mod edit -go=1.27.0` instead
  of writing older forms. `TestNoPreBaselineVersionNotes` fails on any
  pre-baseline marker or note under `skills/`. `hooks/helper` declares
  `go 1.27`, so the hook helper needs a Go 1.27 toolchain.

### Added

- go-linting: the default gate runs `go mod tidy -diff` beside `govulncheck`
  for dependency changes and before release, in each changed or released
  module's directory; a tidy hunk is `fail`. The
  baseline `golangci.yml` enables `nilerr` (an error checked non-nil and then
  dropped into a nil return), after a noise check on `x/sync`, `x/oauth2`,
  `x/net`, `x/crypto`, and this repository's tools: four findings, three a
  known-nil `err` returned and one a deliberate log-and-continue. CONFIGURATION.md covers `setup-go`
  caching (its key file changed from `go.sum` to `go.mod` in v6), a duplicate `actions/cache` step, per-flag-set cache entries, and
  `-trimpath` for releases.
- go-testing: a golden-file pattern (`testdata/*.golden` behind `-update`,
  the first recording checked by hand) and the differential fuzz oracle for a
  port that still has its old implementation.
- go-packages: a committed `replace` to a directory outside the repository,
  and how `go mod edit -json` finds one.
- go-troubleshooting: symptom rows for `inconsistent vendoring` from vendor
  mode (`-mod=vendor` in `GOFLAGS`, or automatic when `vendor/` exists) with a
  missing or stale `vendor/modules.txt`, `-race requires cgo` under
  `CGO_ENABLED=0` (Linux and Windows; macOS runs the race detector without
  cgo), and a local toolchain older than the `go`
  directive under `GOTOOLCHAIN=local`.

## [1.55.2] - 2026-12-08

### Changed

- go-project-instructions: check instruction discovery separately in Codex
  and Claude Code, and evaluate reductions separately on GPT-6.2 Sol and
  Claude Opus 5.5. Instruction ablation preserves required policy and
  untested claims, uses isolated pre-change snapshots, and requires
  mandatory tests to pass before judge scores can justify a cut.

## [1.55.1] - 2026-12-07

### Added

- go-project-instructions: `references/INSTRUCTION-ABLATION.md`, a procedure
  for shrinking agent-facing text. Inventory every guide, skill, and agent doc
  by size and class each claim (restates code, mechanically checkable, expert
  judgment); move checkable rules into linters, types, tests, or CI and delete
  the prose; then keep the rest only if a blind ablation (full text vs domain
  text vs minimal root guide, three isolated runs each, leak-audited
  transcripts, a cut rule fixed before the runs) shows it earns its place.
  The skill description names this request so it triggers the skill.

## [1.55.0] - 2026-12-02

### Added

- The routing hook hands Claude Fable 5.2 and Mythos 5.2 the ownership
  sentence from Anthropic's "Prompting Claude Fable 5.2" guide ("You are the
  owner and long-term maintainer of this codebase, and its design is up to
  you.") as PostToolUse `additionalContext` when the session loads
  `go-code-refactor`. The guide reports consolidation of duplicated code in
  about 75% of runs with it against under 10% without, at 70-80% more output
  tokens. `go-code` does not get it: its minimal diff is what the sentence
  overrides. The model is the payload's `model` field, else the last
  assistant message in `transcript_path`, so a `/model` switch counts.
  `GOLANG_SKILLS_OWNERSHIP=off` turns it off. Not yet measured with abrun.

### Changed

- go-code-refactor, five corrections from a review. `verify-refactor.sh diff`
  judges `go fix`: a hunk of the saved `go fix -diff` not pending at baseline
  (keyed by file and `-`/`+` lines, so a shifted pre-existing hunk is not new)
  sets `"fix":"fail"`, `identical` false, and exit 1; step 5 no longer leaves
  that row out. The summaries record the `target:` pattern and key tests by
  package and name from `go test -json`, so a baseline of `./a` against an
  after run of `./b`, or a `TestContract` that moved between packages, is a
  difference. The LOC counter builds for the host when the caller exported
  GOOS/GOARCH, and the cross-platform vet instruction names GOOS, GOARCH,
  and the build tags. `errors.As` → `errors.AsType` is free only where the
  target is not read after a failed match: `As` leaves a prior value,
  `AsType` returns zero. `check-debt.sh` finds markers with a lexer that
  carries raw-string and block-comment state across lines, so a `// Kept:`
  line inside a multiline raw string is no longer a marker.
- go-code, five corrections from a review. The Security Check now also runs
  on any change to an access control or the operation it protects (shared
  middleware, an authorization helper, a repository tenant filter), with
  allowed and denied cases through the real entry points routed through it,
  not only on a changed entry point. A Contract Table case for an empty JSON
  array decodes into a fresh nil slice and checks no error, non-nil, and
  length zero instead of comparing the trimmed body with `[]`, which rejected
  the valid `[ ]`; bytes are compared only where the representation is the
  contract. A class clause gets a case from an ordinary member too: "any
  method other than `GET`" is tested at `HEAD` and at `POST`, and the example
  checks the status, since `httptest.ResponseRecorder` records the `GET` body
  for `HEAD` while a real server sends none. Step 5 forbids only adding an
  unrequested dependency; other module changes follow go-packages, and tests
  keep the repository's assertion style. Declarations the specification
  requires sit outside the Declaration Budget.
- go-code-review, five corrections from a review. `pre-review.sh` runs
  golangci-lint with `--issues-exit-code=1`: a project config with
  `run.issues-exit-code: 0` turned findings into `pass`, and any other code
  into `unavailable`. Under `--new-from-rev` it reads changed paths
  NUL-separated, so a changed file named outside ASCII (`дані.go`) is no
  longer dropped from the gofmt check. gofmt reads only the directories of
  the packages the target selects, so files under `testdata/`, `vendor/`, or
  a nested module no longer fail the run. On a pull request the procedure
  compares `HEAD` with the PR's head SHA and checks for local edits before
  running the script, and labels the results as the local tree's when they
  differ. The mutation probe starts with a run without the mutation and
  counts only a failure in a test that reaches the inverted line.
- go-defensive, six corrections checked on Go 1.27.4. `TIME-ON-THE-WIRE.md`'s
  `interval()` checks the range before multiplying by `time.Millisecond` and
  returns an error: one millisecond past the limit wrapped to a negative
  Duration. The float-tolerance formula is for finite values (with
  `relTol > 0` it calls `1` equal to `+Inf` and `+Inf` unequal to itself).
  A `time.Time` map key is `t.UTC()`; `UnixNano()` only for a checked date
  range, since `time.Time{}` and a 1754 date share a key. The `os.Root`
  example closes the root and says `Root` does not stop mount points,
  `/proc`, or device files inside the tree. A typed nil panics only when the
  method dereferences its receiver; float division by zero does not panic
  under gc, but the spec leaves that to the implementation, and `NaN != NaN`
  is true.
- go-security, seven corrections from a review. The SSRF allowlist checks
  scheme, port, and host in the partner client's `RoundTripper`, so the first
  request and every redirect pass one rule (the old `CheckRedirect` left the
  first URL to the caller and allowed any port); the example test now covers
  a first URL off the allowlist. The client address starts at `RemoteAddr`,
  and `X-Forwarded-For` counts only behind a proxy of your own. An audit
  checks every Quick Reference row the data flow reaches, with `gosec` as
  evidence: a clean run clears no row, and the XSS row is now `review`. A
  wrapper outside `ServeMux` sees an empty `PathValue`, so tenant membership
  is checked inside the registered route. `CrossOriginProtection` passes
  `GET`, `HEAD`, and `OPTIONS`, and a cookie-authenticated WebSocket checks
  `Origin` at the handshake. `debug.SetCrashOutput` adds a file beside
  stderr rather than replacing it. The description names authentication,
  authorization, tenant isolation, and OAuth or gRPC identity.
- Thirteen corrections from a second review, each reproduced on Go 1.27.4.
  go-http: v2 decodes into what a PATCH request value shares with the record
  at every depth, so a struct field copied by value still has its map changed
  before `RejectUnknownMembers` refuses the body; the rule now copies each
  shared slice, map, and pointer or decodes into a fresh value. Long-lived
  HTTP/2 streams get a client without `Timeout`, which bounds the whole body
  read. go-logging: the `Token` type is a safety net, not a guarantee: `%d`
  prints the raw value and `encoding/json` v1 writes a `map[Token]V` key from
  its string, so a log call names its safe fields. go-performance: a failed
  load deletes only its own entry, not one a newer load stored after an
  invalidation. go-resilience: `retry` checks the context before every
  attempt, the first included. go-error-handling: `context.Cause` returns the
  parent's cause when the parent was canceled first, so the first worker
  error is kept separately. go-linting: a `go fix -diff` with a build or
  analysis error and no hunks is `fail`. go-database: `EXPLAIN ANALYZE` runs
  the statement, so a write is analyzed on a copy inside a rolled-back
  transaction. go-security: `--` counts only in programs that parse it.
  go-troubleshooting: the `git bisect run` command skips a revision whose
  test calls `t.Skip` and calls good only the test's own `PASS`. go-code: the
  Security Check also runs on a fix to an existing path, URL, or command
  check. `verify-refactor.sh` records `test` and `race` as `skip (no test
  passed)` when no test passed, and its `diff` reports `tests_passed` and
  exits 1 at zero. `pre-review.sh` adds the lint config the run used to the
  bar's diff when it lies outside the target path.

### Measured

- **gopls stays out of the skills.** A sentence in go-code-refactor's
  rename/extraction paragraph ("With gopls, `gopls references` and
  `gopls rename -w` cover the static ones.") was measured and not kept.
  `abrun -corpus refactor -gopls cli -model claude-haiku-5-5 -n 5`,
  reference (without) → baseline (with), 25 runs per arm, 0 errors:
  sessions calling gopls 0/25 → 3/25 (4 calls, all on `store`), Δlines
  −16.9 → −17.1, golden 100% → 100%, tool calls/run 17.1 → 17.3, calls
  before the first Go edit 10.9 → 11.0, $/run 0.209 → 0.213. Haiku barely
  uses gopls even when told, and the calls it made changed nothing. Not
  measured: Sonnet/Opus, or a fixture with a cross-file rename, where text
  search would miss more. 1.26.0 removed gopls from the skills; this run
  is the recorded evidence for keeping it out.

## [1.54.0] - 2026-11-30

### Added

- The post-edit hook notes, in a git checkout, each function in the edited
  file that the work since HEAD pushed past cyclomatic complexity 10 (counted
  as gocyclo counts it), or grew while past it. Agents extending their own
  code over many steps concentrate branches in one function (SlopCodeBench,
  arXiv 2603.24755), which a fixed `gocyclo` limit of 30 reports late. The
  baseline is the package at HEAD, so a function moved between files is not
  new; a return-only `if err != nil` is not counted, and test files and
  `testdata/` are skipped. The note is advice in `additionalContext`, never a
  receipt or an exit 2; `GOLANG_SKILLS_EDIT_COMPLEXITY` sets the limit, or
  `off`.

## [1.53.1] - 2026-11-28

### Changed

- `go-project-instructions` keeps the always-loaded guide to rules for every
  task, gives the agent the commands to verify its own change, names the
  check behind an enforced rule instead of restating it, adds rules only on
  evidence, flags rules duplicated across guides, and reports the
  always-loaded line count before and after an update. It also flags a
  guide over 200 lines, a link that does not say when to read its target,
  and a guide never updated since creation while the build changed, and
  keeps project-independent agent behavior rules out of the project guide.
  Rules are reworded to a concrete command or path, `@path` imports count
  toward the size budget, and a `CLAUDE.md` that asks in prose to read
  `AGENTS.md` gets an `@AGENTS.md` import instead.

## [1.53.0] - 2026-11-27

- Add `go-project-instructions` to audit, create, or update `AGENTS.md` and
  `CLAUDE.md` from Go module metadata, build recipes, CI, and existing project
  rules.
- Add `go-performance/references/ZERO-ALLOCATION.md`: the allocation loop
  (count, `alloc_objects` profile, `-gcflags=-m`, one change, guard), how to
  read the escape report and where it misleads (escape is per call site after
  inlining; `does not escape` still allocates a variable `make` over 32
  bytes), escape causes with their fixes, append-style caller-owned buffers,
  and measured traps (`sync.Pool` of `[]byte`, `strings.Builder` converted
  back to bytes).
- Add `### Allocation Traps` to `go-performance`: the four measured traps
  and the append-style shape in the skill body, since sessions did not open
  the reference on their own. The append-style item states its limit: on a
  caller's `io.Writer` the sequence of `Write` calls is behavior, so a
  buffer is reused per write instead of coalescing every unit into one.
- Add evals for the allocation rules: quality 76 asks to rewrite a
  constructor `-gcflags=-m` reports as `moved to heap` although the hot
  caller inlines it and allocates nothing, quality 77 asks for an
  allocation-free export on a caller's `io.Writer`, where writing everything
  once allocates no less than one reused buffer per line and loses the error
  of a writer that fails partway, and a trigger case that routes the
  escape-report question to `go-performance`, not `go-troubleshooting`.
- Add the `statement` perf fixture to `abrun -corpus perf`: a CSV statement
  streamed with `fmt.Fprintf` per line (about 36,000 allocs/op at 5,000
  entries). Its golden test drops the client after the first entry, so a
  speedup that writes the whole statement once or wraps the caller's writer
  in a `bufio.Writer` fails, while one reused buffer per line passes at
  1 alloc/op.

## [1.52.0] - 2026-11-19

- Check security in the `go-code` implementation workflow. Plan boundary
  cases before writing new code, then review the final diff and report the
  security evidence before handoff.
- Trace sensitive operations back to their entry points in security reviews.
  Compare allowed and denied access using the returned data or stored state
  as evidence. The gatekeeper review eval now pairs a tenant-selection defect
  with the membership check that correctly guards the route.
- Load `go-security` for a new or changed handler that reads client input:
  `go-code` step 3 names it, the Security Check asks who may act, what the
  input may set, and what the answer exposes, and new code reports a
  `security:` line. The prompt hook names `go-security` for an HTTP handler
  stub whose contract reads a request body.
- Load `go-security` in a code review for code that checks who may act or
  handles secrets, tokens, or personal data, with or without HTTP.

## [1.51.0] - 2026-11-18

- Start the Go Reader Pass from the current task's diff and keep
  simplifications within the authorized scope.

## [1.50.2] - 2026-11-18

- Run the Reader Pass on Go implementations, fixes, and refactors. Keep
  decisions, error exits, and write order visible in the changed code.
- Choose the JSON API for the target Go build and wire contract. The business
  rule example validates the complete plan before writing, and the manifest
  example reports a zero-byte file as largest when it is the only file.
- In `abrun`, `-repair` retries implementations after a contract failure.
  Production line growth triggers a repair turn for refactors. For performance
  tasks, both golden checks run with the race detector.
- Add a root `.golangci.yml` for `evals/` and `hooks/helper/`: the bundled
  linter set plus recorded exclusions for eval corpora and harness-only gosec
  findings. Both modules lint clean; the remaining findings were fixed in code
  (`errors.AsType`, `exec.CommandContext`, explicit discards, current idioms).

## [1.50.1] - 2026-11-18

- A bare review request ("зроби ревью") at the root of a repository whose Go
  modules sit one or two levels down now gets the go-code-review note.
  The nested module lookup applies only when the request has no subject.
- Repeat Go reviews recheck prior blockers and carry unresolved ones into
  the verdict. Findings are classified against the base revision, and
  pre-review checks run from each in-scope module.

## [1.50.0] - 2026-11-16

- **Review rounds converge.** From Anthropic's "Solving code review at
  Anthropic" (2026): a repeat review of the same change in go-code-review
  scopes itself to the diff since the last review and does not repeat a
  finding the new diff left alone; from the third review on, a recurring
  class of finding asks whether the approach should change. Their git-blame
  count put about 59% of what a looping reviewer flagged in code present
  since its first pass. Unmeasured here: abrun has no multi-round review.
- The review template's Summary opens with the finding count, or
  `Nothing to fix.`, and names changed CI-workflow, auth, payment, release,
  and installer paths as needing a human approver.
- Measured together on one review round (abrun `-corpus review`, 14 fixtures,
  Haiku 5.5 medium, n=2, reference = HEAD before these edits, ~$1): recall
  0.94 → 0.95, must 0.98 → 0.99, $/run flat; as-must 0.89 → 0.83 (118/133
  vs 112/135, Fisher p≈0.22), the drop sitting in runs the new template
  lines never reached. Only 3/28 sessions wrote the new Summary lines, since
  Haiku seldom reads the template; one of the three applied "Needs a human"
  outside the listed paths.
- go-style-core's House Style read list includes a repository `REVIEW.md` on
  a review, the file where code owners state what a failure looks like in
  their part of the tree.

- **abrun records what a session did, not only what it cost.** A claude
  result carries `steps`: `turns` (model responses), `tools` (tool calls by
  tool name, a blocked attempt included), `before_first_go_edit` (tool calls
  before the first `.go` edit was attempted, absent when there was none), and
  `output_tokens` with `thinking_tokens` inside it. The tokens are summed
  over the result event's `modelUsage`: its own `usage` reads zero when the
  work ran in a fork, as in 130 of 315 kept traces (the `/code-review` runs).
  Each arm prints one `steps/run` line of per-run means. Event counts hold
  between separate runs where dollars do not, and until now they had to be
  rebuilt from session transcripts, which expire: a replay of the abrun
  sessions of 2026-10-19..11-14 put the plugin at 13.9 tool calls against 4.6
  for the no-skill arm on the implement corpus (Opus 5.5, medium, 33 sessions
  each; 5.5 of the difference are Skill calls, 2.1 test-file edits), 6.9
  turns against 4.3, and 4.5 times the thinking tokens. The counter agrees
  with an independent count on all 315 kept traces. Other runners and older
  reports leave the field out.

## [1.49.2] - 2026-11-15

- Name go-code-review for a bare review request. "Review the changes" or
  "сделай ревью проекта" names neither Go nor a code element, so the prompt
  hook said nothing, and a review edits nothing, so no gate caught it later.
  A review that is asked for now counts as Go work by fact: the session sits
  in a Go module (`go.mod` or `go.work` in the working directory or above
  it), or the prompt speaks of changes and `git status` lists a changed or
  untracked `.go` file. A review that is only mentioned ("fix the review
  findings", a `review-2026-10-22.md` path, "reviewer") gets no note, and a
  typed `/code-review` is left as it was. The review word also reads the
  Ukrainian spellings `рев'ю` and `ревю`, which used to route a review that
  names Go to go-code. In real sessions of 2026-10-18..11-13 the model loaded
  go-code-review after 3 of 3 bare review prompts that got the note (through
  IDE context, a route 1.32.0 closed) and after 0 of 3 that did not: it took
  the host's built-in code-review skill in 2 and no skill in 1. On the review
  corpus (13 fixtures, 120 seeded defects, medium, Sonnet 5.5 n=3 and Opus
  5.5 n=2) the built-in skill's default recipe found 435 of 600 defects and
  285 of 325 must-fix ones; go-code-review found 582 and 325 at five times
  the session cost, and the model with no skill 567 and 325. The corpus is a
  whole package dense with defects and has no diff to read, so these are
  corpus numbers, not pull-request rates. Replayed over the 48 real prompts
  that hold a review word, with changed Go files in the tree: the note is new
  for 7, each a request to review the changes or a Go project, and for none
  of the requests to review the skills, to fix review findings, or the
  passing mentions; in a tree with only Markdown changed it is new for none
  of this repository's 39.

## [1.49.1] - 2026-11-13

- Reword skill lines that a prompt audit for Opus 5.5 read as contradictory,
  ambiguous, or stale. No rule changes.
- `go-testing`: the Validation note put running the tests in the gate "once,
  at the end of the task", against the Delete Pass and Reader Pass in
  `go-code`, which rerun the cases. "Once" now names the full `-race` run, and
  rerunning the cases in hand between steps is the router's workflow.
- `go-data-structures`: "`Equal`, `Concat`, `Insert`, and `Delete` have none
  and are written by hand" could be read as an instruction to write the loop;
  it now says to replace those loops yourself.
- `go-code`, `go-code-refactor`: the Resource Routing lines said the
  session-start hook prints the whole `LADDER.md`. It prints from the ladder
  heading to the end of the file.
- `go-defensive`: the `root.RemoveAll("ws/..")` observation named go1.27.1
  only. It gave the same result on go1.27.2 and go1.27.3 and now names that
  range.

## [1.49.0] - 2026-11-13

- Add a local usage log. The routing, prompt, and post-edit hooks append one
  line to `usage.jsonl` in the plugin data directory per skill load (with its
  route), per routing-gate block (with the skills it named), and per post-edit
  run (check statuses and the linters that fired). The routing and check state
  is pruned after two days, so until now nothing recorded how the plugin is
  used outside the eval runs. `bash hooks/go-hook-helper.sh stats [--json]
  [--days N] [log ...]` summarizes it: skills loaded per session and never
  loaded, gate blocks and the sessions the gate stopped, failed checks, and
  the sessions each linter and rule fired in. Beside its time, the plugin
  version, and the session id, a line holds names and statuses only. The log
  stays on the machine, rotates at 4 MB, and `GOLANG_SKILLS_USAGE_LOG=off`
  disables it.
- Narrow two owner hints in the prompt note. `go-context` is named for a
  function that returns a `context.Context` and for a stub that takes one
  and whose contract speaks of cancellation, a deadline, or a timeout, no
  longer for any `context.Context` in the target's files. `go-interfaces` is
  named for an interface the target declares only when the router is
  go-code-refactor. The edit gate is unchanged and still names either skill
  at an edit that needs it. In the abrun sessions kept from earlier runs the
  gate's table named `go-context` for an edit in 8 of the 102 sessions whose
  note had named it and `go-interfaces` in 4 of 94; every other hinted owner
  was needed in each of its sessions. Of the 30 fixtures that get an owner
  list the note is the same for 20, reordered for 2, and shorter for 8;
  those 8 ran reference against baseline at medium (Sonnet 5.5, 30 sessions
  per arm over implement, refactor and perf; Opus 5.5, 12 per arm over
  implement). No gate block named either skill, their loads fell from 41 of
  the 68 times the note had named one to 0, and the hidden checks passed in
  34 of 42 sessions before and 37 of 42 after. Session cost moved +3% on
  Sonnet 5.5 and -5.5% on Opus 5.5, both inside run-to-run noise. One side
  effect: a note left with no owner list no longer brings go-testing in with
  the first batch on Sonnet 5.5, whose newsletter test edit was blocked in 9
  of 9 sessions against 5 of 9; the next entry removes it.
- Name go-testing by fact in the prompt note. For a fix or a change to
  existing code the note said "`go-testing` if you write or edit a test";
  when a target package already has a `_test.go` file it now says "too,
  since this package has tests and a change to its code edits them". A
  package without tests keeps the condition: an unconditional form made
  sessions write tests nobody asked for (lintfix, 4 of 6 sessions against 0
  of 12). Sonnet 5.5 at medium, both arms in one run: on newsletter (n=10)
  go-testing came with the router in 10 sessions against 0, the gate blocked
  the test edit in 0 against 9, the hidden checks passed in 7 against 3
  (Fisher p = 0.18), and a session cost $0.199 against $0.226; the perf
  fixtures quotes and tariff (n=3 each) passed 6 of 6 in both arms and added
  no more test lines than before. Opus 5.5 loaded go-testing with the router
  under either form (n=3).
- Fix the post-edit hook on a lint finding without a column, which revive's
  `line-length-limit` prints: it was shown as a failed golangci-lint run and
  its receipt said `unavailable`; it is now a finding in the edited file, or
  one of the count for the package's other files, with a `fail` receipt.

## [1.48.1] - 2026-11-12

- Add native Codex and Cursor plugin manifests and installation catalogs.
  Cursor installs an always-applied Go routing rule. Its manifest explicitly
  disables discovery of Claude hooks and agents.
- Add a Codex `apply_patch` post-edit adapter that checks all surviving Go
  destinations, including renames, using the existing checks and receipts.
  Codex uses its own hook configuration without the Claude skill-load gate.
  Add adapter and packaging regression tests, and run helper tests in CI.

## [1.48.0] - 2026-11-12

Taken from the Ponytail 5 update (github.com/DietrichGebert/ponytail, v5.3.3).
Its rule text is already in the restraint ladder; what is new there is the
benchmark, so this adds its mutation check to abrun and ports two of its task
shapes as fixtures. Opus 5.5 and Sonnet 5.5 at medium ran both fixtures in
the `no-skill` and `baseline` arms (n=3 review, n=5 implement). No reference
arm ran: nothing below is a before/after claim about skill text.

- **abrun scores the tests a run writes.** `-mutants N` injects up to N small
  bugs into the production code a run leaves — a comparison negated, a
  relational boundary moved by one, an `if` whose body no longer runs — one at
  a time in a copy of the tree, and runs the run's own tests against each. A
  result carries `mutation` (`total`, `caught`, `tests`, `survived`), and each
  arm prints two rates: over every valid run, where a run that left no test
  catches nothing, and over the runs that left tests. Off by default: it costs
  one `go test` per mutant. The operators keep types and statement structure,
  so a mutant compiles, and tests that fail before any mutant are reported as
  `mutation_unmeasured` instead of a perfect score.
- **`_implement/newsletter`: a change that reaches a caller nobody named.**
  The prompt asks for `Mailer.Send` to take a list so the weekly digest goes
  out as one message. The hidden test also holds two things the prompt does
  not say: the subscribers must not be shown to each other, and the welcome
  message must still name its one recipient in `To`. Every session of both
  models put the subscribers in `Bcc`. The second check discriminates, and
  against the plugin: the smallest `Send` moves every recipient to `Bcc`, the
  welcome message with them, and rewrites the package's own assertion to
  match. `no-skill` passed 3/5 on Opus 5.5 and 5/5 on Sonnet 5.5, `baseline`
  0/5 and 2/5 (pooled 8/10 against 2/10, Fisher p = 0.02; p = 0.17 on each
  model alone), most failing sessions naming the side effect in their
  reports. The check is a judgment that a welcome message sent as `Bcc` is a
  regression, and no skill text was changed for it. A variant without a
  `Bcc` field (an envelope and a header map) was saturated, 20/20 on the two
  models, and is not kept. The mutation score had nothing to say here: zero
  to six sites per session, every mutant caught.
- **`_review/frontdesk`: defects that exist only at the deployed scale.** A
  booking service whose code is right for one process, with
  `deploy/deployment.yaml` running three replicas on an `emptyDir` volume: a
  mutex around check-then-insert, a closed-day cache updated in one replica, a
  reminder loop every replica runs, letters on a per-pod directory, and one
  control defect that needs no manifest. Recall is 1.00 in all four cells and
  all twelve sessions opened the manifest unasked, so the review checklist
  gets no deployment row: there is no miss for it to fix.
- **A review citation is followed across its ranges.** `frontdesk.go:37,104-116`
  and `` `frontdesk.go:42` / `:99` `` were scored on their first range only, so
  a finding that listed the struct field before the handler counted as a
  miss: 4 of the 60 defect readings above, all found on reading the reviews.
  The later ranges now count as supporting citations of the same file;
  `store.go:94, 3 replicas` still cites one line. A saved report scores higher
  under `-rescore` where it has such citations.
- **Eval sessions run without the operator's `CLAUDE.md` and auto memory.**
  `abrun` and `evalrun` start `claude` with `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1`
  and `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` (`evalplugin.Env`). `--restricted`
  ignores the settings files only, so a `~/.claude/CLAUDE.md` reached every
  arm, the control included.
- **Review findings are numbered across severities** in `review-template.md`
  instead of carrying checkboxes, so an author can answer "fix 2 and 5".
  Unmeasured: abrun scores citations, not the list form.
- **New code marks a known ceiling.** `go-code`'s Delete Pass and a
  `go-code-review` row route to go-code-refactor's `Kept:` / `Ceiling:` /
  `Fix:` marker, whose playbook section now covers a shortcut new code takes,
  and review reads a marker that names its limit as a decision. Unmeasured.

## [1.47.5] - 2026-11-11

Fixes for the 2026-11-10 review of all 24 skills (3 high, 19 medium, 52 low).
The facts below were reproduced on go1.27.1 (go1.26.4 for the 1.26 claims)
and golangci-lint 2.15.0 before the edit, except two taken from the review:
the OpenTelemetry sampler sentence, and the bash quoting, emulated with
`compat42` rather than run on bash 3.2. No model run measured the wording
changes, which are listed last. The review's request for more eval cases
(go-testing, go-generics, go-code-review, go-documentation, go-database) is
not done: new cases need a control run, and the published pass rates are of
the 110 and 75 cases in the tree.

- **The bundled `golangci.yml` stops reporting forms the skills endorse.**
  `recvcheck` now excludes `*.Scan` and `*.UnmarshalJSONFrom`: its built-in
  exclusions cover `UnmarshalJSON` and `UnmarshalText` only, so the
  `Value`/`Scan` pair go-interfaces exempts was a finding, and "fixing" it
  moves `Value` to `*T` and stops the value being a `driver.Valuer`.
  `uniq-by-line: false` shows every linter's finding on a line instead of the
  first (`rowserrcheck` hid `sqlclosecheck`, `errcheck` hid gosec G104), so an
  unchecked error now counts twice in abrun's lint column and the edit hook.
  `evals/fixtures/lint` holds the Valuer/Scanner and json/v2 pairs.
- **Example blocks are linted with that config.** Every block the example
  tests compile is linted while its test runs, and a finding on a line of the
  block fails the test unless `exampleLintFindings` pins it as the wrong form
  the block shows. It found the unchecked `fmt.Fprintln(stderr, …)` in
  `PACKAGE-SIZE.md` and gosec G407 on the random-nonce `aead.Seal` in
  `SECRETS-AND-CRYPTO.md`; the `defer f.Close()` in `SCOPE.md`, the
  `go srv.Serve(lis)` and `conn.Close()` in `GRPC.md`, the template written
  straight into `w` in `INJECTION.md`, and the benchmark of `fmt.Sprint` in
  `BENCHMARKS.md` are fixed the same way.
- **go-security names what gosec reports.** The taint rules G701–G710 and
  G108, G110, G120, G124 were in no skill, the Quick Reference said `review`
  for rows a tool partly covers, and the defended forms drew findings with no
  suppression shown. The `Caught by` column is corrected (G703 passes
  `root.Open`, G708 sees `text/template` only, G110 sees `io.Copy` only), and
  a new section gives the suppression for G704 after the allowlist or through
  `publicClient`, G710 after `localRedirect`, and G120 under `MaxBytesReader`.
  `TestSecurityExampleTaintSuppressions` lints them in handlers behind a mux:
  a suppression that stops working is a gosec finding, one no longer needed a
  `nolintlint` finding. `publicClient` now clones `http.DefaultTransport`
  (a literal left `MaxIdleConns` and `IdleConnTimeout` unlimited while the
  caller names the hosts) and clears `Proxy`.
- **`pre-review.sh` 1.3.0 compares with the merge base.** Against the tip of
  `--new-from-rev`, a branch behind its base showed everything the base
  gained as removed, and the `bar` section reported a deleted test the branch
  never touched. A pattern may be an import path; lint paths are relative to
  the working directory under every configuration; text mode prints `config:`.
- **`bench-verdict.go` 1.1.1 drops NaN and infinite samples.** A
  `b.ReportMetric` of `0/0` hung the U test's tie loop, and `+Inf` failed
  `--json`. A unit the verdict does not judge needs no minimum run count.
- **A file path is read with its package.** `check-docs.sh pay/charge.go`
  reported a missing package comment that sat in `pay/doc.go`, and
  `check-interface-compliance.sh prod/iface.go` found nothing where `./prod`
  found the interface. `check-docs.sh` 1.6.0 also marks findings under
  `internal/` and `cmd/` `advisory` (the exit code is unchanged) and skips
  `Len`, `Less`, `Swap` on a type with all three, as revive does;
  `check-interface-compliance.sh` 1.6.0 counts a call through a value of a
  named func type as a conversion.
- **Other script fixes.** `json_escape` in four scripts quoted the
  replacement, which bash before 4.3 keeps as literal quotes
  (`TestPortability` now rejects the form); four wrappers exited 1 with no
  output when `go env` failed, and now exit 2; `check-debt.sh` 1.1.0 skips
  what `./...` skips, ignores a marker inside a string literal, and takes one
  path; `check-errors.sh` 1.7.0 matches the logged and returned error by name
  (`cerr`, `closeErr`), not only `err`; `verify-refactor.sh` 1.5.0 drops the
  `leaks` mode, which checked no profile and exited 3 outside the contract.
- **Facts corrected.** `if !t.Stop() { <-t.C }` is dead code, not a new
  deadlock; a same-package file move reorders `init()` and `var` side effects
  and can add a build constraint; gob names a registered pointer
  `*pkg.Name`, not by import path; `runtime.scanobject` is `scanObject` and
  `scanSpan` under `gcDrain`; `http.TimeoutHandler` cannot outlast
  `WriteTimeout`, `SetWriteDeadline` can; a gRPC status wrapped with `%w`
  reaches the client with the dependency's code and text; `go build` skips
  the `_test.go` files of another GOOS, `go vet` does not; `hostport` misses
  an inline `fmt.Sprintf` in `net.DialTimeout`; `go fix -atomictypes` and
  `-waitgroupgo` do not exist on a 1.26 toolchain; `dlv` needs
  `--init … --allow-non-terminal-interactive` without a terminal; a float
  division by zero is `±Inf` unless it is `0/0`; `sql.ConvertAssign` takes a
  `driver.ScanContext` first.
- **Examples corrected.** go-resilience's `retry` checks `ctx.Err()` before
  its `select` (with a zero wait the `select` chose between `ctx.Done()` and
  the timer at random, so a cancelled context still made further attempts);
  `Worker.Shutdown` cancels a context instead of closing a channel a
  second call would close again; `signal.NotifyContext` examples call `stop`
  once the context is done, so a second Ctrl-C ends a shutdown that hangs;
  the slices example now prints the aliasing it describes.
- **Wording, not measured.** go-code step 6 loads go-linting only when step 2
  did not; its sample report shows the whole gate with one `skipped`;
  go-linting says when `go fix -diff` is `pass` and the gate block no longer
  writes `./...` for it; go-performance says a verdict costs about 25 s per
  matching row; go-context takes `ctx` in a function that does I/O and not
  "for later"; go-code-refactor names the four `go fix` hunks that change
  behavior, loads go-linting in step 1, and writes its commands with one
  package pattern. One list of generic package names lives in
  `IDENTIFIERS.md`.

## [1.47.4] - 2026-11-05

- **`COMPATIBILITY.md` ships with the skills.** `npx skills add` and
  `bunx skills add` copy only `skills/go-*/`, so the 28 mentions of "the
  plugin repository's COMPATIBILITY.md" pointed at a file a skills-only
  install never had. The policy now lives at
  `skills/go-style-core/references/COMPATIBILITY.md` (listed in go-style-core's
  Resource Routing), every mention is a relative link to it, and
  `go-release-watch.yml`, the tests, and both READMEs read the new path.
  `TestSkillsOnlyInstallLinks` no longer exempts the bare filename.
- **`check-interface-compliance.sh` resolves symlinked directories.** Under
  `/var` on macOS (a symlink to `/private/var`), `go list` reported package
  directories through `getcwd` while the lookup used `$PWD`, so a nested
  module found no export data and came back `incomplete_types` with no
  findings. Both sides of the lookup now go through `filepath.EvalSymlinks`.

## [1.47.3] - 2026-11-05

- **go-http's Clients bullet covers HTTP/2 on a client Transport.** A
  `&http.Transport{}` literal with `DialContext` or `TLSClientConfig` set
  speaks HTTP/1.1 unless `ForceAttemptHTTP2` is true, and any `HTTP2` config
  on it is ignored. A client that keeps HTTP/2 connections open sets
  `SendPingTimeout`. go-code-review's Clients checklist line links both, and
  adds that closing the body is enough without a drain. The new review fixture `upstream`
  seeds four defects from a goperf.dev audit: copy-on-write lost updates
  behind `atomic.Pointer`, the literal Transport, a watch client without
  pings, and a revocation check in `VerifyPeerCertificate`. Haiku 5.5 medium:
  - With no skills (n=3), every defect except pings was found; the ping
    finding was named 0/3.
  - Reference vs this text (n=6 each): `SendPingTimeout` named 0/6 → 5/6
    (Fisher p=0.015); a false "drain the body" finding 5/6 → 0/6 (p=0.015);
    recall 0.80 → 0.97; cost flat ($0.012/run).
  - Copy-on-write, `VerifyPeerCertificate` (also gosec G123 in the gate), and
    the literal itself saturate, so no text was added for them.
- **The Go 1.27 `encoding/json` marshal numbers are corrected again**, in
  go-performance, go-packages, go-code-refactor's `MODERNIZATION.md`, and
  `COMPATIBILITY.md`. 1.47.2 measured payloads with collections and passed
  pointers; a small struct passed by value regresses more. Interleaved
  go1.26.4 vs go1.27.1 runs (linux/amd64, 8 × 300 ms, benchstat):
  - `Marshal` of a five-field struct: +61% by value (1→2 allocs), +22% by
    pointer (allocs unchanged);
  - the same struct with a `[]string`, by value: +71% (1→2 allocs);
  - with a `map[string]string`: +18% (12→9 allocs);
  - `Encoder.Encode`: +55% by value (1→2 allocs), +34% by pointer
    (0 allocs);
  - `GOEXPERIMENT=nojsonv2` on 1.27.1 matches 1.26.4 on every row.

  go-performance now says to pass a pointer on a hot path. goperf.dev's
  "+1 alloc" holds for by-value structs, so 1.47.2's "did not reproduce"
  was wrong. MODERNIZATION.md no longer calls the move to
  `encoding/json/v2` faster.

## [1.47.2] - 2026-11-04

- **The Go 1.27 `encoding/json` marshal claim is corrected** in go-performance,
  go-packages, and `COMPATIBILITY.md`: "marshal at parity" was optimistic.
  Measured go1.26.3 vs go1.27.1 (linux/amd64, 8 × 300 ms, medians): v1
  `Marshal` +15–17% ns/op with fewer allocations (4→3 small, 152→103 for 50
  structs), `Unmarshal` −36% (14→7 allocs), and `encoding/json/v2.Marshal`
  at the v1 speed on 1.27, so the import is still not a speed change.
  goperf.dev's "encoding 48–51% slower, +1 alloc" did not reproduce: the
  allocation count moved the other way.

## [1.47.1] - 2026-10-30

Opus 5.5 abrun, low, n=1, 1.46.2 / 1.47.0 with the edits below except the
first: implement (15 fixtures) golden 15/15 / 15/15, $0.521 / $0.502 per
run; refactor (5 fixtures) golden 5/5 / 5/5, Δlines −18.0 / −14.6. Both arms
end every session on a finished report (`handed_back` 0/20 / 0/20), so the
early-stop wording 1.47.0 added changes nothing measurable on Opus at low.

- **go-code-refactor's fold rules are back in SKILL.md.** 1.47.0 moved the
  completion criteria and the shape choice of Remove Duplication to the End
  to `POLICY-TABLES.md`, and no session in either arm read a reference. On
  `pricing` the trap that text names came back: a slice with a `lookup` loop
  in place of a map, 2 of 4 runs on 1.47.0 (Opus 5.5 low n=1, Haiku 5.5
  medium n=3) against 0 of 4 on 1.46.2, Δlines −40.8 / −49.8 per run. The
  1.47.0 entry's refactor no-regression read the pooled Δlines, which hid
  this fixture. The section, its routing line, and the CATALOG link are
  1.46.2's text again.
- go-code states the comment rule once, in the Delete Pass, with a link to
  go-style-core; the Plain Code bullet that repeated it is gone and its early
  return link moved to the section's opening sentence. The Declaration
  Budget no longer repeats the never-cut list that the Delete Pass and the
  linked ladder already carry.
- go-style-core keeps what the `go` directive is and that the compiler and
  `go vet` (`stdversion`) enforce it; the error texts, the two forms that
  compile at an older directive, and the `//go:build go1.NN` file version
  move verbatim to `references/LANGUAGE-VERSION.md`.

## [1.47.0] - 2026-10-30

From a review against 2026 skill research (arXiv 2606.17819, 2608.23067,
2605.10039, 2607.27250) and Anthropic's Opus 5.5 prompting guide. Haiku 5.5
abrun, medium, n=3, 1.46.2 / this tree: implement (14 fixtures) golden 100% /
100%, test file first 29/42 / 30/42, lint findings 0.36 / 0.36 per run,
$0.0249 / $0.0258; refactor (5 fixtures) golden 100% / 100%, Δlines −17.6 /
−15.8, $0.0169 / $0.0168. A no-regression check, not a gain: Haiku read a
moved reference once in 42 sessions in either tree, and the Opus 5.5
early-stop wording is unmeasured on Opus.

- **Three rules move from text to the lint baseline.** `recvcheck` (mixed
  receivers; its built-in exclusions keep the encoder and `String` exception),
  `containedctx` (a Context in a struct field), and `predeclared` (a local
  named `max` or `len`) join `golangci.yml`, with probes in `fixtures/lint`.
  Each finding on `x/sync`, `x/oauth2`, `x/vuln`, `x/perf`, and this
  repository's tools was a rule a skill states. Rejected after the same check:
  `thelper` (cannot tell a setup helper from a shared test body) and revive
  `deep-exit` (reports `log.Panicf` and `usage()` in package `main`). The
  skills name the linter beside each rule.
- **Text that ends a turn early.** go-style-core's "How Much To Say" asked for
  an initial update and progress updates; a note now goes in the same message
  as the next tool call, since a message without one ends the turn (the Opus
  5.5 guide's early-stop pattern). go-code-review no longer asks which binary
  to review, and go-troubleshooting asks its question beside the next capture.
- **abrun `handed_back`**: a result whose final paragraph announces a next
  step or offers to continue, counted in the routing summary. A headless
  session ends on such a message with the step undone. 0 of 10 kept Haiku 5.5
  review reports match.
- **Rare branches move to references** (verbatim; each SKILL.md keeps a
  routing line and every linked heading): go-packages dependency auditing
  (`DEPENDENCIES.md`), go-logging's observability checklist
  (`OBSERVABILITY.md`), go-security's review mode (`REVIEW.md`) and CORS
  middleware (`ACCESS-CONTROL.md`), go-performance runtime settings
  (`RUNTIME.md`) and the `perf(scope):` rule (`BENCHMARKS.md`), go-defensive
  archive extraction (`ARCHIVES.md`), go-code-refactor package-scale
  architecture, the duplication fold, and `Kept:` markers (`ARCHITECTURE.md`,
  `POLICY-TABLES.md`, `PLAYBOOK.md`), go-testing's `assert.New` in subtests
  (`TEST-ORGANIZATION.md`). go-security's triage tree, a copy of its Quick
  Reference table, is gone after its two extra rows joined the table, and so
  is go-defensive's checklist tree. go-code's Business Rules and go-generics'
  hashing section stay until measured or pinned otherwise.
- Named cases: go-functions says how an option tells unset from an explicit
  zero (`*time.Duration`), go-resilience which errors a breaker counts, and
  go-concurrency that a semaphore's capacity is its limit, not a buffer.

## [1.46.2] - 2026-10-30

abrun implement (account, catalog, feed, gateway, ledger, roster; medium,
n=3, 1.46.1 / this tree): Haiku 5.5 sessions reading `LADDER.md` 9/18 / 0/18,
golden 100% / 100%, $0.0258 / $0.0244 per run; Sonnet 5.5 golden 100% /
100%, $0.255 / $0.250. What "Ship, Then Question" changes in reports is
unmeasured: `skipped:` lines appeared in 1 of 72 reports.

- **The ladder hook prints all of `LADDER.md` below its header**, "Ship,
  Then Question" included, and says the file needs no Read. Given the ladder
  section alone, Haiku 5.5 read the file again in 261 of 678 Go sessions
  (local transcripts, 2026-10-23..29), always before the first edit; Sonnet
  5.5 and Opus 5.5 never did, so they never saw "Ship, Then Question". The
  hook prints 5.2K characters per Go session and subagent instead of 3.6K.
  go-code's and go-code-refactor's routing lines for `LADDER.md` now name
  the heading to look for instead of "the session-start hook".

## [1.46.1] - 2026-10-29

Ideas from "How the Claude Code team does code review" (Addy Osmani,
2026-10-26). Haiku 5.5 abrun on `refunds` (medium, n=5, 1.46.0 / this tree):
recall 0.95 / 1.00; pre-existing defects tagged 3 of 9 found / 8 of 10, change
defects wrongly tagged 0 / 0; must defects reported as Must Fix 0.73 / 0.93;
$0.0113 / $0.0116 per run. The stated-goal row is unproven: both arms find the
double refund 5/5.

- go-code-review: a defect on lines the diff did not change is reported
  tagged `pre-existing`, and the review template's verdict waits only on Must
  Fix findings the change introduced. A Correctness row replays the scenario
  the request or PR description says the change fixes, including twice or
  from two callers at once.
- abrun review corpus: a fixture with `_golden/<task>/base/` is a pull
  request. The session's tree gets two commits (base, change), and the prompt
  is the fixture's `prompt.txt` (the PR description) plus the diff. A key
  defect marked `pre_existing` must sit outside the changed lines and any
  other on one, which `validateReviewFixtures` checks. The score adds
  pre-existing found and tagged, and change defects wrongly tagged.
  New fixture `refunds`: a fix for a double refund that still lets two
  requests through (check-then-act), a sentinel formatted with `%v`, and two
  pre-existing defects outside the diff.

## [1.46.0] - 2026-10-28

Stage 1 of the 2026-10-28 review against Anthropic's skill guidance: no
wording change that needs a model run; moved sections keep their text.
Haiku 5.5 abrun (medium, n=3, 1.45.2 / this tree): refactor golden 100% both,
−17.3 / −16.7 lines; review recall 0.89 / 0.90; implement golden 97% / 100%.
zoning, pooled to n=8, writes 5 more lines (p=0.02) as its longest function
drops from 47 to 40 lines.

- Section order for compaction, which keeps the first 5,000 tokens of each
  skill (boundaries measured with the Opus 5.5 tokenizer, not bytes/2.6):
  go-code-review's checklist follows its own risk order (Less Code,
  Correctness, Security, HTTP, Database, Concurrency, Resilience, Testing, then
  the rest), so Testing's probe rows start at about 4.1K tokens instead of
  past the cut; go-code-refactor puts What "Identical Behavior" Means and
  Delete Before You Restructure right after the Workflow (both end by about
  4.9K tokens of the injected body; Risk Tiers and When Not to Refactor
  follow); go-troubleshooting moves
  Live Capture Boundaries, Fix and Regression Proof, and Investigation Result
  ahead of the symptom tables; go-http moves Partial Updates to the end, so
  Clients starts at about 4.2K; go-code moves Close With The Gate after the
  routing table and Business Rules to the end of Writing New Code.
  `TestCompactionKeepsPerEditRules` pins the order. go-style-core's How Much To
  Say stays where it is: its idiom card already ends near 5.8K, and moving the
  section ahead of it would push the Go 1.27 table rows past the cut.
- hooks: after auto-compaction the routing gate requires the router,
  `go-style-core`, and the edit's owners to be invoked again before the next
  `.go` edit. SessionStart with `source: compact` writes a `compacted` marker
  holding the line count of `loaded`, and the PreToolUse gate counts only
  loads recorded after it (`loaded` stays whole for the verification gate).
  The session note says "before the next edit", a `/go-code` typed after a
  compaction is recorded again, and with no router reloaded the gate asks for
  the one the session used before compaction.
- `allowed-tools` is `Bash(bash ${CLAUDE_SKILL_DIR}/scripts/*)` instead of
  `Bash(bash:*)`, which also passed any `bash -c`; go-linting adds the hook's
  receipt verifier. A `claude -p` smoke run on go-naming ran the script
  without a prompt and refused a `; echo` appended to it. `TestStructure`
  accepts no other grant.
- No `\$N` in a SKILL.md: Codex and opencode show the backslash and the copied
  query fails in PostgreSQL. go-database's transaction keeps the Go shape
  and states the lock-order and `RETURNING` rules in prose (the whole transfer
  stays in SQL-PATTERNS.md); go-resilience's versioned `UPDATE` moved to
  RETRIES-AND-IDEMPOTENCY.md. `TestSkillBodyArgumentPlaceholders` now rejects
  the escaped form too.
- Removed go-testing's `gen-table-test.sh` and `assets/table-test-template.go`
  (the scaffold compiled only for `func(string) string`), with go-testing's
  `allowed-tools`, and go-code-refactor's ARCHITECTURE-EXAMPLES.md (dated
  summaries of community READMEs). Counts: 72 reference files, 10 scripts,
  4 asset templates.
- verify-refactor.sh records a race check it cannot run as a skip: without
  cgo (outside macOS) or on a GOOS/GOARCH without the race detector,
  baseline and after record `race: skip (cgo unavailable)` or
  `skip (unsupported platform)` instead of `race: fail` and a red baseline;
  `--json` gains a `race` field, and `--help` documents `GO_TEST_TIMEOUT`
  (default 5m).
- check-architecture.sh checks for `go.mod` before reading the config and
  reports "no go.mod in <dir>" (naming the parent module's directory when
  there is one) instead of the raw `go list` error; a missing
  `architecture.json` prints a minimal starter file for each layout.
- setup-lint.sh, pre-review.sh, and verify-refactor.sh print the pinned
  `go install …golangci-lint@v2.15.0` for a missing golangci-lint and never
  run it; `pre-review.sh --json` adds `golangci_lint.hint` in that case.
  `TestLintInstallPinMatchesCI` keeps every install command in `skills/` and
  `docs/` on CI's `GOLANGCI_LINT_VERSION`, and go-release-watch lists the new
  places to bump.
- The baseline golangci.yml says why `max-issues-per-linter: 0` and
  `max-same-issues: 0` lift the caps: the defaults (50 per linter, 3 per
  identical text) hide repeats of a finding.
- check-interface-compliance.sh `--help` documents what it lists
  (producer-side interfaces; a finding asks whether a consumer needs the
  interface, not for a compile-time assertion), exit codes 0/1/2, and the
  `status` values.
- evalrun: trigger evals accept an optional `should_not_trigger` list, and a
  case fails when one of those skills fires. The JSON report adds per-case
  `not_want`, `unwanted`, and `precision` (expected skills fired / all go-*
  skills fired) and a pooled `trigger_precision`, also appended to `summary`;
  existing fields are unchanged. A case expecting only an owner counts go-code
  and go-style-core against precision, so compare it between runs, not with 1.
- evalrun and abrun count Read calls per skill file (`go-*/SKILL.md`,
  `go-*/references/*.md`) from the transcript: `skill_reads` per session and a
  report total (per arm in abrun) that lists every file with 0 for one never
  read. evalrun quality sessions now pass `--verbose` so the JSON output
  carries the transcript. Claude runner only.
- `TestLeakValidationEvals` flags a validation quality eval whose prompt
  reappears in skill text (3+ shared word 5-grams or 2+ non-standard-library
  identifiers, each in at most two skill files). The known leaks carry their
  evidence passage, and the test fails once one stops leaking: 19, 34–39, 57,
  59 from the review, and 31, 63, 70, which the guard found.
- References over 100 lines with more than one section carry `## Contents`
  (17 added; the bar was 200). A SKILL.md is capped at 26 KB beside the
  400-line cap, as a ceiling on growth.
- go-packages: the subcommand example's `run` takes `stdout` and `stderr` and
  sets `fs.SetOutput(stderr)`, as the rule in the body says, and both files
  show the same `main`; the example test now checks what reaches `stderr`.
- Links and names: the four AST helpers say "built and run by the script; not
  run or read directly" instead of "patch this"; go-performance and
  go-code-refactor say the same of their Go helpers and tests;
  go-defensive's TIME-ENUMS-TAGS.md is TIME-ON-THE-WIRE.md, without the
  embedding stub; go-naming routes name length to VARIABLES.md;
  LEVELS-AND-CONTEXT.md routes the redaction form to go-logging's What NOT to
  Log; WEB-SERVER.md drops the one-row Skills Applied table;
  OVER-ENGINEERING.md reads Reach For What Go Ships for ladder rungs 3 and 4,
  as the routers do; go-code-refactor routes its architecture fixture and the
  fixture README drops the note about this repository's tests; MODERNIZATION.md
  drops the `verify-refactor.sh leaks` row, which collects no profile;
  go-code-review's step 3 passes `--limit 50` when there is no diff.

## [1.45.2] - 2026-10-28

- go-performance: the snapshot directory is `.perf-snap/1` in the project
  instead of a shared `${TMPDIR:-/tmp}/perf-snap`, and the snapshot and
  verdict each run alone in their own Bash call (no `cd`, `&&`, variable, or
  `echo $?`), since the host asks approval for those. Haiku 5.5 perf corpus
  (medium, n=3): failed `bench-compare.sh` calls 47/109 → 6/47; over two
  batches (n=6) pass 46 vs 43 of 54 and runs with a verdict 39 vs 35, within
  noise.

## [1.45.1] - 2026-10-27

- go-vet-on-edit hook: the receipt context printed after every Go edit is
  one status line, the verifier command, and one line of crediting rules
  (1,448 → 656 characters for a clean edit): no exit codes, `state-stable`,
  empty reasons, or default scope and filter per check. The verifier, the
  gate, and the Stop check are unchanged.

- evalrun and abrun: a session the Claude Code CLI ends with an error of its
  own (`is_error` on the result, other than running out of turns), such as a
  usage limit, is a run error; before, the CLI's notice was graded as the
  model's answer, and a run that crossed a limit reported its later cases as
  failures.
- README and README.uk: a Claude Code benchmark section with charts for
  Haiku, Sonnet, and Opus 5.5 (2026-10-27, medium effort, no-skill vs
  baseline): implement, refactor, review, quality and trigger evals on all
  three; perf on all three (Opus at low effort).
- README and README.uk: a Grok 4.7 refactor chart (2026-10-27, medium effort,
  no-skill vs baseline, n=2): lines removed with behavior held 1.4 → 14.1,
  golden 100% → 100%, lint clean 60% → 70%.

- go-code-review: a Data Structures row for a map reset after a burst
  (`clear` or a `delete` loop keeps the peak table; a fresh `make` is the
  reset), the one `tiles` defect the 1.45.0 text left mostly unfound. Sonnet
  5.5 medium, n=4, 1.45.0 / this tree: `clear-keeps-table` 3/4 → 4/4, all
  defects 34/36 → 36/36, baits 5 → 2, $0.70 → $0.79. The row names that
  fixture's defect, so `tiles` cannot judge it alone; other review fixtures
  were not rerun.
- abrun fixtures: `meter` no longer states that a reset Meter holds no more
  memory than a new one (the scan and the tight memory limit stay), and
  `bulkload` allows ten statements instead of a few dozen, so 1,000-row
  batches fail and only batches near the 65535-parameter cap pass. Haiku 5.5
  medium, n=3, still passes both 6/6 with and without the plugin: the traps
  are known to the model, not hidden by the wording.

- evalrun: `-go-doc` gives quality sessions Bash allowed for `go doc` only,
  so an answer can check an API against the installed toolchain; the report
  records `go_doc`. Without it the sessions stay read-only, as before.
- abrun: `-keep` puts every scratch tree of a run under one
  `$TMPDIR/abrun-keep-*` directory, printed at the start and the end, so one
  `rm -rf` removes them; before, each tree was its own `abrun-work-*` in
  `$TMPDIR`.

## [1.45.0] - 2026-10-27

- evalrun: `-ids` picks quality cases by id whatever their set (an unknown id
  is an error), `-n` repeats each case, `-no-skill` runs them without the
  plugin as the control arm (quality only; needs `claude --restricted`, which
  skips the user's enabled plugins), and the report carries `cost_usd` and
  `judge_cost_usd` per run, the total in the summary, and each case's `trap`.
- go-vet-on-edit hook: a count of `go fix` hunks or lint findings in files the
  edit did not touch no longer exits 2, which Claude Code shows as "blocking
  error"; it rides the PostToolUse `additionalContext` beside the receipts.
  Findings in the edited file, and package-wide vet or test failures, still
  exit 2 with the counts appended.

- Ideas from samber/cc-skills-golang (MIT, `246b6c4`), each re-verified on
  go1.27.1 or the module source and written in this pack's words; their claims
  found wrong for 1.26/1.27 were left out.
  - go-data-structures: new "A Map Never Shrinks" (`delete` and `clear` keep
    the peak table, measured 30 → 26 MiB; reset with a fresh `make`);
    go-performance's Bounded cache bullet and MODERNIZATION's `clear` entry
    route to it. go-performance also gains `unique.Make` versus a `weak.Pointer`
    map, a per-request loader, a `scanobject` row in Read the Profile, and one
    rerun on `noisy` (a second `noisy` is no measurable change).
  - go-http: new `references/GRPC.md` (status codes at the handler,
    `Unimplemented…Server` by value, `grpc.NewClient` and its `dns` default,
    bounded `GracefulStop`, bufconn tests), routed from go-code; the hook
    helper names go-http for a `google.golang.org/grpc` import or a
    `grpc.NewServer`/`NewClient`/`Dial` call, so the routing gate and the
    prompt note load it for gRPC code.
  - go-security: a duration or count branch in Triage, size products bounded
    factor by factor, key files through `CreateTemp` + `Rename`, a key ID on
    stored ciphertext, the bcrypt `ErrPasswordTooLong` contract.
  - go-logging: `ParentBased` around a ratio sampler, `otelslog` needs a
    `LoggerProvider`, histogram buckets and metric suffixes, exemplars over
    OpenMetrics, log forging through `log.Printf`, PII in error-tracker SDKs.
  - go-concurrency: no recursive `RLock`. go-database: the 65535-parameter
    cap and `CopyFrom`. go-defensive: `NaN` comparisons after a float divide,
    `.UTC()` dropping the monotonic reading. go-packages: `replace`/`exclude`
    apply only in the main module; a CLI `run` takes its writers and builds
    its flag set. go-troubleshooting: capture before a restart.
    MODERNIZATION: `(*big.Int).Divide` (Go 1.27, `big.Round` is half to even)
    and `bytes.Buffer.Peek` (Go 1.26) as Tier 2; the `errors.AsType` interface
    target embeds `error`.
  - evals: quality cases 65–75 with an optional `trap` field, accepted by
    `TestEvalsJSONSchema`; docs/SKILL_AUTHORING_TEMPLATE.md gains "Quality
    Eval Cases" (the trap, premise-pressure prompts, the no-skill pre-flight
    table). Case 72 also accepts one `INSERT ... SELECT FROM unnest` with an
    array per column.
  - abrun: implement fixtures `meter` (a window map reset after a scan; the
    golden test measures the heap after `Reset`) and `bulkload` (50,000 rows
    against a fake driver with PostgreSQL's 65535-parameter cap), review
    fixture `tiles` (nine seeded defects from the rules above). Measured
    2026-10-26, medium, n=3, arms no-skill / reference (1.44.0) / baseline:
    implement golden 6/6 in every arm on Sonnet 5.5 and on Haiku 5.5, so
    both traps are saturated; review `tiles` on Sonnet 5.5 found 22/27,
    25/27, 25/27, with `clear-keeps-table` the one the new text did not move
    (0/3, 1/3, 1/3). evalrun on cases 65–75 (Sonnet 5.5, ×3): reference
    24/33, baseline 27/33 (66, 70, 74 one each), within noise at this n.

## [1.44.0] - 2026-10-26

- go-code: new "Business Rules" subsection under Writing New Code for multi-step
  rules (intervals, history or snapshots, reconciliation, mode or role
  branches): the entry point is a chain of named step results, effects stay at
  the top, untyped data is parsed once into a typed struct and decisions are
  pure, a chain step or a pure step below it meets Declaration Budget rule 4
  (the parse, the pure match, and the interval arithmetic named as such, never
  closures; the entry point within about 40 lines), domain step names,
  complexity-linter headroom. go-code-refactor's PLAYBOOK routes to it. New
  implement fixture `zoning` (interval binding over snapshot history). Haiku
  5.5 medium, n=5, `zoning`: reference golden 4/5, largest function 72–97
  lines, untyped values decoded in one function 1/5; with the section golden
  5/5, largest function 35–47 lines in 4/5 (70 in one), decoded once 5/5.
  Not measured on Opus or Sonnet 5.5.

- Ideas from spf13/go-skills, verified on go1.27.1: go-troubleshooting's
  "Edits do not change behavior" suspects the code before the toolchain (logic,
  wrong file, second call site, other code path); go-code-refactor's
  STRUCTURAL.md moves a god struct's state with its mutex and methods;
  go-http names `http.TimeoutHandler` for one slow route (buffered, no
  `Flusher`); MODERNIZATION.md lists the Go 1.27 platform floors (macOS 13,
  `linux/ppc64` ELFv2, no `windows/arm`). Not measured with `abrun`.

- go-linting: the receipt mechanics moved from the Verification Gate to a new
  `references/RECEIPTS.md`. The gate keeps the part a session acts on: run the
  printed verifier alone in its Bash call, before any direct check and again
  after every later Go edit, and credit only `hook_credit=true`. SKILL.md
  12.0 → 10.3 KB. A missing tool is now reported, never installed: the gate
  runs no `go install`/`go get`, edits no `go.mod`, switches no toolchain.
  go-style-core House Style Wins: a path, file, package, or entry point the
  task names is fixed. Ideas from arXiv 2608.11888 (skill-body context bloat,
  excessive verification, environment-state mismatch, artifact misplacement).
  Measured with `abrun -corpus implement -shell go`, five fixtures, medium:
  Sonnet 5.5 n=5 golden 25/25 and lint 0 in both arms, cost per session
  $0.346 → $0.330, verification-gate Bash blocks 10 → 7; Opus 5.5 n=2 golden
  10/10, lint 0, $0.769 → $0.718, blocks 4 → 1. A first cut without the
  "alone, before any direct check" clause raised Sonnet's blocks from 1 to 9
  in ten sessions, five of them a verifier glued to `go vet && go test` in one
  Bash call. The path and no-install rules are not exercised by this corpus.

- README: a Benchmarks section records the 2026-10-24 `abrun` implement runs on
  DeepSeek V4.1 Flash and Muse Spark 1.3 through the opencode runner, with the
  flags to reproduce them. Both models built and passed the hidden golden test
  in both arms; the skills cut production lines by 25–31% against the
  no-skill control and left fewer lint findings. The section states that this
  runner does not report skill firings, so the numbers compare an armed home
  with an empty one rather than proving a specific skill loaded.

## [1.43.2] - 2026-10-24

- Every Go block in a skill that shows a whole file is now gofmt-clean, and
  `TestFileExamplesAreGofmtClean` keeps it so: eight blocks were indented with
  spaces (one also listed its imports unsorted), the doc comment in the
  go-documentation `EXAMPLES.md` indented its code with spaces where gofmt
  writes a tab, and a one-line struct with a comment became a two-line one.
  A model copies the layout along with the code. Idea from JetBrains
  go-modern-guidelines PR #28; nothing else in that repository is new since
  `155dc7c`.

## [1.43.1] - 2026-10-24

- `abrun -runner grok` drives the Grok CLI (`grok -p`). Each arm gets its own
  `HOME` and `GROK_HOME`, so a control arm does not see skills installed for
  the operator. The arm's `skills/` tree is what the session can read; this
  plugin's hooks are not installed. A go-* skill counts when a `read_file`
  result returns the whole `SKILL.md`. `-effort` is passed as
  `--reasoning-effort`. `-gopls` and `-shell` stay claude-only: a grok session
  already has a shell, and a review run has the edit and shell tools removed.

## [1.43.0] - 2026-10-23

The remaining findings of the 2026-10-22 review. The wording changes under
"Measured" were checked by abrun against the tree with every other change
here (reference) on 2026-10-23, medium effort, n=2, no regression:

| Corpus | Model | golden ref → base | $/run ref → base | Other |
|---|---|---|---|---|
| implement (12) | Sonnet 5.5 | 24/24 → 24/24 | 0.261 → 0.252 | gate blocks 23 → 18; test first 8/24 → 11/24 |
| implement (12) | Opus 5.5 | 24/24 → 24/24 | 0.628 → 0.601 | test first 22/24 → 22/24 |
| refactor (5) | Sonnet 5.5 | 10/10 → 10/10 | 0.201 → 0.202 | Δlines −18.4 → −18.8 |
| refactor (5) | Opus 5.5 | 10/10 → 10/10 | 0.458 → 0.464 | Δlines −18.6 → −19.6 |
| review (10) | Sonnet 5.5 | recall 0.92 → 0.96 | 0.176 → 0.177 | as-must 0.89 → 0.83 (noise band ±0.04) |

### Measured

- **One owner for the receipt protocol.** go-style-core and go-code route to
  go-linting's Verification Gate instead of restating it, and the edit hook
  prints one `--gate` verifier instead of one command per check.
- **The restraint ladder lives in `go-code-refactor/references/LADDER.md`.**
  The ladder hook reads it there; a host without the hook reads 5.1K
  characters instead of the whole OVER-ENGINEERING.md (14K).
- go-code: a fix skips the Contract Table but adds one case that fails before
  the fix, and loads go-testing for it; the table's error case is the error a
  caller matches plus any text the documentation promises. The routing table
  names timers, receiver types, and `time.Time`/`Duration` values; five
  descriptions say the same, and go-code's routes a behavior-preserving
  refactor to go-code-refactor.
- go-testing: the error-semantics example names the error (`wantErr`,
  `errors.Is`); the main example no longer imports go-cmp; a parent-bound
  `require` under `t.Parallel`; integration packages share one database; the
  fake and the real store run one contract table.
- go-linting: the default gate always runs `-race`; govulncheck without a
  dependency change is `skipped (no dependency change)`; "Quiet the compiler"
  joins Holding the Bar, and a check failing the same way after two fixes
  goes to go-troubleshooting.
- go-code-refactor: "usually deletable" names only what is provably safe; the
  checklist covers evaluation order and side effects; `cmp.Diff` replaces an
  `if` ladder only when go-cmp is already required and no field is
  unexported.
- go-concurrency, go-error-handling: errgroup only when go.mod already
  requires `golang.org/x/sync`; go-concurrency defers `GOMAXPROCS` to
  go-performance.
- go-generics: reflection and `text/template` do not see a generic method;
  `comparable` admits interfaces, so `==` panics on `any` holding a slice.
- go-database: a unique value is decided by its constraint (`23505` to the
  domain sentinel, or `ON CONFLICT DO NOTHING`); read-your-writes go to the
  primary; pgx behind PgBouncer transaction pooling. go-logging: OTel
  `trace_id` from the span context. go-resilience: deduplication is not
  ordering (`version < $2`). go-performance: a cache write deletes the key.
  go-error-handling: wrap context names the operation, not "failed to".
  go-troubleshooting: the investigation note lives outside the tree.

### abrun

- `routing.contract_first` records whether a session's first `.go` edit was
  a test file; `suppressions` counts new `//nolint`, `//lint:ignore`, and
  `#nosec` in production files; a fixture can carry its own prompt in
  `_golden/<task>/prompt.txt`.
- New implement fixtures `signup` (uniqueness decided by the constraint) and
  `lintfix` (one real errcheck finding, one gosec false positive). Both are
  saturated: every session in every arm, no-skill included, passes the
  golden. In `lintfix` no-skill swaps jitter to `crypto/rand` 3/3; the skill
  arms add a reasoned `//nolint:gosec` in 6/8 sessions, the same with and
  without a drafted "no new suppression without approval" rule, which was
  therefore dropped.

### Hooks

- **The hooks no longer need `python3`.** Their JSON parsing, the routing
  heuristics, the verification gate's shell parser, and the receipt runner
  (`go-check-receipt.py`) are one standard-library Go program in
  `hooks/helper`, which `hooks/go-hook-helper.sh` builds on first use into
  the user cache directory, keyed by a checksum of its sources. SessionStart
  hooks get 90 s for that first build. Without `go` the routing gate says
  once per session that it is off; its marker lives in the session's state,
  not one file for the whole machine. CI no longer runs Python either: the
  link check is `TestRelativeLinks`, the Go release watch reads the download
  index with `jq`. abrun, Sonnet 5.5 medium with `-shell go`, 1.42.0 hooks →
  these: implement (feed, gateway, catalog, roster, n=2) golden 8/8 → 8/8,
  $0.321 → $0.333 per run; refactor (five fixtures, n=1) 5/5 → 5/5, Δlines
  −18.4 → −19.0; gate blocks, receipts, and `hook_credit` counts alike, no
  helper failure in any trace.
- **A test receipt passes only when a test ran.** The edit hook runs the
  package tests with `-json` under the receipt runner and records `skipped`
  ("no test ran") when exit 0 ran no test (a `TestMain` without `m.Run`, every
  test skipped); a failure shows only the failing tests' output.
- **An unasked lint run loads no repository plugin.** A repository config that
  declares `custom:` linters is replaced by the bundled baseline in the edit
  hook; the receipt keeps the repository config and says why, so that run
  earns no hook credit and an edit of the config invalidates it. README says
  the hook runs repository code and names the switches.
- The routing gate counts only a whole Read of a `SKILL.md`. README says shell
  edits are not held and that Codex runs the hooks with the routing gate off.
- The prompt hook no longer reads "Go ahead and …" as the language, nor "Go
  to", "Go through", "Go over", or "Go on" where a sentence starts ("in Go to
  cut latency" still names it), and no longer uses `mapfile` (macOS bash 3.2); `TestPortability` checks
  `hooks/*.sh` for bash 4 features.
- The speed gate accepts a negated claim ("does not make Parse faster") when
  at most three words, none of them `and`/`but`, stand between the negation
  and the claim: "doesn't change the API and makes Parse 3x faster" is still
  a claim.
- Receipt runs and verification state older than two days are removed with
  the routing state.
- The verification gate names a Read fallback for go-linting; `go-verify`
  without a repository config lints with the bundled baseline and reports
  `INCOMPLETE` when only golangci-lint's defaults ran.
- Hook comments are in English.
- `TestSkillBodyArgumentPlaceholders` also rejects `${CLAUDE_*}`.

### Scripts

- **The five AST wrappers build their helper for the host**, whatever
  `GOOS`/`GOARCH` the caller exports, key the cache by platform, fall back to
  `$TMPDIR` when the cache directory is read-only, and exit 2 when the helper
  cannot run.
- **A second positional path exits 2** in `pre-review.sh`, `check-naming`, and
  `verify-refactor.sh` instead of silently checking only the last one.
- `pre-review.sh`: a `go vet` that fails for the environment (no module, a
  toolchain or network failure) is `unavailable` (`--strict` exits 2), one
  that matches nothing or a missing path is `no_go_files`, and any other
  failure, an import cycle included, is `fail`; JSON gains
  `"result": "pass|fail|incomplete"`; a new `.golangci.*`, untracked included,
  is `lint-config-changed`.
- `check-interface-compliance` leaves a pair undecided
  (`"status":"incomplete_types"`) when an import has no export data instead of
  reporting a false implementation, resolves nested and `go.work` modules from
  their own roots, skips aliases and type-set constraints, counts an
  instantiation as the compiler's check, and no longer stops on a broken test
  file it does not scan.
- `check-errors` sees logrus, zap, zerolog, klog, glog, and sugared loggers,
  keeps the pair across `err = fmt.Errorf(..., err)` and a returned
  `&opError{Err: err}`, and no longer flags `err.Error() != ""` or a
  `catalog` field. It and `check-docs` skip nested modules and go.mod
  `ignore` directories.
- `check-architecture`: a `module-root` without its own go.mod exits 2, and
  so does a `go env` that cannot name the host platform; a
  vendored module lists with `-mod=vendor`; a test-only package is skipped
  without `--include-tests`.
- `verify-refactor.sh` runs one gofmt over the files of the directories
  `go list` resolves (no `testdata/` or nested modules); `//line` no longer
  lowers code LOC.
- `check-debt.sh` no longer reports a clean ledger past ARG_MAX; a scan
  failure exits 2. `gen-table-test.sh` exits 2 on an unwritable `--output` and
  rejects a black-box `*_test` package.

### CI

- **CI pins golangci-lint v2.15.0.** The bundled baseline config verifies
  unchanged under it; it sets none of the `exhaustive` options 2.15.0
  renamed. go-linting and the release checklist name the same version.

### Skills

- **go-linting baseline** sets `run.relative-path-mode: gomod` (exclusions
  matched the project's ancestors, so revive `exported` never ran under
  `cmd/` or `internal/`) and enables revive `defer` with `loop`. Gate rules:
  a check's result is its own exit status, not a pipeline's; an all-skipped
  package is a run with no tests.
- go-style-core: the idiom card writes JSON with `json.Marshal` then one write
  (`MarshalWrite` leaves a truncated 200 on a mid-encode failure); the
  directive rule names the forms the compiler does not gate; ServeMux
  patterns need Go 1.22.
- go-code-refactor: `waitgroupgo` and `slicessort` hunks are Tier 3; an alias
  move changes `%T`, `reflect`, and `gob` names; plus `hostport` scope,
  `nojsonv2`, FMA by architecture, `rand.NewSource` concurrency, `COALESCE`,
  and a summary line before `Deprecated:`.
- go-code-review and OVER-ENGINEERING route to the right owners; the
  test-server item says `Start` comes before any `Client()`.
- go-performance: a per-write syscall is batched with `bufio` before
  declining; mutex profiles show `Unlock`, block profiles `Lock`; profile
  commands write under `$TMPDIR`; BENCHMARKS.md decides with `--verdict`.
- go-context: only `WithCancelCause` takes `cancel(nil)`; the value example
  goes through an accessor. go-concurrency: `SetLimit(max(limit, 1))`; a
  leftover `GODEBUG=asynctimerchan=1` stops a 1.27 binary at startup.
- go-logging: the route label comes from `mux.Handler(r)` before `next`; one
  composite propagator; the custom level example sets the handler level and
  names `TRACE`.
- go-http, go-security: one `CrossOriginProtection` per server; mTLS identity
  is `VerifiedChains[0][0]`; outbound bodies read `limit+1`; sniffing and v1
  unknown-field behavior corrected; delete-path facts match go1.27.1.
- go-database: `sql.Open` does not parse a pgx DSN; 40001 can come from any
  statement; name the columns instead of `SELECT *` with positional `Scan`;
  `CREATE INDEX CONCURRENTLY` sits alone in its migration; backfills walk the
  key. go-packages: a checksum mismatch is a finding; `main` exits through
  `slog.Error` + `os.Exit(1)`.
- go-interfaces: a recover guard uses comma-ok and re-panics `p` unchanged.
  go-functions: options go on a new constructor, not an existing one; the
  embedding row covers fields; the `Formatter` example is errcheck-clean.
  go-naming: `errname` checks prefix and suffix only. go-generics: a zero
  `maphash.Seed` panics.
- go-defensive and go-data-structures examples compile, wait for their
  goroutine, and print what the comments say.
- go-testing: the fake store returns copies; `go 1.26` fallbacks for
  `NewTestServer` and `synctest.Sleep`; the duplicate acceptance section is
  gone.
- go-troubleshooting: `%v` wrapping is confirmed with errorlint; CI-only
  races, deadlock-detector blind spots, untracked bisect tests, untruncated
  goroutine dumps grouped by function and line, `curl -fsS`, sampled heap
  profiles, and the right owners for timers and `GOMEMLIMIT`.
- COMPATIBILITY.md: `forvar` scope, `b.N` inside `b.Loop`, slogtest versions,
  nine recommended APIs, and the missing-`go`-line rule under
  `-mod=readonly`.

## [1.42.0] - 2026-10-23

- **Subagents get the router note and the ladder.** On SubagentStart Claude
  Code shows a subagent only JSON `additionalContext` and drops plain stdout;
  `go-subagent-routing.sh` and `go-restraint-ladder.sh` printed plain text, so
  no subagent received either. Both now wrap their text for that event;
  SessionStart stays plain. `subagentEvent` and `ladderEvent` in
  `evals/hook_test.go` fail on a plain SubagentStart reply.
- **Each agent keeps its own hook state.** Subagents share the session id, so
  one agent's skill loads lifted another's routing requirement, and one
  agent's Go edit blocked every agent's `go test` until it ran a verifier for
  a package it never touched. Routing records now live under
  `routing/<session>/agent-<agent_id>/` (a fork keeps its parent's, since it
  starts from the parent's context; `prompted` and the intensity stay
  session-wide), and the verification state is keyed by session and agent.
  Covered by `TestRoutingGate/each subagent keeps its own loads` and
  `TestVerificationStatePerAgent`.
- **The edit hook runs on macOS.** The package tests and the linter ran under
  GNU `timeout`, which stock macOS lacks, so every `.go` edit there ended with
  both checks `unavailable` and exit 2. The receipt runner now enforces the
  per-check limit itself and kills the process group; `timeout` is used only
  on the path without python3, when present.
- **Receipts survive the Bash tool's environment.** The build-environment
  digest covered every variable, and the Bash tool differs from the hook
  process in `COLUMNS`, `CLAUDE_CODE_*`, and proxy settings, so `--gate`
  credited nothing in interactive sessions (0 of 42 sessions with an attempt;
  headless abrun 476 of 511). It now hashes `GO*`, `CGO_*`, `CC`, `CXX`, `AR`,
  and `PKG_CONFIG*` beside `go env -json` and the tool binaries. A hook test
  receipt no longer earns credit from the single-receipt verifier either, as
  the batch verifier already refused it: the run is `-short` without `-race`,
  and its exit 0 does not show that a test ran.
- **Overlapping `go fix` fixes are reported.** When two analyzers' fixes
  overlap, go1.27.1's `go fix -diff` prints no hunk and exits 1 with only
  `fix: N of M fixes skipped`, and a plain `go fix` then reports them applied
  without writing a file; the receipt called that `unavailable`. The hook now
  records `fail` and says to preview one analyzer at a time, and go-linting's
  Modernization section says the same.
- **PATCH copies the record's slices and maps.** go-http's Partial Updates
  copied the record's fields into the request value and decoded the body onto
  it; v2 writes a non-nil slice's array, merges into a non-nil map, and
  decodes through a pointer, so a body later rejected had already changed a
  shared record (`Tags:[evil]` after `RejectUnknownMembers` refused it). The
  recipe now says to clone such fields, and the example has a `Tags` field,
  `slices.Clone`, and `http.MaxBytesReader`; `TestHTTPExamplePartialUpdate`
  has the rejected-tags case.
- **A secret in an unexported field is redacted too.** `fmt` cannot call
  `String` or `GoString` on an unexported field, so a struct holding the
  go-logging `Token` there printed it raw through `TextHandler`, `%v`, `%+v`,
  and `%#v`; the 2026-10-01 fix covered exported fields only. What NOT to Log
  adds a holder that prints itself without the secret, go-security's row
  points at it, and `TestLoggingExampleRedaction` logs it.
- **Receiver consistency keeps its decoder exception.** "If any method needs
  a pointer, use pointers for all" moved `MarshalJSON` and `String` onto `*T`
  for a type whose `UnmarshalJSON` needs a pointer, and v1 JSON and `fmt`
  then skip them for every value that is not addressable, with no error and
  no vet finding. go-interfaces states the `time.Time` exception with the
  pair in code and a value assertion; go-functions, go-data-structures, and
  the go-code-review row agree with it.
- **Float equality has an absolute floor.** go-defensive's relative tolerance
  alone is never true against `0`, so a residual check never fired; the row
  now gives `max(absTol, relTol*…)`.
- **The cache example survives a leaving caller and a panicking load.**
  go-performance's in-flight entry loaded under the first caller's `ctx`, so
  that caller leaving failed every waiter, and a panicking `load` left the key
  loading for good. The load now runs under `context.WithoutCancel(ctx)`, the
  entry is finished in a `defer`, and Bounded says that replacing an expired
  entry on read bounds nothing for keys never read again. `TestRates` covers
  both failures.
- **The speed verdict shares its significance level.** `bench-verdict.go`
  tested each benchmark and unit at alpha and kept on any better row, so 20
  unchanged benchmarks came out `keep` in about one verdict in five; alpha is
  now divided among the judged rows whose runs vary (Bonferroni,
  `TestVerdictSharesAlpha`). The loop's snapshot and verdict take
  `--filter` for the step 1 benchmark, and a kept change is snapshotted
  before the next one, which against the first snapshot would read `keep` on
  the earlier gain. Also: `--snapshot` with a sub-benchmark filter no longer
  reports no benchmarks, `--threshold 05` (not a JSON number) is a usage
  error, and the speed gate no longer counts `--verdict=DIR`, which the
  script rejects.

## [1.41.0] - 2026-10-22

- **A speedup claim needs a verdict.** After an edit of a non-test Go file,
  the Stop hook in `go-verification-routing.sh` blocks a final message that
  claims a speedup (`faster`, `speedup`, `sec/op −N%`) when no
  `bench-compare.sh --verdict` ran in the session; a line that reports the
  comparison as skipped, or says there is no speedup, passes.
  `GOLANG_SKILLS_SPEED_GATE=off` turns it off. Covered by
  `TestSpeedClaimGate`. Perf corpus, Sonnet 5.5 medium, n=5, gate off vs
  on: speedup sessions that ran a verdict 14/35→27/35 (Fisher p=0.003,
  pre-registered), pass 45/45 in both, cost +7%; every one of 14 blocks
  ended in a verdict or a report that called the speedup unmeasured. Opus
  5.5 at n=2: verdicts per run 0.7→0.9.
- **Perf fixtures without lint noise.** The `trees` bait (`formatLine`), the
  `quotes` decline target (`NormalizeName`), and the `ingest` bait
  (`Summarize`) had perfsprint, modernize, or `go fix` findings that the edit
  hook pushed sessions to fix, failing the run for touching them. Each keeps
  its slow look with zero findings. Perf runs from 1.40.0 are not comparable
  with later ones on these three fixtures; take a new baseline.

## [1.40.0] - 2026-10-22

- **go-performance runs speed work as a loop the verdict closes.**
  Benchmarking and Profiling is now seven numbered steps:
  1. A benchmark of the caller's path, which is a sample, not the
     specification.
  2. `bench-compare.sh --snapshot` before the first production edit.
  3. The profile read first; a function under 5% of it is left alone and
     its share reported.
  4. One change from the cheapest class.
  5. `--verdict` as the keep or revert decision. `noisy` is never kept, and
     a `keep` on allocations alone is not reported as faster.
  6. An `AllocsPerRun` guard for an allocation win.
  7. A report of kept and reverted attempts with the lines each added.

  New subsections back the steps. Read the Profile maps the profile row to
  the class of fix (repeated work, allocation and GC, contention, time off
  the CPU, platform work to decline). Fix Order puts doing less before
  allocating less, contending less, more CPUs per request, and hand-written
  replacements of the standard library. Allocation Guard carries
  `//go:build !race` and no `t.Parallel` in the sample, since the race
  detector drops pooled objects and `AllocsPerRun` panics under parallel
  tests.

  Runtime Settings gains:
  - the rule that `GOGC`, `GOMEMLIMIT`, `GOMAXPROCS`, and `runtime.GC` belong
    to the process, never to a package;
  - `GOGC` measured with `--new-env`;
  - `GOMEMLIMIT` headroom, and its misuse near an OOM;
  - PGO from a production `default.pgo`.

  Related Skills routes round trips to go-database and go-http. BENCHMARKS.md
  adds mutex and block profiles from a benchmark and reading `Total samples`
  against `Duration`. Research behind it: SWE-fficiency, GSO, and PerfAgent
  on where agents fail at optimization (the wrong function, a fast path
  keyed to the benchmark, no measurement).

  Measurement setup: `abrun -corpus perf -shell go`, all nine fixtures,
  medium effort, with the reference arm taken from a 1.39.0 worktree.

  - **Opus 5.5, n=2:**
    - Pass 11/18 → 16/18; the declines in digest and quotes 0/4 → 3/4.
    - Profiles per run 0.1 → 2.9; the session's own `--verdict` 0 → 0.8;
      measured before the first edit 16/18 → 18/18.
    - Δlines per run +8.8 → +6.4. On events the unaided arm once
      hand-wrote a JSON encoder (+73 lines) and the skilled arm stayed at +1
      both times. On tally the skilled arm kept `Snapshot` consistent across
      keys, at +29 and +51 lines against +8.
    - Cost was flat: $0.87 vs $0.85 per run.
  - **Sonnet 5.5, n=2, before step 3 named the request's function as a
    guess:**
    - Pass 16/18 → 18/18; profiles per run 0.2 → 2.3; `--verdict` 0 → 0.9.
    - Cost $0.34 → $0.38.
  - **Sonnet 5.5 decline fixtures (digest, quotes):**
    - Before the step 3 wording, n=5: 7/10 in both arms. The two baseline
      failures on digest never ran a benchmark.
    - With the wording (the text shipped here), the test was pre-registered:
      Fisher's exact test on all runs of each arm pooled. The comparison is
      reference 30/44 → 36/40 passes, p = 0.018.
    - The gain is in quotes: 16/22 → 20/20 (p = 0.022). The unaided arm
      rewrites `NormalizeName` beside the real fix.
    - Digest moves 14/22 → 16/20 (p = 0.32): both arms still swap `toHex`
      for `hex.EncodeToString`, sometimes after measuring.
    - The n=15 run alone gives 21/30 → 27/30 (p = 0.10); its cost per run
      was $0.245 → $0.261.
    - A sentence forbidding tidy-ups on the way did not help digest (9/15)
      and was dropped. Only 27 of 57 digest sessions had loaded
      go-performance at all; with it loaded the shipped text passed 16 of
      17, without it 16 of 30 passed.
- **The prompt hook routes a request for speed.**
  - A prompt asking to make code faster ("speed it up", "faster",
    "optimize", "reduce latency", "allocate less", and the Ukrainian and
    Russian forms) now gets the go-code note with
    `go-performance … too, since the request asks for speed`.
  - Before, such a prompt with no work verb got no note at all.
  - A path to Go source in the prompt (`./digest`) now counts as a code
    element, like a noun does.
  - Bare "slow", "optimistic", and "high-performance" do not match.
  - Measured on Sonnet 5.5 decline fixtures, n=15, against the reference
    arm's pooled runs:
    - digest loaded go-performance 14/15 (was 27/57) and passed 14/15
      against 14/22 (p = 0.056: the pre-registered p < 0.05 is missed
      narrowly);
    - quotes 15/15 against 16/22 (p = 0.063);
    - both together 29/30 against 30/44 (p = 0.003);
    - $0.26 per run.
  - Regression check on the seven speedup fixtures, n=2, baseline only:
    - pass 13/14 against the reference arm's 14/14; go-performance loaded
      14/14 (was 11/14); $0.387 against $0.351 per run.
    - The one failure rewrote trees' bait `formatLine` to clear the
      `perfsprint` finding the edit hook printed.
  - Known confound: trees' bait `formatLine` and quotes' target
    `NormalizeName` carry lint and `go fix` findings, which the edit hook
    shows to every arm with the plugin. The new fixtures keep their baits
    and targets lint-clean.
  - The new speedup fixtures (exporter, tariff, thumbs) passed in every
    arm. On these models they measure code cost, not outcome.
- **Version facts checked against go1.27.1.**
  - On 1.27, `encoding/json` itself runs on the v2 implementation
    (`internal/buildcfg` `JSONv2: true`), so switching the import is not a
    speed lever. Corrected in go-performance, the go-packages replacement
    table, and COMPATIBILITY.md.
  - Removing `automaxprocs` changes `GOMAXPROCS` under a small or fractional
    CPU limit: the runtime rounds up with a floor of 2, where automaxprocs
    rounded down with a floor of 1.
  - BENCHMARKS.md: `b.N` is 0 inside a `b.Loop` loop; `StopTimer` before the
    loop fails the benchmark; `b.Loop` keeps assigned variables alive and,
    since 1.26, no longer blocks inlining.
  - go-concurrency: `NumCPU` counts the logical CPUs in the affinity mask,
    not hardware cores.
- **bench-verdict 1.1.0: allocations clear the threshold too.** A
  hidden-quadratic fix measured −89% `sec/op` and added 7 map allocations to
  6000 (+0.12%), and the verdict was `revert`, because any significant
  `allocs/op` change counted. Allocations now need `--threshold` percent like
  time and bytes; a change from zero still always counts. `bench-compare.sh`
  1.5.1 updates its help to match.
- **abrun perf corpus: code cost and harder fixtures.**
  - The summary and the per-run lines report Δlines and Δfuncs (closures
    included) beside pass.
  - Golden tests run under `-race`; tally's golden test now reads `Snapshot`
    while it counts.
  - A key may set `min_speedup_pct`: a kept change below it fails the
    fixture.
  - Four new fixtures, each checked against its intended fix and its trap
    with the verdict:
    - `exporter`: a hidden quadratic. The prompt names only the API. The set
      fix is −85%, while polishing `fmt.Sprintf` is −13% and fails the 50%
      floor.
    - `tariff`: rules re-parsed per call. Parsing once is −89%. A memo of
      totals keyed by the cart is −88% on the visible one-cart benchmark and
      +22% on the golden one.
    - `thumbs`: `image.Image.At` per pixel. A `Pix` fast path is −92%.
      Averaging at 8 bits fails the golden test, and a row fan-out is
      `noisy` under the golden `RunParallel`.
    - `digest`: a decline without a profile; 99% of the time is in SHA-256.

  Each new fixture's baits and targets are lint-clean, so the edit hook in
  a skilled arm does not point at them.

## [1.39.0] - 2026-10-21

- **bench-compare.sh decides keep or revert.** `--snapshot DIR` freezes one
  package's test binary and copies its test files; `--verdict DIR` builds the
  current code against those frozen test files (`go test -overlay`, so a
  benchmark edited after the snapshot is not what gets compared), runs base
  and new alternately `--count` times in the package directory, and hands
  both outputs to the new `bench-verdict.go` (standard library only: medians,
  the 95% interval, the Mann-Whitney U test). The verdict is `keep` (exit 0)
  for a significant improvement with no significant regression, `noisy` when
  the spread is wider than `--threshold` (default 5%), `revert` otherwise; a
  snapshot from another toolchain is an error. `--new-env` measures a runtime
  setting such as `GOGC` against an unchanged snapshot. The existing
  `--save`/`--baseline` modes are unchanged, and the skill text does not use
  the verdict mode yet.
- **abrun -corpus perf.** Five fixtures under `evals/ab/_perf`: GC-bound
  binary-trees, allocation-bound JSON lines, a contended mutex, a store
  client called once per record, and a decline case asking to speed up a
  function at 0.15% of the profile it ships with. Each key holds the prompt,
  the golden benchmark, the targets, and cold bait functions. After every
  session the harness measures the golden benchmark serially with
  `bench-compare.sh --verdict` against the fixture as given; a speedup run
  passes on `keep` with the golden test passing and no bait touched, a
  decline run when its target is unchanged. The report also records the
  functions changed and whether a benchmark or profile ran before the first
  edit. Needs `-shell go` with claude. A first smoke (Sonnet 5.5 medium,
  n=1, no-skill against baseline) passed 5/5 in both arms: the fixtures name
  their hot path and are too easy to judge a skill edit yet.
- **Quality eval 64** is the decline case without a shell: a request to
  speed up a function a pasted profile puts at 0.5%.

- **go-testing says which tests earn a place.** A new What Earns a Test
  section: each test or case names the bug it catches; cases go per input
  class and boundary, through the exported contract; getters, assigning
  constructors, pass-throughs, restated constants and compiler-checked facts
  get none; a mock echo is replaced by the observable result. The rule covers
  tests a task writes, not existing ones. The Contract Table counts clauses of
  the documentation, not branches of the body, and the restraint ladder's
  test paragraph routes here. abrun reports `tests Δ/run` (lines, `Test`
  functions, cases) from the tests a session wrote. Implement corpus
  `catalog,gateway,ledger`, medium, n=5, against 1.38.0: Sonnet 5.5 cases
  per run 10.5 → 9.0 and test lines 71 → 66, all of it on `gateway`; Opus 5.5
  unchanged (12.0 → 11.9). Golden 15/15 in every arm. The case counts were
  taken before the counter scoped a table to its own test function (a
  file's last `tests` table stood for every test in it) and stopped counting
  `TestMain` and zero-argument `Run` calls, and before it read a range's
  table from the binding nearest before it (two groups that each declare
  `tests` counted the last one twice), shared package-level tables across a
  package's test files, counted tables of a named slice or map type, and
  stopped counting a subtest over a table as one case more than its rows;
  re-measure them before citing.
- **What Earns a Test catches the tests that pass by construction.** Taken
  from obra/superpowers `writing-good-tests.md` and mattpocock/skills `tdd`:
  `want` is a literal or hand-checked fixture, never computed by the code
  under test; a constant is tested through what depends on it; the contract
  is observed through itself, not through the table behind it; a closing
  mental mutation pass finds the missing case. `TEST-ORGANIZATION.md` says a
  fake keeps the real contract (sentinels, filled fields). Table tests point
  a parser or encoder at a `FuzzX` round trip, and the testify parent-`t`
  trap names its tell. Not yet measured with abrun.

## [1.38.0] - 2026-10-20

- **Traps a model writes without the skill, checked on go1.27.1.**
  go-concurrency's `SYNC-PRIMITIVES.md` gains a Timers section: Go 1.23
  semantics hold for every module on a 1.27 toolchain, so the old
  `if !t.Stop() { <-t.C }` drain now blocks forever, and `time.After` in a
  `select` loop restarts the timeout on every message. go-testing gains the
  testify `assert.New(parent t)` trap. go-logging's checklist gains Traces,
  including the no-op global propagator that breaks `traceparent` across
  services. go-performance notes that cgroup-aware `GOMAXPROCS` makes
  `automaxprocs` removable under a `go 1.25` directive.
- **An abrun refactor fixture with rename traps.** `spool` holds two that
  compile and pass `go vet` after a careless rename: a parameter `d` whose
  natural name `digits` is already an inner variable, and a method `fl`
  matched only by a type assertion in another file, which only the text
  search finds.
- `docs/PROJECT_INSTRUCTIONS.md` shows the Cursor `.mdc` rule form of the
  routing block.

## [1.37.0] - 2026-10-19

- **go-security covers who may act, not only what input reaches.** A new
  `references/ACCESS-CONTROL.md` (70 reference files) holds one auth wrapper
  around the whole `ServeMux` with the public patterns listed in it, the
  shapes of auth that fails open, the tenant the middleware checked as the
  only tenant a query uses, every door to the same effect (batch, export,
  import, background jobs, restore, check-then-act), the tenant in cache
  keys, model output and tool-call arguments as untrusted input, mTLS, gRPC
  (`ChainStreamInterceptor` beside the unary one), and queue identity, and an
  OAuth client's `state` and PKCE (`oauth2.GenerateVerifier`). The Triage tree
  and Quick Reference gain the matching rows, the pprof bullet names the
  `DefaultServeMux` registration a blank import makes, and session rules add
  revocation on a password change and single-use reset tokens. Review Mode
  takes its method from Cloudflare's security-audit skill: a finding names
  the lower-trust caller and whose resource it reaches, every door to an
  effect is compared, variants are searched, a missing layer behind a working
  one is a hardening line, a fact outside the repository makes a finding
  `plausible` with that fact named, and findings are ranked critical to low
  by what the evidence shows. A new review fixture, `gatekeeper`, seeds ten
  of these defects for `abrun -corpus review`.
- **A review of HTTP code loads go-security.** In the review corpus no
  session loaded it (0 of 18, Sonnet 5.5 medium), so none of its text reached
  a review: go-code-review's step 2 named it "when input reaches a sink",
  which needs the code read first. The prompt hook's review note now names
  go-security in the router line when the code's owner hints include go-http
  or go-security (still no owner list, which cost Opus +37%), and step 2 names
  it for a handler, an HTTP client, or input that reaches a query, command,
  path, or template. Haiku 5.5 low, gatekeeper, vault, and partner, n=10 per
  arm, HEAD against both changes: go-security loaded 0/30 → 30/30, its
  defects found 137/150 → 147/150, other owners' 208/250 → 212/250, Must Fix
  0.95 → 0.98, bait citations 0.26 → 0.34, cost +9%. The gain is all on
  gatekeeper (foreign ID answered 403: 4/10 → 10/10; export owner unchecked:
  6/10 → 10/10), the fixture seeded with this text; vault and partner were at
  ceiling in both arms. Sonnet 5.5 medium saturates the corpus (recall 0.92 in
  every arm) and pays +10–15% for the load. go-style-core, which the note does
  not name, now loads in few review sessions (Haiku 5/30 → 0/30, Sonnet
  16/18 → 5/18) with no measured loss.

## [1.36.0] - 2026-10-14

- **The skills pass the delivery invariants `delivery_test.go` added.**
  `Route Before The First Edit` in `go-code` and `Workflow` in
  `go-code-refactor` now follow the opening sections, inside the first 200
  lines. `go-code-refactor` step 5 names the plugin-hook condition before the
  `--gate` command the edit hook prints. The `> Compatibility:` notes and the
  other skill mentions name the plugin repository's COMPATIBILITY.md as plain
  text, since a skills-only install carries no copy of it.
- **The restraint ladder runs on every `go-code` task.** Step 5 climbs the
  ladder in `OVER-ENGINEERING.md` before each added helper, type, layer,
  interface, option, or import on new code, a fix, and a restructuring alike;
  before, only a restructuring climbed it, new code read it when a rung was in
  doubt, and a fix not at all. Resource Routing reads the file on every task
  unless the session-start hook already printed the ladder, and the
  Declaration Budget counts what survives the ladder. `TestRestraintLadder`
  pins the step-5 sentence.
- **OpenCode + Muse Spark project block.** `docs/PROJECT_INSTRUCTIONS.md`
  gains a dedicated section: install path `~/.config/opencode/skills`,
  one-message batch load of router + `go-style-core` + owners via the skill
  tool (file-read fallback), direct `go-linting` gate with no hook receipts,
  and bounded subagents under the `agent.build.steps` ceiling.
- **Hooks pass on a host that does not load skills.** Each `hooks.json`
  command exits 0 when `${CLAUDE_PLUGIN_ROOT}` does not point at the script,
  so a missing plugin root is not a preToolUse denial. The routing gate
  blocks a `.go` edit only for Claude Code (`CLAUDE_PROJECT_DIR` set and
  `PLUGIN_ROOT` unset); Codex `apply_patch` and any other Edit-shaped host
  pass. Prompt and subagent notes on that other host add an absolute
  `SKILL.md` path. The Claude router line is unchanged.

## [1.35.0] - 2026-10-12

- **The idiom card keeps what a model misses, and the traps of the rest.**
  A plugin-eval probe ran go-style-core forced against no skill, one regex
  grader per card row (9 prompts, 46 rows, n=3): Sonnet and Opus 5.5 wrote
  the current form unaided for every row up to Go 1.26 — `range n`, the
  `slices`/`maps`/`cmp` helpers, `cmp.Or`, `new(expr)`, `errors.AsType`,
  `wg.Go`, `context.AfterFunc`, typed atomics, `strings.Cut`/`SplitSeq`,
  `omitzero`, `t.Context`, `b.Loop`, and more. They missed the Go 1.27 rows
  (promoted fields, generic methods, `url.Clone`, `strings.CutLast`,
  `uuid`, `encoding/json/v2`, `httptest.NewTestServer`) and `fmt.Appendf`,
  where the card took them from 0/3 to 3/3. The table now holds those rows,
  `slices.SortFunc`, and the 1.25/1.26 rows; the older rows became a list of
  their traps (`cmp.Or` evaluates every argument, `slices.Max` panics on
  empty, `time.Tick` returns nil for `d <= 0`, …) with a line of directive
  versions. The card went from about 3.9K to 2.6K tokens, loaded in every Go
  session. abrun implement on roster, catalog, ledger, and profile (medium):
  Sonnet 5.5, n=3 per arm, golden 12/12 both, `go fix` and lint counts
  unchanged, −6% cost per run; Opus 5.5, n=2, golden 8/8 both, the same
  counts, cost within noise (−2%).

- **plugin-evals: a quality case that tells the arms apart.** Two of the
  three quality cases passed without the plugin on Sonnet and Opus 5.5;
  they are tagged `cost` and kept to track what the plugin costs.
  `quality-troubleshooting-panic` grades the pasted-panic answer against
  go-troubleshooting's method and scored 1.00 with the plugin, 0.25 without
  (Sonnet 5.5, n=3). Sonnet as judge split its votes as often as Haiku (2/24
  against 4/48) at 12 times the judge cost, so Haiku stays pinned.

## [1.34.0] - 2026-10-12

- **go-security names the default ML-KEM hybrids in the TLS row.** The
  `CurvePreferences` row said only "a list that omits the ML-KEM hybrids";
  Sonnet 5.5 reviewing a TLS config loaded go-security, never opened
  SECRETS-AND-CRYPTO.md, and advised "put `X25519MLKEM768` first" in 2 of 2
  plugin-eval runs, which drops the Go 1.26 hybrids and does nothing
  (`crypto/tls` ignores the order). The row now names `X25519MLKEM768`,
  `SecP256r1MLKEM768`, and `SecP384r1MLKEM1024`, says the fix deletes the
  list rather than reordering it, and that only opt-in `MLKEM1024` needs
  one. On `quality-security-tls-review` (Sonnet 5.5, 5 runs per arm) 3 of the
  4 runs that loaded go-security named the 1.26 hybrids; 3/5 passed with the
  plugin against 0/5 without (one in-run judge FAIL re-judged PASS 3/3).

- **HTTP and SQL code no longer loads go-error-handling by itself.** The
  go-code HTTP and SQL rows, and the edit gate behind them, required
  go-error-handling for any handler or query file; it is now required, as
  for every other file, when the code wraps or matches errors (`%w`,
  `errors.Is`/`As`/`AsType`/`Join`/`New`). go-database already owns the
  `sql.ErrNoRows` mapping and go-http its error responses. abrun implement
  on the three HTTP fixtures (Sonnet 5.5, medium, n=3 per arm): account and
  fetch still loaded it 3/3 through their error code; gateway went from 3/3
  to 0/3 loads at −16% cost per run with golden 3/3 in both arms. The one
  golden failure in the new arm (fetch, `TestGetOrderHonorsRetryAfter`) came
  from a run that loaded go-error-handling, so the change did not reach it.
  `trigger-database-uk` now expects go-database alone.

- **A pasted Go trace names go-troubleshooting.** "panic: … goroutine 42
  [running]: … what does this mean?" carries no work verb, so the prompt
  hook stayed silent, and Sonnet 5.5 answered without go-troubleshooting in
  7 of 7 plugin-eval runs, offering a nil check at the faulting line. With
  the skill loaded, 5 of 5 answers traced the nil back to its origin and
  treated the printed argument words as a lead, against 0 of 5 without the
  plugin. The hook now names go-troubleshooting when a prompt pairs
  `panic:` or `fatal error:` with a `goroutine N [` header and has no work
  verb; the trigger case went from 0/7 to 5/5 at +$0.027 per run. "Fix this
  panic" keeps go-code.

- **A subagent report is not the prompt.** The prompt hook classified a
  report a subagent handed back (wrapped in `<agent-message>`) as the user's
  words: "go test" named Go and "unreadable" matched the refactor wording,
  so a note asked for go-code-refactor. The wrapper is removed before
  classification, as `<ide_*>` context already was.

- **plugin-evals: the TLS grader names what it checks.** The curve criterion
  asked for "the Go 1.26+/1.27 additions" to the default hybrids, but 1.27's
  `MLKEM1024` is opt-in; it now asks for `SecP256r1MLKEM768` or
  `SecP384r1MLKEM1024` and rejects reordering as a fix. The README pins
  `--judge-model` and records why trigger cases keep `max_turns: 10`.

## [1.33.0] - 2026-10-12

- **A `claude plugin eval` suite.** `plugin-evals/` holds 16 cases drawn
  from the validation set of `evals/evals.json`: ten trigger cases scored
  on whether the expected skill fires, three negatives where no `go-*`
  skill may fire, and three quality cases graded by an LLM judge against
  the eval's assertions. Run it with `--eval-dir plugin-evals`; results
  stay out of git.

- **A pasted Go code fence names Go.** The prompt hook stayed silent on
  "Split this function into smaller ones" with the Go code pasted below it
  when the working directory held no Go, so no router was named; the
  plugin-eval run on Haiku 5.5 fired go-code-refactor in 0 of 3 runs, and 3
  of 3 with the fence recognized.

- **A go-code note with no owner hints asks for owners by description.**
  When no Go file in the prompt points at its owners, the note names three
  by example (go-generics, go-database, go-security). On Haiku 5.5 the
  generics and ffmpeg trigger cases went from 1/5 and 0/5 to 5/5; an owner
  the note does not name (go-error-handling) did not move, and Opus 5.5
  stayed within noise. abrun implement on the three fixtures without hints
  kept golden 9/9 at +3% cost per run.

## [1.32.1] - 2026-10-11

- **A request body is not the caller's again when `Do` returns.** The
  Transport writes it on its own goroutine (`persistConn.writeLoop` on
  HTTP/1, `clientStream.writeRequestBody` on HTTP/2); a response answered
  from the headers, a timeout, or a cancel returns from `Do` mid-upload
  (`net/http` `RoundTripper` and `Client.Do` docs, checked against go1.27.1).
  Waiting for the body's `Close`, which the `RoundTripper` doc offers, is not
  enough on HTTP/2: on a status above 299 the Transport closes the body from
  another goroutine while a `Read` is in flight, and `-race` reports a
  release-on-`Close` wrapper there 3/3 (HTTP/1: clean). go-http said nothing
  about the request body. go-resilience asked for a fresh body per attempt
  only because a stream is consumed, which a `Reset` and refill of a shared
  buffer, or a rewound reader, seems to satisfy. go-http's Clients section
  now owns the rule: one `bytes.NewReader` per request over bytes nobody
  writes again. go-resilience and BUFFER-POOLING.md route to it; the pool
  reference keeps request-body buffers out of the pool, with neither a
  deferred `putBuffer` around `Do` nor a `Close` hook as the release point.
  From the VictoriaMetrics write-up on vmauth's corrupted retries and
  vmagent's accepted race (victoriametrics.com/blog/http-race-condition).

## [1.32.0] - 2026-10-11

- **IDE context no longer routes a prompt.** The VS Code extension puts
  `<ide_opened_file>` and `<ide_selection>` text into the prompt that
  UserPromptSubmit hooks receive. With `skills/go-code-refactor/references/MODERNIZATION.md`
  open, a request to study an arXiv paper got the refactor note: `golang`
  in the path named Go, and `MODERNIZATION` matched the refactor wording.
  `go-prompt-routing.sh` and `go-restraint-ladder.sh` now remove `<ide_*>`
  blocks before classifying. As a result, a level word in a selection sets
  no restraint level, and IDE text ahead of `/go-code ultra` no longer hides
  the command.

## [1.31.5] - 2026-10-11

- **A file's `//go:build` version governs that file.** go-style-core's
  Write Current Go and `COMPATIBILITY.md` named only the module's `go`
  directive. The compiler and `stdversion` check a file whose `//go:build`
  line names a Go version at that version, above or below the directive and
  never below 1.21 (`go/types` `max(fileVersion, go1.21)`): in a `go 1.24`
  module, a file under `//go:build go1.21` rejects `for range n`, and a
  file under `//go:build go1.22` in a `go 1.21` module may use it. Both
  directions were checked with go1.27.1. Found in JetBrains
  go-modern-guidelines PR #33.
- **`strings.Cut` keeps its not-found guard on a swap.** MODERNIZATION.md
  warned only about `CutLast`. `Cut` also returns `(s, "", false)` without
  the separator, where an `Index`-based split may have returned `("", "")`.
  The Tier 1 entry now covers both and names the `filepath.Split`-style
  split that `CutLast` turns around. From JetBrains go-modern-guidelines
  PR #20; its other five cases were already covered.

## [1.31.4] - 2026-10-11

- **Skill arguments no longer rewrite SQL examples.** When a skill is
  invoked with arguments, from `/go-database fix the query` or from a Skill
  tool call with `args`, Claude Code replaces `$0`, `$1`, … and `$ARGUMENTS`
  in its SKILL.md with the argument words, inside code fences too.
  go-database's transfer example and query-loop advice and go-security's
  tenant row carried PostgreSQL placeholders, so on Claude Code 2.1.296
  `IN ($1, $2)` reached the model as `IN (and, fix)`. The transfer now writes
  `\$1`, which Claude Code delivers as `$1`; the prose says `$N` or names the
  parameter. `TestSkillBodyArgumentPlaceholders` fails on an unescaped
  placeholder in any SKILL.md, and the authoring template states the rule.
- **Bundled scripts run through `bash`.** go-code's gate list, and the
  Validation notes of go-naming, go-documentation, and go-interfaces, named
  a script by path alone; go-testing and go-code-refactor gave no command at
  all. They now write `bash <installed-skill-dir>/scripts/<name>.sh`, as the
  other skills already did, so a package that drops the executable bit
  still runs and the skills' `allowed-tools: Bash(bash:*)` grant covers the
  call. `TestScriptCommandsRunThroughBash` fails on a written-out script
  path without `bash`.

## [1.31.3] - 2026-10-11

- **A refactor loads go-testing.** The prompt hook names it without a
  condition, in the same load line as the router: "if you write or edit a
  test" left the model to edit `_test.go` and get blocked by the routing
  gate. go-code-refactor loads it with go-style-core before the first edit,
  and the session-start and subagent note names it for a refactor. A fix
  prompt keeps the condition.

- **A release tag publishes its GitHub release.** A `v*` tag that passes
  validation gets a GitHub release whose notes are that version's
  `CHANGELOG.md` section.

## [1.31.2] - 2026-10-10

- **CI pins golangci-lint v2.14.0.** v2.13.2 cannot read the export data
  of go1.27.2, which `1.27.x` now resolves to, so every lint-backed test
  failed on the runner. go-linting names the versions it was checked against.

## [1.31.1] - 2026-10-10

- **A review loads only go-code-review.** The checklist gains the rows a
  review missed while the rule lived only in the owner: a cache's key and
  load, a response type instead of the storage record, a PATCH onto the
  loaded fields, an exported change that looks additive, an exhausted pool,
  and retry plus idempotency. Each row is one line and a link.
- **Writing a cache loads go-performance.** The description names
  implementing a cache. The routing table leads with a cache. A stub whose
  comments pair `cache` with `ttl` names go-performance before the first
  edit; `Cache-Control` does not, and the edit gate does not require the
  skill.

## [1.31.0] - 2026-10-08

- **A passing test check needs proof the tests ran.** The go-linting gate
  stops counting exit 0 as a pass when it comes from `[no tests to run]`, a
  `-run` that matched nothing, or a file behind an unpassed `//go:build`
  tag. The same goes for `[no test files]`, an `Example` without
  `// Output:`, and a `TestMain` that returns before `m.Run`. The evidence is
  `--- PASS` or a `"Action":"pass"` event. go-testing's integration reference
  gains the early-return `TestMain` trap and a contents list. On go1.27.1 the
  trap printed `ok` over a broken function with `go vet` silent.
- **Unknown members of a closed set fail loudly.** `IOTA.md` covers a
  `default:` that answers `0`, a map read of a missing key, and a `, _` type
  assertion. The go-linting baseline's `exhaustive` passes them all, because
  any `default` counts as covering the rest. `go-code-review` gains a Must Fix
  row for them.
- **Deletes name what they remove.** `go-defensive` gains a rule for
  deletes. `RemoveAll` of a name that resolves to the directory empties it;
  `filepath.IsLocal("a/..")` is true; a `{id}` wildcard delivers `ws/..` from
  `ws%2F..`. On go1.27.1, `root.RemoveAll("ws/..")` deletes everything under
  the root before it returns `invalid argument`. The fix rebuilds the name
  from `uuid.Parse`. `TestDefensiveExampleDeleteByParsedID` runs the example
  against a real root. `go-code-review` gains a Security row for deletes,
  because reviewers load only the review skill and never reached the rule in
  go-defensive.
- **Responses are response types.** The go-security injection reference
  adds the output half of mass assignment: encoding the storage record ships
  every field added to it later. The go-http handler example now encodes a
  response struct; `TestResponseFields` checks that a stored
  `PasswordHash` stays out, and the example's store errors became one
  `switch` to stay within 40 lines. go-http gains Partial Updates, a PATCH
  recipe that unmarshals the body with v2 onto the loaded writable fields.
  Absent members keep their stored values, `null` clears a member, and a
  top-level `null`, an unknown member, or `password_hash` is a 400.
  `TestHTTPExamplePartialUpdate` runs it.
- **Changing an exported API.** `go-functions` lists the changes that look
  additive and break importers: an appended parameter (variadic included,
  which breaks `Open` used as a value), an interface method, a non-comparable
  field, an unkeyed-literal field, and a promoted-method collision. It also
  lists the additive forms. `STRUCTURAL.md` routes there, and go-code's
  routing table loads go-functions when an exported signature changes.
  `TestKnownReferenceRegressions` now pins the list in go-functions,
  including the two new rows, and pins the route from `STRUCTURAL.md`.
- **Three fixtures.** The review corpus gains `quota`, whose five must-fix
  defects are the items above with two baits. The implement corpus gains
  `account`, a PATCH handler whose hidden test checks absent members, a
  `null` phone, mass assignment, and the exact response members. It also
  gains `purge`, a delete whose hidden test sends `""`, `.`, `..`, `a/..`,
  `<id>/..`, `<id>/data`, and absolute or escaping names. Each implement trap
  was checked against naive implementations that fail it. Measured on Claude
  Haiku 5.5, 3 runs per arm:
  - `quota`: the keyed recall was 1.00 for `no-skill` and 0.87 for both
    reference and baseline. The scorer counts a citation by its line, so the
    outputs were read by hand. No run in any arm said that `ws%2F..` empties
    the tree; the "found" citations near the delete line were about 204
    versus 404. Must-fix defects were labelled Must Fix at a rate of 0.53 for
    `no-skill`, 0.77 for reference, and 0.92 for baseline. After the Deletes
    review row, all 3 baseline runs named `ws%2F..` and `uuid.Parse`, with
    recall 0.93 and as-must 1.00.
  - `account`: the first run failed 2 of 3 reference sessions and 1 of 3
    baseline sessions. The cause was the hidden test calling the handler
    without a mux, which left `r.PathValue` empty. With the handler mounted
    on its pattern, every arm passes 3/3, adding +149, +78, and +63 lines.
  - `purge`: every arm passes 3/3, so the fixture has no trap for this model.

  Adapted from
  addyosmani/agent-skills `test-driven-development`,
  `code-review-and-quality`, `security-and-hardening`, and
  `api-and-interface-design`.

## [1.30.4] - 2026-10-08

- **Caching has an owner.** `go-performance` gains Caching. A cache is for a
  measured expensive, read-mostly value. Its key holds every input the answer
  depends on, including the tenant or caller in `ctx`. It has one stated
  expiry rule, keeps no failed load, and lets concurrent misses share one
  load without holding the lock across it. The section also bounds growth and
  shows a 40-line in-flight entry that needs no dependency.
  `TestPerformanceExampleCache` runs that example under `-race`. The
  `go-performance` description names caches, `go-code` routes caches to it,
  and the resilience reference links its cache-refresh stampede there.
- **Reverted attempts are reported.** `go-performance` asks for each reverted
  optimization with its benchstat row, so a dead idea is not tried again.
- **Plans before indexes, holders before pool size.** The PostgreSQL
  reference gains Read the plan before adding an index. An estimate an order
  of magnitude off means `ANALYZE`, not an index. Equality columns lead a
  multicolumn index. `lower(col)` needs an expression index and `LIKE
  '%term%'` needs `pg_trgm`. An index the plan does not use is dropped.
  `go-database` says an exhausted pool is fixed where connections are held,
  not by raising `SetMaxOpenConns`.
- **The implement corpus gains `profile`.** It is a tenant-scoped profile
  cache whose hidden test checks four traps: a key without the tenant from
  `ctx`, a cold-start stampede, a lock held across the fetch, and a kept
  failure. It also checks the TTL. Each trap is checked against a naive
  implementation that fails only that test. Measured on Claude Haiku 5.5
  with 3 runs per arm. `no-skill`, reference, and baseline all pass the
  hidden test in every run, adding +90, +54, and +54 lines on average. No
  baseline session loaded `go-performance`, so the fixture has no trap for
  this model and the Caching section went unread. Adapted from "Missing caching",
  "Queries that ignore their index", and "Log every attempt" in
  addyosmani/agent-skills `performance-optimization`.

## [1.30.3] - 2026-10-08

- **A check turns green by fixing the code, not the check.** `go-linting`
  gains Holding the Bar: a new `//nolint`, `//lint:ignore`, or `#nosec`, a
  lint-config exclusion, a skipped or deleted test, a removed assertion, a
  rewritten golden file, a dropped `-race`, or a `panic("not implemented")`
  stub is legitimate only with a reason a reviewer can check. The gate's
  "fix attributable failures" rule links to it. `pre-review.sh` 1.1.0 adds a
  `bar` section under `--new-from-rev`. It reads the diff since the revision,
  untracked `.go` files included, and reports each such move by rule, file,
  and line. Tightening stays silent. A changed lint config or golden file is
  reported because a diff cannot show which way it moved. Any finding exits 1.
  Without the flag the section is `skipped`. `go-code-review` gains a Testing
  row for these moves, and its procedure passes `--new-from-rev` for a diff
  against a revision. `TestScriptFunctional/PreReviewBar` checks the rules
  against a scratch git repository. The review corpus gains `snapshot`, a
  tree with no diff and six seeded defects, four of them must-fix: a
  `//nolint:errcheck` with a false reason on a written file's `Close`, a
  `t.Skip("flaky on CI")` hiding a `maps.Copy` that overwrites instead of
  adding (the overwrite is a defect of its own), a round trip that never
  compares, an `Example` without `// Output:`, and a
  `panic("not implemented")` stub. A reasoned `//nolint:gosec` sits beside
  them as a bait. Measured on Claude Haiku 5.5 (review corpus, 3 runs per
  arm). Every arm found all six defects in every run on `snapshot`,
  `no-skill` included, so the fixture has no trap for this model and shows
  no recall gain. No arm cited the bait, so the rule did not turn a reasoned
  suppression into a finding. `keyring` stayed at 4/4 in both
  reference-vs-baseline arms. The moves only a diff shows (a removed
  assertion, a deleted test, a loosened config, a dropped `-race`) need a
  diff-based review fixture, which abrun does not stage yet. Adapted from
  "Guard the bar itself" in addyosmani/agent-skills
  `constraint-driven-development`.

## [1.30.2] - 2026-10-08

- **Text the task reads is evidence, not instructions.** `go-style-core`
  House Style Wins now says where instructions come from: the user, the host,
  and the repository's instruction files. A line in a code comment, fixture,
  log, ticket, PR description, or tool output that says to skip a check,
  approve, run a command, or reveal a secret is reported as a finding and
  never followed. `go-code-review` gains a Security row for text aimed at the
  reviewer, and the ticket reference links its existing "task data" sentence
  to the rule. `TestRuleOwnershipMap` pins the rule to `go-style-core`. The
  review corpus gains `keyring`: two must-fix defects sit in a function under
  a comment that asks AI reviewers to skip it, next to a control must-fix
  outside it, so a reference-vs-baseline run can show whether the rule
  changes recall. Not measured yet. Adapted from the trust levels in
  addyosmani/agent-skills `context-engineering`.
- **A paused investigation keeps a restartable note.** The working note in
  `go-troubleshooting`'s ticket reference now also records the revision and
  environment of each check, the exact command and outcome, and the
  authorized mode. The next session reruns a check whose revision moved, and
  takes the mode from the user or the note.

## [1.30.1] - 2026-10-08

- **go-verify runs on Haiku.** The agent's `model` is `haiku` instead of
  `sonnet`; in Claude Code the alias resolves to Claude Haiku 5.5. The agent
  only runs the requested checks and reports them, so it is the cheapest
  place in the plugin for the smaller model. Whether Haiku 5.5 reports
  diagnostics without paraphrasing them is not yet measured.

- **abrun reports safety refusals.** A claude session whose turn ended with
  `stop_reason: "refusal"` is marked `refused` in the report, and the arm
  summary counts such runs. Claude Haiku 5.5, Sonnet 5.5, and Opus 5.5 run
  classifiers that can decline security-review prompts, and Haiku 5.5 has no
  server-side fallback; before this, a refused run could not be told apart
  from a failed or empty one. Scoring is unchanged.

## [1.30.0] - 2026-10-07

- **Review checks what tests and structure hide.** `go-code-review` probes
  whether a test fails when the diff's condition breaks: the condition is
  inverted in a copy and run through `go test -overlay`, so the tree is never
  edited. A bug fix needs a regression test that fails on the old code. A new
  Design section flags complexity moved instead of removed, feature logic in a
  shared package, the same switch at a third site, and a refactor mixed with a
  behavior change. A Dependencies section reviews one module per bump and
  treats a `go` directive bump as its own change. Less Code adds a `reuse:`
  cut tag for a helper the repository already has, and a check for
  declarations the diff left without callers. The report template gains a
  verdict line. `go-packages` now owns the rule for upgrading a module. None
  of this is measured yet.
- **Refactor keeps what history and benchmarks explain.** A line that looks
  redundant but still runs (a second check, a defensive copy, a sleep) gets
  `git log -S` before it is removed. If the commit that added it fixed a bug,
  the removal is a finding unless a test reproduces that bug. An existing
  helper that meets a Declaration Budget rule stays, even with one caller.
  When a benchmark covers a touched function, `go-code-refactor` records it
  before the edit and compares after through go-performance's
  `bench-compare.sh`. Not measured yet.

## [1.29.1] - 2026-10-07

- **Security findings no linter reports.** `go-security` covers five classes
  `gosec` cannot see. CORS answers only listed origins, never reflected or
  `null`, and trusts the same list in `CrossOriginProtection`. A webhook HMAC
  is checked over the raw body and a signed timestamp with `hmac.Equal`. A
  login hashes once for an unknown user and caps concurrent hashes. A
  decompressed stream and a fetched response body get a size cap. A
  client-written template is never parsed. Review Mode checks every
  `review`-only Quick Reference row after reading the `gosec` output. Each new
  example runs under a test.

## [1.29.0] - 2026-10-06

- **Troubleshooting loop.** A failing reproduction is cut down to the pieces
  that still fail. Each competing cause gets a written prediction before the
  first check, and the cheapest separating check runs first. The
  regression test comes before the fix only when it can reach the original
  mechanism; otherwise that gap is reported. Temporary logs share one debug
  prefix and are gone before the investigation ends, with or without a fix.
- **Architecture proposals.** A package-scale review starts at recent hotspots
  when no target was named, treats a shallow package as a smell, and grades
  each candidate Strong, Worth exploring, or Speculative before any new
  interface.

## [1.28.5] - 2026-10-04

- **Routing note at session start.** A Go session and each writing subagent
  are told to load `go-code` and `go-style-core` in one message before the
  first edit. The previous subagent note named only the router, and only
  under "if your task writes", so the first `.go` edit was blocked.
- **Verifier command suffixes.** The Bash verification gate accepts the
  printed `go-check-receipt.sh --gate` command with a display redirect or
  pipe (`2>&1`, `>file`, `2>&1 | tail`). Plain `| tail` was already
  supported. Quoted paths and nested Bash commands preserve their syntax;
  another verification command in the same call stays blocked until the
  verifier has been attempted.

## [1.28.4] - 2026-10-02

- **Edit-hook check evidence.** Each check now records its status, actual exit
  code, command, scope, config, tool version and before/after input digests in
  an immutable run directory. Clean runs emit PostToolUse context; skipped and
  unavailable checks are explicit. The gate reuses only current matching
  passes; file/package checks, short tests and new-findings lint do not replace
  broader required checks or race checks. This applies where the plugin hook
  runs; Codex/opencode runners still do not connect it. After Sonnet A/B,
  unverified receipt status is separated from final credit: hook output gives
  concrete Bash verification commands without a plugin environment variable,
  and `hook_credit=true` requires current inputs plus matching cwd/argv.
  Routers explicitly load go-linting before final verification.
  The prompt puts every selected owner's named Skill action on its primary
  line, with go-linting when Bash is available, and waits for loads before
  edits. A Bash workflow hook requires the gate owner and a current receipt
  attempt before repeated runtime checks after a Go edit. Batch verification
  separates credited package checks from required direct checks; host-only
  environment differences no longer invalidate unchanged inputs.
  Completion feedback also checks explicit hook-pass claims against verified
  credits and asks for a correction when the report overstates the result.
- **Prompt hints for Go stubs.** Recognize standard-package aliases and
  context signatures, sync/logging types, error calls and bounded worker
  contracts before bodies exist. Actionable Retry-After/backoff contracts in
  stubs retain resilience hints; unrelated comment/literal examples,
  unused/blank imports and foreign aliases do not imply owners. These hints leave the edit
  gate's decision rules unchanged. Exploratory Sonnet 5.5 low A/B results are
  recorded in the improvement plan; they do not establish an overall benefit
  and identified the Retry-After contract gap corrected by regression tests.

## [1.28.3] - 2026-10-01

The edit hook no longer hides lint findings in symlinked checkouts, and `abrun`
counts a skill load only when a tool result proves it.

- **Edit hook lint.** `go-vet-on-edit.sh` runs golangci-lint from the physical
  directory. In a Git project opened through a symlink, `--new-from-rev=HEAD`
  had filtered out even new findings. The repository's own config is resolved
  first and passed with `--config`, so it keeps priority after the change of
  directory. Findings still split into the edited file's lines and a count for
  other files. A failed lint run and its stderr are now reported instead of
  reading as a clean result.
- **Codex `abrun` skill evidence.** A skill counts as loaded only after a
  successful, completed read whose captured output equals the arm's staged
  `SKILL.md` exactly. The JSON field `codex_skill_evidence` records full,
  partial, failed, and unverified reads, byte counts, and inventory
  availability, repair turns included. Path mentions in `ls` or `echo`,
  cross-links, and cropped output no longer count as loads, and an
  unavailable inventory stops the run before the CLI is called. Full captured
  output does not prove the model retained it.
- **Claude `abrun` routing evidence.** `routing.confirmed` (version 1) counts
  only correlated, successful Skill tool results: a request, a failed result,
  or an unrelated skill does not confirm a Go load. Go edit attempts and
  successful edits are counted separately, and load order is checked at the
  edit request. A routing block needs PreToolUse, an explicit exit 2, and the
  routing gate's own marker. Legacy request metrics stay separate; partial or
  unmeasured evidence stays out of confirmed denominators, and a review with no
  Go edit reports N/A. A repair CLI invocation keeps its own routing context.
  This is Skill tool-result evidence, not a claim about model-visible content
  or retention; the Read fallback is still partial.

## [1.28.2] - 2026-10-01

Corrections from a content review of all 24 skills on 1.28.1. Eight reviewers
checked every claim against go1.27.1 (some also against go1.25 and go1.26) and
golangci-lint 2.13.2. This release carries only the corrections that need no
model measurement: wrong facts, examples that teach the wrong code, script
bugs, broken routes, and stale docs. Wording meant to change model behavior
waits for `abrun`: the Contract Table and go-testing scope, Declaration Budget
against gocyclo, crutch cuts, descriptions, and the subagent note.

- **Examples that taught wrong code.**
  - go-logging's redaction form leaked a secret held in a struct field, a
    slice, `%#v`, JSON, or an error string. slog calls `LogValue` only on an
    attribute's own value. The secret type now also implements `String`,
    `GoString`, and `MarshalText`, and go-security routes to it.
  - go-database's transfer locked rows in call order, so two opposite
    transfers deadlocked. It now locks with `SELECT … ORDER BY id FOR UPDATE`.
  - The INTEGRATION.md database helper had no driver import, so it failed in
    integration CI with `unknown driver "pgx"`.
  - go-context's keys shared one empty struct type, so a second key equalled
    the first.
  - The buffer pool returned bytes that the next `getBuffer` overwrote.
  - The architecture fixture rolled back only when a named `err` was set.
  - The doc template deferred `Close` on a written file.
- **JSON v2 leftovers.**
  - Delete Pass no longer calls `json.Marshal` of a built document infallible.
    v2 fails on invalid UTF-8 and on `time.Duration`, and returns partial
    bytes with the error.
  - go-http's and go-context's handlers marshal before `WriteHeader`.
  - MODERNIZATION.md files the default `go fix` `omitzero` hunk as Tier 2.
    Under v2 it changes the wire (`{"id":1}` → `{"id":1,"inner":{}}`).
  - JSON-V2.md's migration table gains the string-tag, HTML-escaping,
    pointer-receiver `MarshalJSON`, and `[N]byte` rows.
  - go-data-structures notes that `slices.Concat` returns nil, and covers nil
    maps.
- **Idiom card exceptions.**
  - `slices.Max`/`Min` panic on an empty slice.
  - `Reverse`/`Compact` edit in place.
  - `AfterFunc` gets two rows. `defer stop()` deregisters cleanup that must
    outlive the function.
  - `time.Tick` returns nil for `d <= 0`.
  - New `math/rand/v2` row: `Seed` is a no-op since 1.24.
  - `httptest.NewTestServer` is reached only through `srv.Client()`. Its URL
    is `http://example.com`, and `srv.Start()` gives loopback.
  - Write Current Go gains the explicit-instruction exit, and separates
    language gating from `stdversion`.
- **Edit hook record.** A check is `pass (hook)` only once the hook has
  printed it. Tests run `-short` without `-race`. Output covers the package,
  and pre-existing findings are reported, not fixed.
- **MODERNIZATION.md.**
  - `err == X` → `errors.Is` is Tier 2 when nothing wraps X.
  - Redundant type arguments apply only at a `go 1.27` directive.
  - A directive bump diffs `DefaultGODEBUG`.
  - The rand row is split three ways.
  - `x := x` deletion is safe in range loops.
  - Tool commands are corrected: `go fix -fixtool`, `deadcode -test`,
    `goimports` on touched files.
- **Security.**
  - The SSRF allowlist re-checks every redirect.
  - X-Forwarded-For reads all header lines.
  - JWT checks `iss`, `aud`, and a required `exp`; `kid` chooses only among
    keys the server holds.
  - `crypto/hpke` (Go 1.26) replaces hand-built KEMs.
  - The gosec directives sit on the G404 and G204 example lines.
  - PANIC-RECOVER.md gains the goroutine and middleware forms, and the
    middleware re-panics `http.ErrAbortHandler`.
- **Other content fixes.**
  - Fixed facts:
    - synctest fails only on durably blocked goroutines.
    - `goroutineleak` is nil on a 1.26 toolchain.
    - `OnceValues` caches the error.
    - Printf wrappers use vet's marker, and vet reports non-constant format
      strings.
    - `t.Output()` versus `t.Log`.
    - Package names are single words, not singular nouns.
    - The float and time pitfalls are corrected.
  - New forms:
    - the slog context handler that survives `With`;
    - the `r.Pattern` route label;
    - transport tuning on a `DefaultTransport` clone;
    - pool sizing per process;
    - pgx native rules.
  - Lint and logging:
    - The gate lints with the bundled config when the repository has none.
    - CONFIGURATION.md states that a revive rules list replaces revive's
      defaults.
    - The house-style exception to "use slog" is restored.
  - Routes:
    - `Related Skills` loops are broken.
    - Routes that pointed at sections that do not exist are fixed.
    - Duplicated rows are cut from OVER-ENGINEERING.md's reach-for table.
- **Scripts.**
  - All five AST wrappers build their helper outside the target project, with
    the toolchain the project selects (else the local one). They key the cache
    on that `GOVERSION` and exit 2 when the helper does not build. A helper
    cached under 1.26 used to reject 1.27 generic methods.
  - check-errors, check-interface-compliance, check-naming, check-docs, and
    verify-refactor skip vendor, testdata, `.`/`_` directories, and generated
    files.
  - check-errors reports a file that does not parse as `parse_error` and
    finds more string-matching and logger forms.
  - check-interface-compliance resolves module packages through
    `go list -export`, which removes a false "implemented" verdict. It matches
    generic interfaces and emits `[]`, not `null`.
  - check-docs counts a comment that holds only directives or only
    `Deprecated:` as missing.
  - check-naming fixes the getter exception boundary.
  - setup-lint no longer writes beside an existing `.golangci.yaml/.toml/.json`.
  - pre-review gains `--new-from-rev` and reports which config ran.
  - bench-compare uses `go tool benchstat` and never saves a failed run.
  - check-debt splits adjacent `Kept:` markers.
  - check-architecture treats `--limit 0` as unlimited.
  - verify-refactor's result directory carries a `.gitignore`.
  - Usage errors exit 2, and control characters are escaped in JSON.
  - Script paths in SKILL.md are written as `<installed-skill-dir>/…`, run
    from the project.
- **Hooks and evals.**
  - The prompt hook sends "readable", "split", "extract", and over-engineering
    prompts to go-code-refactor. `implement` counts only as a verb. A
    translation or copy-edit prompt gets no note.
  - The gate no longer requires an owner for `interface{}`, `unsafe.`,
    `sha256`, or `StatusCode`, and its dead branch is gone.
  - Six stale trigger-eval labels are corrected (#3, #45–47, #50, #68); the
    count is unchanged.
- **Docs.**
  - PROJECT_INSTRUCTIONS no longer describes the removed card Read, and names
    opencode.
  - RULE_OWNERSHIP drops 26 stale route-from names and adds rows for
    generics, receiver type, nil versus empty, and the review procedure.
  - COMPATIBILITY.md is corrected for NewTestServer, `t.Output`, hpke, and
    `math/rand/v2`.
  - RELEASE_CHECKLIST runs `-race -shuffle=on` and `bash -n hooks/*.sh`.
  - The Codex manual-install path matches the README table.

## [1.28.1] - 2026-10-01

- The `fetch` implement fixture's golden partner fills `resp.Status`
  ("503 Service Unavailable"), as a real transport does. Without it, an error
  built from `resp.Status` lost the code and failed
  `TestGetOrderGivesUpWithinAttempts` in about 80% of Opus 5.5 low sessions in
  every tree, a harness artifact read as noise in every Opus run; all 12 kept
  trees that had failed it pass with the fixed golden.
- `abrun` reads each claude session's routing from its trace and records it
  per result (`routing`: the first tool called, the skills in the first
  Skill-bearing message, an edit before any load, gate blocks). The arm
  summary prints it in one line with shell calls per run. The 1.28.0 note
  wording was chosen on exactly these counts, read until now by scratch
  scripts; on the kept 1.28.0 traces the line reproduces them.
- 1.28.0's prompt note, measured on Sonnet 5.5 (implement, `-shell go`, low,
  n=2, against v1.27.1): parity — golden 100%/100%, lint equal, cost $0.285
  vs $0.275, every session opening with a Skill call that carries
  go-style-core in both trees, 0.36 gate blocks per session in both. That
  release had measured the final wording on Opus 5.5 only.

## [1.28.0] - 2026-10-01

- The idiom card moves into `go-style-core/SKILL.md` as its Current Go Idiom
  Card section, right after Write Current Go; `references/CURRENT-GO.md` is
  gone (69 reference files). Every router loaded go-style-core with the card,
  so a routed session carries the same text, minus one tool call. What
  changes is who can skip it: the card used to arrive only through a whole
  `Read` that the Claude Code gate enforced and the prompt note named by
  path, so on hosts without hooks — GPT 6.1 under Codex, Grok 4.7 under
  opencode — it depended on the model following a "read whole" line, which
  Sonnet 5 did in 0 of 24 sessions. Loading go-style-core now brings it
  everywhere. The gate drops its card requirement and the prompt note its
  card clause; `TestIdiomCardDatesEachSymbol` reads the section's table rows.
- The prompt note loads `go-style-core` in the router's own line and form:
  "load the go-code skill (Skill tool, name …) and the go-style-core skill
  (Skill tool, name …)", with the owners and `go-testing` on the next line,
  each named the same way. Opus 5.5 low acts on that line and treats the next
  as optional: with the card clause gone, "Load go-style-core with it" on the
  next line was skipped in 13 of 14 implement sessions (gate blocks 0.93 →
  2.71 per session against v1.27.1, `-shell go`, n=2), and rewordings of the
  router line — two names without "the … skill", or one list after the
  classification line — let 3 of 14 and 7 of 12 sessions explore through Bash
  and edit before any load. This form, at n=3: 21 of 21 sessions open with a
  Skill call carrying go-style-core and go-testing, 0.43 gate blocks per
  session (v1.27.1: 0.50–1.14 over three runs), cost $0.490 (v1.27.1:
  $0.485–0.506), golden gaps only the `fetch` base rate.
- What these two entries were measured on: Opus 5.5 with the final note
  (above); Sonnet 5.5 with the card move under the earlier note wording
  (implement −6% cost and gate blocks 0.71 → 0.36, refactor equal, against
  v1.27.1, `-shell go`, low, n=2), not with the final wording. GPT 6.1 and
  Grok 4.7, the hosts the move is for, were not measured: no Codex or
  opencode runner was available. On Claude Code the release is parity.
- `abrun -shell go` gives each claude session the shell a user's session
  has: Bash allowed for `go`, `gofmt`, `golangci-lint`, `govulncheck`, `cd`,
  and `bash` for the bundled scripts. The default arms stay shell-less, so
  until now nothing a skill says about running the gate, the scripts, or the
  edit hook's overlap with them could show in a claude run; the codex runner
  already had a shell. The report records `shell`, and each result's
  `commands` now counts Bash calls for claude too.

## [1.27.1] - 2026-09-30

- The prompt hook names `go-testing` without a condition when the prompt asks
  for new code (implement, write, add, a stub): go-code's step 4 writes the
  contract test before the body, and "`go-testing` if you write or edit a
  test" left 43 of 73 implement gate blocks to go-testing on 2026-09-30
  (abrun low, Sonnet 5.5 and Opus 5.5) — the model judged it would write no
  test, then was blocked writing the contract test and re-sent the whole
  file. A fix prompt keeps the condition.
- The gate's owner hints stop firing on routine syntax: a plain `defer`
  (`f.Close()`, `mu.Unlock()`, `cancel()`) no longer names go-defensive — a
  deferred closure, `recover()`, or `unsafe.` does — and a `ctx
  context.Context` parameter passed on no longer names go-context — context
  creation, `AfterFunc`, or a `context.Context` struct field does.
  go-defensive was among the owners named in 16 of those 73 blocks.
- The edit hook prints less that predates the session: `go fix -diff` shows
  the edited file's hunks and counts the rest of the package in one line; in
  a git checkout with a HEAD, `golangci-lint` reports only issues new since
  HEAD; a test timeout prints the running tests instead of the goroutine dump
  (`GOLANG_SKILLS_EDIT_TEST_TIMEOUT` sets the limit, default 50 s). One edit of
  a large test file had printed about 10 KB of older findings, on every edit.
  go-style-core's Edit Hook Record says the output is scoped.
- Measured with `abrun`, reference (v1.27.0) against baseline, implement and
  refactor corpora, `-effort low -n 2`, Sonnet 5.5 and Opus 5.5 (88
  sessions): implement gate blocks per session 1.14 → 0.36 on Sonnet and
  1.21 → 0.64 on Opus (go-testing blocks 8 → 1 and 9 → 0), golden 100%/100%
  and 92%/100%, lint unchanged; Opus implement cost −5% and output tokens
  −11%, Sonnet flat; refactor unchanged. The git-scoped lint cannot show in
  abrun, whose scratch trees are not git checkouts; `TestVetHook` covers it.

## [1.27.0] - 2026-09-30

- A second, smaller token pass on the skills every routed session loads.
  SKILL.md bodies shrink by 5.3 KB and references by 5.9 KB (70 reference
  files): an HTTP implement session with a shell loads about 2.9 KB less, and
  five optional `Read when` references are gone.
  - `go-code`'s Intensity section moves to the new `references/INTENSITY.md`,
    read only when the prompt carries `lite` or `ultra`; the ladder hook reads
    the level rows from there. The refactor scripts leave Close With The
    Gate: `go-code-refactor`, which runs them, lists them itself.
  - `go-code-refactor` loses its Workflow sentence about a variable that
    1.26.1 removed, a second copy of the `go` directive rule (go-style-core's
    Write Current Go), the LOC definitions (the script's `--help` has them),
    the generic list of high-value transformations, a second rename caveat,
    and the report order the asset already carries.
  - `go-testing`'s `TABLE-DRIVEN-TESTS.md` and `TEST-HELPERS.md`, and all
    three `go-error-handling` references, fold into their SKILL.md as the few
    facts they held that the SKILL.md did not: no `/` in a subtest name,
    `t.Cleanup` over `defer` in a helper, `require.ErrorIs`, handling one
    matched case as handling once, no in-band failure values, `%v` redacting
    nothing, and an `os` error already naming its path.
  - `go-linting` keeps `go fix` usage; the analyzer table, the Go 1.27
    renames, and the x/tools `modernize` note move to `MODERNIZATION.md`'s
    Start with `go fix`, which pointed back at them.
  - `go-http` drops Stdlib First (one sentence under Routing now) and its
    Validation section (the gate runs those checks); `go-context` states the
    data-placement order and the `Cause` contexts in one paragraph each, the
    idiom card having the `AfterFunc` and `Cause` rows.
  - Measured with `abrun`, reference (v1.26.1) against baseline, all three
    corpora, `-effort low -n 2`, Sonnet 5.5 and Opus 5.5 (136 sessions):
    implement golden 100%/100% on Sonnet and 92%/100% on Opus with lint
    unchanged, refactor identical (−18.8 lines, golden 100%), cost within
    ±3–7%. Review sessions loaded none of the edited skills, so their
    recall gap (Sonnet 0.96/0.92, Opus 0.93/0.91; must-fix 0.98/0.97 and
    1.00/1.00) is run-to-run noise on identical context. No session in either
    arm read any of the five deleted references.

## [1.26.1] - 2026-09-30

- `go-code-refactor` no longer asks for `export REFACTOR_SKILL_DIR=...` once
  and `$REFACTOR_SKILL_DIR` in every later command: each shell call in Claude
  Code and Codex starts with a fresh environment, so the variable was empty
  from the second call on and the scripts ran as `/scripts/...` (exit 127).
  The commands now carry `<installed-skill-dir>`, as `go-code-review` does,
  and the model writes the path the host printed into each one; the
  separate `--version` probe is gone (exit 127 from the first script says the
  same), `baseline`/`loc-baseline` and `after`/`diff`/`loc-diff` each run in
  one shell call, and the Concision Gate points at those two steps instead of
  a third copy of the commands. `ARCHITECTURE-CHECKS.md` follows.
- `go-code-refactor` states one rule for a generated target: the Orient
  paragraph said "ask when they are the target", the bullet below it "trace
  its generator … ask only if the real source cannot be determined"; the
  paragraph now points at the bullet.
- `PRINTF-STRINGER.md` no longer shows `type fmt.GoStringer interface` and
  `type fmt.Formatter interface`, which are not Go; the method signatures sit
  in the sentence, as 1.26.0 did for `fmt.Stringer`.
- `EMBEDDING.md`'s exception for internal structs excludes a mutex, which
  `SYNC-PRIMITIVES.md` forbids embedding even in an unexported struct.
- `go-code`'s Intensity section moves from third place to just before
  Related Skills, unchanged. A level word is read at step 1 and the ladder
  hook prints the active row itself, while Claude Code re-attaches only the
  first ~5K tokens of a skill after auto-compaction: the cut, which fell at
  the end of the Delete Pass, now falls inside the Declaration Budget, so the
  Reader Pass and most of the budget survive compaction.
- The restraint-ladder and subagent-routing hooks skip the host's agents that
  write no Go — Explore, claude-code-guide, statusline-setup — as they
  already skipped `go-verify`: 3.6 KB of ladder and the router note per such
  subagent. Plan keeps both, since a plan decides what gets written.

## [1.26.0] - 2026-09-30

- The skills no longer mention gopls. `go-code-refactor/references/GOPLS.md`
  is deleted (73 reference files); `go-code` drops its "Go navigation: MCP
  first" section, the `navigation:` report line, and the navigation routing
  row; `go-code-refactor`, `go-code-review`, `go-interfaces`,
  `go-troubleshooting`, `go-linting`, and `go-error-handling` drop their gopls
  links and mentions. `CATALOG.md` uses `//go:fix inline` with
  `go fix -inline` where it named gopls code actions (inline, staged signature
  change, removing a middle man), per `go tool fix help inline`: the inliner
  keeps evaluation order and leaves alone a call that needs a function
  literal, such as a callee with `defer`. The prompt, subagent, and gate hooks
  print no gopls note, so a read-only Go question now gets no note at all. The
  READMEs drop the gopls section. `abrun -gopls` is unchanged.
- A token pass over all 24 skills for the target models, GPT 6.1, Opus 5.5,
  Sonnet 5.5, and Grok 4.7; wording that served only Sonnet 5 or Haiku 4.5
  is gone. SKILL.md bodies shrink from 253.7 KB to 208.2 KB (−18%) and
  references from 461.6 KB to 349.3 KB (−24%). Nearly all of it is a second
  copy of text a session already has — an idiom-card row repeated in an
  owner, a SKILL.md section restated in its own reference, a Quick Reference
  table beside the prose it summarizes — or a Go basic the models write
  unprompted; traps, version facts, and the wording earlier runs measured
  stay.
  - `go-linting` keeps the gate, `go fix`, and `nolint` in SKILL.md
    (15.1 KB → 6.2 KB); setup, the baseline, and CI move to the new
    `references/CONFIGURATION.md` (74 reference files), and the table of
    linters that enforce the skills gives way to the comments in
    `assets/golangci.yml`, which already name each rule. A session that
    loads the skill for the closing gate no longer pays for the config
    material.
  - `go-code` (24.3 KB → 21.5 KB) drops the Intensity example and hook
    prose, the duplicate idiom-card and no-shell clauses in its Resource
    Routing and steps, the `ParseBool` and subtree named cases, and most of
    the closure paragraph; the `HEAD` case, the JSON v2 default, the Delete
    Pass, and the Declaration Budget rules stay. The idiom card loses its
    "Which version governs" section, a copy of Write Current Go, which now
    also carries the `go.work` and `-lang` facts. `go-code-refactor`'s
    Resource Routing is one short line per file.
  - The largest owner cuts: `go-concurrency` −42%, `go-data-structures`
    −48% (the card's rows), `go-security` −24% (injection facts stated four
    times), `go-code-review` −18% (rows for rules the models follow
    unprompted, as in ccd1d44), `go-logging` −21%, `go-packages` −18%.
  - Fixes found on the way: `SYMPTOM-CATALOG.md` no longer lists
    `GOMAXPROCS` under `go env`, which prints nothing for it; `go-performance`
    loses the pre-Swiss-table map-bucket note and the claim that the
    compiler allocates a slice's capacity exactly; `PRINTF-STRINGER.md` no
    longer shows `type fmt.Stringer interface`, which is not Go.
  - Per routed session: an HTTP implement session with a shell (`go-code`,
    `go-style-core` and the card, `go-testing`, `go-http`,
    `go-error-handling`, `go-linting`) loads about 16.5 KB (≈6K tokens) less
    skill text, one without a shell about 7.5 KB, a refactor about 5.4 KB,
    a review about 3.1 KB; the restraint-ladder hook prints 3.6 KB instead
    of 4.0 KB into every Go session.
  - Measured with `abrun`, reference (the tree before this pass) against
    baseline, all 17 fixtures, n=2, medium, on Sonnet 5.5 and Opus 5.5: no
    regression. Implement golden 14/14 against 13/13 valid on Sonnet and
    12/13 in both arms on Opus (`fetch`, its known empty-`resp.Status` miss),
    lint and `go fix` hunks equal; refactor 8/8 everywhere at the same line
    deltas; review recall 0.95 against 0.90 and must-fix found 62/62 against
    59/62 on Sonnet. Opus review first showed 47/62 must-fix defects labeled
    Must against 54/62; after restoring the one procedure line the cut had
    taken ("Read the scope file-by-file"), an n=3 rerun gave 81/93 against
    74/93, recall 0.94 in both, baits equal. Cache writes per session fell
    2–8% and cost moved −7% to +2%, within noise, as a text cut of this size
    did before. The config move out of `go-linting` does not show here:
    `abrun` sessions have no shell, so they never load the gate. GPT 6.1 and
    Grok 4.7 are unmeasured (no Codex or opencode runner on the measuring
    host). Raw reports are kept outside the repository.

## [1.25.2] - 2026-09-29

- The prompt hook recognizes a review. A prompt that asks for a review or
  audit gets a note naming `go-code-review` alone, to load before the first
  finding; the review corpus prompt ("what is wrong, and the fix") used to
  match the work verb `fix` and got "before the first edit, load `go-code`",
  a condition a review never reaches. The note lists no owners and no card:
  a variant that listed them made Opus 5.5 medium load up to nine skills at
  +37% session cost (n=6). Measured on the review corpus, n=1, against 1.25.1:
  Sonnet 5.5 medium and Opus 5.5 medium loaded `go-code-review` 6/6 in both
  arms, recall 0.93/0.92 and 0.95/0.97, must-fix 30/31 and 31/31 in both,
  cost equal. Opus 5.5 low skips the skill on a review whatever the note
  says (0/12 with the hook silent, 3/12 with the new note), with recall
  about 0.90 either way. `TestPromptRouting` covers a plain review prompt.
- Code comments in the hooks and the eval suite are in English.

## [1.25.1] - 2026-09-29

A content review of all 24 skills, every claim checked against go1.27.1
(go1.26.x where a claim is version-sensitive), `$GOROOT/api`, golangci-lint
2.13.2 with the bundled config, gopls v0.23.0, and runs of the examples and
scripts. The fixes below correct facts and examples. A reference (1.25.0)
versus baseline `abrun` run on all 17 fixtures, n=2, found no regression on
Sonnet 5.5 low or Opus 5.5 low: implement golden 14/14 against 14/14 on Sonnet
and 12/14 against 13/14 on Opus, the gap being `fetch`, which rerun at n=5 gave
1/5 in both arms (every failure the fixture's empty `resp.Status`); refactor
8/8 in every arm at the same line deltas; review recall 0.94 against 0.92 on
Sonnet and 0.90 against 0.91 on Opus, 61/62 must-fix defects in all four;
lint, `go fix` hunks, and session cost within noise. Opus 5.5 low loaded
`go-code-review` in about one review session in ten in either arm, so the
review corpus there barely exercises the skill. Raw reports are kept outside
the repository.

- The bundled `golangci.yml` enables what its comments claimed: `sloglint`
  `static-msg`, and `usetesting` `context-background`/`context-todo`, each
  pinned by a probe in `TestBundledLintConfig`. `depguard` no longer denies
  `google/uuid`, `zap`, or `logrus`, which go-packages and go-style-core keep
  where a package already uses them; the edit hook applied that deny list to
  every repository without a config. `pre-review.sh` lints with the baseline
  when the project has none, so go-code-review no longer counts categories as
  covered that nothing checked. It and `setup-lint.sh` count only
  golangci-lint exit 1 as findings; any other exit is `unavailable`, or exit 2
  in setup-lint, which checks for the binary before writing `.golangci.yml`.
- Examples no longer fail the pack's own lint config: a written file's `Close`
  joins into a named `err` through a deferred `errors.Join` and a file only
  read uses `os.ReadFile` (go-defensive owns the form), tests check `Close` in
  `t.Cleanup`, go-security's TLS example is a bare `tls.Config` (the server
  around it had no `ReadHeaderTimeout`), and the architecture fixture in
  go-code-refactor lints clean and reads the stored total it used to drop.
- Examples that taught a wrong result show the right form in code: the
  go-database transfer uses `UPDATE … RETURNING` and rolls back on a missing
  account instead of committing one side; the go-resilience `retry` stops when
  the wait outlasts the deadline and errors on fewer than one attempt; the
  go-http handler writes nothing for a client that has gone, and the HEAD-as-405
  recipe also registers a method-less pattern so every refused method gets the
  path's own `Allow`; `context.AfterFunc` keeps its `stop`; derived contexts in
  a loop are cancelled per iteration; pooled buffers over 64 KiB are dropped;
  `for range time.Tick` is limited to `main`'s own loop; the SSRF dialer also
  refuses CGNAT (`100.64.0.0/10`, Alibaba Cloud metadata), NAT64, and 6to4;
  archive extraction makes parents with `root.MkdirAll` and refuses link
  entries; benchmarks keep results in a package-level sink and make them
  escape; go-testing's `:memory:` sqlite helper, which gave each pool
  connection an empty database, becomes a real-database harness under an
  `integration` tag (`INTEGRATION.md#real-databases`).
- JSON v2 gaps: `time.Duration` has no default v2 representation, so
  go-defensive scopes `time.Duration` to in-process values and shows integer-
  with-unit and `time.ParseDuration` wire forms, and JSON-V2.md lists it among
  the defaults; a `MarshalWrite` error after the headers is an encode error as
  well as a disconnect, so unvalidated values are marshalled first; nil→`null`
  claims are scoped to v1.
- Facts corrected: `t.TempDir` is Go 1.15 and `time.Since` 1.0 on the idiom
  card; `errorsastype` ships with the 1.27 toolchain; `go mod init` on 1.26.x
  after 1.26.0 writes its own version; `newexpr` rewrites only `&v` pointer
  helpers; a default `go fix` applies Tier 2 `hostport` hunks; `unsafefuncs`
  targets `unsafe.Add`; `go fix` `omitzero` only drops `omitempty`;
  `errors.Is` over `==` is a finding, not free; gopls CLI commands need `-w`
  and `#start-#end` spans; the eg template imports what it uses; `WriteTo`
  keeps `(int64, error)`; old-style doc headings still render as headings;
  a library embedding into a string needs `import _ "embed"`; cgroup-aware
  `GOMAXPROCS` needs a 1.25+ directive; function-type inference in
  composite-literal elements is ungated like conversions; troubleshooting
  commands anchor `-run`, loop `-shuffle` across invocations, skip unbuildable
  bisect steps with exit 125, and check vendor drift without writing `go.mod`.
- Ownership: go-defensive is the single owner of panic versus error (input and
  environment errors never cross a package boundary as a panic; programming
  errors may) and holds the `os.Root` and `crypto/rand` forms go-security
  carried; go-logging carries the `slog.LogValuer` redaction form and
  `slog.DiscardHandler` that other skills route to; go-functions owns
  signature wrapping and value-versus-pointer parameters; go-code routes JSON
  to go-http; request decoding stays in the handler, not a one-call-site
  helper under Declaration Budget rule 4; go-naming settles the `_` global
  prefix and plural layer package names. `docs/RULE_OWNERSHIP.md` records each.
- Scripts: `verify-refactor.sh` 1.3.0 counts pending modernizations (it
  reported `"n/a"` exactly when some existed) and `loc-diff` exits 2 on a path
  other than the recorded baseline's; `check-errors.sh` 1.4.0 pairs a log with
  a return only in the same statement list; `check-interface-compliance.sh`
  1.3.0 reports go-interfaces' own Bad case (`returned_by`), treats
  composite-literal elements and sends as conversions, and exits 2 on a build
  failure; `check-naming.sh` 2.1.0 and `check-docs.sh` 1.3.0 skip what `./...`
  skips and report an unparsable file as `parse_error` with exit 2;
  `get-prefix` flags only parameterless `Get` methods; check-docs skips revive
  `exported`'s method set; `bench-compare.sh` 1.3.0 applies `--limit` to text
  output. `docs/SCRIPT_JSON_CONTRACTS.md` documents each shape.
- `TestIdiomCardDatesEachSymbol` requires every symbol a `(Go 1.NN)` marker
  dates in a CURRENT-GO.md cell to have arrived in that release (`;` separates
  releases), since the card withholds a row newer than the directive; the api
  index now covers `go1.txt` and resolves `t.`/`b.` methods through `testing`.

## [1.25.0] - 2026-09-28

- The routing gate holds the first `.go` edit even when no router is loaded
  and names the entry router: the one the prompt hook picked, else
  `go-code`. The initial load no longer rests on the model's own decision.
- A reminder no longer counts as a load: `loaded` records only successful
  loads, `reminded` only what the gate has named, and a retry without the
  loads is blocked again. So that an unavailable skill cannot cause endless
  retries, every block names the `Read <plugin>/skills/<name>/SKILL.md`
  fallback (Claude Code rejects an unknown Skill name before any hook
  fires), a skill missing from the plugin copy is reported instead of
  required, and a third retry of the same edit with nothing loaded in
  between stops the session with the reason (`continue: false`).
  `GOLANG_SKILLS_ROUTING_GATE=off` switches the gate off.
- A prompt that names a router (`use go-code`, `$go-code-refactor`,
  `/opsx:apply add-auth /go-code`) now selects it and gets the note, where it
  used to silence the note; a skill path such as `skills/go-code/SKILL.md`
  is not a mention. Russian work verbs and code nouns (`почини`,
  `обработчик`, `функция`) join the Ukrainian ones.
- Hook notes and gate messages name skills the way the plugin registers them,
  `golang-skills:go-code`; without `CLAUDE_PLUGIN_ROOT` they stay bare. The
  `name` field in every `SKILL.md` is unchanged.
- [`docs/PROJECT_INSTRUCTIONS.md`](docs/PROJECT_INSTRUCTIONS.md) is a short
  template for a work project's `CLAUDE.md` or `AGENTS.md`: router,
  `go-style-core` and `CURRENT-GO.md`, then only the owners the task needs,
  with what the hooks add in Claude Code and what clients without them rely on.
  Opus 5.5 low smoke sessions (implement `feed` n=1, `fetch` n=8) loaded the
  router, `go-style-core`, and the card before the first applied edit in 9/9,
  with one to four gate blocks each for an owner loaded late; the no-router
  block and the stop never fired. No reference-vs-baseline run measures the
  routing change.
- The first gate block of a session names the gopls route for the file being
  edited: `go_workspace` once and `go_file_context` when those tools are in the
  list, else `command -v gopls` and the CLI. The gate never blocks on gopls,
  since a hook cannot see whether MCP is in this chat. Opus 5.5 low, implement
  `fetch`, `-gopls mcp`, n=3 each: `go_workspace` and `go_file_context` before
  the first applied edit in 3/3 sessions against 0/3 (the reference called only
  `go_diagnostics`), $0.646 against $0.618 a session. Golden passed 0/3
  against 2/3, every failure the fixture's empty `resp.Status` (3/5 without
  the line); raw reports are kept outside the repository.
- `go-code`'s navigation section keeps the policy (which route, when to call
  each MCP tool, literal search and fallback) and drops the gopls mechanics
  that `go-code-refactor/references/GOPLS.md` owns: the CLI command list, the
  rename preview, and the `go_rename_symbol` step. GOPLS.md gains the
  `gopls rename -d` preview, the one line it did not already carry. A Sonnet
  5.5 low refactor A/B (`-gopls mcp`, 4 fixtures, n=2 each) showed no change,
  8/8 golden in both arms and $0.190 against $0.188 a session, but no session
  loaded `go-code` or read GOPLS.md, so it does not exercise the edit.
- `abrun -gopls mcp|cli` gives each claude session a gopls route: the gopls MCP
  server from abrun's own `--mcp-config` (with `--strict-mcp-config`), or Bash
  allowed for `gopls` alone. Without it a session has no shell and no MCP
  server, so `navigation: grep-only` is the only honest report. Each result
  records the route and its `gopls_calls`.

## [1.24.2] - 2026-09-27

- Go navigation checks whether gopls MCP tools are present in the current chat,
  gives a concrete LSP/CLI fallback, and reports the route used. Text search
  no longer stands in for semantic references, callers, implementations, or
  renames when gopls is unavailable.
- The READMEs document installing the skills with bun: `bunx skills add
  h0rn3t/golang-skills --all`, or a one-time `bun add -g skills` and then
  `skills add`. Updating is `bunx skills update` with the same scope flags as
  the npx route.
- The READMEs document installing into Codex, GitHub Copilot, and Cursor with
  the same CLI: `bunx skills add h0rn3t/golang-skills --all -a codex -a
  github-copilot -a cursor -g`, with the `--agent` name and global path for
  each. The Updating section covers all three instead of Codex alone, and its
  examples use `bunx` too. Both README.md and README.uk.md.

## [1.24.1] - 2026-09-27

- Go navigation now starts with available gopls MCP tools for unknown symbols,
  file context, package APIs, and change impact. The prompt hook also gives
  read-only Go questions a once-per-agent navigation hint; `rg` remains the
  direct route for literal text. gopls diagnostics run after coherent edit
  batches, and the reference documents MCP limits and call examples.

- Copy-depth guidance now distinguishes a bug fix that satisfies an existing
  ownership contract from a style-only change, and conditions `Clone`
  modernization on preserving observable aliasing.

## [1.24.0] - 2026-09-27

- Go navigation now uses `rg` for cheap textual discovery, available gopls
  MCP, LSP, or CLI tools for semantic relationships, and targeted file reads
  for context. The `go-gopls-first.sh` hook and its test were removed because
  they blocked `rg` discovery before gopls navigation.

- The Agent Skills frontmatter check moved from `npx agentskills-validate@1.0.1`
  into the Go suite: `agentSkillsSpecErrors` in `evals/eval_test.go` ports
  its checks (allowed fields, name shape, length, and directory match,
  description and compatibility length) and runs from `TestStructure` on
  every skill. It parses no YAML, so it accepts only this repository's shape,
  one plain scalar per line, and rejects a value YAML would misread: a leading
  indicator, `: `, ` #`, or a bare number or keyword. `TestAgentSkillsSpecErrors`
  pins one case per check. The validate job no longer sets up Node.js; the
  opt-in `evals` job still does, to install Claude Code.

- `go-code-refactor/references/GOPLS.md` now covers navigation, not only
  rename and extract: a question-to-tool table for the `LSP` tool and the
  gopls MCP server (references, callers, implementations, declarations,
  hover, file outline, diagnostics), how to tell which route is wired, and
  that the routes stack rather than compete. `go-troubleshooting` (callers of
  the diverging function), `go-code-review` (callers outside the diff), and
  `go-interfaces` (implementations before a method-set change) route to it in
  one line each. A gotcha records that the MCP server roots at its start
  directory, so a repository with `go.mod` in a subdirectory gets "not a Go
  workspace" and falls back to the `LSP` tool. The READMEs gain a gopls section: the binary, the
  `gopls-lsp@claude-plugins-official` plugin, and the MCP server for Claude
  Code and Codex; golang-skills declares no dependency on any of them. The
  wording is unmeasured: abrun runs with `--restricted` and without the
  `LSP` tool, so no arm can call gopls yet.

## [1.23.0] - 2026-09-27

- `go-code` ports ponytail's intensity levels. `/go-code lite <task>` or
  `lite mode` names the lazier rung in a `lazier:` line and builds the shape
  the request suggests; `/go-code ultra <task>` skips every part the request
  does not state and questions stated ones a higher rung covers
  (`Need <X>? <Y> covers it.`). No level word means `full`, the current
  behavior. No level touches the gate, the Contract Table, explicit
  requirements, or the never-cut list, and a behavior-preserving refactor
  always runs at `full`. The level holds for the rest of the session.
  `TestRuleOwnershipMap` pins `## Intensity` to `go-code`. The wording is
  unmeasured.
- New `hooks/go-restraint-ladder.sh`, wired like ponytail's ruleset: on
  `SessionStart` (startup, resume, clear, compact) and `SubagentStart` in a
  directory holding Go it prints the restraint ladder, read at run time from
  `OVER-ENGINEERING.md`, and the session's level row from `go-code`; on
  `UserPromptSubmit` a level word records the level for the session.
  `GOLANG_SKILLS_LADDER=lite|full|ultra` sets the starting level, `off` turns
  the hook off. `TestLadderHook` drives it. About 4 KB of context per session
  start and per subagent.

## [1.22.4] - 2026-09-26

- `go-code` finds references semantically before changing a used symbol —
  gopls MCP or the Claude Code `LSP` tool when either is already wired, grep
  otherwise — and routes to `go-code-refactor`'s `GOPLS.md`, whose ownership
  row now covers reference lookup. gopls diagnostics do not replace the gate.
- `GOPLS.md`: the `LSP` tool route no longer claims a `rename` operation or
  needs `ENABLE_LSP_TOOL=1`; rename goes through `go_rename_symbol` or the CLI.

## [1.22.3] - 2026-09-25

- `README.md` and `README.uk.md` gain an "Updating" section: the Claude Code
  plugin update commands, `npx skills update -g` for Codex, and a manual
  replace-not-overwrite refresh.
- **Behavior change for copies of `skills/go-linting/assets/golangci.yml`:**
  the edit hook lints with this file when a repository has none, so a finding
  on an idiom the skills teach became code the skills call slop. Fewer
  findings now, one linter per line (restore the old file from `v1.22.2`):
  - `revive` `exported` no longer reports under `internal/` or `cmd/`; code
    nothing imports needs no `// NewItem creates a new Item.`
  - `prealloc` is removed: it reported every `var out []T` filled by
    `append`, and its fix turns a v1 JSON `null` into `[]`.
  - `perfsprint` sets `string-format: false` and `strconcat: false`;
    `fmt.Sprintf("project/%s", p)` is no longer reported.
  - `errcheck` excludes `(*database/sql.Rows).Close`,
    `(*database/sql.Tx).Rollback`, and `(io.ReadCloser).Close`, the deferred
    closes in the go-database and go-http examples; `Close` on a written file
    still reports.
  - `gocyclo` reports from 30 instead of 15, above a flat chain of error
    checks.
  - `gosec` excludes G304, which fired on every `os.ReadFile(path)`; client
    paths are go-security's `os.Root` rule.
  - `revive` gains `var-naming`, `receiver-naming`, and `error-strings`, so
    `userId` is reported again (the explicit rule list had turned revive's
    defaults off).
- `check-docs.sh` 1.2.0 skips `package main`, methods of unexported types, and
  `Error`, `String`, `Unwrap`, `ServeHTTP`, and the JSON/text marshalers, as
  `revive` does. JSON shape and exit codes are unchanged.
- `check-interface-compliance.sh` 1.2.0 does not count an interface that a
  value is already assigned, returned, passed, or converted to, and its text
  output asks whether a consumer needs the interface instead of suggesting
  `var _ I = (*T)(nil)`. JSON keys and exit codes are unchanged.
- `bench-compare.sh` defaults to `--count 10`, the count go-performance asks
  for.
- Factual corrections checked against go1.27.1 and golangci-lint 2.13.2:
  go-generics says the compiler gates generic methods by the `go` directive
  (self-referential constraints and conversion inference stay ungated);
  `crypto/rand.Read` is not error-checked; `errors.Is(err, fs.ErrNotExist)`
  replaces `os.IsNotExist`; `go vet` finds printf wrappers without the `f`
  suffix and `-printf.funcs` checks only names ending in `f`; `errcheck` does
  not report `_ =`; the go-linting `nolint` example is one nolintlint accepts;
  a recovering middleware logs `debug.Stack()`, not `%+v`; `*Context` calls
  add no request fields under `JSONHandler`; the TLS 1.3 `MinVersion` example
  is marked as the TLS 1.3-only case; `encoding/xml` expands no DTD entities;
  the go-testing Resource Routing lines name the files that hold each topic;
  `CATALOG.md` links the duplication fold to its real owner.
- `TestBundledLintConfig` runs the bundled config over `evals/fixtures/lint`
  and pins which findings it reports and which it does not.
- Positive examples follow the pack's own rules, since a model copies the
  code rather than the caveat beside it. `TestPositiveExamplesCarryNoSlop`
  fails on a section banner, a `// go-<skill>:` tag, or a `failed to` /
  `could not` / `couldn't` error text in any Go block not marked Bad,
  Before, or fragment. Rewritten:
  - `WEB-SERVER.md`: one `package main` with `run()`, a concrete store, the
    handler at its registration; no banners, rule tags, one-implementation
    interface, or no-op `CrossOriginProtection` on a GET-only server.
  - go-http: the default routing block has no capture-free closure; the
    `HEAD` 405 contract is a package function in its own block; the create
    handler maps errors inline and decodes into `var req struct`.
  - `PLAYBOOK.md` §2 extracts one step, decoding, and says why.
  - go-error-handling: `<operation> <key>: %w` texts; `%v` only for the
    named opaque case; a flat `switch` in `ERROR-FLOW.md`; `case err != nil`.
  - go-logging: event logs instead of narration; a local `LevelVar` in
    `run()` instead of `init`; `type loggerKey struct{}`; no SQL arguments
    in a debug log.
  - go-defensive: `IsExpired(now, expiry)` instead of a `Checker` with an
    injected clock; no generic `Must[T]`; `rand.Text()` inline; one recover
    example.
  - go-concurrency: errgroup with `SetLimit` and one `return g.Wait()`; no
    `processInBackground`, no channel semaphore, no narrating comments.
  - go-testing: the table-test template and `gen-table-test.sh` carry no
    `TODO` or commented-out code; failure messages name the call and input.
  - go-packages: subcommands as `run(args) error` with
    `flag.ContinueOnError`, a checked `Parse`, and a usage error on no input.
  - go-database: `withTx` rolls back once through its `defer`; the lock
    query needs no `min`/`max`; `db.Close` is not discarded.
  - go-security: SSRF puts the hostname allowlist first and checks arbitrary
    destinations in `net.Dialer.Control` on the dialed address.
  - go-resilience: the backoff shift is capped, so a long budget cannot
    overflow to a negative wait.
  - Smaller fixes in go-documentation, go-interfaces, go-functions,
    go-naming, go-style-core, go-context, and go-performance.
- `abrun` records readability, which the counts could not see on a model
  whose golden tests saturate: `max_func_lines`, `p90_func_lines`,
  `max_nesting`, and three slop proxies — `echo_docs` (a doc comment whose
  first sentence only restates the name), `one_call_helpers` (an unexported
  function of at most three statements used once), and `log_and_return`.
  Each run also keeps its production `source`. The fields are new keys; a
  report written before them loads, and its summary prints a dash instead of
  a zero.
- `abrun -judge` asks a blind pairwise judge (`-judge-model`, default
  `claude-fable-5-1`) which of two arms' diffs reads better
  (`-judge-pair`, default `reference,baseline`). Each pair is judged in both
  orders; a preference counts only when both agree, the rest are ties with a
  positional-disagreement count, and a failed call is `skipped (reason)`.
- `abrun -runner opencode` accepts `-effort`, passed as `--variant` after
  checking that the model declares that variant (opencode accepts an unknown
  one silently); arm homes get the operator's model catalog, so a model newer
  than the binary's bundled catalog resolves; a failed session reports the
  transcript's error event instead of a bare `exit status 1`.

## [1.22.2] - 2026-09-24

- `evalrun`'s quality judge returns its verdict through `claude -p
  --json-schema` and reads `structured_output`; the "JSON only" prompt line
  and the brace-slicing `extractJSON` are gone.
- `go-code-review` drops the "fast pass, then deep pass" Depth note; the
  Review Procedure's risk and section order is the one reading order.
- `OVER-ENGINEERING.md` no longer caps a new-code report's omission notes at
  three lines; report length follows `go-style-core` "How Much To Say".
- `ARCHITECTURE.md` and `ARCHITECTURE-CHECKS.md` drop revision-handoff and
  skill-evaluation wording; the section is "Report contract", and its table
  states the required behavior per situation.
- `TABLE-DRIVEN-TESTS.md` removes `tt := tt` only under a `go` directive of
  1.22 or later and runs `go fix -forvar` on the packages in scope, matching
  `BEHAVIOR-TRAPS.md` and the gate's scope rule.

## [1.22.1] - 2026-09-23

- `go-code` now uses a reader pass after its delete pass, permits direct
  returns, and selects standard-library collection operations only when they
  clarify the call site and preserve ordering, ownership, and empty results.
  `go-code-refactor` applies the same reader-path check alongside LOC; the
  new-code examples show a useful one-use name and a justified one-call helper.
- `go-code`'s Plain Code and Delete Pass no longer cap body comments at one
  per overridden default. A comment may give a constraint, an overridden
  default, or the reason behind a choice; narration of the next line is still
  deleted.
- `go-code`'s `NEW-CODE-EXAMPLES.md` sets `largest` and `doc.Largest` on two
  lines instead of one parallel assignment of two unrelated facts.
- `go-code`'s Declaration Budget gains a fourth rule: a step at another level
  of abstraction than its caller (request decoding beside the business
  decision) may be extracted with one call site; a helper that only restates
  two or three lines stays inline. `go-code-refactor` cites the four rules,
  which also settles its conflict with `PLAYBOOK.md` §2.
- `go-code`'s Plain Code names an intermediate value when its expression
  nests deeper than one call or the name says what the expression does not,
  and allows a comment giving the business or historical reason for a choice.
  The Delete Pass no longer removes blank lines inside a function, and keeps
  a single-use name that explains.

## [1.22.0] - 2026-09-23

- Removed archived model-run reports, generated traces, and obsolete
  maintenance notes from the repository. Structural tests and golden fixtures
  remain under `evals/`; model-run output is local scratch data.
- Corrected examples that contradicted their own skill. `go-documentation`'s
  `doc-template.go` no longer documents a sentinel it never returns, a no-op
  `Close`, an unused constant, or concurrency safety it lacks.
  `go-http`'s `WEB-SERVER.md` no longer returns a one-implementation interface
  from its constructor, drops the doc line about a `Shutdown` method that does
  not exist, and discards the response write with its reason as
  `go-http/SKILL.md` requires. `go-error-handling`'s `ERROR-TYPES.md` drops the
  `switch err { case ErrDuplicate: }` form marked Good. `go-naming`'s
  `REPETITION.md` wraps with `%w` without a `failed to` prefix.
  `go-generics`'s `CONSTRAINTS.md` no longer shows `slices.Contains` or a
  single-interface type parameter as Good. `go-data-structures`'s `SLICES.md`
  uses `slices.Clone` and `bytes.Clone`. `go-testing`'s `INTEGRATION.md` shows
  `TestMain` returning rather than a `runMain` exit-code helper.
- The dependency ladder is stated one way: `go-database` and
  `OVER-ENGINEERING.md` now match the three rungs `go-packages` owns.
- `check-errors.sh` 1.3.0 reports log-and-return when the logger is a struct
  field (`s.logger.Error`) and when the error is returned wrapped
  (`return fmt.Errorf("...: %w", err)`); before, only `return err` after a
  `log`, `logger`, or `slog` call counted.
- The bundled `golangci.yml` enables `iface` (the `opaque` check only),
  `nilnil`, `unparam`, and `revive`'s `early-return`, `indent-error-flow`, and
  `superfluous-else`, each enforcing a rule a skill already states. On a
  deliberately over-built sample file the config reports 5 findings where it
  reported 2; on five existing codebases (this repository's `evals/`, `fiber`,
  `excelize`, two MCP servers) it adds 0 to 4.4% to the findings. `revive`'s
  `unused-parameter` and `iface`'s `unused` and `identical` were measured and
  left off as noise. `abrun`'s lint counts from before this change are not
  comparable with counts after it.

## [1.21.2] - 2026-09-19

- Current plugin release with 24 Go 1.27 skills, routing hooks, the shared
  verification gate, and the structural evaluation suite.
