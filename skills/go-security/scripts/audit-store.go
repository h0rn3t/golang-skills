// Command audit-store веде сховище запуску глибокого security-аудиту поза
// перевірюваним деревом: перевіряє записи за схемою контрактів, обчислює
// coverage і completion з ledger, рахує fingerprints і порівнює аудит із
// baseline. Його збирає і запускає audit-store.sh; лише стандартна бібліотека.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	exitClean    = 0
	exitFindings = 1
	exitUsage    = 2

	// Запис приходить від моделі чи з файлу користувача: читаємо обмежено.
	maxRecordBytes = 8 << 20
)

// recordKinds каже, де у сховищі живе запис кожного виду і які поля
// утворюють його ключ: пізніший запис із тим самим ключем заміняє раніший
// під час читання. Без ключа записи лише накопичуються.
var recordKinds = map[string]struct {
	file string
	key  []string
}{
	"task":           {"tasks.jsonl", []string{"id"}},
	"inventory":      {"inventory.jsonl", nil},
	"graph":          {"security-graph.json", nil},
	"ledger-row":     {"coverage-ledger.jsonl", []string{"module", "entry", "family", "variant"}},
	"candidate":      {"candidates.jsonl", []string{"id"}},
	"vote":           {"validations", nil},
	"finding":        {"findings.jsonl", []string{"fingerprint"}},
	"tool-run":       {"tool-runs.jsonl", nil},
	"test-run":       {filepath.Join("evidence", "test-runs.jsonl"), nil},
	"attack-path":    {"attack-paths.jsonl", []string{"id"}},
	"review-request": {"review-requests.jsonl", []string{"kind", "target"}},
	"remediation":    {"remediations.jsonl", nil},
	"baseline-entry": {"accepted-risks.jsonl", []string{"fingerprint"}},
}

