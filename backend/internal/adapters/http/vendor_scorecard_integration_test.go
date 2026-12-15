//go:build integration

package http_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestVendorScorecards scores suppliers from purchase orders, goods receipts
// stored the way receiving stores them and bills stored the way finance
// stores them.
func TestVendorScorecards(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Scorecard Tenant", "Scorecard Co")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, otherTenant, otherCompany, "Other Tenant", "Other Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"invoices", "goods_receipts", "purchase_order_items", "purchase_orders", "vendors"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = ANY($1)`, []string{tenantID, otherTenant})
		}
		for _, company := range []string{companyID, otherCompany} {
			_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, company)
		}
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = ANY($1)`, []string{tenantID, otherTenant})
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	noon := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	ago := func(days int) time.Time { return noon.AddDate(0, 0, -days) }

	vendor := func(tenantOf, company, name, code string) string {
		id := uuid.NewString()
		exec(`INSERT INTO vendors (id, tenant_id, company_id, name, vendor_code, status, currency) VALUES ($1, $2, $3, $4, $5, 'active', 'USD')`,
			id, tenantOf, company, name, code)
		return id
	}
	// One order line of quantity at price; returns the order and its line.
	order := func(tenantOf, company, supplier, status string, issued, expected time.Time, quantity, price, rate float64) (string, string) {
		id, line := uuid.NewString(), uuid.NewString()
		exec(`INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, status, currency, total, exchange_rate, issued_at, expected_at, created_at)
			VALUES ($1, $2, $3, $4, $5, 'USD', $6::numeric, $7::numeric, $8, $9, $8)`,
			id, tenantOf, company, supplier, status, quantity*price, rate, issued, expected)
		exec(`INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, description, quantity, unit_price)
			VALUES ($1, $2, $3, $4, 'Goods', $5::numeric, $6::numeric)`, line, tenantOf, company, id, quantity, price)
		return id, line
	}
	receive := func(tenantOf, company, supplier, orderID, line, status string, at time.Time, quantity, cost float64, inspected *bool, discrepancy bool) string {
		id := uuid.NewString()
		exec(`INSERT INTO goods_receipts (id, tenant_id, company_id, supplier_id, purchase_order_id, receipt_number, status, currency,
				received_at, receipt_date, quality_check_passed, discrepancy_noted, items)
			VALUES ($1, $2, $3, $4, $5, 'GRN-' || left($1, 6), $6, 'USD', $7, $7, $8, $9,
				jsonb_build_array(jsonb_build_object('po_line_id', $10::text, 'product_id', 'prod-1', 'product_name', 'Goods',
					'warehouse_id', 'w', 'quantity', $11::numeric, 'unit_cost', $12::numeric)))`,
			id, tenantOf, company, supplier, orderID, status, at, inspected, discrepancy, line, quantity, cost)
		return id
	}
	bill := func(supplier, receiptID, status string, quantity, price float64) {
		exec(`INSERT INTO invoices (id, tenant_id, company_id, supplier_id, supplier_name, invoice_type, status, invoice_number, currency,
				total, subtotal, tax, discount, amount_paid, balance_due, payment_status, invoice_date, issued_at, goods_receipt_id, items)
			VALUES ($1, $2, $3, $4, 'Supplier', 'purchase', $5, CASE WHEN $5 = 'draft' THEN NULL ELSE 'BILL-' || left($1, 8) END, 'USD',
				$6::numeric, $6::numeric, 0, 0, 0, $6::numeric, 'unpaid', now(), CASE WHEN $5 = 'draft' THEN NULL ELSE now() END, $7,
				jsonb_build_array(jsonb_build_object('product_id', 'prod-1', 'product_name', 'Goods', 'quantity', $8::numeric, 'unit_price', $9::numeric)))`,
			uuid.NewString(), tenantID, companyID, supplier, status, quantity*price, receiptID, quantity, price)
	}
	passed, failed := true, false

	// Reliable: two orders, each received in full before the promised day,
	// inspected and billed at the ordered price.
	reliable := vendor(tenantID, companyID, "Reliable Mills", "V-REL")
	for _, promised := range []int{60, 30} {
		po, line := order(tenantID, companyID, reliable, "received", ago(promised+20), ago(promised), 100, 10, 1)
		grn := receive(tenantID, companyID, reliable, po, line, "received", ago(promised+2), 100, 10, &passed, false)
		bill(reliable, grn, "sent", 100, 10)
	}
	// Slipping: half came on the day, a quarter a week late, the rest never;
	// the late delivery failed inspection and was billed 8% over the order.
	slipping := vendor(tenantID, companyID, "Slipping Supply", "V-SLP")
	po, line := order(tenantID, companyID, slipping, "partially_received", ago(70), ago(40), 200, 5, 2)
	receive(tenantID, companyID, slipping, po, line, "received", ago(40), 100, 5, nil, false)
	lateGRN := receive(tenantID, companyID, slipping, po, line, "received", ago(33), 50, 5, &failed, true)
	bill(slipping, lateGRN, "sent", 50, 5.4)
	// The draft receiving leaves at the order's own price says nothing about
	// what the supplier charged.
	bill(slipping, lateGRN, "draft", 50, 5)
	// A draft receipt is goods nobody took into stock: it delivers nothing.
	receive(tenantID, companyID, slipping, po, line, "draft", ago(39), 50, 5, nil, false)
	// A cancelled bill charges nothing.
	bill(slipping, lateGRN, "cancelled", 50, 9)
	// Not yet sent to the supplier: not their order to deliver.
	order(tenantID, companyID, slipping, "approved", ago(20), ago(5), 999, 1, 1)
	// Another workspace's supplier.
	stranger := vendor(otherTenant, otherCompany, "Stranger Ltd", "V-STR")
	order(otherTenant, otherCompany, stranger, "sent", ago(50), ago(20), 10, 10, 1)

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	registerIntegrationCorePorts(deps)
	reports := reportsservice.NewService(deps)
	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-buyer", Role: "tenant_admin"})

	got, err := reports.GetVendorScorecards(actx, reportsservice.VendorScorecardRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Days != 180 || len(got.Suppliers) != 2 || got.Truncated {
		t.Fatalf("scorecards = %+v, want this workspace's two suppliers over 180 days", got)
	}
	// Worst first.
	slip, rel := got.Suppliers[0], got.Suppliers[1]
	if slip.SupplierID != slipping || slip.Name != "Slipping Supply" || slip.Code != "V-SLP" || slip.Status != "active" {
		t.Fatalf("first = %+v, want the slipping supplier", slip)
	}
	value := func(v *float64) float64 {
		if v == nil {
			return -1
		}
		return *v
	}
	// 100 of 200 by the promised day, 150 at all; the 50 late came a week late.
	if value(slip.OnTimeRate) != 50 || value(slip.InFullRate) != 75 || value(slip.LateDays) != 7 ||
		slip.OrdersDue != 1 || slip.Orders != 1 || slip.OverdueOrders != 1 || slip.OverdueQuantity != 50 {
		t.Errorf("slipping delivery = %+v", slip.VendorScore)
	}
	// 200 at 5 in a currency worth two of the company's.
	if slip.Spend != 2000 {
		t.Errorf("slipping spend = %v, want the order's total in the company currency", slip.Spend)
	}
	// One billed line, charged over the order; one of two receipts had a problem.
	if value(slip.PriceRate) != 0 || slip.BilledLines != 1 || value(slip.QualityRate) != 50 || slip.Receipts != 2 {
		t.Errorf("slipping price and quality = %+v", slip.VendorScore)
	}
	// (50×40 + 75×25 + 0×20 + 50×15) / 100.
	if value(slip.Score) != 46.3 || slip.Grade != reportsservice.GradeD || !slip.Thin {
		t.Errorf("slipping score = %v %s (thin %t), want 46.3 D on one order", value(slip.Score), slip.Grade, slip.Thin)
	}

	if rel.SupplierID != reliable || value(rel.OnTimeRate) != 100 || value(rel.InFullRate) != 100 || rel.LateDays != nil ||
		value(rel.PriceRate) != 100 || rel.BilledLines != 2 || value(rel.QualityRate) != 100 || value(rel.LeadTimeDays) != 18 {
		t.Errorf("reliable = %+v", rel.VendorScore)
	}
	if value(rel.Score) != 100 || rel.Grade != reportsservice.GradeA || rel.Spend != 2000 || rel.OrdersDue != 2 {
		t.Errorf("reliable score = %+v", rel.VendorScore)
	}
	if got.Summary.Suppliers != 2 || got.Summary.Scored != 2 || got.Summary.Spend != 4000 || got.Summary.OverdueOrders != 1 ||
		got.Summary.Grades[reportsservice.GradeA] != 1 || got.Summary.Grades[reportsservice.GradeD] != 1 {
		t.Errorf("summary = %+v", got.Summary)
	}

	// A shorter window: one of the reliable supplier's orders was promised
	// inside it. The slipping supplier's order was promised before it, so
	// its delivery is not measured, but the late receipt that came inside
	// the window still counts: late, failed at inspection, billed over.
	short, err := reports.GetVendorScorecards(actx, reportsservice.VendorScorecardRequest{Days: 35})
	if err != nil {
		t.Fatal(err)
	}
	if len(short.Suppliers) != 2 || short.Truncated {
		t.Fatalf("35 days = %+v", short)
	}
	late, kept := short.Suppliers[0], short.Suppliers[1]
	if kept.SupplierID != reliable || kept.OrdersDue != 1 || value(kept.Score) != 100 {
		t.Errorf("reliable over 35 days = %+v", kept.VendorScore)
	}
	if late.SupplierID != slipping || late.OrdersDue != 0 || late.OnTimeRate != nil || late.Receipts != 1 ||
		value(late.LateDays) != 7 || value(late.QualityRate) != 0 || value(late.PriceRate) != 0 || value(late.Score) != 0 {
		t.Errorf("slipping over 35 days = %+v", late.VendorScore)
	}
	// The limit cuts the list, not the summary.
	one, err := reports.GetVendorScorecards(actx, reportsservice.VendorScorecardRequest{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !one.Truncated || len(one.Suppliers) != 1 || one.Suppliers[0].SupplierID != slipping || one.Summary.Suppliers != 2 {
		t.Fatalf("limit 1 = %+v", one)
	}
	for _, days := range []int{29, 731} {
		if _, err := reports.GetVendorScorecards(actx, reportsservice.VendorScorecardRequest{Days: days}); err == nil {
			t.Errorf("days %d was accepted", days)
		}
	}
	other := tenant.WithScope(ctx, tenant.Scope{TenantID: otherTenant, CompanyID: otherCompany, UserID: "it-other", Role: "tenant_admin"})
	theirs, err := reports.GetVendorScorecards(other, reportsservice.VendorScorecardRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(theirs.Suppliers) != 1 || theirs.Suppliers[0].SupplierID != stranger {
		t.Fatalf("the other workspace sees %+v", theirs.Suppliers)
	}
}
