package main

// `abrun study` — офлайн-аналіз збережених звітів: внесок одного правила,
// порівняння прямого й делегованого виконання, дії агента та гіпотези про
// неявні кроки. Моделі не запускає і файли скілів не змінює. Формат опису —
// docs/MAINTAINER_GUIDE.md, «Offline study».

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	modeRule       = "rule"
	modeDelegation = "delegation"

	selectionForced = "forced"

	usageIncluded   = "includes_children"
	usageParentOnly = "parent_only"
)

type studySpec struct {
	Version   int              `json:"version"`
	Mode      string           `json:"mode,omitempty"`
	Rule      *studyRule       `json:"rule,omitempty"`
	Selection string           `json:"selection,omitempty"`
	Groups    []studyGroup     `json:"groups"`
	Train     []string         `json:"train,omitempty"`
	Held      []string         `json:"validation,omitempty"`
	Evidence  []clientEvidence `json:"evidence,omitempty"`
}

// studyRule називає одне правило: файл і розділ, де дозволена зміна,
// контрольні суми обох текстів та спостережувану дію.
type studyRule struct {
	ID        string   `json:"id"`
	File      string   `json:"file"`
	Section   string   `json:"section"`
	Before    string   `json:"before_sha256"`
	After     string   `json:"after_sha256"`
	AppliesTo []string `json:"applies_to,omitempty"`
	Action    struct {
		Do     string `json:"do"`
		Before string `json:"before,omitempty"`
	} `json:"action"`
}

type studyGroup struct {
	Before studySide `json:"before"`
	After  studySide `json:"after"`
}

type studySide struct {
	Report   string `json:"report"`
	Arm      string `json:"arm"`
	Snapshot string `json:"snapshot,omitempty"`
	// Далі — лише для mode "delegation".
	Contract    *studyContract `json:"contract,omitempty"`
	UsageScope  string         `json:"usage_scope,omitempty"`
	ChildTokens map[string]int `json:"child_tokens,omitempty"` // ключ "task#rep"
}

type studyContract struct {
	Budget      string `json:"budget"`
	Permissions string `json:"permissions"`
	Acceptance  string `json:"acceptance"`
}

type clientEvidence struct {
	Client  string `json:"client"`
	Version string `json:"client_version"`
	Check   string `json:"check"`
	Status  string `json:"status"`
	Task    string `json:"task"`
	Proof   string `json:"proof"`
}

type transitions struct {
	Pairs      int `json:"pairs"`
	BothPassed int `json:"both_passed"`
	BothFailed int `json:"both_failed"`
	Improved   int `json:"improved"`
	Regressed  int `json:"regressed"`
	// DiffPoints — різниця часток успіху after−before у відсоткових пунктах.
	DiffPoints *float64 `json:"success_diff_points,omitempty"`
}

func (t *transitions) add(before, after bool) {
	t.Pairs++
	switch {
	case before && after:
		t.BothPassed++
	case before:
		t.Regressed++
	case after:
		t.Improved++
	default:
		t.BothFailed++
	}
	t.DiffPoints = new(100 * float64(t.Improved-t.Regressed) / float64(t.Pairs))
}

// sideStats — виміри одного боку. Вони є й тоді, коли пару відхилено,
// тому старий звіт не втрачає доступних результатів.
type sideStats struct {
	Runs      int `json:"runs"`
	Successes int `json:"successes"`
	Leaked    int `json:"leaked"`
	BaitsHit  int `json:"baits_hit"`
	Blocks    int `json:"gate_blocks"`

	Tokens           *int     `json:"tokens,omitempty"`
	TokensPerSuccess *float64 `json:"tokens_per_success,omitempty"`
	TokensReason     string   `json:"tokens_reason,omitempty"`
	MeanMillis       *float64 `json:"mean_duration_ms,omitempty"`
}

type attempt struct {
	ID         string   `json:"id"`
	Task       string   `json:"task"`
	Success    bool     `json:"success"`
	Selection  string   `json:"selection"`
	Loaded     string   `json:"loaded"`
	Execution  string   `json:"execution"`
	Trace      string   `json:"trace"`
	Delegation string   `json:"delegation,omitempty"`
	Missed     []string `json:"review_missed,omitempty"`
	BaitsHit   []string `json:"review_baits_hit,omitempty"`

	key    string // "task#rep"
	side   int    // 0 before, 1 after
	events []action
	// harness — збій стенда: такий прогін нічого не каже про модель.
	harness bool
}

type divergence struct {
	Success    string `json:"success"`
	Failure    string `json:"failure"`
	Kind       string `json:"kind"` // missing або extra в невдалій спробі
	Action     string `json:"action"`
	SuccessPos int    `json:"success_position"`
	FailurePos int    `json:"failure_position"`
}

