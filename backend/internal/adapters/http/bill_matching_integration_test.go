//go:build integration

package http_test

import (
	"context"
	"slices"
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

// TestBillMatching holds open supplier bills against goods receipts stored
// the way receiving stores them (lines as JSON on the receipt, each naming
// its purchase order line) and bills stored the way finance stores them.
func TestBillMatching(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Matching Tenant", "Matching Co")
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

	vendor, order, lineA, lineB := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	receipt, exactReceipt := uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO vendors (id, tenant_id, company_id, name, status, currency) VALUES ($1, $2, $3, 'Nile Paper Co.', 'active', 'USD')`, vendor, tenantID, companyID)
	exec(`INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, order_number, status, currency, total)
		VALUES ($1, $2, $3, $4, 'PO-0001', 'partially_received', 'USD', 1300)`, order, tenantID, companyID, vendor)
	exec(`INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, description, quantity, unit_price) VALUES
		($1, $3, $4, $5, 'Paper', 12, 100), ($2, $3, $4, $5, 'Ink', 5, 20)`, lineA, lineB, tenantID, companyID, order)
	fiveDaysAgo := time.Now().UTC().AddDate(0, 0, -5)
	// Lines as receiving writes them (receiving.receiptLine).
	exec(`INSERT INTO goods_receipts (id, tenant_id, company_id, supplier_id, purchase_order_id, po_number, receipt_number, status, currency, received_at, receipt_date, items)
		VALUES ($1, $2, $3, $4, $5, 'PO-0001', 'GRN-0001', 'received', 'USD', $6, $6, $7::jsonb)`,
		receipt, tenantID, companyID, vendor, order, fiveDaysAgo,
		`[{"po_line_id":"`+lineA+`","product_id":"prod-paper","product_name":"Paper","warehouse_id":"w","quantity":10,"unit_cost":100},
		  {"po_line_id":"`+lineB+`","product_id":"prod-ink","product_name":"Ink","warehouse_id":"w","quantity":5,"unit_cost":20}]`)
	exec(`INSERT INTO goods_receipts (id, tenant_id, company_id, supplier_id, receipt_number, status, currency, received_at, receipt_date, items)
		VALUES ($1, $2, $3, $4, 'GRN-0002', 'received', 'USD', $5, $5, $6::jsonb)`,
		exactReceipt, tenantID, companyID, vendor, fiveDaysAgo,
		`[{"product_id":"prod-toner","product_name":"Toner","warehouse_id":"w","quantity":2,"unit_cost":45}]`)

	bill := func(tenantOf, company, supplier, status, number, receiptID string, total float64, items string) string {
		t.Helper()
		id := uuid.NewString()
		exec(`INSERT INTO invoices (id, tenant_id, company_id, supplier_id, supplier_name, invoice_type, status, invoice_number, currency,
				total, subtotal, tax, discount, amount_paid, balance_due, payment_status, invoice_date, issued_at, paid_at, goods_receipt_id, supplier_invoice_ref, items)
			VALUES ($1, $2, $3, $4, 'Nile Paper Co.', 'purchase', $5, NULLIF($6, ''), 'USD',
				$7::numeric, $7::numeric, 0, 0, CASE WHEN $5 = 'paid' THEN $7::numeric ELSE 0 END, CASE WHEN $5 = 'paid' THEN 0 ELSE $7::numeric END,
				CASE WHEN $5 = 'paid' THEN 'paid' ELSE 'unpaid' END, now(), CASE WHEN $5 = 'draft' THEN NULL ELSE now() END,
				CASE WHEN $5 = 'paid' THEN now() END, NULLIF($8, ''), 'SUP-' || left($1, 6), $9::jsonb)`,
			id, tenantOf, company, supplier, status, number, total, receiptID, items)
		return id
	}
	// Edited to say what the supplier invoiced: two more reams than arrived, at a higher price.
	edited := bill(tenantID, companyID, vendor, "draft", "", receipt, 1336,
		`[{"product_id":"prod-paper","product_name":"Paper","quantity":12,"unit_price":103,"discount":0,"subtotal":1236},
		  {"product_id":"prod-ink","product_name":"Ink","quantity":5,"unit_price":20,"discount":0,"subtotal":100}]`)
	untouched := bill(tenantID, companyID, vendor, "draft", "", exactReceipt, 90,
		`[{"product_id":"prod-toner","product_name":"Toner","quantity":2,"unit_price":50,"discount":10,"subtotal":90}]`)
	byHand := bill(tenantID, companyID, vendor, "sent", "BILL-0007", "", 250,
		`[{"description":"Consulting","quantity":1,"unit_price":250}]`)
	// A paid bill is not an open one. It sits on the toner receipt for
	// something that receipt does not hold, so it takes nothing off it.
	bill(tenantID, companyID, vendor, "paid", "BILL-0003", exactReceipt, 40,
		`[{"product_id":"prod-labels","product_name":"Labels","quantity":4,"unit_price":10}]`)
	// One receipt billed twice: the issued bill stands, and the draft raised
	// after it has nothing left to charge for.
	twiceReceipt := uuid.NewString()
	exec(`INSERT INTO goods_receipts (id, tenant_id, company_id, supplier_id, receipt_number, status, currency, received_at, receipt_date, items)
		VALUES ($1, $2, $3, $4, 'GRN-0003', 'received', 'USD', $5, $5, $6::jsonb)`,
		twiceReceipt, tenantID, companyID, vendor, fiveDaysAgo,
		`[{"product_id":"prod-pens","product_name":"Pens","warehouse_id":"w","quantity":10,"unit_cost":7}]`)
	once := bill(tenantID, companyID, vendor, "sent", "BILL-0010", twiceReceipt, 70,
		`[{"product_id":"prod-pens","product_name":"Pens","quantity":10,"unit_price":7,"subtotal":70}]`)
	again := bill(tenantID, companyID, vendor, "draft", "", twiceReceipt, 70,
		`[{"product_id":"prod-pens","product_name":"Pens","quantity":10,"unit_price":7,"subtotal":70}]`)
	otherVendor := uuid.NewString()
	exec(`INSERT INTO vendors (id, tenant_id, company_id, name, status, currency) VALUES ($1, $2, $3, 'Other Supplier', 'active', 'USD')`, otherVendor, otherTenant, otherCompany)
	bill(otherTenant, otherCompany, otherVendor, "sent", "BILL-9001", "", 9999, `[{"description":"Theirs","quantity":1,"unit_price":9999}]`)

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	registerIntegrationCorePorts(deps)
	reports := reportsservice.NewService(deps)
	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-ap", Role: "tenant_admin"})

	got, err := reports.GetBillMatching(actx, reportsservice.BillMatchRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if want := (reportsservice.BillMatchSummary{Bills: 5, Matched: 2, Exceptions: 2, NoReceipt: 1, AwaitingBill: 3}); got.Summary != want {
		t.Fatalf("summary = %+v, want %+v (the paid bill and the other workspace's are not open bills here)", got.Summary, want)
	}
	listed := make([]string, len(got.Bills))
	for i, b := range got.Bills {
		listed[i] = b.BillID
	}
	if want := []string{edited, again, byHand, untouched, once}; !slices.Equal(listed, want) {
		t.Fatalf("order = %v, want the exceptions (largest difference first), the bill with no receipt, then the matches", listed)
	}
	// The second bill on a receipt already billed in full charges for goods
	// another bill has charged for: all ten are over-billed, at the right price.
	second := got.Bills[1]
	if second.Verdict != reportsservice.MatchQuantity || second.EarlierBills != 1 || second.Expected != 0 || second.Variance != 70 ||
		len(second.Lines) != 1 || second.Lines[0].Received != 0 || second.Lines[0].Billed != 10 || second.Lines[0].OrderedPrice != 7 ||
		len(second.Lines[0].Issues) != 1 || second.Lines[0].Issues[0] != reportsservice.IssueOverBilled {
		t.Errorf("the second bill on one receipt = %+v", second)
	}
	// The bill that was issued first is held against the whole receipt.
	if standing := got.Bills[4]; standing.Verdict != reportsservice.MatchOK || standing.EarlierBills != 0 || standing.Lines[0].Received != 10 {
		t.Errorf("the issued bill = %+v", standing)
	}

	first := got.Bills[0]
	if first.Verdict != reportsservice.MatchPriceQuantity || first.ReceiptNumber != "GRN-0001" || first.PurchaseOrderNumber != "PO-0001" ||
		first.SupplierName != "Nile Paper Co." || first.Status != "draft" || first.DaysWaiting != 5 {
		t.Errorf("edited bill = %+v", first)
	}
	// 12 x 103 + 5 x 20 billed against 10 x 100 + 5 x 20 received at the ordered prices.
	if first.Billed != 1336 || first.Expected != 1100 || first.Variance != 236 {
		t.Errorf("billed %v, expected %v, variance %v", first.Billed, first.Expected, first.Variance)
	}
	paper := first.Lines[0]
	if paper.ProductID != "prod-paper" || paper.Ordered != 12 || paper.Received != 10 || paper.Billed != 12 ||
		paper.OrderedPrice != 100 || paper.BilledPrice != 103 || !paper.Exception || len(paper.Issues) != 2 {
		t.Errorf("paper line = %+v", paper)
	}

	if hand := got.Bills[2]; hand.Verdict != reportsservice.MatchNoReceipt || hand.Number != "BILL-0007" || hand.Variance != 0 || len(hand.Lines) != 1 || hand.Lines[0].Exception {
		t.Errorf("bill entered by hand = %+v", hand)
	}
	// A line discount is part of the price: 2 at 50 less 10 is 45 each, as received.
	if exact := got.Bills[3]; exact.Verdict != reportsservice.MatchOK || exact.Lines[0].BilledPrice != 45 || exact.Variance != 0 {
		t.Errorf("untouched draft = %+v", exact)
	}

	// With a tolerance the price is let through and the quantity is not.
	tolerant, err := reports.GetBillMatching(actx, reportsservice.BillMatchRequest{
		Tolerance: &reportsservice.MatchTolerance{PricePercent: 5}, OnlyExceptions: true, Limit: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tolerant.Bills) != 1 || tolerant.Bills[0].Verdict != reportsservice.MatchQuantity || !tolerant.Truncated || tolerant.Summary.Bills != 5 {
		t.Errorf("with 5%% on price: %+v, truncated %v", tolerant.Bills, tolerant.Truncated)
	}
}
