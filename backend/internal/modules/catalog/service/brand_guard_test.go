package service

import (
	"context"
	"testing"
)

func TestBrandSaveUsesActiveFlag(t *testing.T) {
	data := map[string]any{"name": "  Acme  "}
	if err := normalizeBrandCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["name"] != "Acme" || data["is_active"] != true {
		t.Fatalf("normalized = %#v", data)
	}
	if err := normalizeBrandCreate(context.Background(), map[string]any{"name": "Acme", "status": "active"}); err == nil {
		t.Fatal("status must be refused")
	}
	off := map[string]any{"name": "Old", "is_active": false}
	if err := normalizeBrandCreate(context.Background(), off); err != nil {
		t.Fatal(err)
	}
	if off["is_active"] != false {
		t.Fatalf("is_active = %#v", off["is_active"])
	}
	if err := normalizeBrandUpdate(context.Background(), "b1", map[string]any{"is_active": "yes"}); err == nil {
		t.Fatal("is_active must be a bool")
	}
	renamed := map[string]any{"name": "  Acme Goods  "}
	if err := normalizeBrandUpdate(context.Background(), "b1", renamed); err != nil {
		t.Fatal(err)
	}
	if renamed["name"] != "Acme Goods" {
		t.Fatalf("name = %#v", renamed["name"])
	}
	if _, ok := renamed["is_active"]; ok {
		t.Fatal("an update that omits is_active must leave it alone")
	}
}
