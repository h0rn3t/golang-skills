package main

// Поради про якість SKILL.md. Це кандидати: чи потрібна зміна, вирішує автор,
// тому вони не впливають на код виходу.

import (
	"regexp"
	"strings"
)

var (
	// appliesWhen — ознаки умови застосування в описі.
	appliesWhen = regexp.MustCompile(`(?i)\b(?:when|whenever|if|before|after|use\s+(?:for|to))\b`)
	// checkable — дія, результат якої можна перевірити; shell-команда не
	// обов'язкова.
	checkable = regexp.MustCompile(`(?i)\b(?:tests?|check(?:s|ed)?|verify|verifies|assert(?:s|ions?)?|confirm|compare|measure|run|reproduce|gate)\b`)
)

func adviseSkill(file, text string) []finding {
	var found []finding
	advise := func(line int, rule, message string) {
		found = append(found, finding{File: file, Line: line, Rule: rule, Severity: "Info", Candidate: true, Message: message})
	}
	lines := strings.Split(text, "\n")
	body, fences := 0, 0
	for i, line := range lines {
		if fences < 2 {
			if line == "---" {
				fences++
				body = i + 1
			} else if desc, ok := strings.CutPrefix(line, "description:"); ok {
				// Багаторядковий опис: продовження мають відступ.
				end := i + 1
				for end < len(lines) && strings.HasPrefix(lines[end], " ") {
					end++
				}
				desc += " " + strings.Join(lines[i+1:end], " ")
				if !appliesWhen.MatchString(desc) {
					advise(i+1, "SK001", `description gives no condition for use: say "Use when <observable task or file>"`)
				}
			}
		}
	}
	if fences < 2 {
		body = 0
	}
	if !checkable.MatchString(strings.Join(lines[body:], "\n")) {
		advise(body+1, "SK002", "no checkable action: name what to verify and how, such as a test of the response code")
	}
	return found
}
