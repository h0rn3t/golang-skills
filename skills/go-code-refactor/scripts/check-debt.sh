#!/usr/bin/env bash
set -euo pipefail

VERSION="1.2.0"
SCRIPT_NAME="$(basename "$0")"

usage() {
    cat <<EOF
$SCRIPT_NAME v$VERSION — Harvest deliberate-shortcut markers into a ledger

USAGE
    bash $SCRIPT_NAME [options] [path]

DESCRIPTION
    Collects every "Kept:" comment left behind by a refactor, so a deliberate
    shortcut cannot quietly become permanent. The convention is:

      // Kept: <what was left alone and why>.
      // Ceiling: <the limit this accepts>. Fix: <what to do instead, later>.

    A marker that names no Ceiling and no Fix is tagged no-trigger — those are
    the ones that rot. Test files are scanned too. Like ./..., a directory
    scan skips vendor/, testdata/, and directories and files whose names
    start with . or _. A marker is a comment: one inside a string literal,
    a raw string spanning lines, or a block comment is not counted.

    Exits 0 when every marker names a Ceiling or a Fix, 1 when at least one is
    no-trigger, 2 on usage or environment error.

OPTIONS
    -h, --help       Show this help message
    -v, --version    Show version
    --json           Output results as JSON
    --limit N        Show at most N markers (default: all)

ARGUMENTS
    path             Directory or Go file to scan (default: current directory);
                     one at most

EXAMPLES
    bash $SCRIPT_NAME
    bash $SCRIPT_NAME ./internal
    bash $SCRIPT_NAME --json ./...
    bash $SCRIPT_NAME --limit 20 .
EOF
}

JSON_OUTPUT=false
LIMIT=0
TARGET=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        -h|--help)    usage; exit 0 ;;
        -v|--version) echo "$SCRIPT_NAME v$VERSION"; exit 0 ;;
        --json)       JSON_OUTPUT=true; shift ;;
        --limit)
            if [[ $# -lt 2 ]]; then
                echo "error: --limit requires a number" >&2
                exit 2
            fi
            LIMIT="$2"
            shift 2
            ;;
        -*)           echo "error: unknown option: $1" >&2; usage >&2; exit 2 ;;
        *)
            # One path: a second would silently replace the first.
            if [[ -n "$TARGET" ]]; then
                echo "error: one path at most (got $TARGET and $1)" >&2
                exit 2
            fi
            TARGET="$1"; shift ;;
    esac
done

TARGET="${TARGET:-.}"

if ! [[ "$LIMIT" =~ ^[0-9]+$ ]]; then
    echo "error: --limit must be a non-negative integer, got: $LIMIT" >&2
    exit 2
fi

json_escape() {
    local s="$1" c r i
    s="${s//\\/\\\\}"
    s="${s//\"/\\\"}"
    s="${s//$'\t'/\\t}"
    s="${s//$'\r'/}"
    s="${s//$'\n'/\\n}"
    # JSON forbids the rest of U+0001-U+001F raw (a bash string holds no NUL).
    if [[ "$s" == *[[:cntrl:]]* ]]; then
        for i in 1 2 3 4 5 6 7 8 11 12 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30 31; do
            printf -v c "\\$(printf '%03o' "$i")"
            printf -v r '\\u%04x' "$i"
            s="${s//"$c"/$r}"
        done
    fi
    printf '%s' "$s"
}

# Validate here, not inside find_go_files: an exit from the process
# substitution below would leave the caller running with an empty file list.
SEARCH_ROOT="$TARGET"
if [[ ! -e "$TARGET" ]]; then
    SEARCH_ROOT="${TARGET%%/...}"
    SEARCH_ROOT="${SEARCH_ROOT:-.}"
    if [[ ! -d "$SEARCH_ROOT" ]]; then
        echo "error: path not found: $TARGET" >&2
        exit 2
    fi
fi

# Resolve target to a list of .go files. Unlike the other checkers this keeps
# _test.go: a shortcut taken in a test is debt the same way.
find_go_files() {
    local t="$1"
    if [[ -f "$t" ]]; then
        echo "$t"
    else
        # What ./... skips, below the scanned root only: the root itself may
        # sit under a dot directory.
        find "$t" -mindepth 1 \
            \( -type d \( -name vendor -o -name testdata -o -name '.*' -o -name '_*' \) -prune \) -o \
            \( -type f -name '*.go' ! -name '.*' ! -name '_*' -print \) 2>/dev/null
    fi
}

