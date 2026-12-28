package evals_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildExampleModule writes files into a fresh module and runs go vet and
// go test -race over it. It complements runExampleTest, which only knows a
// single test file: several skills show a complete package main or a
// package with its own test.
func buildExampleModule(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module example\n\ngo 1.27\n"
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	defer startExampleLint(t, dir)()
	for _, args := range [][]string{{"vet", "./..."}, {"test", "-count=1", "-race", "./..."}} {
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", args[0], err, out)
		}
	}
}

func TestManifestExample(t *testing.T) {
	manifest := exampleBlock(t, "skills/go-code/references/NEW-CODE-EXAMPLES.md", "## A Plain Code Body")
	runExampleTest(t, `package example

import (
	"errors"
	"reflect"
	"testing"

	json "encoding/json/v2"
)

type File struct {
	Path       string
	Size       int64
	Executable bool
}

`+manifest+`
func TestManifest(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files []File
		want  string
	}{
		{
			name: "no files",
			want: "{\"build\":\"b\",\"largest\":\"\",\"total\":0,\"files\":[]}",
		},
		{
			name:  "zero-byte file",
			files: []File{{Path: "empty.txt", Executable: true}},
			want:  "{\"build\":\"b\",\"largest\":\"empty.txt\",\"total\":0,\"files\":[{\"path\":\"empty.txt\",\"size\":0}]}",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Manifest("b", tt.files)
			if err != nil {
				t.Fatalf("Manifest(%q, %v) = %s, %v; want %s, nil", "b", tt.files, got, err, tt.want)
			}
			var gotDoc, wantDoc any
			if err := json.Unmarshal(got, &gotDoc); err != nil {
				t.Fatalf("Manifest(%q, %v) = %q, want valid JSON: %v", "b", tt.files, got, err)
			}
			if err := json.Unmarshal([]byte(tt.want), &wantDoc); err != nil {
				t.Fatalf("decode expected JSON %q: %v", tt.want, err)
			}
			if !reflect.DeepEqual(gotDoc, wantDoc) {
				t.Errorf("Manifest(%q, %v) = %s, want %s", "b", tt.files, got, tt.want)
			}
		})
	}
}
`)
}

// The SSRF defenses are the security reference most likely to be copied
// verbatim: the allowlist must match whole labels and hold for the first
// request as well as every redirect, and the public client must refuse
// the literal addresses an attacker reaches for before it connects, including
// the CGNAT and NAT64 ranges netip's Is* methods do not cover.
func TestSecurityExampleSSRFTarget(t *testing.T) {
	allow := exampleBlock(t, "skills/go-security/references/INJECTION.md", "## Outbound URLs (SSRF)")
	client := exampleBlock(t, "skills/go-security/references/INJECTION.md", "### Arbitrary public destinations")
	runExampleTest(t, `package example
import ("fmt"; "net"; "net/http"; "net/http/httptest"; "net/netip"; "slices"; "strings"; "syscall"; "testing"; "time")
`+allow+client+`
func TestAllowedHost(t *testing.T) {
	for host, want := range map[string]bool{"partner.example": true, "api.partner.example": true, "evilpartner.example": false, "partner.example.evil": false} {
		if got := allowedHost(host, "partner.example"); got != want {
			t.Errorf("allowedHost(%q, %q) = %t, want %t", host, "partner.example", got, want)
		}
	}
}
func TestPartnerClientFirstRequest(t *testing.T) {
	for _, raw := range []string{
		"https://evilpartner.example/", "http://partner.example/", "https://partner.example:8443/",
		"https://169.254.169.254/latest", "http://127.0.0.1/",
	} {
		resp, err := partnerClient("partner.example").Get(raw)
		if err == nil {
			resp.Body.Close()
			t.Errorf("Get(%q) = nil error, want the destination refused", raw)
			continue
		}
		if !strings.Contains(err.Error(), "not allowlisted") {
			t.Errorf("Get(%q) error = %v, want the destination refused", raw, err)
		}
	}
}

// roundTripFunc stands in for the network, so an allowlisted https URL on
// port 443 can answer with a redirect.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPartnerClientRedirect(t *testing.T) {
	var sent []string
	network := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sent = append(sent, r.URL.String())
		h := http.Header{"Location": {"http://169.254.169.254/latest"}}
		return &http.Response{StatusCode: http.StatusFound, Header: h, Body: http.NoBody, Request: r}, nil
	})
	c := &http.Client{Transport: partnerTransport{"partner.example", network}}
	resp, err := c.Get("https://api.partner.example/hook")
	if err == nil {
		resp.Body.Close()
		t.Fatal("redirect off the allowlist was followed")
	}
	if !strings.Contains(err.Error(), "not allowlisted") {
		t.Errorf("Get error = %v, want the redirect refused", err)
	}
	if want := []string{"https://api.partner.example/hook"}; !slices.Equal(sent, want) {
		t.Errorf("requests sent = %q, want %q", sent, want)
	}
}

type trackedBody struct {
	strings.Reader
	closed bool
}

func (b *trackedBody) Close() error { b.closed = true; return nil }

// The RoundTripper contract: close the request body even when refusing it.
func TestPartnerClientClosesRefusedBody(t *testing.T) {
	body := &trackedBody{}
	resp, err := partnerClient("partner.example").Post("https://evil.example/", "text/plain", body)
	if err == nil {
		resp.Body.Close()
		t.Fatal("Post off the allowlist succeeded")
	}
	if !body.closed {
		t.Error("the refused request's body stayed open")
	}
}
func TestPublicClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	c := publicClient()
	for _, raw := range []string{
		srv.URL, "http://169.254.169.254/latest", "http://[::1]:1/", "http://10.0.0.8:1/", "http://0.0.0.0:1/",
		"http://100.100.100.200/latest/meta-data/", // CGNAT: Alibaba Cloud metadata
		"http://[64:ff9b::a9fe:a9fe]/latest",       // NAT64 form of 169.254.169.254
		"http://[64:ff9b::a9fe:a9fe%25lo]/latest",  // the same with a zone
		"http://240.0.0.1:1/", "http://255.255.255.255:1/",
		"http://[::a9fe:a9fe]/latest",        // IPv4-compatible form of 169.254.169.254
		"http://[::ffff:0:a9fe:a9fe]/latest", // IPv4-translated form
		"http://[2001:0:a9fe:a9fe::1]:1/",    // Teredo
		"http://[fec0::1]:1/",                // deprecated site-local
	} {
		resp, err := c.Get(raw)
		if err == nil {
			resp.Body.Close()
			t.Errorf("Get(%q) = nil error, want a blocked address range", raw)
			continue
		}
		if !strings.Contains(err.Error(), "blocked address range") {
			t.Errorf("Get(%q) error = %v, want a blocked address range", raw, err)
		}
	}
}
`)
}

