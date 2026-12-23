//go:build integration

package http_test

import (
	"context"
	"testing"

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
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	returnsmodule "github.com/LinearBits/linear-erp/internal/modules/returns"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A register sale, its return and the void of another move the batches they
// name in the warehouse they happen in.
func TestRegisterSaleMovesItsBatchesIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1000", "Cash on Hand", "asset", "cash"},
		{"1030", "Card Clearing", "asset", "card_clearing"},
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"1200", "Inventory", "asset", "inventory"},
		{"2200", "Sales Tax Payable", "liability", "current_liability"},
		{"4000", "Sales Revenue", "revenue", "sales_revenue"},
		{"5000", "Cost of Goods Sold", "expense", "cost_of_goods_sold"},
	})
	product := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, cost_price, track_inventory, track_batches)
		VALUES ($1, $2::uuid, $3, 'Batch sale test', 10, 4, true, true)`, product, tenantID, companyID); err != nil {
		t.Fatal(err)
	}

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	txMgr, eventBus := typedrepo.NewTxManager(db), events.NewBus()
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Outbox: outbox.NewPostgresOutbox(db), TxMgr: txMgr, DB: db})
	salesSvc := salesservice.NewService(deps)
	invSvc := inventoryservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}))
	financeSvc := financeservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}), finrepo.NewRepository(db))
	deps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(invSvc))
	deps.Registry.Register(plugincaps.CapPOSLookup, integrationPOSLookup(db, crudPort))
	registerIntegrationFinancePosting(deps.Registry, financeSvc, crudPort, db, txMgr)
	deps.Registry.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(financeSvc))
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	deps.Registry.Register(plugincaps.CapWorkflow, integrationWorkflowPort{})
	deps.Registry.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(crudPort, db))
	deps.Registry.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	deps.Registry.Register(plugincaps.CapPOSSessionOps, &returnCashOps{})
	deps.Registry.Register(plugincaps.CapReturnsProcess, returnsmodule.NewReturnsProcessPort(deps))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-batch-user", Role: "tenant_admin", BaseRoleType: "tenant_admin"})

	if _, err := invSvc.AtomicStockUpdate(scoped, inventorytypes.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: uuid.NewString(),
		Items: []inventorytypes.StockUpdateItem{{
			ProductID: product, WarehouseID: testutil.SaleFixtureWarehouseID, QuantityChange: 9,
			Batches: []plugincaps.StockBatch{{BatchNumber: "A", Quantity: 5}, {BatchNumber: "B", Quantity: 4}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	want := func(step string, a, b float64) {
		t.Helper()
		got := map[string]float64{}
		rows, err := db.Query(ctx, `SELECT b.batch_number, b.quantity::float8, COALESCE(SUM(p.quantity) FILTER (WHERE p.warehouse_id = $2), 0)::float8
			FROM batches b LEFT JOIN batch_stock p ON p.batch_id = b.id WHERE b.product_id = $1 GROUP BY b.id`, product, testutil.SaleFixtureWarehouseID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var number string
			var total, placed float64
			if err := rows.Scan(&number, &total, &placed); err != nil {
				t.Fatal(err)
			}
			if total != placed {
				t.Fatalf("%s: batch %s holds %v but %v in the warehouse", step, number, total, placed)
			}
			got[number] = total
		}
		if got["A"] != a || got["B"] != b {
			t.Fatalf("%s: batches = %v, want A %v, B %v", step, got, a, b)
		}
	}
	sell := func(picks ...salestypes.SaleBatchPick) (*salestypes.ProcessSaleResponse, error) {
		return salesSvc.ProcessSaleTransaction(scoped, salestypes.ProcessSaleRequest{
			SessionID: testutil.SaleFixtureSessionID, TenantID: tenantID, CompanyID: companyID, IdempotencyKey: uuid.NewString(),
			CustomerID: testutil.SaleFixtureCustomerID, RegisterID: testutil.SaleFixtureRegisterID, WarehouseID: testutil.SaleFixtureWarehouseID,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: product, Quantity: 3, UnitPrice: decimal.NewFromInt(10), LineTotal: decimal.NewFromInt(30), Batches: picks,
			}},
			PaymentMethod: "cash", Subtotal: decimal.NewFromInt(30), Total: decimal.NewFromInt(30), AmountReceived: decimal.NewFromInt(30),
		})
	}
	picks := []salestypes.SaleBatchPick{{BatchNumber: "A", Quantity: 2}, {BatchNumber: "B", Quantity: 1}}
	sale, err := sell(picks...)
	if err != nil {
		t.Fatalf("sale: %v", err)
	}
	want("sold", 3, 3)
	if _, err := sell(salestypes.SaleBatchPick{BatchNumber: "A", Quantity: 3}, salestypes.SaleBatchPick{BatchNumber: "B", Quantity: 1}); err == nil {
		t.Fatal("sold batches that do not add up to the line")
	}
	returner := salesSvc.(interface {
		ProcessReturn(context.Context, salesservice.ProcessReturnRequest) (*salesservice.ProcessReturnResponse, error)
	})
	req := salesservice.ProcessReturnRequest{
		SaleID: sale.SaleID, IdempotencyKey: "it-batch-return-" + sale.SaleID,
		RegisterID: testutil.SaleFixtureRegisterID, SessionID: testutil.SaleFixtureSessionID,
		Items: []salesservice.ProcessReturnItem{{ProductID: product, Quantity: 1, Batches: []salestypes.SaleBatchPick{{BatchNumber: "A", Quantity: 1}}}},
	}
	for range 2 {
		if _, err := returner.ProcessReturn(scoped, req); err != nil {
			t.Fatalf("return: %v", err)
		}
	}
	want("returned, and sent again", 4, 3)

	voided, err := sell(picks...)
	if err != nil {
		t.Fatalf("second sale: %v", err)
	}
	want("sold again", 2, 2)
	for range 2 {
		if _, err := salesSvc.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: voided.SaleID, Reason: "rung twice"}); err != nil {
			t.Fatalf("void: %v", err)
		}
	}
	want("voided, and sent again", 4, 3)
}
