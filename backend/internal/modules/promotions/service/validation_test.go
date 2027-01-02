package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/promotions/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func validPromotion() map[string]any {
	return map[string]any{
		"name":           " Summer ",
		"promotion_type": "Percentage",
		"discount_value": "10",
	}
}

func TestNormalizePromotionCreate(t *testing.T) {
	ctx := context.Background()
	rec := validPromotion()
	if err := NormalizePromotionCreate(ctx, rec); err != nil {
		t.Fatalf("create: %v", err)
	}
	if rec["name"] != "Summer" || rec["promotion_type"] != "percentage" || rec["discount_value"] != 10.0 ||
		rec["status"] != "draft" || rec["applies_to"] != "all" {
		t.Fatalf("unexpected normalization: %+v", rec)
	}

	cases := []struct {
		name  string
		patch map[string]any
	}{
		{"unknown type", map[string]any{"promotion_type": "percentage_discount"}},
		{"percent over 100", map[string]any{"discount_value": 150}},
		{"zero percent", map[string]any{"discount_value": 0}},
		{"negative min order", map[string]any{"min_order_amount": -1}},
		{"negative max discount", map[string]any{"max_discount_amount": -5}},
		{"fractional max uses", map[string]any{"max_uses": 1.5}},
		{"end before start", map[string]any{"starts_at": "2026-10-10", "ends_at": "2026-10-01"}},
		{"bad date", map[string]any{"starts_at": "soon"}},
		{"numeric date", map[string]any{"starts_at": 20261010}},
		{"products without ids", map[string]any{"applies_to": "products"}},
		{"categories without ids", map[string]any{"applies_to": "categories", "category_ids": []any{" "}}},
		{"unknown applies_to", map[string]any{"applies_to": "everyone"}},
		{"coupon required without code", map[string]any{"requires_coupon_code": true}},
		{"misspelled coupon requirement", map[string]any{"requires_coupon_code": "ye"}},
		{"misspelled stacking flag", map[string]any{"stackable": "tru"}},
		{"invalid stacking number", map[string]any{"stackable": 2}},
		{"buy_x_get_y without quantities", map[string]any{"promotion_type": "buy_x_get_y"}},
		{"bxgy fractional", map[string]any{"promotion_type": "buy_x_get_y", "buy_quantity": 1.5, "get_quantity": 1}},
		{"tiered without tiers", map[string]any{"promotion_type": "tiered_discount"}},
		{"tier over 100", map[string]any{"promotion_type": "tiered_discount", "tiers": []any{map[string]any{"min_amount": 10, "percentage": 120}}}},
		{"duplicate tier threshold", map[string]any{"promotion_type": "tiered_discount", "tiers": []any{
			map[string]any{"min_amount": 100, "percentage": 5}, map[string]any{"min_amount": 100.0, "percentage": 10},
		}}},
		{"client status", map[string]any{"status": "live"}},
		{"created active", map[string]any{"status": "active"}},
		{"missing name", map[string]any{"name": "  "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := validPromotion()
			for k, v := range tc.patch {
				rec[k] = v
			}
			if err := NormalizePromotionCreate(ctx, rec); err == nil {
				t.Fatalf("expected validation error for %+v", rec)
			}
		})
	}

	ok := []map[string]any{
		{"applies_to": "products", "product_ids": []any{" p1 ", "p1", "p2"}},
		{"promotion_type": "fixed_amount", "discount_value": 5, "starts_at": "2026-10-01", "ends_at": "2026-10-01"},
		{"promotion_type": "buy_x_get_y", "buy_quantity": 1, "get_quantity": 1},
		{"promotion_type": "tiered_discount", "tiers": []any{map[string]any{"min_amount": 100, "percentage": 10}}},
		{"requires_coupon_code": true, "coupon_code": " SAVE10 "},
		{"requires_coupon_code": " yes ", "coupon_code": "SAVE10", "stackable": "false"},
	}
	for _, patch := range ok {
		rec := validPromotion()
		for k, v := range patch {
			rec[k] = v
		}
		if err := NormalizePromotionCreate(ctx, rec); err != nil {
			t.Fatalf("expected %+v to be valid: %v", patch, err)
		}
	}
	products := validPromotion()
	products["applies_to"] = "products"
	products["product_ids"] = []any{" p1 ", "p1", "p2"}
	_ = NormalizePromotionCreate(ctx, products)
	if ids := products["product_ids"].([]string); len(ids) != 2 || ids[0] != "p1" {
		t.Fatalf("product_ids not trimmed/deduplicated: %v", ids)
	}
}

