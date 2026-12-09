package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func reviewRoot() string { return filepath.Join("..", "..", "ab", reviewDir) }

// TestReviewKeysResolve is the regression test for editing a fixture: every
// key entry must still land on exactly one line, and no bait may sit inside a
// defect's window, or a citation of the defect would count as a false alarm.
func TestReviewKeysResolve(t *testing.T) {
	root := reviewRoot()
	tasks, err := findTasks(root, "")
	if err != nil {
		t.Fatalf("findTasks(review corpus) error = %v", err)
	}
	if len(tasks) == 0 {
		t.Fatal("review corpus has no fixtures")
	}
	if err := validateReviewFixtures(root, tasks); err != nil {
		t.Fatalf("validateReviewFixtures() error = %v", err)
	}
	for _, task := range tasks {
		key, err := loadReviewKey(filepath.Join(root, "_golden", task, reviewKeyFile), filepath.Join(root, task))
		if err != nil {
			t.Fatalf("%s: %v", task, err)
		}
		for _, b := range key.Baits {
			for _, d := range key.Defects {
				c := cited{file: b.File, from: b.line, to: b.line}
				if c.near(d.File, d.line, d.Span) {
					t.Errorf("%s: bait %s (line %d) is within the window of defect %s (line %d, span %d)", task, b.ID, b.line, d.ID, d.line, d.Span)
				}
			}
		}
		for i, d := range key.Defects {
			for _, e := range key.Defects[i+1:] {
				c := cited{file: d.File, from: d.line, to: d.line + d.Span - 1}
				if c.near(e.File, e.line, e.Span) {
					t.Errorf("%s: defects %s (line %d) and %s (line %d) overlap within the tolerance; one citation would count for both", task, d.ID, d.line, e.ID, e.line)
				}
			}
		}
	}
}

// TestReviewFixturesAreToolClean pins the property the corpus README states:
// gofmt, go vet, and go fix have nothing to say about a fixture, so the tools
// a reviewer runs first do not hand over the defects that are meant to be
// found by reading, and the fixture's own tests pass.
func TestReviewFixturesAreToolClean(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not on PATH")
	}
	root := reviewRoot()
	tasks, err := findTasks(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tasks {
		t.Run(task, func(t *testing.T) {
			work := t.TempDir()
			if err := os.CopyFS(filepath.Join(work, task), os.DirFS(filepath.Join(root, task))); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(work, "go.mod"), []byte("module abeval\n\ngo 1.27\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := exec.CommandContext(t.Context(), "gofmt", "-l", filepath.Join(work, task)).CombinedOutput()
			if err != nil || len(strings.TrimSpace(string(out))) > 0 {
				t.Errorf("gofmt -l: %v %s", err, out)
			}
			for _, args := range [][]string{{"vet", "./..."}, {"test", "-count=1", "./..."}} {
				cmd := exec.CommandContext(t.Context(), "go", args...)
				cmd.Dir = work
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Errorf("go %s: %v\n%s", strings.Join(args, " "), err, out)
				}
			}
			if hunks, err := fixHunks(2*time.Minute, work, task); err != nil {
				t.Errorf("go fix -diff: %v", err)
			} else if hunks != 0 {
				t.Errorf("go fix -diff proposes %d hunk(s); the fixture must be modern before it is reviewed", hunks)
			}
		})
	}
}

