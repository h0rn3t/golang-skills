#!/usr/bin/env bash
# PostToolUse hook: after Claude edits a .go file, run gofmt, go vet,
# go fix -diff, the package's own tests, and golangci-lint on its package and
# hand findings and explicit check receipts back. Exit 2 makes stderr visible
# to Claude; exit 0 emits PostToolUse additionalContext. Never blocks and never applies
# go fix: the rewrite is reported, not written.
#
# The tests and the linter are here because a session whose tool set has no
# shell never runs the verification gate itself: on 2026-09-12 every skilled
# Sonnet 5 `gateway` session left `w.Write` unchecked and one `feed` session
# in five shipped a `null` its own contract test would have caught, had
# anything run it. The hook is the host's process, so it runs either way.
#
#   go fix     -diff on the package; hunks in the edited file are printed and
#              the rest of the package is one count.
#   go test    -short -count=1 on the package, only when it type-checks and
#              has test files. GOLANG_SKILLS_EDIT_TESTS=off disables it for a
#              package whose tests need a service the hook cannot start;
#              GOLANG_SKILLS_EDIT_TEST_TIMEOUT sets its -timeout in seconds
#              (default 50). A timeout prints the running tests, not the
#              goroutine dump.
#   lint       golangci-lint on the package with the repository's own
#              configuration when one is found, the bundled
#              skills/go-linting/assets/golangci.yml otherwise. Findings in
#              the edited file are printed; the rest of the package is one
#              count, so a repository's older debt cannot flood the session.
#              In a git checkout with a HEAD only issues new since HEAD count:
#              on 2026-09-30 one edit of a large test file printed 40 lines of
#              findings older than the session, on every edit.
#              GOLANG_SKILLS_EDIT_LINT=off disables it.
#   bounds     skills/go-security/scripts/check-bounds.sh on the edited file
#              (not a _test.go): io.ReadAll of a response body or a
#              decompressed stream, a csv or excelize read of the whole file,
#              an errgroup without SetLimit in a loop, a goroutine per
#              request, make sized by an unchecked strconv result. Syntax
#              only, so it runs without a module, as gofmt does.
#              GOLANG_SKILLS_EDIT_BOUNDS=off disables it.
#   complexity functions in the edited file that the work since HEAD pushed
#              past cyclomatic 10, or grew while past it (the baseline is the
#              package at HEAD; a return-only `if err != nil` is not counted;
#              test files and testdata/ are skipped), as a note: agents
#              that extend their own code over many steps pile branches into
#              one function (SlopCodeBench, arXiv 2603.24755: erosion rose in
#              77% of agent runs against 53% of human repositories).
#              GOLANG_SKILLS_EDIT_COMPLEXITY sets the limit, or off.
set -u

input="$(cat)"

# tool_input.file_path, parsed as JSON by the helper, so an escaped quote or
# a "file_path" string inside the edited content cannot redirect the hook.
# Without the helper (no Go) fall back to the regex extraction.
# shellcheck source=go-hook-helper.sh
source "$(dirname "${BASH_SOURCE[0]}")/go-hook-helper.sh"
helper="$(hook_helper)" || helper=""
export GOLANG_SKILLS_HOOK_ROOT="${CLAUDE_PLUGIN_ROOT:-$(cd "$(dirname "$0")/.." && pwd)}"
file=""
if [[ -n "$helper" ]]; then
    file="$(printf '%s' "$input" | "$helper" edit-file 2>/dev/null)" || file=""
else
    file="$(printf '%s' "$input" | sed -n 's/.*"file_path"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)"
fi

case "$file" in
    *.go) ;;
    *) exit 0 ;;
