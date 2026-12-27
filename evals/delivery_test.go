package evals_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// installLinkAllow — посилання, яких немає в копії npx skills add (лише skills/),
// і які лишаються навмисно: у тексті сказано, що їх немає в окремій установці.
var installLinkAllow = []string{
	"../../hooks/",
}

func TestSkillsOnlyInstallLinks(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dst := t.TempDir()
	if err := os.CopyFS(dst, os.DirFS(filepath.Join(root, "skills"))); err != nil {
		t.Fatalf("copy skills: %v", err)
	}
	mdLink := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	tick := regexp.MustCompile("`([^`\\s]+)`")
	var checked int
	err := filepath.WalkDir(dst, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		rel, err := filepath.Rel(dst, path)
		if err != nil {
			t.Fatalf("rel %s: %v", path, err)
		}
		text := string(raw)
		skillRoot := filepath.Join(dst, relSkill(rel))
		var refs []string
		for _, m := range mdLink.FindAllStringSubmatch(text, -1) {
			if ref, ok := installRef(m[1]); ok {
				refs = append(refs, ref)
			}
		}
		for _, m := range tick.FindAllStringSubmatch(text, -1) {
			if ref, ok := installRef(m[1]); ok {
				refs = append(refs, ref)
			}
		}
		for _, ref := range refs {
			checked++
			if allowedInstallLink(ref) {
				continue
			}
			base := filepath.Dir(path)
			if strings.HasPrefix(ref, "references/") || strings.HasPrefix(ref, "scripts/") || strings.HasPrefix(ref, "assets/") {
				base = skillRoot
			}
			target := filepath.Join(base, filepath.FromSlash(ref))
			inside, err := filepath.Rel(dst, target)
			if err != nil || strings.HasPrefix(inside, "..") {
				t.Errorf("%s: %s leaves the skills-only install", filepath.ToSlash(rel), ref)
				continue
			}
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s: %s does not exist in a skills-only install", filepath.ToSlash(rel), ref)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk skills copy: %v", err)
	}
	if checked == 0 {
		t.Fatal("skills copy has no links to check")
	}
}

func relSkill(rel string) string {
	skill, _, _ := strings.Cut(rel, string(filepath.Separator))
	return skill
}

func installRef(token string) (string, bool) {
	if i := strings.IndexByte(token, '#'); i >= 0 {
		token = token[:i]
	}
	if token == "" || strings.Contains(token, "://") || strings.Contains(token, "...") || strings.ContainsAny(token, "<>*$") {
		return "", false
	}
	switch ext := filepath.Ext(token); ext {
	case ".md", ".sh", ".py", ".yml", ".yaml", ".go", ".json":
	default:
		return "", false
	}
	if strings.HasPrefix(token, "references/") || strings.HasPrefix(token, "scripts/") || strings.HasPrefix(token, "assets/") ||
		strings.HasPrefix(token, "../") || strings.HasPrefix(token, "./") {
		return token, true
	}
	return "", false
}

func allowedInstallLink(ref string) bool {
	for _, prefix := range installLinkAllow {
		if strings.HasPrefix(ref, prefix) {
			return true
		}
	}
	return false
}

func TestRouterSectionsLead(t *testing.T) {
	t.Parallel()
	const maxLine = 200
	const maxBytes = 12 * 1024
	cases := []struct {
		file, heading string
	}{
		{"skills/go-code-refactor/SKILL.md", "## Workflow"},
		{"skills/go-code/SKILL.md", "## Route Before The First Edit"},
	}
	root := repoRoot(t)
	for _, tc := range cases {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(tc.file)))
		if err != nil {
			t.Fatalf("read %s: %v", tc.file, err)
		}
		off, line := 0, 1
		found := false
		for ln := range strings.SplitSeq(string(raw), "\n") {
			if ln == tc.heading {
				found = true
				break
			}
			off += len(ln) + 1
			line++
		}
		if !found {
			t.Errorf("%s: no heading %s", tc.file, tc.heading)
			continue
		}
		if line > maxLine && off > maxBytes {
			t.Errorf("%s: %s at line %d, %d bytes from the start; want within %d lines or %d bytes",
				tc.file, tc.heading, line, off, maxLine, maxBytes)
		}
	}
}

