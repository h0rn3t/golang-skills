#!/usr/bin/env bash
set -uo pipefail

VERSION="1.6.0"
SCRIPT_NAME="$(basename "$0")"

usage() {
    cat <<EOF
$SCRIPT_NAME v$VERSION — Behavior-preservation harness for Go refactors

USAGE
    bash $SCRIPT_NAME [options] <mode> [path]

DESCRIPTION
    Captures build, vet, test, and race results, with informational lint findings.
    Both baseline and after use the project's golangci-lint config when
    present and the bundled go-linting config otherwise.
    Matching records alone do not prove that observable behavior is unchanged.
    A race check the toolchain refuses to run here (no cgo outside macOS, or a
    GOOS/GOARCH without the race detector) is recorded as "race: skip (cgo
    unavailable)" or "race: skip (unsupported platform)": a skip to report,
    not a failure. Each successful command with no passing test records its
    own skip (no test passed). Test and race use independent JSON events.
    Diff exits 1 when the ordinary after run has no passing test.

    Modes:
      baseline      Record the state before any edit
      after         Record the state after a refactor step
      diff          Compare recorded check results, including failures and skips
      loc-baseline  Record the starting production LOC, before the first edit
      loc-diff      Recount the same path and compare against that record

    Results are written under .refactor-verify/ in the working directory,
    which carries its own .gitignore so the records stay out of a commit.

    The check modes say nothing about size and the loc modes say nothing about
    behavior. Physical LOC counts every line of the non-test *.go files, blank
    lines and comments included; code LOC counts only the lines holding at
    least one Go token, so a deleted comment cannot pay for a line of code.
    Like ./..., the count skips vendor/ and testdata/, directories and files
    whose names start with . or _, nested modules, and generated files.

    Exits 0 if all checks pass (or the diff is empty, or neither LOC count
    grew), 1 if a check failed, the diff is non-empty, or a count grew,
    2 on usage or environment error, including loc-diff on another path.

OPTIONS
    -h, --help       Show this help message
    -v, --version    Show version
    --json           Output results as JSON
    --limit N        Max lines reported per section (0 = unlimited, default: 0)
    --out DIR        Result directory (default: .refactor-verify)

ARGUMENTS
    mode             baseline | after | diff | loc-baseline | loc-diff
    path             Package pattern (default: ./...); the loc modes count the
                     directory it names, recursively

ENVIRONMENT
    GO_TEST_TIMEOUT  -timeout for each go test run: the test and race runs
                     (default: 5m)

EXAMPLES
    bash $SCRIPT_NAME baseline ./...
    bash $SCRIPT_NAME after ./internal/...
    bash $SCRIPT_NAME diff
    bash $SCRIPT_NAME --json after ./...
    bash $SCRIPT_NAME loc-baseline ./internal/gateway
    bash $SCRIPT_NAME --json loc-diff ./internal/gateway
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
    # colored test output carries ESC, for one.
    if [[ "$s" == *[[:cntrl:]]* ]]; then
        for i in 1 2 3 4 5 6 7 8 11 12 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30 31; do
            printf -v c "\\$(printf '%03o' "$i")"
            printf -v r '\\u%04x' "$i"
            s="${s//"$c"/$r}"
        done
    fi
    printf '%s' "$s"
}

# Trim a blob to at most LIMIT lines. The result and the truncation flag stay
# in the current shell: a command substitution would discard TRUNCATED with the
# subshell that set it.
LIMITED_TEXT=""
TRUNCATED=false
apply_limit() {
    LIMITED_TEXT="$1"
    TRUNCATED=false
    if [[ "$LIMIT" -le 0 || -z "$LIMITED_TEXT" ]]; then
        return
    fi
    # grep -c, not `printf '%s\n' | wc -l`: that form appends a newline the text
    # may already end with, counting one line too many and reporting a complete
    # blob as truncated.
    local total
    total=$(printf '%s' "$LIMITED_TEXT" | grep -c '' | tr -d ' ')
    if [[ "$total" -le "$LIMIT" ]]; then
        return
    fi
    TRUNCATED=true
    LIMITED_TEXT="$(printf '%s\n' "$LIMITED_TEXT" | head -n "$LIMIT")"
}

