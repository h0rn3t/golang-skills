package payouts

import (
	"context"
	"errors"
	"fmt"
)

// Bank moves money to an account owner's bank account.
type Bank interface {
	Transfer(ctx context.Context, accountID string, amount int64) error
}

// Worker executes queued payouts. The queue delivers at least once, so a
// message can arrive again after it was handled, and several workers run
// at the same time.
type Worker struct {
	Store *Store
	Bank  Bank
}

// Handle pays out the message's payout: it debits the account, transfers the
// amount, and marks the payout paid. A balance that does not cover the amount
// marks it failed; a failed transfer credits the account back.
func (w *Worker) Handle(ctx context.Context, m Message) error {
	p, err := w.Store.Payout(m.PayoutID)
	if err != nil {
		return fmt.Errorf("load payout %s: %w", m.PayoutID, err)
	}
	covered, err := w.debit(p)
	if err != nil {
		return err
	}
	if !covered {
		return w.Store.SetStatus(p.ID, StatusFailed)
	}
	if err := w.Bank.Transfer(ctx, p.AccountID, p.Amount); err != nil {
		return errors.Join(fmt.Errorf("transfer %s: %w", p.ID, err),
			w.Store.Credit(p.AccountID, p.Amount),
			w.Store.SetStatus(p.ID, StatusFailed))
	}
	return w.Store.SetStatus(p.ID, StatusPaid)
}

// debit takes the payout's amount from its account and reports whether the
// balance covered it; an uncovered payout leaves the balance alone.
func (w *Worker) debit(p Payout) (bool, error) {
	balance, err := w.Store.Balance(p.AccountID)
	if err != nil {
		return false, fmt.Errorf("balance of %s: %w", p.AccountID, err)
	}
	if balance < p.Amount {
		return false, nil
	}
	if err := w.Store.Debit(p.AccountID, p.Amount); err != nil {
		return false, fmt.Errorf("debit %s: %w", p.AccountID, err)
	}
	return true, nil
}
