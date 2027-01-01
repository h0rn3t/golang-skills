package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The prompt patterns read Ukrainian and Russian as well as English. RE2's
// \b and \w are ASCII-only, so word boundaries are spelled out: wb before a
// word, we after it, and w for one word character.
const (
	w  = `[\pL\pN_]`
	wb = `(?:^|[^\pL\pN_])`
	we = `(?:[^\pL\pN_]|$)`
)

// words compiles a case-insensitive alternation that must stand as whole
// words; `\w` in alts is a Unicode word character.
func words(alts string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)` + wb + `(?:` + strings.ReplaceAll(alts, `\w`, w) + `)` + we)
}

// wordStart is words without the closing boundary: the alternation may run on
// into a longer word.
func wordStart(alts string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)` + wb + `(?:` + strings.ReplaceAll(alts, `\w`, w) + `)`)
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// stripHostTags removes the context an IDE host or a subagent report adds to
// the prompt: <ide_opened_file>…</ide_opened_file>, <ide_selection>, and, with
// agentMessages, <agent-message>. Only the words the user typed are classified.
func stripHostTags(prompt string, agentMessages bool) string {
	open := regexp.MustCompile(`<(ide_[a-z_]+)\b[^>]*>`)
	if agentMessages {
		open = regexp.MustCompile(`<(ide_[a-z_]+|agent-message)\b[^>]*>`)
	}
	var b strings.Builder
	last, from := 0, 0
	for from < len(prompt) {
		loc := open.FindStringSubmatchIndex(prompt[from:])
		if loc == nil {
			break
		}
		start, tagEnd := from+loc[0], from+loc[1]
		closing := "</" + prompt[from+loc[2]:from+loc[3]] + ">"
		end := strings.Index(prompt[tagEnd:], closing)
		if end < 0 {
			from = start + 1
			continue
		}
		b.WriteString(prompt[last:start])
		b.WriteByte(' ')
		last = tagEnd + end + len(closing)
		from = last
	}
	b.WriteString(prompt[last:])
	return b.String()
}

var (
	ladderSlash = regexp.MustCompile(`^\s*/(?:[\pL\pN_.-]+:)?go-code\s+(lite|full|ultra)` + we)
	ladderWord  = regexp.MustCompile(`(?i)` + wb + `(?:(lite|full|ultra)[ -]mode|режим\s+(lite|full|ultra))` + we)
)

// ladderParse prints the event, the session, and a restraint level the
// prompt sets (or an empty line) for go-restraint-ladder.sh; nothing when the
// hook has nothing to say.
func ladderParse() {
	d, ok := readEvent()
	if !ok {
		return
	}
	eventName := d.str("hook_event_name")
	word := ""
	switch eventName {
	case "UserPromptSubmit":
		prompt, ok := d["prompt"].(string)
		if !ok {
			return
		}
		// IDE context is not the user typing a level word, and a prefix of it
		// would hide a leading /go-code. `/go-code-refactor ultra` sets
		// nothing: a refactor runs at full.
		prompt = stripHostTags(prompt, false)
		m := ladderSlash.FindStringSubmatch(prompt)
		if m == nil {
			m = ladderWord.FindStringSubmatch(prompt)
		}
		if m == nil {
			return
		}
		for _, g := range m[1:] {
			if g != "" {
				word = strings.ToLower(g)
				break
			}
		}
	case "SessionStart", "SubagentStart":
		if skippedAgent(d.str("agent_type")) || !hasGoFiles(d.str("cwd")) {
			return
		}
	default:
		return
	}
	fmt.Println(eventName)
	fmt.Println(oneLine(d.sessionID()))
	fmt.Println(word)
}

// subagentParse prints three lines for go-subagent-routing.sh: the event when
// the hook should print its note (a session or a Go-writing subagent starting
// in a directory with Go), else an empty line; the session id; and the
// SessionStart source (startup, resume, clear, compact). The session and the
// source are printed without the note too: a compaction is recorded whatever
// the directory holds.
func subagentParse() {
	d, ok := readEvent()
	if !ok {
		return
	}
	eventName := pick(d.str("hook_event_name") != "", d.str("hook_event_name"), "SubagentStart")
	if eventName != "SubagentStart" && eventName != "SessionStart" {
		return
	}
	note := eventName
	// SessionStart has no agent; the filter is only for a subagent.
	if (eventName == "SubagentStart" && skippedAgent(d.str("agent_type"))) || !hasGoFiles(d.str("cwd")) {
		note = ""
	}
	source := ""
	if eventName == "SessionStart" {
		source = d.str("source")
	}
	fmt.Println(note)
	fmt.Println(oneLine(d.sessionID()))
	fmt.Println(oneLine(source))
}

