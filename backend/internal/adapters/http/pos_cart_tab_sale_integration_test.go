//go:build integration

package http_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	giftcardsmodule "github.com/LinearBits/linear-erp/internal/modules/giftcards"
	giftcardsrepo "github.com/LinearBits/linear-erp/internal/modules/giftcards/repository"
	giftcardsservice "github.com/LinearBits/linear-erp/internal/modules/giftcards/service"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	posmodule "github.com/LinearBits/linear-erp/internal/modules/pos"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// integrationPOSLookup is the real POS lookup (sessions, registers) the sale
// integration tests ring sales through.
func integrationPOSLookup(db *pgxpool.Pool, crudPort plugincaps.CRUDPort) plugincaps.POSLookupPort {
	svc := posservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
		Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db),
	}), posrepo.NewRepository(db))
	return posmodule.NewPOSLookupPort(svc)
}

// TestPOSCartTabSaleConsumesTabHoldIntegration: on Postgres, a POS sale sent
// through ProcessSaleTransaction with session_id + cart_tab_id sells the units
// its cart tab holds (the hold referenced plugincaps.POSHoldReference(session,
// tab) is fulfilled and its reserved quantity released) and decrements stock,
// while another session's hold still blocks it.
func TestPOSCartTabSaleConsumesTabHoldIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	if _, err := db.Exec(ctx, `UPDATE products SET cost_price = 4, track_inventory = true, allow_negative_stock = false WHERE id = $1`,
		testutil.SaleFixtureProductID); err != nil {
		t.Fatalf("fixture product: %v", err)
	}
	register, session := seedOpenRegisterSession(ctx, t, db, tenantID, companyID)
	tab, otherTab, otherSession := "tab-A", "tab-B", uuid.NewString()
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = db.Exec(cleanup, `UPDATE products SET allow_negative_stock = true WHERE id = $1`, testutil.SaleFixtureProductID)
		_, _ = db.Exec(cleanup, `DELETE FROM stock_reservations WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3`, tenantID, companyID, testutil.SaleFixtureProductID)
	})
	resetReservationFixtureStock(ctx, t, db, tenantID, companyID, 3)
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1000", "Cash on Hand", "asset", "cash"},
		{"1200", "Inventory", "asset", "inventory"},
		{"4000", "Sales Revenue", "revenue", "sales_revenue"},
		{"5000", "Cost of Goods Sold", "expense", "cost_of_goods_sold"},
	})

	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	crudPort := crud.NewCRUDPort(entityRepo)
	invSvc := inventoryservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-tab-user", Role: "tenant_admin"})

	salesDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: txMgr, DB: db})
	salesSvc := salesservice.NewService(salesDeps)
	financeSvc := financeservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}), finrepo.NewRepository(db))
	salesDeps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(invSvc))
	registerIntegrationFinancePosting(salesDeps.Registry, financeSvc, crudPort, db, txMgr)
	salesDeps.Registry.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(financeSvc))
	salesDeps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	salesDeps.Registry.Register(plugincaps.CapWorkflow, integrationWorkflowPort{})
	salesDeps.Registry.Register(plugincaps.CapPOSLookup, integrationPOSLookup(db, crudPort))
	giftCardSvc := giftcardsservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}), giftcardsrepo.NewRepository(db))
	salesDeps.Registry.Register(plugincaps.CapGiftCard, giftcardsmodule.NewGiftCardPort(giftCardSvc))
	customersSvc := customersservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	salesDeps.Registry.Register(plugincaps.CapCustomerCredit,
		customersSvc)

	sell := func(cartTab string, qty int64) error {
		total := decimal.NewFromInt(10 * qty)
		saleID := uuid.NewString()
		_, err := salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
			IdempotencyKey: saleID,
			TenantID:       tenantID, CompanyID: companyID,
			CustomerID:  testutil.SaleFixtureCustomerID,
			RegisterID:  register,
			WarehouseID: testutil.SaleFixtureWarehouseID,
			SessionID:   session,
			CartTabID:   cartTab,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: testutil.SaleFixtureProductID, Quantity: float64(qty),
				UnitPrice: decimal.NewFromInt(10), LineTotal: total,
			}},
			PaymentMethod:  "cash",
			Subtotal:       total,
			Total:          total,
			AmountReceived: total,
		})
		return err
	}
	stock := func() (onHand, reserved, available float64) {
		t.Helper()
		if err := db.QueryRow(ctx, `SELECT quantity_on_hand::float8, quantity_reserved::float8, quantity_available::float8 FROM stock_levels
			WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND warehouse_id = $4`,
			tenantID, companyID, testutil.SaleFixtureProductID, testutil.SaleFixtureWarehouseID).Scan(&onHand, &reserved, &available); err != nil {
			t.Fatal(err)
		}
		return onHand, reserved, available
	}
	insufficientStock := func(err error) bool {
		var ae *apperr.AppError
		return errors.As(err, &ae) && ae.ErrorCode == apperr.ErrCodeInsufficientStock
	}
	holdStatus := func(id string) string {
		t.Helper()
		var status string
		if err := db.QueryRow(ctx, `SELECT status FROM stock_reservations WHERE id = $1`, id).Scan(&status); err != nil {
			t.Fatalf("hold %s: %v", id, err)
		}
		return status
	}

	tabHold, err := invSvc.ReserveStock(scoped, inventorytypes.ReserveStockRequest{
		ProductID: testutil.SaleFixtureProductID, Quantity: 2, SessionID: session, CartTabID: tab, RegisterID: register,
	})
	if err != nil {
		t.Fatalf("reserve for the cart tab: %v", err)
	}
	var reference string
	if err := db.QueryRow(ctx, `SELECT reference_id FROM stock_reservations WHERE id = $1`, tabHold.ReservationID).Scan(&reference); err != nil {
		t.Fatal(err)
	}
	if want := plugincaps.POSHoldReference(session, tab); reference != want {
		t.Fatalf("tab hold reference = %q, want %q", reference, want)
	}
	otherHold, err := invSvc.ReserveStock(scoped, inventorytypes.ReserveStockRequest{
		ProductID: testutil.SaleFixtureProductID, Quantity: 1, SessionID: otherSession, CartTabID: tab, RegisterID: register,
	})
	if err != nil {
		t.Fatalf("reserve for another session: %v", err)
	}
	if onHand, reserved, available := stock(); onHand != 3 || reserved != 3 || available != 0 {
		t.Fatalf("stock after holds on_hand/reserved/available = %v/%v/%v, want 3/3/0", onHand, reserved, available)
	}

	// The tab may sell what it holds, not the unit another session holds.
	if err := sell(tab, 3); err == nil {
		t.Fatal("a sale must not sell the unit another session holds")
	} else if !insufficientStock(err) {
		t.Fatalf("oversell error = %v, want insufficient stock", err)
	}
	if onHand, reserved, _ := stock(); onHand != 3 || reserved != 3 || holdStatus(tabHold.ReservationID) != "active" {
		t.Fatalf("a refused sale changed stock or holds: on_hand=%v reserved=%v", onHand, reserved)
	}

	if err := sell(tab, 2); err != nil {
		t.Fatalf("sale of the tab's held units: %v", err)
	}
	if onHand, reserved, available := stock(); onHand != 1 || reserved != 1 || available != 0 {
		t.Fatalf("stock after sale on_hand/reserved/available = %v/%v/%v, want 1/1/0", onHand, reserved, available)
	}
	if got := holdStatus(tabHold.ReservationID); got != "fulfilled" {
		t.Fatalf("tab hold status = %q, want fulfilled", got)
	}
	if got := holdStatus(otherHold.ReservationID); got != "active" {
		t.Fatalf("other session's hold status = %q, want active", got)
	}
	var transactions int
	if err := db.QueryRow(ctx, `SELECT total_transactions FROM cashier_sessions WHERE id = $1`, session).Scan(&transactions); err != nil || transactions != 1 {
		t.Fatalf("session transactions = %d (%v), want 1", transactions, err)
	}

	// The session's other tab holds nothing, and the last unit is still held
	// by the other session.
	if err := sell(otherTab, 1); err == nil {
		t.Fatal("the other session's hold must still block the last unit")
	} else if !insufficientStock(err) {
		t.Fatalf("blocked sale error = %v, want insufficient stock", err)
	}
	if onHand, reserved, _ := stock(); onHand != 1 || reserved != 1 {
		t.Fatalf("a refused sale changed stock: on_hand=%v reserved=%v", onHand, reserved)
	}
}
