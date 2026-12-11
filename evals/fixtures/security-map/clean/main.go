// Package main is a service every part of which the security graph can
// read: literal routes, a concrete store, and no dynamic dispatch of its own.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os/exec"
)

type store struct{ db *sql.DB }

func (s *store) invoiceOwner(ctx context.Context, id string) (string, error) {
	var owner string
	err := s.db.QueryRowContext(ctx, "SELECT owner FROM invoices WHERE id = $1", id).Scan(&owner)
	return owner, err
}

type server struct{ store *store }

func (s *server) getInvoice(w http.ResponseWriter, r *http.Request) {
	owner, err := s.store.invoiceOwner(r.Context(), r.PathValue("id"))
	if err != nil || owner != r.Header.Get("X-User") {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	fmt.Fprintln(w, owner)
}

func (s *server) exportVersion(w http.ResponseWriter, r *http.Request) {
	out, err := exec.CommandContext(r.Context(), "gzip", "--version").Output()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(out) // the headers are sent; a failed write is the client's disconnect
}

func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-User") == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	db, err := sql.Open("postgres", "")
	if err != nil {
		log.Fatal(err)
	}
	s := &server{store: &store{db: db}}
	mux := http.NewServeMux()
	mux.Handle("GET /invoices/{id}", requireUser(http.HandlerFunc(s.getInvoice)))
	mux.HandleFunc("POST /exports", s.exportVersion)
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
}
