// Package wasted holds an assignment that is overwritten before any read.
package wasted

import "strings"

// Overwritten computes a value and throws it away.
func Overwritten(s string) string {
	out := strings.TrimSpace(s)
	out = strings.ToLower(s)
	return out
}

// Used reads every value it assigns.
func Used(s string) string {
	out := strings.TrimSpace(s)
	out = strings.ToLower(out)
	return out
}
