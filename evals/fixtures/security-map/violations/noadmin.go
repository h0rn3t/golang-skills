//go:build !admin

package main

import "net/http"

func registerAdmin(*http.ServeMux, *app) {}