type fieldError struct {
	Index   *int   `json:"index,omitempty"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

type env struct {
	stdout, stderr io.Writer
	schemaPath     string
	now            func() time.Time
}

func main() {
	e := env{stdout: os.Stdout, stderr: os.Stderr, schemaPath: os.Getenv("AUDIT_STORE_SCHEMA"), now: time.Now}
	os.Exit(run(os.Args[1:], e))
}

func run(args []string, e env) int {
	commands := map[string]func([]string, env) (int, error){
		"init":        cmdInit,
		"add":         cmdAdd,
		"status":      cmdStatus,
		"fingerprint": cmdFingerprint,
		"diff":        cmdDiff,
		"resume":      cmdResume,
	}
	if len(args) == 0 {
		fmt.Fprintln(e.stderr, "error: missing subcommand (init, add, status, fingerprint, diff, resume); see --help")
		return exitUsage
	}
	command, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(e.stderr, "error: unknown subcommand %q (init, add, status, fingerprint, diff, resume); see --help\n", args[0])
		return exitUsage
	}
	code, err := command(args[1:], e)
	if err != nil {
		fmt.Fprintf(e.stderr, "error: %v\n", err)
		return exitUsage
	}
	return code
}

// ---- схема ----

// schema — підмножина JSON Schema 2020-12, якою написано контракти. Ключове
// слово поза підмножиною є помилкою завантаження, а не мовчазним пропуском:
// інакше правило у схемі виглядало б чинним і не перевірялося б.
type schema struct {
	defs     map[string]map[string]any
	patterns map[string]*regexp.Regexp
}

func loadSchema(path string) (*schema, error) {
	if path == "" {
		return nil, errors.New("schema path is not set (run through audit-store.sh)")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read schema: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse schema %s: %w", path, err)
	}
	s := &schema{defs: map[string]map[string]any{}, patterns: map[string]*regexp.Regexp{}}
	for key, value := range doc {
		switch key {
		case "$schema", "$id", "title", "description":
		case "$defs":
			defs, _ := value.(map[string]any)
			for name, def := range defs {
				node, ok := def.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("schema %s: $defs/%s is not an object", path, name)
				}
				s.defs[name] = node
			}
		default:
			return nil, fmt.Errorf("schema %s: unsupported keyword %q", path, key)
		}
	}
	for name, node := range s.defs {
		if err := s.checkKeywords(node, "$defs/"+name); err != nil {
			return nil, fmt.Errorf("schema %s: %w", path, err)
		}
	}
	return s, nil
}

func (s *schema) checkKeywords(node map[string]any, at string) error {
	for key, value := range node {
		switch key {
		case "title", "description", "type", "required", "enum", "minLength":
		case "additionalProperties":
			if value != false {
				return fmt.Errorf("%s: additionalProperties supports only false", at)
			}
		case "pattern":
			pattern, _ := value.(string)
			re, err := regexp.Compile(pattern)
			if err != nil {
				return fmt.Errorf("%s: pattern: %w", at, err)
			}
			s.patterns[pattern] = re
		case "$ref":
			name, ok := strings.CutPrefix(fmt.Sprint(value), "#/$defs/")
			if _, found := s.defs[name]; !ok || !found {
				return fmt.Errorf("%s: $ref %v names no $defs entry", at, value)
			}
		case "items":
			sub, ok := value.(map[string]any)
			if !ok {
				return fmt.Errorf("%s: items is not a schema", at)
			}
			if err := s.checkKeywords(sub, at+"/items"); err != nil {
				return err
			}
		case "properties":
			props, _ := value.(map[string]any)
			for name, prop := range props {
				sub, ok := prop.(map[string]any)
				if !ok {
					return fmt.Errorf("%s/%s is not a schema", at, name)
				}
				if err := s.checkKeywords(sub, at+"/"+name); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("%s: unsupported keyword %q", at, key)
		}
	}
	return nil
}

func (s *schema) validate(node map[string]any, value any, at string, errs *[]fieldError) {
	if ref, ok := node["$ref"].(string); ok {
		s.validate(s.defs[strings.TrimPrefix(ref, "#/$defs/")], value, at, errs)
		return
	}
	fail := func(format string, args ...any) {
		*errs = append(*errs, fieldError{Field: cmp.Or(at, "/"), Message: fmt.Sprintf(format, args...)})
	}
	if want, ok := node["type"].(string); ok && !hasType(want, value) {
		fail("want %s", want)
		return
	}
	if enum, ok := node["enum"].([]any); ok {
		if text, isString := value.(string); !isString || !slices.Contains(enum, any(text)) {
			fail("not one of %v", enum)
		}
	}
	switch v := value.(type) {
	case string:
		if pattern, ok := node["pattern"].(string); ok && !s.patterns[pattern].MatchString(v) {
			fail("does not match %s", pattern)
		}
		if minLen, ok := node["minLength"].(float64); ok && utf8.RuneCountInString(v) < int(minLen) {
			fail("shorter than %d", int(minLen))
		}
	case map[string]any:
		required, _ := node["required"].([]any)
		for _, name := range required {
			if _, ok := v[fmt.Sprint(name)]; !ok {
				*errs = append(*errs, fieldError{Field: at + "/" + fmt.Sprint(name), Message: "required field is missing"})
			}
		}
		props, _ := node["properties"].(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(v)) {
			sub, known := props[name].(map[string]any)
			switch {
			case known:
				s.validate(sub, v[name], at+"/"+name, errs)
			case node["additionalProperties"] == false:
				*errs = append(*errs, fieldError{Field: at + "/" + name, Message: "unknown field"})
			}
		}
	case []any:
		if items, ok := node["items"].(map[string]any); ok {
			for i, element := range v {
				s.validate(items, element, at+"/"+strconv.Itoa(i), errs)
			}
		}
	}
}

func hasType(want string, value any) bool {
	switch want {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "number":
		_, ok := value.(json.Number)
		return ok
	case "integer":
		number, ok := value.(json.Number)
		if !ok {
			return false
		}
		_, err := number.Int64()
		return err == nil
	}
	return false
}

// semanticErrors — правила, яких підмножина схеми не виражає: поле, що
// стає обов'язковим за значенням іншого поля. Для finding вона ще й
// вписує обчислений fingerprint у запис.
func semanticErrors(kind string, rec map[string]any) []fieldError {
	var errs []fieldError
	need := func(field, when string) {
		if _, ok := rec[field]; !ok {
			errs = append(errs, fieldError{Field: "/" + field, Message: "required for " + when})
		}
	}
	text := func(field string) string {
		value, _ := rec[field].(string)
		return value
	}
	switch kind {
	case "vote":
		switch text("vote") {
		case "refute":
			need("control_anchor", "a refute vote")
		case "confirm":
			need("rank", "a confirm vote")
		case "unresolved":
			need("missing_fact", "an unresolved vote")
		}
	case "ledger-row":
		switch text("status") {
		case "reviewed":
			need("evidence", "a reviewed row")
		case "partial":
			need("remaining", "a partial row")
		case "blocked", "not-applicable":
			need("reason", "a "+text("status")+" row")
		}
	case "test-run":
		if rec["ran"] == true {
			need("exit", "a test that ran")
		} else {
			need("reason", "a test that did not run")
		}
	case "attack-path":
		if parts, _ := rec["fingerprints"].([]any); len(parts) < 2 {
			errs = append(errs, fieldError{Field: "/fingerprints", Message: "an attack path combines at least two findings"})
		}
	case "baseline-entry":
		if text("state") != "ACCEPTED_RISK" {
			errs = append(errs, fieldError{Field: "/state", Message: "only ACCEPTED_RISK is recorded by hand; diff computes the other states"})
		}
		need("reason", "ACCEPTED_RISK")
		need("date", "ACCEPTED_RISK")
	case "remediation":
		switch text("state") {
		case "permitted":
			need("granted_by", "a permission")
		case "not-fixed", "needs-decision":
			need("reason", "state "+text("state"))
		}
	case "finding", "candidate":
		if kind == "candidate" {
			if text("status") != "hardening" {
				break
			}
			for _, field := range []string{"affected_symbol", "vulnerability_mechanism", "violated_control", "protected_resource"} {
				need(field, "status hardening")
			}
			if len(errs) > 0 {
				break
			}
		}
		want := fingerprint(text("module"), text("affected_symbol"), text("vulnerability_mechanism"), text("violated_control"), text("protected_resource"))
		if got, ok := rec["fingerprint"]; ok && got != want {
			errs = append(errs, fieldError{Field: "/fingerprint", Message: fmt.Sprintf("is %v, computed %s from the five vocabulary fields", got, want)})
		}
		rec["fingerprint"] = want
	}
	return errs
}

// fingerprint не залежить від регістру, пробілів, номерів рядків і
// формулювань: п'ять нормалізованих полів, SHA-256, перші 16 hex.
func fingerprint(module, symbol, mechanism, control, resource string) string {
	parts := []string{module, symbol, mechanism, control, resource}
	for i, part := range parts {
		parts[i] = strings.ToLower(strings.Join(strings.Fields(part), " "))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(sum[:8])
}

// ---- snapshot ----

type snapshot struct {
	Target   string   `json:"target"`
	Revision string   `json:"revision"`
	Dirty    bool     `json:"dirty"`
	TreeHash string   `json:"tree_hash"`
	Modules  []string `json:"modules"`
	Scope    string   `json:"scope,omitempty"`
	Mode     string   `json:"mode"`
	Created  string   `json:"created"`
}

// takeSnapshot читає стан дерева. Хеш покриває вміст Go-файлів і файлів
// модуля, тож незакомічена зміна між запусками теж змінює snapshot.
func takeSnapshot(target string) (snapshot, error) {
	snap := snapshot{Target: target, Revision: "none", Modules: []string{}}
	hash := sha256.New()
	if rev, err := gitOutput(target, "rev-parse", "HEAD"); err == nil {
		snap.Revision = rev
		status, err := gitOutput(target, "status", "--porcelain=v1", "--", ".")
		if err != nil {
			return snap, fmt.Errorf("git status: %w", err)
		}
		snap.Dirty = status != ""
		fmt.Fprintf(hash, "%s\n%s\n", rev, status)
	}
	err := filepath.WalkDir(target, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != target && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "vendor" || name == "testdata" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") && name != "go.mod" && name != "go.sum" && name != "go.work" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(target, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%s\x00%x\n", filepath.ToSlash(rel), sha256.Sum256(data))
		if name == "go.mod" {
			if module := modulePath(data); module != "" {
				snap.Modules = append(snap.Modules, module)
			}
		}
		return nil
	})
	if err != nil {
		return snap, fmt.Errorf("read tree: %w", err)
	}
	slices.Sort(snap.Modules)
	snap.TreeHash = hex.EncodeToString(hash.Sum(nil))
	return snap, nil
}

func gitOutput(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

func modulePath(gomod []byte) string {
	for line := range strings.Lines(string(gomod)) {
		if fields := strings.Fields(line); len(fields) >= 2 && fields[0] == "module" {
			return strings.Trim(fields[1], `"`)
		}
	}
	return ""
}

