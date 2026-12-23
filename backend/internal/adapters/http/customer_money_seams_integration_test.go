//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	reportstypes "github.com/LinearBits/linear-erp/internal/modules/reports/types"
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
