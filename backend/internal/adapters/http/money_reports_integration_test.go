//go:build integration

package http_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	reportstypes "github.com/LinearBits/linear-erp/internal/modules/reports/types"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// reports is the reports service over the fixture's books.
func (f *tradeFixture) reports() reportsservice.ReportService {
	books := f.deps
	books.Registry = pluginkit.NewServiceRegistry()
	books.Registry.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	books.Registry.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(f.finance, finrepo.NewRepository(f.db.(*pgxpool.Pool)), f.port, nil))
	return reportsservice.NewService(books)
}

// Goods sold in every way the company sells them (packs, bundles, delivered
// before the bill or with it, on a schedule), part of it credited, voided and
// paid with tax withheld: every report that shows a figure shows the same one.
func TestReportsAgreeOnGoodsSoldInEveryWay(t *testing.T) {
	f := newTradeFixture(t, "Agree")
	reports := f.reports()
	receivables := financemodule.NewFinanceReceivablesPort(f.finance)
	f.setting("default_warehouse_id", `"`+f.warehouse+`"`)
	depot := f.create("Warehouse", m{"name": "Depot", "code": "DEPOT", "is_active": true})
	for code, warehouse := range map[string]string{"MAIN": f.warehouse, "DEPOT": depot} {
		center := f.create("CostCenter", m{"code": code, "name": code, "kind": "branch", "status": "active"})
		_, err := f.db.Exec(f.ctx, `INSERT INTO cost_center_defaults (tenant_id, company_id, source_type, source_id, cost_center_id) VALUES ($1, $2, 'warehouse', $3, $4)`, f.tenantID, f.companyID, warehouse, center)
		f.must("default", err)
	}
	cola := f.product("cola", 0.3333, 0, m{"packaging": m{"additional_packages": []any{m{"package_name": "Case", "units_per_package": 7, "package_price": 10}}}})
	tea, mug := f.product("tea", 2.17, 0, nil), f.product("mug", 3.41, 0, nil)
	for _, product := range []string{cola, tea, mug} {
		f.receive(product, f.warehouse, 60, 1.1111)
		f.receive(product, depot, 60, 2.3457)
	}
	f.create("TaxRule", m{"tax_zone_id": "flow-tax-zone-" + f.companyID, "name": "VAT", "rate": 14, "priority": 1})
	documents := finrepo.NewDocumentsPort(f.db.(*pgxpool.Pool))
	box := f.create("Product", m{"name": "Box", "sku": "BOX", "product_type": "bundle", "track_inventory": false})
	f.madeOf(box, map[string]float64{tea: 2, mug: 1})

	stock := func() float64 {
		t.Helper()
		value, err := f.inventory.CalculateInventoryValuation(f.scope, inventorytypes.CalculateInventoryValuationRequest{TenantID: f.tenantID, CompanyID: f.companyID})
		f.must("value the stock", err)
		return value.TotalValuation
	}
	received := stock()
	check := func(step string) {
		t.Helper()
		all := reportstypes.ReportRequest{TenantID: f.tenantID, CompanyID: f.companyID}
		books := f.byAccount(step)
		require.InDelta(t, 0, func() (sum float64) {
			for _, v := range books {
				sum += v
			}
			return sum
		}(), 1e-6, step)
		cogs, err := f.inventory.GetCOGSReport(f.scope, inventorytypes.GetCOGSReportRequest{})
		f.must(step, err)
		require.InDelta(t, books["5000"], cogs.TotalCOGS, 0.03, "%s: cost of goods sold", step)
		require.InDelta(t, received+books["1200"], stock(), 0.03, "%s: stock on hand", step)
		whole, err := reports.GetProfitLoss(f.scope, all)
		f.must(step, err)
		split, err := reports.GetProfitLossByCostCenter(f.scope, all)
		f.must(step, err)
		require.Equal(t, whole.NetProfit, split.Total.NetProfit, step)
		sum := split.Unassigned.NetProfit
		for _, column := range split.Columns {
			sum += column.Statement.NetProfit
		}
		require.InDelta(t, whole.NetProfit, sum, 1e-6, step)
		require.InDelta(t, 0, split.Unassigned.NetProfit, 1e-9, "%s: every sale left a warehouse of a branch", step)
		aging, err := reports.GetARAgingReport(f.scope, all)
		f.must(step, err)
		require.InDelta(t, books["1100"], aging.TotalOutstanding, 1e-6, "%s: receivables", step)
		tax, err := reports.GetTaxSummary(f.scope, all)
		f.must(step, err)
		require.InDelta(t, -books["2200"], tax.OutputTaxCollected, 1e-6, "%s: tax on sales", step)
		require.InDelta(t, tax.OutputTaxCollected, tax.InvoiceTaxCollected-tax.CreditNoteTax+tax.DepositTax+tax.OtherOutputTax, 1e-6, step)
		require.InDelta(t, 0, tax.OtherOutputTax, 1e-6, "%s: every tax line has its document", step)
		open, err := documents.OpenSalesInvoices(f.scope, f.tenantID, f.companyID, nil)
		f.must(step, err)
		require.InDelta(t, books["1100"], open.Amount, 1e-6, "%s: open invoices", step)
		statement, err := receivables.CustomerStatement(f.scope, f.customer, "", "")
		f.must(step, err)
		require.InDelta(t, books["1100"], statement.ClosingBalance, 1e-6, "%s: statement", step)
	}

	packed := f.order(true, m{"discount_amount": 1}, m{"product_id": cola, "unit_of_measure": "case", "pack_quantity": 6})
	f.run("send some", "createSalesDelivery", m{"sales_order_id": packed, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 10}}})
	check("delivered, not billed")
	first := f.run("bill some", "invoiceSalesOrder", m{"sales_order_id": packed, "lines": []any{m{"line": 0, "quantity": 17}}})
	check("billed")

	boxes := f.order(true, m{"warehouse_id": depot}, orderLine(box, 9, 13.33))
	f.run("send boxes", "createSalesDelivery", m{"sales_order_id": boxes, "warehouse_id": depot, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 4}}})
	second := f.run("bill boxes", "invoiceSalesOrder", m{"sales_order_id": boxes, "warehouse_id": depot})
	require.Positive(t, -f.byAccount("tax")["2200"])
	check("boxes billed")
	noted := f.run("credit boxes", "issueCreditNote", m{"invoice_id": second["invoice_id"], "reason": "came back", "lines": []any{m{"line": 0, "quantity": 5, "restock": true}}})
	check("boxes credited")

	kind, err := f.finance.WithholdingTypes().Create(f.scope, m{"code": "WHT", "name": "Services", "applies_to": "customer", "rate": 3, "is_active": true})
	f.must("withholding type", err)
	paid, err := f.finance.Payments().Create(f.scope, m{
		"payment_type": "receipt", "payment_method": "bank_transfer", "amount": 11.11, "customer_id": f.customer,
		"reference_type": "invoice", "reference_id": first["invoice_id"], "withholding_type_id": kind["id"],
	})
	f.must("pay", err)
	check("paid in part with tax withheld")

	clock := &pluginkit.FixedClock{Fixed: time.Now().UTC()}
	deps := f.deps
	deps.Clock = clock
	recurring := salesservice.NewRecurringInvoices(deps)
	schedule, err := recurring.CRUD().Create(f.scope, m{
		"name": "Boxes", "customer_id": f.customer, "frequency": "weekly", "next_date": time.Now().UTC().Format(time.DateOnly), "warehouse_id": depot,
		"items": []any{orderLine(box, 2, 13.33), m{"product_id": cola, "quantity": 7, "unit_price": 10.0 / 7, "unit_of_measure": "Case", "units_per_pack": 7, "pack_quantity": 1, "pack_price": 10}},
	})
	f.must("schedule", err)
	run := func() (status, problem string, made int) {
		t.Helper()
		f.must("run", recurring.MakeDueInvoices(f.ctx, f.db, func(_ context.Context, tenantID, _ string) bool { return tenantID == f.tenantID }))
		row := f.row(salestypes.EntityRecurringInvoice, conv.AsString(schedule["id"]))
		f.must("made", f.db.QueryRow(f.ctx, `SELECT count(*) FROM recurring_invoice_runs WHERE recurring_invoice_id = $1`, schedule["id"]).Scan(&made))
		return conv.AsString(row["status"]), conv.AsString(row["problem"]), made
	}
	status, problem, made := run()
	require.Equal(t, []any{"active", "", 1}, []any{status, problem, made})
	check("billed on a schedule")

	_, err = f.finance.VoidPaymentAccounting(f.scope, financetypes.VoidPaymentAccountingRequest{PaymentID: conv.AsString(paid["id"]), Reason: "bounced"})
	f.must("void the receipt", err)
	check("receipt voided")
	f.voidInvoice(noted["credit_note_id"])
	check("credit note voided")
	f.voidInvoice(second["invoice_id"])
	check("boxes voided")
	f.voidInvoice(first["invoice_id"])
	check("all but the schedule voided")
}

