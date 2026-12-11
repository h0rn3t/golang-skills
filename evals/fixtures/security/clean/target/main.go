// Package main is the tree the audit-store fixtures take a snapshot of.
package main

import (
	"fmt"
	"net/http"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /invoices/{id}", getInvoice)
	fmt.Println(http.ListenAndServe("127.0.0.1:8080", mux))
}

func getInvoice(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, r.PathValue("id"))
}
