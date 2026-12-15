package service

import (
	"testing"

	salesdomain "github.com/LinearBits/linear-erp/internal/modules/sales/domain"
)

// ---------------------------------------------------------------------------
// discount_helpers tests (6-6)
// ---------------------------------------------------------------------------

func TestClampDiscount(t *testing.T) {
	tests := []struct {
		discount, total, max, want float64
		label                      string
	}{
		{10, 100, 0, 10, "no cap"},
		{15, 100, 10, 10, "max cap"},
		{150, 100, 0, 100, "total cap"},
		{-5, 100, 0, 0, "negative → zero"},
		{5, 100, 20, 5, "within both caps"},
	}
	for _, tc := range tests {
		got := salesdomain.ClampDiscount(tc.discount, tc.total, tc.max)
		if got != tc.want {
			t.Errorf(
				"[%s] ClampDiscount(%v,%v,%v) = %v; want %v",
				tc.label,
				tc.discount,
				tc.total,
				tc.max,
				got,
				tc.want,
			)
		}
	}
}

func TestApplyPercentage(t *testing.T) {
	if got := salesdomain.ApplyPercentage(200, 10); got != 20 {
		t.Errorf("ApplyPercentage(200, 10) = %v; want 20", got)
	}
	if got := salesdomain.ApplyPercentage(0, 50); got != 0 {
		t.Errorf("ApplyPercentage(0, 50) = %v; want 0", got)
	}
}

// ---------------------------------------------------------------------------
// CouponEngine tests (6-6)
// ---------------------------------------------------------------------------

func TestComputeCouponDiscount_Percentage(t *testing.T) {
	coupon := map[string]any{"discount_type": "percentage", "discount_value": 10.0}
	got := computeCouponDiscount(coupon, 200.0)
	if got != 20.0 {
		t.Errorf("expected 20; got %v", got)
	}
}

func TestComputeCouponDiscount_Fixed(t *testing.T) {
	coupon := map[string]any{"discount_type": "fixed_amount", "discount_value": 15.0}
	got := computeCouponDiscount(coupon, 200.0)
	if got != 15.0 {
		t.Errorf("expected 15; got %v", got)
	}
}

func TestComputeSimpleDiscount_UnknownType(t *testing.T) {
	got := salesdomain.ComputeSimpleDiscount("typo_discount", 50.0, 200.0)
	if got != 0 {
		t.Errorf("unknown discount type should return 0; got %v", got)
	}
}
