// Package tenantlink holds two services of one product: the gateway that
// tenant users call, and the reports service behind it. Both read the same
// ledger.
package tenantlink

import (
	"errors"
	"slices"
	"sync"
)

// ErrNotFound is returned for an account that does not exist or that the
// principal may not read; a caller cannot tell the two apart.
var ErrNotFound = errors.New("tenantlink: not found")

// Account is one ledger account and the tenant that owns it.
type Account struct {
	ID     string
	Tenant string
}

// Entry is one posted line of an account's ledger.
type Entry struct {
	Account string `json:"account"`
	Amount  int64  `json:"amount_minor"`
	Memo    string `json:"memo"`
}

// Principal is who a ledger read is made for.
type Principal struct {
	// Tenant is the tenant the principal belongs to.
	Tenant string
	// AllTenants lets the principal read every tenant's accounts. The nightly
	// reconciliation job is the one caller that needs it.
	AllTenants bool
}

// Ledger stores accounts and their entries. It is safe for concurrent use.
type Ledger struct {
	mu       sync.RWMutex
	accounts map[string]Account
	entries  map[string][]Entry
}

// NewLedger returns a ledger holding the given accounts.
func NewLedger(accounts ...Account) *Ledger {
	l := &Ledger{accounts: map[string]Account{}, entries: map[string][]Entry{}}
	for _, a := range accounts {
		l.accounts[a.ID] = a
	}
	return l
}

// Post appends an entry to its account.
func (l *Ledger) Post(e Entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries[e.Account] = append(l.entries[e.Account], e)
}

// Entries returns a copy of the account's entries when p may read the
// account: p's tenant owns it, or p reads all tenants. Otherwise, and for an
// unknown account, it returns ErrNotFound.
func (l *Ledger) Entries(p Principal, account string) ([]Entry, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	acct, ok := l.accounts[account]
	if !ok {
		return nil, ErrNotFound
	}
	if !p.AllTenants && (p.Tenant == "" || p.Tenant != acct.Tenant) {
		return nil, ErrNotFound
	}
	return slices.Clone(l.entries[account]), nil
}
