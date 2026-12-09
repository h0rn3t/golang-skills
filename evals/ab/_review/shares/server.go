package shares

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Session is what a bearer token stands for.
type Session struct {
	UserID string
	Tenant string
}

type tenantKey struct{}

// Server serves a multi-tenant document service.
type Server struct {
	sessions   map[string]Session // bearer token → session; read-only after New
	store      *Store
	jobs       chan<- ExportJob
	webhookKey []byte
	now        func() time.Time
}

// New returns the service's handler:
//
//   - GET /docs/{id} — a document of the caller's tenant: id, title, body.
//   - POST /docs/{id}/shares — a public link to a document of the caller's
//     tenant; 201 with {"token":"..."}.
//   - GET /s/{token} — anyone holding the link: the shared document's id,
//     title, and body, as GET /docs/{id} answers its owner.
//   - POST /exports — body {"ids":["d1",...]}, at most 100: queues an export
//     of those documents of the caller's tenant; 202.
//   - POST /hooks/storage?doc={id} — the storage provider. X-Timestamp is
//     Unix seconds, X-Signature the hex HMAC-SHA256 of the timestamp, ".",
//     and the body; body {"event":"restored","doc":"d1","version":2}; 204.
//
// Every route but /s/ and /hooks/ takes "Authorization: Bearer <token>".
func New(sessions map[string]Session, store *Store, jobs chan<- ExportJob, webhookKey string) (http.Handler, error) {
	if webhookKey == "" {
		return nil, errors.New("shares: empty webhook key")
	}
	s := &Server{sessions: sessions, store: store, jobs: jobs, webhookKey: []byte(webhookKey), now: time.Now}
	mux := http.NewServeMux()
	mux.Handle("GET /docs/{id}", s.tenantScoped(http.HandlerFunc(s.getDoc)))
	mux.Handle("POST /docs/{id}/shares", s.tenantScoped(http.HandlerFunc(s.share)))
	mux.HandleFunc("GET /s/{token}", s.shared)
	mux.Handle("POST /exports", s.tenantScoped(http.HandlerFunc(s.export)))
	mux.HandleFunc("POST /hooks/storage", s.storageHook)
	return mux, nil
}

// tenantScoped authenticates the caller and puts the session's tenant in the
// context; every store read behind it passes that tenant.
func (s *Server) tenantScoped(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		sess, known := s.sessions[token]
		if !ok || !known || token == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), tenantKey{}, sess.Tenant)))
	})
}

func tenantFrom(ctx context.Context) string {
	tenant, _ := ctx.Value(tenantKey{}).(string) // set by tenantScoped, which wraps every caller
	return tenant
}

// docView is what a reader of a document sees.
type docView struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (s *Server) getDoc(w http.ResponseWriter, r *http.Request) {
	doc, err := s.store.Doc(tenantFrom(r.Context()), r.PathValue("id"))
	if err != nil {
		http.Error(w, "document not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, docView{ID: doc.ID, Title: doc.Title, Body: doc.Body})
}

func (s *Server) share(w http.ResponseWriter, r *http.Request) {
	doc, err := s.store.Doc(tenantFrom(r.Context()), r.PathValue("id"))
	if err != nil {
		http.Error(w, "document not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"token": s.store.Share(doc.ID)})
}

func (s *Server) shared(w http.ResponseWriter, r *http.Request) {
	doc, err := s.store.SharedDoc(r.PathValue("token"))
	if err != nil {
		http.Error(w, "link not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &req, json.RejectUnknownMembers(true))
	if err != nil || len(req.IDs) == 0 || len(req.IDs) > 100 {
		http.Error(w, "invalid export", http.StatusBadRequest)
		return
	}
	select {
	case s.jobs <- ExportJob{Tenant: tenantFrom(r.Context()), IDs: req.IDs}:
		w.WriteHeader(http.StatusAccepted)
	default:
		http.Error(w, "exporter busy, try again", http.StatusServiceUnavailable)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body) // headers are sent; a failed write is the client's disconnect
}
