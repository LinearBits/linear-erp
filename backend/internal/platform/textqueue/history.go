package textqueue

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Delivery is what became of one text about a record.
type Delivery struct {
	Kind   string     `json:"kind"`
	To     string     `json:"to"`
	Status string     `json:"status"`
	SendAt time.Time  `json:"send_at"`
	SentAt *time.Time `json:"sent_at,omitempty"`
	// Error says in plain words why it failed.
	Error string `json:"error,omitempty"`
}

// ForRecord lists the company's texts about one record, newest first. A
// settled text is kept for 90 days.
func (q *Queue) ForRecord(ctx context.Context, entityType, entityID string) ([]Delivery, error) {
	out := []Delivery{}
	if q == nil || q.pool == nil || entityID == "" {
		return out, nil
	}
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, q.pool).Query(ctx, `SELECT kind, recipient, status, send_at, sent_at, error FROM `+Table+`
		WHERE tenant_id = $1 AND company_id = $2 AND entity_type = $3 AND entity_id = $4
		ORDER BY created_at DESC, id LIMIT 50`, scope.TenantID, scope.CompanyID, entityType, entityID)
	if err != nil {
		return nil, fmt.Errorf("textqueue: list the texts of a record: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d Delivery
		if err := rows.Scan(&d.Kind, &d.To, &d.Status, &d.SendAt, &d.SentAt, &d.Error); err != nil {
			return nil, fmt.Errorf("textqueue: read a text: %w", err)
		}
		if d.Status == StatusSending {
			d.Status = StatusQueued
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
