package service

import (
	"context"
	"testing"
)

func TestNormalizeCouponCreate(t *testing.T) {
	valid := func() map[string]any {
		return map[string]any{"code": " SAVE10 ", "discount_type": "Percentage", "discount_value": "10"}
	}
	rec := valid()
	if err := NormalizeCouponCreate(context.Background(), rec); err != nil {
		t.Fatalf("valid coupon: %v", err)
	}
	if rec["code"] != "SAVE10" || rec["discount_type"] != "percentage" || rec["discount_value"] != 10.0 || rec["status"] != "active" {
		t.Fatalf("unexpected normalization: %+v", rec)
	}
	if _, ok := rec["current_uses"]; ok {
		t.Fatalf("create kept current_uses: %+v", rec)
	}
	paused := valid()
	paused["status"] = "Inactive"
	paused["current_uses"] = 4
	if err := NormalizeCouponCreate(context.Background(), paused); err != nil {
		t.Fatal(err)
	}
	if paused["status"] != "inactive" {
		t.Fatalf("status = %v", paused["status"])
	}
	if _, ok := paused["current_uses"]; ok {
		t.Fatal("current_uses must be dropped")
	}
	cases := []struct {
		name  string
		patch map[string]any
	}{
		{"missing code", map[string]any{"code": " "}},
		{"legacy fixed alias", map[string]any{"discount_type": "fixed"}},
		{"free shipping", map[string]any{"discount_type": "free_shipping"}},
		{"missing discount type", map[string]any{"discount_type": nil}},
		{"percent over 100", map[string]any{"discount_value": 101}},
		{"zero value", map[string]any{"discount_value": 0}},
		{"negative min order", map[string]any{"min_order_amount": -1}},
		{"fractional max uses", map[string]any{"max_uses": 2.5}},
		{"unknown status", map[string]any{"status": "expired"}},
		{"end before start", map[string]any{"valid_from": "2026-10-10", "valid_to": "2026-10-01"}},
		{"bad date", map[string]any{"valid_to": "tomorrow"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := valid()
			for k, v := range tc.patch {
				rec[k] = v
			}
			if err := NormalizeCouponCreate(context.Background(), rec); err == nil {
				t.Fatalf("expected %+v to be rejected", rec)
			}
		})
	}
	sameDay := valid()
	sameDay["discount_type"], sameDay["discount_value"] = "fixed_amount", 5
	sameDay["valid_from"], sameDay["valid_to"] = "2026-10-01", "2026-10-01"
	if err := NormalizeCouponCreate(context.Background(), sameDay); err != nil {
		t.Fatalf("one-day fixed coupon: %v", err)
	}
}

func TestCouponCodeIsOneCodeInAnyCase(t *testing.T) {
	rec := map[string]any{"code": " save10 ", "discount_type": "percentage", "discount_value": 10}
	if err := NormalizeCouponCreate(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	if rec["code"] != "SAVE10" {
		t.Fatalf("code = %v, want SAVE10", rec["code"])
	}
	patch := map[string]any{"code": "Spring15"}
	if err := NormalizeCouponUpdate(context.Background(), patch); err != nil {
		t.Fatal(err)
	}
	if patch["code"] != "SPRING15" {
		t.Fatalf("updated code = %v, want SPRING15", patch["code"])
	}
	if got := couponLookupCode(" welcome10 "); got != "WELCOME10" {
		t.Fatalf("lookup code = %q", got)
	}
}
