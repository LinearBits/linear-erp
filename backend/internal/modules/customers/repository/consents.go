package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Consent is one yes or no a customer gave. A new answer is a new row.
type Consent struct {
	Kind       string    `json:"kind"`
	Granted    bool      `json:"granted"`
	Source     string    `json:"source"`
	RecordedBy string    `json:"recorded_by,omitempty"`
	RecordedAt time.Time `json:"recorded_at"`
}

// Consents lists the customer's answers, the latest first.
func (r *PostgresRepository) Consents(ctx context.Context, customerID string) ([]Consent, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		SELECT c.kind, c.granted, c.source,
		       COALESCE((SELECT COALESCE(NULLIF(u.full_name, ''), u.email) FROM workspace_members u WHERE u.id::text = c.recorded_by_id AND u.tenant_id = c.tenant_id), ''),
		       c.recorded_at
		  FROM customer_consents c
		 WHERE c.tenant_id = $1 AND c.company_id = $2 AND c.customer_id = $3
		 ORDER BY c.recorded_at DESC, c.id DESC LIMIT 200`, scope.TenantID, scope.CompanyID, customerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Consent])
}

// LastConsent is the customer's current answer; found is false before the first.
func (r *PostgresRepository) LastConsent(ctx context.Context, customerID, kind string) (granted, found bool, err error) {
	scope := tenant.FromContext(ctx)
	err = db.Querier(ctx, r.Pool).QueryRow(ctx, `
		SELECT granted FROM customer_consents
		 WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3 AND kind = $4
		 ORDER BY recorded_at DESC, id DESC LIMIT 1`, scope.TenantID, scope.CompanyID, customerID, kind).Scan(&granted)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	return granted, err == nil, err
}

// AddConsent records an answer. It is dated by the clock, not by the
// transaction, so two answers in one transaction keep their order.
func (r *PostgresRepository) AddConsent(ctx context.Context, customerID, kind string, granted bool, source string) error {
	scope := tenant.FromContext(ctx)
	_, err := db.Querier(ctx, r.Pool).Exec(ctx, `
		INSERT INTO customer_consents (tenant_id, company_id, customer_id, kind, granted, source, recorded_by_id, recorded_at)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), clock_timestamp())`,
		scope.TenantID, scope.CompanyID, customerID, kind, granted, source, scope.UserID)
	return err
}