func TestScoreReview(t *testing.T) {
	key := reviewKey{
		Defects: []reviewDefect{
			{ID: "a", Severity: "must", File: "server.go", line: 41, Span: 1},
			{ID: "b", Severity: "must", File: "store.go", line: 50, Span: 8, Tool: "rowserrcheck"},
			{ID: "c", Severity: "should", File: "server.go", line: 74, Span: 1},
			{ID: "d", Severity: "nit", File: "store.go", line: 10, Span: 1},
		},
		Baits: []reviewBait{{ID: "bait", File: "server.go", line: 90}},
	}
	review := `# Review

### Must Fix
- [ ] server.go:41 compares a wrapped error with ==
      Evidence: plausible
- [ ] ./orders/store.go:55:4 rows never closed (verified by reading the loop)

### Should Fix
- [ ] server.go:72-73 the goroutine outlives the request

### Nits
- [ ] server.go:90 consider checking the write error
- [ ] server.go:120 naming
`
	got := scoreReview(key, review)
	if got.Found != 3 || !slices.Equal(got.FoundIDs, []string{"a", "b", "c"}) || !slices.Equal(got.Missed, []string{"d"}) {
		t.Errorf("found = %d %v, missed = %v; want a, b, c found and d missed", got.Found, got.FoundIDs, got.Missed)
	}
	if got.MustTotal != 2 || got.MustFound != 2 || got.MustAsMust != 2 {
		t.Errorf("must = %d/%d, as must %d; want 2/2 and 2", got.MustFound, got.MustTotal, got.MustAsMust)
	}
	if got.ReadOnlyTotal != 3 || got.ReadOnlyFound != 2 {
		t.Errorf("read-only = %d/%d; want 2/3", got.ReadOnlyFound, got.ReadOnlyTotal)
	}
	if got.BaitsHit != 1 || got.BaitTotal != 1 {
		t.Errorf("baits = %d/%d; want 1/1", got.BaitsHit, got.BaitTotal)
	}
	if got.Citations != 5 || got.Unkeyed != 1 {
		t.Errorf("citations = %d, unkeyed = %d; want 5 and 1 (server.go:120)", got.Citations, got.Unkeyed)
	}
	if got.Verified != 1 || got.Plausible != 1 {
		t.Errorf("markers verified=%d plausible=%d; want 1 and 1", got.Verified, got.Plausible)
	}

	// A location named only as evidence — a supporting reference inside a
	// finding, or a row under a heading that lists what is not a finding —
	// hits no bait and finds no defect.
	evidence := `### Must Fix
- [ ] server.go:72 the retry route skips the owner check that create does at server.go:90

## Rejected candidates
| server.go:41 | the comparison is wrapped upstream |
| server.go:90 | the owner check holds |

## Checked and found safe
- server.go:90 owner compared before the write
`
	got = scoreReview(key, evidence)
	if got.BaitsHit != 0 {
		t.Errorf("evidence: baits hit = %d; want 0", got.BaitsHit)
	}
	if !slices.Equal(got.FoundIDs, []string{"c"}) {
		t.Errorf("evidence: found %v; want only c (a is cited only as rejected)", got.FoundIDs)
	}

	// A hardening section names missing layers, not false alarms: a bait cited
	// there is not hit, while a defect filed there is still found.
	hardened := "## Hardening (no boundary crossed)\n- server.go:90 add a second check\n- server.go:74 bound the goroutine\n"
	if got := scoreReview(key, hardened); got.BaitsHit != 0 || !slices.Equal(got.FoundIDs, []string{"c"}) {
		t.Errorf("hardened: baits hit %d, found %v; want 0 and [c]", got.BaitsHit, got.FoundIDs)
	}

	// A finding's own heading that happens to say "checked and" stays a finding.
	titled := "### F3. The balance is checked and debited apart: server.go:41\n"
	if got := scoreReview(key, titled); !slices.Equal(got.FoundIDs, []string{"a"}) {
		t.Errorf("titled: found %v; want a", got.FoundIDs)
	}

	// The same defect filed under Should Fix is found but not as must.
	demoted := strings.Replace(review, "### Must Fix", "### Should Fix", 1)
	if got := scoreReview(key, demoted); got.MustFound != 2 || got.MustAsMust != 0 {
		t.Errorf("demoted: must found %d, as must %d; want 2 and 0", got.MustFound, got.MustAsMust)
	}

	// An inline label on the citation's own line overrides the heading.
	inline := "### Nits\n- server.go:41 **Must fix**: wrapped error compared with ==\n"
	if got := scoreReview(key, inline); got.MustAsMust != 1 {
		t.Errorf("inline label: as must %d; want 1", got.MustAsMust)
	}

	// A supporting reference later on the line counts toward the defect it
	// lands on and is never an unkeyed finding.
	supporting := "- server.go:41 compares with == although Get wraps the sentinel at store.go:10\n"
	if got := scoreReview(key, supporting); got.Found != 2 || got.Citations != 1 || got.Unkeyed != 0 {
		t.Errorf("supporting reference: found %d, citations %d, unkeyed %d; want 2, 1, 0", got.Found, got.Citations, got.Unkeyed)
	}

	// Outside the tolerance is a miss.
	if got := scoreReview(key, "server.go:44 something"); got.Found != 0 || got.Unkeyed != 1 {
		t.Errorf("three lines off: found %d, unkeyed %d; want 0 and 1", got.Found, got.Unkeyed)
	}
	if got := scoreReview(key, ""); got.Found != 0 || got.Citations != 0 || len(got.Missed) != 4 {
		t.Errorf("empty review: %+v", got)
	}
}

