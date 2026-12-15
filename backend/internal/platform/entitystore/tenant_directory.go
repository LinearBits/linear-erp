package entitystore

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
)

// TenantSummary carries public tenant fields for platform directory responses.
type TenantSummary struct {
	ID        pgtype.UUID
	Name      string
	CreatedAt pgtype.Timestamptz
}

// TenantLookup reports whether a tenant exists.
type TenantLookup interface {
	TenantExists(ctx context.Context, id pgtype.UUID) (bool, error)
}

// TenantDirectory backs tenant validation middleware and platform tenant listing.
type TenantDirectory interface {
	TenantLookup
	ListTenantSummaries(ctx context.Context) ([]TenantSummary, error)
}
