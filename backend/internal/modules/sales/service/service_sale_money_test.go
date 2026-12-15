package service

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// companyPricing sets the fixture company's currency and tax-inclusive setting.
func companyPricing(currency string, inclusive bool) func(*testutil.MockEntityRepository) {
	return func(mock *testutil.MockEntityRepository) {
		mock.Seed("Company", map[string]any{
			"id": "company-test", "tenant_id": "tenant-test", "name": "Test company",
			"currency": currency, "prices_include_tax": inclusive,
		})
		mock.Seed("Product", map[string]any{"id": "prod-r", "tenant_id": "tenant-test", "company_id": "company-test", "name": "R", "price": 0.15})
		mock.Seed("Product", map[string]any{"id": "prod-k", "tenant_id": "tenant-test", "company_id": "company-test", "name": "K", "price": 1.234})
		mock.Seed("Product", map[string]any{"id": "prod-y", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Y", "price": 1000.0})
	}
}

func moneySaleParams(lines map[string]float64, order []string, subtotal, discount, tax, total float64) saleParams {
	prices := map[string]float64{"prod-a": 100, "prod-r": 0.15, "prod-k": 1.234, "prod-y": 1000}
	var items []types.ProcessSaleItem
	for _, id := range order {
		items = append(items, types.ProcessSaleItem{ProductID: id, Quantity: lines[id], UnitPrice: decimal.NewFromFloat(prices[id])})
	}
	p := reconcileParams(nil, discount, tax, nil)
	p.Items = items
	p.Subtotal, p.Total = decimal.NewFromFloat(subtotal), decimal.NewFromFloat(total)
	return p
}

// Every line's tax is rounded on its own and the sale tax is their sum, as
// the POS computes it: three 0.15 lines at 10% pay 0.02 each (0.06), not
// 0.05 on the rounded-once sum. The terminal's total agrees exactly.
func TestReconcileSaleTotals_TaxRoundedPerLine(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, []float64{10}, companyPricing("USD", false))
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
	p := reconcileParams(nil, 0, 0, nil)
	for range 3 {
		p.Items = append(p.Items, types.ProcessSaleItem{ProductID: "prod-r", Quantity: 1, UnitPrice: decimal.NewFromFloat(0.15)})
	}
	p.Subtotal, p.Tax, p.Total = decimal.NewFromFloat(0.45), decimal.NewFromFloat(0.06), decimal.NewFromFloat(0.51)
	out, err := svc.reconcileSaleTotals(ctx, repo, p)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Tax.Equal(decimal.NewFromFloat(0.06)) {
		t.Fatalf("tax %v, want 0.06", out.Tax)
	}
	for _, it := range out.SaleItems {
		if it.TaxTotal != 0.02 {
			t.Fatalf("line tax %v, want 0.02", it.TaxTotal)
		}
	}
	p.Total = decimal.NewFromFloat(0.50)
	if _, err := svc.reconcileSaleTotals(ctx, repo, p); err == nil {
		t.Fatal("a total taxed once on the sum must be rejected")
	}
}

// With tax-inclusive prices the shelf price is what the customer pays: the
// tax is backed out of each line, the total is the subtotal less discounts,
// and the stored line total is before tax.
func TestReconcileSaleTotals_PricesIncludeTax(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, []float64{10}, companyPricing("USD", true))
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
	p := moneySaleParams(map[string]float64{"prod-a": 1}, []string{"prod-a"}, 100, 0, 9.09, 100)
	out, err := svc.reconcileSaleTotals(ctx, repo, p)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Total.Equal(decimal.NewFromInt(100)) || !out.Tax.Equal(decimal.NewFromFloat(9.09)) {
		t.Fatalf("total %v tax %v, want 100 / 9.09", out.Total, out.Tax)
	}
	if it := out.SaleItems[0]; it.LineTotal != 90.91 || it.TaxTotal != 9.09 {
		t.Fatalf("line total %v tax %v, want 90.91 / 9.09", it.LineTotal, it.TaxTotal)
	}
	if got := out.Items[0].UnitPrice; !got.Equal(decimal.NewFromFloat(90.91)) {
		t.Fatalf("refundable unit price %v, want the pre-tax 90.91", got)
	}

	// A cart discount comes off the tax-inclusive price; the tax is backed
	// out of what is left.
	p = moneySaleParams(map[string]float64{"prod-a": 1}, []string{"prod-a"}, 100, 20, 7.27, 80)
	if out, err = svc.reconcileSaleTotals(ctx, repo, p); err != nil {
		t.Fatal(err)
	}
	if !out.Total.Equal(decimal.NewFromInt(80)) || !out.Tax.Equal(decimal.NewFromFloat(7.27)) {
		t.Fatalf("discounted: total %v tax %v, want 80 / 7.27", out.Total, out.Tax)
	}

	// A terminal that adds the tax on top charged a different amount.
	p = moneySaleParams(map[string]float64{"prod-a": 1}, []string{"prod-a"}, 100, 0, 10, 110)
	if _, err := svc.reconcileSaleTotals(ctx, repo, p); err == nil {
		t.Fatal("a tax-exclusive total must be rejected when prices include tax")
	}
}

