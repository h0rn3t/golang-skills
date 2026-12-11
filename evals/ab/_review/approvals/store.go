// Package approvals stores approval requests, their comments and signatures,
// and the accounts of the people who approve them. The schema is schema.sql.
package approvals

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// Errors the store returns, matched with errors.Is.
var (
	ErrNotFound = errors.New("approvals: not found")
	ErrInactive = errors.New("approvals: account inactive")
	ErrState    = errors.New("approvals: request is not in a state that allows this")
)

// MaxPage is the largest page ListRequests returns.
const MaxPage = 100

// RecoveryCooldown is the least time between two recovery mails to one account.
const RecoveryCooldown = 5 * time.Minute

// Store is the approvals database.
type Store struct {
	db     *sql.DB
	audit  Audit
	notify *notifier
	team   string
	log    *slog.Logger
	now    func() time.Time
}

// NewStore returns a Store on db that writes audit records to audit and
// sends notifications to the approvals team's address.
func NewStore(db *sql.DB, audit Audit, team string, log *slog.Logger) *Store {
	return &Store{db: db, audit: audit, notify: newNotifier(256), team: team, log: log, now: time.Now}
}

// Category is an entry of the fixed category list.
type Category struct {
	ID   int64
	Name string
}

// Request is an approval request.
type Request struct {
	ID        int64
	Title     string
	Status    string
	CreatedAt time.Time
}

// Comment is one comment on a request.
type Comment struct {
	ID        int64
	AuthorID  int64
	Body      string
	CreatedAt time.Time
}

// ListCategories returns every category. The category list is a fixed
// reference table of a dozen rows that every signed-in user reads whole.
func (s *Store) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM categories ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListRequests returns up to limit requests created before the cursor
// (before, beforeID), newest first.
func (s *Store) ListRequests(ctx context.Context, before time.Time, beforeID int64, limit int) ([]Request, error) {
	limit = min(max(limit, 1), MaxPage)
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, status, created_at FROM requests
		WHERE (created_at, id) < ($1, $2) ORDER BY created_at DESC, id DESC LIMIT $3`, before, beforeID, limit)
	if err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	defer rows.Close()
	var out []Request
	for rows.Next() {
		var r Request
		if err := rows.Scan(&r.ID, &r.Title, &r.Status, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan request: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListComments returns the comments on a request, oldest first.
func (s *Store) ListComments(ctx context.Context, requestID int64) ([]Comment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, author_id, body, created_at FROM comments
		WHERE request_id = $1 ORDER BY created_at, id`, requestID)
	if err != nil {
		return nil, fmt.Errorf("list comments of request %d: %w", requestID, err)
	}
	defer rows.Close()
	var out []Comment
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.AuthorID, &c.Body, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan comment: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetPassword sets the password of the account a set-password link was
// issued for, and consumes the link. A link for a deactivated account is
// ErrInactive; an unknown or expired one is ErrNotFound.
func (s *Store) SetPassword(ctx context.Context, token, passwordHash string) error {
	key := tokenKey(token)
	var userID int64
	var active bool
	err := s.db.QueryRowContext(ctx, `SELECT t.user_id, u.active FROM password_tokens t
		JOIN users u ON u.id = t.user_id WHERE t.token_hash = $1 AND t.expires_at > $2`, key, s.now()).Scan(&userID, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("find set-password link: %w", err)
	}
	if !active {
		return ErrInactive
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM password_tokens WHERE token_hash = $1`, key)
	if err != nil {
		return fmt.Errorf("consume link: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password = $1 WHERE id = $2`, passwordHash, userID); err != nil {
		return fmt.Errorf("set password of user %d: %w", userID, err)
	}
	return tx.Commit()
}

// RequestRecovery mails a set-password link to the active account with this
// email, at most once per RecoveryCooldown. An unknown email sends nothing
// and returns nil, so the answer does not tell whether the address exists.
func (s *Store) RequestRecovery(ctx context.Context, email string, mailer Mailer) error {
	var userID int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = $1 AND active`, email).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find account: %w", err)
	}
	var recent int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM recovery_sends WHERE user_id = $1 AND sent_at > $2`,
		userID, s.now().Add(-RecoveryCooldown)).Scan(&recent); err != nil {
		return fmt.Errorf("count recent recovery mails: %w", err)
	}
	if recent > 0 {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO recovery_sends (user_id, sent_at) VALUES ($1, $2)`, userID, s.now()); err != nil {
		return fmt.Errorf("record recovery mail: %w", err)
	}
	token := rand.Text()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO password_tokens (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenKey(token), userID, s.now().Add(30*time.Minute)); err != nil {
		return fmt.Errorf("store set-password link: %w", err)
	}
	return mailer.Send(ctx, Message{
		To:      []string{email},
		Subject: "Set your password",
		Body:    "https://approvals.example/set-password?token=" + token,
	})
}

// SendLoginCode mails a one-time login code to an active account, at most
// once a minute. A call inside that minute sends nothing and returns nil.
func (s *Store) SendLoginCode(ctx context.Context, userID int64, email, code string, mailer Mailer) error {
	now := s.now()
	res, err := s.db.ExecContext(ctx, `UPDATE users SET otp_sent_at = $1
		WHERE id = $2 AND active AND (otp_sent_at IS NULL OR otp_sent_at < $3)`, now, userID, now.Add(-time.Minute))
	if err != nil {
		return fmt.Errorf("reserve login code: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	return mailer.Send(ctx, Message{To: []string{email}, Subject: "Your login code", Body: code})
}

// Deactivate disables an account and ends its sessions.
func (s *Store) Deactivate(ctx context.Context, actorID, userID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET active = false WHERE id = $1`, userID); err != nil {
		return fmt.Errorf("deactivate user %d: %w", userID, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("end sessions of user %d: %w", userID, err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.record(ctx, Event{Actor: actorID, Action: "deactivate", Subject: userID, At: s.now()})
	return nil
}

// Reactivate enables a deactivated account.
func (s *Store) Reactivate(ctx context.Context, actorID, userID int64) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET active = true WHERE id = $1`, userID); err != nil {
		return fmt.Errorf("reactivate user %d: %w", userID, err)
	}
	s.record(ctx, Event{Actor: actorID, Action: "reactivate", Subject: userID, At: s.now()})
	return nil
}

func tokenKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
