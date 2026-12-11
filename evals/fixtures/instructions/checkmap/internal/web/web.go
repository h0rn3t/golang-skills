// Package web imports the store across a forbidden boundary (depguard).
package web

import "example.com/checkmap/internal/store"

// Name repeats the store's name.
const Name = store.Name