esac
[[ -f "$file" ]] || exit 0
case "$file" in /*) ;; *) file="$PWD/$file" ;; esac
dir="$(dirname "$file")"
pkg="./$(basename "$dir")"
findings=""
notes=""
export GOLANG_SKILLS_HOOK_DEADLINE="$(( $(date +%s) + 135 ))"
receipt_dir=""
if [[ -n "$helper" && "${GOLANG_SKILLS_PATCH_FILE_ONLY:-}" != 1 ]]; then
    receipt_base="${CLAUDE_PLUGIN_DATA:-${TMPDIR:-/tmp}/golang-skills-hooks}/checks"
    if mkdir -p "$receipt_base"; then
        receipt_dir="$(mktemp -d "$receipt_base/run.XXXXXX")" || receipt_dir=""
        if [[ -n "$receipt_dir" ]]; then
            # The verification state is per agent: session, plus "/<agent_id>" in a
            # subagent, as go-verification-routing.sh keys it.
            session="$(printf '%s' "$input" | "$helper" session-key)"
            "$helper" receipt begin "$receipt_dir" "$file" "$session" "$(dirname "$receipt_base")" || receipt_dir=""
        fi
    fi
fi
config=""
check_reason=""
filter="all"
skip_reason="no module"
# run_check <check> <limit seconds, 0 for none> <command...> — the receipt
# runner kills the check's process group at the limit; timeout(1) is GNU
# coreutils, which stock macOS lacks, so it is used only without the runner.
run_check() {
    local check="$1" limit="$2"
    shift 2
    if [[ -n "$receipt_dir" ]]; then
        GOLANG_SKILLS_CHECK_LIMIT="$limit" "$helper" receipt run "$receipt_dir" "$check" "$file" "$config" "$filter" run "$check_reason" "$@"
    elif [[ "$limit" -gt 0 ]] && command -v timeout >/dev/null 2>&1; then
        (cd -P "$dir" && timeout "$limit" "$@")
    else
        (cd -P "$dir" && "$@")
    fi
}
skip_check() {
    [[ -n "$receipt_dir" ]] || return 0
    "$helper" receipt run "$receipt_dir" "$1" "$file" "$config" "$filter" "$2" "$3" "${@:4}" >/dev/null
}
has_module() {
    if [[ -n "$receipt_dir" ]]; then
        "$helper" receipt module "$dir" >/dev/null 2>&1
    else
        (cd "$dir" && go list -m >/dev/null 2>&1)
    fi
}

# section <heading> <text> — the heading, the first 40 lines of text, and a
# count of what was cut, so a long diff cannot flood the transcript.
section() {
    local total
    total="$(printf '%s\n' "$2" | wc -l | tr -d ' ')"
    printf '%s\n' "$1"
    printf '%s\n' "$2" | head -n 40
    if [[ "$total" -gt 40 ]]; then
        printf '... %d more lines; run the command above for the full output\n' "$((total - 40))"
    fi
}

fmt_status=0
unformatted="$(run_check gofmt 0 gofmt -l "$file" 2>&1)" || fmt_status=$?
if [[ "$fmt_status" -ne 0 ]]; then
    findings+="$(section "gofmt: failed (exit $fmt_status):" "$unformatted")"$'\n'
elif [[ -n "$unformatted" ]]; then
    findings+="gofmt: $file is not gofmt-formatted (run gofmt -w)"$'\n'
fi

# The bounds receipt's config is the script: an edit of its rules makes the
# receipt stale. Exit 2 (a parse, usage, or build error) is a note: gofmt
# already reports a file that does not parse.
bounds_script="$GOLANG_SKILLS_HOOK_ROOT/skills/go-security/scripts/check-bounds.sh"
if [[ "$file" == *_test.go ]]; then
    skip_check bounds skipped "test file" bash "$bounds_script" "$file"
elif [[ "${GOLANG_SKILLS_EDIT_BOUNDS:-on}" == "off" ]]; then
    skip_check bounds skipped "disabled by GOLANG_SKILLS_EDIT_BOUNDS" bash "$bounds_script" "$file"
else
    bounds_status=0
    bounds_out="$(config="$bounds_script"; run_check bounds 30 bash "$bounds_script" "$file" 2>&1)" || bounds_status=$?
    if [[ "$bounds_status" -eq 1 ]]; then
        findings+="$(section "check-bounds $file:" "$bounds_out")"$'\n'
    elif [[ "$bounds_status" -ne 0 ]]; then
        notes+="$(section "check-bounds unavailable (exit $bounds_status):" "$bounds_out")"$'\n'
    fi
fi

# go vet and go fix need a module; receipts distinguish skips from success.
if [[ "${GOLANG_SKILLS_PATCH_FILE_ONLY:-}" == 1 ]]; then
    : # The final file in this package runs package checks.
elif has_module; then
    if ! vet_out="$(run_check vet 0 go vet . 2>&1)"; then
        findings+="$(section "go vet $pkg:" "$vet_out")"$'\n'
    fi
    # A package that does not type-check makes go fix restate vet's "vet: ..."
    # lines as "fix: ..."; skip it then. Otherwise judge go fix by what it
    # prints, not by its exit code: a pending rewrite may come back with 0 or 1.
    # Report only; -diff never writes.
    if ! printf '%s\n' "$vet_out" | grep -q '^vet: '; then
        fix_status=0
        fix_out="$(run_check fix 0 go fix -diff . 2>&1)" || fix_status=$?
        # Fixes from two analyzers that overlap print no hunk at all: -diff
        # exits 1 with only this line, and go1.27.1's plain go fix then reports
        # them applied without writing a file.
        fix_skipped="$(printf '%s\n' "$fix_out" | grep -m1 -E '^fix: [0-9]+ of [0-9]+ fixes skipped' || true)"
        if [[ -n "$fix_skipped" ]]; then
            findings+="go fix -diff $pkg: $fix_skipped; overlapping analyzers' hunks are not printed, and go fix may report them applied without writing. Preview one analyzer at a time (go fix -diff -<name> .; go tool fix help lists them)."$'\n'
        fi
        if [[ -n "$fix_out" ]] && printf '%s\n' "$fix_out" | grep -q '^--- '; then
            # Hunks are grouped under "--- <abs path> (old)"; match the path as
            # given and as the directory resolves (a symlinked TMPDIR).
            real="$(cd "$dir" && pwd -P)/$(basename "$file")"
            mine_fix="$(printf '%s\n' "$fix_out" | awk -v a="$file" -v b="$real" '/^--- /{cur=$2} cur==a || cur==b')"
            other_hunks="$(printf '%s\n' "$fix_out" | awk -v a="$file" -v b="$real" '/^--- /{cur=$2} cur!=a && cur!=b && /^@@ /{n++} END{print n+0}')"
            if [[ -n "$mine_fix" ]]; then
                findings+="$(section "go fix -diff $pkg:" "$mine_fix")"$'\n'
            fi
            if [[ "$other_hunks" -gt 0 ]]; then
                notes+="go fix -diff $pkg: $other_hunks hunk(s) in other files of the package; run go fix -diff . to list them"$'\n'
            fi
        elif [[ -n "$fix_out" && -z "$fix_skipped" ]]; then
            findings+="$(section "go fix -diff $pkg:" "$fix_out")"$'\n'
        elif [[ "$fix_status" -ne 0 && -z "$fix_skipped" ]]; then
            findings+="go fix -diff $pkg: failed (exit $fix_status)"$'\n'
        fi

        # The package type-checked, so its tests and the linter can run too.
        # Both are capped (run_check): a hook that outlives the host's timeout
        # reports nothing at all.
        if [[ "${GOLANG_SKILLS_EDIT_TESTS:-on}" != "off" ]] && compgen -G "$dir/*_test.go" >/dev/null; then
            tt="${GOLANG_SKILLS_EDIT_TEST_TIMEOUT:-50}"
            [[ "$tt" =~ ^[0-9]+$ ]] || tt=50
            # Under the receipt runner the tests run with -json: it prints them
            # back as text and records "skipped" when exit 0 ran no test.
            test_json=()
            [[ -n "$receipt_dir" ]] && test_json=(-json)
            if ! test_out="$(run_check test "$((tt + 10))" go test -short -count=1 "${test_json[@]+"${test_json[@]}"}" -timeout "${tt}s" . 2>&1)"; then
                if printf '%s\n' "$test_out" | grep -q '^panic: test timed out after'; then
                    test_out="$(printf '%s\n' "$test_out" | awk '/^panic: test timed out after/{p=1} p && /^goroutine /{exit} p && NF')"
                    test_out+=$'\n'"(goroutine dump cut: the package's tests outlast the hook's ${tt}s; run go test yourself, or set GOLANG_SKILLS_EDIT_TESTS=off)"
                fi
                findings+="$(section "go test $pkg:" "$test_out")"$'\n'
            fi
        elif [[ "${GOLANG_SKILLS_EDIT_TESTS:-on}" == "off" ]]; then
            skip_check test skipped "disabled by GOLANG_SKILLS_EDIT_TESTS" go test -short -count=1 .
        else
            skip_check test skipped "no test files" go test -short -count=1 .
        fi
        if [[ "${GOLANG_SKILLS_EDIT_LINT:-on}" != "off" ]] && command -v golangci-lint >/dev/null 2>&1; then
            # --allow-parallel-runners: two sessions editing at once must not
            # fail each other's run on golangci-lint's global lock.
            lint_args=(run --allow-parallel-runners --path-mode=abs --output.text.print-issued-lines=false --show-stats=false)
            if (cd "$dir" && git rev-parse --verify -q HEAD >/dev/null 2>&1); then
                lint_args+=(--new-from-rev=HEAD)
                filter="new-since-HEAD"
            fi
            lint_args+=(.)
            # Pick the config in the logical directory before cd -P. `config path`
            # prints the path to stderr, relative to the physical cwd; pin it
            # explicitly so a search from the physical directory cannot pick
            # another configuration.
            bundled="$GOLANG_SKILLS_HOOK_ROOT/skills/go-linting/assets/golangci.yml"
            lint_config_status=0
            if [[ -n "$receipt_dir" ]]; then
                repo_config="$("$helper" receipt config "$dir" 2>&1)" || lint_config_status=$?
            else
                repo_config="$(cd "$dir" && golangci-lint config path 2>&1)" || lint_config_status=$?
            fi
            if [[ "$lint_config_status" -eq 0 ]]; then
                case "$repo_config" in
                    /*) ;;
                    *) repo_config="$(cd "$dir" && pwd -P)/$repo_config" ;;
                esac
                # A config that declares custom linters makes golangci-lint
                # load plugin code from the repository; the hook runs unasked,
                # so it lints with the bundled baseline instead. The receipt
                # keeps the repository's config: a run under other rules earns
                # no hook credit, and an edit of that config invalidates it.
                lint_config="$repo_config"
                if grep -Eq '^[[:space:]]*"?custom"?[[:space:]]*[:=]|^[[:space:]]*\[linters\.settings\.custom' "$repo_config" 2>/dev/null; then
                    lint_config="$bundled"
                    check_reason="the repository config declares custom linters, which the hook does not load; linted with the bundled baseline, so no hook credit"
                    [[ -f "$bundled" ]] || lint_config_status=2 repo_config="bundled config missing: $bundled"
                fi
                lint_args+=(--config "$lint_config")
                config="$repo_config"
            elif [[ "$lint_config_status" -eq 1 ]] || { [[ "$lint_config_status" -eq 6 ]] && [[ "$repo_config" == *"No config file detected"* ]]; }; then
                [[ -f "$bundled" ]] && lint_args+=(--config "$bundled")
                [[ -f "$bundled" ]] && config="$bundled"
                lint_config_status=0
            fi
            # A logical PWD through a symlink does not match the physical paths
            # in findings: --new-from-rev=HEAD would then filter out new defects too.
            real="$(cd "$dir" && pwd -P)/$(basename "$file")"
            lint_status=0
            if [[ "$lint_config_status" -gt 1 ]]; then
                skip_check lint unavailable "lint config discovery failed (exit $lint_config_status)" golangci-lint "${lint_args[@]}"
                lint_status="$lint_config_status"
                lint_out="$repo_config"
            else
                lint_out="$(run_check lint 60 golangci-lint "${lint_args[@]}" 2>&1)" || lint_status=$?
            fi
            if [[ -n "$lint_out" || "$lint_status" -ne 0 ]]; then
                # Keep the findings' scope for both spellings of the file path;
                # diagnostics of a failed run are not a finding in another file.
                # A finding has a column unless its linter reports whole lines
                # (revive's line-length-limit); receipt.go and usage.go in
                # hooks/helper match the same shape.
                lint_issue='^/.*:[0-9]+(:[0-9]+)?: '
                issues="$(printf '%s\n' "$lint_out" | grep -E "$lint_issue" || true)"
                paths=("$file:" "$real:")
                while IFS= read -r name; do
                    [[ -z "$name" ]] || paths+=("$name")
                done <<< "${GOLANG_SKILLS_PATCH_FILES:-}"
                patterns="$(printf '%s\n' "${paths[@]}")"
                mine="$(printf '%s\n' "$issues" | grep -F -e "$patterns" || true)"
                others="$(printf '%s\n' "$issues" | grep -E "$lint_issue" | grep -vF -e "$patterns" | wc -l | tr -d ' ')"
                if [[ -n "$mine" ]]; then
                    findings+="$(section "golangci-lint $pkg:" "$mine")"$'\n'
                fi
                if [[ "$others" -gt 0 ]]; then
                    notes+="golangci-lint $pkg: $others finding(s) in other files of the package; run golangci-lint run . to list them"$'\n'
                fi
                lint_diag="$(printf '%s\n' "$lint_out" | grep -vE "$lint_issue" || true)"
                if [[ "$lint_status" -ne 0 ]] && { [[ "$lint_status" -ne 1 ]] || [[ -n "$lint_diag" || -z "$issues" ]]; }; then
                    findings+="$(section "golangci-lint $pkg: failed (exit $lint_status):" "${lint_diag:-golangci-lint did not complete successfully}")"$'\n'
                fi
            fi
        elif [[ "${GOLANG_SKILLS_EDIT_LINT:-on}" == "off" ]]; then
            skip_check lint skipped "disabled by GOLANG_SKILLS_EDIT_LINT" golangci-lint run .
        else
            skip_check lint unavailable "golangci-lint not installed" golangci-lint run .
        fi
    else
        skip_reason="package does not type-check"
    fi
elif ! command -v go >/dev/null 2>&1; then
    skip_reason="Go not installed"
fi

# Advice, not a check: it rides the notes, never a receipt or exit 2. The
# baseline is the package's .go files at HEAD, so a function moved between
# files is not new; outside a git checkout with a HEAD there is no baseline
# and no note. Test files and testdata/ are skipped: replayed over five Go
# repositories, they were 38% of the noted functions.
complexity_limit="${GOLANG_SKILLS_EDIT_COMPLEXITY:-10}"
case "$file" in *_test.go | */testdata/*) complexity_limit=off ;; esac
if [[ -n "$helper" && "$complexity_limit" =~ ^[0-9]+$ ]] && git -C "$dir" rev-parse --verify -q HEAD >/dev/null 2>&1 &&
    base_dir="$(mktemp -d)"; then
    while IFS= read -r -d '' name; do
        [[ "$name" == *.go ]] && git -C "$dir" show "HEAD:./$name" >"$base_dir/$name" 2>/dev/null
    done < <(git -C "$dir" ls-tree -z --name-only HEAD . 2>/dev/null)
    grown="$("$helper" complexity "$complexity_limit" "$file" "$base_dir" 2>/dev/null)" || grown=""
    rm -rf "$base_dir"
    [[ -n "$grown" ]] && notes+="$grown"$'\n'
fi

# For a multi-file OpenCode patch the last file in each package owns
# the package checks and receipts. Keep diagnostics from every file.
if [[ "${GOLANG_SKILLS_PATCH_FILE_ONLY:-}" == 1 ]]; then
    if [[ -n "$findings" ]]; then
        printf '%s' "$findings$notes" >&2
        exit 2
    fi
    printf '%s' "$notes"
    exit 0
fi

if [[ -n "$receipt_dir" ]]; then
    for check in vet fix test lint; do
        if [[ ! -f "$receipt_dir/$check.json" ]]; then
            check_status=skipped
            [[ "$skip_reason" == "Go not installed" ]] && check_status=unavailable
            case "$check" in
                vet) skip_check vet "$check_status" "$skip_reason" go vet . ;;
                fix) skip_check fix "$check_status" "$skip_reason" go fix -diff . ;;
                test) skip_check test "$check_status" "$skip_reason" go test -short -count=1 . ;;
                lint) skip_check lint "$check_status" "$skip_reason" golangci-lint run . ;;
            esac
        fi
    done
    # One usage-log line per run: each check's status and, for a failed lint,
    # the linters that fired.
    hook_usage check "${session:-default}" "$receipt_dir"
else
    findings+="Edit-hook receipts unavailable (the Go helper or writable state is missing); silence cannot count as pass (hook)."$'\n'
fi
if [[ -n "$findings" ]]; then
    if [[ -n "$receipt_dir" ]]; then
        # Exit 2 ignores structured stdout: put the same concrete next step
        # on stderr before findings, including verification for passing checks.
        receipt_context="$("$helper" receipt context "$receipt_dir" 2>&1)" || receipt_context="Edit-hook receipts unavailable; do not credit pass (hook)."
        printf '%s\n' "$receipt_context" >&2
    fi
    printf '%s' "$findings$notes" >&2
    exit 2
fi
# Counts from files the edit did not touch are context, not a finding about
# this edit: they ride the success report instead of an exit 2 the host
# labels a blocking error.
"$helper" receipt report "$receipt_dir" "$notes"
exit 0