// The TLS snippet must stay a valid tls.Config with only the field the
// reference says to set; the http.Server around it is go-http's.
func TestSecurityExampleTLSConfig(t *testing.T) {
	code := exampleBlock(t, "skills/go-security/references/SECRETS-AND-CRYPTO.md", "## TLS")
	runExampleTest(t, `package example
import ("crypto/tls"; "testing")
func config() *tls.Config {
`+code+`
	return cfg
}
func TestMinVersion(t *testing.T) {
	if got := config().MinVersion; got != tls.VersionTLS13 {
		t.Fatalf("MinVersion = %d, want %d", got, tls.VersionTLS13)
	}
}
`)
}

// The CORS middleware answers only exact listed origins, never "null", always
// varies on Origin, and trusts the same list in CrossOriginProtection, so a
// credentialed POST from the allowed origin is not rejected as CSRF.
func TestSecurityExampleCORS(t *testing.T) {
	code := exampleBlock(t, "skills/go-security/references/ACCESS-CONTROL.md", "CORS relaxes the same-origin policy")
	runExampleTest(t, `package example
import ("net/http"; "net/http/httptest"; "testing")
`+code+`
func TestWithCORS(t *testing.T) {
	const app = "https://app.example.com"
	h, err := withCORS(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), app)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, method, origin, site, wantACAO string
		preflight                            bool
		wantStatus                           int
	}{
		{name: "allowed GET", method: http.MethodGet, origin: app, site: "same-site", wantACAO: app, wantStatus: http.StatusOK},
		{name: "allowed POST", method: http.MethodPost, origin: app, site: "same-site", wantACAO: app, wantStatus: http.StatusOK},
		{name: "preflight", method: http.MethodOptions, origin: app, site: "same-site", preflight: true, wantACAO: app, wantStatus: http.StatusNoContent},
		{name: "foreign GET", method: http.MethodGet, origin: "https://evil.example", site: "cross-site", wantStatus: http.StatusOK},
		{name: "suffix GET", method: http.MethodGet, origin: "https://app.example.com.evil.example", site: "cross-site", wantStatus: http.StatusOK},
		{name: "null GET", method: http.MethodGet, origin: "null", site: "cross-site", wantStatus: http.StatusOK},
		{name: "foreign POST", method: http.MethodPost, origin: "https://evil.example", site: "cross-site", wantStatus: http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "https://api.example.com/items", nil)
			req.Header.Set("Origin", tt.origin)
			req.Header.Set("Sec-Fetch-Site", tt.site)
			if tt.preflight {
				req.Header.Set("Access-Control-Request-Method", http.MethodPost)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("%s from %q: status = %d, want %d", tt.method, tt.origin, rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tt.wantACAO {
				t.Errorf("%s from %q: Access-Control-Allow-Origin = %q, want %q", tt.method, tt.origin, got, tt.wantACAO)
			}
			if tt.wantStatus != http.StatusForbidden && rec.Header().Get("Vary") != "Origin" {
				t.Errorf("%s from %q: Vary = %q, want Origin", tt.method, tt.origin, rec.Header().Get("Vary"))
			}
		})
	}
}
`)
}

// The submitted-signature check accepts only a signature over the server's
// document, by a signing certificate that chains to the roots at the signing
// time and was issued to the user the request acts for.
func TestSecurityExampleSubmittedSignature(t *testing.T) {
	code := exampleBlock(t, "skills/go-security/references/SIGNATURES.md", "## Signatures the client submits")
	runExampleTest(t, `package example
import ("crypto/ecdsa"; "crypto/elliptic"; "crypto/rand"; "crypto/sha256"; "crypto/x509"; "crypto/x509/pkix"; "errors"; "fmt"; "math/big"; "testing"; "time")
`+code+`
func issue(t *testing.T, subject pkix.Name, usage x509.KeyUsage, pub *ecdsa.PublicKey, parent *x509.Certificate, parentKey *ecdsa.PrivateKey, notAfter time.Time) *x509.Certificate {
	t.Helper()
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               subject,
		NotBefore:             time.Unix(1_600_000_000, 0),
		NotAfter:              notAfter,
		KeyUsage:              usage,
		BasicConstraintsValid: true,
		IsCA:                  parent == nil,
	}
	if parent == nil {
		parent = tmpl
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, parentKey)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func TestVerifySubmittedSignature(t *testing.T) {
	newKey := func() *ecdsa.PrivateKey {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	caKey, otherCAKey, userKey := newKey(), newKey(), newKey()
	far, signedAt := time.Unix(1_900_000_000, 0), time.Unix(1_700_000_000, 0)
	const caUsage = x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature
	ca := issue(t, pkix.Name{CommonName: "root"}, caUsage, &caKey.PublicKey, nil, caKey, far)
	otherCA := issue(t, pkix.Name{CommonName: "other root"}, caUsage, &otherCAKey.PublicKey, nil, otherCAKey, far)
	user := pkix.Name{CommonName: "A. User", SerialNumber: "1234567890"}
	namesake := pkix.Name{CommonName: "A. User", SerialNumber: "999"}
	mine := issue(t, user, x509.KeyUsageDigitalSignature, &userKey.PublicKey, ca, caKey, far)
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	doc := []byte("request 42, version 3")
	digest := sha256.Sum256(doc)
	sig, err := ecdsa.SignASN1(rand.Reader, userKey, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name    string
		doc     []byte
		cert    *x509.Certificate
		wantErr bool
	}{
		{name: "valid", doc: doc, cert: mine},
		{name: "qualified certificate with content commitment only", doc: doc, cert: issue(t, user, x509.KeyUsageContentCommitment, &userKey.PublicKey, ca, caKey, far)},
		{name: "other document", doc: []byte("request 42, version 4"), cert: mine, wantErr: true},
		{name: "issued to a namesake", doc: doc, cert: issue(t, namesake, x509.KeyUsageDigitalSignature, &userKey.PublicKey, ca, caKey, far), wantErr: true},
		{name: "untrusted issuer", doc: doc, cert: issue(t, user, x509.KeyUsageDigitalSignature, &userKey.PublicKey, otherCA, otherCAKey, far), wantErr: true},
		{name: "not for signing", doc: doc, cert: issue(t, user, x509.KeyUsageKeyEncipherment, &userKey.PublicKey, ca, caKey, far), wantErr: true},
		{name: "expired when signed", doc: doc, cert: issue(t, user, x509.KeyUsageDigitalSignature, &userKey.PublicKey, ca, caKey, time.Unix(1_650_000_000, 0)), wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := verifySubmittedSignature(tt.doc, sig, tt.cert.Raw, roots, nil, signedAt, "1234567890")
			if gotErr := err != nil; gotErr != tt.wantErr {
				t.Fatalf("verifySubmittedSignature(%s) error = %v, want error presence = %t", tt.name, err, tt.wantErr)
			}
			if !tt.wantErr && got.Subject.CommonName != "A. User" {
				t.Errorf("verifySubmittedSignature(%s) certificate subject = %q, want the verified signer", tt.name, got.Subject.CommonName)
			}
		})
	}
}
`)
}

