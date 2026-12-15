package service

import "testing"

func TestPercentDiscountedPrice(t *testing.T) {
	price, ok := percentDiscountedPrice(100, 10)
	if !ok || price != 90 {
		t.Fatalf("discount = %v %v", price, ok)
	}
	if _, ok := percentDiscountedPrice(100, 0); ok {
		t.Fatal("zero percent should not apply")
	}
	filters := activeCustomerFilters("t1", "c1", "cust")
	if filters["company_id"] != "c1" || filters["status"] != "active" {
		t.Fatalf("filters = %#v", filters)
	}
	if membershipTierID(map[string]any{"tier_id": "tier-1"}) != "tier-1" {
		t.Fatal("tier fallback")
	}
	if membershipTierID(map[string]any{"membership_tier_id": "m1", "tier_id": "tier-1"}) != "m1" {
		t.Fatal("membership tier wins")
	}
}
