package negativestock

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Selling below zero is on until the company turns it off, matching the
// settings page and the till.
func TestCompanyAllowsSale(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	repo := crud.NewCRUDPort(mock)

	allow, err := CompanyAllowsSale(ctx, repo, "t1", "c1")
	if err != nil || !allow {
		t.Fatalf("unset setting: allow=%v err=%v, want on", allow, err)
	}

	mock.Seed("SystemSetting", map[string]any{
		"id": "off", "tenant_id": "t1", "company_id": "c1",
		"category": "inventory", "setting_key": "negative_stock", "setting_value": "false",
	})
	allow, err = CompanyAllowsSale(ctx, repo, "t1", "c1")
	if err != nil || allow {
		t.Fatalf("saved off: allow=%v err=%v", allow, err)
	}
}

func TestCompanyAllowsSaleRequiresPolicySource(t *testing.T) {
	ctx := context.Background()
	if allow, err := CompanyAllowsSale(ctx, nil, "t1", "c1"); err == nil || allow {
		t.Fatalf("missing repository: allow=%v err=%v", allow, err)
	}
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	if allow, err := CompanyAllowsSale(ctx, repo, "t1", ""); err == nil || allow {
		t.Fatalf("missing company scope: allow=%v err=%v", allow, err)
	}
}