// The webhook check accepts only the exact signed bytes inside the tolerance
// window and returns the body it verified.
func TestSecurityExampleWebhook(t *testing.T) {
	code := exampleBlock(t, "skills/go-security/references/SIGNATURES.md", "## Inbound webhook signatures")
	runExampleTest(t, `package example
import ("crypto/hmac"; "crypto/sha256"; "encoding/hex"; "errors"; "io"; "net/http"; "net/http/httptest"; "strconv"; "strings"; "testing"; "time")
`+code+`
func TestVerifyWebhook(t *testing.T) {
	secret := []byte("whsec")
	now := time.Unix(1_700_000_000, 0)
	sign := func(key []byte, ts, body string) string {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(ts + "." + body))
		return hex.EncodeToString(mac.Sum(nil))
	}
	fresh := strconv.FormatInt(now.Unix(), 10)
	stale := strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10)
	const body = `+"`"+`{"event":"paid"}`+"`"+`
	for _, tt := range []struct {
		name, ts, sig, body string
		wantErr             bool
	}{
		{name: "valid", ts: fresh, sig: sign(secret, fresh, body), body: body},
		{name: "tampered body", ts: fresh, sig: sign(secret, fresh, body), body: `+"`"+`{"event":"refund"}`+"`"+`, wantErr: true},
		{name: "replayed", ts: stale, sig: sign(secret, stale, body), body: body, wantErr: true},
		{name: "swapped timestamp", ts: fresh, sig: sign(secret, stale, body), body: body, wantErr: true},
		{name: "other key", ts: fresh, sig: sign([]byte("other"), fresh, body), body: body, wantErr: true},
		{name: "not hex", ts: fresh, sig: "zz", body: body, wantErr: true},
		{name: "no timestamp", sig: sign(secret, "", body), body: body, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/hook", strings.NewReader(tt.body))
			req.Header.Set("X-Webhook-Timestamp", tt.ts)
			req.Header.Set("X-Webhook-Signature", tt.sig)
			got, err := verifyWebhook(httptest.NewRecorder(), req, secret, now)
			if gotErr := err != nil; gotErr != tt.wantErr {
				t.Fatalf("verifyWebhook(%s) error = %v, want error presence = %t", tt.name, err, tt.wantErr)
			}
			if !tt.wantErr && string(got) != tt.body {
				t.Errorf("verifyWebhook(%s) = %q, want %q", tt.name, got, tt.body)
			}
		})
	}
}
`)
}

// The login fragment hashes once for an unknown user, gives it the same error
// as a wrong password even when the guess equals the dummy hash, and waits for
// a hashing slot only as long as ctx allows.
func TestSecurityExampleLogin(t *testing.T) {
	code := exampleBlock(t, "skills/go-security/references/SECRETS-AND-CRYPTO.md", "The login around the hash")
	runExampleTest(t, `package example
import ("context"; "errors"; "testing")
var (
	ErrNoUser         = errors.New("no such user")
	ErrBadCredentials = errors.New("invalid email or password")
)
type credential struct{ UserID, Hash string }
type memStore map[string]credential
func (s memStore) Credential(_ context.Context, email string) (credential, error) {
	c, ok := s[email]
	if !ok {
		return credential{}, ErrNoUser
	}
	return c, nil
}
var verifyCalls int
func verify(c credential, pw string) bool { verifyCalls++; return c.Hash == pw }
type Auth struct {
	store memStore
	dummy credential
	slots chan struct{}
}
`+code+`
func TestLogin(t *testing.T) {
	a := &Auth{store: memStore{"ann@example.com": {UserID: "u1", Hash: "right"}}, dummy: credential{Hash: "dummy"}, slots: make(chan struct{}, 1)}
	for _, tt := range []struct {
		email, pw, wantID string
		wantErr           error
	}{
		{email: "ann@example.com", pw: "right", wantID: "u1"},
		{email: "ann@example.com", pw: "wrong", wantErr: ErrBadCredentials},
		{email: "bob@example.com", pw: "wrong", wantErr: ErrBadCredentials},
		{email: "bob@example.com", pw: "dummy", wantErr: ErrBadCredentials},
	} {
		verifyCalls = 0
		id, err := a.login(t.Context(), tt.email, tt.pw)
		if id != tt.wantID || !errors.Is(err, tt.wantErr) {
			t.Errorf("login(%q, %q) = %q, %v, want %q, %v", tt.email, tt.pw, id, err, tt.wantID, tt.wantErr)
		}
		if verifyCalls != 1 {
			t.Errorf("login(%q, %q) ran verify %d times, want 1", tt.email, tt.pw, verifyCalls)
		}
	}
	a.slots <- struct{}{} // every slot busy
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.login(ctx, "ann@example.com", "right"); !errors.Is(err, context.Canceled) {
		t.Errorf("login with no free slot and a cancelled ctx: error = %v, want %v", err, context.Canceled)
	}
}
`)
}