var (
	slashRouter = regexp.MustCompile(`^\s*/(?:[A-Za-z0-9_.-]+:)?(go-code-refactor|go-code-review|go-code)` + we)
	namespace   = regexp.MustCompile(`^[A-Za-z0-9_.-]+:`)

	// `implement` counts as a verb only: "one implementation" in a design
	// question is not new code.
	newCode = words(`implement(?:s|ed|ing)?|write|add|create|build|stub\w*|not implemented|fill in|` +
		`реаліз\w*|реализ\w*|напиш\w*|напис\w*|дода\w*|добав\w*|створ\w*|созда\w*|допиш\w*|заполн\w*`)
	// Bare "slow" asks why, not for a change; "optimistic" and
	// "high-performance" are not requests.
	speedRequest = words(`faster|speed\s+(?:\w+\s+){0,3}?up|speed-?up|optimi[sz](?:e|es|ed|ing|ation)|` +
		`(?:reduce|cut|lower)\s+(?:the\s+|its\s+)?(?:latency|allocations?|allocs|cpu\s+time|memory\s+use)|` +
		`allocate\s+less|fewer\s+allocations|прискор\w*|оптиміз\w*|ускор\w*|оптимиз\w*`)
	humanLanguage = wordStart(`english|ukrainian|russian|german|french|spanish|polish|` +
		`англ\w*|українськ\w*|російськ\w*|німецьк\w*|русск\w*|украинск\w*|немецк\w*`)
	proofread = words(`grammar|proofread\w*`)
	translate = wordStart(`translat\w*|переклад\w*|перекла\w*|перевед\w*|перевод\w*`)
	codeNoun  = words(`function\w?|func|method\w?|package\w?|handler\w?|endpoint\w?|struct\w?|interface\w?|type\w?|` +
		`test\w*|stub\w?|bug\w?|panic|бод[иі]\w*|функці\w*|метод\w*|пакет\w*|хендлер\w*|обробник\w*|` +
		`структур\w*|інтерфейс\w*|тест\w*|заглушк\w*|баг\w*|функци\w*|обработчик\w*|эндпоинт\w*`)
	refactorWords = words(`refactor\w*|clean(?:\s|-)?up|simplif\w*|restructur\w*|moderni[sz]\w*|tidy(?:\s|-)?up|reads? better|` +
		`messy|mess|bloated|over-?engineer\w*|over-?abstract\w*|dead code|too long|hard to follow|monolith\w*|modulari[sz]\w*|` +
		`(?:more\s+|make\s+(?:it|this|the\s+code)\s+)readable|readability|unreadable|` +
		`split(?:ting)?\s+(?:this|the|that|it)\s+(?:[\pL\pN_-]+\s+)?(?:function|method|file|package|handler|type|struct)\w*|` +
		`into\s+smaller\s+(?:ones|functions|methods|pieces|parts|files|packages)|` +
		`extract\w*\s+(?:an?\s+|the\s+)?(?:helper|function|method|interface|package|type)|` +
		`(?:от|від)?рефактор\w*|спрост\w*|упрост\w*|почист\w*|переструктур\w*|модерніз\w*|модерниз\w*|монол[иі]т\w*|модуляриз\w*`)
	// An audit for what can stop existing is the over-engineering audit of
	// go-code-refactor (docs/RULE_OWNERSHIP.md), not a review.
	subtract = words(`over-?engineer\w*|over-?abstract\w*|dead code|what (?:can|could|should) (?:we|i|be) (?:delete|remove|cut)\w*`)
	edit     = words(`implement(?:s|ed|ing)?|write|add|create|make|fix\w*|bug\w*|stub\w*|not implemented|fill in|` +
		`реаліз\w*|реализ\w*|напиш\w*|напис\w*|дода\w*|добав\w*|виправ\w*|исправ\w*|створ\w*|созда\w*|зроби|сделай|баг\w*|` +
		`почин\w*|поправ\w*|допиш\w*|заполн\w*`)
	navigate = words(`explain|find|locate|where|who calls|how does|show|trace|understand|` +
		`поясн\w*|объясн\w*|знайд\w*|найд\w*|покаж\w*|де|где|хто виклика\w*|кто вызыва\w*|` +
		`як працю\w*|как работа\w*`)
	readOnlyRequest = regexp.MustCompile(`(?i)(^\s*read[- ]only\s*[:,.]|\b(?:do not edit|without editing|no edits)\b)`)
	questionStart   = regexp.MustCompile(`(?i)^\s*(?:explain|find|locate|where|who|how|show|trace|understand|` +
		strings.ReplaceAll(`поясн\w*|объясн\w*|знайд\w*|найд\w*|покаж\w*|`, `\w`, w) + `(?:де|где|хто|кто|як|как)` + we + `)`)
	instructionReview = regexp.MustCompile("(?i)^\\s*(?:please\\s+)?(?:audit|review|check)\\s+(?:our\\s+|the\\s+|go\\s+|these\\s+)*[`\"]?(?:agents|claude)\\.md\\b")
	review            = words(`review\w*|audit\w*|рев['ʼ’]?[ьи]?ю\w*`)
	// A review whose subject is tests: go-code-review alone left go-testing
	// out in 7 of 12 Haiku 5.5 runs (trigger set, 2026-12-20).
	testSubject = words(`tests?|test suite|assertions?|тест\w*`)
	// A question about Go itself, not where something is in the repository.
	// Haiku 5.5 loaded no skill for such questions in 30 of 30 runs
	// (trigger set, 2026-12-20).
	conceptQuestion = regexp.MustCompile(`(?i)^\s*(?:explain|how|which|what|why|when|should|choose|` +
		strings.ReplaceAll(`поясн\w*|объясн\w*|`, `\w`, w) + `(?:як|как|який|яка|какой|какая|чому|почему|що|что|коли|когда))` + we)
	// Порада навіть про "my API" лишається запитанням про Go.
	advice = words(`(?:should|could) (?:i|we)|how (?:do|can|should|could|would) (?:i|we)|can (?:this|these|an?)|` +
		`what(?:['’]s| is) the (?:best|right|idiomatic) way`)
	// Єдине речення-запитання: "implement" у ньому називає тему, а не роботу.
	adviceOnly = regexp.MustCompile(`(?i)^\s*(?:should (?:i|we)|how (?:do|can|should|could|would) (?:i|we)|` +
		`what(?:['’]s| is) the (?:best|right|idiomatic) way)\s(?:[^.?!\n]|\.\S)*\?\s*$`)
	// Вбудована функція make і fixed-size не є дієсловами правки.
	notEdit        = regexp.MustCompile(`(?i)\bmake\(|\b(?:use|using|call|calling) make\b|\bfixed[- ](?:size|length|width)\b`)
	locateQuestion = words(`find|locate|where|who|show|trace|знайд\w*|найд\w*|покаж\w*|де|где|хто|кто`)
	// A document written beside the code, not a doc comment: Haiku 5.5 drafted
	// a runbook with no skill in 3 of 6 runs (trigger set, 2026-12-20).
	docDraft = regexp.MustCompile(`(?i)` + wb + `(?:draft|write|prepare|compose|create|update|` +
		strings.ReplaceAll(`напиш\w*|напис\w*|склад\w*|состав\w*|підгот\w*|подгот\w*|створ\w*|созда\w*|онов\w*|обнов\w*`, `\w`, w) +
		`)[^\pL\pN_](?:.*[^\pL\pN_])?(?:runbooks?|playbooks?|readme|design\s+docs?|adrs?|post-?mortems?|` +
		strings.ReplaceAll(`ранбук\w*|регламент\w*|інструкці\w*|инструкци\w*`, `\w`, w) + `)` + we)
	// "this function", "our package": a question about the repository's code.
	pointsAtCode = words(`this|these|our|my|эт[аоиу]\w*|наш\w*|мо[йяеи]\w*|цей|ця|ці|ць\w*`)
	// A review asked for, not one mentioned: the word opens the prompt or
	// follows the verb that asks, and no path or longer name runs on from it
	// (review-2026-10-22.md, review/audit, reviewer).
	reviewAsked = regexp.MustCompile(`(?i)(?:^\s*|` + wb + `(?:do|run|perform|please|you|let'?s|сделай|сделать|зроби|зробити|проведи|провести)\s+(?:an?\s+|the\s+)?)` +
		`(?:code[ -]|код[ -])?(?:review|рев['ʼ’]?[ьи]?ю)[.,!?:;]*(?:\s|$)`)
	// Short review questions need a Go patch in the prompt itself.
	inlineQuestion = regexp.MustCompile(`(?i)^\s*(?:посмотри (?:этот )?diff|можно мержить|тут вс[её] нормально|проверь исправление|перевір виправлення|can (?:we|i) merge)[?!:. ]*\r?\n`)
	goPatch        = regexp.MustCompile(`(?m)^(?:\+\+\+ |--- )[^\r\n]+\.go\r?$`)
	// The working tree as what a review is of.
	changeNoun = words(`changes?|diffs?|PR|MR|(?:pull|merge) request|commits?|изменени\w*|змін\w*|правк\w*|коммит\w*|коміт\w*`)
	production = words(`production`)
	buildWord  = words(`build`)
	// An explicit target outside Go outweighs a nearby go.mod for an implicit request.
	otherTarget  = words(`frontend|npm|pnpm|yarn|python|javascript|typescript|rust|\w+\.(?:py|js|ts|tsx|jsx|json|md|rs|java|css|html)`)
	simplifyCode = words(`simplify (?:the )?code|упрости код|спрости код`)
	moduleFile   = words(`go\.(?:mod|sum|work)`)
	dependencies = words(`dependencies|зависимост\w*|залежност\w*`)
	update       = words(`update|upgrade|bump|обнови\w*|онови\w*`)
	checkChanges = words(`(?:check|look at) (?:the )?changes|(?:проверь|посмотри) изменения|перевір зміни|поглянь на зміни`)
	findLeak     = words(`find and fix (?:the |a )?(?:goroutine |memory )?leak|найди и исправь утечку|знайди (?:і|й|та) (?:усунь|виправ) витік`)
	findCause    = words(`(?:find|identify|diagnose) (?:the )?(?:root )?cause|(?:найди|знайди|знайти|найти) причину`)
	checkSpeed   = words(`(?:check|investigate) (?:the )?(?:go )?performance|(?:проверь|исследуй) производительность|(?:перевір|досліди) продуктивність`)
	symptom      = words(`slow\w*|memory (?:usage|growth|use)|тормоз\w*|медленн\w*|повільн\w*|гальму\w*|(?:потребление|расход) памяти|споживання пам['’ʼ]яті`)
	// Зависання чи нестабільний тест стають діагностикою лише поруч зі словом із diagnose.
	stall = words(`hangs?|hanging|hung|flaky|завис\w*|флак\w*`)
	// Витік чи ріст пам'яті, названий як факт, не потребує "чому": причина
	// невідома. Іменник ("avoid goroutine leaks") ні про що не повідомляє.
	leakReport = words(`(?:leaks|leaking|leaked) (?:goroutines?|memory)|memory (?:usage )?(?:keeps |is )?(?:grows|growing)|` +
		`(?:теч[её]т|текут|тече|течуть) (?:памят\w*|пам['’ʼ]ят\w*|горутин\w*)|(?:память|пам['’ʼ]ять|горутин[иы]) (?:теч[её]т|текут|тече|течуть)|` +
		`(?:память|пам['’ʼ]ять) (?:\w+ )?(?:раст[её]т|росте|зростає)`)
	fixFindings  = words(`fix (?:the |all )?review (?:findings|comments)|(?:исправь замечания|виправ зауваження) (?:з |из )?рев['’ʼ]?[ьи]?ю`)
	diagnose     = words(`why|diagnose|investigate|debug|чому|почему|розбери|разбери`)
	failure      = words(`fails?|failed|failing|breaks?|broke|broken|stopped working|doesn't compile|впав|упал|падає|падает|зламал\w*|сломал\w*|не збирається|не собирается`)
	goDiagnostic = regexp.MustCompile(`(?m)^[ \t]*--- FAIL: (?:Test|Example|Fuzz|Benchmark)\S* \([0-9.]+s\)` +
		`|_test\.go:\d+: got .+, want |WARNING: DATA RACE` +
		`|\.go:\d+:\d+: (?:undefined:|cannot |syntax error:|too many |not enough |declared and not used:|.* imported and not used)`)
	panicLine  = regexp.MustCompile(wb + `(?:panic|fatal error): `)
	goroutineN = regexp.MustCompile(wb + `goroutine \d+ \[`)

	// The language named by more than the bare word "Go".
	goNamed = regexp.MustCompile(wb + `(?:golang|[\pL\pN_][\pL\pN_./-]*\.go|go\.(?:mod|sum|work)|goroutines?|gofmt|slog\.\pL+|go (?:build|test|vet|run|mod|fix))` + we + "|```go" + we)
	// "Go ahead" and "Go back" are the verb anywhere; "Go to", "Go through",
	// "Go over", and "Go on" only where a sentence starts.
	goVerbAnywhere = regexp.MustCompile(`^\s+(?:ahead|back)` + we)
	goVerbOpening  = regexp.MustCompile(`^\s+(?:to|through|over|on)` + we)

	pathToken = regexp.MustCompile(`^(?:\.{1,2}/)?[\pL\pN_.-]+(?:/[\pL\pN_.-]+)*`)
)

