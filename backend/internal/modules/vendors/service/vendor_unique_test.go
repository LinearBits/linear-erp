package service

import (
	"context"
	"strings"
	"testing"
)

func TestNormalizeVendor_RejectsDuplicateNameOrCode(t *testing.T) {
	svc, _ := vendorsServiceWith(t,
		map[string]any{"id": "v-1", "name": "Cairo Beverages", "vendor_code": "SUP-001", "status": "active"},
		map[string]any{"id": "v-2", "name": "Old Mill", "status": "active", "archived": true},
	)
	ctx := context.Background()
	if err := svc.NormalizeCreate(ctx, map[string]any{"name": " cairo beverages "}); err == nil || !strings.Contains(err.Error(), "name already exists") {
		t.Fatalf("duplicate name: err = %v", err)
	}
	if err := svc.NormalizeCreate(ctx, map[string]any{"name": "New", "vendor_code": "sup-001"}); err == nil || !strings.Contains(err.Error(), "code already exists") {
		t.Fatalf("duplicate code: err = %v", err)
	}
	if err := svc.NormalizeCreate(ctx, map[string]any{"name": "Old Mill"}); err != nil {
		t.Fatalf("archived vendor's name is free: %v", err)
	}
	if err := svc.NormalizeUpdate(ctx, "v-1", map[string]any{"name": "Cairo Beverages"}); err != nil {
		t.Fatalf("a vendor keeps its own name: %v", err)
	}
}