func TestNormalizePromotionUpdate_RejectsAmbiguousFlags(t *testing.T) {
	for _, field := range []string{"stackable", "requires_coupon_code"} {
		if err := NormalizePromotionUpdate(context.Background(), map[string]any{field: "maybe"}); err == nil {
			t.Fatalf("%s accepted an ambiguous boolean", field)
		}
	}
}

func TestNormalizePromotionUpdate_PartialPatch(t *testing.T) {
	ctx := context.Background()
	patch := map[string]any{"discount_value": "25", "min_order_amount": "", "max_discount_amount": nil}
	if err := NormalizePromotionUpdate(ctx, patch); err != nil {
		t.Fatalf("partial update: %v", err)
	}
	if patch["discount_value"] != 25.0 || patch["min_order_amount"] != nil || patch["max_discount_amount"] != nil {
		t.Fatalf("unexpected patch: %+v", patch)
	}
	if err := NormalizePromotionUpdate(ctx, map[string]any{"promotion_type": "coupon"}); err == nil {
		t.Fatal("expected invalid promotion_type to fail")
	}
}

func TestNormalizeCompletePromotionPreservesStoredDateBounds(t *testing.T) {
	start := time.Date(2026, time.October, 10, 9, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	rec := validPromotion()
	rec["starts_at"] = start
	rec["ends_at"] = end
	if err := normalizeCompletePromotion(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	if rec["starts_at"] != start || rec["ends_at"] != end {
		t.Fatalf("stored date bounds changed: start=%v end=%v", rec["starts_at"], rec["ends_at"])
	}
}

func TestNormalizeCompletePromotionRejectsReversedStoredDateBounds(t *testing.T) {
	for _, end := range []any{time.Date(2026, time.October, 9, 9, 0, 0, 0, time.UTC), "2026-10-09"} {
		rec := validPromotion()
		rec["starts_at"] = time.Date(2026, time.October, 10, 9, 0, 0, 0, time.UTC)
		rec["ends_at"] = end
		if err := normalizeCompletePromotion(context.Background(), rec); err == nil {
			t.Fatalf("stored end %v before start was accepted", end)
		}
	}
}

func TestNormalizeCompletePromotionUsesWholeStoredEndDay(t *testing.T) {
	rec := validPromotion()
	rec["starts_at"] = time.Date(2026, time.October, 10, 9, 0, 0, 0, time.UTC)
	rec["ends_at"] = time.Date(2026, time.October, 10, 0, 0, 0, 0, time.UTC)
	if err := normalizeCompletePromotion(context.Background(), rec); err != nil {
		t.Fatalf("same-day promotion rejected: %v", err)
	}
}

func TestNormalizePromotionCountRejectsInt32Overflow(t *testing.T) {
	ctx := context.Background()
	for _, field := range []string{"max_uses", "max_uses_per_customer", "priority"} {
		for _, val := range []float64{3_000_000_000, 1e20} {
			if err := NormalizePromotionUpdate(ctx, map[string]any{field: val}); err == nil {
				t.Fatalf("field %s accepted out-of-range value %g", field, val)
			}
		}
	}
	bogo := map[string]any{
		"name": "BOGO", "promotion_type": "buy_x_get_y",
		"buy_quantity": 1e20, "get_quantity": 1,
	}
	if err := NormalizePromotionCreate(ctx, bogo); err == nil {
		t.Fatal("expected oversized buy_quantity to fail")
	}
}

func TestPromotionCRUDRejectsEditingFinalizedPromotions(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := NewCRUDService(depstest.New(crud.NewCRUDPort(repo)))
	ctx := testutil.AdminContext(t)
	scope := tenant.FromContext(ctx)
	for _, status := range []string{types.StatusExpired, types.StatusCancelled} {
		id := "promo-" + status
		repo.Seed(types.EntityPromotion, map[string]any{
			"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
			"name": "Old", "promotion_type": types.TypePercentage, "discount_value": 10.0,
			"applies_to": types.AppliesToAll, "status": status,
		})
		if _, err := svc.Update(ctx, id, map[string]any{"discount_value": 50.0}); err == nil {
			t.Fatalf("expected updating %s promotion to fail", status)
		}
	}
}
