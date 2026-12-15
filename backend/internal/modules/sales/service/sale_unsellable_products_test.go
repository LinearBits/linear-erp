package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Checkout refuses what the catalog took off sale, as a stale or offline
// cart may still carry it.
func TestReconcileSaleTotals_RefusesProductsOffSale(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fields map[string]any
		refuse bool
	}{
		{"active product sells", map[string]any{"is_active": true, "available_in_pos": true}, false},
		{"inactive product", map[string]any{"is_active": false}, true},
		{"archived product", map[string]any{"archived": true}, true},
		{"product not for sale", map[string]any{"is_sellable": false}, true},
		{"product kept off the till", map[string]any{"available_in_pos": false}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, repo := reconcileFixture(t, nil, func(m *testutil.MockEntityRepository) {
				row := map[string]any{"id": "prod-t", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Tracked", "price": 10.0}
				for k, v := range tc.fields {
					row[k] = v
				}
				m.Seed("Product", row)
			})
			ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
			_, err := svc.reconcileSaleTotals(ctx, repo, reconcileParams([]reconcileLine{{product: "prod-t", qty: 1}}, 0, 0, nil))
			if refused := err != nil; refused != tc.refuse {
				t.Fatalf("err = %v, want refused=%t", err, tc.refuse)
			}
		})
	}
}

func TestReconcileSaleTotals_RefusesInactiveVariant(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, nil, func(m *testutil.MockEntityRepository) {
		m.Seed("Product", map[string]any{"id": "prod-v", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Shirt", "price": 10.0})
		m.Seed("ProductVariant", map[string]any{
			"id": "var-old", "tenant_id": "tenant-test", "company_id": "company-test", "product_id": "prod-v",
			"name": "Discontinued", "price": 10.0, "is_active": false,
		})
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
	if _, err := svc.reconcileSaleTotals(ctx, repo, reconcileParams([]reconcileLine{{product: "prod-v", variant: "var-old", qty: 1}}, 0, 0, nil)); err == nil {
		t.Fatal("an inactive variant was sold")
	}
}
