//go:build admin

package main

import "net/http"

func registerAdmin(mux *http.ServeMux, a *app) {
	mux.HandleFunc("DELETE /admin/users/{id}", a.deleteUser)
}

func (a *app) deleteUser(w http.ResponseWriter, _ *http.Request) {
	a.audit("delete")
	w.WriteHeader(http.StatusNoContent)
}
