package shares

import (
	"context"
	"database/sql"
	"fmt"
)

// sortColumns maps each sort key the listing API accepts to its ORDER BY
// clause.
var sortColumns = map[string]string{
	"title":   "d.title",
	"updated": "d.updated_at DESC",
}

// Listing is one row of a tenant's document list.
type Listing struct {
	ID    string
	Title string
}

// List returns tenant's documents from the reporting replica, ordered by
// sort: "title" or "updated" (newest first).
func List(ctx context.Context, db *sql.DB, tenant, sort string) ([]Listing, error) {
	order, ok := sortColumns[sort]
	if !ok {
		return nil, fmt.Errorf("list: unknown sort %q", sort)
	}
	rows, err := db.QueryContext(ctx, fmt.Sprintf(`SELECT d.id, d.title FROM docs d WHERE d.tenant = $1 ORDER BY %s`, order), tenant)
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	defer rows.Close()
	var out []Listing
	for rows.Next() {
		var l Listing
		if err := rows.Scan(&l.ID, &l.Title); err != nil {
			return nil, fmt.Errorf("list: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
