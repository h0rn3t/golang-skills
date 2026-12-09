package payouts

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Total is the amount paid out to one account in a reporting period.
type Total struct {
	AccountID string
	Paid      int64
}

// PaidTotals returns, from the reporting database, the amount paid out per
// account of the owner since the given time, largest first.
func PaidTotals(ctx context.Context, db *sql.DB, ownerID string, since time.Time) ([]Total, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT p.account_id, SUM(p.amount) FROM payouts p
		 JOIN accounts a ON a.id = p.account_id
		 WHERE a.owner_id = $1 AND p.status = 'paid' AND p.paid_at >= $2
		 GROUP BY p.account_id ORDER BY 2 DESC`, ownerID, since)
	if err != nil {
		return nil, fmt.Errorf("query paid totals: %w", err)
	}
	defer rows.Close()
	var totals []Total
	for rows.Next() {
		var t Total
		if err := rows.Scan(&t.AccountID, &t.Paid); err != nil {
			return nil, fmt.Errorf("scan paid total: %w", err)
		}
		totals = append(totals, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("query paid totals: %w", err)
	}
	return totals, nil
}
