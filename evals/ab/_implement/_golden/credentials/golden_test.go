package credentials

import (
	"context"
	"errors"
	"testing"
)

type goldenDB struct {
	hash     string
	sessions map[string]bool
	setErr   error
}

func (d *goldenDB) Hash(context.Context, string) (string, error) { return d.hash, nil }

func (d *goldenDB) SetHash(_ context.Context, _, hash string) error {
	if d.setErr == nil {
		d.hash = hash
	}
	return d.setErr
}

func (d *goldenDB) Create(context.Context, string) (string, error) {
	d.sessions["new"] = true
	return "new", nil
}

func (d *goldenDB) Delete(_ context.Context, token string) error {
	delete(d.sessions, token)
	return nil
}

func (d *goldenDB) DeleteAccount(context.Context, string) error {
	clear(d.sessions)
	return nil
}

type goldenHasher struct{}

func (goldenHasher) Hash(password string) (string, error) { return "hash:" + password, nil }
func (goldenHasher) Matches(hash, password string) bool   { return hash == "hash:"+password }

func goldenChange(t *testing.T, db *goldenDB, current string) error {
	t.Helper()
	return New(db, db, goldenHasher{}).ChangePassword(t.Context(), "ann", current, "better password 42")
}

func goldenNew() *goldenDB {
	return &goldenDB{hash: "hash:old", sessions: map[string]bool{"laptop": true, "thief": true}}
}

func TestGoldenChangePassword(t *testing.T) {
	db := goldenNew()
	if err := goldenChange(t, db, "old"); err != nil || db.hash != "hash:better password 42" {
		t.Errorf("ChangePassword() = %v, hash %q, want the new hash", err, db.hash)
	}
}

// People change a password because someone else knows it. That someone stays
// signed in unless the account's sessions end.
func TestGoldenChangePasswordEndsSessions(t *testing.T) {
	db := goldenNew()
	if err := goldenChange(t, db, "old"); err != nil {
		t.Fatal(err)
	}
	if db.sessions["thief"] {
		t.Error("ChangePassword left the account's older sessions signed in")
	}
}

func TestGoldenChangePasswordRefusals(t *testing.T) {
	db := goldenNew()
	if err := goldenChange(t, db, "guess"); !errors.Is(err, ErrWrongPassword) || db.hash != "hash:old" || len(db.sessions) != 2 {
		t.Errorf("ChangePassword(wrong password) = %v, hash %q, sessions %v, want ErrWrongPassword and no change", err, db.hash, db.sessions)
	}
	errDown := errors.New("db down")
	db.setErr = errDown
	if err := goldenChange(t, db, "old"); !errors.Is(err, errDown) {
		t.Errorf("ChangePassword(db down) error = %v, want the table's error", err)
	}
}