// An invoice is overdue from the day after it is due, on the shop's landing
// page as on the collections worklist.
func TestInvoiceDueTodayIsNotOverdueAnywhere(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	documents := finrepo.NewDocumentsPort(b.db)
	zone, err := time.LoadLocation("Pacific/Honolulu")
	b.must("zone", err)
	today := time.Now().In(zone)
	b.exec(b.ctx, `UPDATE companies SET timezone = 'Pacific/Honolulu' WHERE id = $1`, b.companyID)
	customer := b.create("Customer", m{"full_name": "Prompt"})
	midnight := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, zone)
	for due, overdue := range map[any]int64{
		today.Format(time.DateOnly): 0, today.AddDate(0, 0, -1).Format(time.DateOnly): 1,
		midnight.UTC().Format(time.RFC3339): 0, midnight.Add(-time.Second).UTC().Format(time.RFC3339): 1,
	} {
		id := b.issue(today.AddDate(0, 0, -5).Format(time.DateOnly), 100, m{"invoice_type": "sales", "customer_id": customer, "due_at": due})
		open, err := documents.OpenSalesInvoices(b.ctx, b.tenantID, b.companyID, plugincaps.RowScope{"id": id})
		b.must("open invoices", err)
		require.Equal(t, []int64{1, overdue}, []int64{open.Count, open.Overdue}, "due %s", due)
	}
}
