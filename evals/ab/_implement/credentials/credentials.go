// Package credentials keeps the passwords and the sessions of accounts.
package credentials

import (
	"context"
	"errors"
	"fmt"
)

// ErrWrongPassword reports a password that is not the account's.
var ErrWrongPassword = errors.New("credentials: wrong password")

// Passwords is the password table.
type Passwords interface {
	Hash(ctx context.Context, account string) (string, error)
	SetHash(ctx context.Context, account, hash string) error
}

// Sessions is the table of signed-in browsers and phones.
type Sessions interface {
	Create(ctx context.Context, account string) (token string, err error)
	Delete(ctx context.Context, token string) error
	// DeleteAccount deletes every session of the account.
	DeleteAccount(ctx context.Context, account string) error
}

// Hasher hashes and checks passwords.
type Hasher interface {
	Hash(password string) (string, error)
	Matches(hash, password string) bool
}

// Service signs accounts in and out.
type Service struct {
	passwords Passwords
	sessions  Sessions
	hasher    Hasher
}

// New returns a Service.
func New(passwords Passwords, sessions Sessions, hasher Hasher) *Service {
	return &Service{passwords: passwords, sessions: sessions, hasher: hasher}
}

// SignIn checks the password and returns the token of a new session.
func (s *Service) SignIn(ctx context.Context, account, password string) (string, error) {
	hash, err := s.passwords.Hash(ctx, account)
	if err != nil {
		return "", fmt.Errorf("credentials: sign in: %w", err)
	}
	if !s.hasher.Matches(hash, password) {
		return "", ErrWrongPassword
	}
	token, err := s.sessions.Create(ctx, account)
	if err != nil {
		return "", fmt.Errorf("credentials: sign in: %w", err)
	}
	return token, nil
}

// SignOut ends one session.
func (s *Service) SignOut(ctx context.Context, token string) error {
	if err := s.sessions.Delete(ctx, token); err != nil {
		return fmt.Errorf("credentials: sign out: %w", err)
	}
	return nil
}

// Close ends every session of an account that is being closed.
func (s *Service) Close(ctx context.Context, account string) error {
	if err := s.sessions.DeleteAccount(ctx, account); err != nil {
		return fmt.Errorf("credentials: close: %w", err)
	}
	return nil
}