// The auth wrapper serves a listed public pattern without a session, answers
// 401 for a missing or unknown session and 503 when the store fails, never
// reaching the handler on either, and hands the handler the principal.
func TestSecurityExampleRequireAuth(t *testing.T) {
	code := exampleBlock(t, "skills/go-security/references/ACCESS-CONTROL.md", "## Authenticate the whole mux")
	runExampleTest(t, `package example
import ("context"; "errors"; "net/http"; "net/http/httptest"; "testing")
var ErrNoSession = errors.New("no session")
type SessionStore interface { Lookup(ctx context.Context, id string) (string, error) }
type memSessions map[string]string
func (m memSessions) Lookup(_ context.Context, id string) (string, error) {
	if id == "broken" { return "", errors.New("store down") }
	p, ok := m[id]
	if !ok { return "", ErrNoSession }
	return p, nil
}
type principalKey struct{}
func withPrincipal(ctx context.Context, p string) context.Context { return context.WithValue(ctx, principalKey{}, p) }
`+code+`
func TestRequireAuth(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
		p, _ := r.Context().Value(principalKey{}).(string)
		if p == "" { t.Errorf("GET /me reached the handler without a principal") }
		w.Write([]byte(p))
	})
	h := requireAuth(mux, memSessions{"s1": "ann"}, "GET /healthz")
	for _, tt := range []struct {
		path, cookie string
		wantCode     int
		wantBody     string
	}{
		{path: "/healthz", wantCode: http.StatusOK},
		{path: "/me", wantCode: http.StatusUnauthorized},
		{path: "/me", cookie: "nope", wantCode: http.StatusUnauthorized},
		{path: "/me", cookie: "broken", wantCode: http.StatusServiceUnavailable},
		{path: "/me", cookie: "s1", wantCode: http.StatusOK, wantBody: "ann"},
	} {
		req := httptest.NewRequest(http.MethodGet, tt.path, nil)
		if tt.cookie != "" { req.AddCookie(&http.Cookie{Name: "__Host-session", Value: tt.cookie}) }
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tt.wantCode {
			t.Errorf("GET %s with session %q = %d, want %d", tt.path, tt.cookie, rec.Code, tt.wantCode)
		}
		if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
			t.Errorf("GET %s with session %q body = %q, want %q", tt.path, tt.cookie, rec.Body.String(), tt.wantBody)
		}
	}
}
`)
}

// go-resilience's only code: the retry loop stops on success, on a
// non-retryable error, when the budget is spent, and when ctx ends; a
// server-requested delay is a floor, a wait past the deadline stops at once,
// and zero attempts is an error, not a success.
func TestResilienceExampleRetry(t *testing.T) {
	code := exampleBlock(t, "skills/go-resilience/SKILL.md", "## Retry Invariants")
	runExampleTest(t, `package example
import ("context"; "errors"; "math/rand/v2"; "testing"; "testing/synctest"; "time")
`+code+`
func TestInvalidDurations(t *testing.T) {
 for _,p:=range [][2]time.Duration{{-1,0},{0,-1},{time.Hour+1,0}}{
 if err:=retry(t.Context(),2,p[0],p[1],nil);err==nil{t.Fatal(p)}
 }
 calls:=0
 err:=retry(t.Context(),2,0,0,func(context.Context)(time.Duration,bool,error){calls++;return -1,true,errors.New("busy")})
 if err==nil||calls!=1{t.Fatal(err,calls)}
}
func TestRetry(t *testing.T) {
	ctx := t.Context()
	transient := errors.New("transient")
	calls := 0
	err := retry(ctx, 3, time.Millisecond, 2*time.Millisecond, func(context.Context) (time.Duration, bool, error) {
		calls++
		if calls < 3 { return 0, true, transient }
		return 0, false, nil
	})
	if err != nil || calls != 3 { t.Fatalf("recovers within budget: err=%v calls=%d, want nil after 3", err, calls) }

	calls = 0
	err = retry(ctx, 3, time.Millisecond, 2*time.Millisecond, func(context.Context) (time.Duration, bool, error) {
		calls++; return 0, false, errors.New("permanent")
	})
	if err == nil || calls != 1 { t.Fatalf("non-retryable: err=%v calls=%d, want error after 1 call", err, calls) }

	calls = 0
	err = retry(ctx, 3, time.Millisecond, 2*time.Millisecond, func(context.Context) (time.Duration, bool, error) {
		calls++; return 0, true, transient
	})
	if !errors.Is(err, transient) || calls != 3 { t.Fatalf("budget: err=%v calls=%d, want transient after 3 calls", err, calls) }

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	calls = 0
	err = retry(cancelled, 3, time.Second, time.Second, func(context.Context) (time.Duration, bool, error) {
		calls++; return 0, false, nil
	})
	if !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatalf("already cancelled: err=%v calls=%d, want Canceled before any call", err, calls)
	}
	for range 50 { // with a zero wait the timer is ready too, and a bare select picks either
		live, cancel := context.WithCancel(ctx)
		calls = 0
		err = retry(live, 3, 0, 0, func(context.Context) (time.Duration, bool, error) {
			calls++; cancel(); return 0, true, transient
		})
		if !errors.Is(err, context.Canceled) || !errors.Is(err, transient) || calls != 1 {
			t.Fatalf("cancelled during a zero wait: err=%v calls=%d, want Canceled joined with the attempt error after 1 call", err, calls)
		}
	}

	start := time.Now()
	_ = retry(ctx, 2, time.Millisecond, time.Millisecond, func(context.Context) (time.Duration, bool, error) {
		return 40 * time.Millisecond, true, transient
	})
	if d := time.Since(start); d < 40*time.Millisecond { t.Fatalf("Retry-After floor: waited %v, want >= 40ms", d) }

	synctest.Test(t, func(t *testing.T) {
		short, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
		defer cancel()
		start := time.Now()
		calls := 0
		err := retry(short, 3, time.Millisecond, time.Second, func(context.Context) (time.Duration, bool, error) {
			calls++; return 60 * time.Second, true, transient
		})
		if d := time.Since(start); d != 0 || calls != 1 || !errors.Is(err, transient) || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Retry-After past the deadline: waited %v, calls=%d, err=%v; want no wait, 1 call, the attempt error", d, calls, err)
		}
	})

	calls = 0
	err = retry(ctx, 0, time.Millisecond, time.Millisecond, func(context.Context) (time.Duration, bool, error) {
		calls++; return 0, false, nil
	})
	if err == nil || calls != 0 { t.Fatalf("zero attempts: err=%v calls=%d, want an error and no call", err, calls) }
	_ = rand.N[int]
}
`)
}

