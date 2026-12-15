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
}
