// Package globals holds package-level variables: mutable state and the forms
// go-defensive allows.
package globals

import (
	"errors"
	"regexp"
)

// ErrMissing is a sentinel error.
var ErrMissing = errors.New("missing")

var slugRE = regexp.MustCompile(`^[a-z0-9-]+$`)

var counter int

var defaultLimits = map[string]int{"free": 10, "pro": 100}

// Slug reports whether s is a slug.
func Slug(s string) bool { return slugRE.MatchString(s) }

// Next returns the next counter value.
func Next() int {
	counter++
	return counter
}

// Limit returns the plan's limit.
func Limit(plan string) (int, error) {
	n, ok := defaultLimits[plan]
	if !ok {
		return 0, ErrMissing
	}
	return n, nil
}