# One awk pass per file batch. A marker is a line comment found by a small Go
# lexer that carries string, raw-string, and block-comment state across lines,
# so a "// Kept:" inside a multiline raw string is payload, not a marker. A
# marker runs from the "Kept:" line through the comment lines directly under
# it, so Ceiling/Fix may sit on a later line; a comment line that opens with
# its own "Kept:" starts the next marker.
AWK_HARVEST='
function emit(   note) {
    inm = 0
    note = mtext
    gsub(/[ \t]+/, " ", note)
    sub(/^ /, "", note)
    sub(/ $/, "", note)
    printf "%s\t%d\t%s\t%s\t%s\n", mfile, mline, \
        (mtext ~ /Ceiling:/) ? "true" : "false", \
        (mtext ~ /Fix:/) ? "true" : "false", note
}
# lex returns the column where the line comment of this line starts, or 0,
# and leaves raw/block set when a raw string or block comment runs on.
function lex(line,   i, n, ch, q) {
    n = length(line)
    for (i = 1; i <= n; i++) {
        ch = substr(line, i, 1)
        if (raw) { if (ch == "`") raw = 0; continue }
        if (block) { if (ch == "*" && substr(line, i + 1, 1) == "/") { block = 0; i++ }; continue }
        if (ch == "`") { raw = 1; continue }
        if (ch == "\"" || ch == "\047") {
            q = ch
            for (i++; i <= n; i++) {
                ch = substr(line, i, 1)
                if (ch == "\\") { i++; continue }
                if (ch == q) break
            }
            continue
        }
        if (ch == "/" && substr(line, i + 1, 1) == "/") return i
        if (ch == "/" && substr(line, i + 1, 1) == "*") { block = 1; i++ }
    }
    return 0
}
FNR == 1 { if (inm) emit(); raw = 0; block = 0 }
{
    code = !raw && !block
    at = lex($0)
    if (inm) {
        if (code && at && $0 ~ /^[ \t]*\/\// && $0 !~ /^[ \t]*\/\/[ \t]*Kept:/) {
            c = $0
            sub(/^[ \t]*\/\/[ \t]?/, "", c)
            mtext = mtext " " c
            next
        }
        emit()
    }
    if (at && match(substr($0, at), /\/\/[ \t]*Kept:/)) {
        inm = 1
        mfile = FILENAME
        mline = FNR
        mtext = substr($0, at + RSTART + RLENGTH - 1)
    }
}
END { if (inm) emit() }
'

FILES=()
while IFS= read -r f; do
    [[ -n "$f" ]] && FILES+=("$f")
done < <(find_go_files "$SEARCH_ROOT")

if [[ ${#FILES[@]} -eq 0 ]]; then
    if $JSON_OUTPUT; then
        echo '{"markers":[],"total":0,"no_trigger":0,"truncated":false,"status":"no_go_files"}'
    else
        echo "No Go files found in: $TARGET"
    fi
    exit 0
fi

# xargs splits a list past ARG_MAX into several awk runs (each ends with its
# own END); a run that fails, such as on an unreadable file, is an error
# rather than a clean ledger.
HARVEST="$(mktemp)"
trap 'rm -f "$HARVEST"' EXIT
if ! printf '%s\0' "${FILES[@]}" | xargs -0 awk "$AWK_HARVEST" >"$HARVEST"; then
    echo "error: scanning the Go files for Kept: markers failed" >&2
    exit 2
fi
MARKERS=()
while IFS= read -r record; do
    [[ -n "$record" ]] && MARKERS+=("$record")
done <"$HARVEST"

TOTAL=${#MARKERS[@]}
NO_TRIGGER=0
for m in ${MARKERS[@]+"${MARKERS[@]}"}; do
    IFS=$'\t' read -r _ _ ceiling upgrade _ <<< "$m"
    if [[ "$ceiling" == "false" && "$upgrade" == "false" ]]; then
        NO_TRIGGER=$((NO_TRIGGER + 1))
    fi
done

TRUNCATED=false
if [[ $LIMIT -gt 0 && $TOTAL -gt $LIMIT ]]; then
    MARKERS=("${MARKERS[@]:0:$LIMIT}")
    TRUNCATED=true
fi

if $JSON_OUTPUT; then
    echo "{"
    echo '  "markers": ['
    first=true
    for m in ${MARKERS[@]+"${MARKERS[@]}"}; do
        IFS=$'\t' read -r file line ceiling upgrade note <<< "$m"
        rule="tracked"
        if [[ "$ceiling" == "false" && "$upgrade" == "false" ]]; then
            rule="no-trigger"
        fi
        $first || echo ","
        first=false
        printf '    {"file":"%s","line":%s,"ceiling":%s,"upgrade":%s,"rule":"%s","note":"%s"}' \
            "$(json_escape "$file")" "$line" "$ceiling" "$upgrade" "$rule" "$(json_escape "$note")"
    done
    echo ""
    echo "  ],"
    printf '  "total": %d,\n' "$TOTAL"
    printf '  "no_trigger": %d,\n' "$NO_TRIGGER"
    printf '  "truncated": %s\n' "$TRUNCATED"
    echo "}"
else
    if [[ $TOTAL -eq 0 ]]; then
        echo "No Kept: markers found. Clean ledger."
        exit 0
    fi

    echo "Deliberate shortcuts:"
    echo ""
    for m in "${MARKERS[@]}"; do
        IFS=$'\t' read -r file line ceiling upgrade note <<< "$m"
        rule="tracked"
        if [[ "$ceiling" == "false" && "$upgrade" == "false" ]]; then
            rule="no-trigger"
        fi
        printf "  %s:%s  [%s] %s\n" "$file" "$line" "$rule" "$note"
    done
    if $TRUNCATED; then
        echo "  ... and $((TOTAL - LIMIT)) more (use --limit to adjust)"
    fi
    echo ""
    echo "Total: $TOTAL marker(s), $NO_TRIGGER with no ceiling and no fix"
fi

if [[ $NO_TRIGGER -gt 0 ]]; then
    exit 1
fi
exit 0