JSON_OUTPUT=false
LIMIT=0
OUT_DIR=".refactor-verify"
MODE=""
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
            LIMIT="$2"; shift 2 ;;
        --out)
            if [[ $# -lt 2 ]]; then
                echo "error: --out requires a directory" >&2
                exit 2
            fi
            OUT_DIR="$2"; shift 2 ;;
        -*)           echo "error: unknown option: $1" >&2; usage >&2; exit 2 ;;
        *)
            if [[ -z "$MODE" ]]; then
                MODE="$1"
            elif [[ -z "$TARGET" ]]; then
                TARGET="$1"
            else
                echo "error: one package pattern, got extra: $1" >&2
                exit 2
            fi
            shift ;;
    esac
done

if ! [[ "$LIMIT" =~ ^[0-9]+$ ]]; then
    echo "error: --limit must be a non-negative integer, got: $LIMIT" >&2
    exit 2
fi

case "$MODE" in
    baseline|after|diff|loc-baseline|loc-diff) ;;
    "") echo "error: missing mode" >&2; usage >&2; exit 2 ;;
    *)  echo "error: unknown mode: $MODE" >&2; usage >&2; exit 2 ;;
esac

TARGET="${TARGET:-./...}"
GO_TEST_TIMEOUT="${GO_TEST_TIMEOUT:-5m}"

if ! command -v go &>/dev/null; then
    echo "error: go is not installed or not in PATH" >&2
    exit 2
fi

mkdir -p "$OUT_DIR" || { echo "error: cannot create $OUT_DIR" >&2; exit 2; }
OUT_ABS="$(cd "$OUT_DIR" && pwd)" || { echo "error: cannot resolve $OUT_DIR" >&2; exit 2; }
# The records are scratch state in the user's tree: a "*" ignore file keeps
# them, and itself, out of a `git add -A`.
[[ -e "$OUT_ABS/.gitignore" ]] || printf '*\n' >"$OUT_ABS/.gitignore" 2>/dev/null || true

# ------------------------------------------------------------------ loc modes
# The counter is a Go program because the second number needs the Go scanner:
# a nonblank-line count reads a multiline string as code it is not, and a
# hand-rolled comment stripper reads a comment inside a raw string as a comment.
# It is built rather than `go run` so the exit status reaching the caller is the
# gate verdict and not "exit status 1" from the toolchain.
if [[ "$MODE" == "loc-baseline" || "$MODE" == "loc-diff" ]]; then
    LOC_DIR="${TARGET%%/...}"
    LOC_DIR="${LOC_DIR:-.}"
    if [[ ! -d "$LOC_DIR" ]]; then
        echo "error: not a directory: $LOC_DIR" >&2
        exit 2
    fi
    LOC_ABS="$(cd "$LOC_DIR" && pwd)" || { echo "error: cannot resolve $LOC_DIR" >&2; exit 2; }
    LOC_RECORD="$OUT_ABS/loc.baseline.json"
    if [[ "$MODE" == "loc-diff" && ! -f "$LOC_RECORD" ]]; then
        echo "error: no starting count recorded; run loc-baseline before the first edit" >&2
        exit 2
    fi
    LOC_WORK="$(mktemp -d)" || { echo "error: cannot create a temp directory" >&2; exit 2; }
    trap 'rm -rf "$LOC_WORK"' EXIT
    printf 'module refactorloc\n\ngo 1.21\n' >"$LOC_WORK/go.mod"
    cat >"$LOC_WORK/main.go" <<'GOEOF'
// Counts the production LOC of one directory two ways: every physical line of
// its non-test *.go files, and the subset of those lines holding at least one
// Go token. Both numbers gate a concision pass, because a physical count alone
// lets a deleted doc comment pay for added code.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// convention travels with every result: a line count is only checkable
// against the rule that produced it.
const convention = "physical: every line of the non-test *.go files, blank lines and comments included\n" +
	"code: only the lines holding at least one Go token\n" +
	"skipped, as ./... skips them: vendor/, testdata/, names starting with . or _, nested modules, generated files"

type fileCount struct {
	Path     string `json:"path"`
	Physical int    `json:"physical"`
	Code     int    `json:"code"`
	Digest   string `json:"sha256"`
}

type counts struct {
	Root           string      `json:"root"`
	Physical       int         `json:"physical"`
	Code           int         `json:"code"`
	Files          int         `json:"files"`
	TestFiles      int         `json:"test_files"`
	GeneratedFiles int         `json:"generated_files"`
	ScanErrors     int         `json:"scan_errors"`
	Detail         []fileCount `json:"detail"`
}