// Amounts round to the company currency's minor units: thousandths for KWD,
// whole yen for JPY.
func TestReconcileSaleTotals_CurrencyMinorUnits(t *testing.T) {
	t.Run("KWD", func(t *testing.T) {
		svc, ctx, repo := reconcileFixture(t, []float64{5}, companyPricing("KWD", false))
		ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
		// 3 × 1.234 = 3.702; 5% = 0.1851 → 0.185; total 3.887.
		p := moneySaleParams(map[string]float64{"prod-k": 3}, []string{"prod-k"}, 3.702, 0, 0.185, 3.887)
		out, err := svc.reconcileSaleTotals(ctx, repo, p)
		if err != nil {
			t.Fatal(err)
		}
		if out.Currency != "KWD" || !out.Tax.Equal(decimal.NewFromFloat(0.185)) || !out.Total.Equal(decimal.NewFromFloat(3.887)) {
			t.Fatalf("currency %s tax %v total %v, want KWD 0.185 / 3.887", out.Currency, out.Tax, out.Total)
		}
		p.Total = decimal.NewFromFloat(3.89)
		if _, err := svc.reconcileSaleTotals(ctx, repo, p); err == nil {
			t.Fatal("a total rounded to cents must be rejected in KWD")
		}
	})
	t.Run("JPY", func(t *testing.T) {
		svc, ctx, repo := reconcileFixture(t, []float64{10}, companyPricing("JPY", false))
		ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
		// 1000 less 333 = 667; 10% = 66.7 → 67; total 734.
		p := moneySaleParams(map[string]float64{"prod-y": 1}, []string{"prod-y"}, 1000, 333, 67, 734)
		out, err := svc.reconcileSaleTotals(ctx, repo, p)
		if err != nil {
			t.Fatal(err)
		}
		if !out.Tax.Equal(decimal.NewFromInt(67)) || !out.Total.Equal(decimal.NewFromInt(734)) {
			t.Fatalf("tax %v total %v, want 67 / 734", out.Tax, out.Total)
		}
	})
}

// Tenders cover the amount due exactly, in the currency's minor units: a
// shortfall of one minor unit is refused, never absorbed.
func TestResolveSaleTenders_ExactCoverage(t *testing.T) {
	t.Parallel()
	refused := []saleParams{
		{Total: decf(10), PaymentMethod: "cash", AmountReceived: decf(9.99)},
		{Total: decf(10), PaymentMethod: "split", PaymentDetails: []byte(`{"split_payments":[{"method":"cash","amount":5},{"method":"card","amount":4.99}]}`)},
		{Total: decf(1.235), Currency: "KWD", PaymentMethod: "cash", AmountReceived: decf(1.234)},
	}
	for i, p := range refused {
		if _, err := resolveSaleTenders(p, 0.01); err == nil {
			t.Errorf("case %d: a shortfall of one minor unit was accepted", i)
		}
	}

	got, err := resolveSaleTenders(saleParams{Total: decf(1.235), Currency: "KWD", PaymentMethod: "cash", AmountReceived: decf(2)}, 0.01)
	if err != nil {
		t.Fatal(err)
	}
	if !got.ChangeGiven.Equal(decf(0.765)) || !got.CashNet.Equal(decf(1.235)) {
		t.Fatalf("KWD change %v cash %v, want 0.765 / 1.235", got.ChangeGiven, got.CashNet)
	}
	got, err = resolveSaleTenders(saleParams{Total: decf(734), Currency: "JPY", PaymentMethod: "cash", AmountReceived: decf(1000)}, 0.01)
	if err != nil {
		t.Fatal(err)
	}
	if !got.ChangeGiven.Equal(decf(266)) {
		t.Fatalf("JPY change %v, want 266", got.ChangeGiven)
	}
}

// The sale journal is booked in the sale currency's minor units.
func TestSaleJournalLines_CurrencyMinorUnits(t *testing.T) {
	t.Parallel()
	p := saleParams{
		InvoiceNumber: "INV-1", Currency: "KWD", Tax: decf(0.185), Total: decf(3.887),
		Tenders: []sale.Tender{{Method: "cash", Amount: decf(3.887)}},
	}
	lines := saleJournalLines(p, []saleCOGSLine{{ProductID: "p", Quantity: 3, UnitCost: 0.3333}})
	var debit, credit int64
	for _, l := range lines {
		if 10*money.ToMinor(l.Debit, 3) != money.ToMinor(l.Debit, 4) || 10*money.ToMinor(l.Credit, 3) != money.ToMinor(l.Credit, 4) {
			t.Fatalf("line %+v is not in whole fils", l)
		}
		debit += money.ToMinor(l.Debit, 3)
		credit += money.ToMinor(l.Credit, 3)
	}
	if debit != credit || debit != 4887 {
		t.Fatalf("debit %v credit %v, want balanced 4.887 (sale 3.887 + cost 1.000)", debit, credit)
	}
	for _, l := range lines {
		if l.AccountID == saleAcctRevenue && l.Credit != 3.702 {
			t.Fatalf("revenue %v, want 3.702", l.Credit)
		}
	}
}

// A cart rung up before a price change arrives with the old subtotal: the
// refusal names its reason, so the till reprices the cart and tells the
// cashier in plain words instead of printing the two figures.
func TestReconcileSaleTotals_StalePriceRefusalNamesItsReason(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, []float64{10}, companyPricing("USD", false))
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "u", Role: "admin"})
	p := reconcileParams(nil, 0, 0, nil)
	// The till still has prod-y at 900; the catalog says 1000.
	p.Items = []types.ProcessSaleItem{{ProductID: "prod-y", Quantity: 1, UnitPrice: decimal.NewFromFloat(900)}}
	p.Subtotal, p.Tax, p.Total = decimal.NewFromFloat(900), decimal.NewFromFloat(90), decimal.NewFromFloat(990)

	_, err := svc.reconcileSaleTotals(ctx, repo, p)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || apperr.HTTPStatus(err) != 422 {
		t.Fatalf("err = %v, want a 422 refusal", err)
	}
	details, _ := appErr.Details.(map[string]any)
	if details["reason"] != "catalog_price_changed" {
		t.Fatalf("refusal details = %v, want reason catalog_price_changed", appErr.Details)
	}
}