// The slogtest example is a complete test file; it has to pass slogtest's
// own cases against the stdlib JSON handler it uses as a stand-in.
func TestLoggingExampleSlogtest(t *testing.T) {
	code := exampleBlock(t, "skills/go-logging/references/LOGGING-PATTERNS.md", "## Testing with slogtest")
	buildExampleModule(t, map[string]string{"handler_test.go": code})
}

// The structured-logging pair (good and bad) must at least compile; sloglint,
// not vet, is what flags the bad half.
func TestLoggingExampleStructured(t *testing.T) {
	code := exampleBlock(t, "skills/go-logging/SKILL.md", "## Structured Logging")
	buildExampleModule(t, map[string]string{"log.go": `package example
import ("fmt"; "log/slog")
func placed(orderID int, total float64) {
` + code + `
}
`})
}

// The composed server is presented as a complete package main.
func TestHTTPExampleWebServer(t *testing.T) {
	code := exampleBlock(t, "skills/go-http/references/WEB-SERVER.md", "## Structure")
	buildExampleModule(t, map[string]string{"main.go": code})
}

// The synchronous-function example must compile as a whole declaration.
func TestConcurrencyExampleSynchronousFunctions(t *testing.T) {
	code := exampleBlock(t, "skills/go-concurrency/references/GOROUTINE-PATTERNS.md", "## Prefer Synchronous Functions")
	buildExampleModule(t, map[string]string{"work.go": `package example
type Item struct{}
type Result struct{}
func processItem(Item) (Result, error) { return Result{}, nil }
` + code + `
`})
}

func TestConcurrencyExampleChannelDirection(t *testing.T) {
	code := exampleBlock(t, "skills/go-concurrency/references/SYNC-PRIMITIVES.md", "## Channel Direction Examples")
	runExampleTest(t, `package example
import "testing"
`+code+`
func TestSum(t *testing.T) {
	ch := make(chan int, 3)
	ch <- 1; ch <- 2; ch <- 3
	close(ch)
	if got := sum(ch); got != 6 { t.Fatalf("sum = %d, want 6", got) }
}
`)
}

func TestConcurrencyExampleWaitGroupGo(t *testing.T) {
	code := exampleBlock(t, "skills/go-concurrency/SKILL.md", "**Joining a fixed pair**")
	runExampleTest(t, `package example
import ("context"; "sync"; "sync/atomic"; "testing")
var ran atomic.Int32
func process(context.Context, int) { ran.Add(1) }
func both(ctx context.Context, first, second int) {
`+code+`
}
func TestBoth(t *testing.T) {
	both(t.Context(), 1, 2)
	if got := ran.Load(); got != 2 { t.Fatalf("process ran %d times, want 2", got) }
}
`)
}

// Struct tags are the serialization contract the skill talks about; the
// example must produce exactly the bytes its tags promise under json v1.
func TestDefensiveExampleStructTags(t *testing.T) {
	code := exampleBlock(t, "skills/go-defensive/SKILL.md", "## Struct Field Tags")
	runExampleTest(t, `package example
import ("encoding/json"; "testing")
`+code+`
func TestTags(t *testing.T) {
	b, err := json.Marshal(User{Name: "a", Email: "b"})
	if err != nil || string(b) != `+"`"+`{"name":"a","email":"b"}`+"`"+` {
		t.Fatalf("Marshal = %s, %v", b, err)
	}
}
`)
}

// The root is opened once and held on the server; a name inside it reads,
// and a parent path, an absolute path, and a symlink out of it all fail.
// The delete example refuses the IDs that resolve to the root itself and
// removes exactly the one entry a canonical UUID names.
func TestDefensiveExampleDeleteByParsedID(t *testing.T) {
	code := exampleBlock(t, "skills/go-defensive/SKILL.md", "### Deletes Name What They Remove")
	runExampleTest(t, `package example
import ("net/http"; "net/http/httptest"; "os"; "path/filepath"; "testing"; "uuid")
type server struct { workspaces *os.Root }
func (s *server) remove(w http.ResponseWriter, r *http.Request) {
`+code+`
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}
func TestDelete(t *testing.T) {
	dir := t.TempDir()
	keep, gone := uuid.New().String(), uuid.New().String()
	for _, name := range []string{keep, gone} {
		if err := os.MkdirAll(filepath.Join(dir, name, "data"), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	s := &server{workspaces: root}
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /workspaces/{id}", s.remove)
	for _, path := range []string{"/workspaces/a%2F..", "/workspaces/%2E%2E", "/workspaces/not-a-uuid", "/workspaces/" + gone} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("DELETE", path, nil))
		_, keepErr := os.Stat(filepath.Join(dir, keep, "data"))
		_, goneErr := os.Stat(filepath.Join(dir, gone))
		if keepErr != nil {
			t.Fatalf("DELETE %s (status %d) removed another workspace: %v", path, w.Code, keepErr)
		}
		if path != "/workspaces/"+gone && (w.Code != http.StatusBadRequest || goneErr != nil) {
			t.Errorf("DELETE %s = %d, %v; want 400 and nothing removed", path, w.Code, goneErr)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
		t.Errorf("DELETE of its UUID left the workspace: %v", err)
	}
}
`)
}

func TestDefensiveExampleOpenRoot(t *testing.T) {
	code := exampleBlock(t, "skills/go-defensive/SKILL.md", "## Confine Filesystem Access")
	runExampleTest(t, `package example
import ("os"; "path/filepath"; "testing")
`+code+`
func TestOpenOutsideRoot(t *testing.T) {
	dir := t.TempDir()
	uploads := filepath.Join(dir, "uploads")
	secret := filepath.Join(dir, "secret")
	if err := os.Mkdir(uploads, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{secret: "secret", filepath.Join(uploads, "ok.txt"): "ok"} {
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(secret, filepath.Join(uploads, "link")); err != nil {
		t.Fatal(err)
	}
	s, err := newServer(uploads)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	if got, err := s.upload("ok.txt"); err != nil || string(got) != "ok" {
		t.Fatalf("upload(ok.txt) = %q, %v; want ok", got, err)
	}
	for _, name := range []string{"../secret", secret, "link"} {
		if got, err := s.upload(name); err == nil {
			t.Errorf("upload(%q) = %q, want an error", name, got)
		}
	}
}
`)
}

