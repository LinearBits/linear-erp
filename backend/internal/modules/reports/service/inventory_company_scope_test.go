package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// A caller with no company in scope (a tenant admin or platform user before
// they pick one) is asked for a company instead of getting every company's
// stock added up at mixed costs.
func TestGetInventoryValuation_RequiresACompany(t *testing.T) {
	repo := newMockRepo()
	repo.seed("StockLevel",
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-a", "company_id": "company-a", "quantity_on_hand": 10.0})),
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-b", "company_id": "company-b", "quantity_on_hand": 10.0})),
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-test", UserID: "u-1", Role: "tenant_admin"})
	_, err := NewService(reportsTestDeps(repo)).GetInventoryValuation(ctx, types.ReportRequest{TenantID: "tenant-test"})
	if apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("company-less valuation: want a validation error, got %v", err)
	}
}

func TestGetInventoryValuation_RefusesOwnRecordsScope(t *testing.T) {
	repo := newMockRepo()
	repo.seed("StockLevel", testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-a", "quantity_on_hand": 1.0})))
	svc := NewService(reportsTestDeps(repo)).(*DefaultReportService)
	svc.authz = authztest.RealAuthorizationPort()
	cashier := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "u-1", Role: "cashier",
	})
	if _, err := svc.GetInventoryValuation(cashier, defaultParams()); !apperr.IsForbidden(err) {
		t.Fatalf("own-records role: want forbidden, got %v", err)
	}
	if _, err := svc.GetInventoryValuation(testCtx(), defaultParams()); err != nil {
		t.Fatalf("tenant admin: %v", err)
	}
}
