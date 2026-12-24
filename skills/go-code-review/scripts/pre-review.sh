#!/usr/bin/env bash
set -euo pipefail

VERSION="1.3.0"
SCRIPT_NAME="$(basename "$0")"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

usage() {
    cat <<EOF
$SCRIPT_NAME v$VERSION — Run automated pre-review checks on Go code

USAGE
    bash $SCRIPT_NAME [options] [path]

DESCRIPTION
    Runs gofmt, go vet, and golangci-lint against the target path and
    reports any findings. Use before manual code review to catch
    mechanical issues early.

    golangci-lint runs with the project's configuration; without one it
    runs with the go-linting baseline (../../go-linting/assets/golangci.yml
    beside this skill) when that file is installed, and otherwise with
    golangci-lint's own defaults, which leave revive, godot, gosec, and
    modernize off. The output names which of the three ran (config:
    project, baseline, or defaults). Lint paths under the working directory
    are printed relative to it under every configuration.

    With --new-from-rev REV, golangci-lint reports only issues new since the
    git revision REV, and gofmt checks only the .go files under the path that
    changed since REV (untracked files included); go vet still runs on the
    whole path. gofmt reads only the directories of the packages the path
    selects, so testdata/, vendor/, and nested modules are left out. The
    comparison is against the merge base of REV and HEAD, as
    a pull request shows it: what REV gained after the branch point is not
    read as removed by the branch. A REV that is an ancestor of HEAD is its
    own merge base.

    The same diff feeds the bar section: moves that turn a check green
    without fixing the code. It lists a new //nolint, //lint:ignore, or
    #nosec; a new t.Skip or testing.Short() guard; a deleted test file or
    test function; assertion lines removed from a test file that stays; a new
    panic("not implemented") stub; a changed golden file or golangci-lint
    config (the one the run lints with, even outside the path), whose
    direction a diff cannot show; and -race dropped from a
    Makefile, CI, or shell file. Each is a finding a reviewer settles, which
    makes the run exit 1. Without --new-from-rev the section is skipped.

    A missing golangci-lint, or one that exits with an error rather than
    findings (exit code other than 0 or 1), is reported as unavailable (the
    run is then INCOMPLETE, not clean); gofmt and go vet still run. A
    missing one comes with the pinned go install command, which this script
    never runs. Use --strict where the linter is guaranteed (CI) to make
    that an error.

    A go vet that fails for the environment (no go.mod, a module or
    toolchain that cannot load, the network) is reported as unavailable too,
    and --strict makes it an error; a path that matches no package is
    no_go_files. Any other go vet failure, an import cycle included, fails.

    Exits 0 if no check failed, 1 if issues found, 2 on error. The JSON
    result field says pass, fail, or incomplete (a check unavailable).

OPTIONS
    -h, --help       Show this help message
    -v, --version    Show version
    --json           Output results as JSON
    --strict         Fail if golangci-lint is not installed or cannot run
    --force          Accepted and ignored (a missing linter is reported as unavailable by default)
    --limit N        Max items reported per section (0 = unlimited, default: 0)
    --new-from-rev REV
                     Report only lint issues and gofmt files new since REV,
                     and list the bar moves since REV

ARGUMENTS
    path             Package pattern to check (default: ./...); one at most.
                     A directory pattern or an import path of this module.

EXAMPLES
    bash $SCRIPT_NAME
    bash $SCRIPT_NAME ./pkg/...
    bash $SCRIPT_NAME --json ./cmd/server/...
    bash $SCRIPT_NAME --strict ./...
    bash $SCRIPT_NAME --json --limit 10 ./...
    bash $SCRIPT_NAME --new-from-rev origin/main ./internal/cache/...
EOF
}

json_escape() {
    local s="$1" c r i
    s="${s//\\/\\\\}"
    s="${s//\"/\\\"}"
    s="${s//$'\t'/\\t}"
    s="${s//$'\r'/}"
    s="${s//$'\n'/\\n}"
    # JSON forbids the rest of U+0001-U+001F raw (a bash string holds no NUL);
    # colored tool output carries ESC, for one.
    if [[ "$s" == *[[:cntrl:]]* ]]; then
        for i in 1 2 3 4 5 6 7 8 11 12 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30 31; do
            printf -v c "\\$(printf '%03o' "$i")"
            printf -v r '\\u%04x' "$i"
            s="${s//"$c"/$r}"
        done
    fi
    printf '%s' "$s"
}