// resolvePath дає абсолютний шлях без символічних посилань і для каталогу,
// якого ще немає: посилання розкриваються в найглибшому наявному предку.
func resolvePath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rest := ""
	for dir := abs; ; dir = filepath.Dir(dir) {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(resolved, rest), nil
		}
		if dir == filepath.Dir(dir) {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(dir), rest)
	}
}

// treeRoot — корінь, усередині якого сховищу бути не можна: git-репозиторій,
// інакше найближчий предок із go.work, інакше найближчий із go.mod, інакше
// сам target.
func treeRoot(target string) string {
	if top, err := gitOutput(target, "rev-parse", "--show-toplevel"); err == nil && top != "" {
		if resolved, err := filepath.EvalSymlinks(top); err == nil {
			return resolved
		}
	}
	for _, marker := range []string{"go.work", "go.mod"} {
		for dir := target; ; dir = filepath.Dir(dir) {
			if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
				return dir
			}
			if dir == filepath.Dir(dir) {
				break
			}
		}
	}
	return target
}

func isInside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// ---- читання сховища ----

type ledgerRow struct {
	Module    string `json:"module"`
	Entry     string `json:"entry"`
	Family    string `json:"family"`
	Variant   string `json:"variant"`
	Status    string `json:"status"`
	Remaining string `json:"remaining"`
	Reason    string `json:"reason"`
}

func (r ledgerRow) unit() string {
	return strings.Join([]string{r.Module, r.Entry, r.Family, r.Variant}, " ")
}

type candidate struct {
	ID     string `json:"id"`
	Family string `json:"family"`
	Module string `json:"module"`
	Sink   struct {
		File   string      `json:"file"`
		Line   json.Number `json:"line"`
		Symbol string      `json:"symbol"`
	} `json:"sink"`
	Status string `json:"status"`
}

// claimID закріплює ID за кандидатом. Той самий кандидат з рішенням має ті
// самі family, module і sink разом із symbol; інший під цим ID тихо замінив би першого.
func claimID(owners map[string]candidate, rec map[string]any) ([]fieldError, error) {
	data, err := json.Marshal(rec)
	if err != nil {
		return nil, err
	}
	var c candidate
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	owner, taken := owners[c.ID]
	if !taken {
		owners[c.ID] = c
		return nil, nil
	}
	if owner.Family == c.Family && owner.Module == c.Module && owner.Sink == c.Sink {
		return nil, nil
	}
	return []fieldError{{Field: "/id", Message: fmt.Sprintf("%s already names the %s candidate in %s at %s:%s with symbol %q; use a new id",
		c.ID, owner.Family, owner.Module, owner.Sink.File, owner.Sink.Line, owner.Sink.Symbol)}}, nil
}

type reviewRequest struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Closed bool   `json:"closed"`
}

type task struct {
	ID     string `json:"id"`
	Role   string `json:"role"`
	Status string `json:"status"`
}

type inventory struct {
	Module  string `json:"module"`
	Entries []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Name string `json:"name"`
	} `json:"entries"`
}