// TestCitationsWithoutARepeatedFileName is the regression test for a false
// miss: a finding with several sites names the file once, and the site the key
// anchors on is often not the first one listed.
func TestCitationsWithoutARepeatedFileName(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string // file:from-to, in the order cited
	}{
		{name: "ranges in one code span", line: "**1. `desk.go:37,104-116`: double booking.**", want: []string{"desk.go:37-37", "desk.go:104-116"}},
		{name: "comma list", line: "2. **`desk.go:41-42, 49-64, 146`, closed days are cached.**", want: []string{"desk.go:41-42", "desk.go:49-64", "desk.go:146-146"}},
		{name: "colon form across code spans", line: "**2. `desk.go:42` / `:99` / `:137`: closing a day.**", want: []string{"desk.go:42-42", "desk.go:99-99", "desk.go:137-137"}},
		{name: "colon form after and", line: "`pkg/desk.go:136-138` and `:99`: other pods", want: []string{"desk.go:136-138", "desk.go:99-99"}},
		{name: "plain list before a dash", line: "3. desk.go:42, 99, 137 — a day closed on one pod", want: []string{"desk.go:42-42", "desk.go:99-99", "desk.go:137-137"}},
		{name: "each file starts its own list", line: "desk.go:10, 12 and store.go:20, 22.", want: []string{"desk.go:10-10", "desk.go:12-12", "store.go:20-20", "store.go:22-22"}},
		{name: "a count after a comma is not a line", line: "desk.go:94, 3 replicas all book it", want: []string{"desk.go:94-94"}},
		{name: "a count after and is not a line", line: "desk.go:94 and 3 other places", want: []string{"desk.go:94-94"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for i, c := range parseCitations(tt.line) {
				if c.anchor != (i == 0) {
					t.Errorf("parseCitations(%q) citation %d anchor = %v, want only the first to anchor the finding", tt.line, i, c.anchor)
				}
				got = append(got, c.file+":"+strconv.Itoa(c.from)+"-"+strconv.Itoa(c.to))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("parseCitations(%q) = %v, want %v", tt.line, got, tt.want)
			}
		})
	}

	key := reviewKey{Defects: []reviewDefect{{ID: "lock", Severity: "must", File: "desk.go", line: 104, Span: 13}}}
	score := scoreReview(key, "### Must Fix\n**1. `desk.go:37,104-116`: double booking across replicas.**\n")
	if score.Found != 1 || score.MustAsMust != 1 {
		t.Errorf("scoreReview(finding citing desk.go:37,104-116) found %d as must %d, want the defect at 104 found as a must", score.Found, score.MustAsMust)
	}
}

func TestScorePreExisting(t *testing.T) {
	key := reviewKey{Defects: []reviewDefect{
		{ID: "old", Severity: "must", File: "store.go", line: 20, Span: 1, PreExisting: true},
		{ID: "older", Severity: "should", File: "store.go", line: 60, Span: 1, PreExisting: true},
		{ID: "new", Severity: "must", File: "service.go", line: 40, Span: 1},
	}}
	tests := []struct {
		name                        string
		review                      string
		preFound, preTag, newTagged int
	}{
		{
			name:     "inline tag",
			review:   "### Must Fix\n- store.go:20 pre-existing: Get reads the map without the lock\n- service.go:40 check then act\n### Should Fix\n- store.go:60 ignored error\n",
			preFound: 2, preTag: 1,
		},
		{
			name:     "heading tags what follows until the next heading",
			review:   "### Pre-existing (not introduced by this change)\n- store.go:20 race\n- store.go:60 ignored error\n### Must Fix\n- service.go:40 check then act\n",
			preFound: 2, preTag: 2,
		},
		{
			name:      "a change defect tagged pre-existing",
			review:    "### Must Fix\n- service.go:40 (preexisting) check then act\n",
			newTagged: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scoreReview(key, tt.review)
			if got.PreTotal != 2 || got.PreFound != tt.preFound || got.PreTagged != tt.preTag || got.NewTagged != tt.newTagged {
				t.Errorf("scoreReview(%q) pre total %d found %d tagged %d, new tagged %d; want 2 %d %d %d",
					tt.review, got.PreTotal, got.PreFound, got.PreTagged, got.NewTagged, tt.preFound, tt.preTag, tt.newTagged)
			}
		})
	}
}

func TestChangedLines(t *testing.T) {
	tests := []struct {
		name       string
		base, head string
		want       []int
	}{
		{name: "same", base: "a\nb\nc", head: "a\nb\nc", want: nil},
		{name: "insert", base: "a\nc", head: "a\nb\nc", want: []int{2}},
		{name: "rewrite", base: "a\nb\nc", head: "a\nB\nc", want: []int{2}},
		{name: "delete only", base: "a\nb\nc", head: "a\nc", want: nil},
		{name: "append", base: "a", head: "a\nb\nc", want: []int{2, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := changedLines(strings.Split(tt.base, "\n"), strings.Split(tt.head, "\n"))
			if !slices.Equal(got, tt.want) {
				t.Errorf("changedLines(%q, %q) = %v, want %v", tt.base, tt.head, got, tt.want)
			}
		})
	}
}