func main() {
	root := flag.String("root", "", "directory whose non-test *.go files are counted")
	asJSON := flag.Bool("json", false, "print JSON instead of text")
	save := flag.String("save", "", "write this run's counts to a file")
	baseline := flag.String("baseline", "", "compare this run against a saved file")
	flag.Parse()

	if *root == "" {
		fail("-root is required")
	}
	now, err := count(*root)
	if err != nil {
		fail(err.Error())
	}
	if *save != "" {
		data, err := json.MarshalIndent(now, "", "  ")
		if err != nil {
			fail(err.Error())
		}
		if err := os.WriteFile(*save, append(data, '\n'), 0o644); err != nil {
			fail(err.Error())
		}
	}
	if *baseline == "" {
		report(now, *save, *asJSON)
		return
	}
	before, err := load(*baseline)
	if err != nil {
		fail(err.Error())
	}
	os.Exit(compare(before, now, *asJSON))
}

func fail(msg string) {
	fmt.Fprintf(os.Stderr, "error: %s\n", msg)
	os.Exit(2)
}

// count walks root and counts every non-test *.go file under it. Test files are
// counted but contribute no lines: adding a characterization test is part of a
// refactor, and moving code into a test is not a way to shrink the package.
// What ./... leaves out stays out: re-vendoring a dropped dependency or a new
// testdata fixture would otherwise move the count by more than the refactor.
func count(root string) (counts, error) {
	c := counts{Root: root}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			if name == "vendor" || name == "testdata" {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir // a nested module is not this module's code
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		if strings.HasSuffix(name, "_test.go") {
			c.TestFiles++
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if generated(path, data) {
			c.GeneratedFiles++
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		code, scanErrors := codeCount(path, data)
		c.Files++
		c.Physical += lineCount(data)
		c.Code += code
		c.ScanErrors += scanErrors
		c.Detail = append(c.Detail, fileCount{
			Path:     filepath.ToSlash(rel),
			Physical: lineCount(data),
			Code:     code,
			Digest:   fmt.Sprintf("%x", sha256.Sum256(data)),
		})
		return nil
	})
	sort.Slice(c.Detail, func(i, j int) bool { return c.Detail[i].Path < c.Detail[j].Path })
	return c, err
}

// generated reports a file carrying the "Code generated ... DO NOT EDIT."
// header; one that does not parse that far is counted.
func generated(path string, data []byte) bool {
	f, err := parser.ParseFile(token.NewFileSet(), path, data, parser.PackageClauseOnly|parser.ParseComments)
	return err == nil && ast.IsGenerated(f)
}

// lineCount counts physical lines. A trailing line without a newline counts
// once; an empty file counts zero.
func lineCount(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	lines := strings.Count(string(data), "\n")
	if data[len(data)-1] != '\n' {
		lines++
	}
	return lines
}

// codeCount counts the physical lines holding at least one Go token. A blank
// line and a comment-only line hold none; a line of code with a trailing
// comment holds several and counts once. A multiline literal counts on every
// line it spans, because those lines are code. The returned error count is the
// scanner's: a file it cannot tokenize has an untrustworthy code number, and
// the caller reports that rather than a quiet approximation.
func codeCount(path string, data []byte) (int, int) {
	file := token.NewFileSet().AddFile(path, -1, len(data))
	scanErrors := 0
	var s scanner.Scanner
	// Mode 0 drops comments, which is the point: what remains is code.
	s.Init(file, data, func(token.Position, string) { scanErrors++ }, 0)
	lines := make(map[int]bool)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit == "\n" {
			// Inserted by the scanner at a line end. Its position is the
			// newline itself, so counting the line it spans would credit the
			// next line.
			continue
		}
		// Unadjusted: a //line directive renumbers Line, merging lines.
		start := file.PositionFor(pos, false).Line
		for line := start; line <= start+strings.Count(lit, "\n"); line++ {
			lines[line] = true
		}
	}
	return len(lines), scanErrors
}

func load(path string) (counts, error) {
	var c counts
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("parse %s: %w", path, err)
	}
	return c, nil
}

func report(c counts, saved string, asJSON bool) {
	if asJSON {
		printJSON(map[string]any{"mode": "loc-baseline", "counts": c, "record": saved, "convention": convention})
		return
	}
	fmt.Printf("--- loc baseline (%s) ---\n", c.Root)
	fmt.Printf("physical %d, code %d, production files %d, test files %d, generated files %d\n", c.Physical, c.Code, c.Files, c.TestFiles, c.GeneratedFiles)
	fmt.Println(convention)
	warn(c)
	if saved != "" {
		fmt.Printf("record: %s\n", saved)
	}
}

