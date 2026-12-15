package service

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A sale to a tax-exempt customer books no tax, and the terminal's total
// without tax is accepted; a total with tax is refused. The same cart for a
// regular customer is still taxed.
func TestReconcileSaleTotals_TaxExemptCustomer(t *testing.T) {
	customers := func(mock *testutil.MockEntityRepository) {
		mock.Seed("Customer", map[string]any{"id": "cust-exempt", "tenant_id": "tenant-test", "company_id": "company-test", "full_name": "Embassy", "tax_exempt": true})
		mock.Seed("Customer", map[string]any{"id": "cust-regular", "tenant_id": "tenant-test", "company_id": "company-test", "full_name": "Walk-in"})
	}
	svc, ctx, repo := reconcileFixture(t, []float64{10}, func(mock *testutil.MockEntityRepository) {
		companyPricing("USD", false)(mock)
		customers(mock)
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})

	p := moneySaleParams(map[string]float64{"prod-a": 1}, []string{"prod-a"}, 100, 0, 0, 100)
	p.CustomerID = "cust-exempt"
	out, err := svc.reconcileSaleTotals(ctx, repo, p)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Tax.IsZero() || !out.Total.Equal(decimal.NewFromInt(100)) || out.SaleItems[0].TaxTotal != 0 {
		t.Fatalf("exempt: tax %v total %v line tax %v, want 0 / 100 / 0", out.Tax, out.Total, out.SaleItems[0].TaxTotal)
	}
	p = moneySaleParams(map[string]float64{"prod-a": 1}, []string{"prod-a"}, 100, 0, 10, 110)
	p.CustomerID = "cust-exempt"
	if _, err := svc.reconcileSaleTotals(ctx, repo, p); err == nil {
		t.Fatal("a taxed total for a tax-exempt customer must be refused")
	}
	p.CustomerID = "cust-regular"
	if out, err = svc.reconcileSaleTotals(ctx, repo, p); err != nil || !out.Tax.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("regular: tax %v (%v), want 10", out.Tax, err)
	}
}