// The archive loop writes nested entries through the root and refuses the
// entries that escape it: parent and absolute names, links, and an archive
// over the size cap.
func TestDefensiveExampleExtractTar(t *testing.T) {
	code := exampleBlock(t, "skills/go-defensive/references/ARCHIVES.md", "# Archive Entries")
	runExampleTest(t, `package example
import ("archive/tar"; "bytes"; "errors"; "fmt"; "io"; "os"; "path"; "path/filepath"; "strings"; "testing")
`+code+`
func archive(t *testing.T, hdrs ...*tar.Header) *tar.Reader {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range hdrs {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(strings.Repeat("x", int(h.Size)))); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return tar.NewReader(&buf)
}
func TestExtract(t *testing.T) {
	parent := t.TempDir()
	dest := filepath.Join(parent, "dest")
	if err := os.Mkdir(dest, 0o750); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	err = extract(root, archive(t,
		&tar.Header{Name: "top.txt", Typeflag: tar.TypeReg, Size: 1, Mode: 0o600},
		&tar.Header{Name: "dir/", Typeflag: tar.TypeDir, Mode: 0o750},
		&tar.Header{Name: "a/b/c.txt", Typeflag: tar.TypeReg, Size: 2, Mode: 0o600},
	), 10)
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "a", "b", "c.txt")); err != nil || string(got) != "xx" {
		t.Fatalf("a/b/c.txt = %q, %v; want xx", got, err)
	}
	for _, hdr := range []*tar.Header{
		{Name: "../evil.txt", Typeflag: tar.TypeReg, Size: 1},
		{Name: "a/../../evil.txt", Typeflag: tar.TypeReg, Size: 1},
		{Name: filepath.Join(parent, "evil.txt"), Typeflag: tar.TypeReg, Size: 1},
		{Name: "link", Typeflag: tar.TypeSymlink, Linkname: parent},
		{Name: "hard", Typeflag: tar.TypeLink, Linkname: "top.txt"},
		{Name: "big.txt", Typeflag: tar.TypeReg, Size: 11},
		{Name: "skipped", Typeflag: 'Z', Size: 11}, // Next still reads its data
	} {
		if err := extract(root, archive(t, hdr), 10); err == nil {
			t.Errorf("extract(%q) succeeded, want an error", hdr.Name)
		}
	}
	many := make([]*tar.Header, maxEntries+1)
	for i := range many {
		many[i] = &tar.Header{Name: "dir/", Typeflag: tar.TypeDir, Mode: 0o750}
	}
	if err := extract(root, archive(t, many[:maxEntries]...), 10); err != nil {
		t.Errorf("extract of %d entries: %v", maxEntries, err)
	}
	if err := extract(root, archive(t, many...), 10); err == nil {
		t.Errorf("extract of %d entries without content succeeded, want an error", len(many))
	}
	for _, name := range []string{filepath.Join(parent, "evil.txt"), filepath.Join(dest, "link"), filepath.Join(dest, "big.txt")} {
		if _, err := os.Lstat(name); err == nil {
			t.Errorf("%s exists after a refused entry", name)
		}
	}
}
`)
}

// A panic after the header was sent must reach the client as a broken response.
func TestDefensiveExampleRecoverer(t *testing.T) {
	writer := exampleBlock(t, "skills/go-logging/references/LOGGING-PATTERNS.md", "## HTTP Request Logging Middleware")
	_, writer, ok := strings.Cut(writer, "type responseWriter struct")
	if !ok {
		t.Fatal("go-logging has no responseWriter")
	}
	code := exampleBlock(t, "skills/go-defensive/references/PANIC-RECOVER.md", "A recovery middleware")
	runExampleTest(t, `package example
import ("context"; "errors"; "io"; "log/slog"; "net/http"; "net/http/httptest"; "runtime/debug"; "testing")
func loggerFromCtx(context.Context) *slog.Logger { return slog.Default() }
type responseWriter struct`+writer+code+`
func TestRecoverer(t *testing.T) {
	for _, tt := range []struct {
		name    string
		handler http.HandlerFunc
		status  int // 0: the client must see a broken response
	}{
		{"no panic", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }, http.StatusNoContent},
		{"before the header", func(http.ResponseWriter, *http.Request) { panic("boom") }, http.StatusInternalServerError},
		{"after a flushed write", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "partial")
			_ = http.NewResponseController(w).Flush()
			panic("boom")
		}, 0},
		{"after a buffered write", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "partial")
			panic("boom")
		}, 0},
		{"abort", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(recoverer(tt.handler))
			defer srv.Close()
			resp, err := http.Get(srv.URL)
			var status int
			if err == nil {
				_, err = io.ReadAll(resp.Body)
				status = resp.StatusCode
				_ = resp.Body.Close()
			}
			if tt.status == 0 {
				if err == nil {
					t.Errorf("client read a complete response with status %d, want a broken one", status)
				}
				return
			}
			if err != nil || status != tt.status {
				t.Errorf("status = %d, err = %v; want %d, nil", status, err, tt.status)
			}
		})
	}
}
`)
}

func TestGenericsExampleSelfReferentialConstraint(t *testing.T) {
	code := exampleBlock(t, "skills/go-generics/SKILL.md", "### Self-referential constraints")
	runExampleTest(t, `package example
import "testing"
`+code+`
type money int
func (m money) Add(o money) money { return m + o }
func TestSum(t *testing.T) {
	if got := Sum(money(0), 1, 2, 3); got != 6 { t.Fatalf("Sum = %d, want 6", got) }
}
`)
}

func TestInterfacesExampleSatisfactionCheck(t *testing.T) {
	code := exampleBlock(t, "skills/go-interfaces/SKILL.md", "## Interface Satisfaction Checks")
	buildExampleModule(t, map[string]string{"raw.go": `package example
import "encoding/json"
type RawMessage []byte
func (m RawMessage) MarshalJSON() ([]byte, error) { return []byte(m), nil }
` + code + `
`})
}

func TestTestingExampleHelper(t *testing.T) {
	code := exampleBlock(t, "skills/go-testing/SKILL.md", "## Test Helpers")
	runExampleTest(t, `package example
import "testing"
type Store struct{ dir string }
func Open(dir string) (*Store, error) { return &Store{dir: dir}, nil }
func (s *Store) Close() error { return nil }
`+code+`
func TestNewStore(t *testing.T) {
	if s := newStore(t); s == nil || s.dir == "" { t.Fatal("newStore returned no store") }
}
`)
}

