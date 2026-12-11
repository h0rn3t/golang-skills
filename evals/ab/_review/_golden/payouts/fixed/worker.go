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
	p, claimed, err := w.Store.Claim(m.PayoutID)
	if err != nil {
		return fmt.Errorf("load payout %s: %w", m.PayoutID, err)
	}
	if !claimed {
		return nil // delivered again, or another worker holds it
	}
	if err := w.Store.DebitCovered(p.AccountID, p.Amount); errors.Is(err, ErrInsufficient) {
		return w.Store.SetStatus(p.ID, StatusFailed)
	} else if err != nil {
		return fmt.Errorf("debit %s: %w", p.AccountID, err)
	}
	if err := w.Bank.Transfer(ctx, p.AccountID, p.Amount); err != nil {
		return errors.Join(fmt.Errorf("transfer %s: %w", p.ID, err),
			w.Store.Credit(p.AccountID, p.Amount),
			w.Store.SetStatus(p.ID, StatusFailed))
	}
	return w.Store.SetStatus(p.ID, StatusPaid)
}
