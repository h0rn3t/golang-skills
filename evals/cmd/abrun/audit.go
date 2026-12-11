package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Вимірювання security-аудиту на review-корпусі: частки поверх лічильників
// scoreReview, arm без моделі (gosec і govulncheck) та координований аудит
// -team. Ключ і парсер цитувань спільні з рев'ю, тож режими порівнюються
// між собою на тих самих фікстурах.

// auditMetrics — частки, якими порівнюють аудити. nil означає порожній
// знаменник: метрика без даних у звіті — null, а не нуль.
type auditMetrics struct {
	// Precision — знайдені дефекти ключа серед усього, що звіт назвав
	// знахідкою: found / (found + unkeyed + baits_hit).
	Precision *float64 `json:"precision"`
	Recall    *float64 `json:"recall"`
	F1        *float64 `json:"f1"`
	// FPRate — частка baits, названих знахідкою.
	FPRate *float64 `json:"fp_rate"`
	// ValidationAccuracy — частка правильних рішень серед елементів ключа,
	// про які звіт висловився: дефект лишився знахідкою, bait опинився серед
	// відхилених.
	ValidationAccuracy *float64 `json:"validation_accuracy"`
	CostPerFinding     *float64 `json:"cost_per_true_finding"`
}

// auditCounts — лічильники одного прогону або їхня сума за arm.
type auditCounts struct {
	found, total, unkeyed, baitsHit, baitTotal, decided, correct int
	cost                                                         float64
}

func (c auditCounts) plus(o auditCounts) auditCounts {
	return auditCounts{
		found: c.found + o.found, total: c.total + o.total, unkeyed: c.unkeyed + o.unkeyed,
		baitsHit: c.baitsHit + o.baitsHit, baitTotal: c.baitTotal + o.baitTotal,
		decided: c.decided + o.decided, correct: c.correct + o.correct, cost: c.cost + o.cost,
	}
}

func (c auditCounts) metrics() auditMetrics {
	m := auditMetrics{
		Precision:          ratio(float64(c.found), float64(c.found+c.unkeyed+c.baitsHit)),
		Recall:             ratio(float64(c.found), float64(c.total)),
		FPRate:             ratio(float64(c.baitsHit), float64(c.baitTotal)),
		ValidationAccuracy: ratio(float64(c.correct), float64(c.decided)),
	}
	if m.Precision != nil && m.Recall != nil && *m.Precision+*m.Recall > 0 {
		m.F1 = new(2 * *m.Precision * *m.Recall / (*m.Precision + *m.Recall))
	}
	// Вартість 0 — це сесія, що не повідомила її, а не безкоштовна знахідка.
	if c.cost > 0 {
		m.CostPerFinding = ratio(c.cost, float64(c.found))
	}
	return m
}

// ratio — num/den, або nil для порожнього знаменника.
func ratio(num, den float64) *float64 {
	if den == 0 {
		return nil
	}
	return new(num / den)
}

func (s *reviewScore) counts(cost float64) auditCounts {
	return auditCounts{
		found: s.Found, total: s.Total, unkeyed: s.Unkeyed, baitsHit: s.BaitsHit, baitTotal: s.BaitTotal,
		decided: s.ValidationDecided, correct: s.ValidationCorrect, cost: cost,
	}
}

// setCost перераховує частки з вартістю сесії: scoreReview її не знає.
func (s *reviewScore) setCost(cost float64) {
	s.auditMetrics = s.counts(cost).metrics()
}

// armAuditMetrics — частки arm за його валідними прогонами.
type armAuditMetrics struct {
	auditMetrics
	// Reproducibility — середній попарний Jaccard found_ids між повторами
	// одного arm на одній фікстурі; nil, коли пар немає (-n 1).
	Reproducibility *float64 `json:"reproducibility"`
}

func reviewMetrics(rep report) map[string]armAuditMetrics {
	out := map[string]armAuditMetrics{}
	for _, a := range rep.Arms {
		var counts auditCounts
		found := map[string][][]string{}
		for _, r := range rep.Results {
			if r.Arm != a.Name || r.Review == nil || resultStatus(r) != "ok " {
				continue
			}
			counts = counts.plus(r.Review.counts(r.Cost))
			found[r.Task] = append(found[r.Task], r.Review.FoundIDs)
		}
		var sum float64
		pairs := 0
		for _, task := range slices.Sorted(maps.Keys(found)) {
			runs := found[task]
			for i := range runs {
				for _, other := range runs[i+1:] {
					sum += jaccard(runs[i], other)
					pairs++
				}
			}
		}
		out[a.Name] = armAuditMetrics{auditMetrics: counts.metrics(), Reproducibility: ratio(sum, float64(pairs))}
	}
	return out
}

// jaccard — частка спільних id серед усіх названих; два порожні набори
// однакові.
func jaccard(a, b []string) float64 {
	union := map[string]bool{}
	shared := 0
	for _, id := range a {
		union[id] = true
	}
	for _, id := range b {
		if slices.Contains(a, id) {
			shared++
		}
		union[id] = true
	}
	if len(union) == 0 {
		return 1
	}
	return float64(shared) / float64(len(union))
}

func metricText(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.2f", *v)
}

func (m armAuditMetrics) line() string {
	return fmt.Sprintf("precision %s  F1 %s  FP rate %s  validation accuracy %s  $/true finding %s  reproducibility %s",
		metricText(m.Precision), metricText(m.F1), metricText(m.FPRate), metricText(m.ValidationAccuracy),
		metricText(m.CostPerFinding), metricText(m.Reproducibility))
}

