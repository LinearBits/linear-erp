package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// inclusivePOTax backs the tax out of a line when its price includes it.
type inclusivePOTax struct {
	stubPOTax
}

func (s inclusivePOTax) LineTaxes(_ context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	out := make([]plugincaps.LineTax, len(lines))
	for i, l := range lines {
		tax := l.Net * s.rate
		if l.PriceIncludesTax {
			tax = l.Net * s.rate / (1 + s.rate)
		}
		out[i] = plugincaps.LineTax{Tax: tax, Rate: s.rate * 100}
	}
	return out, nil
}

// With "supplier prices include tax" saved, a purchase order backs the VAT
// out of its lines: the total is what the lines ask.
func TestPurchaseOrderWithSupplierPricesIncludingTax(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	h := purchaseOrderHooks{port: crud.NewCRUDPort(repo), tax: inclusivePOTax{stubPOTax{rate: 0.14}}}
	po := map[string]any{"company_id": "c1", "currency": "EGP"}
	items := []map[string]any{{"product_id": "p1", "quantity": 1.0, "unit_price": 114.0}}

	inclusive, err := h.pricesIncludeTax(ctx, po)
	if err != nil || inclusive {
		t.Fatalf("default inclusive = %v (%v), want false", inclusive, err)
	}
	repo.Seed("SystemSetting", map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1", "category": "tax",
		"setting_key": "purchase_prices_include_tax", "setting_value": "true"})
	if inclusive, err = h.pricesIncludeTax(ctx, po); err != nil || !inclusive {
		t.Fatalf("saved inclusive = %v (%v), want true", inclusive, err)
	}
	tax, _, err := h.purchaseOrderTax(ctx, po, items, 2, inclusive)
	if err != nil || tax != 14 {
		t.Fatalf("tax = %v (%v), want 14", tax, err)
	}
	if sub, total := purchaseOrderTotals(po, items, 2, tax, inclusive); sub != 100 || total != 114 {
		t.Fatalf("subtotal/total = %v/%v, want 100/114", sub, total)
	}
}
