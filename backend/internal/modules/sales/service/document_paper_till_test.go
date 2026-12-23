package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// tillInvoice is the invoice row a sale of lines leaves, as createSaleInvoice
// stores it: every discount is already in the lines, and in the sale's own.
func tillInvoice(t *testing.T, include bool, lines []reconcileLine, discount, tax, total float64) *paper {
	t.Helper()
	svc, ctx, repo := reconcileFixture(t, []float64{10}, func(mock *testutil.MockEntityRepository) {
		mock.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "name": "Shop", "currency": "USD", "prices_include_tax": include})
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
	p := reconcileParams(lines, discount, tax, nil)
	p.Total = decimal.NewFromFloat(total)
	sale, err := svc.reconcileSaleTotals(ctx, repo, p)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(sale.Items)
	if err != nil {
		t.Fatal(err)
	}
	var items []any
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatal(err)
	}
	row := map[string]any{
		"tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "sales", "status": "paid", "currency": "USD", "items": items,
		"subtotal": sale.Subtotal.InexactFloat64(), "discount": sale.Discount.InexactFloat64(), "tax": sale.Tax.InexactFloat64(), "total": sale.Total.InexactFloat64(),
	}
	drawn, err := svc.paperOf(ctx, paperKinds["invoice"], row)
	if err != nil {
		t.Fatal(err)
	}
	return drawn
}

func paperRows(p *paper) string {
	var rows []string
	for _, r := range p.Lines.Rows {
		var cells []string
		for _, c := range r.Cells {
			cells = append(cells, c.Text)
		}
		rows = append(rows, strings.Join(cells, "|"))
	}
	return strings.Join(rows, "; ")
}

// A till line holds what was paid after every discount. The invoice lists it at
// the price asked, so that each line and the sums under them add up.
func TestDiscountedTillInvoicePaperAddsUp(t *testing.T) {
	p := tillInvoice(t, false, []reconcileLine{{product: "prod-a", qty: 2}, {product: "prod-zero", qty: 1}}, 50, 16, 216)
	if got, want := paperRows(p), "A|2|USD 100.00|USD 200.00; Zero|1|USD 50.00|USD 50.00"; got != want {
		t.Errorf("lines = %s, want %s", got, want)
	}
	if got, want := totalsText(p.Totals), "Subtotal=USD 250.00; Discount=-USD 50.00; Tax 10%=USD 16.00; Total=USD 216.00"; got != want {
		t.Errorf("totals = %s, want %s", got, want)
	}

	p = tillInvoice(t, true, []reconcileLine{{product: "prod-a", qty: 1}}, 45, 5, 55)
	if got, want := paperRows(p), "A|1|USD 100.00|USD 95.00"; got != want {
		t.Errorf("with tax in the price, lines = %s, want %s", got, want)
	}
	if got, want := totalsText(p.Totals), "Subtotal=USD 95.00; Discount=-USD 45.00; Tax 10%=USD 5.00; Total=USD 55.00"; got != want {
		t.Errorf("with tax in the price, totals = %s, want %s", got, want)
	}
}
