package service

import "testing"

func TestPickScopedCoupon(t *testing.T) {
	coupons := []map[string]any{
		{"id": "other", "company_id": "c2"},
		{"id": "archived", "company_id": "c1", "archived": true},
		{"id": "mine", "company_id": "c1"},
	}
	if got := pickScopedCoupon(coupons, "c1"); got == nil || got["id"] != "mine" {
		t.Fatalf("want own-company coupon, got %v", got)
	}
	if got := pickScopedCoupon(coupons, "c3"); got != nil {
		t.Fatalf("another company's coupon must not match, got %v", got)
	}
	if got := pickScopedCoupon([]map[string]any{{"id": "wide", "company_id": ""}}, "c1"); got != nil {
		t.Fatalf("a company-less row must not match, got %v", got)
	}
}