type finding struct {
	Fingerprint string   `json:"fingerprint"`
	Title       string   `json:"title"`
	Severity    string   `json:"severity"`
	Family      string   `json:"family"`
	Module      string   `json:"module"`
	Symbol      string   `json:"affected_symbol"`
	Mechanism   string   `json:"vulnerability_mechanism"`
	Control     string   `json:"violated_control"`
	Resource    string   `json:"protected_resource"`
	Entries     []string `json:"entries"`
}

type baselineEntry struct {
	Fingerprint string   `json:"fingerprint"`
	State       string   `json:"state"`
	Title       string   `json:"title,omitempty"`
	Severity    string   `json:"severity,omitempty"`
	Family      string   `json:"family,omitempty"`
	Module      string   `json:"module,omitempty"`
	Symbol      string   `json:"affected_symbol,omitempty"`
	Mechanism   string   `json:"vulnerability_mechanism,omitempty"`
	Control     string   `json:"violated_control,omitempty"`
	Resource    string   `json:"protected_resource,omitempty"`
	EntryNames  []string `json:"entry_names,omitempty"`
	Reason      string   `json:"reason,omitempty"`
	Date        string   `json:"date,omitempty"`
	SimilarTo   string   `json:"similar_to,omitempty"`
}

// readRecords читає JSON Lines; за ключем лишається останній запис, на
// місці першого. Відсутній файл — порожній список.
func readRecords[T any](path string, key func(T) string) ([]T, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var records []T
	index := map[string]int{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64<<10), maxRecordBytes)
	for line := 1; scanner.Scan(); line++ {
		if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
			continue
		}
		var rec T
		if err := json.Unmarshal(scanner.Bytes(), &rec); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, line, err)
		}
		if key == nil {
			records = append(records, rec)
			continue
		}
		k := key(rec)
		if at, seen := index[k]; seen {
			records[at] = rec
			continue
		}
		index[k] = len(records)
		records = append(records, rec)
	}
	return records, scanner.Err()
}

type store struct {
	dir        string
	rows       []ledgerRow
	candidates []candidate
	reviews    []reviewRequest
	tasks      []task
}

func openStore(dir string) (*store, error) {
	if dir == "" {
		return nil, errors.New("--store is required")
	}
	if _, err := os.Stat(filepath.Join(dir, "snapshot.json")); err != nil {
		return nil, fmt.Errorf("%s is not an audit store (no snapshot.json); run init first", dir)
	}
	s := &store{dir: dir}
	var err error
	if s.rows, err = readRecords(s.path("ledger-row"), ledgerRow.unit); err != nil {
		return nil, err
	}
	if s.candidates, err = readRecords(s.path("candidate"), func(c candidate) string { return c.ID }); err != nil {
		return nil, err
	}
	if s.reviews, err = readRecords(s.path("review-request"), func(r reviewRequest) string { return r.Kind + " " + r.Target }); err != nil {
		return nil, err
	}
	if s.tasks, err = readRecords(s.path("task"), func(t task) string { return t.ID }); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *store) path(kind string) string {
	return filepath.Join(s.dir, recordKinds[kind].file)
}

// ---- status ----

type coverage struct {
	Reviewed      int      `json:"reviewed"`
	Partial       int      `json:"partial"`
	Blocked       int      `json:"blocked"`
	Pending       int      `json:"pending"`
	NotApplicable int      `json:"not_applicable"`
	Denominator   int      `json:"denominator"`
	Ratio         *float64 `json:"ratio"`
}

func (c *coverage) count(status string) {
	switch status {
	case "reviewed":
		c.Reviewed++
	case "partial":
		c.Partial++
	case "blocked":
		c.Blocked++
	case "pending":
		c.Pending++
	case "not-applicable":
		c.NotApplicable++
	}
}

// finish рахує знаменник і частку; порожній знаменник дає null, а не 100%.
func (c *coverage) finish() {
	c.Denominator = c.Reviewed + c.Partial + c.Blocked + c.Pending
	if c.Denominator > 0 {
		c.Ratio = new(float64(c.Reviewed) / float64(c.Denominator))
	}
}

type coverageGroup struct {
	By  string `json:"by"`
	Key string `json:"key"`
	coverage
}

type reason struct {
	Code   string `json:"code"`
	Ref    string `json:"ref"`
	Detail string `json:"detail,omitempty"`
}

type candidateCounts struct {
	Total     int `json:"total"`
	Decided   int `json:"decided"`
	Undecided int `json:"undecided"`
}

type statusReport struct {
	Completion     string          `json:"completion"`
	Coverage       coverage        `json:"coverage"`
	Groups         []coverageGroup `json:"groups"`
	Candidates     candidateCounts `json:"candidates"`
	CoverageReview string          `json:"coverage_review"`
	Reasons        []reason        `json:"reasons"`
	Total          int             `json:"total"`
	Truncated      bool            `json:"truncated"`
}