// TestCompactionKeepsPerEditRules pins the sections that must survive
// auto-compaction, after which Claude Code re-attaches only the first 5,000
// tokens of each invoked skill. Each heading starts within 13 KB, about 5,000
// tokens at the 2.6 bytes per token these files average (measured with the
// Opus 5.5 tokenizer on 2026-10-28), and before the reference material listed
// after it, which is what moves past the cut instead.
func TestCompactionKeepsPerEditRules(t *testing.T) {
	t.Parallel()
	const maxBytes = 13 * 1024
	cases := []struct {
		file, heading string
		before        []string
	}{
		{"skills/go-code/SKILL.md", "## Incremental Implementation", []string{"## Route Before The First Edit"}},
		{"skills/go-code/SKILL.md", "## Security Check", []string{"## Close With The Gate"}},
		{"skills/go-code/SKILL.md", "## Close With The Gate", []string{"## Writing New Code"}},
		{"skills/go-documentation/SKILL.md", "## Preserve the API Contract", []string{"## What to Document"}},
		{"skills/go-code-review/SKILL.md", "### Check Proposed Fixes", []string{"## Less Code"}},
		{"skills/go-code-review/SKILL.md", "## Security", []string{"## HTTP"}},
		{"skills/go-code-review/SKILL.md", "## HTTP", []string{"## Database"}},
		{"skills/go-code-review/SKILL.md", "## Database", []string{"## Concurrency"}},
		{"skills/go-code-review/SKILL.md", "## Testing", []string{"## Design", "## Style", "## Naming", "## Documentation"}},
		{"skills/go-code-refactor/SKILL.md", "## Choose the mode", []string{"## Resource Routing", "## Workflow"}},
		{"skills/go-code-refactor/SKILL.md", "## Resource Routing", []string{"## Workflow"}},
		{"skills/go-code-refactor/SKILL.md", "## Delete Before You Restructure", []string{"## Risk Tiers", "## When Not to Refactor"}},
		{"skills/go-troubleshooting/SKILL.md", "## Fix and Regression Proof", []string{"## Symptom → First Capture", "## Reading Runtime Evidence"}},
		{"skills/go-troubleshooting/SKILL.md", "## Investigation Result", []string{"## Symptom → First Capture", "## Reading Runtime Evidence"}},
		{"skills/go-code/references/NEW-CODE-EXAMPLES.md", "## Domain invariants", []string{"## A Business Rule Chain"}},
		{"skills/go-http/references/HANDLERS.md", "### Response streams", []string{"### Mapping errors to status codes"}},
		{"skills/go-defensive/SKILL.md", "### Fallback cleanup", []string{"## Struct Field Tags"}},
		{"skills/go-http/SKILL.md", "## Clients", []string{"## Partial Updates"}},
		{"skills/go-testing/SKILL.md", "## What Earns a Test", []string{"## Use the Toolchain's Test APIs", "## Table-Driven Tests"}},
	}
	root := repoRoot(t)
	for _, tc := range cases {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(tc.file)))
		if err != nil {
			t.Fatalf("read %s: %v", tc.file, err)
		}
		offsets := map[string]int{}
		off := 0
		for ln := range strings.Lines(string(raw)) {
			if strings.HasPrefix(ln, "## ") || strings.HasPrefix(ln, "### ") {
				offsets[strings.TrimSuffix(ln, "\n")] = off
			}
			off += len(ln)
		}
		at, ok := offsets[tc.heading]
		if !ok {
			t.Errorf("%s: no heading %s", tc.file, tc.heading)
			continue
		}
		if at > maxBytes {
			t.Errorf("%s: %s starts %d bytes in, past the %d bytes compaction keeps", tc.file, tc.heading, at, maxBytes)
		}
		for _, later := range tc.before {
			if other, ok := offsets[later]; !ok || other < at {
				t.Errorf("%s: %s must come before %s", tc.file, tc.heading, later)
			}
		}
	}
}