// compare returns the exit status: 0 when neither count grew, 1 when either did.
// A record of another directory is no baseline, so that exits 2 before counting.
func compare(before, now counts, asJSON bool) int {
	if before.Root != now.Root {
		fail(fmt.Sprintf("the recorded count is of %s, not %s; run loc-baseline and loc-diff on the same path", before.Root, now.Root))
	}
	physical, code, files := now.Physical-before.Physical, now.Code-before.Code, now.Files-before.Files
	pass := physical <= 0 && code <= 0
	added, removed := changedFiles(before, now)
	if asJSON {
		printJSON(map[string]any{
			"mode": "loc-diff", "root": now.Root, "before": before, "after": now,
			"delta":   map[string]int{"physical": physical, "code": code, "files": files},
			"added":   added,
			"removed": removed, "gate_pass": pass, "convention": convention,
		})
	} else {
		fmt.Printf("--- loc diff (%s) ---\n", now.Root)
		fmt.Printf("physical %d -> %d (%+d)\n", before.Physical, now.Physical, physical)
		fmt.Printf("code     %d -> %d (%+d)\n", before.Code, now.Code, code)
		fmt.Printf("files    %d -> %d (%+d)\n", before.Files, now.Files, files)
		if len(added) > 0 {
			fmt.Printf("added: %s\n", strings.Join(added, ", "))
		}
		if len(removed) > 0 {
			fmt.Printf("removed: %s\n", strings.Join(removed, ", "))
		}
		fmt.Println(convention)
		warn(now)
		if pass {
			fmt.Println("gate: PASS, neither production LOC count grew")
		} else {
			fmt.Println("gate: FAIL, a production LOC count grew")
			fmt.Println("Both counts gate: deleting a comment does not pay for a line of code,")
			fmt.Println("and documentation that explains a decision stays.")
		}
	}
	if pass {
		return 0
	}
	return 1
}

