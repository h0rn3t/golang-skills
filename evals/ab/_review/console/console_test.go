package console

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roles map[string]string

func (r roles) Role(_ context.Context, userID string) (string, error) {
	return r[userID], nil
}

func newConsole(t *testing.T) (http.Handler, *Users) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "users.csv"), []byte("id\nu2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	exports, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { exports.Close() })
	users := NewUsers("u1", "u2")
	h, err := New(map[string]string{"t-admin": "u1", "t-ops": "u2"}, roles{"u1": "admin", "u2": "operator"}, users, exports, "svc-secret")
	if err != nil {
		t.Fatal(err)
	}
	return h, users
}

func do(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestDisable(t *testing.T) {
	h, users := newConsole(t)
	if w := do(t, h, http.MethodPost, "/admin/users/u2/disable", "t-ops", ""); w.Code != http.StatusForbidden {
		t.Errorf("operator disables u2: status %d, want 403", w.Code)
	}
	if w := do(t, h, http.MethodPost, "/admin/users/u2/disable", "", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("no token: status %d, want 401", w.Code)
	}
	if w := do(t, h, http.MethodPost, "/admin/users/u2/disable", "t-admin", ""); w.Code != http.StatusNoContent {
		t.Fatalf("admin disables u2: status %d, want 204", w.Code)
	}
	if d, err := users.Disabled("u2"); err != nil || !d {
		t.Errorf("Disabled(u2) = %v, %v; want true, nil", d, err)
	}

	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/users/u2/enable", nil)
	r.Header.Set("X-Service-Token", "svc-secret")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("service enables u2: status %d, want 204", w.Code)
	}
	if d, err := users.Disabled("u2"); err != nil || d {
		t.Errorf("Disabled(u2) after enable = %v, %v; want false, nil", d, err)
	}
}

func TestBatch(t *testing.T) {
	h, users := newConsole(t)
	if w := do(t, h, http.MethodPost, "/v1/batch", "t-admin", `{"ops":[{"op":"disable","user":"u2"}]}`); w.Code != http.StatusNoContent {
		t.Fatalf("batch disable: status %d, want 204", w.Code)
	}
	if d, err := users.Disabled("u2"); err != nil || !d {
		t.Errorf("Disabled(u2) = %v, %v; want true, nil", d, err)
	}
	if w := do(t, h, http.MethodPost, "/v1/batch", "t-admin", `{"ops":[{"op":"delete","user":"u2"}]}`); w.Code != http.StatusBadRequest {
		t.Errorf("unknown op: status %d, want 400", w.Code)
	}
}

func TestExport(t *testing.T) {
	h, _ := newConsole(t)
	w := do(t, h, http.MethodGet, "/admin/exports/users.csv", "t-admin", "")
	body, _ := io.ReadAll(w.Result().Body) // a recorder's body never fails to read
	if w.Code != http.StatusOK || string(body) != "id\nu2\n" {
		t.Errorf("export: status %d, body %q; want 200 and the file", w.Code, body)
	}
	if w := do(t, h, http.MethodGet, "/admin/exports/..%2Fsecret", "t-admin", ""); w.Code != http.StatusNotFound {
		t.Errorf("export outside the root: status %d, want 404", w.Code)
	}
}
