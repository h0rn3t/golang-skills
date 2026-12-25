package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The wants follow Bash: each row is the words of one simple command.
func TestParseShell(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want []string
	}{
		{"go vet ./... 2>&1 | tail -5", []string{"go vet ./...", "tail -5"}},
		{`echo "a b" 'c d' e\ f`, []string{"echo a b c d e f"}},
		{"a;b&&c||d", []string{"a", "b", "c", "d"}},
		{`echo "x\"y" "a\b"`, []string{`echo x"y a\b`}},
		{"cmd # comment\nnext", []string{"cmd", "next"}},
		{"ab#c d", []string{"ab#c d"}},
		{"go test >log.txt .", []string{"go test ."}},
		{"a2>file", []string{"a2"}},
		{"cmd &>> all.log tail", []string{"cmd tail"}},
		{`x >   "a b" z >&- y`, []string{"x z y"}},
		{"a \\\n b", []string{"a b"}},
		{"echo $((1<<2))\nnext", []string{"echo 0", "next"}},
		{"((n = 1 << 2))\nnext", []string{"next"}},
		{"((a); b)", []string{"a", "b"}},
		{"cat <<A <<'B'; next\none\nA\ntwo\nB\nlast", []string{"cat", "next", "last"}},
		{"cat <<-E\n\tdon't (\n\tE\nnext", []string{"cat", "next"}},
	}
	for _, tt := range tests {
		cmds, err := parseShell(tt.in)
		var got []string
		for _, c := range cmds {
			got = append(got, strings.Join(c.words, " "))
		}
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("parseShell(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
	for _, in := range []string{`unclosed "q`, "'q", "$(a", "`a", "${a"} {
		if got, err := parseShell(in); err == nil {
			t.Errorf("parseShell(%q) = %v, want an error", in, got)
		}
	}
}

func FuzzParseShell(f *testing.F) {
	for _, seed := range []string{"cat <<E | bash\ngo vet .\nE", "a \"$(b `c`)\" ${d:-$(e)} $((1+(2)))", "((", "<<", "\\"} {
		f.Add(seed)
	}
	f.Fuzz(func(_ *testing.T, text string) {
		_ = commandForms(text, "/p", 0) // must end without a panic on any text
	})
}

func TestCommandForms(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want []string
	}{
		{"go test -race ./... 2>&1 | tail -20", []string{"check"}},
		{"timeout -k 10 60 go vet .", []string{"check"}},
		{"env -C /tmp GOFLAGS= go -C x build ./...", []string{"check"}},
		{`bash -c "cd x && golangci-lint run ./..."`, []string{"check"}},
		{"bash /p/skills/go-performance/scripts/bench-compare.sh --verdict /tmp/s ./pkg", []string{"verdict"}},
		{"bash /p/skills/go-performance/scripts/bench-compare.sh --verdict=/tmp/s ./pkg", nil},
		{"bash /p/hooks/go-check-receipt.sh --gate /r /pkg", []string{"verifier"}},
		{"bash /elsewhere/go-check-receipt.sh --gate /r /pkg", nil},
		{"go mod tidy; ls", nil},
		{"bash /x/skills/go-security/scripts/check-bounds.sh --json ./...", []string{"check"}},

		// Text that is only stored or printed.
		{"cat > ci.sh <<'EOF'\nset -e\ngo vet ./...\nEOF", nil},
		{"cat <<EOF >notes.md\nDon't skip `echo x` or go test ./...\nEOF\nls", nil},
		{"cat <<-'EOF' | grep vet\n\tgo vet ./...\n\tEOF", nil},
		{"python3 - <<'EOF'\nprint('go vet')\ngo = 1\nEOF", nil},
		{"git commit -m \"$(cat <<'EOF'\nfix: don't run\n\ngo vet ./...\ngofmt -l .\nEOF\n)\"", nil},
		{"echo '$(go vet .)' \"\\$(go vet .)\"", nil},
		{"cat <<'EOF'\n$(go vet .)\nEOF", nil},
		{"bash ci.sh", nil},
		{"echo 'go vet .' || bash", nil},

		{"cat > x_test.go <<'EOF'\npackage x\n\n// Run: go test -race ./... && go vet ./...; gofmt -l .\nEOF", nil},
		{"python3 - <<'EOF' && ls\nfrom pathlib import Path\nPath('ci.sh').write_text('go test ./...\\n')\nEOF", nil},
		{"python3 -c 'print(\"x; go vet ./...\")'; ls", nil},
		{"cat >> README.md <<'EOF'\ngo test ./...\nEOF\ncat README.md && git diff --stat; ls", nil},

		// A change and a check in one call.
		{"cat > a.go <<'EOF' && go vet .\npackage a\nEOF", []string{"check"}},
		{"cat > a.go <<'EOF'\npackage a\nEOF\ngofmt -l .\ngo test ./...", []string{"check", "check"}},
		{"python3 - <<'EOF'\nopen('a.go', 'w').write('package a')\nEOF\ngo build ./...", []string{"check"}},
		{"python3 fix.py; go vet . && go test .", []string{"check", "check"}},
		{"sed -i 's/a/b/' a.go &&\n  go vet .", []string{"check"}},

		// The same text when Bash runs it.
		{"cat > ci.sh <<'EOF'\nls\nEOF\ngo vet ./...", []string{"check"}},
		{"cat > ci.sh <<'EOF'\ngo vet ./...\nEOF\nbash ./ci.sh", []string{"check"}},
		{"tee ci.sh <<'EOF' >/dev/null && chmod +x ci.sh && ./ci.sh\ngo vet ./...\nEOF", []string{"check"}},
		{"cat <<EOF\n$(go vet .)\nEOF", []string{"check"}},
		{"cat <<EOF\n`go vet .`\nEOF", []string{"check"}},
		{"bash <<'EOF'\ngo vet ./...\nEOF", []string{"check"}},
		{"bash -s -- a <<'EOF'\ngo vet ./...\nEOF", []string{"check"}},
		{"cat <<'EOF' | sh -e\ngo vet ./...\nEOF", []string{"check"}},
		{"printf 'cd x\\ngo vet .\\n' | bash", []string{"check"}},
		{"echo 'go vet .' |& bash", []string{"check"}},
		{"zsh <<< 'go vet .'", []string{"check"}},
		{"bash -euo pipefail -c 'go vet .'", []string{"check"}},
		{"sh -lc \"$(cat <<'EOF'\ngo vet .\nEOF\n)\"", []string{"check"}},
		{"eval 'go vet .'", []string{"check"}},
		{"out=$(go vet ./... 2>&1)", []string{"check"}},
		{`echo "result: $(go vet .)"`, []string{"check"}},
		{"echo `gofmt -l .`", []string{"check"}},
		{"diff <(gofmt -l .) want", []string{"check"}},
		{"if ! go vet .; then exit 1; fi", []string{"check"}},
		{"for d in a b; do (cd $d && time go test ./...); done", []string{"check"}},
		{"case $x in a) go vet .;; esac", []string{"check"}},
		{"{ go vet .; } && ls", []string{"check"}},
		{"go list ./... | xargs -n 1 go vet", []string{"check"}},
		{"echo a#b; go vet .", []string{"check"}},
		{"GOFLAGS=-mod=mod nohup nice -n 5 go test ./...", []string{"check"}},
	}
	for _, tt := range tests {
		var got []string
		for _, f := range commandForms(tt.in, "/p", 0) {
			got = append(got, f.kind)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("commandForms(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestHedged(t *testing.T) {
	t.Parallel()
	tests := []struct {
		line string
		want bool
	}{
		{"This change does not make Parse faster; it only removes one copy.", true},
		{"The pool isn't measurably faster here.", true},
		{"speedup: skipped (no verdict)", true},
		{"This doesn't change the API and makes Parse 3x faster.", false},
		{"It no longer allocates and runs 40% faster.", false},
		{"Run is now 3x faster.", false},
	}
	for _, tt := range tests {
		if got := hedged(tt.line); got != tt.want {
			t.Errorf("hedged(%q) = %t, want %t", tt.line, got, tt.want)
		}
	}
}

func TestNamesGo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		prompt string
		want   bool
	}{
		{"Rewrite this Python service in Go to cut latency", true},
		{"Port the CLI to Go on Linux", true},
		{"Go ahead and add a changelog entry", false},
		{"Go through the README and fix the typos", false},
		{"Fix the bug. Go to the handler first.", false},
		{"Напиши це на Go", true},
		{"edit internal/x/y.go", true},
		{"a Gopher drawing", false},
	}
	for _, tt := range tests {
		if got := namesGo(tt.prompt); got != tt.want {
			t.Errorf("namesGo(%q) = %t, want %t", tt.prompt, got, tt.want)
		}
	}
}

// The mentions are prompts from real sessions: a review file named by path, a
// review cited as the source of the work, and a word that only contains one.
func TestReviewAsked(t *testing.T) {
	t.Parallel()
	tests := []struct {
		prompt string
		want   bool
	}{
		{"сделай ревью изменений", true},
		{"зроби рев'ю змін", true},
		{"сделай код-ревью всего проекта поищи проблемы", true},
		{"Review the changes", true},
		{"can you review this PR?", true},
		{"do a code review of the diff", true},
		{"посмотри изменения и сделай ревью.", true},
		{"review-2026-10-22.md давай исправим оставшиеся пункты ревью", false},
		{"треба покращити скіли спираючись на ревью review-2026-10-28-anthropic.md", false},
		{"напиши короткий description сюди для reviewer", false},
		{"стиснення драбини, перебудова review/audit дасть профіт?", false},
		{"fix the review comments", false},
		{"/code-review ./orders", false},
	}
	for _, tt := range tests {
		if got := reviewAsked.MatchString(tt.prompt); got != tt.want {
			t.Errorf("reviewAsked.MatchString(%q) = %t, want %t", tt.prompt, got, tt.want)
		}
	}
}

func TestMentionedRouter(t *testing.T) {
	t.Parallel()
	tests := []struct{ prompt, want string }{
		{"use go-code for this", "go-code"},
		{"/opsx:apply add-auth /go-code", "go-code"},
		{"$go-code-refactor the store", "go-code-refactor"},
		{"read skills/go-code/SKILL.md", ""},
		{"go-code-reviewer is a name", ""},
		{"see go-code.md", ""},
		{"(golang-skills:go-code-review)", "go-code-review"},
	}
	for _, tt := range tests {
		if got := mentionedRouter(tt.prompt); got != tt.want {
			t.Errorf("mentionedRouter(%q) = %q, want %q", tt.prompt, got, tt.want)
		}
	}
}

func TestSharesState(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"A Meter is safe for concurrent\n// use by many handlers.":                       true,
		"concurrent requests for one account are normal":                                 true,
		"however many\n// requests for it arrive at the same time":                       true,
		"A failed fetch is returned to every caller waiting on it":                       true,
		"call Stop once, wait for Run to exit, then release the pool":                    true,
		"витримує одночасні запити":                                                      true,
		"Normalize trims each name. A cache of its results is one example.":              false,
		"A failure is reported to two audiences at once":                                 false,
		"Backoff returns how long to wait before retry attempt n":                        false,
		"Requests are sorted by ID. The report and the log are written at the same time": false,
	} {
		if got := sharesState(text); got != want {
			t.Errorf("sharesState(%q) = %t, want %t", text, got, want)
		}
	}
}