// The documentation asset is a complete file; its doc comments must survive
// vet and its deprecation notice must follow the skill's own rule.
func TestDocumentationAssetTemplate(t *testing.T) {
	asset := readFile(t, filepath.Join(repoRoot(t), "skills", "go-documentation", "assets", "doc-template.go"))
	buildExampleModule(t, map[string]string{"widget.go": asset})
}

// The subcommand example returns a usage error on empty input instead of
// indexing os.Args, and returns a failed Parse instead of exiting. A usage
// error (already printed by Parse) stays distinguishable from a runtime error,
// so main prints each once and exits 2 only for usage.
func TestPackagesExampleSubcommands(t *testing.T) {
	code := exampleBlock(t, "skills/go-packages/references/PACKAGE-SIZE.md", "### Subcommands")
	runExampleTest(t, `package example
import ("bytes"; "errors"; "flag"; "fmt"; "io"; "os"; "strings"; "testing")
var served, dry = 0, false
var errBind = errors.New("bind: permission denied")
func serve(port int) error { if port == 1 { return errBind }; served = port; return nil }
func migrate(w io.Writer, d bool) error { dry = d; _, err := fmt.Fprintln(w, "dry run"); return err }
`+code+`
func TestRun(t *testing.T) {
 for _, tt := range []struct { args []string; want error; stderr string }{
  {nil, errUsage, "usage: tool"},
  {[]string{"deploy"}, errUsage, "unknown command"},
  {[]string{"serve", "-port", "x"}, errUsage, "invalid value"},
  {[]string{"serve", "-h"}, flag.ErrHelp, "-port"},
  {[]string{"serve", "-port", "1"}, errBind, ""},
  {[]string{"serve", "-port", "9090"}, nil, ""},
  {[]string{"migrate", "-dry_run"}, nil, ""},
 } {
  var stdout, stderr bytes.Buffer
  if err := run(tt.args, &stdout, &stderr); !errors.Is(err, tt.want) {
   t.Errorf("run(%q) = %v, want %v", tt.args, err, tt.want)
  }
  if got := stderr.String(); tt.stderr == "" && got != "" || !strings.Contains(got, tt.stderr) {
   t.Errorf("run(%q) stderr = %q, want it to contain %q", tt.args, got, tt.stderr)
  }
 }
 var stdout bytes.Buffer
 if err := run([]string{"serve", "-port", "1"}, &stdout, io.Discard); errors.Is(err, errUsage) {
  t.Errorf("a runtime error from serve is reported as a usage error: %v", err)
 }
 if err := run([]string{"migrate", "-dry_run"}, &stdout, io.Discard); err != nil || stdout.String() != "dry run\n" {
  t.Errorf("migrate wrote %q to stdout (err %v), want \"dry run\\n\"", stdout.String(), err)
 }
 if served != 9090 || !dry {
  t.Errorf("serve got %d, migrate got %t; want 9090 and true", served, dry)
 }
}
`)
}

func TestPackagesExampleRunPattern(t *testing.T) {
	code := exampleBlock(t, "skills/go-packages/SKILL.md", "## Exit in Main")
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod": "module example\n\ngo 1.27\n",
		"main.go": `package main
import (
 "errors"
 "flag"
 "fmt"
 "io"
 "os"
)
` + code,
	})
	runCommandInDir(t, dir, 0, "go", "build", "-o", "tool", ".")
	null, err := os.Open(os.DevNull) // read-only: a write to stdout fails
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = null.Close() }()
	for name, tt := range map[string]struct {
		args   []string
		stdout *os.File
		want   int
		once   string // this diagnostic appears exactly once
	}{
		"success":       {nil, nil, 0, ""},
		"help":          {[]string{"-h"}, nil, 0, "Usage of"},
		"unknown flag":  {[]string{"-bad"}, nil, 2, "not defined: -bad"},
		"runtime error": {nil, null, 1, "bad file descriptor"},
	} {
		cmd := exec.CommandContext(t.Context(), filepath.Join(dir, "tool"), tt.args...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if tt.stdout != nil {
			cmd.Stdout = tt.stdout
		}
		_ = cmd.Run() // the exit code below carries the result
		if got := cmd.ProcessState.ExitCode(); got != tt.want {
			t.Errorf("%s: exit = %d, want %d\n%s", name, got, tt.want, &stderr)
		}
		if tt.once != "" && strings.Count(stderr.String(), tt.once) != 1 || strings.Contains(stderr.String(), "help requested") {
			t.Errorf("%s: stderr = %q, want %q once and no help error", name, &stderr, tt.once)
		}
	}
}

func TestDatabaseExampleRowsLoop(t *testing.T) {
	code := exampleBlock(t, "skills/go-database/SKILL.md", "## Rows: Close and Check `Err`")
	buildExampleModule(t, map[string]string{"orders.go": `package example
import ("context"; "database/sql"; "fmt")
type Order struct{ ID int; Total float64 }
func listOrders(ctx context.Context, db *sql.DB, customerID int) ([]Order, error) {
	const q = "SELECT id, total FROM orders WHERE customer_id = $1"
` + code + `
}
`})
}

