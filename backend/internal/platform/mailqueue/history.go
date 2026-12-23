package mailqueue

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Delivery is what became of one mail about a record.
type Delivery struct {
	Kind   string     `json:"kind"`
	To     string     `json:"to"`
	Status string     `json:"status"`
	SendAt time.Time  `json:"send_at"`
	SentAt *time.Time `json:"sent_at,omitempty"`
	// Error says in plain words why it failed.
	Error string `json:"error,omitempty"`
}

// CountTo counts the company's mails of kinds written to address since. The
// tag of an address (name+tag@example.com) is not part of who reads it.
func (q *Queue) CountTo(ctx context.Context, address string, since time.Time, kinds ...string) (int, error) {
	if q == nil || q.pool == nil {
		return 0, nil
	}
	scope := tenant.FromContext(ctx)
	var n int
	if err := db.Querier(ctx, q.pool).QueryRow(ctx, `SELECT count(*) FROM `+Table+`
		WHERE tenant_id = $1 AND company_id = $2 AND kind = ANY($3) AND created_at >= $4
			AND regexp_replace(lower(recipient), '\+[^@]*@', '@') = regexp_replace(lower($5), '\+[^@]*@', '@')`,
		scope.TenantID, scope.CompanyID, kinds, since, address).Scan(&n); err != nil {
		return 0, fmt.Errorf("mailqueue: count the mails to an address: %w", err)
	}
	return n, nil
}

// ForRecord lists the company's mails about one record, newest first. A
// settled mail is kept for 90 days.
func (q *Queue) ForRecord(ctx context.Context, entityType, entityID string) ([]Delivery, error) {
	found, err := q.ForRecords(ctx, entityType, []string{entityID})
	if err != nil {
		return nil, err
	}
	out := found[entityID]
	if out == nil {
		return []Delivery{}, nil
	}
	return out[:min(len(out), 50)], nil
}

// ForRecords is ForRecord for several records at once, by record.
func (q *Queue) ForRecords(ctx context.Context, entityType string, entityIDs []string) (map[string][]Delivery, error) {
	out := map[string][]Delivery{}
	if q == nil || q.pool == nil || len(entityIDs) == 0 {
		return out, nil
	}
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, q.pool).Query(ctx, `SELECT entity_id, kind, recipient, status, send_at, sent_at, error FROM `+Table+`
		WHERE tenant_id = $1 AND company_id = $2 AND entity_type = $3 AND entity_id = ANY($4)
		ORDER BY created_at DESC, id`, scope.TenantID, scope.CompanyID, entityType, entityIDs)
	if err != nil {
		return nil, fmt.Errorf("mailqueue: list the mails of a record: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			d  Delivery
			id string
		)
		if err := rows.Scan(&id, &d.Kind, &d.To, &d.Status, &d.SendAt, &d.SentAt, &d.Error); err != nil {
			return nil, fmt.Errorf("mailqueue: read a mail: %w", err)
		}
		if d.Status == StatusSending {
			d.Status = StatusQueued
		}
		out[id] = append(out[id], d)
	}
	return out, rows.Err()
}
