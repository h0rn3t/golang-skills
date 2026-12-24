package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The tokenizer and the redirect filter replaced Python's shlex and a
// regular expression; the wants are what those produced.
func TestShellTokens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want []string
	}{
		{"go vet ./... 2>&1 | tail -5", []string{"go", "vet", "./...", "2>", "&", "1", "|", "tail", "-5"}},
		{`echo "a b" 'c d' e\ f`, []string{"echo", "a b", "c d", "e f"}},
		{`bash -c "go vet . && gofmt -l ."`, []string{"bash", "-c", "go vet . && gofmt -l ."}},
		{"a;b&&c||d", []string{"a", ";", "b", "&&", "c", "||", "d"}},
		{`echo "x\"y" "a\b"`, []string{"echo", `x"y`, `a\b`}},
		{"cmd # comment\nnext", []string{"cmd", "next"}},
		{"ab#c d", []string{"ab"}},
		{"x>out y", []string{"x>out", "y"}},
		{"''", []string{""}},
	}
	for _, tt := range tests {
		got, err := shellTokens(tt.in)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("shellTokens(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
	if got, err := shellTokens(`unclosed "q`); err == nil {
		t.Errorf("shellTokens(unclosed quote) = %q, want an error", got)
	}
}

func TestWithoutOutputRedirects(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"go vet . 2>&1", "go vet .  "},
		{"go test >log.txt .", "go test   ."},
		{"a2>file", "a2 "},
		{`echo ">x" > y`, `echo ">x"  `},
		{"cmd &>> all.log tail", "cmd   tail"},
		{"x >&- y", "x   y"},
		{`x >   "a b" z`, "x   z"},
	}
	for _, tt := range tests {
		if got := withoutOutputRedirects(tt.in); got != tt.want {
			t.Errorf("withoutOutputRedirects(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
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
