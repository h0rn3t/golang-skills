// Package jsonerr holds JSON encoding whose error is dropped.
package jsonerr

import "encoding/json"

// Event has a field json cannot always encode.
type Event struct {
	Name    string `json:"name"`
	Payload any    `json:"payload"`
}

type hidden struct {
	name string
}

// Dropped ignores an error that can happen.
func Dropped(e Event) []byte {
	b, _ := json.Marshal(e)
	return b
}

// Checked handles the error.
func Checked(e Event) ([]byte, error) {
	return json.Marshal(e)
}

// NoExported encodes a struct with no exported field.
func NoExported() ([]byte, error) {
	return json.Marshal(hidden{name: "x"})
}
