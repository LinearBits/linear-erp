//go:build integration

package http_test

import (
	"context"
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
	posmodule "github.com/LinearBits/linear-erp/internal/modules/pos"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	returnsmodule "github.com/LinearBits/linear-erp/internal/modules/returns"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestPOSLateReturnIntegration: an offline return its terminal queued while
// the session was open, replayed after a manager force-closed the session,
// books on that session as a late return. Its window runs to when it was
// queued (the sale is past the window today), its cash comes out of the
// register on a refund movement the database takes after the close, the
// closed session's refunds stay as they were and its summary lists the
// return apart. An online return on the closed session, or one queued after
// the close, is refused.
func TestPOSLateReturnIntegration(t *testing.T) {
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

	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	crudPort := crud.NewCRUDPort(entityRepo)
	salesDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Outbox: outbox.NewPostgresOutbox(db), Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: txMgr, DB: db})
	salesSvc := salesservice.NewService(salesDeps)
	invSvc := inventoryservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	financeSvc := financeservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}), finrepo.NewRepository(db))
	posSvc := posservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: txMgr}), posrepo.NewRepository(db))
	salesDeps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(invSvc))
	salesDeps.Registry.Register(plugincaps.CapPOSLookup, posmodule.NewPOSLookupPort(posSvc))
	salesDeps.Registry.Register(plugincaps.CapPOSSessionOps, posmodule.NewSessionOpsPort(posSvc))
	registerIntegrationFinancePosting(salesDeps.Registry, financeSvc, crudPort, db, txMgr)
	salesDeps.Registry.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(financeSvc))
	salesDeps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	salesDeps.Registry.Register(plugincaps.CapWorkflow, integrationWorkflowPort{})
	salesDeps.Registry.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(crudPort, db))
	salesDeps.Registry.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	salesDeps.Registry.Register(plugincaps.CapReturnsProcess, returnsmodule.NewReturnsProcessPort(salesDeps))
	returner, ok := salesSvc.(interface {
		ProcessReturn(context.Context, salesservice.ProcessReturnRequest) (*salesservice.ProcessReturnResponse, error)
	})
	if !ok {
		t.Fatal("sales service does not process returns")
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-late-return-user", Role: "tenant_admin", BaseRoleType: "tenant_admin"})

	// A till opened 80 days ago sells 2 units for cash; the sale is backdated
	// 70 days, past the 60-day return window today.
	register, session := seedOpenRegisterSession(ctx, t, db, tenantID, companyID)
	if _, err := db.Exec(ctx, `UPDATE cashier_sessions SET opened_at = now() - interval '80 days' WHERE id = $1`, session); err != nil {
		t.Fatalf("backdate session: %v", err)
	}
	sale, err := salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
		SessionID: session, RegisterID: register,
		TenantID: tenantID, CompanyID: companyID,
		IdempotencyKey: uuid.NewString(),
		CustomerID:     testutil.SaleFixtureCustomerID,
		WarehouseID:    testutil.SaleFixtureWarehouseID,
		Items: []salestypes.ProcessSaleItem{{
			ProductID: testutil.SaleFixtureProductID, Quantity: 2,
			UnitPrice: decimal.NewFromInt(10), LineTotal: decimal.NewFromInt(20),
		}},
		PaymentMethod:  "cash",
		Subtotal:       decimal.NewFromInt(20),
		Total:          decimal.NewFromInt(20),
		AmountReceived: decimal.NewFromInt(20),
	})
	if err != nil {
		t.Fatalf("sale: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE sales SET sale_date = now() - interval '70 days', created_at = now() - interval '70 days' WHERE id = $1`, sale.SaleID); err != nil {
		t.Fatalf("backdate sale: %v", err)
	}
	// The terminal queued the return 20 days ago, an hour before a manager
	// force-closed the till.
	queuedAt := time.Now().UTC().Add(-20 * 24 * time.Hour)
	closedAt := queuedAt.Add(time.Hour)
	if _, err := db.Exec(ctx, `UPDATE cashier_sessions SET status = 'force_closed', closed_at = $2 WHERE id = $1`, session, closedAt); err != nil {
		t.Fatalf("force close: %v", err)
	}
	sessionRefunds := func() float64 {
		return posMoneyScalar(ctx, t, db, `SELECT COALESCE(total_refunds, 0)::float8 FROM cashier_sessions WHERE id = $1`, session)
	}
	balanceBefore := posMoneyScalar(ctx, t, db, `SELECT COALESCE(current_balance, 0)::float8 FROM registers WHERE id = $1`, register)

	request := func(key string, queued *time.Time) salesservice.ProcessReturnRequest {
		return salesservice.ProcessReturnRequest{
			SaleID: sale.SaleID, IdempotencyKey: key, RegisterID: register, SessionID: session, QueuedAt: queued,
			Items: []salesservice.ProcessReturnItem{{ProductID: testutil.SaleFixtureProductID, Quantity: 1, Reason: "defective"}},
		}
	}
	if _, err := returner.ProcessReturn(scoped, request(uuid.NewString(), nil)); !apperr.IsConflict(err) {
		t.Fatalf("online return on a force-closed session = %v, want conflict", err)
	}
	afterClose := closedAt.Add(time.Minute)
	if _, err := returner.ProcessReturn(scoped, request(uuid.NewString(), &afterClose)); !apperr.IsConflict(err) {
		t.Fatalf("return queued after the close = %v, want conflict", err)
	}

	key := uuid.NewString()
	out, err := returner.ProcessReturn(scoped, request(key, &queuedAt))
	if err != nil {
		t.Fatalf("late return: %v", err)
	}
	if !out.LateReturn || out.NetRefund != 10 || len(out.Refunds) != 1 || out.Refunds[0].Method != "cash" || out.JournalStatus != "posted" {
		t.Fatalf("late return = %+v", out)
	}
	var marked, dated bool
	var queuedStored string
	if err := db.QueryRow(ctx, `
		SELECT COALESCE((r.raw_payload->>'late_return')::boolean, false), COALESCE(r.raw_payload->>'queued_at', ''), r.returned_at > c.closed_at
		FROM returns r JOIN cashier_sessions c ON c.id = r.session_id WHERE r.id = $1`, out.ReturnID).Scan(&marked, &queuedStored, &dated); err != nil {
		t.Fatalf("late return row: %v", err)
	}
	if !marked || queuedStored == "" || !dated {
		t.Fatalf("late return marked=%v queued_at=%q dated after close=%v, want all", marked, queuedStored, dated)
	}
	if got := sessionRefunds(); got != 0 {
		t.Fatalf("closed session total_refunds = %v, want 0 (a late return leaves it alone)", got)
	}
	var movementSession, movementType string
	var movementAmount float64
	if err := db.QueryRow(ctx, `SELECT session_id, movement_type, amount::float8 FROM cash_movements WHERE tenant_id = $1 AND reference_type = 'return' AND reference_id = $2`,
		tenantID, out.ReturnID).Scan(&movementSession, &movementType, &movementAmount); err != nil {
		t.Fatalf("late refund cash movement: %v", err)
	}
	if movementSession != session || movementType != "refund" || movementAmount != 10 {
		t.Fatalf("late refund movement = %s/%s/%v", movementSession, movementType, movementAmount)
	}
	if got := posMoneyScalar(ctx, t, db, `SELECT COALESCE(current_balance, 0)::float8 FROM registers WHERE id = $1`, register); got != balanceBefore-10 {
		t.Fatalf("register balance = %v, want %v (the late refund left the drawer)", got, balanceBefore-10)
	}

	// A replay, with or without its queued time, is the same return.
	replay, err := returner.ProcessReturn(scoped, request(key, nil))
	if err != nil || replay.ReturnID != out.ReturnID {
		t.Fatalf("replay = %+v, %v; want return %s", replay, err, out.ReturnID)
	}

	summaryOut, err := posSvc.GetSessionSummaryFromPayload(scoped, session)
	if err != nil {
		t.Fatalf("summary of the force-closed session: %v", err)
	}
	summary, _ := summaryOut.(map[string]any)["summary"].(map[string]any)
	if summary["total_refunds"] != 0.0 || summary["cash_out"] != 0.0 || summary["returns_count"] != 0 {
		t.Fatalf("closed session summary counts the late return: refunds=%v cash_out=%v returns=%v",
			summary["total_refunds"], summary["cash_out"], summary["returns_count"])
	}
	lateRows, _ := summary["late_returns"].([]map[string]any)
	totals, _ := summary["late_returns_summary"].(map[string]any)
	if len(lateRows) != 1 || lateRows[0]["id"] != out.ReturnID || totals["total"] != 10.0 {
		t.Fatalf("late_returns = %v, summary = %v", lateRows, totals)
	}

	// The database still refuses an unmarked return after the close.
	if _, err := db.Exec(ctx, `
		INSERT INTO returns (id, tenant_id, company_id, sale_id, return_number, status, subtotal, tax, restocking_fee, total, register_id, session_id, returned_at, return_date)
		VALUES ($1, $2, $3, $4, $5, 'completed', 1, 0, 0, 1, $6, $7, now(), now())`,
		uuid.NewString(), tenantID, companyID, sale.SaleID, "RET-IT-"+uuid.NewString()[:8], register, session); err == nil {
		t.Fatal("an unmarked return after the force close was accepted")
	}
	assertCompanyJournalsBalance(ctx, t, db, tenantID, companyID)
}
