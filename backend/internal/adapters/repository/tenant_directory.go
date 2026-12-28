package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
)

// TenantDirectory adapts *dbgen.Queries to entitystore.TenantDirectory.
type TenantDirectory struct {
	queries *dbgen.Queries
}

// NewTenantDirectory wraps q for platform HTTP handlers and tenant middleware.
func NewTenantDirectory(q *dbgen.Queries) *TenantDirectory {
	if q == nil {
		return nil
	}
	return &TenantDirectory{queries: q}
}

func (d *TenantDirectory) TenantExists(ctx context.Context, id pgtype.UUID) (bool, error) {
	_, err := d.queries.GetTenantByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (d *TenantDirectory) ListTenantSummaries(ctx context.Context) ([]entitystore.TenantSummary, error) {
	rows, err := d.queries.ListTenants(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]entitystore.TenantSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, entitystore.TenantSummary{
			ID:        r.ID,
			Name:      r.Name,
			CreatedAt: r.CreatedAt,
		})
	}
	return out, nil
}

// TenantSubscription reads a live tenant's subscription status, and whether
// it is the platform's own tenant, for the subscription gate; found is false
// when no live tenant has that id.
func (d *TenantDirectory) TenantSubscription(ctx context.Context, tenantID string) (status string, system, found bool, err error) {
	var id pgtype.UUID
	if id.Scan(tenantID) != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return "", false, false, nil
	}
	t, err := d.queries.GetTenantByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, false, nil
	}
	if err != nil {
		return "", false, false, err
	}
	return t.SubscriptionStatus.String, (t.IsSystem.Valid && t.IsSystem.Bool) || t.TenantType == "system", true, nil
}
