package payouts

import (
	"errors"
	"net/http"
	"strconv"
)

// Fee is the fixed charge, in minor units, held when a payout is requested.
const Fee = 50

// Message asks the worker to execute one payout.
type Message struct {
	PayoutID string
}

// Handler serves an account owner's payout routes. The API gateway in front
// of it authenticates every request and sets X-User to the caller's user ID,
// replacing any X-User the client sent.
//
//   - POST /accounts/{id}/payouts, form value "amount" in minor units: the
//     owner of the account requests a payout; 202 once it is queued.
//   - POST /payouts/{id}/retry: the owner of a failed payout queues it again.
func Handler(store *Store, queue chan<- Message) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts/{id}/payouts", func(w http.ResponseWriter, r *http.Request) {
		acct, err := store.Account(r.PathValue("id"))
		if errors.Is(err, ErrNotFound) || (err == nil && acct.OwnerID != r.Header.Get("X-User")) {
			http.Error(w, "account not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		amount, err := strconv.ParseInt(r.FormValue("amount"), 10, 64)
		if err != nil || amount <= 0 || amount > 1_000_000_00 {
			http.Error(w, "amount must be between 1 and 100000000", http.StatusBadRequest)
			return
		}
		if err := store.HoldFee(acct.ID, Fee); err != nil {
			http.Error(w, "balance does not cover the fee", http.StatusConflict)
			return
		}
		enqueue(w, queue, store.CreatePayout(acct.ID, amount).ID)
	})
	mux.HandleFunc("POST /payouts/{id}/retry", func(w http.ResponseWriter, r *http.Request) {
		p, err := store.Payout(r.PathValue("id"))
		if err != nil {
			http.Error(w, "payout not found", http.StatusNotFound)
			return
		}
		acct, err := store.Account(p.AccountID)
		if err != nil || acct.OwnerID != r.Header.Get("X-User") {
			http.Error(w, "payout not found", http.StatusNotFound)
			return
		}
		if p.Status != StatusFailed {
			http.Error(w, "only a failed payout can be retried", http.StatusConflict)
			return
		}
		if err := store.SetStatus(p.ID, StatusQueued); err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		enqueue(w, queue, p.ID)
	})
	return mux
}

// enqueue hands the payout to the worker, or answers 503 when the queue is full.
func enqueue(w http.ResponseWriter, queue chan<- Message, payoutID string) {
	select {
	case queue <- Message{PayoutID: payoutID}:
		w.WriteHeader(http.StatusAccepted)
	default:
		http.Error(w, "queue full, try again", http.StatusServiceUnavailable)
	}
}
