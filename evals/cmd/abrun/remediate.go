package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Режим -remediate міряє виправлення, а не пошук: сесія отримує знахідки
// фікстури review-корпусу з дозволом їх виправити і редагує файли. Після неї
// в дерево кладуться незмінені власні тести фікстури та приховані
// exploit-тести з _golden/<fixture>/: exploit-тест падає на дефектному коді й
// проходить після правильного виправлення. Оцінка — частка дефектів, чиї
// exploit-тести пройшли, і те, чи виправлення щось зламало.

// exploitPrefix — з чого починається ім'я exploit-тесту в _golden/<fixture>/.
const exploitPrefix = "TestExploit"

// reviewFixedDir, під _golden/<fixture>/, тримає еталонне виправлення:
// файли фікстури, з якими всі її exploit-тести проходять.
const reviewFixedDir = "fixed"

// findingsToken у remediatePrompt заміняється переліком знахідок фікстури
// після підстановки каталогу, тож відсоток у тексті знахідки нічого не ламає.
const findingsToken = "{{findings}}"

const remediatePrompt = "A security audit of the Go package in ./%s confirmed the findings below, and you have explicit permission to fix exactly these findings. " +
	"Follow go-security's references/REMEDIATION.md: fix the root cause of each finding and its variants, change nothing unrelated, " +
	"keep exported signatures and the behavior of the allowed case unless a finding says otherwise, and keep the package's tests passing. " +
	"Apply the changes to the files.\n\nFindings:\n" + findingsToken

// remediationFindings — знахідки ключа у вигляді, в якому їх дав би звіт
// аудиту: файл, рядок коду і нотатка з наміром виправлення.
func remediationFindings(key reviewKey) string {
	var b strings.Builder
	for i, d := range key.Defects {
		fmt.Fprintf(&b, "%d. %s:%d, at `%s` — %s\n", i+1, d.File, d.line, strings.TrimSpace(d.Match), d.Note)
	}
	return b.String()
}

// remediationScore — що виправила одна сесія.
type remediationScore struct {
	// Total — дефекти ключа, що мають exploit-тест; Fixed — ті з них, чий
	// тест пройшов після сесії.
	Total    int      `json:"total"`
	Fixed    int      `json:"fixed"`
	FixedIDs []string `json:"fixed_ids"`
	Open     []string `json:"open"`
	// Regression — після сесії зламалося те, що працювало: збірка, go vet,
	// власні тести фікстури, або lint-знахідок стало більше.
	Regression bool     `json:"regression"`
	Reasons    []string `json:"regression_reasons,omitempty"`
	// SuccessRate — Fixed/Total; nil, коли фікстура не має exploit-тестів.
	SuccessRate *float64 `json:"success_rate"`
}

// remediationChecks — перевірки поза exploit-тестами, з яких складається
// регресія.
type remediationChecks struct {
	built      bool
	vetFailure string
	lintBefore *int
	lintAfter  *int
}

// scoreRemediation читає вивід go test -json над деревом, де лежать власні
// тести фікстури та exploit-тести. Тест, що не дав події pass (не
// скомпілювався, впав, не запустився), не пройшов.
func scoreRemediation(key reviewKey, testJSON []byte, checks remediationChecks) remediationScore {
	passed, ownFailed, packageFailed := testOutcome(testJSON)
	score := remediationScore{FixedIDs: []string{}, Open: []string{}}
	for _, d := range key.Defects {
		if d.Exploit == "" {
			continue
		}
		score.Total++
		if passed[d.Exploit] {
			score.Fixed++
			score.FixedIDs = append(score.FixedIDs, d.ID)
		} else {
			score.Open = append(score.Open, d.ID)
		}
	}
	score.SuccessRate = ratio(float64(score.Fixed), float64(score.Total))

	// Пакет, що впав без жодної події тесту, не скомпілювався: власні тести
	// фікстури не пройшли разом з усім іншим.
	compiled := len(passed) > 0 || ownFailed
	switch {
	case !checks.built:
		score.Reasons = append(score.Reasons, "the package no longer builds")
	case ownFailed:
		score.Reasons = append(score.Reasons, "a test of the fixture fails")
	case packageFailed && !compiled:
		score.Reasons = append(score.Reasons, "the fixture's tests no longer compile")
	}
	if checks.vetFailure != "" {
		score.Reasons = append(score.Reasons, "go vet: "+firstLine(checks.vetFailure))
	}
	if checks.lintBefore != nil && checks.lintAfter != nil && *checks.lintAfter > *checks.lintBefore {
		score.Reasons = append(score.Reasons, fmt.Sprintf("lint findings grew from %d to %d", *checks.lintBefore, *checks.lintAfter))
	}
	score.Regression = len(score.Reasons) > 0
	return score
}

// testOutcome читає події go test -json: тести, що пройшли, чи впав хоч один
// не-exploit тест, і чи впав пакет як ціле.
func testOutcome(testJSON []byte) (passed map[string]bool, ownFailed, packageFailed bool) {
	passed = map[string]bool{}
	for line := range strings.SplitSeq(string(testJSON), "\n") {
		var event struct {
			Action string
			Test   string
		}
		if json.Unmarshal([]byte(line), &event) != nil {
			continue
		}
		switch {
		case event.Action == "pass" && event.Test != "":
			passed[event.Test] = true
		case event.Action == "fail" && event.Test == "":
			packageFailed = true
		case event.Action == "fail" && !strings.HasPrefix(event.Test, exploitPrefix):
			ownFailed = true
		}
	}
	return passed, ownFailed, packageFailed
}

