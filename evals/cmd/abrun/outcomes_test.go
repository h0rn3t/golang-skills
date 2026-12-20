package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAblationBodyOnly(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"go-code", "go-testing"} {
		writeTestFile(t, filepath.Join(root, "skills", name, "SKILL.md"), "---\nname: "+name+"\ndescription: retain this description\n---\n# Original\n")
	}
	arms, clean, err := buildArms(root, "", t.TempDir(), "baseline,without-go-testing")
	defer clean()
	if err != nil || len(arms) != 2 {
		t.Fatal(err, arms)
	}
	for _, arm := range arms {
		b, err := os.ReadFile(filepath.Join(arm.dir, "skills/go-testing/SKILL.md"))
		if err != nil || !strings.Contains(string(b), "retain this description") || strings.Contains(string(b), "Original") != (arm.Name == "baseline") {
			t.Fatal(arm.Name, err, string(b))
		}
	}
}
func TestOutcomeDenominators(t *testing.T) {
	r := result{Arm: "baseline", Build: true, Edited: true, Golden: true, Cost: 2, Steps: &stepStats{Turns: 1, MeteredTurns: 1, InputTokens: 10, OutputTokens: 3, SessionMillis: 200}}
	failed := r
	failed.Golden = false
	m := outcomes([]result{r, failed}, "baseline")
	if m.Valid != 1 || *m.USD != 4 || *m.Tokens != 26 || *m.Millis != 400 {
		t.Fatal(m)
	}
	failed.Cost = 0
	failed.Steps = nil
	m = outcomes([]result{r, failed}, "baseline")
	if m.USD != nil || m.Tokens != nil || m.Millis != nil {
		t.Fatal(m)
	}
}
func TestContractProof(t *testing.T) {
	base, work := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(base, "task.go"), "package task\nfunc Value() int {return 0}\n")
	writeTestFile(t, filepath.Join(work, "task_test.go"), `package task; import "testing"; func TestValue(t *testing.T){if Value()!=1{t.Fatal("wrong")}}`)
	c := inspectContracts(base, work, "task", []byte(`{"Action":"pass","Test":"TestValue","Package":"abeval/task"}`), time.Minute)
	if c.Proven == nil || !*c.Proven || c.Executed != 1 || c.Added != 1 {
		t.Fatalf("%+v", c)
	}
}

func TestPairAblationsByTaskAndRep(t *testing.T) {
	arm := arm{Name: "without-go-testing", Ablated: "go-testing"}
	r := result{Arm: "baseline", Task: "a", Golden: true, Build: true, Edited: true, Skills: []string{"go-testing"}, Steps: &stepStats{Turns: 5}}
	other := r
	other.Arm = arm.Name
	other.Steps = &stepStats{Turns: 3}
	other.Golden = false
	unmatched := other
	unmatched.Rep = 1
	got := compareBody([]result{unmatched, r, other}, arm)
	if got.Pairs != 1 || got.Loaded != 1 || got.ValidDelta != 1 || *got.TurnsDelta != 2 {
		t.Fatal(got)
	}
}
func TestContractChanges(t *testing.T) {
	base, dir := t.TempDir(), t.TempDir()
	writeTestFile(t, filepath.Join(base, "x_test.go"), `package x;func TestOld(t *testing.T){t.Fatal("missing")};func TestLost(t *testing.T){}`)
	writeTestFile(t, filepath.Join(dir, "x_test.go"), `package x;func TestOld(t *testing.T){}`)
	c := inspectContracts(base, dir, "x", nil, 0)
	if c.Changed != 1 || c.Removed != 1 || len(c.AssertionChanges) != 1 {
		t.Fatal(c)
	}
}
