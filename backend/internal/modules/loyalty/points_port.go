package loyalty

import (
	"context"

	loyaltysvc "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	loyaltytypes "github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type loyaltyPointsPort struct {
	svc    loyaltytypes.Service
	domain *loyaltysvc.DomainService
}

// NewLoyaltyPointsPort adapts loyalty service to plugincaps.LoyaltyPointsPort.
func NewLoyaltyPointsPort(svc loyaltytypes.Service, domain *loyaltysvc.DomainService) plugincaps.LoyaltyPointsPort {
	return &loyaltyPointsPort{svc: svc, domain: domain}
}

func (p *loyaltyPointsPort) QuoteEarn(ctx context.Context, tenantID, companyID, customerID string, earnable float64, channel string) (plugincaps.LoyaltyEarnQuote, error) {
	scoped, err := withCompanyScope(ctx, tenantID, companyID)
	if err != nil {
		return plugincaps.LoyaltyEarnQuote{}, err
	}
	scope := tenant.FromContext(scoped)
	return p.domain.QuoteEarn(scoped, scope.TenantID, scope.CompanyID, customerID, earnable, channel)
}

func (p *loyaltyPointsPort) AwardPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error {
	return p.svc.AwardPoints(ctx, tenantID, customerID, points, referenceType, referenceID)
}

func (p *loyaltyPointsPort) RedeemPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error {
	return p.svc.RedeemPoints(ctx, tenantID, customerID, points, referenceType, referenceID)
}

func (p *loyaltyPointsPort) ReverseSale(ctx context.Context, tenantID, companyID, customerID, saleID string) error {
	scoped, err := withCompanyScope(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	return p.svc.ReverseSale(scoped, tenantID, customerID, saleID)
}

func (p *loyaltyPointsPort) RestoreReturnPoints(ctx context.Context, tenantID, companyID, customerID, saleID, returnID string, points float64) (float64, error) {
	scoped, err := withCompanyScope(ctx, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	return p.svc.RestoreReturnPoints(scoped, tenantID, customerID, saleID, returnID, points)
}

func withCompanyScope(ctx context.Context, tenantID, companyID string) (context.Context, error) {
	resolved, err := tenant.ResolveScope(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	if resolved.TenantID == "" || resolved.CompanyID == "" {
		return nil, apperr.Forbidden("loyalty operations require tenant and company scope")
	}
	return tenant.WithScope(ctx, resolved.Scope), nil
}
