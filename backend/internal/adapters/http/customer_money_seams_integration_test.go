//go:build integration

package http_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	reportstypes "github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/taxsettings"
)

// vat charges the fixture's customers a rate; it returns the rule.
func (f *tradeFixture) vat(rate float64) string {
	f.t.Helper()
	id := uuid.NewString()
	zone := f.text(`SELECT id FROM tax_zones WHERE company_id = $1 AND is_default`, f.companyID)
	f.exec(`INSERT INTO tax_rules (id, tenant_id, company_id, tax_zone_id, name, rate, priority, is_compound) VALUES ($1, $2, $3, $4, 'VAT', $5, 1, false)`,
		id, f.tenantID, f.companyID, zone, rate)
	return id
}

func (f *tradeFixture) taxOnDeposits() {
	f.t.Helper()
	f.create("SystemSetting", m{"category": taxsettings.Category, "setting_key": taxsettings.KeyTaxOnDeposits, "setting_value": "true"})
}

// wantVat checks the VAT return's sales side against the books.
func (f *tradeFixture) wantVat(step string, sales, tax float64) {
	f.t.Helper()
	summary, err := f.reports().GetTaxSummary(f.scope, reportstypes.ReportRequest{TenantID: f.tenantID, CompanyID: f.companyID})
	f.must(step, err)
	require.InDelta(f.t, tax, summary.OutputTaxCollected, 1e-9, "%s: tax", step)
	require.InDelta(f.t, -tax, f.byAccount(step)["2200"], 1e-9, "%s: tax on the books", step)
	require.InDelta(f.t, sales, summary.TaxableSales, 1e-9, "%s: taxable sales", step)
	require.Zero(f.t, summary.OtherOutputTax, "%s: tax from elsewhere", step)
}

// One refund gives back two taxed deposits and one from before the tax was
// charged: the VAT return takes each taxed one off once and the other not at all.
func TestVatReturnAfterARefundOfSeveralDeposits(t *testing.T) {
	f := newDepositFixture(t, "TwoTaxed")
	f.vat(10)
	crate := f.product("crate", 3, 40, nil)
	order := f.order(true, nil, orderLine(crate, 10, 10))
	f.take("not taxed", order, 11, nil)
	f.taxOnDeposits()
	f.take("first", order, 22, nil)
	f.take("second", order, 44, nil)
	f.wantVat("held", 60, 6)
	back := f.run("all back", "refundOrderDeposit", m{"sales_order_id": order, "amount": 77, "payment_method": "bank_transfer", "payment_account_id": f.bank, "idempotency_key": uuid.NewString()})
	f.wantVat("all back", 0, 0)
	f.void("the refund bounced", back["release"].(m)["refund_id"])
	f.wantVat("held again", 60, 6)
	f.run("bill it", "invoiceSalesOrder", m{"sales_order_id": order})
	f.wantVat("billed", 100, 10)
}

// The tax rate changes while goods that are already paid for are set aside. The
// invoice carries the new tax, so the goods stay until the rest is paid; after a
// lower rate what is over is still held, to give back.
func TestLayawayCollectedAfterTheRateChanged(t *testing.T) {
	f := newLayawayFixture(t, "RateChange")
	till := f.cashierTill
	rule := f.vat(10)
	order := f.setAside("set aside", m{"total": 110, "amount": 110})
	f.exec(`UPDATE tax_rules SET rate = 20 WHERE id = $1`, rule)
	till.refused("collect", "collectLayaway", f.atTill(order, nil), "they now come to USD 120.00. USD 10.00 is left to pay")
	till.refused("collect again", "collectLayaway", f.atTill(order, nil), "10.00 is left to pay")
	f.wantStock("still here", f.lamp, 8, 4)
	f.wantMoney("10 to pay", order, 110, 0, "partially_paid")
	till.take("the rest", order, 10, till.till(nil))
	out := till.run("collect", "collectLayaway", f.atTill(order, nil))
	status, paid, due := f.invoiceState(out["invoice_id"])
	require.Equal(t, []any{"paid", 120.0, 0.0}, []any{status, paid, due})
	f.wantMoney("collected", order, 0, 120, "paid")

	lower := f.setAside("another", m{"total": 120, "amount": 120})
	f.exec(`UPDATE tax_rules SET rate = 10 WHERE id = $1`, rule)
	out = till.run("collect", "collectLayaway", f.atTill(lower, nil))
	status, paid, due = f.invoiceState(out["invoice_id"])
	require.Equal(t, []any{"paid", 110.0, 0.0}, []any{status, paid, due})
	f.wantMoney("10 over", lower, 10, 110, "paid")
	f.run("10 back", "refundOrderDeposit", m{"sales_order_id": lower, "payment_method": "cash", "register_id": f.register, "session_id": f.session, "idempotency_key": uuid.NewString()})
	f.wantMoney("settled", lower, 0, 110, "paid")
	require.Equal(t, 230.0, f.drawer())
}