func TestHookPrintedLineIsConditional(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	err := filepath.WalkDir(filepath.Join(root, "skills"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		text := string(raw)
		for i, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "Skill tool") && !strings.Contains(line, "or read") {
				t.Errorf("%s:%d: Skill tool without an or-read alternative: %s", rel, i+1, line)
			}
		}
		for _, para := range hookParagraphs(text) {
			if !strings.Contains(para, "printed by the hook") && !strings.Contains(para, "printed by the last edit hook") {
				continue
			}
			if !hostHookCondition.MatchString(para) {
				t.Errorf("%s: paragraph names a command printed by the hook without %q:\n%s",
					rel, "Where the plugin hook runs", para)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk skills: %v", err)
	}
}

// hostHookCondition — умова хоста біля команди, яку друкує edit-хук.
// «Where the plugin edit hook runs» і «Where the Claude Code plugin hook runs»
// уже є такою умовою; абзац без жодної з них — ні.
var hostHookCondition = regexp.MustCompile(`Where the (Claude Code )?plugin( edit)? hook runs`)

func hookParagraphs(text string) []string {
	var paras []string
	for chunk := range strings.SplitSeq(text, "\n\n") {
		paras = append(paras, strings.Split("\n"+chunk, "\n- ")[1:]...)
		if !strings.Contains(chunk, "\n- ") && !strings.HasPrefix(chunk, "- ") {
			paras = append(paras, chunk)
		}
	}
	return paras
}

func TestGoOwnerRoutes(t *testing.T) {
	t.Parallel()
	router := readFile(t, filepath.Join(repoRoot(t), "skills/go-code/SKILL.md"))
	// Exact ordered owner sets also reject unexpected companions. Keep each
	// trigger independent of the text being checked, including ownerless rows.
	want := map[string]string{
		"errors, wrapping":         "error-handling",
		"service startup":          "context defensive",
		"recovery documentation":   "documentation logging",
		"goroutines, channels":     "concurrency context",
		"context.Context":          "context concurrency",
		"`synctest`, `httptest`":   "testing",
		"API naming changes":       "naming",
		"exported API":             "documentation naming functions",
		"interfaces, embedding":    "interfaces",
		"function API design":      "functions",
		"slices, maps":             "data-structures",
		"statement scoping":        "style-core",
		"type parameters":          "generics",
		"log levels":               "logging security",
		"panic/recover":            "defensive",
		"benchmarks":               "performance troubleshooting",
		"go.work":                  "packages",
		"preserving behavior":      "code-refactor",
		"linter config":            "linting",
		"Production HTTP handlers": "http security",
		"SQL queries":              "database security",
		"untrusted input":          "security defensive",
		"retries":                  "resilience error-handling",
		"cause unknown":            "troubleshooting",
		"wire formats":             "http defensive",
		"list of findings":         "",
	}
	_, table, ok := strings.Cut(router, "| Task touches | Skill | Also load |")
	if !ok {
		t.Fatal("owner table missing")
	}
	links := regexp.MustCompile(`\[go-([a-z-]+)(?: references)?\]\(`)
	for line := range strings.SplitSeq(strings.SplitN(table, "\n\n", 2)[0], "\n") {
		if line == "" || strings.HasPrefix(line, "|---") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) != 5 {
			t.Fatalf("bad route %q", line)
		}
		matched := false
		for trigger, owners := range want {
			if !strings.Contains(cells[1], trigger) {
				continue
			}
			matched = true
			delete(want, trigger)
			var got []string
			for _, link := range links.FindAllStringSubmatch(cells[2]+cells[3], -1) {
				got = append(got, link[1])
			}
			if strings.Join(got, " ") != owners || (owners != "" && len(links.FindAllString(cells[2], -1)) != 1) {
				t.Errorf("%s owners %v, want %q", trigger, got, owners)
			}
			break
		}
		if !matched {
			t.Errorf("unexpected route %s", line)
		}
	}
	for trigger := range want {
		t.Errorf("missing route %s", trigger)
	}
}

func TestGoEntryInstructions(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	templates := readFile(t, filepath.Join(root, "docs/PROJECT_INSTRUCTIONS.md"))
	blocks := regexp.MustCompile("(?s)```markdown\n## Go work.*?\n```").FindAllString(templates, -1)
	if len(blocks) < 3 {
		t.Fatal("missing Go work templates")
	}
	blocks = append(blocks, readFile(t, filepath.Join(root, "rules/go-skills.mdc")))
	tokens := regexp.MustCompile(`[a-z]+(?:[.-][a-z]+)*`)
	for _, block := range blocks {
		words := tokens.FindAllString(block, -1)
		for _, term := range []string{
			"go-code", "go-code-review", "go-code-refactor", "go-troubleshooting",
			"go-performance", "go-packages", "go-style-core", "go.mod", "go.sum", "go.work", "read-only",
		} {
			if !slices.Contains(words, term) {
				t.Errorf("instruction %.70q missing %s", block, term)
			}
		}
	}
}

// deliveredRule є правилом, яке агент має побачити без читання довідників:
// умова, дія та виняток, кожне дослівно.
type deliveredRule struct {
	name  string
	files []string // скіли, чий скорочений текст має містити всі частини
	parts []string
}

// missingParts повертає частини правила, яких немає в тексті.
func missingParts(text string, parts []string) []string {
	text = strings.Join(strings.Fields(text), " ")
	var missing []string
	for _, part := range parts {
		if !strings.Contains(text, part) {
			missing = append(missing, part)
		}
	}
	return missing
}

