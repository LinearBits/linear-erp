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
