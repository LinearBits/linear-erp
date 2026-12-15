package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// DomainService provides loyalty lifecycle helpers separate from DefaultService CRUD.
type DomainService struct {
	deps pluginkit.ServiceDeps
}

// NewDomain constructs the loyalty lifecycle service.
func NewDomain(deps pluginkit.ServiceDeps) *DomainService {
	return &DomainService{deps: deps}
}

// ActivePointsPerUnit returns the points-per-currency-unit rate configured on
// the company's active LoyaltyProgram. It returns (0, nil) when no active
// program is configured or the configured rate is non-positive, so callers
// can treat "no rate" as "skip award" rather than fabricating a 1:1 rate.
func (d *DomainService) ActivePointsPerUnit(ctx context.Context, tenantID, companyID string) (float64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DomainService.ActivePointsPerUnit")
	defer span.End()
	if tenantID == "" || companyID == "" {
		return 0, nil
	}
	const query = `
		SELECT points_per_unit FROM loyalty_programs
		WHERE tenant_id = $1 AND company_id = $2 AND status = 'active' AND points_per_unit IS NOT NULL AND points_per_unit > 0
		  AND deleted_at IS NULL AND archived = FALSE
		ORDER BY created_at ASC, id ASC
		LIMIT 1
	`
	var rate float64
	err := d.deps.DB.QueryRow(ctx, query, tenantID, companyID).Scan(&rate)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		observability.RecordSpanError(span, err)
		return 0, err
	}
	return rate, nil
}