JSON_OUTPUT=false
STRICT=false
LIMIT=0
TARGET=""
NEW_FROM_REV=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        -h|--help)    usage; exit 0 ;;
        -v|--version) echo "$SCRIPT_NAME v$VERSION"; exit 0 ;;
        --json)       JSON_OUTPUT=true; shift ;;
        --strict)     STRICT=true; shift ;;
        --force)      shift ;;  # kept for compatibility: unavailable is the default
        --limit)
            if [[ $# -lt 2 ]]; then
                echo "error: --limit requires a number" >&2
                exit 2
            fi
            LIMIT="$2"
            shift 2
            ;;
        --new-from-rev)
            if [[ $# -lt 2 || -z "$2" ]]; then
                echo "error: --new-from-rev requires a git revision" >&2
                exit 2
            fi
            NEW_FROM_REV="$2"
            shift 2
            ;;
        --new-from-rev=*)
            NEW_FROM_REV="${1#--new-from-rev=}"
            if [[ -z "$NEW_FROM_REV" ]]; then
                echo "error: --new-from-rev requires a git revision" >&2
                exit 2
            fi
            shift
            ;;
        -*)           echo "error: unknown option: $1" >&2; usage >&2; exit 2 ;;
        *)
            # One pattern: a second would silently replace the first.
            if [[ -n "$TARGET" ]]; then
                echo "error: one path at most (got $TARGET and $1)" >&2
                exit 2
            fi
            TARGET="$1"; shift ;;
    esac
done

TARGET="${TARGET:-./...}"

if ! [[ "$LIMIT" =~ ^[0-9]+$ ]]; then
    echo "error: --limit must be a non-negative integer, got: $LIMIT" >&2
    exit 2
fi

if ! command -v go &>/dev/null; then
    echo "error: go is not installed or not in PATH" >&2
    exit 2
fi

if ! command -v gofmt &>/dev/null; then
    echo "error: gofmt is not installed or not in PATH" >&2
    exit 2
fi

if [[ -n "$NEW_FROM_REV" ]]; then
    if ! command -v git &>/dev/null || ! git rev-parse --verify --quiet "${NEW_FROM_REV}^{commit}" >/dev/null 2>&1; then
        echo "error: --new-from-rev: not a git revision in this checkout: $NEW_FROM_REV" >&2
        exit 2
    fi
    # Diff against the branch point, not the tip of REV: a branch behind REV
    # would otherwise show everything REV gained since as removed. Histories
    # with no common ancestor keep REV itself.
    BASE=$(git merge-base "$NEW_FROM_REV" HEAD 2>/dev/null) || BASE="$NEW_FROM_REV"
fi