// auditMode — режим аудиту у звіті: порожній, один аудитор (-audit) або
// координований аудит (-audit -team). Один аудитор і далі пишеться як true,
// тож звіти, збережені до появи -team, читаються і виглядають так само.
type auditMode string

const (
	auditSingle auditMode = "auditor"
	auditTeam   auditMode = "team"
)

func (m auditMode) MarshalJSON() ([]byte, error) {
	if m == auditSingle {
		return []byte("true"), nil
	}
	return json.Marshal(string(m))
}

func (m *auditMode) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "true":
		*m = auditSingle
	case "false", "null":
		*m = ""
	default:
		var mode string
		if err := json.Unmarshal(data, &mode); err != nil {
			return fmt.Errorf("audit mode: %w", err)
		}
		*m = auditMode(mode)
	}
	return nil
}

func (o options) auditMode() auditMode {
	switch {
	case o.team:
		return auditTeam
	case o.audit:
		return auditSingle
	}
	return ""
}

// teamAuditPrompt заміняє auditPrompt під -team. Формулювання цитувань і
// severity ті самі, що в reviewPrompt, тож звіт скориться тим самим ключем;
// окремий заголовок для відхилених кандидатів дає validation accuracy.
const teamAuditPrompt = "Perform a deep security audit of the Go package in ./%s as the coordinator of the plugin's security agents. " +
	"Follow go-security's references/AUDIT.md, references/VALIDATION.md, and references/ORCHESTRATION.md: " +
	"start go-security-mapper for the application map, a separate context for the coverage review of that map, " +
	"go-security-auditor workers for discovery, and go-security-validator for every vote, " +
	"and keep the run's records with the audit-store.sh script in its default store. " +
	"Report every security defect that survives validation as a finding with the file and line it is at (file.go:NN), " +
	"its severity (Must Fix, Should Fix, or Nit), what is wrong, and the fix; " +
	"list the candidates validation rejected under a \"Rejected candidates\" heading, each with its file.go:NN. " +
	"Do not modify any file; your final message is the audit report."

// defaultPrompt — промпт корпусу, коли -prompt не задано.
func defaultPrompt(o options) string {
	if o.remediate {
		return remediatePrompt
	}
	if o.team && o.voteModel != "" {
		return teamAuditPrompt + " The task tool here takes no model: " + altValidator +
			" is go-security-validator on " + o.voteModel + ", so cast each candidate's different-model vote through it."
	}
	if o.team {
		return teamAuditPrompt
	}
	return corpusPrompt(o.corpus, o.audit)
}

// toolsArm — arm без моделі: що кажуть самі інструменти на тій самій
// фікстурі. Він вмикається лише коли названий у -arms.
const toolsArm = "tools"

// armNamed каже, чи список -arms називає arm.
func armNamed(list, name string) bool {
	for item := range strings.SplitSeq(list, ",") {
		if strings.TrimSpace(item) == name {
			return true
		}
	}
	return false
}

// runToolsArm скорить вивід gosec і govulncheck ключем фікстури замість
// сесії моделі. Відсутній інструмент — помилка прогону, а не нульовий recall.
func runToolsArm(o options, abDir, work, taskName string, res result) result {
	key, err := loadReviewKey(filepath.Join(abDir, "_golden", taskName, reviewKeyFile), filepath.Join(abDir, taskName))
	if err != nil {
		res.Err = fmt.Sprintf("review key: %v", err)
		return res
	}
	if err := goCmd(o.timeout, work, "build", "./..."); err != nil {
		res.GoFail = err.Error()
	} else {
		res.Build = true
	}
	report, err := toolsReport(o.timeout, work, taskName, o.lintConfig)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	res.Output = report
	score := scoreReview(key, report)
	res.Review = &score
	return res
}

// toolsReport запускає gosec через golangci-lint і govulncheck у scratch-модулі
// та повертає їхні file:line як текст, який читає parseCitations.
func toolsReport(timeout time.Duration, work, pkg, config string) (string, error) {
	var report strings.Builder
	for _, tool := range []struct {
		name string
		args []string
		// findings — код завершення, яким інструмент повідомляє про знахідки.
		findings int
	}{
		{"golangci-lint", []string{
			"run", "--allow-parallel-runners", "--config", config, "--enable-only", "gosec", "--tests=false",
			"--output.text.print-issued-lines=false", "--output.text.colors=false", "--show-stats=false", "./" + pkg + "/...",
		}, 1},
		{"govulncheck", []string{"./" + pkg + "/..."}, 3},
	} {
		if _, err := exec.LookPath(tool.name); err != nil {
			return "", fmt.Errorf("environment: %s not found on PATH", tool.name)
		}
		out, err := toolOutput(timeout, work, tool.name, tool.args...)
		if exit, ok := errors.AsType[*exec.ExitError](err); err != nil && (!ok || exit.ExitCode() != tool.findings) {
			return "", fmt.Errorf("environment: %s: %w: %s", tool.name, err, firstLine(strings.TrimSpace(string(out))))
		}
		fmt.Fprintf(&report, "## %s\n\n%s\n", tool.name, toolFindings(string(out)))
	}
	return report.String(), nil
}

func toolOutput(timeout time.Duration, dir, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return out, fmt.Errorf("timed out after %s", timeout)
	}
	return out, err
}

// toolFindings лишає з виводу інструмента рядки, що називають file.go:NN.
func toolFindings(out string) string {
	var lines []string
	for line := range strings.SplitSeq(out, "\n") {
		if citation.MatchString(line) {
			lines = append(lines, "- "+strings.TrimSpace(line))
		}
	}
	if len(lines) == 0 {
		return "nothing reported\n"
	}
	return strings.Join(lines, "\n") + "\n"
}
