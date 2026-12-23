package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// reverseVoidLoyaltyPoints takes back the points the voided sale earned and
// returns the points it redeemed. The loyalty module owns loyalty_ledgers
// (EARN "SALE"/REDEEM "sale") and also blocks an earn that arrives after the void.
// With the loyalty app off, points spent on the sale need it back on. Points
// the sale earned while the app was on are taken back by loyalty when it hears
// of the void (sale.voided).
func (s *DefaultService) reverseVoidLoyaltyPoints(ctx context.Context, tenantID, companyID, saleID, customerID string, sale map[string]any, tenders []voidTender) error {
	if customerID == "" {
		return nil
	}
	err := s.loyaltyPoints.ReverseSale(ctx, tenantID, companyID, customerID, saleID)
	if appIsOff(err) {
		if saleRedeemedPoints(sale, tenders) {
			return voidNeedsApp("Loyalty")
		}
		return nil
	}
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.loyalty.void_reverse_failed", "sales.service", "void_loyalty", err)
	}
	return nil
}