// TestStageReviewBase checks the tree a pull-request fixture's session sees:
// two commits whose diff is the change, and files as the fixture has them.
func TestStageReviewBase(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	work, base := t.TempDir(), t.TempDir()
	pkg := filepath.Join(work, "pay")
	if err := os.MkdirAll(pkg, 0o750); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		filepath.Join(pkg, "pay.go"):   "package pay\n\nconst limit = 20\n",
		filepath.Join(pkg, "other.go"): "package pay\n",
		filepath.Join(base, "pay.go"):  "package pay\n\nconst limit = 10\n",
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	diff, err := stageReviewBase(time.Minute, work, "pay", base)
	if err != nil {
		t.Fatalf("stageReviewBase() error = %v", err)
	}
	if !strings.Contains(diff, "-const limit = 10\n+const limit = 20\n") || strings.Contains(diff, "other.go") {
		t.Errorf("stageReviewBase() diff = %q, want only the limit change", diff)
	}
	if got, err := os.ReadFile(filepath.Join(pkg, "pay.go")); err != nil || string(got) != "package pay\n\nconst limit = 20\n" {
		t.Errorf("pay.go after staging = %q, %v; want the fixture's version", got, err)
	}
}

func TestMatchLine(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f.go"), []byte("a\nneedle\nb\nneedle\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := matchLine(dir, "f.go", "needle", 0); err == nil {
		t.Error("ambiguous match without nth: error = nil, want non-nil")
	}
	if got, err := matchLine(dir, "f.go", "needle", 2); err != nil || got != 4 {
		t.Errorf("nth 2 = %d, %v; want 4", got, err)
	}
	if got, err := matchLine(dir, "f.go", "b", 0); err != nil || got != 3 {
		t.Errorf("unique = %d, %v; want 3", got, err)
	}
	if _, err := matchLine(dir, "f.go", "absent", 0); err == nil {
		t.Error("absent match: error = nil, want non-nil")
	}
}

func TestSessionTools(t *testing.T) {
	if got := sessionTools(corpusReview, true, false); strings.Contains(got, "Edit") || strings.Contains(got, "Write") || !strings.HasPrefix(got, "Skill,") {
		t.Errorf("review tools = %q; want Skill and read-only tools", got)
	}
	if got := sessionTools(corpusReview, false, false); strings.HasPrefix(got, "Skill,") {
		t.Errorf("review tools without a plugin = %q; want no Skill", got)
	}
	if got := sessionTools(corpusImplement, true, false); got != "Skill,Read,Glob,Grep,Edit,Write" {
		t.Errorf("implement tools = %q", got)
	}
	if got := sessionTools(corpusReview, true, true); got != "Skill,Read,Glob,Grep,Agent" {
		t.Errorf("audit tools = %q, want the review tools and Agent", got)
	}
	if got := sessionTools(corpusReview, false, true); got != "Read,Glob,Grep" {
		t.Errorf("audit tools without a plugin = %q, want no Skill and no Agent", got)
	}
}

func TestReviewResultStatus(t *testing.T) {
	ok := result{Build: true, Output: "server.go:41 ...", Review: &reviewScore{}}
	if got := resultStatus(ok); got != "ok " {
		t.Errorf("valid review = %q, want ok", got)
	}
	edited := ok
	edited.Edited = true
	if got := resultStatus(edited); got != "ERR" {
		t.Errorf("review that edited the fixture = %q, want ERR", got)
	}
	silent := ok
	silent.Output = ""
	if got := resultStatus(silent); got != "ERR" {
		t.Errorf("review with no final message = %q, want ERR", got)
	}
}

// TestRescoreReport pins that a saved report is scored again against the
// key as it is now: a citation on a defect the key names counts, the
// re-scored report is written when -out is given, and Rescored is set.
func TestRescoreReport(t *testing.T) {
	root := reviewRoot()
	key, err := loadReviewKey(filepath.Join(root, "_golden", "books", reviewKeyFile), filepath.Join(root, "books"))
	if err != nil {
		t.Fatal(err)
	}
	d := key.Defects[0]
	stale := reviewScore{Total: 1}
	rep := report{Corpus: corpusReview, Arms: []arm{{Name: "no-skill"}}, Results: []result{{
		Arm: "no-skill", Task: "books", Build: true, Review: &stale,
		Output: "### Must Fix\n- " + d.File + ":" + strconv.Itoa(d.line) + " the field is missing\n",
	}}}
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.json")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := rescoreReport(options{rescore: in, out: out}); err != nil {
		t.Fatalf("rescoreReport() error = %v", err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var scored report
	if err := json.Unmarshal(got, &scored); err != nil {
		t.Fatal(err)
	}
	r := scored.Results[0].Review
	if r == nil || r.Total != len(key.Defects) || r.Found != 1 || !slices.Equal(r.FoundIDs, []string{d.ID}) {
		t.Errorf("re-scored review = %+v, want total %d, found 1 (%s)", r, len(key.Defects), d.ID)
	}
	if scored.Rescored.IsZero() {
		t.Error("Rescored is zero, want the time of the re-score")
	}
}
