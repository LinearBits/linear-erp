//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	catalogservice "github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	catalogtypes "github.com/LinearBits/linear-erp/internal/modules/catalog/types"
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
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A phone sold by its serial number: the scan names the unit, one unit is
// never sold twice (even by two tills at once), the sale keeps which units
// came back, and a void frees the rest.
func TestTillSellsAndTakesBackSerialNumbersIntegration(t *testing.T) {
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
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-till-user", Role: "tenant_admin", BaseRoleType: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}

	phone := uuid.NewString()
	_, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, cost_price, track_inventory, track_serial_numbers)
		VALUES ($1, $2::uuid, $3, 'Phone', 10, 4, true, true)`, phone, tenantID, companyID)
	must("product", err)
	run := uuid.NewString()[:8]
	sn := func(n int) string { return fmt.Sprintf("SN-%s-%d", run, n) }
	_, err = invSvc.AtomicStockUpdate(scoped, inventorytypes.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: uuid.NewString(),
		Items: []inventorytypes.StockUpdateItem{{ProductID: phone, WarehouseID: testutil.SaleFixtureWarehouseID, QuantityChange: 4}},
	})
	must("receive", err)
	for n := 1; n <= 4; n++ {
		_, err = db.Exec(ctx, `INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status)
			VALUES ($1, $2::uuid, $3, $4, $5, $6, 'available')`, uuid.NewString(), tenantID, companyID, phone, testutil.SaleFixtureWarehouseID, sn(n))
		must("serial", err)
	}

	// The shop reads every record of the company; a scan names the unit.
	catalog := catalogservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: txMgr, DB: db}))
	scan := func(ctx context.Context, code string) []catalogtypes.BarcodeLookupMatch {
		t.Helper()
		found, err := catalog.LookupBarcode(ctx, catalogtypes.LookupBarcodeRequest{Barcode: code, FirstMatch: true})
		must("scan", err)
		return found.Matches
	}
	if found := scan(scoped, sn(1)); len(found) != 1 || found[0].EntityType != "serial" || found[0].ProductID != phone || found[0].Sublabel != "available" {
		t.Fatalf("scan of a serial number = %+v", found)
	}
	elsewhere := tenant.WithScope(ctx, tenant.Scope{TenantID: uuid.NewString(), CompanyID: "another-shop", UserID: "x", Role: "tenant_admin", BaseRoleType: "tenant_admin"})
	if found := scan(elsewhere, sn(1)); len(found) != 0 {
		t.Fatalf("another tenant scans this shop's serial number: %+v", found)
	}

	request := func(serials ...string) salestypes.ProcessSaleRequest {
		amount := decimal.NewFromInt(int64(10 * max(1, len(serials))))
		return salestypes.ProcessSaleRequest{
			SessionID: testutil.SaleFixtureSessionID, TenantID: tenantID, CompanyID: companyID, IdempotencyKey: uuid.NewString(),
			CustomerID: testutil.SaleFixtureCustomerID, RegisterID: testutil.SaleFixtureRegisterID, WarehouseID: testutil.SaleFixtureWarehouseID,
			Items: []salestypes.ProcessSaleItem{{
				ProductID: phone, Quantity: float64(max(1, len(serials))), UnitPrice: decimal.NewFromInt(10), LineTotal: amount, SerialNumbers: serials,
			}},
			PaymentMethod: "cash", Subtotal: amount, Total: amount, AmountReceived: amount,
		}
	}
	want := func(step string, available, sold int, onHand float64) {
		t.Helper()
		var gotAvailable, gotSold int
		var got float64
		must(step, db.QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE status = 'available'), COUNT(*) FILTER (WHERE status = 'sold'),
			(SELECT quantity_on_hand::float8 FROM stock_levels WHERE product_id = $1) FROM serial_numbers WHERE product_id = $1`, phone).
			Scan(&gotAvailable, &gotSold, &got))
		if gotAvailable != available || gotSold != sold || got != onHand {
			t.Fatalf("%s: %d available, %d sold, %v on hand; want %d, %d, %v", step, gotAvailable, gotSold, got, available, sold, onHand)
		}
	}

	_, err = salesSvc.ProcessSaleTransaction(scoped, request())
	var refusal *apperr.AppError
	if !errors.As(err, &refusal) || !strings.Contains(refusal.Error(), "Phone is sold by serial number") {
		t.Fatalf("a phone sold without its serial number = %v", err)
	}
	if details, _ := json.Marshal(refusal.Details); !strings.Contains(string(details), `"reason":"tracking_required"`) || !strings.Contains(string(details), phone) {
		t.Fatalf("the till is not told what to ask for: %s", details)
	}

	first := request(sn(1), sn(2), sn(3))
	sale, err := salesSvc.ProcessSaleTransaction(scoped, first)
	must("sale", err)
	if _, err = salesSvc.ProcessSaleTransaction(scoped, first); err != nil {
		t.Fatalf("the same sale sent again: %v", err)
	}
	want("sold three", 1, 3, 1)
	if found := scan(scoped, sn(1)); len(found) != 1 || found[0].Sublabel != "sold" {
		t.Fatalf("scan of a sold unit = %+v", found)
	}

	// Two tills scan the last phone at the same moment.
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Go(func() { _, results[i] = salesSvc.ProcessSaleTransaction(scoped, request(sn(4))) })
	}
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("one unit sold by two tills: %v / %v", results[0], results[1])
	}
	want("sold the last", 0, 4, 0)

	returner := salesSvc.(interface {
		ProcessReturn(context.Context, salesservice.ProcessReturnRequest) (*salesservice.ProcessReturnResponse, error)
	})
	back := func(key string, serials ...string) error {
		_, err := returner.ProcessReturn(scoped, salesservice.ProcessReturnRequest{
			SaleID: sale.SaleID, IdempotencyKey: key, RegisterID: testutil.SaleFixtureRegisterID, SessionID: testutil.SaleFixtureSessionID,
			Items: []salesservice.ProcessReturnItem{{ProductID: phone, Quantity: 1, SerialNumbers: serials}},
		})
		return err
	}
	if err := back(uuid.NewString()); err == nil || !strings.Contains(err.Error(), "Phone is sold by serial number") {
		t.Fatalf("a phone back without its serial number = %v", err)
	}
	if err := back(uuid.NewString(), sn(4)); err == nil {
		t.Fatal("took back a phone of another sale")
	}
	key := uuid.NewString()
	for range 2 {
		must("return", back(key, sn(2)))
	}
	want("one came back, sent twice", 1, 3, 1)
	if err := back(uuid.NewString(), sn(2)); err == nil {
		t.Fatal("took the same phone back twice")
	}
	var items string
	must("sale items", db.QueryRow(ctx, `SELECT items->0->>'returned_serial_numbers' FROM sales WHERE id = $1`, sale.SaleID).Scan(&items))
	if items != fmt.Sprintf("[%q]", sn(2)) {
		t.Fatalf("the sale keeps %s as brought back", items)
	}

	resold, err := salesSvc.ProcessSaleTransaction(scoped, request(sn(2)))
	must("sell the returned phone again", err)
	want("sold again", 0, 4, 0)
	for range 2 {
		_, err = salesSvc.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: resold.SaleID, Reason: "rung twice"})
		must("void", err)
	}
	want("voided", 1, 3, 1)
}
