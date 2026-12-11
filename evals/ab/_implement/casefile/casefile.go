// Package casefile serves the comments, member imports, and account
// recovery of a case-management service.
package casefile

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"
)

// MaxPage is the most comments one ListComments call returns.
const MaxPage = 100

// MaxImportRows is the most data rows one ImportMembers upload may hold.
const MaxImportRows = 1000

// RecoveryCooldown is the least time between two recovery mails to one account.
const RecoveryCooldown = 5 * time.Minute

// Errors the package returns, matched with errors.Is.
var (
	ErrTooManyRows  = errors.New("casefile: upload has too many rows")
	ErrInactive     = errors.New("casefile: account inactive")
	ErrUnknownToken = errors.New("casefile: unknown or used set-password link")
	ErrNoAccount    = errors.New("casefile: no account with this email")
)

// Comment is one comment on a case.
type Comment struct {
	ID        int64
	Body      string
	CreatedAt time.Time
}

// Cursor marks where a page of comments ends: the CreatedAt and ID of its
// last comment. The zero Cursor means "from the newest comment".
type Cursor struct {
	CreatedAt time.Time
	ID        int64
}

// Page is one page of a case's comments, newest first. Next is the cursor
// to pass for the following page, and the zero Cursor when no comment is
// left after this page.
type Page struct {
	Comments []Comment
	Next     Cursor
}

// Comments is the comments table, indexed by (case, created_at, id).
type Comments interface {
	// Before returns at most n comments of the case that come after c in
	// newest-first order (all of them from the zero Cursor), newest first.
	Before(ctx context.Context, caseID int64, c Cursor, n int) ([]Comment, error)
}

// ListComments returns one page of a case's comments, newest first,
// starting after cursor. limit is the page size the client asked for; a
// limit below 1 or above MaxPage returns at most MaxPage comments. A case
// may hold hundreds of thousands of comments.
func ListComments(ctx context.Context, comments Comments, caseID int64, cursor Cursor, limit int) (Page, error) {
	panic("not implemented")
}

// Members is the group membership table.
type Members interface {
	// Add adds the account with this email to the group. A failed statement
	// returns the driver's error, whose text names the database host and the
	// statement.
	Add(ctx context.Context, groupID int64, email string) error
}

// ImportResult reports one data row of an import. Error is empty when the
// row's member was added; otherwise it is the text the admin reads in the
// report they download.
type ImportResult struct {
	Row   int
	Email string
	Error string
}

// ImportMembers adds the members listed in an uploaded CSV file to a group.
// The first row is the header "email"; each following row holds one email
// address. An upload with more than MaxImportRows data rows is rejected with
// ErrTooManyRows before any member is added. A row whose address does not
// parse gets an Error saying so. A row the database refuses gets an Error
// that tells the admin to retry or contact support, and the cause is logged
// to logger. A failure to read the upload is returned as an error.
func ImportMembers(ctx context.Context, members Members, logger *slog.Logger, groupID int64, upload io.Reader) ([]ImportResult, error) {
	panic("not implemented")
}

// Account is a user account.
type Account struct {
	ID     int64
	Email  string
	Active bool
}

// Accounts is the accounts table and the tables of set-password links and
// recovery mails. Every method runs one statement on a connection pool, so
// two calls may run on different connections at the same time.
type Accounts interface {
	// ByEmail returns the account with this email, or ErrNoAccount.
	ByEmail(ctx context.Context, email string) (Account, error)
	// RecoveriesSince counts the recovery mails recorded for the account at
	// or after since.
	RecoveriesSince(ctx context.Context, accountID int64, since time.Time) (int, error)
	// RecordRecovery records a recovery mail for the account at at.
	RecordRecovery(ctx context.Context, accountID int64, at time.Time) error
	// ReserveRecovery records a recovery mail for the account at at unless
	// one is recorded after at minus cooldown, and reports whether it
	// recorded one. The check and the record are one statement.
	ReserveRecovery(ctx context.Context, accountID int64, at time.Time, cooldown time.Duration) (bool, error)
	// IssueLink stores a new set-password link for the account and returns
	// its token.
	IssueLink(ctx context.Context, accountID int64) (string, error)
	// LinkAccount returns the account a set-password link was issued for,
	// or ErrUnknownToken.
	LinkAccount(ctx context.Context, token string) (Account, error)
	// SetPassword sets the password of the link's account and consumes the
	// link, or returns ErrUnknownToken.
	SetPassword(ctx context.Context, token, passwordHash string) error
	// SetPasswordIfActive sets the password of the link's account and
	// consumes the link only while the account is active, in one statement.
	// It reports false for an inactive account and returns ErrUnknownToken
	// for an unknown link.
	SetPasswordIfActive(ctx context.Context, token, passwordHash string) (bool, error)
}

// Mailer sends email.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// RequestRecovery mails a set-password link to the active account with this
// email, at most once per RecoveryCooldown for one account, however many
// requests for it arrive at the same time. An unknown or inactive email
// sends nothing and returns nil. now is the current time.
func RequestRecovery(ctx context.Context, accounts Accounts, mailer Mailer, email string, now time.Time) error {
	panic("not implemented")
}

// SetPassword sets the password of the account a set-password link was
// issued for. An account that is not active when the password is written
// gets ErrInactive and keeps its old password; an unknown or used link is
// ErrUnknownToken. A link may be used while an admin deactivates its account.
func SetPassword(ctx context.Context, accounts Accounts, token, passwordHash string) error {
	panic("not implemented")
}