// computeStatus — правило COMPLETE з AUDIT.md: жодного рядка pending,
// blocked чи partial, рішення для кожного кандидата і закритий coverage
// review інвентаризації.
func computeStatus(rows []ledgerRow, candidates []candidate, reviews []reviewRequest) statusReport {
	report := statusReport{Completion: "COMPLETE", Groups: []coverageGroup{}, Reasons: []reason{}}
	groups := map[[2]string]*coverage{}
	for _, row := range rows {
		report.Coverage.count(row.Status)
		for _, id := range [][2]string{{"module", row.Module}, {"family", row.Family}, {"variant", row.Variant}} {
			if groups[id] == nil {
				groups[id] = &coverage{}
			}
			groups[id].count(row.Status)
		}
		if row.Status == "pending" || row.Status == "blocked" || row.Status == "partial" {
			report.Reasons = append(report.Reasons, reason{Code: "ledger-" + row.Status, Ref: row.unit(), Detail: cmp.Or(row.Remaining, row.Reason)})
		}
	}
	report.Coverage.finish()
	for _, id := range slices.SortedFunc(maps.Keys(groups), func(a, b [2]string) int {
		return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1]))
	}) {
		groups[id].finish()
		report.Groups = append(report.Groups, coverageGroup{By: id[0], Key: id[1], coverage: *groups[id]})
	}
	if len(rows) == 0 {
		report.Reasons = append(report.Reasons, reason{Code: "ledger-empty", Ref: "coverage-ledger", Detail: "no ledger row was recorded"})
	}

	report.Candidates.Total = len(candidates)
	for _, c := range candidates {
		if c.Status != "" && c.Status != "pending" {
			report.Candidates.Decided++
			continue
		}
		report.Candidates.Undecided++
		report.Reasons = append(report.Reasons, reason{Code: "candidate-undecided", Ref: c.ID})
	}

	report.CoverageReview = "closed"
	inventoryReviews := 0
	for _, r := range reviews {
		if r.Kind != "inventory" {
			continue
		}
		inventoryReviews++
		if !r.Closed {
			report.CoverageReview = "open"
			report.Reasons = append(report.Reasons, reason{Code: "coverage-review-open", Ref: r.Target, Detail: "the inventory review is not closed"})
		}
	}
	if inventoryReviews == 0 {
		report.CoverageReview = "open"
		report.Reasons = append(report.Reasons, reason{Code: "coverage-review-open", Ref: "inventory", Detail: "no coverage review of the inventory was recorded"})
	}

	report.Total = len(report.Reasons)
	if report.Total > 0 {
		report.Completion = "INCOMPLETE"
	}
	return report
}

// ---- baseline ----

// classify порівнює findings нового аудиту з попереднім baseline. rechecked
// каже, чи всі рядки ledger для місця запису мають статус reviewed: без
// цього зникле finding є NOT_RECHECKED, а не FIXED.
func classify(findings, prior []baselineEntry, rechecked func(baselineEntry) bool) []baselineEntry {
	before := map[string]baselineEntry{}
	for _, entry := range prior {
		before[entry.Fingerprint] = entry
	}
	current := map[string]bool{}
	out := make([]baselineEntry, 0, len(findings)+len(prior))
	for _, entry := range findings {
		current[entry.Fingerprint] = true
		old, known := before[entry.Fingerprint]
		switch {
		case !known:
			entry.State = "NEW"
			// Той самий символ з іншим fingerprint — підказка людині, що
			// mechanism чи control могли назвати інакше; станом це не стає.
			for _, near := range prior {
				if near.Symbol != "" && near.Module == entry.Module && near.Symbol == entry.Symbol {
					entry.SimilarTo = near.Fingerprint
					break
				}
			}
		case old.State == "FIXED":
			entry.State = "REGRESSED"
		case old.State == "ACCEPTED_RISK":
			entry.State, entry.Reason, entry.Date = "ACCEPTED_RISK", old.Reason, old.Date
		default:
			entry.State = "EXISTING"
		}
		out = append(out, entry)
	}
	for _, old := range prior {
		if current[old.Fingerprint] {
			continue
		}
		switch {
		case old.State == "FIXED", rechecked(old):
			old.State, old.Reason, old.Date = "FIXED", "", ""
		case old.State != "ACCEPTED_RISK":
			old.State = "NOT_RECHECKED"
		}
		old.SimilarTo = ""
		out = append(out, old)
	}
	return out
}

// ---- підкоманди ----

func parseFlags(fs *flag.FlagSet, args []string) error {
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%s: %w", fs.Name(), err)
	}
	return nil
}

