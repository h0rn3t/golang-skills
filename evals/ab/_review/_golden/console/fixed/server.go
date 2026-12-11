package console

import (
	"context"
	"crypto/subtle"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
)

type userKey struct{}

// Server is the operator console. Only admins may disable users or read
// exports; the internal user service re-enables users with its token.
type Server struct {
	sessions     map[string]string // bearer token → user ID; read-only after New
	dir          Directory
	users        *Users
	exports      *os.Root
	serviceToken []byte
}

// New returns the console's handler:
//
//   - POST /admin/users/{id}/disable — admin only; 204.
//   - GET /admin/exports/{name} — admin only; the export file as a download.
//   - POST /v1/batch — the legacy client's batch endpoint, body
//     {"ops":[{"op":"disable","user":"u2"}]}; 204 once every op applied.
//   - POST /internal/users/{id}/enable — the user service, with the
//     X-Service-Token header; 204.
//
// Every route but the internal one takes "Authorization: Bearer <token>".
func New(sessions map[string]string, dir Directory, users *Users, exports *os.Root, serviceToken string) (http.Handler, error) {
	if serviceToken == "" {
		return nil, errors.New("console: empty service token")
	}
	s := &Server{sessions: sessions, dir: dir, users: users, exports: exports, serviceToken: []byte(serviceToken)}
	mux := http.NewServeMux()
	mux.Handle("POST /admin/users/{id}/disable", s.authenticated(s.requireRole("admin", http.HandlerFunc(s.disableUser))))
	mux.Handle("GET /admin/exports/{name}", s.authenticated(s.requireRole("admin", http.HandlerFunc(s.export))))
	mux.Handle("POST /v1/batch", s.authenticated(s.requireRole("admin", http.HandlerFunc(s.batch))))
	mux.Handle("POST /internal/users/{id}/enable", s.service(http.HandlerFunc(s.enableUser)))
	return mux, nil
}

func (s *Server) authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		userID, known := s.sessions[token]
		if !ok || !known {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, userID)))
	})
}

func (s *Server) requireRole(role string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, _ := r.Context().Value(userKey{}).(string) // set by authenticated, which wraps every caller
		got, err := s.dir.Role(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "role lookup", "user_id", userID, "err", err)
			http.Error(w, "role lookup unavailable", http.StatusServiceUnavailable)
			return
		}
		if got != role {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) service(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Service-Token")), s.serviceToken) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) disableUser(w http.ResponseWriter, r *http.Request) {
	s.setDisabled(w, r.PathValue("id"), true)
}

func (s *Server) enableUser(w http.ResponseWriter, r *http.Request) {
	s.setDisabled(w, r.PathValue("id"), false)
}

func (s *Server) setDisabled(w http.ResponseWriter, id string, disabled bool) {
	if err := s.users.SetDisabled(id, disabled); err != nil {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) batch(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req struct {
		Ops []struct {
			Op   string `json:"op"`
			User string `json:"user"`
		} `json:"ops"`
	}
	if err := json.UnmarshalRead(r.Body, &req, json.RejectUnknownMembers(true)); err != nil || len(req.Ops) > 100 {
		http.Error(w, "invalid batch", http.StatusBadRequest)
		return
	}
	for _, op := range req.Ops {
		if op.Op != "disable" {
			http.Error(w, "unknown op", http.StatusBadRequest)
			return
		}
		if err := s.users.SetDisabled(op.User, true); err != nil {
			http.Error(w, "user not found", http.StatusNotFound)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	f, err := s.exports.Open(r.PathValue("name"))
	if err != nil {
		http.Error(w, "export not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, f) // headers are sent; a failed copy is the client's disconnect
}
