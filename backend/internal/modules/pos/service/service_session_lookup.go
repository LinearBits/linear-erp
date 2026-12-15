package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/observability"
	// IncrementSessionTotals atomically updates POS session sale aggregates.
)

func (s *DefaultService) IncrementSessionTotals(
	ctx context.Context,
	tenantID, companyID, sessionID string,
	total float64,
	count int,
	cashDelta, cardDelta, mobileDelta float64,
) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.IncrementSessionTotals")
	defer span.End()
	return s.posRepo.IncrementSessionTotals(ctx, tenantID, companyID, sessionID, total, count, cashDelta, cardDelta, mobileDelta)
}

// AdjustSessionTotalsForVoid atomically reverses session totals when a sale is voided.
func (s *DefaultService) AdjustSessionTotalsForVoid(
	ctx context.Context,
	tenantID, companyID, sessionID string,
	saleTotal, cashDelta, cardDelta, mobileDelta float64,
) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.AdjustSessionTotalsForVoid")
	defer span.End()
	return s.posRepo.AdjustSessionTotalsForVoid(ctx, tenantID, companyID, sessionID, saleTotal, cashDelta, cardDelta, mobileDelta)
}

// AddSessionRefund adds a return refunded on an open session to the session's
// total_refunds.
func (s *DefaultService) AddSessionRefund(ctx context.Context, tenantID, companyID, sessionID string, amount float64) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.AddSessionRefund")
	defer span.End()
	return s.posRepo.IncrementSessionRefunds(ctx, tenantID, companyID, sessionID, amount)
}

// IncrementRegisterBalance adds delta to the register drawer without touching
// session EOD totals.
func (s *DefaultService) IncrementRegisterBalance(ctx context.Context, tenantID, companyID, registerID string, delta float64) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.IncrementRegisterBalance")
	defer span.End()
	return s.syncRegisterBalanceDelta(ctx, tenantID, companyID, registerID, delta)
}
