package service

import (
	"context"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CalculateLoyaltyPoints previews what amount earns the customer: the loyalty
// module's earn rule (QuoteEarn), the same one that awards the points when
// the sale lands.
func (s *DefaultService) CalculateLoyaltyPoints(
	ctx context.Context,
	req types.CalculateLoyaltyPointsRequest,
) (*types.CalculateLoyaltyPointsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CalculateLoyaltyPoints")
	defer span.End()
	ctx = logging.WithOperation(ctx, "sales", "CalculateLoyaltyPoints")
	if req.CustomerID == "" {
		return nil, apperr.Validation("customer_id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	// A customer-portal caller previews only their own points and tier.
	if err := tenant.FromContext(ctx).RequireCustomer(req.CustomerID); err != nil {
		return nil, err
	}
	earnable := req.Amount
	if earnable.IsNegative() {
		earnable = decimal.Zero
	}
	quote, err := s.loyaltyPoints.QuoteEarn(ctx, resolved.TenantID, resolved.CompanyID, req.CustomerID, earnable.InexactFloat64(), req.Channel)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.loyalty.quote_failed", "sales.service", "loyalty_calculate", err)
	}
	earned := decimal.NewFromFloat(quote.Points)
	balance := decimal.NewFromFloat(quote.Balance)
	return &types.CalculateLoyaltyPointsResponse{
		CustomerID:      req.CustomerID,
		Amount:          req.Amount,
		PointsRate:      decimal.NewFromFloat(quote.Rate),
		Tier:            quote.Tier,
		Multiplier:      decimal.NewFromFloat(quote.Multiplier),
		PointsEarned:    earned,
		PreviousBalance: balance,
		NewBalance:      balance.Add(earned),
	}, nil
}