type groupReport struct {
	Model    string         `json:"model"`
	Effort   string         `json:"effort"`
	Reasons  []string       `json:"reasons,omitempty"`
	Rejected []string       `json:"rejected_pairs,omitempty"`
	Result   *transitions   `json:"result,omitempty"`
	Train    *transitions   `json:"train,omitempty"`
	Sides    [2]sideStats   `json:"before_after"`
	Attempts []attempt      `json:"attempts"`
	Diverge  []divergence   `json:"first_divergences,omitempty"`
	runners  map[string]int // runner → кількість after-прогонів
}

type hypothesis struct {
	Action string   `json:"action"`
	Pairs  []string `json:"pairs"`
}

type matrixCell struct {
	Status string   `json:"status"`
	Tasks  []string `json:"tasks,omitempty"`
	Proofs []string `json:"proofs,omitempty"`
}

type studyReport struct {
	Rule       string                           `json:"rule,omitempty"`
	Mode       string                           `json:"mode"`
	Groups     []groupReport                    `json:"groups"`
	Opposite   bool                             `json:"opposite_effects"`
	Hypotheses []hypothesis                     `json:"hypotheses,omitempty"`
	Matrix     map[string]map[string]matrixCell `json:"matrix"`
}

func studyCommand(args []string) error {
	if len(args) != 1 {
		return errors.New("study expects one experiment file")
	}
	out, err := runStudy(args[0])
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func runStudy(path string) (studyReport, error) {
	var spec studySpec
	data, err := os.ReadFile(path)
	if err != nil {
		return studyReport{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return studyReport{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := spec.validate(); err != nil {
		return studyReport{}, fmt.Errorf("%s: %w", path, err)
	}
	out := studyReport{Mode: spec.Mode}
	if spec.Rule != nil {
		out.Rule = spec.Rule.ID
	}
	base := filepath.Dir(path)
	seen := map[string]bool{}
	candidates := map[string][]string{}
	for _, g := range spec.Groups {
		group, explicit, err := spec.group(base, g)
		if err != nil {
			return studyReport{}, err
		}
		config := group.Model + "/" + group.Effort
		if seen[config] {
			return studyReport{}, fmt.Errorf("two groups for model and effort %q", config)
		}
		seen[config] = true
		spec.implicitSteps(group, len(out.Groups), explicit, candidates)
		out.Groups = append(out.Groups, group)
	}
	for _, name := range slices.Sorted(maps.Keys(candidates)) {
		if pairs := candidates[name]; len(pairs) >= 2 {
			out.Hypotheses = append(out.Hypotheses, hypothesis{name, pairs})
		}
	}
	if spec.Rule != nil {
		for _, task := range spec.Rule.AppliesTo {
			if !slices.ContainsFunc(out.Groups, func(g groupReport) bool {
				return slices.ContainsFunc(g.Attempts, func(a attempt) bool { return a.Task == task })
			}) {
				return studyReport{}, fmt.Errorf("%s: applies_to task %q is in no report", path, task)
			}
		}
	}
	improved, regressed := false, false
	for _, g := range out.Groups {
		if g.Result != nil && g.Result.DiffPoints != nil {
			improved = improved || *g.Result.DiffPoints > 0
			regressed = regressed || *g.Result.DiffPoints < 0
		}
	}
	out.Opposite = improved && regressed
	out.Matrix = clientMatrix(spec.Evidence, out.Groups)
	return out, nil
}

func (s *studySpec) validate() error {
	s.Mode = cmp.Or(s.Mode, modeRule)
	switch {
	case s.Version != 1:
		return fmt.Errorf("version = %d, want 1", s.Version)
	case s.Mode != modeRule && s.Mode != modeDelegation:
		return fmt.Errorf("unknown mode %q", s.Mode)
	case s.Mode == modeRule && s.Rule == nil:
		return errors.New("mode rule needs a rule")
	case s.Mode == modeDelegation && s.Rule != nil:
		return errors.New("mode delegation takes no rule")
	case s.Selection != "" && s.Selection != "automatic" && s.Selection != selectionForced:
		return fmt.Errorf("unknown selection %q", s.Selection)
	case len(s.Groups) == 0:
		return errors.New("no groups")
	}
	if r := s.Rule; r != nil {
		if r.ID == "" || r.Section == "" || r.Action.Do == "" || ruleSkill(r.File) == "" {
			return errors.New("rule needs id, a skills/go-*/ file, section and action.do")
		}
		for _, name := range []string{r.Action.Do, r.Action.Before} {
			if name != "" && !knownAction(name) {
				return fmt.Errorf("unknown action %q", name)
			}
		}
	}
	for _, task := range s.Held {
		if slices.Contains(s.Train, task) {
			return fmt.Errorf("task %q is in both train and validation", task)
		}
	}
	for _, e := range s.Evidence {
		if !slices.Contains(matrixClients, e.Client) || !slices.Contains(matrixChecks, e.Check) ||
			(e.Status != "pass" && e.Status != "fail") || e.Version == "" || e.Task == "" || e.Proof == "" {
			return fmt.Errorf("evidence for %q %q needs a known client and check, pass or fail, client_version, task and proof", e.Client, e.Check)
		}
	}
	return nil
}

func ruleSkill(file string) string {
	rest, ok := strings.CutPrefix(file, "skills/")
	name, _, _ := strings.Cut(rest, "/")
	if !ok || !filepath.IsLocal(file) {
		return ""
	}
	return normalizeSkill(name)
}

// group рахує одну конфігурацію моделі та effort. Другий результат — текст
// правила з обох знімків, щоб відрізнити явні кроки від неявних.
func (s *studySpec) group(base string, g studyGroup) (groupReport, string, error) {
	var out groupReport
	sides := [2]studySide{g.Before, g.After}
	var reports [2]report
	var runs [2]map[string]result
	rejected := map[string]string{}
	for i, side := range sides {
		path := resolveIn(base, side.Report)
		data, err := os.ReadFile(path)
		if err != nil {
			return out, "", err
		}
		if err := json.Unmarshal(data, &reports[i]); err != nil {
			return out, "", fmt.Errorf("%s: %w", path, err)
		}
		runs[i] = map[string]result{}
		for _, r := range reports[i].Results {
			if r.Arm != side.Arm {
				continue
			}
			key := fmt.Sprintf("%s#%d", r.Task, r.Rep)
			if _, dup := runs[i][key]; dup {
				rejected[key] = "duplicate run"
			}
			runs[i][key] = r
		}
		if len(runs[i]) == 0 {
			return out, "", fmt.Errorf("%s has no runs for arm %q", path, side.Arm)
		}
	}
	a, b := reports[0], reports[1]
	out.Model, out.Effort = a.Model, a.Effort
	out.Reasons = incompatible(s.Mode, a, b, sides)

	var explicit string
	if s.Mode == modeRule {
		reason, text := s.Rule.checkSnapshots(base, sides, reports)
		explicit = text
		if reason != "" {
			out.Reasons = append(out.Reasons, reason)
		}
	}

	direct, delegated := map[string]bool{}, map[string]bool{}
	for i, side := range sides {
		for _, key := range slices.Sorted(maps.Keys(runs[i])) {
			a := s.attempt(filepath.Dir(resolveIn(base, side.Report)), i, side, runs[i][key])
			out.Attempts = append(out.Attempts, a)
			if s.Mode != modeDelegation {
				continue
			}
			if i == 0 {
				direct[key] = a.Delegation == "direct"
			} else {
				delegated[key] = a.Delegation == "confirmed"
			}
		}
	}

	paired := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(union(runs[0], runs[1]))) {
		before, inBefore := runs[0][key]
		after, inAfter := runs[1][key]
		switch {
		case rejected[key] != "":
		case !inBefore || !inAfter:
			rejected[key] = "missing run on one side"
		case before.HarnessFailure || after.HarnessFailure:
			rejected[key] = "harness failure"
		case a.Remediate && (before.Remediation == nil || after.Remediation == nil || before.Remediation.Total <= 0 || after.Remediation.Total <= 0):
			rejected[key] = "no measurable remediation defects"
		case before.FixturePrompt != after.FixturePrompt:
			rejected[key] = "different task prompt"
		case s.Mode == modeDelegation && !direct[key]:
			rejected[key] = "direct execution not confirmed by the before trace"
		case s.Mode == modeDelegation && !delegated[key]:
			// Прапорець звіту доводить лише прохання делегувати.
			rejected[key] = "delegation not confirmed by the after trace"
		case (len(s.Train)+len(s.Held) > 0) && !slices.Contains(s.Train, before.Task) && !slices.Contains(s.Held, before.Task):
			rejected[key] = "task outside train and validation"
		default:
			paired[key] = true
		}
	}
	for _, key := range slices.Sorted(maps.Keys(rejected)) {
		out.Rejected = append(out.Rejected, key+": "+rejected[key])
	}

	if len(out.Reasons) == 0 {
		for _, key := range slices.Sorted(maps.Keys(paired)) {
			before, after := runs[0][key], runs[1][key]
			total := &out.Result
			if slices.Contains(s.Train, before.Task) {
				total = &out.Train
			}
			if *total == nil {
				*total = &transitions{}
			}
			(*total).add(succeeded(before), succeeded(after))
		}
	}

	out.runners = map[string]int{}
	for i, side := range sides {
		// Ефективність рахується на тих самих прогонах, що й якість:
		// повні пари відкладеної вибірки; без порівняння — усі прогони.
		var measured []string
		for _, key := range slices.Sorted(maps.Keys(runs[i])) {
			if len(out.Reasons) > 0 || (paired[key] && !slices.Contains(s.Train, runs[i][key].Task)) {
				measured = append(measured, key)
			}
		}
		out.Sides[i] = measure(s.Mode, side, runs[i], measured)
	}
	out.runners[b.Runner] = len(runs[1])
	if len(out.Reasons) == 0 {
		var eligible []attempt
		for _, a := range out.Attempts {
			if paired[a.key] && a.Trace == "complete" {
				eligible = append(eligible, a)
			}
		}
		out.Diverge = divergences(eligible)
	}
	return out, explicit, nil
}

func union[V any](a, b map[string]V) map[string]V {
	all := maps.Clone(a)
	maps.Copy(all, b)
	return all
}

func resolveIn(base, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(base, path)
}

// incompatible перелічує умови, які мають збігатися. Порожнє значення —
// теж причина: старий звіт не доводить, що умова була однакова.
func incompatible(mode string, a, b report, sides [2]studySide) []string {
	var reasons []string
	same := func(name string, x, y any) {
		if x != y {
			reasons = append(reasons, "different "+name)
		}
	}
	known := func(name, x, y string) {
		if x == "" || y == "" {
			reasons = append(reasons, "missing "+name)
		}
		same(name, x, y)
	}
	known("fixtures_sha256", a.Fixtures, b.Fixtures)
	known("corpus", a.Corpus, b.Corpus)
	known("prompt", a.Prompt, b.Prompt)
	known("runner", a.Runner, b.Runner)
	known("cli_version", a.CLI, b.CLI)
	known("model", a.Model, b.Model)
	same("effort", a.Effort, b.Effort)
	same("seed", a.Seed, b.Seed)
	same("shell", a.Shell, b.Shell)
	same("gopls", a.Gopls, b.Gopls)
	same("audit", a.Audit, b.Audit)
	same("remediate", a.Remediate, b.Remediate)
	same("repair", a.Repair, b.Repair)
	same("race_tests", a.RaceTests, b.RaceTests)
	same("opencode_hooks", a.OpencodeHooks, b.OpencodeHooks)
	if (sides[0].Arm == controlArm) != (sides[1].Arm == controlArm) {
		reasons = append(reasons, "the "+controlArm+" control measures the whole skill, not one rule")
	}
	tools := [2]string{a.Tools[sides[0].Arm], b.Tools[sides[1].Arm]}
	if mode == modeRule {
		known("tools", tools[0], tools[1])
		same("delegation", a.Delegate, b.Delegate)
		return reasons
	}
	known("tools", strings.ReplaceAll(tools[0], ",Agent", ""), strings.ReplaceAll(tools[1], ",Agent", ""))
	if a.Delegate || !b.Delegate {
		reasons = append(reasons, "delegation needs a direct before report and a -delegate after report")
	}
	x, y := sides[0].Contract, sides[1].Contract
	if x == nil || y == nil || x.Budget == "" || x.Permissions == "" || x.Acceptance == "" || *x != *y {
		reasons = append(reasons, "both sides need the same budget, permissions and acceptance")
	}
	if digest := armDigest(a, sides[0].Arm); digest == "" || digest != armDigest(b, sides[1].Arm) {
		reasons = append(reasons, "different or missing skill snapshot digest")
	}
	return reasons
}

func armDigest(rep report, name string) string {
	for _, a := range rep.Arms {
		if a.Name == name {
			return a.Digest
		}
	}
	return ""
}

// checkSnapshots перевіряє, що знімки відповідають звітам і різняться лише
// всередині названого розділу одного файлу.
func (r *studyRule) checkSnapshots(base string, sides [2]studySide, reports [2]report) (reason, text string) {
	var trees [2]map[string][]byte
	for i, side := range sides {
		if side.Snapshot == "" {
			return "missing snapshot", ""
		}
		dir := resolveIn(base, side.Snapshot)
		digest, err := pluginDigest(dir)
		if err != nil || digest != armDigest(reports[i], side.Arm) {
			return "snapshot does not match the report digest", ""
		}
		trees[i] = map[string][]byte{}
		for _, sub := range pluginSubdirs {
			err := fs.WalkDir(os.DirFS(dir), sub, func(path string, d fs.DirEntry, err error) error {
				if errors.Is(err, fs.ErrNotExist) && path == sub {
					return fs.SkipDir
				}
				if err != nil || d.IsDir() {
					return err
				}
				trees[i][path], err = os.ReadFile(filepath.Join(dir, path))
				return err
			})
			if err != nil {
				return "unreadable snapshot", ""
			}
		}
	}
	text = string(trees[0][r.File]) + "\n" + string(trees[1][r.File])
	for _, path := range slices.Sorted(maps.Keys(union(trees[0], trees[1]))) {
		if path != r.File && !bytes.Equal(trees[0][path], trees[1][path]) {
			return "change outside the rule: " + path, text
		}
	}
	var outside, section [2]string
	for i, want := range [2]string{r.Before, r.After} {
		data, ok := trees[i][r.File]
		sum := sha256.Sum256(data)
		if !ok || hex.EncodeToString(sum[:]) != want {
			return "rule file does not match its declared sha256", text
		}
		outside[i], section[i], ok = cutSection(string(data), r.Section)
		if !ok {
			return "rule section not found exactly once", text
		}
	}
	switch {
	case outside[0] != outside[1]:
		return "change outside the rule section of " + r.File, text
	case section[0] == section[1]:
		return "rule section did not change", text
	}
	return "", text
}

// cutSection відокремлює розділ від заголовка до наступного заголовка того
// самого або вищого рівня; заголовки у fenced-блоках не рахуються.
func cutSection(text, heading string) (outside, section string, ok bool) {
	level := len(heading) - len(strings.TrimLeft(heading, "#"))
	var out, in strings.Builder
	found, inside, fenced := 0, false, false
	for line := range strings.Lines(text) {
		trimmed := strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(strings.TrimSpace(trimmed), "```") {
			fenced = !fenced
		}
		if !fenced {
			depth := len(trimmed) - len(strings.TrimLeft(trimmed, "#"))
			switch {
			case trimmed == heading:
				found, inside = found+1, true
			case inside && depth > 0 && depth <= level:
				inside = false
			}
		}
		if inside {
			in.WriteString(line)
		} else {
			out.WriteString(line)
		}
	}
	return out.String(), in.String(), found == 1 && level > 0
}

// succeeded — результат завдання незалежно від того, чи виконано правило.
func succeeded(r result) bool {
	if resultStatus(r) != "ok " {
		return false
	}
	if r.Review != nil {
		return len(r.Review.Missed) == 0 && r.Review.BaitsHit == 0
	}
	if score := r.Remediation; score != nil {
		return r.Build && score.Total > 0 && score.Fixed == score.Total && !score.Regression
	}
	return r.Golden
}

func measure(mode string, side studySide, runs map[string]result, keys []string) sideStats {
	var s sideStats
	var tokens, millis, timed int
	reason := ""
	for _, key := range keys {
		r := runs[key]
		s.Runs++
		if succeeded(r) {
			s.Successes++
		}
		if r.Leaked {
			s.Leaked++
		}
		if r.Review != nil {
			s.BaitsHit += r.Review.BaitsHit
		}
		if r.Routing != nil {
			s.Blocks += r.Routing.GateBlocks
		}
		n, ms, ok := claudeSpend(r)
		if !ok {
			reason = "unknown token usage in " + key
		}
		tokens += n
		if ms > 0 {
			millis += ms
			timed++
		}
		if mode != modeDelegation {
			continue
		}
		// Дочірні токени додаються один раз: лише коли звіт батьківської
		// сесії їх не містить.
		switch side.UsageScope {
		case usageIncluded:
		case usageParentOnly:
			child, ok := side.ChildTokens[key]
			if !ok {
				reason = "unknown child session usage in " + key
			}
			tokens += child
		default:
			reason = "usage_scope must be " + usageIncluded + " or " + usageParentOnly
		}
	}
	if timed > 0 && timed == len(keys) {
		s.MeanMillis = new(float64(millis) / float64(timed))
	}
	switch {
	case len(keys) == 0:
		s.TokensReason = "no measured runs"
	case reason != "":
		s.TokensReason = reason
	default:
		s.Tokens = new(tokens)
		if s.Successes == 0 {
			s.TokensReason = "no successful runs"
		} else {
			s.TokensPerSuccess = new(float64(tokens) / float64(s.Successes))
		}
	}
	return s
}

// claudeSpend складає input, cache read, cache write та output усіх моделей
// сесії; thinking уже входить в output. Бракує будь-якої частини — ok false.
func claudeSpend(r result) (tokens, millis int, ok bool) {
	if r.Steps == nil || len(r.Steps.Claude) == 0 {
		return 0, 0, false
	}
	ok = true
	for _, session := range r.Steps.Claude {
		ok = ok && len(session.Models) > 0
		if session.Millis != nil {
			millis += *session.Millis
		}
		for _, m := range session.Models {
			for _, v := range []*int{m.Input, m.Read, m.Write, m.Output} {
				if v == nil {
					ok = false
					continue
				}
				tokens += *v
			}
		}
	}
	return tokens, millis, ok
}

// attempt розділяє вибір скіла, його завантаження, виконання правила та
// результат. Брак доказу — "unknown", а не "ні".
func (s *studySpec) attempt(reportDir string, i int, side studySide, r result) attempt {
	key := fmt.Sprintf("%s#%d", r.Task, r.Rep)
	a := attempt{ID: [2]string{"before", "after"}[i] + "/" + side.Arm + "/" + key, Task: r.Task, Success: succeeded(r), key: key, side: i, harness: r.HarnessFailure, Trace: "unmeasured"}
	if r.Review != nil {
		a.Missed, a.BaitsHit = r.Review.Missed, r.Review.BaitHitIDs
	}
	var skill string
	if s.Rule != nil {
		skill = ruleSkill(s.Rule.File)
	}
	var hinted bool
	if r.Trace != "" {
		if file, err := os.Open(resolveIn(reportDir, r.Trace)); err == nil {
			var complete bool
			a.events, hinted, complete = traceActions(file, skill)
			_ = file.Close() // читання вже завершене
			a.Trace = "partial"
			if complete {
				a.Trace = "complete"
			}
		}
	}
	if s.Rule == nil {
		a.Delegation = "unknown"
		if a.Trace == "complete" {
			a.Delegation = "direct"
			for _, e := range a.events {
				if e.Name() != "delegate:agent" {
					continue
				}
				if e.Status == "ok" {
					a.Delegation = "confirmed"
					break
				}
				a.Delegation = "failed"
			}
		}
		a.Selection, a.Loaded, a.Execution = "not_applicable", "not_applicable", "not_applicable"
		return a
	}
	complete := a.Trace == "complete"
	called, read := false, false
	for _, e := range a.events {
		if e.Name() == "skill_load:"+skill && e.Status == "ok" {
			called, read = called || !e.Read, read || e.Read
		}
	}
	a.Loaded = proven(called || read, complete, "confirmed", "not_loaded")
	switch {
	case s.Selection == selectionForced:
		a.Selection = "not_evaluated"
	case hinted:
		a.Selection = "hook_recommended"
	case read && !called:
		a.Selection = "read_directly"
	default:
		a.Selection = proven(called, complete, "automatic", "not_selected")
	}
	if len(s.Rule.AppliesTo) > 0 && !slices.Contains(s.Rule.AppliesTo, r.Task) {
		a.Execution = "not_applicable"
		return a
	}
	done := false
	for _, e := range a.events {
		if e.Status == "unknown" && e.Name() == s.Rule.Action.Before {
			a.Execution = "unknown"
			return a
		}
		if !e.performed() {
			continue
		}
		if e.Name() == s.Rule.Action.Before {
			a.Execution = proven(done, complete, "performed", "missed")
			return a
		}
		if e.Name() == s.Rule.Action.Do {
			done = true
		}
	}
	a.Execution = proven(done && s.Rule.Action.Before == "", complete, "performed", "missed")
	return a
}

// proven повертає yes за доказом, no — лише за повної траси.
func proven(seen, complete bool, yes, no string) string {
	switch {
	case seen:
		return yes
	case complete:
		return no
	}
	return "unknown"
}

// divergences зіставляє кожну невдалу спробу з успішною того самого
// завдання: спершу з тим самим повтором. Лише повні траси.
func divergences(all []attempt) []divergence {
	var out []divergence
	for _, failed := range all {
		if failed.Success {
			continue
		}
		match := -1
		for i, ok := range all {
			if ok.Success && ok.Task == failed.Task && (match < 0 || (ok.key == failed.key && all[match].key != failed.key)) {
				match = i
			}
		}
		if match < 0 {
			continue
		}
		if d, ok := firstDivergence(all[match].events, failed.events); ok {
			d.Success, d.Failure = all[match].ID, failed.ID
			out = append(out, d)
		}
	}
	return out
}

// firstDivergence вирівнює дії за найдовшою спільною підпослідовністю й
// повертає перший пропуск чи зайву дію. Позиції рахуються з 1.
func firstDivergence(ok, failed []action) (divergence, bool) {
	n, m := len(ok), len(failed)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if ok[i].Name() == failed[j].Name() {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < n && j < m && ok[i].Name() == failed[j].Name() {
		i, j = i+1, j+1
	}
	switch {
	case i == n && j == m:
		return divergence{}, false
	case i < n && (j == m || lcs[i+1][j] >= lcs[i][j+1]):
		return divergence{Kind: "missing", Action: ok[i].Name(), SuccessPos: i + 1, FailurePos: j + 1}, true
	}
	return divergence{Kind: "extra", Action: failed[j].Name(), SuccessPos: i + 1, FailurePos: j + 1}, true
}

// stepPhrases — словник: якими словами інструкція називає дію явно.
var stepPhrases = map[string]string{
	"check:go_test":  "go test",
	"check:go_vet":   "go vet",
	"check:go_build": "go build",
	"check:lint":     "golangci-lint",
	"read:go_test":   "read the tests",
	"read:go":        "read the code",
}

// implicitSteps збирає дії, які є в успішній спробі, відсутні в невдалій і
// не названі в тексті правила. Для гіпотези потрібні дві незалежні пари.
func (s *studySpec) implicitSteps(g groupReport, index int, explicit string, into map[string][]string) {
	if s.Rule == nil || explicit == "" {
		return // без знімків не довести, що крок неописаний
	}
	explicit = strings.ToLower(explicit)
	byID := map[string]attempt{}
	for _, a := range g.Attempts {
		byID[a.ID] = a
	}
	for _, d := range g.Diverge {
		ok, failed := byID[d.Success], byID[d.Failure]
		if slices.Contains(s.Held, failed.Task) {
			continue // відкладені приклади перевіряють уточнення, а не породжують його
		}
		absent := map[string]bool{}
		for _, e := range ok.events {
			if e.performed() {
				absent[e.Name()] = true
			}
		}
		for _, e := range failed.events {
			if e.performed() {
				delete(absent, e.Name())
			}
		}
		for name := range absent {
			phrase := stepPhrases[name]
			if skill, isLoad := strings.CutPrefix(name, "skill_load:"); isLoad {
				phrase = skill
			}
			if phrase == "" || strings.Contains(explicit, phrase) {
				continue
			}
			// Незалежність — за завданням і повтором: кілька порівнянь
			// одного прогону лишаються однією парою.
			pair := fmt.Sprintf("group %d %s: %s vs %s", index+1, failed.key, d.Success, d.Failure)
			prefix := fmt.Sprintf("group %d %s:", index+1, failed.key)
			if !slices.ContainsFunc(into[name], func(p string) bool { return strings.HasPrefix(p, prefix) }) {
				into[name] = append(into[name], pair)
			}
		}
	}
}

var (
	matrixClients = []string{"claude-code", "codex", "cursor"}
	matrixChecks  = []string{"packaging", "selection", "execution", "result"}
)

// clientMatrix лишає клітинку "unverified", поки для клієнта й перевірки
// немає доказу: ручного запису або прогону з адаптером.
func clientMatrix(evidence []clientEvidence, groups []groupReport) map[string]map[string]matrixCell {
	m := map[string]map[string]matrixCell{}
	for _, client := range matrixClients {
		m[client] = map[string]matrixCell{}
		for _, check := range matrixChecks {
			m[client][check] = matrixCell{Status: "unverified"}
		}
	}
	add := func(client, check, status, task, proof string) {
		c := m[client][check]
		if c.Status == "unverified" || status == "fail" {
			c.Status = status
		}
		if !slices.Contains(c.Tasks, task) {
			c.Tasks = append(c.Tasks, task)
		}
		if !slices.Contains(c.Proofs, proof) {
			c.Proofs = append(c.Proofs, proof)
		}
		m[client][check] = c
	}
	for _, e := range evidence {
		add(e.Client, e.Check, e.Status, e.Task, e.Proof+" ("+e.Version+")")
	}
	adapters := map[string]string{runnerClaude: "claude-code", runnerCodex: "codex"}
	for _, g := range groups {
		for runner := range g.runners {
			client := adapters[runner]
			if client == "" {
				continue
			}
			for _, a := range g.Attempts {
				if a.side != 1 || a.harness {
					continue
				}
				add(client, "result", "observed", a.Task, "report")
				if a.Selection == "automatic" || a.Selection == "read_directly" || a.Selection == "not_selected" {
					add(client, "selection", "observed", a.Task, "report")
				}
				if a.Execution == "performed" || a.Execution == "missed" {
					add(client, "execution", "observed", a.Task, "report")
				}
			}
		}
	}
	return m
}

// action — нормалізована подія траси. Команди, шляхи й вміст файлів сюди не
// потрапляють: лише тип і ціль із закритого набору.
type action struct {
	Type, Target string
	// Status: ok, failed (команда виконалася з ненульовим кодом), error
	// (виклик відхилено або він не вдався) чи unknown (результату немає).
	Status      string
	Read        bool // скіл прочитано файлом, а не викликом Skill
	id          string
	conditional bool // after &&, a failed Bash call cannot prove this command ran
}

func (a action) performed() bool {
	return a.Status == "ok" || (a.Type == "check" && a.Status == "failed")
}

func (a action) Name() string { return a.Type + ":" + a.Target }

// skillTarget обмежує ціль події назвою скіла, а не довільним рядком траси.
var skillTarget = regexp.MustCompile(`^go-[a-z0-9-]+$`)

var checkCommands = []struct{ command, target string }{
	{"go test", "go_test"}, {"go vet", "go_vet"}, {"go build", "go_build"}, {"golangci-lint", "lint"},
}

// bashChecks recognizes literal command positions without evaluating the trace.
// A failed && chain only proves that its first command ran.
func bashChecks(command, id string) ([]action, bool) {
	var checks []action
	conditional := false
	for {
		end := strings.IndexAny(command, ";&\n")
		part, rest := command, ""
		if end >= 0 {
			part, rest = command[:end], command[end:]
		}
		words, ok := codexLiteralWords(part)
		if !ok {
			return nil, false
		}
		if len(words) > 0 && words[0] == "rtk" {
			words = words[1:]
		}
		if len(words) > 0 {
			switch words[0] {
			case "if", "then", "else", "elif", "while", "until", "for", "case", "exit", "exec", "return", "set", "eval", "!":
				return nil, false
			}
			name := filepath.Base(words[0])
			if name == "go" && len(words) > 1 {
				name += " " + words[1]
			} else if name != "golangci-lint" {
				name = ""
			}
			for _, check := range checkCommands {
				if name == check.command {
					checks = append(checks, action{Type: "check", Target: check.target, id: id, conditional: conditional})
				}
			}
		}
		switch {
		case rest == "":
			return checks, true
		case strings.Contains(part, "#"), conditional && !strings.HasPrefix(rest, "&&") && strings.TrimSpace(rest[1:]) != "":
			return nil, false
		case strings.HasPrefix(rest, "&&"):
			conditional = true
			command = rest[2:]
		case rest[0] == '&':
			return nil, false
		default:
			conditional = false
			command = rest[1:]
		}
	}
}

// knownAction відповідає подіям, які породжує traceActions: одрук у правилі
// інакше виглядав би як невиконана дія.
func knownAction(name string) bool {
	kind, target, _ := strings.Cut(name, ":")
	switch kind {
	case "skill_load":
		return skillTarget.MatchString(target)
	case "read", "edit":
		return target == "go" || target == "go_test"
	case "check":
		return slices.ContainsFunc(checkCommands, func(c struct{ command, target string }) bool { return c.target == target })
	}
	return name == "delegate:agent"
}

var hookWord = regexp.MustCompile(`[a-z0-9-]+`)

// recommends каже, чи назвав хук саме цей скіл. SessionStart не рахується:
// він друкує однакові назви в кожній сесії, незалежно від завдання.
func recommends(event, text, skill string) bool {
	return !strings.HasPrefix(event, "SessionStart") && slices.Contains(hookWord.FindAllString(text, -1), skill)
}

// traceActions читає claude stream-json. Службові виклики пропускає.
// hinted означає, що хук назвав скіл у своєму повідомленні.
func traceActions(r io.Reader, skill string) (events []action, hinted, complete bool) {
	complete = true
	ended := false
	seen := map[string]bool{}
	status := map[string]string{}
	dec := json.NewDecoder(r)
	for {
		var e struct {
			Type      string `json:"type"`
			Subtype   string `json:"subtype"`
			HookName  string `json:"hook_name"`
			HookEvent string `json:"hook_event"`
			Output    string `json:"output"`
			Stderr    string `json:"stderr"`
			// Деякі системні події несуть тут простий рядок.
			Message json.RawMessage `json:"message"`
		}
		if err := dec.Decode(&e); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			complete = false
			break
		}
		switch {
		case e.Type == "result":
			ended = true
		case e.Type == "system" && e.Subtype == "hook_response":
			hinted = hinted || recommends(cmp.Or(e.HookEvent, e.HookName), e.Output+" "+e.Stderr, skill)
			continue
		case e.Type == "assistant", e.Type == "user", e.Subtype == "init":
			ended = false // -repair дописує другий хід після result першого
		}
		var content []struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			ToolUseID string          `json:"tool_use_id"`
			IsError   bool            `json:"is_error"`
			Content   json.RawMessage `json:"content"`
			Input     struct {
				Skill    string `json:"skill"`
				FilePath string `json:"file_path"`
				Command  string `json:"command"`
			} `json:"input"`
		}
		var message struct {
			Content json.RawMessage `json:"content"`
		}
		// Повідомлення-рядок і текстовий content не несуть викликів інструментів.
		if json.Unmarshal(e.Message, &message) != nil || json.Unmarshal(message.Content, &content) != nil {
			continue
		}
		for _, c := range content {
			switch c.Type {
			case "tool_result":
				status[c.ToolUseID] = "ok"
				if c.IsError {
					status[c.ToolUseID] = "error"
					if strings.HasPrefix(resultText(c.Content), "Exit code ") {
						status[c.ToolUseID] = "failed"
					}
				}
			case "tool_use":
				if seen[c.ID] {
					continue
				}
				seen[c.ID] = true
				add := func(kind, target string, read bool) {
					events = append(events, action{Type: kind, Target: target, Read: read, id: c.ID})
				}
				file := ""
				switch path := c.Input.FilePath; {
				case strings.HasSuffix(path, "_test.go"):
					file = "go_test"
				case strings.HasSuffix(path, ".go"):
					file = "go"
				}
				switch c.Name {
				case "Skill":
					if name := normalizeSkill(c.Input.Skill); skillTarget.MatchString(name) {
						add("skill_load", name, false)
					}
				case "Read":
					if filepath.Base(c.Input.FilePath) == "SKILL.md" {
						if name := normalizeSkill(filepath.Base(filepath.Dir(c.Input.FilePath))); skillTarget.MatchString(name) {
							add("skill_load", name, true)
						}
					} else if file != "" {
						add("read", file, false)
					}
				case "Edit", "Write", "MultiEdit":
					if file != "" {
						add("edit", file, false)
					}
				case "Bash":
					checks, ok := bashChecks(c.Input.Command, c.ID)
					if !ok && skill != "" && strings.Contains(c.Input.Command, "go") {
						complete = false
					}
					events = append(events, checks...)
				case "Agent", "Task":
					add("delegate", "agent", false)
				}
			}
		}
	}
	for i := range events {
		events[i].Status = cmp.Or(status[events[i].id], "unknown")
		if skill != "" && events[i].conditional && events[i].Status == "failed" {
			events[i].Status = "unknown"
		}
		complete = complete && events[i].Status != "unknown"
	}
	return events, hinted, complete && ended
}