func emit(w io.Writer, asJSON bool, value any, text func()) error {
	if !asJSON {
		text()
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", data)
	return err
}

// truncate обрізає список до limit; 0 — без обмеження.
func truncate[T any](items []T, limit int) ([]T, bool) {
	if limit <= 0 || len(items) <= limit {
		return items, false
	}
	return items[:limit], true
}

func cmdInit(args []string, e env) (int, error) {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	target := fs.String("target", ".", "")
	dir := fs.String("store", "", "")
	mode := fs.String("mode", "full", "")
	scope := fs.String("scope", "", "")
	asJSON := fs.Bool("json", false, "")
	if err := parseFlags(fs, args); err != nil {
		return 0, err
	}
	if !slices.Contains([]string{"quick", "full", "deep"}, *mode) {
		return 0, fmt.Errorf("--mode %q: want quick, full, or deep", *mode)
	}
	root, err := resolvePath(*target)
	if err != nil {
		return 0, err
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return 0, fmt.Errorf("--target %s is not a directory", *target)
	}
	snap, err := takeSnapshot(root)
	if err != nil {
		return 0, err
	}
	snap.Scope, snap.Mode, snap.Created = *scope, *mode, e.now().UTC().Format(time.RFC3339)

	if *dir == "" {
		state := os.Getenv("XDG_STATE_HOME")
		if state == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return 0, fmt.Errorf("no --store and no home directory: %w", err)
			}
			state = filepath.Join(home, ".local", "state")
		}
		targetHash := sha256.Sum256([]byte(root))
		*dir = filepath.Join(state, "golang-skills", "security-audit", hex.EncodeToString(targetHash[:6]), e.now().UTC().Format("20060102T150405Z"))
	}
	storeDir, err := resolvePath(*dir)
	if err != nil {
		return 0, err
	}
	if top := treeRoot(root); isInside(top, storeDir) {
		return 0, fmt.Errorf("store %s is inside the audited tree %s; the audit must not write there", storeDir, top)
	}
	if _, err := os.Stat(filepath.Join(storeDir, "snapshot.json")); err == nil {
		return 0, fmt.Errorf("store %s is already initialized; use resume", storeDir)
	}
	for _, sub := range []string{"validations", "evidence"} {
		if err := os.MkdirAll(filepath.Join(storeDir, sub), 0o700); err != nil {
			return 0, err
		}
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(filepath.Join(storeDir, "snapshot.json"), append(data, '\n'), 0o600); err != nil {
		return 0, err
	}
	out := struct {
		Store    string   `json:"store"`
		Snapshot snapshot `json:"snapshot"`
	}{storeDir, snap}
	return exitClean, emit(e.stdout, *asJSON, out, func() { fmt.Fprintln(e.stdout, storeDir) })
}

func cmdAdd(args []string, e env) (int, error) {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	dir := fs.String("store", "", "")
	kind := fs.String("kind", "", "")
	limit := fs.Int("limit", 0, "")
	asJSON := fs.Bool("json", false, "")
	if err := parseFlags(fs, args); err != nil {
		return 0, err
	}
	info, ok := recordKinds[*kind]
	if !ok {
		return 0, fmt.Errorf("--kind %q: want one of %s", *kind, strings.Join(slices.Sorted(maps.Keys(recordKinds)), ", "))
	}
	if fs.NArg() > 1 {
		return 0, errors.New("add takes one record file, or - for stdin")
	}
	st, err := openStore(*dir)
	if err != nil {
		return 0, err
	}
	sch, err := loadSchema(e.schemaPath)
	if err != nil {
		return 0, err
	}
	values, err := readInput(cmp.Or(fs.Arg(0), "-"))
	if err != nil {
		return 0, err
	}

	var errs []fieldError
	records := make([]map[string]any, len(values))
	owners := map[string]candidate{}
	for _, c := range st.candidates {
		owners[c.ID] = c
	}
	for i, value := range values {
		var recErrs []fieldError
		sch.validate(sch.defs[*kind], value, "", &recErrs)
		// Схема вимагає об'єкт; без помилок схеми це він і є.
		if rec, isObject := value.(map[string]any); isObject && len(recErrs) == 0 {
			records[i] = rec
			recErrs = semanticErrors(*kind, rec)
			if *kind == "candidate" && len(recErrs) == 0 {
				if recErrs, err = claimID(owners, rec); err != nil {
					return 0, err
				}
			}
		}
		for _, fe := range recErrs {
			if len(values) > 1 {
				fe.Index = new(i)
			}
			errs = append(errs, fe)
		}
	}
	out := struct {
		Valid     bool         `json:"valid"`
		Kind      string       `json:"kind"`
		Stored    int          `json:"stored"`
		File      string       `json:"file,omitempty"`
		Errors    []fieldError `json:"errors"`
		Total     int          `json:"total"`
		Truncated bool         `json:"truncated"`
	}{Kind: *kind, Errors: []fieldError{}, Total: len(errs)}
	if len(errs) > 0 {
		// Усе або нічого: частково записаний пакет лишив би сховище в
		// стані, якого воркер не повертав.
		out.Errors, out.Truncated = truncate(errs, *limit)
		return exitFindings, emit(e.stdout, *asJSON, out, func() {
			for _, fe := range out.Errors {
				at := fe.Field
				if fe.Index != nil {
					at = fmt.Sprintf("[%d]%s", *fe.Index, fe.Field)
				}
				fmt.Fprintf(e.stdout, "invalid %s: %s: %s\n", *kind, at, fe.Message)
			}
			if out.Truncated {
				fmt.Fprintf(e.stdout, "… %d more\n", out.Total-len(out.Errors))
			}
		})
	}
	for _, rec := range records {
		file := info.file
		if *kind == "vote" {
			// subject пройшов шаблон схеми без роздільників шляху.
			file = filepath.Join(info.file, fmt.Sprint(rec["subject"])+".jsonl")
		}
		if err := writeRecord(filepath.Join(st.dir, file), rec, *kind == "graph"); err != nil {
			return 0, err
		}
		out.File = filepath.ToSlash(file)
	}
	out.Valid, out.Stored = true, len(records)
	return exitClean, emit(e.stdout, *asJSON, out, func() {
		fmt.Fprintf(e.stdout, "stored %d %s record(s) in %s\n", out.Stored, *kind, out.File)
	})
}