GOFMT_STATUS="pass"
GOFMT_FINDINGS=()
GOFMT_DIR="${TARGET%%/...}"
GOFMT_DIR="${GOFMT_DIR:-.}"
if [[ ! -d "$GOFMT_DIR" ]]; then
    # An import path: gofmt and git need the directory behind it, found
    # through the module it belongs to (the module root may hold no package).
    # A pattern that resolves to none is left for go vet to report as
    # no_go_files.
    IMPORT_PATH="$GOFMT_DIR"
    GOFMT_DIR=""
    while IFS=$'\t' read -r mod_path mod_dir; do
        if [[ "$IMPORT_PATH" == "$mod_path" ]]; then
            GOFMT_DIR="$mod_dir"
        elif [[ "$IMPORT_PATH" == "$mod_path"/* ]]; then
            GOFMT_DIR="$mod_dir/${IMPORT_PATH#"$mod_path"/}"
        fi
    done < <(go list -m -f '{{.Path}}{{"\t"}}{{.Dir}}' 2>/dev/null)
    if [[ "$GOFMT_DIR" == "$PWD" ]]; then
        GOFMT_DIR="."
    else
        GOFMT_DIR="${GOFMT_DIR#"$PWD"/}"
    fi
fi
# gofmt reads the directories of the packages TARGET selects, each one's own
# files only: a package pattern skips testdata/, vendor/, and nested modules,
# which go vet and golangci-lint do not check either. Outside a module there
# are no packages to list, and the directory is walked as before.
PKG_SCOPED=false
PKG_DIRS=$'\n'
GOMOD_FILE=$(go env GOMOD 2>/dev/null) || GOMOD_FILE=""
if [[ -d "$GOFMT_DIR" && -n "$GOMOD_FILE" && "$GOMOD_FILE" != /dev/null ]]; then
    PKG_SCOPED=true
    PHYSICAL_PWD="$(pwd -P)"
    while IFS= read -r d; do
        [[ -n "$d" ]] || continue
        if [[ "$d" == "$PWD" || "$d" == "$PHYSICAL_PWD" ]]; then
            d="."
        else
            d="${d#"$PWD"/}"
            d="${d#"$PHYSICAL_PWD"/}"
        fi
        PKG_DIRS+="$d"$'\n'
    done < <(go list -e -f '{{.Dir}}' "$TARGET" 2>/dev/null)
fi
in_package_dir() {
    local dir="."
    [[ "$1" == */* ]] && dir="${1%/*}"
    [[ "$PKG_DIRS" == *$'\n'"$dir"$'\n'* ]]
}
UNFORMATTED=""
if [[ ! -d "$GOFMT_DIR" ]]; then
    :