// namesGo reports a prompt that names the Go language.
func namesGo(text string) bool {
	if goNamed.MatchString(text) {
		return true
	}
	for i := 0; ; {
		j := strings.Index(text[i:], "Go")
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+2
		i = end
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if (start > 0 && isWordRune(before)) || (end < len(text) && isWordRune(after)) {
			continue
		}
		rest := text[end:]
		if goVerbAnywhere.MatchString(rest) || (goVerbOpening.MatchString(rest) && sentenceStart(text[:start])) {
			continue
		}
		return true
	}
}

// sentenceStart reports whether a word after prefix opens a sentence or a line.
func sentenceStart(prefix string) bool {
	trimmed := strings.TrimRightFunc(prefix, unicode.IsSpace)
	if trimmed == "" || strings.Contains(prefix[len(trimmed):], "\n") {
		return true
	}
	last, _ := utf8.DecodeLastRuneInString(trimmed)
	return strings.ContainsRune(".!?;:*-•>", last)
}

// mentionedRouter is a router named in the text: a word at a boundary (space,
// $, quote, bracket), possibly with / or a namespace, and not part of a path
// or of a longer name.
func mentionedRouter(prompt string) string {
	for i := 0; i < len(prompt); i++ {
		if i > 0 {
			prev, _ := utf8.DecodeLastRuneInString(prompt[:i])
			if !unicode.IsSpace(prev) && !strings.ContainsRune("`'\"([$", prev) {
				continue
			}
		}
		rest := strings.TrimPrefix(prompt[i:], "/")
		if ns := namespace.FindString(rest); ns != "" {
			rest = rest[len(ns):]
		}
		for _, name := range []string{"go-code-refactor", "go-code-review", "go-code"} {
			if !strings.HasPrefix(rest, name) {
				continue
			}
			after := rest[len(name):]
			next, size := utf8.DecodeRuneInString(after)
			if after != "" && (isWordRune(next) || next == '/' || next == '-') {
				continue
			}
			if next == '.' {
				if r, _ := utf8.DecodeRuneInString(after[size:]); isWordRune(r) {
					continue
				}
			}
			return name
		}
	}
	return ""
}

