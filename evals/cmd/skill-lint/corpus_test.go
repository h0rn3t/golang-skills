package main

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestWordingCorpus scores rule detection separately from candidate classification.
// Each row expects a single rule, a candidate (suffix ?), or no finding (-).
func TestWordingCorpus(t *testing.T) {
	data, err := os.ReadFile("testdata/wording.tsv")
	if err != nil {
		t.Fatal(err)
	}
	type counts struct{ tp, fp, fn int }
	scores := map[string]*counts{}
	for _, r := range rules {
		scores[r.id] = &counts{}
	}
	for i, row := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		want, text, ok := strings.Cut(row, "\t")
		id := strings.TrimSuffix(want, "?")
		if !ok || text == "" || (want != "-" && scores[id] == nil) {
			t.Fatalf("invalid row %d: %q", i+1, row)
		}
		var labels []string
		matched := false
		for _, f := range lintText("sample.md", text) {
			if f.Rule == id && !matched {
				scores[id].tp++
				matched = true
			} else {
				scores[f.Rule].fp++
			}
			label := f.Rule
			if f.Candidate {
				label += "?"
			}
			labels = append(labels, label)
		}
		if !matched && want != "-" {
			scores[id].fn++
		}
		if len(labels) == 0 {
			labels = []string{"-"}
		}
		if got := strings.Join(labels, ","); got != want {
			t.Errorf("row %d %q: got %s, want %s", i+1, text, got, want)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(scores)) {
		c := scores[id]
		if c.tp+c.fn == 0 {
			t.Errorf("no positive case for %s", id)
			continue
		}
		precision := float64(c.tp) / float64(max(1, c.tp+c.fp))
		recall := float64(c.tp) / float64(c.tp+c.fn)
		t.Logf("%s TP=%d FP=%d FN=%d precision=%.2f recall=%.2f", id, c.tp, c.fp, c.fn, precision, recall)
	}
}