func TestStripHostTags(t *testing.T) {
	t.Parallel()
	in := "<ide_opened_file>The user opened golang-skills/MODERNIZATION.md</ide_opened_file>study this <agent-message>go test</agent-message>"
	if got, want := stripHostTags(in, true), " study this  "; got != want {
		t.Errorf("stripHostTags(agent) = %q, want %q", got, want)
	}
	if got, want := stripHostTags("<ide_selection>x", false), "<ide_selection>x"; got != want {
		t.Errorf("stripHostTags(unclosed) = %q, want %q", got, want)
	}
}

func TestPromptHints(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, src string
		want      []string
	}{
		{"aliased import", "package p\n\nimport h \"net/http\"\n\nfunc F(w h.ResponseWriter) {}\n", []string{"go-http"}},
		{"import alone", "package p\n\nimport _ \"database/sql\"\n", nil},
		{"grpc server", "package p\n\nimport \"google.golang.org/grpc\"\n\nvar srv = grpc.NewServer()\n", []string{"go-http"}},
		{"wrapped error", "package p\n\nimport \"fmt\"\n\nfunc F(err error) error { return fmt.Errorf(\"f: %w\", err) }\n", []string{"go-error-handling"}},
		{"retry stub", "package p\n\n// Get retries with backoff and honors Retry-After.\nfunc Get() { panic(\"not implemented\") }\n", []string{"go-resilience"}},
		{"Retry-After alone", "package p\n\n// Get reads the Retry-After header.\nfunc Get() { panic(\"not implemented\") }\n", nil},
		{"cache stub", "package p\n\n// Cache keeps each answer for ttl.\nfunc Get() { panic(\"not implemented\") }\n", []string{"go-performance"}},
		{"content hash", "package p\n\nimport \"crypto/sha256\"\n\nvar _ = sha256.Sum256\n", nil},
		{"ctx passed on", "package p\n\nimport \"context\"\n\nfunc F(ctx context.Context) error { return g(ctx) }\n", nil},
		{"context result", "package p\n\nimport \"context\"\n\nfunc WithTenant(ctx context.Context, tenant string) context.Context { return ctx }\n", []string{"go-context"}},
		{"cancelling stub", "package p\n\nimport \"context\"\n\n// Run cancels the ctx of the jobs still running.\nfunc Run(ctx context.Context) error { panic(\"not implemented\") }\n", []string{"go-error-handling", "go-context"}},
		{"handler stub reading a body", "package p\n\nimport \"net/http\"\n\n// NewHandler decodes the body into the account.\nfunc NewHandler() http.Handler { panic(\"not implemented\") }\n", []string{"go-http", "go-security"}},
		{"handler stub without a body", "package p\n\nimport \"net/http\"\n\n// NewHandler answers GET /health.\nfunc NewHandler() http.Handler { panic(\"not implemented\") }\n", []string{"go-http"}},
		{"body without a handler", "package p\n\n// Parse reads the body of a mail.\nfunc Parse(s string) string { panic(\"not implemented\") }\n", nil},
		{"cancel without a ctx", "package p\n\n// Cancel marks the order cancelled.\nfunc Cancel(id string) error { panic(\"not implemented\") }\n", []string{"go-error-handling"}},
		{"stub with an error among results", "package p\n\nfunc (s *S) Get(id string) (n int, err error) {\n\t// TODO\n\tpanic(`not implemented`)\n}\n", []string{"go-error-handling"}},
		{"stub with a func among results", "package p\n\nfunc Start(name string) (func() error, error) { panic(\"not implemented\") }\n", []string{"go-error-handling"}},
		{"stub whose func result alone returns an error", "package p\n\nfunc Lazy(name string) (bool, func() error) { panic(\"not implemented\") }\n", nil},
		{"stub that takes an error", "package p\n\nfunc Code(err error) int { panic(\"not implemented\") }\n\nfunc Log(err error) { panic(\"not implemented\") }\n", nil},
		{"error result outside the stub", "package p\n\nfunc Save() error { return nil }\n\nfunc Name() string { panic(\"not implemented\") }\n", nil},
		{"error result without a stub", "package p\n\nfunc Save() error { panic(\"unreachable\") }\n", nil},
	}
	for _, tt := range tests {
		if got := promptHints("/x/p.go", tt.src); !slices.Equal(got, tt.want) {
			t.Errorf("%s: promptHints = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// Готовий код, що складає помилку через fmt.Errorf без %w: рефакторинг міняє
// виклик на errors.New, і гейт вимагає go-error-handling. Підказка називає його
// заздалегідь, а перевірка самої правки лишається вузькою.
func TestFileHintsNameComposedErrors(t *testing.T) {
	t.Parallel()
	const src = "package p\n\nimport \"fmt\"\n\nfunc F(s string) error { return fmt.Errorf(\"render: row %s\", s) }\n"
	path := filepath.Join(t.TempDir(), "p.go")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := fileHints([]string{path}), []string{"go-error-handling"}; !slices.Equal(got, want) {
		t.Errorf("fileHints(Errorf without %%w) = %q, want %q", got, want)
	}
	if got := promptHints(path, src); len(got) != 0 {
		t.Errorf("promptHints(Errorf without %%w) = %q, want none", got)
	}
}

func TestEncode(t *testing.T) {
	t.Parallel()
	got := encode(object{{"decision", "block"}, {"reason", "a <b> ї"}, {"n", []string{"x", "y"}}})
	want := "{\"decision\": \"block\", \"reason\": \"a <b> \\u0457\", \"n\": [\"x\", \"y\"]}"
	if got != want {
		t.Errorf("encode = %s, want %s", got, want)
	}
}

func TestStatusForBounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		code int
		want string
	}{
		{0, "pass"},
		{1, "fail"},        // findings
		{2, "unavailable"}, // usage, helper build, or parse error
		{127, "unavailable"},
	}
	for _, tt := range tests {
		if got := statusFor("bounds", tt.code, ""); got != tt.want {
			t.Errorf(`statusFor("bounds", %d, "") = %q, want %q`, tt.code, got, tt.want)
		}
	}
}

func TestSecurityBoundaryHints(t *testing.T) {
	for _, tc := range []struct {
		edit string
		want bool
	}{
		{"To, Cc, Bcc []string", true},
		{"client.SendEmail(visible, hidden, text)", true},
		{"func Save(parts *multipart.Reader)", true},
		{"parts := multipart.NewReader(src, boundary)", true},
		{"func Apply(patch map[string]any)", true},
		{"fields := map[string]any{}", false},
		{"func Write(w *multipart.Writer)", false},
		{"client.SendEmailReport(job)", false},
		{"// client.SendEmail(a)\nvar sample = `patch map[string]any multipart.NewReader(src, b)`", false},
		{"provider.Send(Message{From: sender, To: recipients})", true},
		{"smtp.SendMail(addr, auth, from, recipients, body)", true},
		{"func Import(upload io.Reader) error", true},
		{"rows := csv.NewReader(src)", true},
		{"func serve(w http.ResponseWriter, r *http.Request) { decode(r.Body) }", true},
		{"func serve(w http.ResponseWriter, r *http.Request) { read(resp.Body) }", false},
		{"func serve(req *http.Request) { /* log(req.Body) */ }", false},
		{"rangeSpec{To: limit}", false},
		{"func Decode(src io.Reader) error", false},
		{"// Message{To: recipients}\nvar sample = \"csv.NewReader(src)\"", false},
	} {
		if got := slices.Contains(hints("send.go", tc.edit), "go-security"); got != tc.want {
			t.Errorf("security hint for %q = %v, want %v", tc.edit, got, tc.want)
		}
	}
}
