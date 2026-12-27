package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// percentDiscountedPrice is basePrice less discountPct percent, unrounded: the
// caller rounds it to the minor units of the company currency
// (roundDiscountedPrice). It used to round to two decimals whatever the
// currency: a 3-decimal price lost its fils and a 0-decimal one kept cents.
func percentDiscountedPrice(basePrice, discountPct float64) (float64, bool) {
	if discountPct <= 0 {
		return basePrice, false
	}
	discounted := basePrice * (1 - discountPct/100)
	if discounted < 0 {
		discounted = 0
	}
	return discounted, true
}

// roundDiscountedPrice rounds a percent-discounted unit price to the minor
// units of the company currency (two decimals when the company cannot be read).
func roundDiscountedPrice(ctx context.Context, repo plugincaps.CRUDPort, companyID string, price float64) float64 {
	return money.Round(price, companyPriceDecimals(ctx, repo, companyID))
}

func companyPriceDecimals(ctx context.Context, repo plugincaps.CRUDPort, companyID string) int {
	decimals := 2
	if repo != nil && strings.TrimSpace(companyID) != "" {
		if d, err := plugincaps.CompanyDecimals(ctx, companyCachingCRUD{repo}, companyID); err == nil {
			decimals = d
		}
	}
	return decimals
}

func activeCustomerFilters(tenantID, companyID, customerID string) map[string]any {
	filters := map[string]any{
		"tenant_id":   tenantID,
		"customer_id": customerID,
		"status":      "active",
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	return filters
}

func membershipTierID(member map[string]any) string {
	if id := conv.AsString(member["membership_tier_id"]); id != "" {
		return id
	}
	return conv.AsString(member["tier_id"])
}