// Після скорочення хост лишає початок кожного скілу, а локальний маршрут
// отримує лише вбудований блок go-code. Посилання на довідник умови не замінює.
func TestShortenedGuidanceKeepsRules(t *testing.T) {
	t.Parallel()
	const kept = 13 * 1024
	separate := []string{
		"Change files and run checks in separate Bash calls",
		"After the last edit run the hook receipt verifier alone first if applicable",
		"Credit only matching hook_credit=true checks on exit zero",
		"If a hook blocks a call, nothing in it ran. Repeat its file change first",
	}
	limits := []string{
		"Test below, at and above each bound if representable (1 to N: 0, 1, 2, N-1, N, N+1)",
		"Make each dependency fail. Check the error and that no later effect ran",
	}
	portable := []string{
		"Derive expected results independently from the contract",
		"Name no unexported identifier of the code in contract tests unless no public path shows the effect",
	}
	rules := []deliveredRule{
		{"separate changes and checks", []string{"go-code", "go-linting", "embedded"}, separate},
		{"limits and failures", []string{"go-code", "go-testing", "embedded"}, limits},
		{"independent expectations", []string{"go-code", "go-testing", "embedded"}, portable},
		{"page sizes, cooldowns and JSON", []string{"go-testing"}, []string{
			"For page sizes 1 to N, test 0, 1, 2, N-1, N, N+1 with more than N rows",
			"Assert that size 2 returns two rows",
			"repeat just before expiry, at expiry and just after. Count the effects",
			"For JSON responses, check Content-Type with mime.ParseMediaType as well as the body",
		}},
		{"HTTP response headers", []string{"go-testing"}, []string{
			"For HTTP 405, compare the methods in `Allow` as a set",
			"check the header sent on success even if decoding works",
			"accept `application/json; charset=utf-8` and reject `text/plain`",
		}},
		{"private seams", []string{"go-testing"}, []string{
			"or the only seam is private, put that check in a separate test file", "never through the external network",
		}},
		{"route to go-concurrency", []string{"go-code"}, []string{
			"concurrent updates of a record", "a request shared by callers", "a concurrent reservation", "workers that must end", "or tests of these",
			"A sequential transformation needs no `go-concurrency`, even if its text mentions a cache",
		}},
		{"atomic update", []string{"go-concurrency"}, []string{
			"Two calls that are each safe for concurrent use do not make a safe update",
			"or from the read to the write", "A mutex covers one process", "A sequential transformation of local values needs no lock",
		}},
		{"panic of a shared source", []string{"go-context"}, []string{
			"If the source must not panic, write that precondition beside it and promise no recovery",
			"If the contract promises an error", "Every waiter gets the error, and the next caller starts a new request",
		}},
		{"panic boundary", []string{"go-defensive"}, []string{
			"the contract promises them an error after a panic, recover around that call only",
			"Without that promise, state the precondition that the call must not panic",
		}},
		{"panic in a cache load", []string{"go-performance"}, []string{
			"finish its entry once, even after a panic", "Remove a failed entry before you wake the waiters",
			"If the contract promises an error after a panic, recover around the load alone. Otherwise state the policy",
		}},
	}
	texts := map[string]string{}
	for _, rule := range rules {
		for _, name := range rule.files {
			if texts[name] != "" {
				continue
			}
			skill := name
			if name == "embedded" {
				skill = "go-code"
			}
			text := readFile(t, filepath.Join(repoRoot(t), "skills", skill, "SKILL.md"))
			if name == "embedded" {
				_, text, _ = strings.Cut(text, compactStart)
				text, _, _ = strings.Cut(text, compactEnd)
			}
			texts[name] = text[:min(len(text), kept)]
		}
	}
	for _, rule := range rules {
		for _, name := range rule.files {
			if missing := missingParts(texts[name], rule.parts); len(missing) > 0 {
				t.Errorf("%s: shortened %s lost %q", rule.name, name, missing)
				continue
			}
			// Контроль: без однієї частини та з посиланням на довідник тест падає.
			whole := strings.Join(strings.Fields(texts[name]), " ")
			for _, part := range rule.parts {
				cut := strings.ReplaceAll(whole, part, "see [the rule](references/RULE.md)")
				if missing := missingParts(cut, rule.parts); !slices.Contains(missing, part) {
					t.Errorf("%s: %s without %q still passes", rule.name, name, part)
				}
			}
		}
	}
}
