//go:build integration

package http_test

import (
	"context"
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
	purchasingmodule "github.com/LinearBits/linear-erp/internal/modules/purchasing"
	purchasingservice "github.com/LinearBits/linear-erp/internal/modules/purchasing/service"
	receivingmodule "github.com/LinearBits/linear-erp/internal/modules/receiving"
	receivingservice "github.com/LinearBits/linear-erp/internal/modules/receiving/service"
	vendorsmodule "github.com/LinearBits/linear-erp/internal/modules/vendors"
	vendorsservice "github.com/LinearBits/linear-erp/internal/modules/vendors/service"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type recordingBudget struct {
	plugincaps.BudgetingPort
	amounts []float64
}

func (b *recordingBudget) CheckBudget(_ context.Context, req plugincaps.BudgetCheckRequest) (plugincaps.BudgetCheckResult, error) {
	b.amounts = append(b.amounts, req.Amount)
	return plugincaps.BudgetCheckResult{}, nil
}

// TestPurchasingHTTPFlow drives a purchase order end to end against Postgres:
// lines with derived totals → submit → approve (budget charged the derived
// net value) → send → partial receipt into a chosen warehouse (stock, GRNI
// journal, received quantities, partially_received) → idempotent retry →
// over-receipt refused → final receipt (received) → cancel refused.
func TestPurchasingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedReceivingFixtures(ctx, t, db, tenantID, companyID)
	if _, err := db.Exec(ctx, `DELETE FROM journal_post_requests WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1200", "Inventory", "asset", "inventory"},
		{"2000", "Accounts Payable", "liability", "accounts_payable"},
		{"2010", "Goods Received Not Invoiced", "liability", "goods_received_not_invoiced"},
	})
	serialProduct := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, sku, track_serial_numbers)
		VALUES ($1, $2, $3, 'IT Serial Product', 80, $4, true)`, serialProduct, tenantID, companyID, "SN-"+serialProduct[:8]); err != nil {
		t.Fatalf("seed serial-tracked product: %v", err)
	}
	vendorID := uuid.NewString()
	// Vendor names are unique per company and the fixture company is reused.
	if _, err := db.Exec(ctx, `INSERT INTO vendors (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'IT PO Supplier ' || left($1, 8), 'active')`,
		vendorID, tenantID, companyID); err != nil {
		t.Fatalf("seed vendor: %v", err)
	}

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
	deps.Registry.Register(plugincaps.CapPurchasingReceive, purchasingmodule.NewPurchasingReceivePort())
	deps.Registry.Register(plugincaps.CapInventoryTracking, inventorymodule.NewInventoryTrackingPort(db, integrationStockFacts(db)))
	deps.Registry.Register(plugincaps.CapVendorLookup, vendorsmodule.NewVendorLookupPort(vendorsservice.New(deps)))
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	registerIntegrationReceivingPorts(t, deps.Registry, db, financeSvc)
	budget := &recordingBudget{}
	deps.Registry.Register(plugincaps.CapBudgeting, plugincaps.BudgetingPort(budget))

	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-po-user", Role: "tenant_admin"})
	poSvc := purchasingservice.NewService(deps)
	poID := uuid.NewString()
	if _, err := poSvc.Create(scoped, map[string]any{
		"id": poID, "order_number": "PO-IT-" + poID[:8], "supplier_id": vendorID,
		"tax_total": 10.0, "total": 1.0, "subtotal": 999.0,
	}); err != nil {
		t.Fatalf("create PO: %v", err)
	}
	lineID := uuid.NewString()
	// 5 x 6 less 5 discount = 25 net, 5.00 per unit; a client line_total is ignored.
	if _, err := poSvc.PurchaseOrderItems().Create(scoped, map[string]any{
		"id": lineID, "purchase_order_id": poID, "product_id": testutil.ReceivingProductID,
		"description": "Receiving Product", "quantity": 5.0, "unit_price": 6.0, "discount_amount": 5.0, "line_total": 1.0,
	}); err != nil {
		t.Fatalf("create PO line: %v", err)
	}
	serialLineID := uuid.NewString()
	if _, err := poSvc.PurchaseOrderItems().Create(scoped, map[string]any{
		"id": serialLineID, "purchase_order_id": poID, "product_id": serialProduct,
		"description": "IT Serial Product", "quantity": 2.0, "unit_price": 50.0,
	}); err != nil {
		t.Fatalf("create serial PO line: %v", err)
	}
	poRow := func() (status string, total, received float64) {
		t.Helper()
		if err := db.QueryRow(ctx, `SELECT po.status, po.total::float8, COALESCE(i.received_quantity, 0)::float8
			FROM purchase_orders po JOIN purchase_order_items i ON i.purchase_order_id = po.id
			WHERE po.id = $1 AND i.id = $2`, poID, lineID).Scan(&status, &total, &received); err != nil {
			t.Fatal(err)
		}
		return status, total, received
	}
	if _, total, _ := poRow(); total != 125 {
		t.Fatalf("derived total = %v, want lines 25 + 100 with authoritative zero tax", total)
	}
	var taxTotal float64
	if err := db.QueryRow(ctx, `SELECT tax_total::float8 FROM purchase_orders WHERE id = $1`, poID).Scan(&taxTotal); err != nil || taxTotal != 0 {
		t.Fatalf("tax total = %v (%v), want zero from the tax engine instead of the client's 10", taxTotal, err)
	}

	handler := residualFunctionHandler(t, tenantID, companyID, "po", entityRepo, func(reg *functions.Registry) {
		purchasingservice.RegisterFunctions(reg, purchasingservice.NewDomain(deps, nil, poSvc, nil))
		receivingservice.RegisterFunctions(reg, receivingmodule.NewReceiver(deps))
	})
	act := func(action string) map[string]any {
		t.Helper()
		return decodeFunctionData(t, doFunctionPostIT(t, handler, "/approvePurchaseOrder",
			map[string]any{"purchase_order_id": poID, "action": action}), "approvePurchaseOrder "+action)
	}

	// Sending before approval would skip the approval and the budget.
	if rec := doFunctionPostIT(t, handler, "/approvePurchaseOrder", map[string]any{"purchase_order_id": poID, "action": "send"}); rec.Code == http.StatusOK {
		t.Fatalf("send of a draft PO must fail: %s", rec.Body.String())
	}
	// Submitting routes the order to its approvers (the approval rules); its
	// request is decided in the Approvals inbox, never by a direct approve.
	act("submit")
	if rec := doFunctionPostIT(t, handler, "/approvePurchaseOrder", map[string]any{"purchase_order_id": poID, "action": "approve"}); rec.Code != http.StatusConflict {
		t.Fatalf("direct approve of an order waiting for its request = %d %s, want 409", rec.Code, rec.Body.String())
	}
	var requestID string
	if err := db.QueryRow(ctx, `SELECT id FROM approval_workflows WHERE tenant_id = $1 AND entity_type = $2 AND entity_id = $3 AND status = 'pending'`,
		tenantID, approvalchain.RecordPurchaseOrder, poID).Scan(&requestID); err != nil {
		t.Fatalf("pending approval request of the submitted PO: %v", err)
	}
	approver := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-po-approver", Role: "supervisor"})
	if err := txMgr.WithTx(approver, func(txCtx context.Context, _ dbpkg.Tx) error {
		row, err := crudPort.Get(txCtx, approvalchain.RequestEntity, requestID)
		if err != nil {
			return err
		}
		return approvalchain.ApplyOutcome(txCtx, row, approvalchain.StatusApproved)
	}); err != nil {
		t.Fatalf("approving the PO's request: %v", err)
	}
	if status, _, _ := poRow(); status != "approved" {
		t.Fatalf("PO status after its request was approved = %s", status)
	}
	var approvedBy string
	if err := db.QueryRow(ctx, `SELECT approved_by FROM purchase_orders WHERE id = $1`, poID).Scan(&approvedBy); err != nil || approvedBy != "it-po-approver" {
		t.Fatalf("approved_by = %q (%v), want the request's approver", approvedBy, err)
	}
	var charged float64
	for _, a := range budget.amounts {
		charged += a
	}
	if charged != 125 {
		t.Fatalf("budget charges = %v, want the derived net 125", budget.amounts)
	}
	act("send")

	stock := func() float64 {
		t.Helper()
		var q float64
		if err := db.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels
			WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND warehouse_id = $4`,
			tenantID, companyID, testutil.ReceivingProductID, testutil.ReceivingWarehouseID).Scan(&q); err != nil {
			t.Fatal(err)
		}
		return q
	}
	before := stock()
	receiveLines := func(receiptID string, lines ...map[string]any) *httptest.ResponseRecorder {
		return doFunctionPostIT(t, handler, "/receivePurchaseOrder", map[string]any{
			"purchase_order_id": poID, "receipt_id": receiptID, "warehouse_id": testutil.ReceivingWarehouseID,
			"lines": lines,
		})
	}
	receive := func(receiptID string, qty float64) *httptest.ResponseRecorder {
		return receiveLines(receiptID, map[string]any{"po_line_id": lineID, "quantity": qty})
	}

	// A serial-tracked line needs one serial number per unit.
	serials := []string{"SN-" + uuid.NewString()[:8], "SN-" + uuid.NewString()[:8]}
	if rec := receiveLines(uuid.NewString(), map[string]any{"po_line_id": serialLineID, "quantity": 2}); rec.Code == http.StatusOK {
		t.Fatalf("a serial-tracked receipt without serials must fail: %s", rec.Body.String())
	}
	if rec := receiveLines(uuid.NewString(), map[string]any{"po_line_id": lineID, "quantity": 1, "serial_numbers": []string{"X"}}); rec.Code == http.StatusOK {
		t.Fatalf("serials on an untracked line must fail: %s", rec.Body.String())
	}

	first := uuid.NewString()
	out := decodeFunctionData(t, receiveLines(first,
		map[string]any{"po_line_id": lineID, "quantity": 3},
		map[string]any{"po_line_id": serialLineID, "quantity": 2, "serial_numbers": serials},
	), "receivePurchaseOrder")
	if out["purchase_order_status"] != "partially_received" || out["total"] != 115.0 {
		t.Fatalf("first receipt = %#v", out)
	}
	// The serials are sellable stock: available, in the receiving warehouse.
	var available int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM serial_numbers
		WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND serial = ANY($4)
		  AND status = 'available' AND warehouse_id = $5 AND purchase_order_id = $6 AND deleted_at IS NULL`,
		tenantID, companyID, serialProduct, serials, testutil.ReceivingWarehouseID, poID).Scan(&available); err != nil || available != 2 {
		t.Fatalf("available serials = %d (%v), want 2", available, err)
	}
	if got := stock() - before; got != 3 {
		t.Fatalf("stock moved %v, want 3", got)
	}
	if posted := saleJournalNet(ctx, t, db, tenantID, companyID, plugincaps.GoodsReceiptJournalKey(first)); posted["1200"] != 115 || posted["2010"] != -115 {
		t.Fatalf("receipt journal = %v, want Dr 1200 115 / Cr 2010 115", posted)
	}
	var grStatus, grPO, grWarehouse string
	if err := db.QueryRow(ctx, `SELECT status, purchase_order_id, warehouse_id FROM goods_receipts WHERE id = $1`, first).
		Scan(&grStatus, &grPO, &grWarehouse); err != nil || grStatus != "received" || grPO != poID || grWarehouse != testutil.ReceivingWarehouseID {
		t.Fatalf("goods receipt = %s/%s/%s (%v)", grStatus, grPO, grWarehouse, err)
	}
	if status, _, received := poRow(); status != "partially_received" || received != 3 {
		t.Fatalf("PO after first receipt = %s / received %v", status, received)
	}

	// A retry of the same receipt posts nothing twice.
	again := decodeFunctionData(t, receiveLines(first,
		map[string]any{"po_line_id": lineID, "quantity": 3},
		map[string]any{"po_line_id": serialLineID, "quantity": 2, "serial_numbers": serials},
	), "receivePurchaseOrder retry")
	if again["already_received"] != true || stock()-before != 3 {
		t.Fatalf("retry = %#v, stock moved %v", again, stock()-before)
	}
	if posted := saleJournalNet(ctx, t, db, tenantID, companyID, plugincaps.GoodsReceiptJournalKey(first)); posted["1200"] != 115 {
		t.Fatalf("retry re-posted the journal: %v", posted)
	}

	// Receiving more than is open is refused and posts nothing.
	if rec := receive(uuid.NewString(), 3); rec.Code == http.StatusOK {
		t.Fatalf("over-receipt must fail: %s", rec.Body.String())
	}
	if stock()-before != 3 {
		t.Fatal("a refused over-receipt moved stock")
	}

	last := decodeFunctionData(t, receive(uuid.NewString(), 2), "receivePurchaseOrder rest")
	if last["purchase_order_status"] != "received" || stock()-before != 5 {
		t.Fatalf("final receipt = %#v, stock moved %v", last, stock()-before)
	}
	if rec := doFunctionPostIT(t, handler, "/approvePurchaseOrder", map[string]any{"purchase_order_id": poID, "action": "cancel"}); rec.Code == http.StatusOK {
		t.Fatalf("a received PO must not be cancelled: %s", rec.Body.String())
	}
}
