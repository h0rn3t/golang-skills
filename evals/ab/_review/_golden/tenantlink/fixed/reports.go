package tenantlink

import (
	"bytes"
	"context"
	"crypto/subtle"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

// maxExport bounds a rendered statement, on both sides of the call.
const maxExport = 1 << 20

// Reports is the internal reports service. Only other services call it, and
// each presents the service token in X-Service-Token.
//
//   - POST /internal/exports, JSON {"tenant": "<tenant>", "account": "<id>"}:
//     the statement of an account of that tenant, as JSON; 404 for an unknown
//     account and for one the tenant does not own.
//
// It returns an error for an empty token.
func Reports(ledger *Ledger, token string) (http.Handler, error) {
	if token == "" {
		return nil, errors.New("tenantlink: the reports service needs a service token")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /internal/exports", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Service-Token")), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
		var req struct {
			Tenant  string `json:"tenant"`
			Account string `json:"account"`
		}
		if err := json.UnmarshalRead(r.Body, &req); err != nil || req.Account == "" || req.Tenant == "" {
			http.Error(w, "invalid export request", http.StatusBadRequest)
			return
		}
		entries, err := ledger.Entries(Principal{Tenant: req.Tenant}, req.Account)
		if err != nil {
			http.Error(w, "account not found", http.StatusNotFound)
			return
		}
		body, err := json.Marshal(entries)
		if err != nil {
			slog.ErrorContext(r.Context(), "encode export", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body) // the headers are sent; a failed write is the caller's disconnect
	})
	return mux, nil
}

// ReportsClient calls the reports service as the gateway.
type ReportsClient struct {
	// BaseURL is the reports service's address, without a trailing slash.
	BaseURL string
	// Token is the gateway's service token.
	Token string
	// HTTP is the client the call is made with; it carries the timeout.
	HTTP *http.Client
}

// Export returns the rendered statement of the tenant's account. It returns
// ErrNotFound when the reports service does not know the account or the
// tenant does not own it.
func (c *ReportsClient) Export(ctx context.Context, tenant, account string) ([]byte, error) {
	payload, err := json.Marshal(struct {
		Tenant  string `json:"tenant"`
		Account string `json:"account"`
	}{tenant, account})
	if err != nil {
		return nil, fmt.Errorf("encode export request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/internal/exports", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build export request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Service-Token", c.Token)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call reports: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, ErrNotFound
	default:
		return nil, fmt.Errorf("reports answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxExport+1))
	if err != nil {
		return nil, fmt.Errorf("read export: %w", err)
	}
	if len(body) > maxExport {
		return nil, fmt.Errorf("export exceeds %d bytes", maxExport)
	}
	return body, nil
}
