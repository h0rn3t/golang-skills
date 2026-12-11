#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
VERSION="1.0.0"

for arg in "$@"; do
    case "$arg" in
        -h|--help)
            cat <<EOF
audit-store.sh v$VERSION - Keep a deep security audit's records outside the audited tree, check them, and compute coverage and completion

USAGE
    bash audit-store.sh init        [--target DIR] [--store DIR] [--mode quick|full|deep] [--scope TEXT] [--json]
    bash audit-store.sh add         --store DIR --kind KIND [--json] [--limit N] [FILE|-]
    bash audit-store.sh status      --store DIR [--json] [--limit N]
    bash audit-store.sh fingerprint --module M --symbol S --mechanism X --control C --resource R [--json]
    bash audit-store.sh diff        --store DIR [--baseline FILE] [--json] [--limit N]
    bash audit-store.sh resume      --store DIR [--target DIR] [--json] [--limit N]

DESCRIPTION
    The run store holds what a deep audit (references/AUDIT.md) produced:
    the snapshot, the application map, the coverage ledger, candidates,
    votes, findings, attack paths, and tool runs. references/ORCHESTRATION.md
    says who writes each record. Options come before the record file.

    init         Record the snapshot of --target (default .) and create the
                 store. Without --store it is created under
                 \${XDG_STATE_HOME:-~/.local/state}/golang-skills/security-audit/.
                 A store inside the audited tree is refused. Prints the
                 store path.
    add          Check one record, or a JSON array of records, against
                 \$defs/KIND of assets/audit-contracts.schema.json and the
                 rules a shape cannot state (a refute needs its
                 control_anchor, a partial ledger row what remains), then
                 append it. An invalid record is not stored; of an array,
                 none is. KIND: task, inventory, graph, ledger-row,
                 candidate, vote, finding, tool-run, test-run, attack-path,
                 review-request, remediation, baseline-entry.
    status       Compute coverage and completion from the store. COMPLETE
                 needs no pending, blocked, or partial ledger row, a
                 decision for every candidate, and a closed coverage review
                 of the inventory. Lists each reason otherwise.
    fingerprint  Print a finding's fingerprint: SHA-256 over the five
                 fields, lower-cased with whitespace collapsed, first 16 hex
                 digits. Line numbers and wording are not part of it.
    diff         Classify the store's findings against a previous run's
                 baseline.jsonl as NEW, EXISTING, FIXED, REGRESSED,
                 ACCEPTED_RISK, or NOT_RECHECKED, and write this run's
                 baseline.jsonl into the store. FIXED needs every ledger row
                 for the finding's place to be reviewed.
    resume       Compare the stored snapshot with --target (default .) and
                 list what is still open. A changed tree is refused.

OPTIONS
    -h, --help       Show this help message
    -v, --version    Show version
    --json           Output results as JSON
    --limit N        Show at most N errors, reasons, or entries (default:
                     all); the totals stay complete

EXIT CODES
    0  clean: the record was stored, completion is COMPLETE, nothing is
       open, or no finding is NEW or REGRESSED
    1  findings: an invalid record, INCOMPLETE, open work on resume, or a
       NEW or REGRESSED finding
    2  usage or environment error: an unknown subcommand or option, no
       store, a store inside the audited tree, a changed snapshot on
       resume, a schema that does not load, or a helper that does not build
EOF
            exit 0
            ;;
        -v|--version)
            echo "audit-store.sh v$VERSION"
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

SRC="$SCRIPT_DIR/audit-store.go"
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
BIN="$CACHE_ROOT/audit-store-$STAMP"

if [[ ! -x "$BIN" ]]; then
    if ! (cd "$CACHE_ROOT" && "${BUILD_ENV[@]}" GOCACHE="${GOCACHE:-$CACHE_ROOT/go-build}" go build -o "$BIN" "$SRC"); then
        echo "error: could not build $SRC" >&2
        exit 2
    fi
fi

rc=0
AUDIT_STORE_SCHEMA="$SCRIPT_DIR/../assets/audit-contracts.schema.json" "$BIN" "$@" || rc=$?
if ((rc == 126 || rc == 127)); then
    echo "error: cannot run $BIN" >&2
    exit 2
fi
exit "$rc"
