// Package resend confirms phone numbers with a code sent by SMS. Its methods
// serve the public sign-up form.
package resend

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"
)

// Errors the package returns, matched with errors.Is.
var (
	// ErrNoCode reports a phone number without a pending code.
	ErrNoCode = errors.New("resend: no pending code")
	// ErrPending reports a phone number that already waits for its code.
	ErrPending = errors.New("resend: code already sent")
)

// Code is the pending code of a phone number.
type Code struct {
	Digits string
	SentAt time.Time
}

// Codes is the table of pending codes, one per phone number.
type Codes interface {
	// Pending returns the pending code of phone, or ErrNoCode.
	Pending(ctx context.Context, phone string) (Code, error)
	// Save stores the pending code of phone in place of an earlier one.
	Save(ctx context.Context, phone string, code Code) error
}

// Gateway sends SMS. A message costs between 1 and 30 cents.
type Gateway interface {
	Send(ctx context.Context, phone, text string) error
}

// Service sends codes.
type Service struct {
	codes   Codes
	gateway Gateway
}

// New returns a Service.
func New(codes Codes, gateway Gateway) *Service {
	return &Service{codes: codes, gateway: gateway}
}

// Start sends the first code to phone. A phone number that has a pending code
// gets ErrPending.
func (s *Service) Start(ctx context.Context, phone string) error {
	_, err := s.codes.Pending(ctx, phone)
	if err == nil {
		return ErrPending
	}
	if !errors.Is(err, ErrNoCode) {
		return fmt.Errorf("resend: %w", err)
	}
	return s.send(ctx, phone)
}

// send stores a new code and sends it.
func (s *Service) send(ctx context.Context, phone string) error {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return fmt.Errorf("resend: %w", err)
	}
	code := Code{Digits: fmt.Sprintf("%06d", n), SentAt: time.Now()}
	if err := s.codes.Save(ctx, phone, code); err != nil {
		return fmt.Errorf("resend: %w", err)
	}
	if err := s.gateway.Send(ctx, phone, "Your code is "+code.Digits); err != nil {
		return fmt.Errorf("resend: %w", err)
	}
	return nil
}
