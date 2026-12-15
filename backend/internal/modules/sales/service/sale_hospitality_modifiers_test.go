package service

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestReconcileSaleTotals_ModifiersAndOpenPrice(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, []float64{0}, func(mock *testutil.MockEntityRepository) {
		companyPricing("USD", false)(mock)
		mock.Seed("Product", map[string]any{
			"id": "prod-open", "tenant_id": "tenant-test", "company_id": "company-test",
			"name": "Market Fish", "price": 0.0, "tax_rate": 0.0,
		})
		mock.Seed("POSModifierOption", map[string]any{
			"id": "mod-1", "tenant_id": "tenant-test", "company_id": "company-test",
			"group_id": "grp-1", "name": "Extra Shot", "price_delta": 3.5, "is_active": true,
		})
		mock.Seed("POSModifierOption", map[string]any{
			"id": "mod-2", "tenant_id": "tenant-test", "company_id": "company-test",
			"group_id": "grp-1", "name": "Oat Milk", "price_delta": 1.5, "is_active": true,
		})
		mock.Seed("POSModifierOption", map[string]any{
			"id": "mod-inactive", "tenant_id": "tenant-test", "company_id": "company-test",
			"group_id": "grp-1", "name": "Old Syrup", "price_delta": 1.0, "is_active": false,
		})
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin",
	})

	// Product price 100 + modifiers (3.5 + 1.5 = 5.0) => 105 per unit.
	p := moneySaleParams(map[string]float64{"prod-a": 1}, []string{"prod-a"}, 105, 0, 0, 105)
	p.Items[0].UnitPrice = decimal.NewFromInt(105)
	p.Items[0].ModifierOptionIDs = []string{"mod-1", "mod-2"}
	out, err := svc.reconcileSaleTotals(ctx, repo, p)
	if err != nil {
		t.Fatalf("valid modifiers failed: %v", err)
	}
	if !out.Subtotal.Equal(decimal.NewFromInt(105)) {
		t.Fatalf("subtotal = %v, want 105", out.Subtotal)
	}

	// Inactive or unknown modifier is refused.
	bad := moneySaleParams(map[string]float64{"prod-a": 1}, []string{"prod-a"}, 101, 0, 0, 101)
	bad.Items[0].ModifierOptionIDs = []string{"mod-inactive"}
	if _, err := svc.reconcileSaleTotals(ctx, repo, bad); err == nil {
		t.Fatal("expected inactive modifier option to be refused")
	}

	// Open-price product (catalog base price = 0) accepts positive unit price.
	open := saleParams{
		SaleID:    "sale-open",
		TenantID:  "tenant-test",
		CompanyID: "company-test",
		Currency:  "USD",
		Subtotal:  decimal.NewFromFloat(25),
		Total:     decimal.NewFromFloat(25),
		Items: []types.ProcessSaleItem{
			{ProductID: "prod-open", Quantity: 1, UnitPrice: decimal.NewFromFloat(25), OpenPrice: true},
		},
	}
	outOpen, err := svc.reconcileSaleTotals(ctx, repo, open)
	if err != nil {
		t.Fatalf("open-price item failed: %v", err)
	}
	if !outOpen.Subtotal.Equal(decimal.NewFromInt(25)) {
		t.Fatalf("open-price subtotal = %v, want 25", outOpen.Subtotal)
	}

	// More than 50 modifier option IDs on one line must be refused.
	tooMany := make([]string, 51)
	for i := range tooMany {
		tooMany[i] = "mod-1"
	}
	over := moneySaleParams(map[string]float64{"prod-a": 1}, []string{"prod-a"}, 100, 0, 0, 100)
	over.Items[0].ModifierOptionIDs = tooMany
	if _, err := svc.reconcileSaleTotals(ctx, repo, over); err == nil {
		t.Fatal("expected > 50 modifier options to be refused")
	}
}
