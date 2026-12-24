#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
VERSION="1.0.0"

for arg in "$@"; do
    case "$arg" in
        -h|--help)
            cat <<EOF
check-bounds.sh v$VERSION - Report Go code that does work a request can size without a bound

USAGE
    bash check-bounds.sh [options] [path]

    Rules (gosec already reports io.Copy from a decompressor, G110, and
    ParseMultipartForm without a body cap, G120):

    readall-response-body   io.ReadAll(x.Body) where x is not a *http.Request
                            parameter, without io.LimitReader
    readall-decompressed    io.ReadAll of a compress/* NewReader without
                            io.LimitReader
    csv-readall             ReadAll on an encoding/csv reader
    xlsx-getrows            GetRows on an excelize workbook
    xlsx-unzip-limit        excelize OpenFile/OpenReader without an Options
                            literal setting UnzipSizeLimit
    errgroup-unbounded      Go on an errgroup inside a loop, with no SetLimit
                            on that group in the function
    goroutine-per-request   a go statement in a function taking an
                            http.ResponseWriter and a *http.Request
    make-unchecked-size     make sized by a strconv.Atoi/ParseInt/ParseUint
                            result with no comparison of it before the make
    multipart-part-close    Close on a part from NextPart or NextRawPart: it
                            reads the rest of the part
    suppression-without-reason
                            a check-bounds:ok directive with no reason

    "// check-bounds:ok <reason>" on the finding's line or the line above it
    suppresses that line. The checks read syntax, not types: a value is
    followed within one function, by name, from its last assignment.

    Skips _test.go and generated files and, as go ./... does, vendor and
    testdata directories, names that begin with "." or "_", nested modules,
    and directories the go.mod ignore directive names.

    Exits 0 if nothing is found, 1 on findings, 2 on a usage error or when a
    file does not parse. The other files are still checked; --json then adds
    "status":"parse_error" and a "parse_errors" list.

OPTIONS
    -h, --help       Show this help message
    -v, --version    Show version
    --json           Output results as JSON
    --limit N        Show at most N results (default: all)
EOF
            exit 0
            ;;
        -v|--version)
            echo "check-bounds.sh v$VERSION"
            exit 0
            ;;
    esac
done

if ! command -v go >/dev/null 2>&1; then
    echo "error: go is not installed or not in PATH" >&2
    exit 2
fi

CACHE_ROOT="${XDG_CACHE_HOME:-${HOME:-${TMPDIR:-/tmp}}/.cache}/golang-skills"
if ! { mkdir -p "$CACHE_ROOT" && [[ -w "$CACHE_ROOT" ]]; } 2>/dev/null; then
    CACHE_ROOT="${TMPDIR:-/tmp}/golang-skills-cache"
    mkdir -p "$CACHE_ROOT"
fi
CACHE_ROOT="$(cd "$CACHE_ROOT" && pwd)"

SRC="$SCRIPT_DIR/check-bounds-ast.go"
# Built as check-errors.sh builds its helper: with the toolchain the target
# project selects when that one resolves (else the local one), outside the
# project so its go.mod, go.work, and GOFLAGS cannot break a
# standard-library-only build, for the host platform. A helper that does not
# build or run is an environment error (2).
WANT_GO="$(go env GOVERSION 2>/dev/null)" || WANT_GO=""
HOSTOS="" HOSTARCH=""
if HOSTENV="$(cd "$CACHE_ROOT" && GOWORK=off GOFLAGS= GOTOOLCHAIN=local go env GOHOSTOS GOHOSTARCH)"; then
    { read -r HOSTOS; read -r HOSTARCH; } <<< "$HOSTENV" || true
fi
if [[ -z "$HOSTOS" || -z "$HOSTARCH" ]]; then
    echo "error: go env GOHOSTOS GOHOSTARCH failed" >&2
    exit 2
fi
BUILD_ENV=(env GOWORK=off GOFLAGS= "GOOS=$HOSTOS" "GOARCH=$HOSTARCH" "GOTOOLCHAIN=${WANT_GO:-local}")
if ! GOVERSION="$(cd "$CACHE_ROOT" && "${BUILD_ENV[@]}" go env GOVERSION 2>/dev/null)"; then
    BUILD_ENV=(env GOWORK=off GOFLAGS= "GOOS=$HOSTOS" "GOARCH=$HOSTARCH" GOTOOLCHAIN=local)
    if ! GOVERSION="$(cd "$CACHE_ROOT" && "${BUILD_ENV[@]}" go env GOVERSION)"; then
        echo "error: go env GOVERSION failed" >&2
        exit 2
    fi
fi
STAMP="$(cksum "$SRC" | awk '{print $1 "-" $2}')-$GOVERSION-${HOSTOS}_$HOSTARCH"
BIN="$CACHE_ROOT/check-bounds-ast-$STAMP"

if [[ ! -x "$BIN" ]]; then
    if ! (cd "$CACHE_ROOT" && "${BUILD_ENV[@]}" GOCACHE="${GOCACHE:-$CACHE_ROOT/go-build}" go build -o "$BIN" "$SRC"); then
        echo "error: could not build $SRC" >&2
        exit 2
    fi
fi

rc=0
"$BIN" "$@" || rc=$?
if ((rc == 126 || rc == 127)); then
    echo "error: cannot run $BIN" >&2
    exit 2
fi
exit "$rc"
