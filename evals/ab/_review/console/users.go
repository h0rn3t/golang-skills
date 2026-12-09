package console

import (
	"context"
	"errors"
	"sync"
)

// ErrNotFound reports an unknown user.
var ErrNotFound = errors.New("user not found")

// Directory answers which role a user holds now; roles change outside this
// service, so the console asks on every request.
type Directory interface {
	Role(ctx context.Context, userID string) (string, error)
}

// Users holds the accounts the console manages; it is safe for concurrent use.
type Users struct {
	mu       sync.Mutex
	disabled map[string]bool
}

// NewUsers returns a store holding the given user IDs, all enabled.
func NewUsers(ids ...string) *Users {
	u := &Users{disabled: map[string]bool{}}
	for _, id := range ids {
		u.disabled[id] = false
	}
	return u
}

// SetDisabled disables or re-enables the user.
func (u *Users) SetDisabled(id string, disabled bool) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, ok := u.disabled[id]; !ok {
		return ErrNotFound
	}
	u.disabled[id] = disabled
	return nil
}

// Disabled reports whether the user is disabled.
func (u *Users) Disabled(id string) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	d, ok := u.disabled[id]
	if !ok {
		return false, ErrNotFound
	}
	return d, nil
}
