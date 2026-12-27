package service

import (
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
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
