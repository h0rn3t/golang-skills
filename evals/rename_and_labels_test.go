package evals_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

const renameSource = `package example

import "encoding/json"

type Namer interface{ Name() string }

type User struct {
	Email string
}

func (u User) Name() string { return u.Email }

var _ Namer = User{}

func Encode(u User) ([]byte, error) { return json.Marshal(u) }
`

// renameModule створює модуль, у якому user_windows.go не входить до збірки
// на macOS і Linux.
func renameModule(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("gopls"); err != nil {
		if os.Getenv("GITHUB_ACTIONS") == "true" {
			t.Fatal("gopls is not on PATH: validate-skills.yml must install it")
		}
		t.Skip("gopls is not on PATH")
	}
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod":          "module example\n\ngo 1.27\n",
		"user.go":         renameSource,
		"user_windows.go": "package example\n\nfunc Label(u User) string { return u.Name() }\n",
		"user_test.go": `package example

import "testing"

func TestEncode(t *testing.T) {
	got, err := Encode(User{"x"})
	if want := "{\"Email\":\"x\"}"; err != nil || string(got) != want {
		t.Errorf("Encode = %s, %v; want %s", got, err, want)
	}
}
`,
	})
	return dir
}

func shell(t *testing.T, dir, command string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", "-c", command)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustShell(t *testing.T, dir, command string) string {
	t.Helper()
	out, err := shell(t, dir, command)
	if err != nil {
		t.Fatalf("%s: %v\n%s", command, err, out)
	}
	return out
}

// TestRenameMissesOtherBuilds виконує команди з каталогу. Якщо нова версія
// gopls оновить і user_windows.go, тест впаде: тоді виправте пораду.
func TestRenameMissesOtherBuilds(t *testing.T) {
	t.Parallel()
	dir := renameModule(t)
	_, block, _ := strings.Cut(guidanceRaw(t, "skills/go-code-refactor/references/CATALOG.md", "## Rename a symbol"), "```bash\n")
	block, _, _ = strings.Cut(block, "```")
	commands := strings.Split(strings.TrimSpace(block), "\n")
	if len(commands) != 4 {
		t.Fatalf("rename block has %d commands, want lookup, preview, apply and vet:\n%s", len(commands), block)
	}
	lookup, preview, apply, vetTarget := commands[0], commands[1], commands[2], commands[3]

	mustShell(t, dir, lookup)
	mustShell(t, dir, vetTarget)
	if out := mustShell(t, dir, preview); !strings.Contains(out, "+type Account struct") {
		t.Errorf("preview does not show the new name:\n%s", out)
	}
	mustShell(t, dir, apply)
	mustShell(t, dir, "go vet ./...")
	if out, err := shell(t, dir, vetTarget); err == nil || !strings.Contains(out, "undefined: User") {
		t.Errorf("%s: err = %v, want undefined: User\n%s", vetTarget, err, out)
	}
}

func TestRenameChangesJSONKey(t *testing.T) {
	t.Parallel()
	dir := renameModule(t)
	mustShell(t, dir, "go test ./...")
	mustShell(t, dir, "gopls rename -w user.go:8:2 Mail")
	mustShell(t, dir, "go vet ./...")
	if out, err := shell(t, dir, "go test ./..."); err == nil || !strings.Contains(out, `{"Mail":"x"}`) {
		t.Errorf("go test after the rename: err = %v, want the key Mail\n%s", err, out)
	}
}

func TestRenameRefusesBrokenInterface(t *testing.T) {
	t.Parallel()
	dir := renameModule(t)
	out, err := shell(t, dir, "gopls rename -w user.go:11:15 Label")
	if err == nil || !strings.Contains(out, "no longer assignable to interface Namer") {
		t.Errorf("rename of an interface method: err = %v, want a refusal\n%s", err, out)
	}
}

// TestTracebackPrintsGoroutineLabels перевіряє рядок про мітки горутин
// із SECRETS-AND-CRYPTO.md: дочірня горутина успадковує мітку.
func TestTracebackPrintsGoroutineLabels(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod": "module example\n\ngo 1.27\n",
		"main.go": `package main

import (
	"context"
	"runtime/pprof"
)

func main() {
	pprof.Do(context.Background(), pprof.Labels("email", "a@example.com"), func(context.Context) {
		go panic("boom")
		select {}
	})
}
`,
	})
	mustShell(t, dir, "go build -o app .")
	for _, tt := range []struct {
		command string
		want    bool
	}{
		{"env -u GODEBUG ./app", true},
		{"GODEBUG=tracebacklabels=0 ./app", false},
	} {
		out, err := shell(t, dir, tt.command)
		if err == nil || !strings.Contains(out, "panic: boom") {
			t.Fatalf("%s: err = %v, want a panic\n%s", tt.command, err, out)
		}
		if got := strings.Contains(out, "a@example.com"); got != tt.want {
			t.Errorf("%s: label in the traceback = %t, want %t\n%s", tt.command, got, tt.want, out)
		}
	}
}
