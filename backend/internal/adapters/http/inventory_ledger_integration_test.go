//go:build integration

package http_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	purchasingmodule "github.com/LinearBits/linear-erp/internal/modules/purchasing"
	receivingmodule "github.com/LinearBits/linear-erp/internal/modules/receiving"
	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Stock holds per POS cart tab, stock adjustment journals, and quick receive
// (goods receipt + stock + journal + draft bill) against Postgres.
func TestInventoryLedgerIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	if _, err := db.Exec(ctx, `UPDATE products SET cost_price = 4, track_inventory = true, allow_negative_stock = false WHERE id = $1`,
		testutil.SaleFixtureProductID); err != nil {
		t.Fatalf("fixture product: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE registers SET warehouse_id = $1 WHERE id = $2`,
		testutil.SaleFixtureWarehouseID, testutil.SaleFixtureRegisterID); err != nil {
		t.Fatalf("fixture register: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `UPDATE products SET allow_negative_stock = true WHERE id = $1`, testutil.SaleFixtureProductID)
		_, _ = db.Exec(ctx, `DELETE FROM stock_reservations WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3`, tenantID, companyID, testutil.SaleFixtureProductID)
	})
	for _, reset := range []string{
		`DELETE FROM journal_post_requests WHERE tenant_id = $1 AND company_id = $2`,
		`DELETE FROM posting_accounts WHERE tenant_id = $1 AND company_id = $2`,
		`DELETE FROM chart_of_accounts WHERE tenant_id = $1 AND company_id = $2 AND NOT EXISTS (SELECT 1 FROM transaction_ledgers l WHERE l.account_id = chart_of_accounts.id) AND NOT EXISTS (SELECT 1 FROM budget_lines b WHERE b.account_id = chart_of_accounts.id)`,
	} {
		if _, err := db.Exec(ctx, reset, tenantID, companyID); err != nil {
			t.Fatalf("reset: %v", err)
		}
	}
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1200", "Inventory", "asset", "inventory"},
		{"2000", "Accounts Payable", "liability", "accounts_payable"},
		{"5000", "Cost of Goods Sold", "expense", "cost_of_goods_sold"},
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"4000", "Sales Revenue", "revenue", "sales_revenue"},
		{"2010", "Goods Received Not Invoiced", "liability", "goods_received_not_invoiced"},
		{"5200", "Inventory Adjustments", "expense", "inventory_adjustment"},
	})

	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	crudPort := crud.NewCRUDPort(entityRepo)
	financeDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr})
	financeDeps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	financeSvc := financeservice.NewService(financeDeps, finrepo.NewRepository(db))
	financePost := financemodule.NewFinancePostPort(financeSvc, crudPort)
	invDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db})
	invDeps.Registry.Register(plugincaps.CapFinancePost, financePost)
	invSvc := inventoryservice.NewService(invDeps)
	financeDeps.Registry.Register(plugincaps.CapInvoiceStock, plugincaps.InvoiceStockPort(invSvc))
	stockPort := inventorymodule.NewStockPort(invSvc)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-ledger-user", Role: "tenant_admin"})
	product, warehouse := testutil.SaleFixtureProductID, testutil.SaleFixtureWarehouseID
	stock := func() (onHand, reserved float64) {
		t.Helper()
		if err := db.QueryRow(ctx, `SELECT quantity_on_hand::float8, quantity_reserved::float8 FROM stock_levels
			WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND warehouse_id = $4`,
			tenantID, companyID, product, warehouse).Scan(&onHand, &reserved); err != nil {
			t.Fatal(err)
		}
		return onHand, reserved
	}

	t.Run("cart tabs keep their own holds and the sale takes its tab's first", func(t *testing.T) {
		resetReservationFixtureStock(ctx, t, db, tenantID, companyID, 2)
		session := uuid.NewString()
		reserve := func(tab string) string {
			res, err := invSvc.ReserveStock(scoped, inventorytypes.ReserveStockRequest{
				ProductID: product, Quantity: 1, SessionID: session, CartTabID: tab, RegisterID: testutil.SaleFixtureRegisterID,
			})
			if err != nil {
				t.Fatalf("reserve tab %s: %v", tab, err)
			}
			return res.ReservationID
		}
		tab1, tab2 := reserve("1"), reserve("2")
		if tab1 == tab2 {
			t.Fatal("tabs share one hold")
		}
		if _, reserved := stock(); reserved != 2 {
			t.Fatalf("reserved = %v, want 2", reserved)
		}
		if _, err := stockPort.AtomicStockUpdate(scoped, plugincaps.StockUpdateRequest{
			TenantID: tenantID, CompanyID: companyID,
			Items: []plugincaps.StockItem{{
				ProductID: product, WarehouseID: warehouse, Delta: -2, MovementType: "sale",
				ReferenceID: "it-ledger-sale-" + uuid.NewString(), ReservationRef: plugincaps.POSHoldReference(session, "1"),
			}},
		}); err != nil {
			t.Fatalf("sale from tab 1 of both held units: %v", err)
		}
		if onHand, reserved := stock(); onHand != 0 || reserved != 0 {
			t.Fatalf("after sale on hand/reserved = %v/%v, want 0/0", onHand, reserved)
		}
		for _, id := range []string{tab1, tab2} {
			var status string
			if err := db.QueryRow(ctx, `SELECT status FROM stock_reservations WHERE id = $1`, id).Scan(&status); err != nil || status != "fulfilled" {
				t.Fatalf("hold %s status = %q (%v), want fulfilled", id, status, err)
			}
		}
	})

	t.Run("a write-off posts its value to the inventory adjustment account", func(t *testing.T) {
		resetReservationFixtureStock(ctx, t, db, tenantID, companyID, 5)
		id := uuid.NewString()
		if _, err := invSvc.AdjustStock(scoped, inventorytypes.AdjustStockRequest{
			ID: id, ProductID: product, WarehouseID: warehouse, AdjustmentType: "write_off", Quantity: 2, Reason: "broken",
		}); err != nil {
			t.Fatalf("write-off: %v", err)
		}
		if onHand, _ := stock(); onHand != 3 {
			t.Fatalf("on hand = %v, want 3", onHand)
		}
		posted := saleJournalNet(ctx, t, db, tenantID, companyID, "stock-adjustment:"+id)
		if posted["5200"] != 8 || posted["1200"] != -8 {
			t.Fatalf("write-off journal = %v, want Dr 5200 8 / Cr 1200 8", posted)
		}
		if _, err := invSvc.Adjustments().Update(scoped, id, map[string]any{"quantity": 20.0}); err == nil {
			t.Fatal("a posted adjustment's quantity must not change")
		}
	})

	t.Run("quick receive: receipt, stock, journal and a draft bill in one go", func(t *testing.T) {
		resetReservationFixtureStock(ctx, t, db, tenantID, companyID, 0)
		vendorID := uuid.NewString()
		// Vendor names are unique per company and the fixture company is reused.
		if _, err := db.Exec(ctx, `INSERT INTO vendors (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'IT Supplier ' || left($1, 8), 'active')`,
			vendorID, tenantID, companyID); err != nil {
			t.Fatalf("seed vendor: %v", err)
		}
		recvDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db})
		recvDeps.Registry.Register(plugincaps.CapInventoryStock, stockPort)
		recvDeps.Registry.Register(plugincaps.CapFinancePost, financePost)
		recvDeps.Registry.Register(plugincaps.CapPurchasingReceive, purchasingmodule.NewPurchasingReceivePort())
		recvDeps.Registry.Register(plugincaps.CapInventoryTracking, inventorymodule.NewInventoryTrackingPort(db, integrationStockFacts(db)))
		registerIntegrationReceivingPorts(t, recvDeps.Registry, db, financeSvc)
		port := receivingmodule.NewReceiver(recvDeps)
		receiptID := uuid.NewString()
		req := receivingtypes.QuickReceiveRequest{
			ReceiptID: receiptID, SupplierID: vendorID, RegisterID: testutil.SaleFixtureRegisterID,
			Reference: "DN-42", ReceivedDate: "2026-09-20",
			Lines: []receivingtypes.QuickReceiveLine{{ProductID: product, Quantity: 3, UnitCost: 5}},
		}
		out, err := port.QuickReceive(scoped, req)
		if err != nil {
			t.Fatalf("quick receive: %v", err)
		}
		if out.Total != 15 || out.AlreadyReceived {
			t.Fatalf("result = %+v", out)
		}
		if onHand, _ := stock(); onHand != 3 {
			t.Fatalf("on hand = %v, want 3", onHand)
		}
		var grStatus, grSupplier string
		if err := db.QueryRow(ctx, `SELECT status, supplier_id FROM goods_receipts WHERE id = $1`, receiptID).Scan(&grStatus, &grSupplier); err != nil ||
			grStatus != "received" || grSupplier != vendorID {
			t.Fatalf("goods receipt status/supplier = %q/%q (%v)", grStatus, grSupplier, err)
		}
		if posted := saleJournalNet(ctx, t, db, tenantID, companyID, plugincaps.GoodsReceiptJournalKey(receiptID)); posted["1200"] != 15 || posted["2010"] != -15 {
			t.Fatalf("receipt journal = %v, want Dr 1200 15 / Cr 2010 (goods received not invoiced) 15", posted)
		}
		var billStatus, billType, billRef string
		var billTotal float64
		if err := db.QueryRow(ctx, `SELECT status, invoice_type, COALESCE(supplier_invoice_ref, ''), total::float8 FROM invoices WHERE id = $1 AND goods_receipt_id = $2`,
			out.BillID, receiptID).Scan(&billStatus, &billType, &billRef, &billTotal); err != nil ||
			billStatus != "draft" || billType != "purchase" || billRef != "DN-42" || billTotal != 15 {
			t.Fatalf("bill = %s/%s/%s/%v (%v), want a 15.00 draft purchase bill", billStatus, billType, billRef, billTotal, err)
		}

		// A retry receives nothing twice.
		again, err := port.QuickReceive(scoped, req)
		if err != nil || !again.AlreadyReceived {
			t.Fatalf("retry: %+v %v", again, err)
		}
		if onHand, _ := stock(); onHand != 3 {
			t.Fatalf("on hand after retry = %v, want 3", onHand)
		}

		// AP issues the bill at the received value: it clears goods received
		// not invoiced to accounts payable, with no price variance.
		if _, err := financeSvc.Invoices().Update(scoped, out.BillID, map[string]any{"status": "sent"}); err != nil {
			t.Fatalf("issue bill: %v", err)
		}
		res, err := financeSvc.ProcessInvoiceAccounting(scoped, financetypes.ProcessInvoiceAccountingRequest{
			InvoiceID: out.BillID, TenantID: tenantID, CompanyID: companyID,
		})
		if err != nil {
			t.Fatalf("post bill: %v", err)
		}
		var grni, ap, other float64
		if err := db.QueryRow(ctx, `SELECT
				COALESCE(SUM(CASE WHEN a.account_code = '2010' THEN l.debit - l.credit END), 0)::float8,
				COALESCE(SUM(CASE WHEN a.account_code = '2000' THEN l.debit - l.credit END), 0)::float8,
				COALESCE(SUM(CASE WHEN a.account_code NOT IN ('2010', '2000') THEN ABS(l.debit - l.credit) END), 0)::float8
			FROM transaction_ledgers l JOIN chart_of_accounts a ON a.id = l.account_id
			WHERE l.journal_id = $1 AND l.deleted_at IS NULL`, res.JournalID).Scan(&grni, &ap, &other); err != nil {
			t.Fatalf("bill journal: %v", err)
		}
		if grni != 15 || ap != -15 || other != 0 {
			t.Fatalf("bill journal = GRNI %v / AP %v / other %v, want Dr 2010 15 / Cr 2000 15", grni, ap, other)
		}
	})

	t.Run("a web sales invoice ships its goods when issued and takes them back when cancelled", func(t *testing.T) {
		resetReservationFixtureStock(ctx, t, db, tenantID, companyID, 3)
		if _, err := db.Exec(ctx, `UPDATE products SET cost_price = 4 WHERE id = $1`, product); err != nil {
			t.Fatal(err)
		}
		invoice, err := financeSvc.Invoices().Create(scoped, map[string]any{
			"customer_id": testutil.SaleFixtureCustomerID, "status": "sent", "warehouse_id": warehouse,
			"items": []any{map[string]any{"product_id": product, "quantity": 2, "unit_price": 20}},
		})
		if err != nil {
			t.Fatalf("issue invoice: %v", err)
		}
		invoiceID := invoice["id"].(string)
		if !strings.HasPrefix(fmt.Sprint(invoice["invoice_number"]), "INV-") || invoice["total"] != 40.0 {
			t.Fatalf("issued invoice number/total = %v/%v", invoice["invoice_number"], invoice["total"])
		}
		if onHand, _ := stock(); onHand != 1 {
			t.Fatalf("on hand after the invoice = %v, want 1", onHand)
		}
		if posted := saleJournalNet(ctx, t, db, tenantID, companyID, "invoice-cogs:"+invoiceID); posted["5000"] != 8 || posted["1200"] != -8 {
			t.Fatalf("invoice COGS = %v, want Dr 5000 8 / Cr 1200 8", posted)
		}

		if _, err := financeSvc.Invoices().Update(scoped, invoiceID, map[string]any{"status": "cancelled"}); err != nil {
			t.Fatalf("cancel invoice: %v", err)
		}
		if onHand, _ := stock(); onHand != 3 {
			t.Fatalf("on hand after the cancel = %v, want 3", onHand)
		}
		if posted := saleJournalNet(ctx, t, db, tenantID, companyID, "invoice-cogs-void:"+invoiceID); posted["5000"] != -8 || posted["1200"] != 8 {
			t.Fatalf("COGS reversal = %v, want Dr 1200 8 / Cr 5000 8", posted)
		}
	})
	t.Run("an invoice issued while inventory is unreachable ships its goods once inventory takes the deferred request", func(t *testing.T) {
		resetReservationFixtureStock(ctx, t, db, tenantID, companyID, 3)
		outbox := &deferredStockOutbox{}
		// Finance without inventory's port: issuing must not wait on supply.
		offDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, Outbox: outbox})
		offDeps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
		offFinance := financeservice.NewService(offDeps, finrepo.NewRepository(db))
		invoice, err := offFinance.Invoices().Create(scoped, map[string]any{
			"customer_id": testutil.SaleFixtureCustomerID, "status": "sent", "warehouse_id": warehouse,
			"items": []any{map[string]any{"product_id": product, "quantity": 2, "unit_price": 20}},
		})
		if err != nil {
			t.Fatalf("issue invoice without inventory: %v", err)
		}
		invoiceID := invoice["id"].(string)
		if onHand, _ := stock(); onHand != 3 {
			t.Fatalf("on hand before inventory took the request = %v, want 3", onHand)
		}
		var requests []events.Event
		for _, ev := range outbox.events {
			if ev.Type == stockpost.EventInvoiceStockRequested {
				requests = append(requests, ev)
			}
		}
		if len(requests) != 1 {
			t.Fatalf("deferred invoice stock requests = %d, want 1", len(requests))
		}
		// Delivered twice (an outbox redelivery): the goods leave once.
		for range 2 {
			if err := stockpost.ApplyInvoiceStock(scoped, plugincaps.InvoiceStockPort(invSvc), requests[0]); err != nil {
				t.Fatalf("apply the deferred request: %v", err)
			}
		}
		if onHand, _ := stock(); onHand != 1 {
			t.Fatalf("on hand after the deferred issue = %v, want 1", onHand)
		}
		if posted := saleJournalNet(ctx, t, db, tenantID, companyID, "invoice-cogs:"+invoiceID); posted["5000"] != 8 || posted["1200"] != -8 {
			t.Fatalf("invoice COGS = %v, want Dr 5000 8 / Cr 1200 8 once", posted)
		}
	})
}

// deferredStockOutbox records what finance enqueues, the stock it defers
// while inventory is away among its domain events.
type deferredStockOutbox struct{ events []events.Event }

func (o *deferredStockOutbox) Enqueue(_ context.Context, ev events.Event) error {
	o.events = append(o.events, ev)
	return nil
}
