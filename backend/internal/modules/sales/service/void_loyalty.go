package service

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// reverseVoidLoyaltyPoints takes back the points the voided sale earned and
// returns the points it redeemed. The loyalty module owns loyalty_ledgers
// (EARN "SALE"/REDEEM "sale") and also blocks an earn that arrives after the void.
// With the loyalty app off, points spent on the sale need it back on. Points
// the sale may have earned while the app was on cannot be read from here, so
// the void goes ahead and says so in the log.
func (s *DefaultService) reverseVoidLoyaltyPoints(ctx context.Context, tenantID, companyID, saleID, customerID string, sale map[string]any, tenders []voidTender) error {
	if customerID == "" {
		return nil
	}
	err := s.loyaltyPoints.ReverseSale(ctx, tenantID, companyID, customerID, saleID)
	if appIsOff(err) {
		if saleRedeemedPoints(sale, tenders) {
			return voidNeedsApp("Loyalty")
		}
		logging.InfraEvent(ctx, slog.LevelWarn, "sales.void.loyalty_off_earn_not_reversed",
			slog.String("sale_id", saleID),
			slog.String("customer_id", customerID),
		)
		return nil
	}
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.loyalty.void_reverse_failed", "sales.service", "void_loyalty", err)
	}
	return nil
}
