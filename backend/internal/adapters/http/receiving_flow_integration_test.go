//go:build integration

package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/modules/purchasing"
	"github.com/LinearBits/linear-erp/internal/modules/receiving"
	receivingservice "github.com/LinearBits/linear-erp/internal/modules/receiving/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestReceivingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedReceivingFixtures(ctx, t, db, tenantID, companyID)
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1200", "Inventory", "asset", "inventory"},
		{"2000", "Accounts Payable", "liability", "accounts_payable"},
		{"2010", "Goods Received Not Invoiced", "liability", "goods_received_not_invoiced"},
		{"5150", "Purchase Price Variance", "expense", "purchase_price_variance"},
		{"5200", "Inventory Adjustments", "expense", "inventory_adjustment"},
	})

	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	crudPort := crud.NewCRUDPort(entityRepo)
	// Finance prices each receipt's draft bill with the tax engine, as at boot.
	financeDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr})
	financeDeps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	financeSvc := financeservice.NewService(financeDeps, finrepo.NewRepository(db))
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db})
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(financeSvc, crudPort))
	deps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(inventoryservice.NewService(deps)))
	deps.Registry.Register(plugincaps.CapPurchasingReceive, purchasing.NewPurchasingReceivePort())
	deps.Registry.Register(plugincaps.CapInventoryTracking, inventorymodule.NewInventoryTrackingPort(db, integrationStockFacts(db)))
	registerIntegrationReceivingPorts(t, deps.Registry, db, financeSvc)
	handler := residualFunctionHandler(t, tenantID, companyID, "rcv", entityRepo, func(reg *functions.Registry) {
		receivingservice.RegisterFunctions(reg, receiving.NewReceiver(deps))
	})

	// The fixture order is approved; each run starts it over with one fresh
	// line. Lines of earlier runs would share the order's subtotal with it, and
	// an open one would make the product name two lines.
	if _, err := db.Exec(ctx, `DELETE FROM purchase_order_items WHERE purchase_order_id = $1`, testutil.ReceivingPOID); err != nil {
		t.Fatalf("clear the fixture order's lines: %v", err)
	}
	lineID := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, product_id, quantity, unit_price, line_total)
		VALUES ($1, $2, $3, $4, $5, 4, 2.5, 10)`, lineID, tenantID, companyID, testutil.ReceivingPOID, testutil.ReceivingProductID); err != nil {
		t.Fatalf("seed PO line: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE purchase_orders SET status = 'approved', subtotal = 10, total = 10 WHERE id = $1`, testutil.ReceivingPOID); err != nil {
		t.Fatal(err)
	}
	onHand := func() float64 {
		t.Helper()
		var q float64
		if err := db.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels
			WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND warehouse_id = $4`,
			tenantID, companyID, testutil.ReceivingProductID, testutil.ReceivingWarehouseID).Scan(&q); err != nil {
			t.Fatal(err)
		}
		return q
	}
	before := onHand()

	t.Run("receivePurchaseOrder by product posts stock at the order cost", func(t *testing.T) {
		receiptID := uuid.NewString()
		out := decodeFunctionData(t, doFunctionPostIT(t, handler, "/receivePurchaseOrder", map[string]any{
			"purchase_order_id": testutil.ReceivingPOID, "receipt_id": receiptID, "warehouse_id": testutil.ReceivingWarehouseID,
			"received_date": "2026-01-15",
			"lines":         []map[string]any{{"product_id": testutil.ReceivingProductID, "quantity": 4}},
		}), "receivePurchaseOrder")
		if out["total"] != 10.0 {
			t.Fatalf("receipt = %#v", out)
		}
		if got := onHand() - before; got != 4 {
			t.Fatalf("stock moved %v, want 4", got)
		}
		var cost float64
		var datesMatch bool
		if err := db.QueryRow(ctx, `
			SELECT m.unit_cost::float8, m.moved_at = r.receipt_date
			FROM stock_movements m
			JOIN goods_receipts r ON r.id = m.reference_id AND r.tenant_id = m.tenant_id AND r.company_id = m.company_id
			WHERE m.reference_id = $1 AND m.reference_type = 'goods_receipt'`,
			receiptID).Scan(&cost, &datesMatch); err != nil || cost != 2.5 || !datesMatch {
			t.Fatalf("movement cost = %v, dates match = %v (%v), want 2.5 and matching dates", cost, datesMatch, err)
		}
	})
	checkPartialBills := func(t *testing.T, legacy bool, amounts []float64) {
		t.Helper()
		orderID, lineID := uuid.NewString(), uuid.NewString()
		if _, err := db.Exec(ctx, `INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, order_number, status, approved_at, subtotal, total, currency)
			VALUES ($1, $2, $3, $4, $5, 'approved', NOW(), 1, 1, 'USD')`, orderID, tenantID, companyID, testutil.ReceivingSupplierID, "PO-"+orderID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, product_id, quantity, unit_price, line_total)
			VALUES ($1, $2, $3, $4, $5, 3, 0.3333333333, 1)`, lineID, tenantID, companyID, orderID, testutil.ReceivingProductID); err != nil {
			t.Fatal(err)
		}
		before := onHand()
		billIDs := make([]string, 0, len(amounts))
		receiptIDs := make([]string, 0, len(amounts))
		for i, want := range amounts {
			receiptID := uuid.NewString()
			payload := map[string]any{
				"purchase_order_id": orderID, "receipt_id": receiptID, "warehouse_id": testutil.ReceivingWarehouseID,
				"lines": []map[string]any{{"po_line_id": lineID, "quantity": 1}},
			}
			out := decodeFunctionData(t, doFunctionPostIT(t, handler, "/receivePurchaseOrder", payload), "receive partial order")
			billID, ok := out["bill_id"].(string)
			if !ok || billID == "" {
				t.Fatalf("receipt %d returned no supplier bill: %#v", i+1, out)
			}
			if legacy && i < 2 {
				if _, err := db.Exec(ctx, `WITH legacy_receipt AS (
					UPDATE goods_receipts SET items = jsonb_build_array((items->0) - 'bill_amount'), invoice_amount = 0.33
					WHERE id = $1 RETURNING id, items->0->'unit_cost' AS unit_cost
				) UPDATE invoices SET total = 0.33, subtotal = 0.33, balance_due = 0.33,
					items = jsonb_build_array((invoices.items->0) || jsonb_build_object('unit_price', legacy_receipt.unit_cost, 'subtotal', 0.33))
				FROM legacy_receipt WHERE goods_receipt_id = legacy_receipt.id AND invoices.id = $2`, receiptID, billID); err != nil {
					t.Fatal(err)
				}
			}
			var payable float64
			if err := db.QueryRow(ctx, `SELECT total::float8 FROM invoices WHERE id = $1 AND goods_receipt_id = $2`, billID, receiptID).Scan(&payable); err != nil || payable != want {
				t.Fatalf("bill %d totals %v, want %v (%v)", i+1, payable, want, err)
			}
			var cost float64
			if err := db.QueryRow(ctx, `SELECT unit_cost::float8 FROM stock_movements WHERE reference_id = $1 AND reference_type = 'goods_receipt'`, receiptID).Scan(&cost); err != nil || cost != 0.3333 {
				t.Fatalf("receipt %d stock unit cost = %v, want 0.3333 (%v)", i+1, cost, err)
			}
			replay := decodeFunctionData(t, doFunctionPostIT(t, handler, "/receivePurchaseOrder", payload), "replay partial order")
			if replay["already_received"] != true || replay["bill_id"] != out["bill_id"] || replay["total"] != out["total"] {
				t.Fatalf("replay = %#v, original = %#v", replay, out)
			}
			financeCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-rcv", Role: "tenant_admin"})
			if _, err := financeSvc.Invoices().Update(financeCtx, billID, map[string]any{"status": "sent"}); err != nil {
				t.Fatalf("issue bill %d: %v", i+1, err)
			}
			billIDs = append(billIDs, billID)
			receiptIDs = append(receiptIDs, receiptID)
		}
		if got := onHand() - before; got != 3 {
			t.Fatalf("stock moved %v, want 3 including retries", got)
		}
		var status string
		if err := db.QueryRow(ctx, `SELECT status FROM purchase_orders WHERE id = $1`, orderID).Scan(&status); err != nil || status != "received" {
			t.Fatalf("order status = %q, want received (%v)", status, err)
		}
		var issued int
		var payable float64
		if err := db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(total), 0)::float8 FROM invoices WHERE id = ANY($1) AND status = 'sent'`, billIDs).Scan(&issued, &payable); err != nil || issued != 3 || payable != 1 {
			t.Fatalf("issued bills = %d, payable = %v, want 3 and 1.00 (%v)", issued, payable, err)
		}
		var accountsPayable, unbilledReceipts float64
		if err := db.QueryRow(ctx, `SELECT
			COALESCE(SUM(l.credit - l.debit) FILTER (WHERE a.account_code = '2000'), 0)::float8,
			COALESCE(SUM(l.credit - l.debit) FILTER (WHERE a.account_code = '2010'), 0)::float8
			FROM journals j JOIN transaction_ledgers l ON l.journal_id = j.id
			JOIN chart_of_accounts a ON a.id = l.account_id
			WHERE j.status = 'posted' AND j.reference_id = ANY($1)`, append(billIDs, receiptIDs...)).Scan(&accountsPayable, &unbilledReceipts); err != nil || accountsPayable != 1 || unbilledReceipts != 0 {
			t.Fatalf("posted AP = %v, unbilled receipt balance = %v, want 1.00 and zero (%v)", accountsPayable, unbilledReceipts, err)
		}
	}
	t.Run("partial receipts draft bills that add up to the approved order line", func(t *testing.T) {
		checkPartialBills(t, false, []float64{0.33, 0.34, 0.33})
	})
	t.Run("finishing a legacy partial order carries its rounded balance into the last bill", func(t *testing.T) {
		checkPartialBills(t, true, []float64{0.33, 0.33, 0.34})
	})

	t.Run("a receipt into oversold stock debits inventory in full, with no price variance", func(t *testing.T) {
		// Oversold at the till: 3 below zero at a cost of 2.50, so the books
		// value the item at -7.50. Receiving 4 at 2.50 brings it to 1 (2.50):
		// inventory rises by the 10.00 the supplier is owed.
		product, line, receiptID := uuid.NewString(), uuid.NewString(), uuid.NewString()
		if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, sku, cost_price, track_inventory)
			VALUES ($1, $2, $3, 'IT Oversold Product', 5, $4, 2.5, true)`, product, tenantID, companyID, "OS-"+product[:8]); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available, quantity_reserved)
			VALUES ($1, $2, $3, $4, $5, -3, -3, 0)`, uuid.NewString(), tenantID, companyID, product, testutil.ReceivingWarehouseID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, product_id, quantity, unit_price, line_total)
			VALUES ($1, $2, $3, $4, $5, 4, 2.5, 10)`, line, tenantID, companyID, testutil.ReceivingPOID, product); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `UPDATE purchase_orders SET status = 'partially_received', subtotal = subtotal + 10, total = total + 10 WHERE id = $1`, testutil.ReceivingPOID); err != nil {
			t.Fatal(err)
		}
		decodeFunctionData(t, doFunctionPostIT(t, handler, "/receivePurchaseOrder", map[string]any{
			"purchase_order_id": testutil.ReceivingPOID, "receipt_id": receiptID, "warehouse_id": testutil.ReceivingWarehouseID,
			"lines": []map[string]any{{"po_line_id": line, "quantity": 4}},
		}), "receivePurchaseOrder")
		var inventory, variance float64
		if err := db.QueryRow(ctx, `SELECT
			COALESCE(SUM(l.debit - l.credit) FILTER (WHERE a.account_code = '1200'), 0)::float8,
			COALESCE(SUM(l.debit - l.credit) FILTER (WHERE a.account_code = '5150'), 0)::float8
			FROM journals j JOIN transaction_ledgers l ON l.journal_id = j.id
			JOIN chart_of_accounts a ON a.id = l.account_id
			WHERE j.status = 'posted' AND j.reference_id = $1`, receiptID).Scan(&inventory, &variance); err != nil || inventory != 10 || variance != 0 {
			t.Fatalf("receipt journal: inventory %v, price variance %v, want 10.00 and none (%v)", inventory, variance, err)
		}
	})

	t.Run("a batch-tracked line adds to its batch", func(t *testing.T) {
		product, batchLine := uuid.NewString(), uuid.NewString()
		if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, sku, track_batches)
			VALUES ($1, $2, $3, 'IT Batch Product', 3, $4, true)`, product, tenantID, companyID, "BT-"+product[:8]); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, product_id, quantity, unit_price, line_total)
			VALUES ($1, $2, $3, $4, $5, 10, 1, 10)`, batchLine, tenantID, companyID, testutil.ReceivingPOID, product); err != nil {
			t.Fatal(err)
		}
		// The fixture order was fully received above; its new line reopens it.
		if _, err := db.Exec(ctx, `UPDATE purchase_orders SET status = 'partially_received', subtotal = 20, total = 20 WHERE id = $1`, testutil.ReceivingPOID); err != nil {
			t.Fatal(err)
		}
		lot := "LOT-" + product[:6]
		receiveBatch := func(qty float64, expiry string) *httptest.ResponseRecorder {
			return doFunctionPostIT(t, handler, "/receivePurchaseOrder", map[string]any{
				"purchase_order_id": testutil.ReceivingPOID, "receipt_id": uuid.NewString(), "warehouse_id": testutil.ReceivingWarehouseID,
				"lines": []map[string]any{{"po_line_id": batchLine, "quantity": qty, "batch_number": lot, "expiry_date": expiry}},
			})
		}
		if rec := doFunctionPostIT(t, handler, "/receivePurchaseOrder", map[string]any{
			"purchase_order_id": testutil.ReceivingPOID, "receipt_id": uuid.NewString(), "warehouse_id": testutil.ReceivingWarehouseID,
			"lines": []map[string]any{{"po_line_id": batchLine, "quantity": 1}},
		}); rec.Code == http.StatusOK {
			t.Fatalf("a batch-tracked line without its batch must fail: %s", rec.Body.String())
		}
		decodeFunctionData(t, receiveBatch(3, "2030-06-30"), "receive batch")
		decodeFunctionData(t, receiveBatch(2, ""), "receive batch again")
		if rec := receiveBatch(1, "2031-01-01"); rec.Code == http.StatusOK {
			t.Fatalf("a different expiry for the same batch must fail: %s", rec.Body.String())
		}
		var rows int
		var qty float64
		var status, expiry string
		if err := db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(quantity), 0)::float8, MAX(status), MAX(to_char(expiry_date, 'YYYY-MM-DD'))
			FROM batches WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND batch_number = $4 AND deleted_at IS NULL`,
			tenantID, companyID, product, lot).Scan(&rows, &qty, &status, &expiry); err != nil || rows != 1 || qty != 5 || status != "active" || expiry != "2030-06-30" {
			t.Fatalf("batch = %d rows, qty %v, %s, %s (%v); want one active row of 5 expiring 2030-06-30", rows, qty, status, expiry, err)
		}
		var placed float64
		if err := db.QueryRow(ctx, `SELECT COALESCE(SUM(p.quantity), 0)::float8 FROM batch_stock p JOIN batches b ON b.id = p.batch_id
			WHERE b.product_id = $1 AND p.warehouse_id = $2`, product, testutil.ReceivingWarehouseID).Scan(&placed); err != nil || placed != 5 {
			t.Fatalf("batch units in the receiving warehouse = %v (%v), want 5", placed, err)
		}
	})

	t.Run("goods sent back come off the draft bill, or are credited once the bill is issued", func(t *testing.T) {
		orderID, line := uuid.NewString(), uuid.NewString()
		if _, err := db.Exec(ctx, `INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, order_number, status, approved_at, subtotal, total, currency)
			VALUES ($1, $2, $3, $4, $5, 'approved', NOW(), 20, 20, 'USD')`, orderID, tenantID, companyID, testutil.ReceivingSupplierID, "PO-"+orderID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, product_id, quantity, unit_price, line_total)
			VALUES ($1, $2, $3, $4, $5, 8, 2.5, 20)`, line, tenantID, companyID, orderID, testutil.ReceivingProductID); err != nil {
			t.Fatal(err)
		}
		financeCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-rcv", Role: "tenant_admin"})
		start := onHand()
		receive := func(qty float64) (string, string) {
			t.Helper()
			receiptID := uuid.NewString()
			out := decodeFunctionData(t, doFunctionPostIT(t, handler, "/receivePurchaseOrder", map[string]any{
				"purchase_order_id": orderID, "receipt_id": receiptID, "warehouse_id": testutil.ReceivingWarehouseID,
				"lines": []map[string]any{{"po_line_id": line, "quantity": qty}},
			}), "receive for a return")
			return receiptID, out["bill_id"].(string)
		}
		sendBack := func(receiptID, returnID string, qty float64, replace bool) *httptest.ResponseRecorder {
			return doFunctionPostIT(t, handler, "/returnToSupplier", map[string]any{
				"receipt_id": receiptID, "return_id": returnID, "replace": replace, "reason": "damaged",
				"lines": []map[string]any{{"po_line_id": line, "quantity": qty}},
			})
		}
		billOf := func(id string) (status string, qty, total float64) {
			t.Helper()
			if err := db.QueryRow(ctx, `SELECT status, COALESCE((items->0->>'quantity')::float8, 0), total::float8 FROM invoices WHERE id = $1`, id).Scan(&status, &qty, &total); err != nil {
				t.Fatalf("read bill %s: %v", id, err)
			}
			return status, qty, total
		}

		// Sent back before the bill is issued, to be sent again: the draft bill
		// drops the unit and the order expects it.
		first, firstBill := receive(4)
		firstReturn := uuid.NewString()
		out := decodeFunctionData(t, sendBack(first, firstReturn, 1, true), "return for replacement")
		if out["value"] != 2.5 || out["bill_id"] != firstBill || out["credit_note_id"] != nil || out["purchase_order_status"] != "partially_received" {
			t.Fatalf("return = %#v", out)
		}
		if replay := decodeFunctionData(t, sendBack(first, firstReturn, 1, true), "replay return"); replay["already_returned"] != true {
			t.Fatalf("replay = %#v", replay)
		}
		if status, qty, total := billOf(firstBill); status != "draft" || qty != 3 || total != 7.5 {
			t.Fatalf("draft bill after the return: %s, %v units, %v", status, qty, total)
		}
		var received float64
		if err := db.QueryRow(ctx, `SELECT received_quantity::float8 FROM purchase_order_items WHERE id = $1`, line).Scan(&received); err != nil || received != 3 {
			t.Fatalf("order line received %v, want 3 (%v)", received, err)
		}
		if rec := sendBack(first, uuid.NewString(), 4, false); rec.Code == http.StatusOK {
			t.Fatalf("returning more than the receipt still holds must fail: %s", rec.Body.String())
		}
		if _, err := financeSvc.Invoices().Update(financeCtx, firstBill, map[string]any{"status": "sent"}); err != nil {
			t.Fatalf("issue the first bill: %v", err)
		}

		// Sent back after the bill is issued, not to be replaced: a draft
		// credit note credits it and the order stays received.
		second, secondBill := receive(5)
		if _, err := financeSvc.Invoices().Update(financeCtx, secondBill, map[string]any{"status": "sent"}); err != nil {
			t.Fatalf("issue the second bill: %v", err)
		}
		secondReturn := uuid.NewString()
		out = decodeFunctionData(t, sendBack(second, secondReturn, 2, false), "return for credit")
		creditID, _ := out["credit_note_id"].(string)
		if out["value"] != 5.0 || creditID == "" || out["bill_id"] != nil || out["purchase_order_status"] != "received" {
			t.Fatalf("return = %#v", out)
		}
		var noteType, credited string
		if err := db.QueryRow(ctx, `SELECT invoice_type, COALESCE(credited_invoice_id, '') FROM invoices WHERE id = $1`, creditID).Scan(&noteType, &credited); err != nil ||
			noteType != "purchase_credit_note" || credited != secondBill {
			t.Fatalf("credit note %s: %s crediting %s (%v)", creditID, noteType, credited, err)
		}
		var creditedLine string
		if err := db.QueryRow(ctx, `SELECT COALESCE(items->0->>'credited_invoice_line', '') FROM invoices WHERE id = $1`, creditID).Scan(&creditedLine); err != nil || creditedLine != "0" {
			t.Fatalf("the credit note's line credits bill line %q (%v), want 0", creditedLine, err)
		}
		if status, _, total := billOf(creditID); status != "draft" || total != 5 {
			t.Fatalf("credit note: %s, %v", status, total)
		}
		if _, err := financeSvc.Invoices().Update(financeCtx, creditID, map[string]any{"status": "sent"}); err != nil {
			t.Fatalf("issue the credit note: %v", err)
		}

		if got := onHand() - start; got != 6 {
			t.Fatalf("stock moved %v, want 4 - 1 + 5 - 2 = 6", got)
		}
		var payable, unbilled float64
		if err := db.QueryRow(ctx, `SELECT
			COALESCE(SUM(l.credit - l.debit) FILTER (WHERE a.account_code = '2000'), 0)::float8,
			COALESCE(SUM(l.credit - l.debit) FILTER (WHERE a.account_code = '2010'), 0)::float8
			FROM journals j JOIN transaction_ledgers l ON l.journal_id = j.id
			JOIN chart_of_accounts a ON a.id = l.account_id
			WHERE j.status = 'posted' AND j.reference_id = ANY($1)`,
			[]string{first, second, firstBill, secondBill, firstReturn, secondReturn, creditID}).Scan(&payable, &unbilled); err != nil || payable != 15 || unbilled != 0 {
			t.Fatalf("payable %v, unbilled receipts %v; want 7.50 + 12.50 - 5.00 = 15.00 and zero (%v)", payable, unbilled, err)
		}
	})

	t.Run("an order received in parts is billed once as the supplier's one invoice", func(t *testing.T) {
		orderID, line := uuid.NewString(), uuid.NewString()
		if _, err := db.Exec(ctx, `INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, order_number, status, approved_at, subtotal, total, currency)
			VALUES ($1, $2, $3, $4, $5, 'approved', NOW(), 15, 15, 'USD')`, orderID, tenantID, companyID, testutil.ReceivingSupplierID, "PO-"+orderID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, product_id, quantity, unit_price, line_total)
			VALUES ($1, $2, $3, $4, $5, 6, 2.5, 15)`, line, tenantID, companyID, orderID, testutil.ReceivingProductID); err != nil {
			t.Fatal(err)
		}
		var receipts, bills []string
		for _, qty := range []float64{2, 4} {
			receiptID := uuid.NewString()
			out := decodeFunctionData(t, doFunctionPostIT(t, handler, "/receivePurchaseOrder", map[string]any{
				"purchase_order_id": orderID, "receipt_id": receiptID, "warehouse_id": testutil.ReceivingWarehouseID,
				"lines": []map[string]any{{"po_line_id": line, "quantity": qty}},
			}), "receive part of the order")
			receipts, bills = append(receipts, receiptID), append(bills, out["bill_id"].(string))
		}
		bill := func(total float64) *httptest.ResponseRecorder {
			return doFunctionPostIT(t, handler, "/billPurchaseOrder", map[string]any{
				"purchase_order_id": orderID, "supplier_invoice_ref": "INV-77", "invoice_date": "2026-12-01", "due_at": "2026-12-31", "total": total,
			})
		}
		if rec := bill(14); rec.Code == http.StatusOK {
			t.Fatalf("an invoice total the bills don't add up to must be refused: %s", rec.Body.String())
		}
		out := decodeFunctionData(t, bill(15), "bill the order")
		if out["total"] != 15.0 || len(out["bills"].([]any)) != 2 {
			t.Fatalf("order bill = %#v", out)
		}
		var issued int
		if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM invoices WHERE id = ANY($1) AND status = 'sent'
			AND supplier_invoice_ref = 'INV-77' AND invoice_date::date = '2026-12-01' AND due_at::date = '2026-12-31'`, bills).Scan(&issued); err != nil || issued != 2 {
			t.Fatalf("issued %d of the order's bills under the invoice (%v)", issued, err)
		}
		if rec := bill(15); rec.Code == http.StatusOK {
			t.Fatalf("billing an order with no draft bills left must be refused: %s", rec.Body.String())
		}
		var payable, unbilled float64
		if err := db.QueryRow(ctx, `SELECT
			COALESCE(SUM(l.credit - l.debit) FILTER (WHERE a.account_code = '2000'), 0)::float8,
			COALESCE(SUM(l.credit - l.debit) FILTER (WHERE a.account_code = '2010'), 0)::float8
			FROM journals j JOIN transaction_ledgers l ON l.journal_id = j.id
			JOIN chart_of_accounts a ON a.id = l.account_id
			WHERE j.status = 'posted' AND j.reference_id = ANY($1)`, append(receipts, bills...)).Scan(&payable, &unbilled); err != nil || payable != 15 || unbilled != 0 {
			t.Fatalf("payable %v, unbilled receipts %v; want 15.00 and zero (%v)", payable, unbilled, err)
		}
	})

	t.Run("receivePurchaseOrder refuses invalid requests", func(t *testing.T) {
		before := onHand()
		for name, body := range map[string]map[string]any{
			"no warehouse": {"purchase_order_id": testutil.ReceivingPOID, "receipt_id": uuid.NewString(),
				"lines": []map[string]any{{"po_line_id": lineID, "quantity": 1}}},
			"unknown warehouse": {"purchase_order_id": testutil.ReceivingPOID, "receipt_id": uuid.NewString(), "warehouse_id": uuid.NewString(),
				"lines": []map[string]any{{"po_line_id": lineID, "quantity": 1}}},
			"no lines": {"purchase_order_id": testutil.ReceivingPOID, "receipt_id": uuid.NewString(), "warehouse_id": testutil.ReceivingWarehouseID},
			"unknown order": {"purchase_order_id": uuid.NewString(), "receipt_id": uuid.NewString(), "warehouse_id": testutil.ReceivingWarehouseID,
				"lines": []map[string]any{{"po_line_id": lineID, "quantity": 1}}},
			"body scope": {"company_id": companyID, "purchase_order_id": testutil.ReceivingPOID, "receipt_id": uuid.NewString(),
				"warehouse_id": testutil.ReceivingWarehouseID, "lines": []map[string]any{{"po_line_id": lineID, "quantity": 1}}},
		} {
			if rec := doFunctionPostIT(t, handler, "/receivePurchaseOrder", body); rec.Code == http.StatusOK {
				t.Fatalf("%s: expected a refusal, got %s", name, rec.Body.String())
			}
		}
		if onHand() != before {
			t.Fatal("a refused receipt moved stock")
		}
	})
}
