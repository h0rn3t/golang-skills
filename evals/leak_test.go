package evals_test

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
)

// A validation eval measures whether the skills generalize only while the
// skill text does not carry the case itself. TestLeakValidationEvals flags a
// validation case whose prompt reappears in skills/go-*/SKILL.md or
// skills/go-*/references/*.md: shared word 5-grams (tokenized as the review's
// leak.py does) or identifiers that belong to the case's scenario rather than
// to Go. Only the prompt is compared: an expected answer that restates the
// owner skill's rule is the skill doing its job, while the prompt's names and
// wording in a skill example are the case answered in advance.
//
// Both signals count only what at most leakMaxFiles skill files carry. A
// phrase or name spread wider is house vocabulary (`if err != nil return`,
// ErrNotFound), not one case's scenario. A paraphrase that keeps the case's
// numbers or decisions but not its wording passes both signals; review case meaning separately.
const (
	leakShingle  = 5 // words per shingle
	leakMaxFiles = 2 // skill files a shingle or identifier may appear in and still count
	leakShingles = 3 // shared prompt shingles that flag a case
	leakIdents   = 2 // shared characteristic identifiers that flag a case
)

// Former validation cases 19, 31, 34–39, 57, 59, 63 and 70 moved to train.
// Independent replacements in that order are 110–121. Keep validation free
// of exceptions, including after future wording changes.
var (
	leakWord  = regexp.MustCompile(`[a-z0-9_.%<>=*/:+-]+`)
	leakIdent = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*`)
	mixedCaps = regexp.MustCompile(`[a-z0-9][A-Z]|[A-Z]{2}[a-z]`)
)

func TestLeakValidationEvals(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	var files []string
	for _, pattern := range []string{"skills/go-*/SKILL.md", "skills/go-*/references/*.md"} {
		matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			t.Fatalf("glob %s: %v", pattern, err)
		}
		files = append(files, matches...)
	}
	if len(files) == 0 {
		t.Fatal("no skill text found")
	}
	shingleFiles := map[string]int{}
	identFiles := map[string]int{}
	for _, f := range files {
		text := readFile(t, f)
		for s := range shingles(text) {
			shingleFiles[s]++
		}
		for id := range identifiers(text) {
			identFiles[id]++
		}
		// One line per file, so an evidence phrase never spans two files.
	}

	stdPkgs, stdNames := map[string]bool{}, map[string]bool{}
	for key := range apiIndex(t) {
		pkg, name, ok := strings.Cut(key, ".")
		if !ok {
			continue
		}
		// "syscall (linux-386)" is the syscall package on one platform.
		pkg, _, _ = strings.Cut(pkg, " ")
		stdPkgs[pkg] = true
		stdNames[name] = true
	}

	var evals struct {
		Quality []struct {
			ID     int    `json:"id"`
			Prompt string `json:"prompt"`
			Set    string `json:"set"`
		} `json:"quality_evals"`
	}
	readJSON(t, filepath.Join(root, "evals", "evals.json"), &evals)

	for _, ev := range evals.Quality {
		if ev.Set != "validation" {
			continue
		}
		var shared, ids []string
		for s := range shingles(ev.Prompt) {
			if n := shingleFiles[s]; n > 0 && n <= leakMaxFiles {
				shared = append(shared, s)
			}
		}
		for id := range identifiers(ev.Prompt) {
			if n := identFiles[id]; n > 0 && n <= leakMaxFiles && characteristic(id, stdPkgs, stdNames) {
				ids = append(ids, id)
			}
		}
		slices.Sort(shared)
		slices.Sort(ids)
		if leakDetected(len(shared), len(ids)) {
			t.Errorf("validation eval %d leaks into skill text: %d shared prompt %d-grams %q, %d characteristic identifiers %q; "+
				"reword the skill example, or move the case to train and write a fresh validation case",
				ev.ID, len(shared), leakShingle, shared, len(ids), ids)
		}
	}

}

// shingles returns the word 5-grams of text, lowercased and split as leak.py
// splits them.
func shingles(text string) map[string]bool {
	words := leakWord.FindAllString(strings.ToLower(text), -1)
	set := map[string]bool{}
	for i := 0; i+leakShingle <= len(words); i++ {
		set[strings.Join(words[i:i+leakShingle], " ")] = true
	}
	return set
}

// identifiers returns the identifiers and selector chains in text, as written.
func identifiers(text string) map[string]bool {
	set := map[string]bool{}
	for _, id := range leakIdent.FindAllString(text, -1) {
		set[id] = true
	}
	return set
}

// characteristic reports whether an identifier names part of a case's scenario
// rather than of Go: a mixedCaps name the standard library does not export
// (CreatedBy, byID), or an exported or mixedCaps selector on something other
// than a standard-library package that selects at least one name the library
// does not export (row.LocalID, otelslog.NewHandler). A selector on a value of
// a library type (r.URL.Query, client.Do) is Go, and so are file names
// (report.go) and prose (e.g).
func characteristic(id string, stdPkgs, stdNames map[string]bool) bool {
	parts := strings.Split(id, ".")
	if len(parts) == 1 {
		return mixedCaps.MatchString(id) && !stdNames[id]
	}
	last := parts[len(parts)-1]
	if stdPkgs[parts[0]] || !mixedCaps.MatchString(last) && !unicode.IsUpper(rune(last[0])) {
		return false
	}
	return slices.ContainsFunc(parts[1:], func(p string) bool { return !stdNames[p] })
}

func leakDetected(phrases, names int) bool {
	return phrases >= leakShingles || names >= leakIdents
}

func TestLeakControl(t *testing.T) {
	if !leakDetected(len(shingles("our catalog merged four branch codes before dispatch")), 0) ||
		!leakDetected(0, 2) || leakDetected(2, 1) {
		t.Fatal("validation overlap thresholds changed")
	}
}