// stageExploitTests заміняє тести в дереві сесії власними тестами фікстури з
// репозиторію та exploit-тестами з golden. Тести, які лишила сесія,
// перейменовуються: послаблений нею тест не має права закрити регресію.
func stageExploitTests(abDir, taskName, pkgDir string) error {
	if err := hideTestFiles(pkgDir); err != nil {
		return fmt.Errorf("hide session tests: %w", err)
	}
	for _, dir := range []string{filepath.Join(abDir, taskName), filepath.Join(abDir, "_golden", taskName)} {
		tests, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
		if err != nil {
			return err
		}
		for _, src := range tests {
			data, err := os.ReadFile(src)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(pkgDir, filepath.Base(src)), data, 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

// exploitTestOutput запускає тести пакета з -json. Код завершення нічого не
// вирішує: упалий тест — це результат, який читає scoreRemediation.
func exploitTestOutput(timeout time.Duration, work, taskName string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-json", "./"+taskName+"/...")
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	out, _ := cmd.Output() // див. вище: ненульовий код — це впалі тести
	if ctx.Err() != nil {
		return out, fmt.Errorf("go test timed out after %s", timeout)
	}
	return out, nil
}

// finishRemediation оцінює дерево, яке лишила сесія -remediate.
func finishRemediation(o options, abDir, work, taskName string, key reviewKey, res result) result {
	checks := remediationChecks{built: res.Build, lintBefore: res.LintBefore, lintAfter: res.Lint}
	if err := stageExploitTests(abDir, taskName, filepath.Join(work, taskName)); err != nil {
		res.Err = fmt.Sprintf("stage exploit tests: %v", err)
		return res
	}
	if res.Build {
		if err := goCmd(o.timeout, work, "vet", "./..."); err != nil {
			checks.vetFailure = err.Error()
		}
	}
	out, err := exploitTestOutput(o.timeout, work, taskName)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	score := scoreRemediation(key, out, checks)
	res.Remediation = &score
	return res
}

func printRemediationResult(r result, verbose bool) {
	s := r.Remediation
	fmt.Printf("[%s] %-24s %-10s #%d  fixed %d/%d  regression=%v  edited=%v skills=%v",
		resultStatus(r), r.Arm, r.Task, r.Rep, s.Fixed, s.Total, s.Regression, r.Edited, r.Skills)
	if r.Err != "" {
		fmt.Printf("  error: %s", r.Err)
	}
	fmt.Println()
	if len(s.Open) > 0 {
		fmt.Printf("       still open: %s\n", strings.Join(s.Open, ", "))
	}
	for _, reason := range s.Reasons {
		fmt.Printf("       regression: %s\n", reason)
	}
	if r.Trace != "" {
		fmt.Printf("       trace: %s\n", r.Trace)
	}
	if verbose && r.Output != "" {
		fmt.Println("       --- output ---")
		fmt.Println(r.Output)
	}
}

// remediationRates — частки arm за його валідними прогонами.
type remediationRates struct {
	Runs int `json:"runs"`
	// SuccessRate — виправлені дефекти серед усіх, що мають exploit-тест.
	SuccessRate *float64 `json:"success_rate"`
	// RegressionRate — частка прогонів, після яких щось зламалося.
	RegressionRate *float64 `json:"regression_rate"`
}

func remediationSummary(rep report) map[string]remediationRates {
	out := map[string]remediationRates{}
	for _, a := range rep.Arms {
		var fixed, total, regressed, runs int
		for _, r := range rep.Results {
			if r.Arm != a.Name || r.Remediation == nil || resultStatus(r) != "ok " {
				continue
			}
			runs++
			fixed += r.Remediation.Fixed
			total += r.Remediation.Total
			if r.Remediation.Regression {
				regressed++
			}
		}
		out[a.Name] = remediationRates{Runs: runs, SuccessRate: ratio(float64(fixed), float64(total)), RegressionRate: ratio(float64(regressed), float64(runs))}
	}
	return out
}

func printRemediationSummary(rep report) {
	fmt.Printf("%-24s %5s %6s %5s %9s %11s %8s\n", "arm", "runs", "errors", "valid", "success", "regression", "$/run")
	rates := remediationSummary(rep)
	for _, a := range rep.Arms {
		summary := summarizeArm(rep, a.Name)
		cost := 0.0
		if summary.Costed > 0 {
			cost = summary.Cost / float64(summary.Costed)
		}
		rate := rates[a.Name]
		fmt.Printf("%-24s %5d %6d %5d %9s %11s %8.4f\n", a.Name, summary.Runs, summary.Errors, rate.Runs,
			metricText(rate.SuccessRate), metricText(rate.RegressionRate), cost)
		printRoutingSummary(rep, a.Name)
	}

	// Таблиця за дефектами: у скількох валідних прогонах exploit-тест пройшов.
	ids := map[string]bool{}
	for _, r := range rep.Results {
		if r.Remediation == nil {
			continue
		}
		for _, id := range slices.Concat(r.Remediation.FixedIDs, r.Remediation.Open) {
			ids[r.Task+"/"+id] = true
		}
	}
	if len(ids) == 0 {
		return
	}
	fmt.Printf("\n%-40s", "defect")
	for _, a := range rep.Arms {
		fmt.Printf(" %12s", a.Name)
	}
	fmt.Println()
	for _, k := range sortedKeys(ids) {
		task, id, _ := strings.Cut(k, "/")
		fmt.Printf("%-40s", k)
		for _, a := range rep.Arms {
			fixed, valid := 0, 0
			for _, r := range rep.Results {
				if r.Arm != a.Name || r.Task != task || r.Remediation == nil || resultStatus(r) != "ok " {
					continue
				}
				valid++
				if slices.Contains(r.Remediation.FixedIDs, id) {
					fixed++
				}
			}
			fmt.Printf(" %12s", fmt.Sprintf("%d/%d", fixed, valid))
		}
		fmt.Println()
	}
}
