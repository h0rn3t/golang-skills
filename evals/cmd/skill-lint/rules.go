package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type finding struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	Rule      string `json:"rule"`
	Severity  string `json:"severity"`
	Message   string `json:"message"`
	Candidate bool   `json:"candidate"`

	phrase string // matched text, compared with exceptions
	offset int    // position in the block, orders findings on one line
}

// rule matches a fixed phrase. A candidate depends on meaning, so a person
// decides, and lintText drops it if its sentence states a condition.
type rule struct {
	id, severity string
	candidate    bool
	negatable    bool // "do not <phrase>" is good advice, not a finding
	pattern      *regexp.Regexp
	message      string
}

const repeatRule = "MW011"

var rules = []rule{
	{id: "MW001", severity: "Warning", negatable: true, message: "asks for more thinking, name the check or evidence instead",
		pattern: regexp.MustCompile(`(?i)\b(?:think\s+(?:harder|more\s+(?:carefully|deeply))|ultrathink|be\s+(?:very\s+|extremely\s+)?thorough)\b`)},
	{id: "MW002", severity: "Warning", message: "repeats without a limit, name the scope and stop condition",
		pattern: regexp.MustCompile(`(?i)\buntil\s+(?:(?:it|everything|the\s+\w+|all\s+\w+)\s+(?:is|are)\s+)?(?:clean|perfect)\b`)},
	{id: "MW003", severity: "Warning", negatable: true, message: "repeats a check without new evidence, name one check",
		pattern: regexp.MustCompile(`(?i)\b(?:double[-\s]+check(?:s|ed|ing)?|verify\s+(?:it\s+|everything\s+)?again)\b`)},
	{id: "MW004", severity: "Info", candidate: true, message: "may read many files without a condition",
		pattern: regexp.MustCompile(`(?i)\bread\s+(?:all|every|each|the\s+(?:whole|entire))\s+(?:[\w-]+\s+){0,3}?(?:files?|references?|codebase|repository|documentation|docs)\b`)},
	{id: "MW005", severity: "Warning", candidate: true, message: "may ask the user without a condition",
		pattern: regexp.MustCompile(`(?i)\b(?:ask\s+the\s+user|(?:ask|wait)\s+for\s+(?:confirmation|approval|permission)|wait\s+for\s+the\s+user|confirm\s+with\s+the\s+user|stop\s+and\s+ask)\b`)},
	{id: "MW006", severity: "Error", negatable: true, message: "asks for internal reasoning, ask for evidence instead",
		pattern: regexp.MustCompile(`(?i)\b(?:show|reveal|output|print|display|expose|include|write\s+out)\s+(?:(?:your|the|all)\s+)*(?:(?:your|internal|hidden|private)\s+(?:(?:full|complete|step-by-step)\s+)?(?:reasoning|thinking|thoughts?)|(?:full\s+|complete\s+)?(?:chain[-\s]+of[-\s]+thought|thought\s+process))\b`)},
	{id: "MW007", severity: "Warning", message: "adds emphasis, state the condition and the reason instead",
		pattern: regexp.MustCompile(`\b(?:EXTREMELY[-_\s]+IMPORTANT|YOU\s+MUST|ABSOLUTELY\s+MUST)\b`)},
	{id: "MW008", severity: "Info", negatable: true, message: "drops earlier context, say what to recheck",
		pattern: regexp.MustCompile(`(?i)\bstart(?:ing)?\s+fresh\b`)},
	{id: "MW009", severity: "Info", message: "gives a vague condition, name the observable fact",
		pattern: regexp.MustCompile(`(?i)\b(?:when|if)\s+in\s+doubt\b`)},
	{id: "MW010", severity: "Warning", candidate: true, message: "may use a tool without a condition",
		pattern: regexp.MustCompile(`(?i)\balways\s+(?:use|run|call|load|invoke)\s+(?:[\w-]+\s+){0,3}?(?:tools?|agents?|skills?|commands?|linters?|scripts?|tests?)\b`)},
	{id: repeatRule, severity: "Warning", candidate: true, message: "repeats every check, compare with the rules that reuse results",
		pattern: regexp.MustCompile(`(?i)\bre-?run\s+(?:everything|(?:all|every|the\s+(?:full|whole|entire))\s+(?:[\w-]+\s+){0,2}?(?:checks?|tests?|suite|gate|linters?))\b`)},
	{id: "MW012", severity: "Info", message: "depends on a model version",
		pattern: regexp.MustCompile(`(?i)\b(?:(?:claude[-\s]+)?(?:opus|sonnet|haiku|fable)[-\s]+\d+(?:[-.]\d+)*|gpt-\d+(?:\.\d+)*)\b`)},
}

var (
	negation  = regexp.MustCompile(`(?i)\b(?:never|not|don['’]t|avoid)\s+(?:[\w-]+\s+){0,2}$`)
	condition = regexp.MustCompile(`(?i)\b(?:if|when|whenever|where|unless|only|never|not|don['’]t)\b`)
	sentence  = regexp.MustCompile(`[.;!?]\s`)
)

func lintText(file, text string) []finding {
	var found []finding
	for _, b := range parseBlocks(text) {
		var inBlock []finding
		for _, r := range rules {
			if r.id == "MW012" && strings.HasPrefix(b.text, "Sources:") {
				continue // provenance names what was consulted
			}
			for _, at := range r.pattern.FindAllStringIndex(b.text, -1) {
				if r.negatable && negation.MatchString(b.text[:at[0]]) || r.candidate && condition.MatchString(sentenceAt(b.text, at)) {
					continue
				}
				phrase := strings.Join(strings.Fields(b.text[at[0]:at[1]]), " ")
				inBlock = append(inBlock, finding{
					File: file, Line: b.lines[at[0]], Rule: r.id, Severity: r.severity, Candidate: r.candidate,
					Message: fmt.Sprintf("%s: %q", r.message, phrase), phrase: phrase, offset: at[0],
				})
			}
		}
		slices.SortStableFunc(inBlock, func(a, b finding) int { return cmp.Compare(a.offset, b.offset) })
		found = append(found, inBlock...)
	}
	return found
}

// sentenceAt returns the sentence of text that contains the match.
func sentenceAt(text string, at []int) string {
	start, end := 0, len(text)
	if ends := sentence.FindAllStringIndex(text[:at[0]], -1); len(ends) > 0 {
		start = ends[len(ends)-1][1]
	}
	if next := sentence.FindStringIndex(text[at[1]:]); next != nil {
		end = at[1] + next[0]
	}
	return text[start:end]
}