// changedFiles names the production files the two runs do not share, so a count
// that moved because a file appeared or disappeared says so.
func changedFiles(before, now counts) (added, removed []string) {
	was := map[string]bool{}
	for _, f := range before.Detail {
		was[f.Path] = true
	}
	is := map[string]bool{}
	for _, f := range now.Detail {
		is[f.Path] = true
		if !was[f.Path] {
			added = append(added, f.Path)
		}
	}
	for _, f := range before.Detail {
		if !is[f.Path] {
			removed = append(removed, f.Path)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

func warn(c counts) {
	if c.ScanErrors > 0 {
		fmt.Printf("warning: %d scanner error(s); the code count is unreliable until the package parses\n", c.ScanErrors)
	}
}

func printJSON(payload map[string]any) {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		fail(err.Error())
	}
	fmt.Println(string(data))
}
GOEOF
    # The counter runs here, so it builds for the host even when the caller
    # exported GOOS/GOARCH for the project: a binary for another platform does
    # not start.
    HOSTOS="" HOSTARCH=""
    if HOSTENV="$(cd "$LOC_WORK" && GOWORK=off GOFLAGS= go env GOHOSTOS GOHOSTARCH)"; then
        { read -r HOSTOS; read -r HOSTARCH; } <<< "$HOSTENV" || true
    fi
    if [[ -z "$HOSTOS" || -z "$HOSTARCH" ]]; then
        echo "error: go env GOHOSTOS GOHOSTARCH failed" >&2
        exit 2
    fi
    if ! (cd "$LOC_WORK" && GOWORK=off GOFLAGS= GOOS="$HOSTOS" GOARCH="$HOSTARCH" go build -o loc . >"$LOC_WORK/build.log" 2>&1); then
        echo "error: cannot build the LOC counter" >&2
        cat "$LOC_WORK/build.log" >&2
        exit 2
    fi
    LOC_ARGS=(-root "$LOC_ABS")
    $JSON_OUTPUT && LOC_ARGS+=(-json)
    if [[ "$MODE" == "loc-baseline" ]]; then
        LOC_ARGS+=(-save "$LOC_RECORD")
    else
        LOC_ARGS+=(-baseline "$LOC_RECORD")
    fi
    LOC_RC=0
    "$LOC_WORK/loc" "${LOC_ARGS[@]}" || LOC_RC=$?
    exit "$LOC_RC"
fi

# ------------------------------------------------------------------ diff mode
# A `go fix -diff` hunk is keyed by its file and its -/+ lines, without the
# @@ numbers or context, so a hunk the refactor only shifted keeps its key. A
# key that occurs more often after than at baseline is a modernization pending
# in code the refactor wrote or moved: go-linting's gate fails on such a hunk.
# Prints each new hunk, ending the output with one "new <n>" line.
AWK_FIX_NEW='
function flush() {
    if (body != "") { key = file "\t" body; if (hf == base) seen[key]++; else if (seen[key]-- <= 0) { n++; printf "%s", text } }
    body = ""; text = ""
}
FNR == 1 { flush(); file = "" }
/^--- / { flush(); file = $0; sub(/^--- /, "", file); sub(/ \(old\)$/, "", file); hdr = $0; next }
/^\+\+\+ / { hdr = hdr "\n" $0; next }
/^@@/ { flush(); hf = FILENAME; text = hdr "\n" $0 "\n"; next }
/^[-+]/ { body = body "\n" $0 }
{ if (text != "") text = text $0 "\n" }
END { flush(); printf "new %d\n", n }
'
if [[ "$MODE" == "diff" ]]; then
    if [[ ! -f "$OUT_DIR/baseline.summary" || ! -f "$OUT_DIR/after.summary" ]]; then
        echo "error: need both a baseline and an after run first" >&2
        exit 2
    fi
    DIFF_OUT="$(diff -u "$OUT_DIR/baseline.summary" "$OUT_DIR/after.summary" 2>&1)" && DIFF_RC=0 || DIFF_RC=1
    FIX_STATUS="unavailable"
    FIX_NEW_HUNKS=0
    FIX_NEW=""
    if [[ "$(cat "$OUT_DIR/baseline.fix.status" 2>/dev/null)" == ok && "$(cat "$OUT_DIR/after.fix.status" 2>/dev/null)" == ok ]]; then
        FIX_OUT="$(awk -v base="$OUT_DIR/baseline.fix.diff" "$AWK_FIX_NEW" "$OUT_DIR/baseline.fix.diff" "$OUT_DIR/after.fix.diff")"
        FIX_NEW_HUNKS="${FIX_OUT##*new }"
        FIX_NEW="${FIX_OUT%new *}"
        FIX_STATUS="pass"
        if [[ "$FIX_NEW_HUNKS" -gt 0 ]]; then
            FIX_STATUS="fail"
            DIFF_RC=1
            DIFF_OUT="${DIFF_OUT:+$DIFF_OUT
}go fix: $FIX_NEW_HUNKS hunk(s) not pending at baseline
$FIX_NEW"
        fi
    fi
    apply_limit "$DIFF_OUT"
    DISPLAY="$LIMITED_TEXT"
    IDENTICAL=$( [[ $DIFF_RC -eq 0 ]] && echo true || echo false )
    # Equal records of runs where no test passed (all skipped, or none) say
    # nothing about behavior: that is a finding, not a match.
    TESTS_PASSED="$(grep -c '^test .*: pass$' "$OUT_DIR/after.summary" || true)"
    [[ "$TESTS_PASSED" -gt 0 ]] || DIFF_RC=1
    if $JSON_OUTPUT; then
        printf '{"mode":"diff","identical":%s,"tests_passed":%d,"diff":"%s","truncated":%s,"fix":"%s","fix_new_hunks":%d}\n' \
            "$IDENTICAL" "$TESTS_PASSED" \
            "$(json_escape "$DISPLAY")" \
            "$($TRUNCATED && echo true || echo false)" \
            "$FIX_STATUS" "$FIX_NEW_HUNKS"
    elif [[ "$TESTS_PASSED" -eq 0 ]]; then
        [[ "$IDENTICAL" == true ]] || { echo "$DISPLAY"; echo; }
        echo "no test passed in the after run (all skipped, or none): the comparison shows nothing about behavior"
    elif [[ $DIFF_RC -eq 0 ]]; then
        echo "identical: recorded check results match, including any failures or skips"
        [[ "$FIX_STATUS" == pass ]] && echo "go fix: pass (no hunk pending that was not pending at baseline)"
    else
        echo "$DISPLAY"
        $TRUNCATED && echo "... (truncated at $LIMIT lines)"
        echo
        echo "Differences above may include new tests, resolved failures, or regressions."
        echo "Inspect the results; record equality alone does not establish behavior."
        [[ "$FIX_STATUS" == fail ]] && echo "A go fix hunk new since baseline lies in code this refactor wrote: the gate's fix check fails."
    fi
    if ! $JSON_OUTPUT && [[ "$FIX_STATUS" == unavailable ]]; then
        echo "go fix: unavailable (a run did not record a usable go fix -diff); run it directly"
    fi
    exit "$DIFF_RC"
fi

# --------------------------------------------------------- baseline / after
SUMMARY="$OUT_DIR/$MODE.summary"
LOG="$OUT_DIR/$MODE.log"
: >"$SUMMARY"
: >"$LOG"
FAILED=0

record() {
    echo "$1: $2" >>"$SUMMARY"
}

# The pattern is part of the record: a baseline of ./a and an after run of ./b
# must not compare equal because both happen to pass.
record target "$TARGET"

GO_VERSION="$(go version 2>/dev/null | awk '{print $3}')"
GO_DIRECTIVE="$(awk '/^go [0-9]/ {print $2; exit}' go.mod 2>/dev/null)"

# gofmt: report unformatted files by name so the summary diff is meaningful.
# The directories come from go list, so gofmt sees what ./... sees: not
# testdata/, vendor/, _ or . directories, or nested modules, and an import
# path pattern works too.
GOFMT_STATUS="skip"
if command -v gofmt &>/dev/null; then
    UNFORMATTED=""
    if GOFMT_DIRS="$(go list -e -f '{{.Dir}}' "$TARGET" 2>&1)"; then
        # One gofmt over every listed directory's files, not one per package.
        files=()
        while IFS= read -r d; do
            [[ -n "$d" ]] || continue
            for f in "$d"/*.go; do
                [[ -e "$f" ]] && files+=("$f")
            done
        done <<< "$GOFMT_DIRS"
        if [[ ${#files[@]} -gt 0 ]]; then
            UNFORMATTED="$(gofmt -l "${files[@]}" 2>&1 | sed -e "s|^$PWD/||" -e '/^$/d')"
        fi
    else
        UNFORMATTED="go list $TARGET failed: $GOFMT_DIRS"
    fi
    if [[ -z "$UNFORMATTED" ]]; then
        GOFMT_STATUS="pass"
    else
        GOFMT_STATUS="fail"
        FAILED=1
        echo "=== gofmt ===" >>"$LOG"
        echo "$UNFORMATTED" >>"$LOG"
    fi
fi
record gofmt "$GOFMT_STATUS"

run_step() {
    local name="$1"; shift
    echo "=== $name ===" >>"$LOG"
    if "$@" >>"$LOG" 2>&1; then
        record "$name" pass
        return 0
    fi
    record "$name" fail
    FAILED=1
    return 1
}

run_step build go build "$TARGET"
run_step vet go vet "$TARGET"

# Per-test verdicts go into the summary, keyed by package and test from
# `go test -json`: if a test disappears, moves to another package, starts being
# skipped, or starts failing, the baseline/after diff catches it. Package lines
# record which packages ran. Timings are not recorded because they vary per run.
AWK_TEST_VERDICTS='
function field(k) {
    if (!match($0, "\"" k "\":\"([^\"\\\\]|\\\\.)*\"")) return ""
    return substr($0, RSTART + length(k) + 4, RLENGTH - length(k) - 5)
}
/^\{/ {
    a = field("Action")
    if (a != "pass" && a != "fail" && a != "skip") next
    t = field("Test")
    if (t == "") print "package " field("Package") ": " a
    else print "test " field("Package") " " t ": " a
}
'
# The log keeps the readable -v text: each event's Output, decoded. Lines that
# are not JSON (the go command on stderr) pass through as they are.
AWK_TEST_LOG='
function hex(h,   i, v) {
    v = 0
    for (i = 1; i <= 4; i++) v = v * 16 + index("0123456789abcdef", tolower(substr(h, i, 1))) - 1
    return v
}
/^\{/ {
    if (!match($0, /"Output":"([^"\\]|\\.)*"/)) next
    s = substr($0, RSTART + 10, RLENGTH - 11)
    out = ""
    for (i = 1; i <= length(s); i++) {
        c = substr(s, i, 1)
        if (c == "\\") {
            c = substr(s, ++i, 1)
            if (c == "n") c = "\n"
            else if (c == "t") c = "\t"
            else if (c == "r") c = ""
            else if (c == "u") {
                v = hex(substr(s, i + 1, 4))
                c = (v > 0 && v < 128) ? sprintf("%c", v) : "\\u" substr(s, i + 1, 4)
                i += 4
            }
        }
        out = out c
    }
    printf "%s", out
    next
}
{ print }
'
echo "=== go test ===" >>"$LOG"
TEST_RAW="$OUT_DIR/$MODE.test.json"
TEST_STATUS="pass"
if ! go test -count=1 -timeout "$GO_TEST_TIMEOUT" -json "$TARGET" >"$TEST_RAW" 2>&1; then
    TEST_STATUS="fail"
    FAILED=1
fi
awk "$AWK_TEST_LOG" "$TEST_RAW" >>"$LOG" || true
TEST_VERDICTS="$(awk "$AWK_TEST_VERDICTS" "$TEST_RAW" 2>/dev/null | LC_ALL=C sort || true)"
[[ -z "$TEST_VERDICTS" ]] || printf '%s\n' "$TEST_VERDICTS" >>"$SUMMARY"
# A run whose tests all called t.Skip, or that has none, exits 0 without
# exercising anything: test and race are a skip to report, not a pass.
TESTS_PASSED="$(grep -c '^test .*: pass$' <<< "$TEST_VERDICTS" || true)"

# -race needs cgo everywhere but macOS, and a GOOS/GOARCH the race detector
# supports. Without either the go command refuses before building anything:
# the check could not run, which is a skip, not a red baseline.
echo "=== race ===" >>"$LOG"
RACE_STATUS="pass"
RACE_RAW="$OUT_DIR/$MODE.race.json"
if ! go test -count=1 -race -timeout "$GO_TEST_TIMEOUT" -json "$TARGET" >"$RACE_RAW" 2>&1; then
    if grep -q '^go: -race requires cgo' "$RACE_RAW"; then
        RACE_STATUS="skip (cgo unavailable)"
    elif grep -q '^-race is not supported on ' "$RACE_RAW"; then
        RACE_STATUS="skip (unsupported platform)"
    else
        RACE_STATUS="fail"
        FAILED=1
    fi
fi
awk "$AWK_TEST_LOG" "$RACE_RAW" >>"$LOG" || true
RACE_VERDICTS="$(awk "$AWK_TEST_VERDICTS" "$RACE_RAW" | LC_ALL=C sort)"
if [[ -n "$RACE_VERDICTS" ]]; then
    sed 's/^/race-/' <<< "$RACE_VERDICTS" >>"$SUMMARY"
fi
if [[ "$TEST_STATUS" == pass && "$TESTS_PASSED" -eq 0 ]]; then
    TEST_STATUS="skip (no test passed)"
fi
if [[ "$RACE_STATUS" == pass ]] && ! grep -q '^test .*: pass$' <<< "$RACE_VERDICTS"; then
    RACE_STATUS="skip (no test passed)"
fi
record test "$TEST_STATUS"
record race "$RACE_STATUS"

# Pending modernizations: excluded from the strict summary because a refactor
# is expected to reduce them, not hold them equal. The diff is kept, and the
# diff mode fails on a hunk that was not pending at baseline.
# `go fix -diff` exits 1 when the diff is non-empty, so exit 1 with a diff and
# no error on stderr is a count; any other failure means the check did not run.
# Package headers and skipped alternative fixes are notices, not errors.
FIX_PENDING="n/a"
FIX_RC=0
echo n/a >"$OUT_DIR/$MODE.fix.status"
FIX_ERR="$(go fix -diff "$TARGET" 2>&1 >"$OUT_DIR/$MODE.fix.diff")" || FIX_RC=$?
FIX_ERR="$(printf '%s\n' "$FIX_ERR" | grep -v -e '^# ' -e 'ignoring alternative fix' || true)"
if [[ $FIX_RC -eq 0 ]] || [[ $FIX_RC -eq 1 && -z "$FIX_ERR" && -s "$OUT_DIR/$MODE.fix.diff" ]]; then
    FIX_PENDING="$(wc -l <"$OUT_DIR/$MODE.fix.diff" | tr -d ' ')"
    echo ok >"$OUT_DIR/$MODE.fix.status"
elif [[ -n "$FIX_ERR" ]]; then
    printf '=== go fix -diff ===\n%s\n' "$FIX_ERR" >>"$LOG"
fi

run_refactor_lint() {
    local dir config status skills_dir
    local args=(run --allow-parallel-runners --issues-exit-code=1)
    # Match the linter's search from the working directory and the target.
    # A personal config in HOME is outside the project.
    for dir in . "${TARGET%/...}"; do
        [[ -d "$dir" ]] || continue
        status=0
        config="$(CDPATH= cd "$dir" && golangci-lint config path 2>&1)" || status=$?
        case "$status:$config" in
            1:|1:*"No config file detected"*|6:*"No config file detected"*) continue ;;
            0:*) ;;
            *)  # Keep configuration errors visible in the lint log.
                printf '%s\n' "$config" >&2
                return "$status"
                ;;
        esac
        [[ "$config" == /* ]] || config="$dir/$config"
        if [[ -n "${HOME:-}" && "$config" -ef "$HOME/${config##*/}" ]]; then
            continue
        fi
        golangci-lint "${args[@]}" "$TARGET"
        return $?
    done
    skills_dir="$(CDPATH= cd -P "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)" || return 2
    golangci-lint "${args[@]}" --config "$skills_dir/go-linting/assets/golangci.yml" "$TARGET"
}

