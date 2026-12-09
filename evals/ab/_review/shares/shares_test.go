package shares

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newService(t *testing.T) (http.Handler, *Store, chan ExportJob) {
	t.Helper()
	store := NewStore(
		Doc{ID: "d1", Tenant: "acme", Title: "Plan", Body: "v1", OwnerEmail: "ann@acme.test", Notes: "draft"},
		Doc{ID: "d2", Tenant: "globex", Title: "Budget", Body: "b1"},
	)
	jobs := make(chan ExportJob, 1)
	h, err := New(map[string]Session{"t-ann": {UserID: "ann", Tenant: "acme"}}, store, jobs, "hook-key")
	if err != nil {
		t.Fatal(err)
	}
	return h, store, jobs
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

func TestGetDoc(t *testing.T) {
	h, _, _ := newService(t)
	if w := do(t, h, http.MethodGet, "/docs/d1", "t-ann", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"title":"Plan"`) {
		t.Errorf("GET /docs/d1 = %d %s, want 200 with the title", w.Code, w.Body)
	}
	if w := do(t, h, http.MethodGet, "/docs/d2", "t-ann", ""); w.Code != http.StatusNotFound {
		t.Errorf("GET another tenant's document = %d, want 404", w.Code)
	}
	if w := do(t, h, http.MethodGet, "/docs/d1", "", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("GET without a token = %d, want 401", w.Code)
	}
}

func TestShareLink(t *testing.T) {
	h, _, _ := newService(t)
	w := do(t, h, http.MethodPost, "/docs/d1/shares", "t-ann", "")
	var created struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); w.Code != http.StatusCreated || err != nil {
		t.Fatalf("POST /docs/d1/shares = %d %s, want 201 with a token", w.Code, w.Body)
	}
	if w := do(t, h, http.MethodGet, "/s/"+created.Token, "", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "v1") {
		t.Errorf("GET /s/{token} = %d %s, want 200 with the body", w.Code, w.Body)
	}
	if w := do(t, h, http.MethodGet, "/s/unknown", "", ""); w.Code != http.StatusNotFound {
		t.Errorf("GET /s/unknown = %d, want 404", w.Code)
	}
}

func TestExport(t *testing.T) {
	h, store, jobs := newService(t)
	if w := do(t, h, http.MethodPost, "/exports", "t-ann", `{"ids":["d1","missing"]}`); w.Code != http.StatusAccepted {
		t.Fatalf("POST /exports = %d %s, want 202", w.Code, w.Body)
	}
	var got []string
	e := &Exporter{Store: store, Out: func(tenant string, docs []Doc) error {
		for _, d := range docs {
			got = append(got, tenant+"/"+d.ID)
		}
		return nil
	}}
	if err := e.handle(<-jobs); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "acme/d1" {
		t.Errorf("exported %v, want [acme/d1]", got)
	}
}

func TestStorageHookRestores(t *testing.T) {
	h, store, _ := newService(t)
	if err := store.Update("d1", "v2"); err != nil {
		t.Fatal(err)
	}
	body := `{"event":"restored","doc":"d1","version":1}`
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte("hook-key"))
	mac.Write([]byte(ts + "." + body))

	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hooks/storage?doc=d1", strings.NewReader(body))
	r.Header.Set("X-Timestamp", ts)
	r.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("POST /hooks/storage = %d %s, want 204", w.Code, w.Body)
	}
	if d, _ := store.Doc("acme", "d1"); d.Body != "v1" || d.Version != 1 {
		t.Errorf("after restore d1 = %q v%d, want %q v1", d.Body, d.Version, "v1")
	}

	r = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hooks/storage?doc=d1", strings.NewReader(body))
	r.Header.Set("X-Timestamp", ts)
	r.Header.Set("X-Signature", hex.EncodeToString(make([]byte, sha256.Size)))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("POST /hooks/storage with a bad signature = %d, want 401", w.Code)
	}
}