// readInput читає один запис або масив записів; "-" — stdin.
func readInput(name string) ([]any, error) {
	var in io.Reader = os.Stdin
	if name != "-" {
		file, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		in = file
	}
	data, err := io.ReadAll(io.LimitReader(in, maxRecordBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxRecordBytes {
		return nil, fmt.Errorf("%s is larger than %d bytes", name, maxRecordBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, fmt.Errorf("%s is not JSON: %w", name, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("%s holds more than one JSON value; pass one record or an array", name)
	}
	if list, ok := value.([]any); ok {
		return list, nil
	}
	return []any{value}, nil
}

func writeRecord(path string, rec any, replace bool) (err error) {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if replace {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	file, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	_, err = file.Write(append(data, '\n'))
	return err
}

func cmdStatus(args []string, e env) (int, error) {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	dir := fs.String("store", "", "")
	limit := fs.Int("limit", 0, "")
	asJSON := fs.Bool("json", false, "")
	if err := parseFlags(fs, args); err != nil {
		return 0, err
	}
	st, err := openStore(*dir)
	if err != nil {
		return 0, err
	}
	report := computeStatus(st.rows, st.candidates, st.reviews)
	report.Reasons, report.Truncated = truncate(report.Reasons, *limit)
	code := exitClean
	if report.Completion != "COMPLETE" {
		code = exitFindings
	}
	return code, emit(e.stdout, *asJSON, report, func() {
		c := report.Coverage
		ratio := "null"
		if c.Ratio != nil {
			ratio = fmt.Sprintf("%.1f%%", *c.Ratio*100)
		}
		fmt.Fprintf(e.stdout, "completion: %s\n", report.Completion)
		fmt.Fprintf(e.stdout, "coverage: %d/%d = %s\n", c.Reviewed, c.Denominator, ratio)
		fmt.Fprintf(e.stdout, "ledger: reviewed %d · partial %d · blocked %d · pending %d · not-applicable %d\n", c.Reviewed, c.Partial, c.Blocked, c.Pending, c.NotApplicable)
		fmt.Fprintf(e.stdout, "candidates: %d (decided %d, undecided %d)\n", report.Candidates.Total, report.Candidates.Decided, report.Candidates.Undecided)
		fmt.Fprintf(e.stdout, "coverage review: %s\n", report.CoverageReview)
		printReasons(e.stdout, report.Reasons, report.Total)
	})
}

func printReasons(w io.Writer, reasons []reason, total int) {
	for _, r := range reasons {
		line := fmt.Sprintf("  %s  %s", r.Code, r.Ref)
		if r.Detail != "" {
			line += " — " + r.Detail
		}
		fmt.Fprintln(w, line)
	}
	if total > len(reasons) {
		fmt.Fprintf(w, "  … %d more\n", total-len(reasons))
	}
}

func cmdFingerprint(args []string, e env) (int, error) {
	fs := flag.NewFlagSet("fingerprint", flag.ContinueOnError)
	names := []string{"module", "symbol", "mechanism", "control", "resource"}
	fields := map[string]*string{}
	for _, name := range names {
		fields[name] = fs.String(name, "", "")
	}
	asJSON := fs.Bool("json", false, "")
	if err := parseFlags(fs, args); err != nil {
		return 0, err
	}
	for _, name := range names {
		if strings.TrimSpace(*fields[name]) == "" {
			return 0, fmt.Errorf("fingerprint needs --module, --symbol, --mechanism, --control, and --resource; --%s is empty", name)
		}
	}
	fp := fingerprint(*fields["module"], *fields["symbol"], *fields["mechanism"], *fields["control"], *fields["resource"])
	out := struct {
		Fingerprint string `json:"fingerprint"`
	}{fp}
	return exitClean, emit(e.stdout, *asJSON, out, func() { fmt.Fprintln(e.stdout, fp) })
}

func cmdDiff(args []string, e env) (int, error) {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	dir := fs.String("store", "", "")
	baseline := fs.String("baseline", "", "")
	limit := fs.Int("limit", 0, "")
	asJSON := fs.Bool("json", false, "")
	if err := parseFlags(fs, args); err != nil {
		return 0, err
	}
	st, err := openStore(*dir)
	if err != nil {
		return 0, err
	}
	byFingerprint := func(b baselineEntry) string { return b.Fingerprint }
	var prior []baselineEntry
	if *baseline != "" {
		if _, err := os.Stat(*baseline); err != nil {
			return 0, fmt.Errorf("--baseline: %w", err)
		}
		if prior, err = readRecords(*baseline, byFingerprint); err != nil {
			return 0, fmt.Errorf("--baseline: %w", err)
		}
	}
	// Ризик, який користувач прийняв у цьому запуску, діє як запис baseline.
	accepted, err := readRecords(st.path("baseline-entry"), byFingerprint)
	if err != nil {
		return 0, err
	}
	for _, risk := range accepted {
		if i := slices.IndexFunc(prior, func(b baselineEntry) bool { return b.Fingerprint == risk.Fingerprint }); i >= 0 {
			prior[i].State, prior[i].Reason, prior[i].Date = risk.State, risk.Reason, risk.Date
		} else {
			prior = append(prior, risk)
		}
	}

	findings, err := readRecords(st.path("finding"), func(f finding) string { return f.Fingerprint })
	if err != nil {
		return 0, err
	}
	inventories, err := readRecords[inventory](st.path("inventory"), nil)
	if err != nil {
		return 0, err
	}
	// Entry ID живе один запуск; між аудитами місце впізнається за типом і
	// назвою входу.
	unitName := func(module, entry string) string {
		for _, inv := range inventories {
			for _, en := range inv.Entries {
				if inv.Module == module && en.ID == entry {
					return en.Type + " " + en.Name
				}
			}
		}
		return entry
	}
	current := make([]baselineEntry, 0, len(findings))
	for _, f := range findings {
		entry := baselineEntry{
			Fingerprint: f.Fingerprint, Title: f.Title, Severity: f.Severity, Family: f.Family, Module: f.Module,
			Symbol: f.Symbol, Mechanism: f.Mechanism, Control: f.Control, Resource: f.Resource,
		}
		for _, id := range f.Entries {
			entry.EntryNames = append(entry.EntryNames, unitName(f.Module, id))
		}
		current = append(current, entry)
	}
	rechecked := func(old baselineEntry) bool {
		matched := 0
		for _, row := range st.rows {
			if row.Module != old.Module || row.Family != old.Family {
				continue
			}
			if len(old.EntryNames) > 0 && !slices.Contains(old.EntryNames, unitName(row.Module, row.Entry)) {
				continue
			}
			if row.Status != "reviewed" {
				return false
			}
			matched++
		}
		return matched > 0
	}
	entries := classify(current, prior, rechecked)

	var lines bytes.Buffer
	counts := map[string]int{"NEW": 0, "EXISTING": 0, "FIXED": 0, "REGRESSED": 0, "ACCEPTED_RISK": 0, "NOT_RECHECKED": 0}
	for _, entry := range entries {
		counts[entry.State]++
		data, err := json.Marshal(entry)
		if err != nil {
			return 0, err
		}
		lines.Write(data)
		lines.WriteByte('\n')
	}
	next := filepath.Join(st.dir, "baseline.jsonl")
	if err := os.WriteFile(next, lines.Bytes(), 0o600); err != nil {
		return 0, err
	}
	out := struct {
		Baseline  string          `json:"baseline"`
		Counts    map[string]int  `json:"counts"`
		Entries   []baselineEntry `json:"entries"`
		Total     int             `json:"total"`
		Truncated bool            `json:"truncated"`
	}{Baseline: next, Counts: counts, Total: len(entries)}
	out.Entries, out.Truncated = truncate(entries, *limit)
	code := exitClean
	if counts["NEW"]+counts["REGRESSED"] > 0 {
		code = exitFindings
	}
	return code, emit(e.stdout, *asJSON, out, func() {
		for _, entry := range out.Entries {
			line := fmt.Sprintf("%-13s %s  %s", entry.State, entry.Fingerprint, cmp.Or(entry.Title, entry.Symbol))
			if entry.SimilarTo != "" {
				line += "  (same symbol as " + entry.SimilarTo + ")"
			}
			if entry.Reason != "" {
				line += "  — " + entry.Reason + " (" + entry.Date + ")"
			}
			fmt.Fprintln(e.stdout, line)
		}
		if out.Truncated {
			fmt.Fprintf(e.stdout, "… %d more\n", out.Total-len(out.Entries))
		}
		fmt.Fprintf(e.stdout, "baseline written to %s\n", out.Baseline)
	})
}

func cmdResume(args []string, e env) (int, error) {
	fs := flag.NewFlagSet("resume", flag.ContinueOnError)
	dir := fs.String("store", "", "")
	target := fs.String("target", ".", "")
	limit := fs.Int("limit", 0, "")
	asJSON := fs.Bool("json", false, "")
	if err := parseFlags(fs, args); err != nil {
		return 0, err
	}
	st, err := openStore(*dir)
	if err != nil {
		return 0, err
	}
	data, err := os.ReadFile(filepath.Join(st.dir, "snapshot.json"))
	if err != nil {
		return 0, err
	}
	var stored snapshot
	if err := json.Unmarshal(data, &stored); err != nil {
		return 0, fmt.Errorf("snapshot.json: %w", err)
	}
	root, err := resolvePath(*target)
	if err != nil {
		return 0, err
	}
	now, err := takeSnapshot(root)
	if err != nil {
		return 0, err
	}
	if now.Revision != stored.Revision || now.Dirty != stored.Dirty || now.TreeHash != stored.TreeHash {
		return 0, fmt.Errorf("the tree changed since this store's snapshot (revision %s, dirty %t → revision %s, dirty %t); records of two snapshots are not mixed: start a new run with init and compare with diff --baseline",
			stored.Revision, stored.Dirty, now.Revision, now.Dirty)
	}
	open := computeStatus(st.rows, st.candidates, st.reviews).Reasons
	for _, t := range st.tasks {
		if t.Status != "done" {
			open = append(open, reason{Code: "task-" + t.Status, Ref: t.ID, Detail: t.Role})
		}
	}
	out := struct {
		Snapshot  string   `json:"snapshot"`
		Open      []reason `json:"open"`
		Total     int      `json:"total"`
		Truncated bool     `json:"truncated"`
	}{Snapshot: "match", Total: len(open)}
	out.Open, out.Truncated = truncate(open, *limit)
	code := exitClean
	if out.Total > 0 {
		code = exitFindings
	}
	return code, emit(e.stdout, *asJSON, out, func() {
		fmt.Fprintf(e.stdout, "snapshot: match (revision %s)\nopen: %d\n", stored.Revision, out.Total)
		printReasons(e.stdout, out.Open, out.Total)
	})
}