elif [[ -n "$NEW_FROM_REV" ]]; then
    # Only the .go files under the path that changed since REV, untracked
    # ones included; a deleted file has nothing left to format. NUL-separated:
    # git quotes a name outside ASCII in its line output.
    CHANGED=()
    while IFS= read -r -d '' f; do
        [[ "$f" == *.go && -f "$f" ]] || continue
        if $PKG_SCOPED && ! in_package_dir "$f"; then
            continue
        fi
        CHANGED+=("$f")
    done < <({
        git diff -z --name-only --relative --diff-filter=d "$BASE" -- "$GOFMT_DIR"
        git ls-files -z --others --exclude-standard -- "$GOFMT_DIR"
    } 2>/dev/null)
    if [[ ${#CHANGED[@]} -gt 0 ]]; then
        UNFORMATTED=$(gofmt -l "${CHANGED[@]}" 2>&1 | grep -v -e '^vendor/' -e '/vendor/') || true
    fi
elif $PKG_SCOPED; then
    PKG_FILES=()
    while IFS= read -r d; do
        [[ -n "$d" ]] || continue
        for f in "$d"/*.go; do
            [[ -f "$f" ]] || continue
            [[ "$d" == "." ]] && f="${f#./}"
            PKG_FILES+=("$f")
        done
    done <<< "$PKG_DIRS"
    if [[ ${#PKG_FILES[@]} -gt 0 ]]; then
        UNFORMATTED=$(gofmt -l "${PKG_FILES[@]}" 2>&1) || true
    fi
else
    UNFORMATTED=$(gofmt -l "$GOFMT_DIR" 2>&1 | grep -v -e '^vendor/' -e '/vendor/' -e '^testdata/' -e '/testdata/') || true
fi
if [[ -n "$UNFORMATTED" ]]; then
    GOFMT_STATUS="fail"
    while IFS= read -r f; do
        [[ -n "$f" ]] && GOFMT_FINDINGS+=("$f")
    done <<< "$UNFORMATTED"
fi

GOVET_STATUS="pass"
GOVET_OUTPUT=""
if ! GOVET_OUTPUT=$(go vet "$TARGET" 2>&1); then
    # A finding or a compile error names a file position. Without one, a
    # missing module or toolchain, the network, or a go.sum that needs an
    # update is the environment; anything else, an import cycle among them,
    # is the code.
    if grep -qE '\.go:[0-9]+:[0-9]+: |^vet: ' <<< "$GOVET_OUTPUT"; then
        GOVET_STATUS="fail"
    elif grep -qE 'matched no packages|^no Go files in |: lstat [^:]*: no such file or directory|directory not found' <<< "$GOVET_OUTPUT"; then
        GOVET_STATUS="no_go_files"
    elif grep -qE 'go\.mod file not found|cannot find main module|does not contain main module|outside (main module|the main module)|missing go\.sum entry|updates to go\.mod needed|inconsistent vendoring|cannot find module providing package|toolchain|GOPROXY|dial tcp|i/o timeout|TLS handshake|no such host' <<< "$GOVET_OUTPUT"; then
        GOVET_STATUS="unavailable"
    else
        GOVET_STATUS="fail"
    fi
fi
if [[ "$GOVET_STATUS" == "unavailable" ]] && $STRICT; then
    echo "error: go vet could not run (--strict):" >&2
    echo "$GOVET_OUTPUT" >&2
    exit 2
fi

LINT_STATUS="unavailable"
LINT_REASON="not installed"
# Reported for a missing linter, never run: the version CI pins
# (GOLANGCI_LINT_VERSION in validate-skills.yml).
LINT_HINT="install: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 (this script does not run it)"
LINT_OUTPUT=""
LINT_BASELINE=false
LINT_CONFIG=""
# The project config files the run can lint with, wherever they sit: the bar
# reads their diff even when they lie outside the target directory.
LINT_CONFIG_FILES=()
if command -v golangci-lint &>/dev/null; then
    LINT_HINT=""
    # Findings exit 1 whatever run.issues-exit-code the project sets: 0 would
    # read as pass, any other code as unavailable.
    # Without --allow-parallel-runners, a lint run elsewhere (the edit hook,
    # another session) holds the lock and this one reads as unavailable.
    LINT_ARGS=(run --issues-exit-code=1 --allow-parallel-runners)
    # golangci-lint looks for a config in the working directory and from the
    # path argument upward; without one, the go-linting baseline enables the
    # linters the review checklist leaves to tools (revive, godot, gosec,
    # modernize).
    HAS_CONFIG=false
    for dir in . "$GOFMT_DIR"; do
        if [[ -d "$dir" ]] && cfg=$(cd "$dir" && golangci-lint config path 2>/dev/null); then
            HAS_CONFIG=true
            [[ "$cfg" == /* ]] || cfg="$dir/$cfg"
            LINT_CONFIG_FILES+=("$cfg")
        fi
    done
    BASELINE="$SCRIPT_DIR/../../go-linting/assets/golangci.yml"
    # Absolute paths in, working-directory-relative paths out (below): the
    # linter's own base differs per configuration (the config file's
    # directory, go.mod under the baseline).
    LINT_ARGS+=(--path-mode=abs)
    if $HAS_CONFIG; then
        LINT_CONFIG="project"
    elif [[ -f "$BASELINE" ]]; then
        LINT_ARGS+=(--config "$BASELINE")
        LINT_BASELINE=true
        LINT_CONFIG="baseline"
    else
        # A single-skill install has no go-linting beside it.
        LINT_CONFIG="defaults"
    fi
    if [[ -n "$NEW_FROM_REV" ]]; then
        LINT_ARGS+=(--new-from-rev="$BASE")
    fi
    # Exit 1 is findings; any other non-zero exit (no Go files, a go
    # directive newer than the linter, a broken config) is an environment
    # error, not a finding.
    LINT_EXIT=0
    LINT_OUTPUT=$(golangci-lint "${LINT_ARGS[@]}" "$TARGET" 2>&1) || LINT_EXIT=$?
    # Both spellings of the working directory: golangci-lint resolves
    # symlinks (/private/var on macOS), $PWD does not.
    PHYSICAL_PWD="$(pwd -P)"
    LINT_OUTPUT="${LINT_OUTPUT//"$PWD/"/}"
    LINT_OUTPUT="${LINT_OUTPUT//"$PHYSICAL_PWD/"/}"
    case "$LINT_EXIT" in
        0) LINT_STATUS="pass" ;;
        1) LINT_STATUS="fail" ;;
        *) LINT_REASON="golangci-lint exited $LINT_EXIT" ;;
    esac
fi
if [[ "$LINT_STATUS" == "unavailable" ]] && $STRICT; then
    echo "error: golangci-lint unavailable: $LINT_REASON (--strict)" >&2
    [[ -z "$LINT_HINT" ]] || echo "$LINT_HINT" >&2
    [[ -z "$LINT_OUTPUT" ]] || echo "$LINT_OUTPUT" >&2
    exit 2
fi

# The bar: moves since REV that turn a check green without fixing the code.
# Tightening is silent. A lint config or golden file whose direction the diff
# cannot show is reported, since staying quiet is the wrong default.
# Each output line is rule<TAB>file<TAB>line (0 = whole file)<TAB>text.
BAR_AWK='
function clip(s) { gsub(/\t/, " ", s); gsub(/^ +| +$/, "", s); return substr(s, 1, 120) }
function flag(rule, f, n, s) { if (f !~ /(^|\/)vendor\//) printf "%s\t%s\t%d\t%s\n", rule, f, n, clip(s) }
function tally(f, s, d) {
    if (f ~ /_test\.go$/) {
        files[f] = 1
        if (s ~ /(^|[^A-Za-z0-9_])(t|b|f|tb)\.(Error|Errorf|Fatal|Fatalf|Fail|FailNow)\(|cmp\.Diff\(|reflect\.DeepEqual\(|(assert|require)\.[A-Z]|^[ \t]*\/\/ (Unordered output|Output):/) asserts[f, d]++
        if (s ~ /^func (Test|Fuzz|Example)[A-Za-z0-9_]*\(/) tests[f, d]++
    } else if (f ~ /(^|\/)([Mm]akefile|GNUmakefile|[Jj]ustfile|Taskfile[^\/]*)$|\.(mk|ya?ml|sh|bash)$/ && s ~ /-race([^A-Za-z0-9_-]|$)/) {
        files[f] = 1
        race[f, d]++
    }
}
/^diff / { hdr = 1; old = ""; next }
hdr && /^--- / { old = substr($0, 5); sub(/^a\//, "", old); next }
hdr && /^\+\+\+ / {
    file = substr($0, 5); sub(/^b\//, "", file)
    if (file == "/dev/null") { file = old; gone[file] = 1 }
    else if (old != "/dev/null" || file ~ /(^|\/)\.golangci\.(ya?ml|toml|json)$/) changed[file] = 1
    next
}
/^@@/ { hdr = 0; if (match($0, /\+[0-9]+/)) line = substr($0, RSTART + 1, RLENGTH - 1) + 0; next }
hdr { next }
/^\+/ {
    s = substr($0, 2)
    if (file ~ /\.go$/) {
        if (s ~ /\/\/nolint|\/\/lint:(file-)?ignore|#nosec/) flag("suppression-added", file, line, s)
        if (file ~ /_test\.go$/) {
            if (s ~ /\.(Skip|Skipf|SkipNow)\(|testing\.Short\(\)/) flag("test-skipped", file, line, s)
        } else if (tolower(s) ~ /panic\("[^"]*(not implemented|unimplemented|todo)/) flag("stub-added", file, line, s)
    }
    tally(file, s, "add")
    line++
    next
}
/^-/ { tally(file, substr($0, 2), "del") }
END {
    for (f in gone) if (f ~ /_test\.go$/) flag("test-deleted", f, 0, "test file deleted")
    for (f in files) {
        if (f in gone) continue
        if (tests[f, "del"] > tests[f, "add"]) flag("test-deleted", f, 0, (tests[f, "del"] - tests[f, "add"]) " test function(s) removed")
        if (asserts[f, "del"] > asserts[f, "add"]) flag("assertions-dropped", f, 0, (asserts[f, "del"] + 0) " assertion line(s) removed, " (asserts[f, "add"] + 0) " added")
        if (race[f, "del"] > race[f, "add"]) flag("race-dropped", f, 0, "-race removed")
    }
    for (f in changed) {
        if (f ~ /(^|\/)\.golangci\.(ya?ml|toml|json)$/) flag("lint-config-changed", f, 0, "golangci-lint config changed: confirm it tightens")
        if (f ~ /(^|\/)testdata\/.*\.golden$/) flag("golden-changed", f, 0, "golden output changed: confirm the task asked for the new output")
    }
}'
BAR_STATUS="skipped"
BAR_FINDINGS=()
if [[ -n "$NEW_FROM_REV" ]]; then
    BAR_STATUS="pass"
    if BAR_DIFF=$(git -c core.quotePath=false diff --no-color --no-ext-diff --no-textconv \
        --unified=0 --src-prefix=a/ --dst-prefix=b/ --relative "$BASE" -- "$GOFMT_DIR" \
        ${LINT_CONFIG_FILES[@]+"${LINT_CONFIG_FILES[@]}"} 2>/dev/null); then
        # git diff cannot see untracked files; only a new .go file can hold an
        # added-line move, so those are read in as all-added, and a new
        # golangci-lint config replaces the baseline the run linted with.
        while IFS= read -r f; do
            [[ ( "$f" == *.go || "$f" =~ (^|/)\.golangci\.(ya?ml|toml|json)$ ) && -f "$f" ]] || continue
            BAR_DIFF+=$'\n'"diff untracked"$'\n'"--- /dev/null"$'\n'"+++ b/$f"$'\n'"@@ -0,0 +1 @@"$'\n'"$(sed 's/^/+/' "$f")"
        done < <(git -c core.quotePath=false ls-files --others --exclude-standard -- "$GOFMT_DIR" \
            ${LINT_CONFIG_FILES[@]+"${LINT_CONFIG_FILES[@]}"} 2>/dev/null)
        while IFS= read -r entry; do
            BAR_FINDINGS+=("$entry")
        done < <(printf '%s\n' "$BAR_DIFF" | awk "$BAR_AWK" | LC_ALL=C sort -t $'\t' -k2,2 -k3,3n -k1,1)
        [[ ${#BAR_FINDINGS[@]} -eq 0 ]] || BAR_STATUS="fail"
    else
        BAR_STATUS="unavailable"
    fi
fi

FAILED=0
[[ "$GOFMT_STATUS" == "fail" ]] && FAILED=1
[[ "$GOVET_STATUS" == "fail" ]] && FAILED=1
[[ "$LINT_STATUS" == "fail" ]] && FAILED=1
[[ "$BAR_STATUS" == "fail" ]] && FAILED=1
RESULT="pass"
if [[ $FAILED -eq 1 ]]; then
    RESULT="fail"
elif [[ "$GOVET_STATUS" == "unavailable" || "$LINT_STATUS" == "unavailable" || "$BAR_STATUS" == "unavailable" ]]; then
    RESULT="incomplete"
fi

if $JSON_OUTPUT; then
    GOFMT_TRUNCATED=false
    GOFMT_DISPLAY=("${GOFMT_FINDINGS[@]+"${GOFMT_FINDINGS[@]}"}")
    if [[ $LIMIT -gt 0 && ${#GOFMT_DISPLAY[@]} -gt $LIMIT ]]; then
        GOFMT_DISPLAY=("${GOFMT_FINDINGS[@]:0:$LIMIT}")
        GOFMT_TRUNCATED=true
    fi

    GOFMT_JSON="["
    first=true
    for f in "${GOFMT_DISPLAY[@]+"${GOFMT_DISPLAY[@]}"}"; do
        $first || GOFMT_JSON+=","
        first=false
        GOFMT_JSON+="\"$(json_escape "$f")\""
    done
    GOFMT_JSON+="]"

    GOVET_TRUNCATED=false
    GOVET_DISPLAY="$GOVET_OUTPUT"
    if [[ $LIMIT -gt 0 && -n "$GOVET_OUTPUT" ]]; then
        GOVET_ARR=()
        while IFS= read -r line; do
            GOVET_ARR+=("$line")
        done <<< "$GOVET_OUTPUT"
        if [[ ${#GOVET_ARR[@]} -gt $LIMIT ]]; then
            GOVET_DISPLAY=""
            for (( i=0; i<LIMIT; i++ )); do
                [[ -n "$GOVET_DISPLAY" ]] && GOVET_DISPLAY+=$'\n'
                GOVET_DISPLAY+="${GOVET_ARR[$i]}"
            done
            GOVET_TRUNCATED=true
        fi
    fi
    GOVET_ESC="$(json_escape "$GOVET_DISPLAY")"

    LINT_TRUNCATED=false
    LINT_DISPLAY="$LINT_OUTPUT"
    if [[ $LIMIT -gt 0 && -n "$LINT_OUTPUT" ]]; then
        LINT_ARR=()
        while IFS= read -r line; do
            LINT_ARR+=("$line")
        done <<< "$LINT_OUTPUT"
        if [[ ${#LINT_ARR[@]} -gt $LIMIT ]]; then
            LINT_DISPLAY=""
            for (( i=0; i<LIMIT; i++ )); do
                [[ -n "$LINT_DISPLAY" ]] && LINT_DISPLAY+=$'\n'
                LINT_DISPLAY+="${LINT_ARR[$i]}"
            done
            LINT_TRUNCATED=true
        fi
    fi
    LINT_ESC="$(json_escape "$LINT_DISPLAY")"

    GOFMT_TRUNC=""
    $GOFMT_TRUNCATED && GOFMT_TRUNC=',"truncated":true'
    GOVET_TRUNC=""
    $GOVET_TRUNCATED && GOVET_TRUNC=',"truncated":true'
    LINT_TRUNC=""
    $LINT_TRUNCATED && LINT_TRUNC=',"truncated":true'
    LINT_HINT_FIELD=""
    [[ -z "$LINT_HINT" ]] || LINT_HINT_FIELD=",\"hint\":\"$(json_escape "$LINT_HINT")\""

    BAR_DISPLAY=("${BAR_FINDINGS[@]+"${BAR_FINDINGS[@]}"}")
    BAR_TRUNC=""
    if [[ $LIMIT -gt 0 && ${#BAR_DISPLAY[@]} -gt $LIMIT ]]; then
        BAR_DISPLAY=("${BAR_FINDINGS[@]:0:$LIMIT}")
        BAR_TRUNC=',"truncated":true'
    fi
    BAR_JSON="["
    first=true
    for entry in "${BAR_DISPLAY[@]+"${BAR_DISPLAY[@]}"}"; do
        IFS=$'\t' read -r b_rule b_file b_line b_text <<< "$entry"
        $first || BAR_JSON+=","
        first=false
        BAR_JSON+="{\"rule\":\"$b_rule\",\"file\":\"$(json_escape "$b_file")\",\"line\":$b_line,\"text\":\"$(json_escape "$b_text")\"}"
    done
    BAR_JSON+="]"

    cat <<EOF
{"gofmt":{"status":"$GOFMT_STATUS","files":$GOFMT_JSON$GOFMT_TRUNC},"govet":{"status":"$GOVET_STATUS","output":"$GOVET_ESC"$GOVET_TRUNC},"golangci_lint":{"status":"$LINT_STATUS","config":"$LINT_CONFIG","output":"$LINT_ESC"$LINT_TRUNC$LINT_HINT_FIELD},"bar":{"status":"$BAR_STATUS","findings":$BAR_JSON$BAR_TRUNC},"passed":$( [[ $FAILED -eq 0 ]] && echo true || echo false ),"result":"$RESULT"}
EOF
else
    echo "=== gofmt ==="
    if [[ "$GOFMT_STATUS" == "fail" ]]; then
        echo "Unformatted files:"
        GOFMT_COUNT=0
        for f in "${GOFMT_FINDINGS[@]}"; do
            GOFMT_COUNT=$((GOFMT_COUNT + 1))
            if [[ $LIMIT -gt 0 && $GOFMT_COUNT -gt $LIMIT ]]; then
                echo "  ... ($(( ${#GOFMT_FINDINGS[@]} - LIMIT )) more items truncated)"
                break
            fi
            echo "  $f"
        done
    else
        echo "OK"
    fi

    echo ""
    echo "=== go vet ==="
    [[ "$GOVET_STATUS" == "no_go_files" ]] && echo "No Go packages matched $TARGET"
    if [[ "$GOVET_STATUS" == "unavailable" ]]; then
        echo "Unavailable (go vet could not load the packages):"
        echo "$GOVET_OUTPUT"
    elif [[ "$GOVET_STATUS" == "no_go_files" ]]; then
        :
    elif [[ "$GOVET_STATUS" == "fail" ]]; then
        if [[ $LIMIT -gt 0 ]]; then
            GOVET_ARR=()
            while IFS= read -r line; do
                GOVET_ARR+=("$line")
            done <<< "$GOVET_OUTPUT"
            for (( i=0; i<${#GOVET_ARR[@]} && i<LIMIT; i++ )); do
                echo "${GOVET_ARR[$i]}"
            done
            if [[ ${#GOVET_ARR[@]} -gt $LIMIT ]]; then
                echo "... ($(( ${#GOVET_ARR[@]} - LIMIT )) more items truncated)"
            fi
        else
            echo "$GOVET_OUTPUT"
        fi
    else
        echo "OK"
    fi

    echo ""
    echo "=== golangci-lint ==="
    [[ -n "$LINT_CONFIG" ]] && echo "config: $LINT_CONFIG"
    $LINT_BASELINE && echo "No project config: linted with the go-linting baseline"
    [[ "$LINT_CONFIG" == "defaults" ]] && echo "No project config and no go-linting baseline: linted with golangci-lint defaults; revive, godot, gosec, and modernize did not run"
    [[ -n "$NEW_FROM_REV" ]] && echo "Only issues new since $NEW_FROM_REV"
    [[ "$LINT_STATUS" == "unavailable" ]] && echo "Unavailable ($LINT_REASON)"
    [[ -n "$LINT_HINT" ]] && echo "$LINT_HINT"
    if [[ "$LINT_STATUS" == "pass" ]]; then
        echo "OK"
    elif [[ -n "$LINT_OUTPUT" ]]; then
        if [[ $LIMIT -gt 0 ]]; then
            LINT_ARR=()
            while IFS= read -r line; do
                LINT_ARR+=("$line")
            done <<< "$LINT_OUTPUT"
            for (( i=0; i<${#LINT_ARR[@]} && i<LIMIT; i++ )); do
                echo "${LINT_ARR[$i]}"
            done
            if [[ ${#LINT_ARR[@]} -gt $LIMIT ]]; then
                echo "... ($(( ${#LINT_ARR[@]} - LIMIT )) more items truncated)"
            fi
        else
            echo "$LINT_OUTPUT"
        fi
    fi

    echo ""
    echo "=== bar ==="
    case "$BAR_STATUS" in
        skipped)     echo "Skipped (needs --new-from-rev)" ;;
        unavailable) echo "Unavailable (could not read the diff since $NEW_FROM_REV)" ;;
        pass)        echo "OK" ;;
        fail)
            echo "Moves since $NEW_FROM_REV that lower the bar; each needs a reason a reviewer can check:"
            BAR_COUNT=0
            for entry in "${BAR_FINDINGS[@]}"; do
                BAR_COUNT=$((BAR_COUNT + 1))
                if [[ $LIMIT -gt 0 && $BAR_COUNT -gt $LIMIT ]]; then
                    echo "  ... ($(( ${#BAR_FINDINGS[@]} - LIMIT )) more items truncated)"
                    break
                fi
                IFS=$'\t' read -r b_rule b_file b_line b_text <<< "$entry"
                if [[ "$b_line" == 0 ]]; then
                    echo "  [$b_rule] $b_file: $b_text"
                else
                    echo "  [$b_rule] $b_file:$b_line: $b_text"
                fi
            done
            ;;
    esac

    echo ""
    if [[ $FAILED -eq 1 ]]; then
        echo "Pre-review checks FAILED — report the findings above before the manual review."
    elif [[ "$GOVET_STATUS" == "unavailable" ]]; then
        echo "Pre-review checks INCOMPLETE — go vet could not load the packages."
    elif [[ "$LINT_STATUS" == "unavailable" ]]; then
        echo "Pre-review checks INCOMPLETE — golangci-lint unavailable; gofmt and go vet passed."
    elif [[ "$BAR_STATUS" == "unavailable" ]]; then
        echo "Pre-review checks INCOMPLETE — the bar could not be read; gofmt, go vet, and golangci-lint passed."
    else
        echo "All pre-review checks passed."
    fi
fi

exit $FAILED
