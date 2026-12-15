//go:build integration

package http_test

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	returnsmodule "github.com/LinearBits/linear-erp/internal/modules/returns"
	returnsrepo "github.com/LinearBits/linear-erp/internal/modules/returns/repository"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// returnCashOps records the drawer payout of a cash refund (the POS register
// service is not wired in this test).
type returnCashOps struct {
	mu    sync.Mutex
	calls []plugincaps.AdjustRegisterCashOpsRequest
}

func (o *returnCashOps) CloseSession(context.Context, string, map[string]any) (any, error) {
	return nil, nil
}
func (o *returnCashOps) EndSession(context.Context, plugincaps.EndSessionOpsRequest) (any, error) {
	return nil, nil
}
func (o *returnCashOps) AdjustRegisterCash(_ context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.calls = append(o.calls, req)
	return map[string]any{"id": "cm"}, nil
}

// TestPOSReturnIntegration: processReturn against Postgres validates through
// the returns engine, writes the Return, the refund payment, the restock
// movement at sale cost, the sale bookkeeping and the ledger reversal in one
// transaction, and refuses to return more than is left.
func TestPOSReturnIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	if _, err := db.Exec(ctx, `UPDATE products SET cost_price = 4, track_inventory = true, allow_negative_stock = true, product_type = NULL WHERE id = $1`, testutil.SaleFixtureProductID); err != nil {
		t.Fatalf("set product cost: %v", err)
	}
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1000", "Cash on Hand", "asset", "cash"},
		{"1030", "Card Clearing", "asset", "card_clearing"},
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"1200", "Inventory", "asset", "inventory"},
		{"2200", "Sales Tax Payable", "liability", "current_liability"},
		{"4000", "Sales Revenue", "revenue", "sales_revenue"},
		{"5000", "Cost of Goods Sold", "expense", "cost_of_goods_sold"},
	})
	if _, err := db.Exec(ctx, `UPDATE chart_of_accounts SET is_active = false WHERE tenant_id = $1 AND company_id = $2 AND account_subtype = 'tips_payable'`, tenantID, companyID); err != nil {
		t.Fatalf("reset tips payable: %v", err)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	auditWriter := crud.NewRepoAuditWriter(entityRepo)
	crudPort := crud.NewCRUDPort(entityRepo)
	salesDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Outbox: outbox.NewPostgresOutbox(db), Audit: auditWriter, TxMgr: txMgr, DB: db})
	salesSvc := salesservice.NewService(salesDeps)
	invSvc := inventoryservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	financeSvc := financeservice.NewService(
		httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}),
		finrepo.NewRepository(db),
	)
	cashOps := &returnCashOps{}
	salesDeps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(invSvc))
	salesDeps.Registry.Register(plugincaps.CapPOSLookup, integrationPOSLookup(db, crudPort))
	registerIntegrationFinancePosting(salesDeps.Registry, financeSvc, crudPort, db, txMgr)
	salesDeps.Registry.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(financeSvc))
	salesDeps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	salesDeps.Registry.Register(plugincaps.CapWorkflow, integrationWorkflowPort{})
	salesDeps.Registry.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(crudPort, db))
	salesDeps.Registry.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	salesDeps.Registry.Register(plugincaps.CapPOSSessionOps, cashOps)
	salesDeps.Registry.Register(plugincaps.CapReturnsProcess, returnsmodule.NewReturnsProcessPort(salesDeps))

	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-return-user", Role: "tenant_admin", BaseRoleType: "tenant_admin"})
	// The catalog's "Sold" figure: units on sales that count, less returns.
	sold := func() (float64, int64) {
		t.Helper()
		qty, sales, err := salesmodule.NewSalesLookupPort(crudPort, db).ProductSoldQuantity(scoped, tenantID, companyID, testutil.SaleFixtureProductID)
		if err != nil {
			t.Fatalf("sold quantity: %v", err)
		}
		return qty, sales
	}
	soldBefore, salesBefore := sold()
	sale, err := salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
		SessionID: testutil.SaleFixtureSessionID,
		TenantID:  tenantID, CompanyID: companyID,
		IdempotencyKey: uuid.NewString(),
		CustomerID:     testutil.SaleFixtureCustomerID,
		RegisterID:     testutil.SaleFixtureRegisterID,
		WarehouseID:    testutil.SaleFixtureWarehouseID,
		Items: []salestypes.ProcessSaleItem{{
			ProductID: testutil.SaleFixtureProductID, Quantity: 3,
			UnitPrice: decimal.NewFromInt(10), LineTotal: decimal.NewFromInt(30),
		}},
		PaymentMethod:  "cash",
		Subtotal:       decimal.NewFromInt(30),
		Total:          decimal.NewFromInt(30),
		AmountReceived: decimal.NewFromInt(30),
	})
	if err != nil {
		t.Fatalf("sale: %v", err)
	}
	if qty, sales := sold(); qty != soldBefore+3 || sales != salesBefore+1 {
		t.Fatalf("sold after the sale = %v on %d sales, want %v on %d", qty, sales, soldBefore+3, salesBefore+1)
	}
	returner, ok := salesSvc.(interface {
		ProcessReturn(context.Context, salesservice.ProcessReturnRequest) (*salesservice.ProcessReturnResponse, error)
	})
	if !ok {
		t.Fatal("sales service does not process returns")
	}
	var stockBefore float64
	if err := db.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND warehouse_id = $4`,
		tenantID, companyID, testutil.SaleFixtureProductID, testutil.SaleFixtureWarehouseID).Scan(&stockBefore); err != nil {
		t.Fatalf("stock before: %v", err)
	}

	req := salesservice.ProcessReturnRequest{
		SaleID: sale.SaleID, IdempotencyKey: "it-return-" + sale.SaleID,
		RegisterID: testutil.SaleFixtureRegisterID, SessionID: testutil.SaleFixtureSessionID,
		Items: []salesservice.ProcessReturnItem{{ProductID: testutil.SaleFixtureProductID, Quantity: 1, Reason: "defective"}},
	}
	out, err := returner.ProcessReturn(scoped, req)
	if err != nil {
		t.Fatalf("process return: %v", err)
	}
	if out.NetRefund != 10 || len(out.Refunds) != 1 || out.Refunds[0].Method != "cash" || out.JournalStatus != "posted" {
		t.Fatalf("return = %+v", out)
	}
	if len(cashOps.calls) != 1 || cashOps.calls[0].Amount != 10 {
		t.Fatalf("drawer payout = %+v", cashOps.calls)
	}

	var status string
	var total float64
	if err := db.QueryRow(ctx, `SELECT status, total::float8 FROM returns WHERE id = $1 AND tenant_id = $2`, out.ReturnID, tenantID).Scan(&status, &total); err != nil {
		t.Fatalf("return row: %v", err)
	}
	if status != "completed" || total != 10 {
		t.Fatalf("return row status=%q total=%v", status, total)
	}
	var completedEvents int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM event_outbox WHERE event_type = 'return.completed' AND tenant_id = $1 AND entity_id = $2`,
		tenantID, out.ReturnID).Scan(&completedEvents); err != nil || completedEvents != 1 {
		t.Fatalf("return.completed outbox rows = %d, %v; want 1 (written in the return's transaction)", completedEvents, err)
	}
	var refundAmount float64
	if err := db.QueryRow(ctx, `SELECT amount::float8 FROM payments WHERE tenant_id = $1 AND reference_id = $2 AND payment_type = 'return_refund' AND direction = 'out'`,
		tenantID, sale.SaleID).Scan(&refundAmount); err != nil || refundAmount != 10 {
		t.Fatalf("refund payment = %v, %v", refundAmount, err)
	}
	var stockAfter float64
	if err := db.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND warehouse_id = $4`,
		tenantID, companyID, testutil.SaleFixtureProductID, testutil.SaleFixtureWarehouseID).Scan(&stockAfter); err != nil {
		t.Fatalf("stock after: %v", err)
	}
	if stockAfter != stockBefore+1 {
		t.Fatalf("stock %v -> %v, want +1", stockBefore, stockAfter)
	}
	if qty, sales := sold(); qty != soldBefore+2 || sales != salesBefore+1 {
		t.Fatalf("sold after the return = %v on %d sales, want %v on %d (a returned unit is not sold)", qty, sales, soldBefore+2, salesBefore+1)
	}
	// The movement list is searched by document number: each movement carries its document's.
	for movementType, want := range map[string][2]string{
		"sale":           {sale.SaleID, sale.InvoiceNumber},
		"return_restock": {out.ReturnID, out.ReturnNumber},
	} {
		var number string
		if err := db.QueryRow(ctx, `SELECT COALESCE(reference_number, '') FROM stock_movements WHERE tenant_id = $1 AND reference_id = $2 AND movement_type = $3`,
			tenantID, want[0], movementType).Scan(&number); err != nil || number == "" || number != want[1] {
			t.Fatalf("%s movement reference_number = %q, %v; want %q", movementType, number, err, want[1])
		}
	}
	var saleStatus string
	if err := db.QueryRow(ctx, `SELECT status FROM sales WHERE id = $1`, sale.SaleID).Scan(&saleStatus); err != nil || saleStatus != "partially_refunded" {
		t.Fatalf("sale status %q, %v", saleStatus, err)
	}
	journal := saleJournalNet(ctx, t, db, tenantID, companyID, "return:"+out.ReturnID)
	want := map[string]float64{"4000": 10, "1000": -10, "1200": 4, "5000": -4}
	for code, v := range want {
		if journal[code] != v {
			t.Fatalf("return journal = %v, want %v", journal, want)
		}
	}

	again, err := returner.ProcessReturn(scoped, req)
	if err != nil || !again.Idempotent || again.ReturnID != out.ReturnID {
		t.Fatalf("replay = %+v, %v", again, err)
	}

	req.IdempotencyKey = "it-return-2-" + sale.SaleID
	req.Items[0].Quantity = 3
	if _, err := returner.ProcessReturn(scoped, req); err == nil {
		t.Fatal("returned more than was left on the sale")
	}
	var returns int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM returns WHERE sale_id = $1`, sale.SaleID).Scan(&returns); err != nil || returns != 1 {
		t.Fatalf("returns = %d, %v", returns, err)
	}

	// The same request sent twice at once (a double tap, a retried timeout):
	// the second waits on the sale lock and replays the first.
	var wg sync.WaitGroup
	same := make([]*salesservice.ProcessReturnResponse, 2)
	sameErrs := make([]error, 2)
	for i := range same {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := req
			r.IdempotencyKey = "it-return-dup-" + sale.SaleID
			r.Items = []salesservice.ProcessReturnItem{{ProductID: testutil.SaleFixtureProductID, Quantity: 1}}
			same[i], sameErrs[i] = returner.ProcessReturn(scoped, r)
		}(i)
	}
	wg.Wait()
	if sameErrs[0] != nil || sameErrs[1] != nil || same[0].ReturnID != same[1].ReturnID || same[0].Idempotent == same[1].Idempotent {
		t.Fatalf("same-key concurrent returns: %+v / %+v, %v / %v", same[0], same[1], sameErrs[0], sameErrs[1])
	}

	// One unit is left: two terminals returning it at once must not both win.
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := req
			r.IdempotencyKey = "it-return-race-" + string(rune('a'+i)) + sale.SaleID
			r.Items = []salesservice.ProcessReturnItem{{ProductID: testutil.SaleFixtureProductID, Quantity: 1}}
			_, errs[i] = returner.ProcessReturn(scoped, r)
		}(i)
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("concurrent returns of the last unit: %v / %v", errs[0], errs[1])
	}
	var returned float64
	if err := db.QueryRow(ctx, `SELECT COALESCE(SUM((i->>'quantity_returned')::numeric), 0)::float8 FROM returns r, jsonb_array_elements(r.items) i WHERE r.sale_id = $1`,
		sale.SaleID).Scan(&returned); err != nil || returned != 3 {
		t.Fatalf("returned quantity = %v, %v", returned, err)
	}

	// The returns hub's window figures total every return since its start.
	var since time.Time
	var wantCount int64
	var wantRefunded float64
	if err := db.QueryRow(ctx, `SELECT MIN(created_at) FROM returns WHERE sale_id = $1`, sale.SaleID).Scan(&since); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(total), 0)::float8 FROM returns
		WHERE tenant_id = $1 AND company_id = $2 AND created_at >= $3 AND deleted_at IS NULL AND voided_at IS NULL`,
		tenantID, companyID, since).Scan(&wantCount, &wantRefunded); err != nil {
		t.Fatal(err)
	}
	window, err := returnsrepo.NewRepository(db).AggregateReturnWindow(ctx, tenantID, companyID, since)
	if err != nil {
		t.Fatalf("return window: %v", err)
	}
	var byMethod float64
	for _, m := range window.ByMethod {
		byMethod += m.Amount
	}
	if window.Count != wantCount || window.Count < 3 || math.Abs(window.Refunded-wantRefunded) > 1e-6 || math.Abs(byMethod-window.Refunded) > 1e-6 {
		t.Fatalf("return window = %+v, want %d returns refunding %v", window, wantCount, wantRefunded)
	}
}
