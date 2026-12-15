package service

import (
	"context"
	"testing"
)

func TestCustomerGroupSaveUsesActiveFlag(t *testing.T) {
	data := map[string]any{"name": "  Wholesale  ", "discount_percentage": 20}
	if err := normalizeCustomerGroupCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["name"] != "Wholesale" || data["is_active"] != true || data["status"] != "active" || data["discount_percentage"] != 20.0 {
		t.Fatalf("normalized = %#v", data)
	}
	off := map[string]any{"name": "Old", "is_active": false}
	if err := normalizeCustomerGroupCreate(context.Background(), off); err != nil {
		t.Fatal(err)
	}
	if off["is_active"] != false || off["status"] != "inactive" {
		t.Fatalf("inactive = %#v", off)
	}
	if err := normalizeCustomerGroupCreate(context.Background(), map[string]any{"name": "VIP", "status": "pending"}); err == nil {
		t.Fatal("a group cannot take a status other than active or inactive")
	}
	if err := normalizeCustomerGroupCreate(context.Background(), map[string]any{"name": "VIP", "is_active": true, "status": "inactive"}); err == nil {
		t.Fatal("status must match is_active")
	}
	if err := normalizeCustomerGroupUpdate(context.Background(), "g1", map[string]any{"discount_percentage": 120}); err == nil {
		t.Fatal("discount must be from 0 to 100")
	}
	renamed := map[string]any{"name": "  Retail  "}
	if err := normalizeCustomerGroupUpdate(context.Background(), "g1", renamed); err != nil {
		t.Fatal(err)
	}
	if _, ok := renamed["status"]; ok || renamed["name"] != "Retail" {
		t.Fatalf("update = %#v", renamed)
	}
}