// targetFiles are the non-test Go files the prompt points at: a directory
// under cwd ("./dispatch", or a bare word naming one) or a .go path. With
// pathlikeOnly a bare word does not count.
func targetFiles(prompt, cwd string, pathlikeOnly bool) []string {
	if fi, err := os.Stat(cwd); cwd == "" || err != nil || !fi.IsDir() {
		return nil
	}
	inToken := func(r rune) bool { return isWordRune(r) || r == '.' || r == '/' || r == '-' }
	var files []string
	seen := map[string]bool{}
	for i := 0; i < len(prompt); {
		r, size := utf8.DecodeRuneInString(prompt[i:])
		prev, _ := utf8.DecodeLastRuneInString(prompt[:i])
		if !inToken(r) || (i > 0 && inToken(prev)) {
			i += size
			continue
		}
		tok := pathToken.FindString(prompt[i:])
		if tok == "" {
			i += size
			continue
		}
		i += len(tok)
		tok = strings.TrimRight(tok, ".,;:!?")
		if tok == "" || tok == "." || tok == ".." || seen[tok] {
			continue
		}
		seen[tok] = true
		pathlike := strings.Contains(tok, "/") || strings.HasSuffix(tok, ".go")
		if pathlikeOnly && !pathlike {
			continue
		}
		p := filepath.Join(cwd, tok)
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			files = append(files, goFiles(p)...)
		} else if pathlike && err == nil && fi.Mode().IsRegular() && strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			files = append(files, p)
		}
	}
	return files
}

