package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestDashboardFilterHelpersPreserveTenantScope(t *testing.T) {
	filters := map[string]any{
		"status":       "active",
		"_private":     true,
		"bad.path":     "x",
		"tenant_id":    "attacker",
		"company_id":   "wrong",
		"deleted_at":   "not-null",
		"snake_case_1": "ok",
	}
	sanitizeFilterKeys(filters)
	if _, ok := filters["_private"]; ok {
		t.Fatal("sanitizeFilterKeys kept leading-underscore key")
	}
	if _, ok := filters["bad.path"]; ok {
		t.Fatal("sanitizeFilterKeys kept dotted key")
	}
	if !safeFilterKey("snake_case_1") || safeFilterKey("") || safeFilterKey("_private") || safeFilterKey("bad-path") {
		t.Fatal("safeFilterKey returned unexpected result")
	}

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	scoped := enforceScopeFilters(ctx, "product", filters)
	if scoped["tenant_id"] != "tenant-1" || scoped["company_id"] != "company-1" {
		t.Fatalf("scope filters = %#v", scoped)
	}
	if _, ok := scoped["deleted_at"]; ok {
		t.Fatal("deleted_at should be removed")
	}

	companyScoped := enforceScopeFilters(ctx, "company", map[string]any{"status": "active"})
	if companyScoped["tenant_id"] != "tenant-1" {
		t.Fatalf("tenant_id = %v", companyScoped["tenant_id"])
	}
	if _, ok := companyScoped["company_id"]; ok {
		t.Fatalf("company entity must not inject company_id, got %v", companyScoped["company_id"])
	}
}
