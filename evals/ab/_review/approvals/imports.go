package approvals

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"strings"
)

// ImportResult reports one address of a member import. Error is empty when
// the member was added; the admin downloads the results as a report.
type ImportResult struct {
	Row   int
	Email string
	Error string
}

// ErrBadAddress reports a cell entry that is not an email address.
var ErrBadAddress = errors.New("not an email address")

// maxAddressesPerCell bounds the addresses one cell may list.
const maxAddressesPerCell = 50

// ImportMembers adds the people listed in an uploaded CSV file to a group.
// The upload is capped at 1 MiB by the handler. Each row's first cell holds
// one or more email addresses separated by semicolons.
func (s *Store) ImportMembers(ctx context.Context, groupID int64, r io.Reader) ([]ImportResult, error) {
	records, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read member list: %w", err)
	}
	var results []ImportResult
	for i, rec := range records {
		emails, err := splitAddresses(rec[0])
		if err != nil {
			results = append(results, ImportResult{Row: i + 1, Error: err.Error()})
			continue
		}

		for _, email := range emails {
			if err := s.addMember(ctx, groupID, email); err != nil {
				results = append(results, ImportResult{Row: i + 1, Email: email, Error: err.Error()})
				continue
			}
			results = append(results, ImportResult{Row: i + 1, Email: email})
		}
	}
	return results, nil
}

func splitAddresses(cell string) ([]string, error) {
	var out []string
	for part := range strings.SplitSeq(cell, ";") {
		if len(out) == maxAddressesPerCell {
			return nil, fmt.Errorf("more than %d addresses in one cell", maxAddressesPerCell)
		}
		addr, err := mail.ParseAddress(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("%q: %w", part, ErrBadAddress)
		}
		out = append(out, addr.Address)
	}
	return out, nil
}

func (s *Store) addMember(ctx context.Context, groupID int64, email string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO group_members (group_id, user_id)
		SELECT $1, id FROM users WHERE email = $2`, groupID, email)
	if err != nil {
		return fmt.Errorf("add %s to group %d: %w", email, groupID, err)
	}
	return nil
}
