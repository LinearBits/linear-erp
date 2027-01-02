package service

import (
	"context"
	"testing"
)

func TestNormalizeAssetCategoryCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid name", func(t *testing.T) {
		data := map[string]any{"name": "Equipment"}
		if err := NormalizeAssetCategoryCreate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "active" {
			t.Fatalf("expected default status active, got %v", data["status"])
		}
	})

	t.Run("missing name", func(t *testing.T) {
		if err := NormalizeAssetCategoryCreate(ctx, map[string]any{}); err == nil {
			t.Fatal("expected error for missing name")
		}
	})

	t.Run("rejects a status the table does not use", func(t *testing.T) {
		if err := NormalizeAssetCategoryCreate(ctx, map[string]any{"name": "Equipment", "status": "draft"}); err == nil {
			t.Fatal("expected draft to be rejected")
		}
	})

	t.Run("accepts archived", func(t *testing.T) {
		data := map[string]any{"name": "Equipment", "status": "archived"}
		if err := NormalizeAssetCategoryCreate(ctx, data); err != nil {
			t.Fatalf("expected archived to be stored, got %v", err)
		}
		if data["status"] != "archived" {
			t.Fatalf("status = %v", data["status"])
		}
	})

	t.Run("validates category_code, depreciation_method, and useful_life_months", func(t *testing.T) {
		ok := map[string]any{
			"name": "Vehicles", "category_code": " VEH ",
			"depreciation_method": "Declining_Balance", "useful_life_months": 60,
		}
		if err := NormalizeAssetCategoryCreate(ctx, ok); err != nil {
			t.Fatalf("valid fields rejected: %v", err)
		}
		if ok["category_code"] != "VEH" || ok["depreciation_method"] != "declining_balance" || ok["useful_life_months"] != int64(60) {
			t.Fatalf("normalized = %#v", ok)
		}
		for _, bad := range []map[string]any{
			{"name": "Vehicles", "category_code": "   "},
			{"name": "Vehicles", "depreciation_method": "sum_of_years"},
			{"name": "Vehicles", "useful_life_months": 0},
			{"name": "Vehicles", "useful_life_months": 1.5},
		} {
			if err := NormalizeAssetCategoryUpdate(ctx, bad); err == nil {
				t.Fatalf("expected invalid category fields %#v to fail", bad)
			}
		}
	})
}
