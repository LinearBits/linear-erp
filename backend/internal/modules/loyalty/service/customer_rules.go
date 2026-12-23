package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// WelcomeReference is the reference_type of a new customer's welcome points;
// the customer's id is the reference, so they are given once.
const WelcomeReference = "WELCOME"

// CustomerRules is what the company's active programs ask for when a customer
// record is written. Without an active program it asks for nothing.
type CustomerRules struct {
	// WelcomePoints comes from the oldest active program that gives any, like
	// the earn rate.
	WelcomePoints float64
	// BlockArchiveWithPoints is on when any active program asks for it.
	BlockArchiveWithPoints bool
}

// CustomerRules reads the rules, in the caller's transaction when there is one.
func (d *DomainService) CustomerRules(ctx context.Context, tenantID, companyID string) (CustomerRules, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DomainService.CustomerRules")
	defer span.End()
	var rules CustomerRules
	if tenantID == "" || companyID == "" {
		return rules, nil
	}
	const query = `
		SELECT COALESCE((ARRAY_AGG(welcome_points ORDER BY created_at, id) FILTER (WHERE welcome_points > 0))[1], 0),
			COALESCE(BOOL_OR(block_archive_with_points), FALSE)
		FROM loyalty_programs
		WHERE tenant_id = $1 AND company_id = $2 AND status = 'active' AND deleted_at IS NULL AND archived = FALSE
	`
	err := postgres.Querier(ctx, d.deps.DB).QueryRow(ctx, query, tenantID, companyID).
		Scan(&rules.WelcomePoints, &rules.BlockArchiveWithPoints)
	if err != nil {
		observability.RecordSpanError(span, err)
	}
	return rules, err
}
