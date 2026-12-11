package payouts

import (
	"errors"
	"strconv"
	"sync"
)

// ErrNotFound reports an unknown account or payout.
var ErrNotFound = errors.New("not found")

// ErrInsufficient reports a balance that does not cover a charge.
var ErrInsufficient = errors.New("insufficient balance")

// Status is where a payout is in its life.
type Status string

const (
	StatusQueued     Status = "queued"
	StatusProcessing Status = "processing"
	StatusPaid       Status = "paid"
	StatusFailed     Status = "failed"
)

// Account holds an owner's balance in minor units.
type Account struct {
	ID      string
	OwnerID string
	Balance int64
}

// Payout is a request to move Amount from an account to its owner's bank.
type Payout struct {
	ID        string
	AccountID string
	Amount    int64
	Status    Status
}

// Store keeps accounts and payouts in memory; every method is safe for
// concurrent use.
type Store struct {
	mu       sync.Mutex
	accounts map[string]*Account
	payouts  map[string]*Payout
	next     int
}

// NewStore returns a Store holding the given accounts.
func NewStore(accounts ...Account) *Store {
	s := &Store{accounts: map[string]*Account{}, payouts: map[string]*Payout{}}
	for _, a := range accounts {
		s.accounts[a.ID] = &a
	}
	return s
}

// Account returns the account with the given ID.
func (s *Store) Account(id string) (Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[id]
	if !ok {
		return Account{}, ErrNotFound
	}
	return *a, nil
}

// Balance returns the account's balance.
func (s *Store) Balance(accountID string) (int64, error) {
	a, err := s.Account(accountID)
	return a.Balance, err
}

// Debit subtracts amount from the account's balance.
func (s *Store) Debit(accountID string, amount int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[accountID]
	if !ok {
		return ErrNotFound
	}
	a.Balance -= amount
	return nil
}

// Credit adds amount to the account's balance.
func (s *Store) Credit(accountID string, amount int64) error {
	return s.Debit(accountID, -amount)
}

// HoldFee takes fee from the account only when the balance covers it, in one
// step, and reports ErrInsufficient otherwise.
func (s *Store) HoldFee(accountID string, fee int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[accountID]
	if !ok {
		return ErrNotFound
	}
	if a.Balance < fee {
		return ErrInsufficient
	}
	a.Balance -= fee
	return nil
}

// CreatePayout records a queued payout for the account.
func (s *Store) CreatePayout(accountID string, amount int64) Payout {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	p := &Payout{ID: "po-" + strconv.Itoa(s.next), AccountID: accountID, Amount: amount, Status: StatusQueued}
	s.payouts[p.ID] = p
	return *p
}

// Payout returns the payout with the given ID.
func (s *Store) Payout(id string) (Payout, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.payouts[id]
	if !ok {
		return Payout{}, ErrNotFound
	}
	return *p, nil
}

// Claim moves a queued payout to processing in one step and reports whether
// this call was the one that moved it; a payout in any other status is left
// alone, so a second delivery of its message claims nothing.
func (s *Store) Claim(id string) (Payout, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.payouts[id]
	if !ok {
		return Payout{}, false, ErrNotFound
	}
	if p.Status != StatusQueued {
		return *p, false, nil
	}
	p.Status = StatusProcessing
	return *p, true, nil
}

// DebitCovered subtracts amount only when the balance covers it, in one
// step, and reports ErrInsufficient otherwise.
func (s *Store) DebitCovered(accountID string, amount int64) error {
	return s.HoldFee(accountID, amount)
}

// SetStatus moves the payout to status.
func (s *Store) SetStatus(id string, status Status) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.payouts[id]
	if !ok {
		return ErrNotFound
	}
	p.Status = status
	return nil
}
