package approvals

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Verifier checks a qualified electronic signature over a document: the
// certificate chain at the signing time, its revocation status, and the
// signature over the document's bytes. It returns the tax ID the
// certificate was issued to.
type Verifier interface {
	Verify(ctx context.Context, document, signature, certificate []byte) (taxID string, err error)
}

// ErrWrongSigner reports a certificate issued to someone other than the
// signing user.
var ErrWrongSigner = errors.New("approvals: certificate issued to another person")

// Sign records the requester's signature on their approved request and marks
// the request signed. The client signs the request document it downloaded
// and uploads the signature with its certificate.
func (s *Store) Sign(ctx context.Context, requestID, signerID int64, signature, certificate []byte) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO signatures (request_id, signer_id, signature, certificate)
		VALUES ($1, $2, $3, $4)`, requestID, signerID, signature, certificate); err != nil {
		return fmt.Errorf("store signature: %w", err)
	}
	res, err := tx.ExecContext(ctx, `UPDATE requests SET status = 'signed'
		WHERE id = $1 AND status = 'approved' AND requester_id = $2`, requestID, signerID)
	if err != nil {
		return fmt.Errorf("mark request %d signed: %w", requestID, err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrState
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify.enqueue(Message{To: []string{s.team}, Subject: fmt.Sprintf("Request %d signed", requestID)})
	return nil
}

// Countersign records an approver's signature over a signed request.
func (s *Store) Countersign(ctx context.Context, requestID, signerID int64, signature, certificate []byte, v Verifier) error {
	var document []byte
	var signerTaxID string
	err := s.db.QueryRowContext(ctx, `SELECT r.document, u.tax_id FROM requests r, users u
		WHERE r.id = $1 AND r.status = 'signed' AND u.id = $2 AND u.active`, requestID, signerID).Scan(&document, &signerTaxID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrState
	}
	if err != nil {
		return fmt.Errorf("load request %d: %w", requestID, err)
	}

	taxID, err := v.Verify(ctx, document, signature, certificate)
	if err != nil {
		return fmt.Errorf("verify countersignature: %w", err)
	}
	if taxID != signerTaxID {
		return ErrWrongSigner
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO signatures (request_id, signer_id, signature, certificate)
		SELECT $1, $2, $3, $4 WHERE EXISTS (SELECT 1 FROM requests WHERE id = $1 AND status = 'signed')
		AND EXISTS (SELECT 1 FROM users WHERE id = $2 AND active)`, requestID, signerID, signature, certificate)
	if err != nil {
		return fmt.Errorf("store countersignature: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrState
	}
	return nil
}