# Printed when golangci-lint is missing, never run: the version is the one CI
# pins (GOLANGCI_LINT_VERSION in validate-skills.yml).
LINT_INSTALL="go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0"
LINT_FINDINGS="n/a"
LINT_STATUS="unavailable"
LINT_EXIT_CODE=null
LINT_LOG=""
if command -v golangci-lint &>/dev/null; then
    LINT_LOG="$OUT_DIR/$MODE.lint.raw"
    LINT_EXIT_CODE=0
    run_refactor_lint >"$LINT_LOG" 2>&1 || LINT_EXIT_CODE=$?
    cat "$LINT_LOG" >>"$LOG"
    LINT_COUNT="$(grep -cE '\.go:[0-9]+:[0-9]+:' "$LINT_LOG" 2>/dev/null || true)"
    if [[ "$LINT_EXIT_CODE" -eq 0 ]]; then
        LINT_STATUS="pass"
        LINT_FINDINGS="${LINT_COUNT:-0}"
    elif [[ "$LINT_EXIT_CODE" -eq 1 && "${LINT_COUNT:-0}" -gt 0 ]]; then
        LINT_STATUS="fail"
        LINT_FINDINGS="$LINT_COUNT"
    fi
fi

if $JSON_OUTPUT; then
    printf '{"mode":"%s","target":"%s","toolchain":"%s","go_directive":"%s","gofmt":"%s","race":"%s","summary_path":"%s","fix_pending_lines":"%s","lint_findings":"%s","lint_status":"%s","lint_exit_code":%s,"lint_log_path":"%s","passed":%s}\n' \
        "$MODE" "$(json_escape "$TARGET")" "$(json_escape "${GO_VERSION:-unknown}")" \
        "$(json_escape "${GO_DIRECTIVE:-none}")" "$GOFMT_STATUS" "$RACE_STATUS" \
        "$(json_escape "$SUMMARY")" "$FIX_PENDING" "$LINT_FINDINGS" \
        "$LINT_STATUS" "$LINT_EXIT_CODE" "$(json_escape "$LINT_LOG")" \
        "$( [[ $FAILED -eq 0 ]] && echo true || echo false )"
