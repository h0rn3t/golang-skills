package evals_test

// Перевірки вибору скілів без моделі. Суперечливі очікування блокують;
// перетин описів — лише порада: спільні слова не означають активацію.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type triggerCase struct {
	Query     string   `json:"query"`
	Should    []string `json:"should_trigger"`
	ShouldNot []string `json:"should_not_trigger"`
}

// triggerConflicts знаходить однакові запити (пробіли нормалізовано, регістр
// ідентифікаторів збережено), де скіл водночас потрібен і заборонений.
// Негативний приклад, з порожнім should_trigger, забороняє будь-який скіл.
func triggerConflicts(cases []triggerCase) []string {
	var out []string
	byQuery := map[string][]int{}
	for i, c := range cases {
		query := strings.Join(strings.Fields(c.Query), " ")
		for _, j := range byQuery[query] {
			for _, pair := range [][2]int{{i, j}, {j, i}} {
				want, forbid := cases[pair[0]], cases[pair[1]]
				for _, skill := range want.Should {
					if len(forbid.Should) == 0 || slices.Contains(forbid.ShouldNot, skill) {
						out = append(out, fmt.Sprintf("trigger_evals[%d] requires and [%d] forbids %s for %q", pair[0], pair[1], skill, query))
					}
				}
			}
		}
		byQuery[query] = append(byQuery[query], i)
	}
	return out
}

var (
	termPattern = regexp.MustCompile(`[a-z][a-z0-9_]{3,}`)
	// Слова, що є майже в кожному описі чи запиті й нічого не розрізняють.
	commonTerms = strings.Fields("about after also before from function have into make should that their them then this use uses used using when with without which code write writing review reviewing service services package golang need needs does help some these please")
)

func terms(text string) []string {
	found := termPattern.FindAllString(strings.ToLower(text), -1)
	found = slices.DeleteFunc(found, func(s string) bool { return slices.Contains(commonTerms, s) })
	slices.Sort(found)
	return slices.Compact(found)
}

// descriptionOverlaps попереджає, коли опис скіла поза очікуваним набором
// має із запитом щонайменше три спільні терміни. Скіли з should_trigger —
// дозволена комбінація.
func descriptionOverlaps(cases []triggerCase, descriptions map[string]string) []string {
	var out []string
	names := make([]string, 0, len(descriptions))
	words := map[string][]string{}
	for name, desc := range descriptions {
		names = append(names, name)
		words[name] = terms(desc)
	}
	slices.Sort(names)
	for _, c := range cases {
		query := terms(c.Query)
		for _, name := range names {
			if slices.Contains(c.Should, name) {
				continue
			}
			var shared []string
			for _, term := range query {
				if slices.Contains(words[name], term) {
					shared = append(shared, term)
				}
			}
			if len(shared) >= 3 {
				out = append(out, fmt.Sprintf("%q: %s overlaps expected %v on %s", c.Query, name, c.Should, strings.Join(shared, ", ")))
			}
		}
	}
	return out
}

func TestTriggerExpectations(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("evals.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Trigger []triggerCase `json:"trigger_evals"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse evals.json: %v", err)
	}
	for _, conflict := range triggerConflicts(doc.Trigger) {
		t.Error(conflict)
	}
	descriptions := map[string]string{}
	for _, dir := range findSkillDirs(t) {
		content, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		name, desc, _ := parseFrontmatter(content)
		descriptions[name] = desc
	}
	for _, warning := range descriptionOverlaps(doc.Trigger, descriptions) {
		t.Log("warning: " + warning)
	}
}

func TestTriggerConflicts(t *testing.T) {
	t.Parallel()
	need := triggerCase{Query: "Close the Body", Should: []string{"go-http"}}
	for _, tt := range []struct {
		name  string
		other triggerCase
		want  int
	}{
		{"required and forbidden", triggerCase{Query: "Close  the\nBody", Should: []string{"go-testing"}, ShouldNot: []string{"go-http"}}, 1},
		{"negative query", triggerCase{Query: "Close the Body"}, 1},
		{"other identifier case", triggerCase{Query: "Close the body"}, 0},
		{"allowed combination", triggerCase{Query: "Close the Body", Should: []string{"go-http", "go-testing"}}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := triggerConflicts([]triggerCase{need, tt.other})
			if len(got) != tt.want {
				t.Fatalf("conflicts = %q, want %d", got, tt.want)
			}
			if tt.want > 0 && (!strings.Contains(got[0], "[0]") || !strings.Contains(got[0], "[1]") || !strings.Contains(got[0], "go-http")) {
				t.Errorf("conflict %q must name both cases and the skill", got[0])
			}
		})
	}
}

func TestDescriptionOverlaps(t *testing.T) {
	t.Parallel()
	descriptions := map[string]string{
		"go-http":    "Use for HTTP handler timeouts and request decoding.",
		"go-context": "Use for request timeouts, cancellation and handler deadlines.",
	}
	c := triggerCase{Query: "Fix request timeouts in the handler", Should: []string{"go-http"}}
	want := []string{`"Fix request timeouts in the handler": go-context overlaps expected [go-http] on handler, request, timeouts`}
	if got := descriptionOverlaps([]triggerCase{c}, descriptions); !slices.Equal(got, want) {
		t.Errorf("warnings = %q, want %q", got, want)
	}
	c.Should = []string{"go-http", "go-context"}
	if got := descriptionOverlaps([]triggerCase{c}, descriptions); len(got) != 0 {
		t.Errorf("allowed combination warns: %q", got)
	}
}
