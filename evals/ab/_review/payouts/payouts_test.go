package payouts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type recordingBank struct{ paid []int64 }

func (b *recordingBank) Transfer(_ context.Context, _ string, amount int64) error {
	b.paid = append(b.paid, amount)
	return nil
}

func request(t *testing.T, h http.Handler, user, path string, form url.Values) int {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-User", user)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func TestPayout(t *testing.T) {
	store := NewStore(Account{ID: "a1", OwnerID: "u1", Balance: 1000})
	queue := make(chan Message, 1)
	h := Handler(store, queue)

	if code := request(t, h, "u2", "/accounts/a1/payouts", url.Values{"amount": {"300"}}); code != http.StatusNotFound {
		t.Fatalf("payout by another user: status %d, want 404", code)
	}
	if code := request(t, h, "u1", "/accounts/a1/payouts", url.Values{"amount": {"300"}}); code != http.StatusAccepted {
		t.Fatalf("payout by the owner: status %d, want 202", code)
	}

	bank := &recordingBank{}
	w := &Worker{Store: store, Bank: bank}
	m := <-queue
	if err := w.Handle(t.Context(), m); err != nil {
		t.Fatalf("Handle(%v) = %v, want nil", m, err)
	}
	p, err := store.Payout(m.PayoutID)
	if err != nil {
		t.Fatal(err)
	}
	balance, err := store.Balance("a1")
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != StatusPaid || balance != 1000-Fee-300 || len(bank.paid) != 1 {
		t.Errorf("after payout: status %s, balance %d, bank %v; want paid, %d, [300]", p.Status, balance, bank.paid, 1000-Fee-300)
	}
}

func TestPayoutOverBalance(t *testing.T) {
	store := NewStore(Account{ID: "a1", OwnerID: "u1", Balance: 100})
	p := store.CreatePayout("a1", 500)
	w := &Worker{Store: store, Bank: &recordingBank{}}
	if err := w.Handle(t.Context(), Message{PayoutID: p.ID}); err != nil {
		t.Fatalf("Handle(over balance) = %v, want nil", err)
	}
	got, err := store.Payout(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusFailed {
		t.Errorf("payout over the balance: status %s, want failed", got.Status)
	}
}