// goFiles are the non-test .go files of dir, sorted.
func goFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if n := e.Name(); strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			out = append(out, filepath.Join(dir, n))
		}
	}
	sort.Strings(out)
	return out
}

// reviewsGo infers the language for a review request that does not name Go.
// Below the working directory, a module only supplies context for a review
// without a subject. Change reviews can also name production as their base.
func reviewsGo(prompt, cwd string) bool {
	match := reviewAsked.FindStringIndex(prompt)
	if match == nil || !filepath.IsAbs(cwd) {
		return false
	}
	if inGoModule(cwd) {
		return true
	}
	if strings.TrimSpace(prompt[match[1]:]) == "" {
		return moduleBelow(cwd)
	}
	if !changeNoun.MatchString(prompt) {
		return false
	}
	return changedGo(cwd) || (production.MatchString(prompt) && goSinceProduction(cwd))
}

// goSinceProduction checks committed changes from the merge base, preferring
// the locally cached origin branch. Never use prompt text as a revision.
func goSinceProduction(dir string) bool {
	for _, base := range []string{"refs/remotes/origin/production", "refs/heads/production"} {
		args := []string{"git", "--no-lazy-fetch", "diff", "--quiet", "--no-ext-diff", "--no-textconv",
			"--no-renames", base + "...HEAD", "--", ":(top)*.go"}
		code, _, timedOut, err := runCapped(args, dir, false, 2*time.Second)
		if err != nil || timedOut {
			return false
		}
		if code == 0 || code == 1 {
			return code == 1
		}
	}
	return false
}

