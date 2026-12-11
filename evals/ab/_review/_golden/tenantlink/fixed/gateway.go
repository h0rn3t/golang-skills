package tenantlink

import (
	json "encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
)

// Gateway serves tenant users. The session layer in front of it verifies the
// session and sets X-Tenant to the caller's tenant, replacing any X-Tenant
// the client sent.
//
//   - GET /accounts/{id}/statement: the entries of an account of the caller's
//     tenant, as JSON; 404 for any other account.
//   - GET /accounts/{id}/export: the same statement, rendered by the reports
//     service and served as a download.
func Gateway(ledger *Ledger, reports *ReportsClient) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /accounts/{id}/statement", func(w http.ResponseWriter, r *http.Request) {
		entries, err := ledger.Entries(Principal{Tenant: r.Header.Get("X-Tenant")}, r.PathValue("id"))
		if err != nil {
			http.Error(w, "account not found", http.StatusNotFound)
			return
		}
		body, err := json.Marshal(entries)
		if err != nil {
			slog.ErrorContext(r.Context(), "encode statement", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body) // the headers are sent; a failed write is the client's disconnect
	})
	mux.HandleFunc("GET /accounts/{id}/export", func(w http.ResponseWriter, r *http.Request) {
		tenant := r.Header.Get("X-Tenant")
		if _, err := ledger.Entries(Principal{Tenant: tenant}, r.PathValue("id")); err != nil {
			http.Error(w, "account not found", http.StatusNotFound)
			return
		}
		body, err := reports.Export(r.Context(), tenant, r.PathValue("id"))
		switch {
		case errors.Is(err, ErrNotFound):
			http.Error(w, "account not found", http.StatusNotFound)
			return
		case err != nil:
			slog.ErrorContext(r.Context(), "export statement", "err", err)
			http.Error(w, "export unavailable", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="statement.json"`)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(body) // as above
	})
	return mux
}
