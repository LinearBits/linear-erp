//go:build integration

package http_test

import (
	"context"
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
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func resetReservationFixtureStock(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID string, onHand float64) {
	t.Helper()
	if _, err := db.Exec(ctx, `DELETE FROM stock_reservations WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3`,
		tenantID, companyID, testutil.SaleFixtureProductID); err != nil {
		t.Fatalf("reset holds: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE stock_levels SET quantity_on_hand = $4, quantity_available = $4, quantity_reserved = 0
		WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3`,
		tenantID, companyID, testutil.SaleFixtureProductID, onHand); err != nil {
		t.Fatalf("reset stock: %v", err)
	}
}

// TestPOSReservationAndManufacturedCOGSIntegration: on Postgres, a POS hold
// placed without a warehouse lands in the register's warehouse, blocks other
// sessions, and is consumed by its own session's sale decrement; a sale of a
// manufactured product relieves Finished Goods, which finance adds to a chart
// that lacks it.
func TestPOSReservationAndManufacturedCOGSIntegration(t *testing.T) {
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
		cleanup := context.Background()
		_, _ = db.Exec(cleanup, `UPDATE products SET inventory_account = 'inventory' WHERE id = $1`, testutil.SaleFixtureProductID)
		_, _ = db.Exec(cleanup, `UPDATE products SET allow_negative_stock = true WHERE id = $1`, testutil.SaleFixtureProductID)
		_, _ = db.Exec(cleanup, `DELETE FROM stock_reservations WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3`, tenantID, companyID, testutil.SaleFixtureProductID)
	})

	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	crudPort := crud.NewCRUDPort(entityRepo)
	invSvc := inventoryservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	stockPort := inventorymodule.NewStockPort(invSvc)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-res-user", Role: "tenant_admin"})

	t.Run("a session's own hold is consumed by its sale", func(t *testing.T) {
		resetReservationFixtureStock(ctx, t, db, tenantID, companyID, 2)
		session, other := uuid.NewString(), uuid.NewString()
		hold, err := invSvc.ReserveStock(scoped, inventorytypes.ReserveStockRequest{
			ProductID: testutil.SaleFixtureProductID, Quantity: 2, SessionID: session, RegisterID: testutil.SaleFixtureRegisterID,
		})
		if err != nil {
			t.Fatalf("reserve: %v", err)
		}
		if hold.WarehouseID != testutil.SaleFixtureWarehouseID || hold.ReservationID == "" {
			t.Fatalf("hold = %+v, want one in the register's warehouse", hold)
		}
		if _, err := invSvc.ReserveStock(scoped, inventorytypes.ReserveStockRequest{
			ProductID: testutil.SaleFixtureProductID, Quantity: 1, SessionID: other, RegisterID: testutil.SaleFixtureRegisterID,
		}); err == nil {
			t.Fatal("another session must not reserve stock that is already held")
		}
		sale := func(ref string) error {
			_, err := stockPort.AtomicStockUpdate(scoped, plugincaps.StockUpdateRequest{
				TenantID: tenantID, CompanyID: companyID,
				Items: []plugincaps.StockItem{{
					ProductID: testutil.SaleFixtureProductID, WarehouseID: testutil.SaleFixtureWarehouseID,
					Delta: -2, MovementType: "sale", ReferenceID: "it-res-sale-" + uuid.NewString(),
					ReservationRef: ref,
				}},
			})
			return err
		}
		if err := sale(other); err == nil {
			t.Fatal("a sale of another session must not sell held stock")
		}
		if err := sale(session); err != nil {
			t.Fatalf("sale of the session's held units: %v", err)
		}
		var onHand, reserved, available float64
		if err := db.QueryRow(ctx, `SELECT quantity_on_hand::float8, quantity_reserved::float8, quantity_available::float8 FROM stock_levels
			WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND warehouse_id = $4`,
			tenantID, companyID, testutil.SaleFixtureProductID, testutil.SaleFixtureWarehouseID).Scan(&onHand, &reserved, &available); err != nil {
			t.Fatal(err)
		}
		if onHand != 0 || reserved != 0 || available != 0 {
			t.Fatalf("stock after sale on_hand/reserved/available = %v/%v/%v, want 0/0/0", onHand, reserved, available)
		}
		var status string
		if err := db.QueryRow(ctx, `SELECT status FROM stock_reservations WHERE id = $1`, hold.ReservationID).Scan(&status); err != nil || status != "fulfilled" {
			t.Fatalf("hold status = %q (%v), want fulfilled", status, err)
		}
	})

	t.Run("a manufactured product's cost leaves finished goods", func(t *testing.T) {
		resetReservationFixtureStock(ctx, t, db, tenantID, companyID, 5)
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
			{"1000", "Cash on Hand", "asset", "cash"},
			{"1200", "Inventory", "asset", "inventory"},
			{"4000", "Sales Revenue", "revenue", "sales_revenue"},
			{"5000", "Cost of Goods Sold", "expense", "cost_of_goods_sold"},
			{"1220", "Finished Goods Inventory", "asset", "finished_goods_inventory"},
		})
		if _, err := db.Exec(ctx, `UPDATE products SET inventory_account = 'finished_goods_inventory' WHERE id = $1`,
			testutil.SaleFixtureProductID); err != nil {
			t.Fatalf("carry the product in finished goods: %v", err)
		}
		// A company sells in its base currency; the shared flow company is
		// created without one.
		if _, err := db.Exec(ctx, `UPDATE companies SET currency = 'USD' WHERE id = $1 AND COALESCE(currency, '') = ''`, companyID); err != nil {
			t.Fatalf("company base currency: %v", err)
		}

		salesDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: txMgr, DB: db})
		salesSvc := salesservice.NewService(salesDeps)
		financeSvc := financeservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}), finrepo.NewRepository(db))
		salesDeps.Registry.Register(plugincaps.CapInventoryStock, stockPort)
		salesDeps.Registry.Register(plugincaps.CapPOSLookup, integrationPOSLookup(db, crudPort))
		registerIntegrationFinancePosting(salesDeps.Registry, financeSvc, crudPort, db, txMgr)
		salesDeps.Registry.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(financeSvc))
		salesDeps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
		salesDeps.Registry.Register(plugincaps.CapWorkflow, integrationWorkflowPort{})
		giftCardSvc := giftcardsservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}), giftcardsrepo.NewRepository(db))
		salesDeps.Registry.Register(plugincaps.CapGiftCard, giftcardsmodule.NewGiftCardPort(giftCardSvc))
		customersSvc := customersservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
		salesDeps.Registry.Register(plugincaps.CapCustomerCredit,
			customersSvc)

		res, err := salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
			SessionID: testutil.SaleFixtureSessionID,
			TenantID:  tenantID, CompanyID: companyID,
			IdempotencyKey: uuid.NewString(),
			CustomerID:     testutil.SaleFixtureCustomerID,
			RegisterID:     testutil.SaleFixtureRegisterID,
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
		posted := saleJournalNet(ctx, t, db, tenantID, companyID, "sale:"+res.SaleID)
		if posted["5000"] != 8 || posted["1220"] != -8 || posted["1200"] != 0 {
			t.Fatalf("sale journal = %v, want COGS 8 against finished goods 1220", posted)
		}
	})
}
