#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
VERSION="1.0.0"

for arg in "$@"; do
    case "$arg" in
        -h|--help)
            cat <<EOF
security-map.sh v$VERSION - Build a security graph of a Go module: entry points, middleware, sinks, build constraints, call edges, and the surfaces it does not cover

USAGE
    bash security-map.sh [options] [path]

DESCRIPTION
    Reads the packages under path (default: the current directory) with
    go list, go/parser, and go/types, and prints a graph for the Prepare
    phase of a deep security audit (references/AUDIT.md):

      entry             HTTP routes (net/http ServeMux, chi, gin, echo, fiber,
                        gorilla/mux), gRPC Register...Server calls, Temporal
                        workflows and activities, cobra commands and main
                        functions, queue consumers, cron jobs
      middleware        Use and With calls, gRPC interceptors, and the
                        wrappers around a route's handler
      sink              SQL calls, os/exec, file operations, outbound HTTP,
                        template.HTML conversions, unsafe, cgo
      build-constraint  //go:build lines; a node found in a file outside this
                        build variant names the variants it belongs to
      edges             calls between the module's functions, all marked
                        "syntactic"
      unresolved        what the graph does not cover: routes registered from
                        a table or a variable, calls through an interface with
                        no single implementation in the module, function
                        values, reflection, plugins

    The graph is not a complete call graph and follows no data: "limits" in
    its output says what it leaves out, and every unresolved surface belongs
    in the audit report beside the coverage figures. Nothing is downloaded
    (GOPROXY=off), no repository code runs, and no file is written. A
    dependency missing from the module cache leaves its callers resolved by
    name only, which "limits" reports.

    --json prints the graph as \$defs/graph of
    assets/audit-contracts.schema.json; "status" is "no_go_files" when the
    path holds no Go file.

OPTIONS
    -h, --help       Show this help message
    -v, --version    Show version
    --json           Output the graph as JSON
    --limit N        Show at most N nodes, N edges, and N unresolved surfaces
                     (default: all); the totals stay complete
    -tags a,b        Build tags of the variant to map (default: none)

ARGUMENTS
    path             Directory of the module or package tree (default: .)

EXIT CODES
    0  the graph has no unresolved surface, or there is no Go file
    1  the graph lists unresolved surfaces
    2  usage or environment error: go is missing, go list loads no package,
       or the helper does not build
EOF
            exit 0
            ;;
        -v|--version)
            echo "security-map.sh v$VERSION"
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

SRC="$SCRIPT_DIR/security-map.go"
# Хелпер збирається локальним toolchain поза проєктом, щоб чужі go.mod,
# go.work і GOFLAGS не зламали збірку на стандартній бібліотеці, і для
# платформи хоста, хай які GOOS/GOARCH експортує викликач. Ключ кешу містить
# версію Go і платформу. Хелпер, що не збирається, — помилка середовища (2).
HOSTOS="" HOSTARCH=""
if HOSTENV="$(cd "$CACHE_ROOT" && GOWORK=off GOFLAGS= GOTOOLCHAIN=local go env GOHOSTOS GOHOSTARCH)"; then
    { read -r HOSTOS; read -r HOSTARCH; } <<< "$HOSTENV" || true
fi
if [[ -z "$HOSTOS" || -z "$HOSTARCH" ]]; then
    echo "error: go env GOHOSTOS GOHOSTARCH failed" >&2
    exit 2
fi
BUILD_ENV=(env GOWORK=off GOFLAGS= "GOOS=$HOSTOS" "GOARCH=$HOSTARCH" GOTOOLCHAIN=local)
if ! GOVERSION="$(cd "$CACHE_ROOT" && "${BUILD_ENV[@]}" go env GOVERSION)"; then
    echo "error: go env GOVERSION failed" >&2
    exit 2
fi
STAMP="$(cksum "$SRC" | awk '{print $1 "-" $2}')-$GOVERSION-${HOSTOS}_$HOSTARCH"
BIN="$CACHE_ROOT/security-map-$STAMP"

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
