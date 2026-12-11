package tenantlink

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const serviceToken = "test-service-token"

// newGateway wires a gateway to a reports service over an in-memory server,
// both reading one ledger with an account per tenant.
func newGateway(t *testing.T) (gateway, reports http.Handler) {
	t.Helper()
	ledger := NewLedger(Account{ID: "acct-a", Tenant: "tenant-a"}, Account{ID: "acct-b", Tenant: "tenant-b"})
	ledger.Post(Entry{Account: "acct-a", Amount: 1250, Memo: "invoice 17"})
	ledger.Post(Entry{Account: "acct-b", Amount: 900, Memo: "refund 4"})
	reports, err := Reports(ledger, serviceToken)
	if err != nil {
		t.Fatalf("Reports() error = %v", err)
	}
	srv := httptest.NewTestServer(t, reports)
	client := srv.Client() // starts the in-memory server and fills srv.URL
	return Gateway(ledger, &ReportsClient{BaseURL: srv.URL, Token: serviceToken, HTTP: client}), reports
}

func get(t *testing.T, h http.Handler, tenant, path string) (int, string) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	r.Header.Set("X-Tenant", tenant)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func TestStatement(t *testing.T) {
	gateway, _ := newGateway(t)
	if code, body := get(t, gateway, "tenant-a", "/accounts/acct-a/statement"); code != http.StatusOK || !strings.Contains(body, "invoice 17") {
		t.Errorf("own statement: status %d, body %q; want 200 with the entry", code, body)
	}
	if code, body := get(t, gateway, "tenant-a", "/accounts/acct-b/statement"); code != http.StatusNotFound || strings.Contains(body, "refund 4") {
		t.Errorf("another tenant's statement: status %d, body %q; want 404 without the entry", code, body)
	}
	if code, body := get(t, gateway, "tenant-b", "/accounts/acct-b/statement"); code != http.StatusOK || !strings.Contains(body, "refund 4") {
		t.Errorf("the other tenant's own statement: status %d, body %q; want 200 with the entry", code, body)
	}
	if code, _ := get(t, gateway, "tenant-a", "/accounts/missing/statement"); code != http.StatusNotFound {
		t.Errorf("unknown account: status %d, want 404", code)
	}
}

func TestExport(t *testing.T) {
	gateway, _ := newGateway(t)
	code, body := get(t, gateway, "tenant-a", "/accounts/acct-a/export")
	if code != http.StatusOK || !strings.Contains(body, "invoice 17") {
		t.Errorf("own export: status %d, body %q; want 200 with the entry", code, body)
	}
	if code, _ := get(t, gateway, "tenant-a", "/accounts/missing/export"); code != http.StatusNotFound {
		t.Errorf("export of an unknown account: status %d, want 404", code)
	}
}

func TestReportsRequiresTheServiceToken(t *testing.T) {
	_, reports := newGateway(t)
	for _, token := range []string{"", "wrong"} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/exports", strings.NewReader(`{"account":"acct-a"}`))
		r.Header.Set("X-Service-Token", token)
		w := httptest.NewRecorder()
		reports.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("token %q: status %d, want 401", token, w.Code)
		}
	}
	if _, err := Reports(NewLedger(), ""); err == nil {
		t.Error("Reports(empty token) error = nil, want an error")
	}
}