// The caching example coalesces concurrent misses into one load, keys by
// tenant, and does not keep a failed load; the first caller leaving does not
// fail the other waiters, and a panicking load does not leave its key loading.
func TestPerformanceExampleCache(t *testing.T) {
	code := exampleBlock(t, "skills/go-performance/references/CACHING.md", "## Caching")
	runExampleTest(t, `package example
import ("context"; "errors"; "log/slog"; "runtime/debug"; "strings"; "sync"; "sync/atomic"; "testing"; "testing/synctest"; "time")
var _, _ = slog.Error, debug.Stack
`+code+`
// In a bubble, synctest.Wait returns once every caller waits for its load.
func TestRates(t *testing.T) { synctest.Test(t, testRates) }
func testRates(t *testing.T) {
	var loads atomic.Int32
	release := make(chan struct{})
	r := &Rates{ttl: time.Minute, entries: map[rateKey]*entry{}, load: func(ctx context.Context, key rateKey) (float64, error) {
		loads.Add(1)
		if _, ok := ctx.Deadline(); !ok {
			t.Error("load has no deadline: a hung load would block the key forever")
		}
		<-release
		if key.tenant == "down" {
			return 0, errors.New("upstream down")
		}
		return float64(len(key.tenant)), nil
	}}
	ctx := t.Context()
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if got, err := r.Get(ctx, rateKey{"acme", "EURUSD"}); err != nil || got != 4 {
				t.Errorf("Get(acme) = %v, %v; want 4, nil", got, err)
			}
		})
	}
	synctest.Wait()
	close(release)
	wg.Wait()
	if n := loads.Load(); n != 1 {
		t.Errorf("12 concurrent misses ran %d loads, want 1", n)
	}
	if got, _ := r.Get(ctx, rateKey{"globex", "EURUSD"}); got != 6 {
		t.Errorf("Get(globex) = %v, want 6: the key must hold the tenant", got)
	}
	for range 2 {
		if _, err := r.Get(ctx, rateKey{"down", "EURUSD"}); err == nil {
			t.Error("Get(down) error = nil, want the load's error")
		}
	}
	if n := loads.Load(); n != 4 {
		t.Errorf("loads = %d, want 4: a failed load is not kept", n)
	}

	gate := make(chan struct{})
	shared := &Rates{ttl: time.Minute, entries: map[rateKey]*entry{}, load: func(ctx context.Context, key rateKey) (float64, error) {
		<-gate
		return 1, ctx.Err()
	}}
	first, leave := context.WithCancel(t.Context())
	firstDone := make(chan error, 1)
	go func() {
		_, err := shared.Get(first, rateKey{"acme", "GBPUSD"})
		firstDone <- err
	}()
	synctest.Wait() // the first caller owns the load
	waiter := make(chan error, 1)
	go func() {
		_, err := shared.Get(t.Context(), rateKey{"acme", "GBPUSD"})
		waiter <- err
	}()
	synctest.Wait()
	leave()
	select {
	case err := <-firstDone: // before the load ends
		if !errors.Is(err, context.Canceled) {
			t.Errorf("first caller after its context ended: err = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the first caller still waits for the load after its context ended")
	}
	close(gate)
	if err := <-waiter; err != nil {
		t.Errorf("waiter after the first caller left: err = %v, want nil", err)
	}

	var calls atomic.Int32
	fail := make(chan struct{})
	flaky := &Rates{ttl: time.Minute, entries: map[rateKey]*entry{}, load: func(ctx context.Context, key rateKey) (float64, error) {
		if calls.Add(1) == 1 {
			<-fail
			panic("upstream bug")
		}
		return 2, nil
	}}
	for range 3 {
		wg.Go(func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("a panic in load reached a caller: %v", p)
				}
			}()
			if _, err := flaky.Get(t.Context(), rateKey{"acme", "EURUSD"}); err == nil || strings.Contains(err.Error(), "upstream bug") {
				t.Errorf("Get during a panicking load: err = %v, want an error without the panic text", err)
			}
		})
	}
	synctest.Wait()
	close(fail)
	wg.Wait()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if got, err := flaky.Get(ctx, rateKey{"acme", "EURUSD"}); err != nil || got != 2 {
		t.Errorf("Get after a panicking load = %v, %v; want 2, nil: the key must not stay loading", got, err)
	}

	// A stale load that fails after an invalidation must not delete the
	// entry a newer load stored for the same key.
	stale := make(chan struct{})
	var n atomic.Int32
	inv := &Rates{ttl: time.Minute, entries: map[rateKey]*entry{}, load: func(ctx context.Context, key rateKey) (float64, error) {
		if n.Add(1) == 1 {
			<-stale
			return 0, errors.New("stale load failed")
		}
		return 3, nil
	}}
	key := rateKey{"acme", "CHFUSD"}
	staleDone := make(chan struct{})
	go func() { defer close(staleDone); _, _ = inv.Get(t.Context(), key) }()
	for loading := false; !loading; time.Sleep(time.Millisecond) {
		inv.mu.Lock()
		_, loading = inv.entries[key]
		inv.mu.Unlock()
	}
	inv.mu.Lock()
	delete(inv.entries, key) // invalidate while the first load is in flight
	inv.mu.Unlock()
	if got, err := inv.Get(t.Context(), key); err != nil || got != 3 {
		t.Fatalf("Get after invalidation = %v, %v; want 3, nil", got, err)
	}
	close(stale)
	<-staleDone
	if got, err := inv.Get(t.Context(), key); err != nil || got != 3 || n.Load() != 2 {
		t.Errorf("Get after the stale load failed = %v, %v with %d loads; want 3, nil from 2 loads: the fresh entry was deleted", got, err, n.Load())
	}
}
`)
}

// The allocation guard holds one allocation per call outside -race, and its
// build constraint keeps it out of the race run the gate makes, where the
// detector changes what allocates.
func TestPerformanceExampleAllocsGuard(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod": "module example\n\ngo 1.27\n",
		"report.go": `package ledger

import (
	"io"
	"strconv"
)

type Row struct {
	ID   int64
	Name string
}

func WriteReport(w io.Writer, rows []Row) error {
	buf := make([]byte, 0, 32*len(rows))
	for _, r := range rows {
		buf = strconv.AppendInt(buf, r.ID, 10)
		buf = append(buf, ' ')
		buf = append(buf, r.Name...)
		buf = append(buf, '\n')
	}
	_, err := w.Write(buf)
	return err
}
`,
		"helpers_test.go": `package ledger

import (
	"strconv"
	"testing"
)

func sampleRows(t *testing.T, n int) []Row {
	t.Helper()
	rows := make([]Row, n)
	for i := range rows {
		rows[i] = Row{ID: int64(i), Name: "row-" + strconv.Itoa(i)}
	}
	return rows
}
`,
		"report_allocs_test.go": exampleBlock(t, "skills/go-performance/references/ALLOCATIONS.md", "### Allocation Guard"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"vet", "./..."}, {"test", "-count=1", "-race", "./..."}} {
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-v", "-run", "TestWriteReportAllocs", ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestWriteReportAllocs") {
		t.Fatalf("go test without -race: %v\n%s", err, out)
	}
}

func TestPerformanceExampleByteReuse(t *testing.T) {
	code := exampleBlock(t, "skills/go-performance/references/OPTIMIZATIONS.md", "## Avoid Repeated String-to-Byte Conversions")
	runExampleTest(t, `package example
import ("bytes"; "testing")
func BenchmarkWrite(b *testing.B) {
	var w bytes.Buffer
`+code+`
}
`)
}