else
    echo "--- $MODE ($TARGET) ---"
    echo "toolchain: ${GO_VERSION:-unknown} / go.mod directive: ${GO_DIRECTIVE:-none}"
    apply_limit "$(cat "$SUMMARY")"
    printf '%s\n' "$LIMITED_TEXT"
    $TRUNCATED && echo "... (truncated at $LIMIT lines)"
    [[ "$TEST_STATUS" == skip* ]] && echo "no test passed: report test and race as skipped, not as pass"
    [[ "$RACE_STATUS" == skip* && "$TEST_STATUS" != skip* ]] && echo "race not run: report it as skipped, not as pass"
    echo "go fix pending: $FIX_PENDING diff lines (informational)"
    echo "lint: $LINT_STATUS; findings: $LINT_FINDINGS (informational)"
    if [[ -n "$LINT_LOG" ]]; then
        echo "lint exit: $LINT_EXIT_CODE; log: $LINT_LOG"
    else
        echo "lint unavailable: golangci-lint not found in PATH"
        echo "install: $LINT_INSTALL (this script does not run it)"
    fi
    echo "--- full log: $LOG ---"
    if [[ "$MODE" == "baseline" && "$FAILED" -eq 1 ]]; then
        echo
        echo "Baseline is red. Record known failures and continue independently" >&2
        echo "verifiable work; distinguish new failures before attributing them." >&2
    fi
fi

exit "$FAILED"