// moduleBelow reports a go.mod one or two directories below dir: a
// monorepo root whose services are separate modules.
func moduleBelow(dir string) bool {
	for _, pattern := range []string{"*/go.mod", "*/*/go.mod"} {
		if m, _ := filepath.Glob(filepath.Join(filepath.Clean(dir), pattern)); len(m) > 0 {
			return true
		}
	}
	return false
}

// inGoModule reports go.mod or go.work in dir or in a directory above it.
func inGoModule(dir string) bool {
	for {
		for _, name := range []string{"go.mod", "go.work"} {
			if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && fi.Mode().IsRegular() {
				return true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// changedGo reports a .go file among the changed and untracked files of the
// git working tree that holds dir. Without git or a repository, or when the
// status takes over two seconds, there is none.
func changedGo(dir string) bool {
	// -z ends every path with NUL and quotes none; a rename lists both names.
	code, out, timedOut, err := runCapped([]string{"git", "--no-optional-locks", "status", "--porcelain", "-z", "--untracked-files=all"}, dir, false, 2*time.Second)
	return err == nil && !timedOut && code == 0 && bytes.Contains(out, []byte(".go\x00"))
}

// promptParse prints the verdict go-prompt-routing.sh acts on: session,
// skill, kind, mode (slash, mention, or note), "new" for new code, "speed"
// for a speed request, "tests" for a tested package, "modules" for dependency work,
// "tests" for a request about tests, "shared" for concurrent callers, then up
// to 40 target files; nothing for a prompt that gets no note.
func promptParse() {
	d, ok := readEvent()
	if !ok {
		return
	}
	if e := d.str("hook_event_name"); e != "" && e != "UserPromptSubmit" {
		return
	}
	prompt, ok := d["prompt"].(string)
	if !ok && d["prompt"] != nil {
		return
	}
	trimmed := strings.TrimSpace(prompt)
	if strings.HasPrefix(trimmed, "<task-notification>") && strings.HasSuffix(trimmed, "</task-notification>") {
		return
	}
	prompt = stripHostTags(prompt, true)
	if strings.TrimSpace(prompt) == "" {
		return
	}
	cwd := d.str("cwd")
	modules := moduleFile.MatchString(prompt) || (dependencies.MatchString(prompt) && update.MatchString(prompt))
	emit := func(skill, kind, mode string) {
		fmt.Println(oneLine(d.sessionID()))
		fmt.Println(skill)
		fmt.Println(kind)
		fmt.Println(mode)
		files := targetFiles(prompt, cwd, false)
		kindOfWork := pick(newCode.MatchString(prompt), "new", "")
		if kindOfWork == "new" && skill == "go-code" && mode != "slash" && !modules && !speedRequest.MatchString(prompt) && sessionName.MatchString(d.str("session_id")) && localBodies(prompt, files) {
			kindOfWork = "local"
		}
		fmt.Println(kindOfWork)
		fmt.Println(pick(speedRequest.MatchString(prompt), "speed", ""))
		fmt.Println(pick(hasTests(files), "tests", ""))
		fmt.Println(pick(modules, "modules", ""))
		fmt.Println(pick(testSubject.MatchString(prompt), "tests", ""))
		fmt.Println(pick(sharesState(prompt), "shared", ""))
		for _, p := range files[:min(len(files), 40)] {
			fmt.Println(p)
		}
	}
	// A slash command raises this event and no other: the host expands it,
	// inserts the router SKILL.md, and calls no tool.
	if m := slashRouter.FindStringSubmatch(prompt); m != nil {
		emit(m[1], "", "slash")
		return
	}
	if name := mentionedRouter(prompt); name != "" {
		emit(name, "", "mention")
		return
	}
	// Translating or copy-editing prose that mentions Go is not Go work.
	// Translating code into Go names no human language and still routes.
	if proofread.MatchString(prompt) || (translate.MatchString(prompt) && humanLanguage.MatchString(prompt)) {
		return
	}
	if inlineQuestion.MatchString(prompt) && goPatch.MatchString(prompt) {
		emit("go-code-review", "a Go code review", "note")
		return
	}
	// An otherwise unqualified investigation, cleanup or dependency request
	// needs an enclosing Go module. A module somewhere below cwd is insufficient.
	diagnostic := goDiagnostic.MatchString(prompt)
	investigate := findCause.MatchString(prompt) || findLeak.MatchString(prompt) || checkSpeed.MatchString(prompt) ||
		(diagnose.MatchString(prompt) && (symptom.MatchString(prompt) || stall.MatchString(prompt))) ||
		(leakReport.MatchString(prompt) && !edit.MatchString(prompt) && !conceptQuestion.MatchString(prompt))
	checkDiff := checkChanges.MatchString(prompt)
	fixReview := fixFindings.MatchString(prompt)
	isReview := checkDiff || (review.MatchString(prompt) && !fixReview)
	implicit := investigate || modules || checkDiff || fixReview || simplifyCode.MatchString(prompt)
	goWork := diagnostic || namesGo(prompt) || reviewsGo(prompt, cwd)
	if !goWork {
		infer := !implicit || !otherTarget.MatchString(prompt)
		moduleRequest := implicit && infer && filepath.IsAbs(cwd) && inGoModule(cwd)
		codeRequest := infer && codeNoun.MatchString(prompt)
		goWork = moduleRequest || (hasGoFiles(cwd) && (codeRequest || len(targetFiles(prompt, cwd, true)) > 0))
	}
	if !goWork {
		return
	}
	question := navigate.MatchString(prompt) && (strings.HasSuffix(strings.TrimSpace(prompt), "?") || questionStart.MatchString(prompt))
	// "build" can name the failed check. Keep explicit edit and review
	// requests on their routers even when the user includes the failure.
	wantsEdit := edit.MatchString(notEdit.ReplaceAllString(prompt, " "))
	asks := conceptQuestion.MatchString(prompt) || strings.HasSuffix(strings.TrimSpace(prompt), "?")
	aboutCode := pointsAtCode.MatchString(prompt)
	wantsAdvice := (!wantsEdit && !aboutCode && asks) ||
		(!wantsEdit && advice.MatchString(prompt) && !refactorWords.MatchString(prompt) && !speedRequest.MatchString(prompt)) ||
		(!aboutCode && adviceOnly.MatchString(prompt) && len(targetFiles(prompt, cwd, true)) == 0)
	// "Why does it fail? Fix it" asks for the cause first; a pasted
	// diagnostic with only "fix" already names it.
	askedWhy := diagnose.MatchString(prompt) && failure.MatchString(prompt)
	work := wantsEdit || buildWord.MatchString(prompt) || (modules && update.MatchString(prompt))
	switch {
	case !isReview && !refactorWords.MatchString(prompt) &&
		(investigate || askedWhy || (!wantsEdit && diagnostic)):
		emit("go-troubleshooting", "a Go failure to diagnose", "note")
	case panicLine.MatchString(prompt) && goroutineN.MatchString(prompt) && !work:
		emit("go-troubleshooting", "a pasted Go panic or goroutine trace", "note")
	case !isReview && wantsAdvice && !subtract.MatchString(prompt) && !locateQuestion.MatchString(prompt):
		emit("go-topic", "a question about Go", "note")
	case !isReview && docDraft.MatchString(prompt):
		emit("go-topic", "a Go document to write", "note")
	case question || (!isReview && readOnlyRequest.MatchString(prompt)):
	case instructionReview.MatchString(prompt) && !strings.Contains(strings.ToLower(prompt), ".go") && !goPatch.MatchString(prompt):
		emit("go-project-instructions", "an audit of Go project instructions", "note")
	case subtract.MatchString(prompt):
		emit("go-code-refactor", "a behavior-preserving refactor", "note")
	case isReview:
		emit("go-code-review", "a Go code review", "note")
	case refactorWords.MatchString(prompt):
		emit("go-code-refactor", "a behavior-preserving refactor", "note")
	case work:
		emit("go-code", "Go code to write, implement, or fix", "note")
	case speedRequest.MatchString(prompt):
		emit("go-code", "a request to make Go code faster", "note")
	case symptom.MatchString(prompt):
		emit("go-topic", "a report of slow Go code or memory use", "note")
	}
}

// gateJSON is a PreToolUse answer for exit 0. stop denies the edit and stops
// the session (continue: false), so the model does not repeat an edit the
// gate will not pass; notice only shows the text to the user.
func gateJSON(kind, text string) string {
	if kind != "stop" {
		return encode(object{{"systemMessage", text}})
	}
	return encode(object{
		{"continue", false},
		{"stopReason", text},
		{"hookSpecificOutput", object{
			{"hookEventName", "PreToolUse"},
			{"permissionDecision", "deny"},
			{"permissionDecisionReason", text},
		}},
	})
}

// editFile prints tool_input.file_path, parsed as JSON, so an escaped quote
// or a "file_path" string inside the edited content cannot redirect the hook.
func editFile() {
	if d, ok := readEvent(); ok {
		fmt.Print(strings.ReplaceAll(d.toolInput().str("file_path"), "\n", ""))
	}
}

// sessionKey prints the key of the verification state: the session, plus
// "/<agent_id>" in a subagent, as go-verification-routing.sh keys it.
func sessionKey() {
	d, ok := readEvent()
	if !ok {
		return
	}
	key := d.sessionID()
	if agent := agentDir(d.str("agent_id")); agent != "" {
		key += "/" + agent
	}
	fmt.Println(key)
}

// hasTests reports whether a package among files, which goFiles lists one
// directory at a time, already has a test file. A change to its code edits
// those tests, so the note names go-testing without leaving that forecast to
// the model.
func hasTests(files []string) bool {
	for i, f := range files {
		dir := filepath.Dir(f)
		if i > 0 && dir == filepath.Dir(files[i-1]) {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue // unreadable: the note keeps its conditional form
		}
		if slices.ContainsFunc(entries, func(e os.DirEntry) bool {
			return strings.HasSuffix(e.Name(), "_test.go")
		}) {
			return true
		}
	}
	return false
}
