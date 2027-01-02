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

func TestNormalizeVendor_RejectsArchivedVendorCodeAndUsesStoredCompanyOnUpdate(t *testing.T) {
	svc, _ := vendorsServiceWith(t,
		map[string]any{"id": "v-arch", "company_id": "c1", "name": "Legacy", "vendor_code": "LEG-1", "status": "inactive", "archived": true},
		map[string]any{"id": "v-c1", "company_id": "c1", "name": "Delta", "vendor_code": "DEL-1", "status": "active"},
		map[string]any{"id": "v-c2", "company_id": "c2", "name": "Shared Name", "vendor_code": "SHR-1", "status": "active"},
	)
	ctx := context.Background()
	if err := svc.NormalizeCreate(ctx, map[string]any{"company_id": "c1", "name": "Replacement", "vendor_code": "leg-1"}); err == nil || !strings.Contains(err.Error(), "code already exists") {
		t.Fatalf("archived vendor_code reuse on create must fail: %v", err)
	}
	// Updating v-c1 without company_id in context or patch resolves v-c1's company ("c1")
	// so naming v-c1 "Shared Name" (which exists only in c2) succeeds, while taking LEG-1 fails.
	if err := svc.NormalizeUpdate(ctx, "v-c1", map[string]any{"name": "Shared Name"}); err != nil {
		t.Fatalf("cross-company name update without company_id failed: %v", err)
	}
	if err := svc.NormalizeUpdate(ctx, "v-c1", map[string]any{"vendor_code": "LEG-1"}); err == nil || !strings.Contains(err.Error(), "code already exists") {
		t.Fatalf("reusing archived vendor_code on update must fail: %v", err)
	}
}