// An invoice that a deposit pays as it is issued earns the salesperson's
// commission like any paid invoice, and loses it when that money is taken back.
func TestCommissionOnAnInvoicePaidByItsDeposit(t *testing.T) {
	c := newCommissionFlow(t)
	f := withDeposits(c.tradeFixture)
	c.rule(m{"rate_percent": 10, "earn_on": "paid"})
	order := f.order(true, m{"sales_rep_id": c.seller}, orderLine(c.bolt, 10, 10))
	first := f.take("60", order, 60, nil)
	rest := f.take("40", order, 40, nil)
	invoice := conv.AsString(f.run("bill", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"])
	c.want("paid as issued", invoice, "invoice pending 10")
	f.void("void a deposit", rest["deposit"].(m)["id"])
	c.want("not paid any more", invoice, "invoice voided 10")
	f.voidInvoice(invoice)
	c.want("cancelled", invoice, "invoice voided 10")
	invoice = conv.AsString(f.run("bill again", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"])
	c.want("billed again, 60 paid", invoice)
	c.receipt(invoice, 40)
	c.want("the rest paid on the invoice", invoice, "invoice pending 10")
	f.void("void the first deposit", first["deposit"].(m)["id"])
	c.want("60 owed", invoice, "invoice voided 10")
}

func TestCommissionOnALayaway(t *testing.T) {
	c := newCommissionFlow(t)
	f := withLayaways(withDeposits(c.tradeFixture))
	c.rule(m{"rate_percent": 10, "earn_on": "paid"})
	order := f.setAside("set aside", m{"amount": 100})
	out := f.cashierTill.run("collect", "collectLayaway", f.atTill(order, nil))
	c.want("collected", conv.AsString(out["invoice_id"]), "invoice pending 10")
}

// An older invoice of the order is owed again once its cheque bounces, after the
// month was locked. The deposit held for the rest settles it today, and the next
// invoice is not held up by the locked month.
func TestDepositSettlesAnInvoiceOfALockedPeriod(t *testing.T) {
	f := newDepositFixture(t, "Locked")
	f.setting("order_invoice_status", `"draft"`)
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	crate := f.product("crate", 3, 40, nil)
	order := f.order(true, nil, orderLine(crate, 20, 10))
	older := conv.AsString(f.run("bill half", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 10}}})["invoice_id"])
	_, err := f.finance.Invoices().Update(f.scope, older, m{"invoice_date": day(-40), "status": "sent"})
	f.must("issue", err)
	cheque, err := f.finance.Payments().Create(f.scope, m{
		"payment_type": "receipt", "customer_id": f.customer, "reference_type": "invoice", "reference_id": older, "status": "completed",
		"amount": 100.0, "payment_method": "bank_transfer", "direction": "in", "paid_at": day(-39),
	})
	f.must("cheque", err)
	f.take("for the rest", order, 60, m{"paid_on": day(-20)})
	f.wantMoney("held", order, 60, 100, "partially_paid")
	f.exec(`INSERT INTO fiscal_periods (id, tenant_id, company_id, name, start_date, end_date, status) VALUES ($1, $2, $3, 'Autumn', $4, $5, 'locked')`,
		uuid.NewString(), f.tenantID, f.companyID, day(-60), day(-10))

	f.void("bounced", cheque["id"])
	rest := conv.AsString(f.run("bill the rest", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"])
	_, err = f.finance.Invoices().Update(f.scope, rest, m{"status": "sent"})
	f.must("issue the rest", err)
	_, paid, due := f.invoiceState(older)
	require.Equal(t, []any{60.0, 40.0}, []any{paid, due}, "the oldest first")
	f.wantMoney("used", order, 0, 60, "partially_paid")
	require.Equal(t, day(0), f.text(`SELECT used_on::text FROM deposit_uses WHERE tenant_id = $1`, f.tenantID))
}

// The goods of a sale are replaced: the credit note takes the commission back,
// and the invoice of the replacement earns it for the same salesperson.
func TestCommissionOnAReplacement(t *testing.T) {
	c := newCommissionFlow(t)
	f := withReturnRequests(c.tradeFixture, "Replaced")
	c.rule(m{"rate_percent": 10, "earn_on": "issued"})
	invoice := c.invoice(5, nil)
	c.want("sold", invoice, "invoice pending 5")
	id, items := f.approved(m{"invoice_id": invoice}, m{"line": 0, "quantity": 5})
	clerk := f.as(f.clerk)
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(5, "defective", "return_to_vendor", nil))}})
	closed := clerk.run("replace", "settleRmaRequest", m{"id": id, "outcome": "replacement"})["request"].(m)
	c.want("taken back", invoice, "invoice pending 5", "credit_clawback pending -5")
	order := closed["replacement_order_id"]
	_, err := f.sales.SalesOrders().Update(f.scope, conv.AsString(order), m{"status": "confirmed"})
	f.must("confirm the replacement", err)
	again := conv.AsString(f.run("bill the replacement", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"])
	c.want("replaced", again, "invoice pending 5")
}
