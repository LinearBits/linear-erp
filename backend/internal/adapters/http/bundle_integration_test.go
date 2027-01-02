//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	catalogservice "github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/stockfacts"
	catalogtypes "github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	returnsmodule "github.com/LinearBits/linear-erp/internal/modules/returns"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// partsShop is a shop on the test database that sells and makes things out of
// other things: tea by the pack, mugs, and honey kept by batch.
type partsShop struct {
	t                   *testing.T
	db                  *pgxpool.Pool
	ctx                 context.Context
	tenantID, companyID string
	catalog             catalogservice.Service
	inventory           inventoryservice.Service
	sales               salesservice.Service
	finance             financeservice.Service
	functions           *functions.Registry
	port                plugincaps.CRUDPort
	deps                pluginkit.ServiceDeps
	tea, mug, honey     string
	// shelf is the shop's warehouse; register and shift are the till on it.
	shelf, register, shift string
}

func openPartsShop(t *testing.T) *partsShop {
	t.Helper()
	db, ctx, cancel := openFlowIntegrationDB(t)
	t.Cleanup(cancel)
	s := &partsShop{t: t, db: db, tenantID: uuid.NewString(), companyID: uuid.NewString()}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, s.tenantID, s.companyID, "Parts Tenant", "Parts Company")
	s.ctx = tenant.WithScope(ctx, tenant.Scope{
		TenantID: s.tenantID, CompanyID: s.companyID, UserID: "it-parts", Role: "tenant_admin", BaseRoleType: "tenant_admin",
	})
	entityRepo := repository.NewPostgresEntityRepository(db)
	port, txMgr := crud.NewCRUDPort(entityRepo), typedrepo.NewTxManager(db)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{
		Config: testutil.Config(), Audit: crud.NewRepoAuditWriter(entityRepo), EventBus: events.NewBus(),
		Outbox: outbox.NewPostgresOutbox(db), TxMgr: txMgr, DB: db,
	})
	s.port, s.deps = port, deps
	reg := deps.Registry
	reg.Register(plugincaps.CapCatalogStockFacts, stockfacts.New(db))
	s.finance = financeservice.NewService(deps, finrepo.NewRepository(db))
	registerIntegrationFinancePosting(reg, s.finance, port, db, txMgr)
	reg.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(s.finance))
	registerIntegrationCorePorts(deps)
	registerIntegrationSalesPorts(reg, db)
	s.inventory = inventoryservice.NewService(deps)
	reg.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(s.inventory))
	reg.Register(plugincaps.CapInvoiceStock, s.inventory)
	reg.Register(plugincaps.CapSalesOrderStock, s.inventory)
	reg.Register(plugincaps.CapPOSLookup, integrationPOSLookup(db, port))
	reg.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(port, db))
	reg.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	reg.Register(plugincaps.CapPOSSessionOps, &returnCashOps{})
	reg.Register(plugincaps.CapReturnsProcess, returnsmodule.NewReturnsProcessPort(deps))
	crudRegistry := crud.NewServiceRegistry()
	crudRegistry.Register("Invoice", s.finance.Invoices())
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crudRegistry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	s.sales = salesservice.NewService(deps)
	s.catalog = catalogservice.NewService(deps)
	s.functions = functions.NewRegistry()
	salesservice.RegisterFunctions(s.functions, s.sales)

	_, err := s.finance.SeedChartOfAccounts(s.ctx, financetypes.SeedChartOfAccountsRequest{})
	s.must("seed chart", err)
	s.tea = s.product("Tea", 2, false)
	s.mug = s.product("Mug", 3, false)
	s.honey = s.product("Honey", 1, true)
	s.shelf, s.register, s.shift = uuid.NewString(), uuid.NewString(), uuid.NewString()
	cashier := uuid.NewString()
	for _, seed := range []string{
		`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($3, $1, $2, 'Shop')`,
		`INSERT INTO employees (id, tenant_id, company_id, first_name, last_name) VALUES ($6, $1, $2, 'Test', 'Cashier')`,
		`INSERT INTO registers (id, tenant_id, company_id, name, status, warehouse_id) VALUES ($4, $1, $2, 'Till', 'open', $3)`,
		`INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, cashier_id, status, opening_balance) VALUES ($5, $1, $2, $4, $6, 'open', 0)`,
	} {
		seed = "WITH a AS (SELECT $1::uuid, $2::text, $3::text, $4::text, $5::text, $6::text) " + seed
		_, err := db.Exec(ctx, seed, s.tenantID, s.companyID, s.shelf, s.register, s.shift, cashier)
		s.must("seed till", err)
	}
	_, err = db.Exec(ctx, `INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value)
		VALUES ($1, $2, $3, 'inventory', 'negative_stock', 'false'::jsonb)`, uuid.NewString(), s.tenantID, s.companyID)
	s.must("refuse sales past stock", err)
	s.receive(
		inventorytypes.StockUpdateItem{ProductID: s.tea, QuantityChange: 10, UnitCost: 2},
		inventorytypes.StockUpdateItem{ProductID: s.mug, QuantityChange: 6, UnitCost: 3},
		inventorytypes.StockUpdateItem{ProductID: s.honey, QuantityChange: 8, UnitCost: 1, Batches: honeyBatches()},
	)
	s.stock("received", 10, 6, 8, 3, 5)
	return s
}

func (s *partsShop) must(step string, err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatalf("%s: %v", step, err)
	}
}

func (s *partsShop) refused(step string, err error, want string) {
	s.t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		s.t.Fatalf("%s = %v, want a refusal saying %q", step, err, want)
	}
}

func (s *partsShop) product(name string, cost float64, batches bool) string {
	s.t.Helper()
	row, err := s.catalog.Create(s.ctx, map[string]any{
		"name": name, "product_type": "standard", "price": 10, "cost_price": cost, "track_inventory": true, "track_batches": batches,
	})
	s.must("create "+name, err)
	return conv.AsString(row["id"])
}

func (s *partsShop) bundle(name string, price float64) string {
	s.t.Helper()
	row, err := s.catalog.Create(s.ctx, map[string]any{"name": name, "product_type": "bundle", "price": price, "track_inventory": false})
	s.must("create "+name, err)
	return conv.AsString(row["id"])
}

func (s *partsShop) madeOf(product string, parts ...catalogtypes.ProductComponentInput) error {
	_, err := s.catalog.SetProductComponents(s.ctx, catalogtypes.SetProductComponentsRequest{ProductID: product, Components: parts})
	return err
}

func (s *partsShop) receive(items ...inventorytypes.StockUpdateItem) {
	s.t.Helper()
	for i := range items {
		items[i].WarehouseID, items[i].UnitCostProvided = s.shelf, true
	}
	_, err := s.inventory.AtomicStockUpdate(s.ctx, inventorytypes.AtomicStockUpdateRequest{MovementType: "goods_receipt", ReferenceID: uuid.NewString(), Items: items})
	s.must("receive", err)
}

// stock fails unless the shop holds these counts and batch quantities.
func (s *partsShop) stock(step string, tea, mug, honey, h1, h2 float64) {
	s.t.Helper()
	got := make([]float64, 5)
	s.must(step, s.db.QueryRow(s.ctx, `SELECT
		(SELECT quantity_on_hand::float8 FROM stock_levels WHERE product_id = $1 AND warehouse_id = $4),
		(SELECT quantity_on_hand::float8 FROM stock_levels WHERE product_id = $2 AND warehouse_id = $4),
		(SELECT quantity_on_hand::float8 FROM stock_levels WHERE product_id = $3 AND warehouse_id = $4),
		(SELECT quantity::float8 FROM batches WHERE product_id = $3 AND batch_number = 'H1'),
		(SELECT quantity::float8 FROM batches WHERE product_id = $3 AND batch_number = 'H2')`,
		s.tea, s.mug, s.honey, s.shelf).Scan(&got[0], &got[1], &got[2], &got[3], &got[4]))
	if want := []float64{tea, mug, honey, h1, h2}; fmt.Sprint(got) != fmt.Sprint(want) {
		s.t.Fatalf("%s: tea, mug, honey, H1, H2 = %v, want %v", step, got, want)
	}
}

// ledger is the posted balance of an account.
func (s *partsShop) ledger(step, account string) float64 {
	s.t.Helper()
	var got float64
	s.must(step, s.db.QueryRow(s.ctx, `SELECT COALESCE(SUM(l.debit - l.credit), 0)::float8 FROM transaction_ledgers l
		JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE l.company_id = $1 AND l.deleted_at IS NULL AND a.account_code = $2`, s.companyID, account).Scan(&got))
	return got
}

func honeyBatches() []plugincaps.StockBatch {
	soon, later := time.Now().AddDate(0, 1, 0), time.Now().AddDate(1, 0, 0)
	return []plugincaps.StockBatch{
		{BatchNumber: "H2", Quantity: 5, ExpiryDate: later.Format(time.DateOnly)},
		{BatchNumber: "H1", Quantity: 3, ExpiryDate: soon.Format(time.DateOnly)},
	}
}

func part(id string, quantity float64) catalogtypes.ProductComponentInput {
	return catalogtypes.ProductComponentInput{ProductID: id, Quantity: quantity}
}

// ring is a cash sale of quantity units of product at 20 each.
func (s *partsShop) ring(product string, quantity float64, more ...salestypes.ProcessSaleItem) salestypes.ProcessSaleRequest {
	items := append([]salestypes.ProcessSaleItem{{
		ProductID: product, Quantity: quantity, UnitPrice: decimal.NewFromInt(20), LineTotal: decimal.NewFromFloat(20 * quantity),
	}}, more...)
	total := decimal.Zero
	for _, item := range items {
		total = total.Add(item.LineTotal)
	}
	return salestypes.ProcessSaleRequest{
		SessionID: s.shift, TenantID: s.tenantID, CompanyID: s.companyID, IdempotencyKey: uuid.NewString(),
		RegisterID: s.register, WarehouseID: s.shelf,
		Items: items, PaymentMethod: "cash", Subtotal: total, Total: total, AmountReceived: total,
	}
}

// A gift box is one priced line. Its parts leave stock when it is sold and
// come back when it is returned or voided, as they were on the day, whatever
// the box is made of since.
func TestBundleSaleMovesItsPartsIntegration(t *testing.T) {
	s := openPartsShop(t)
	box := s.bundle("Gift box", 20)
	_, err := s.sales.ProcessSaleTransaction(s.ctx, s.ring(box, 1))
	s.refused("a bundle with no parts", err, "Gift box")

	other := s.bundle("Hamper", 50)
	s.refused("a bundle inside a bundle", s.madeOf(other, part(box, 1)), "Gift box")
	s.must("make the box", s.madeOf(box, part(s.tea, 2), part(s.mug, 1), part(s.honey, 1.5)))
	stranger := tenant.WithScope(context.Background(), tenant.Scope{TenantID: uuid.NewString(), CompanyID: "another-shop", UserID: "x", Role: "tenant_admin", BaseRoleType: "tenant_admin"})
	if got, err := s.catalog.GetProductComponents(stranger, catalogtypes.GetProductComponentsRequest{ProductID: box}); err == nil {
		t.Fatalf("another tenant reads what the box is made of: %+v", got)
	}

	supply := func(ctx context.Context) []inventorytypes.ProductSupply {
		t.Helper()
		got, err := s.inventory.GetProductSupply(ctx, inventorytypes.GetProductSupplyRequest{ProductIDs: []string{box, s.tea}, WarehouseID: s.shelf})
		s.must("supply", err)
		return got.Items
	}
	if got := supply(s.ctx); len(got) != 1 || got[0].ProductID != box || got[0].Available != 5 || got[0].LimitedBy != "Tea" {
		t.Fatalf("how many boxes can be sold = %+v, want 5 limited by Tea", got)
	}
	if got := supply(stranger); len(got) != 0 {
		t.Fatalf("another tenant sees how many boxes can be sold: %+v", got)
	}

	// Two boxes and a loose pack of tea.
	first := s.ring(box, 2, salestypes.ProcessSaleItem{ProductID: s.tea, Quantity: 1, UnitPrice: decimal.NewFromInt(10), LineTotal: decimal.NewFromInt(10)})
	first.Items[0].Components = []salestypes.SaleComponent{{ProductID: s.mug, Quantity: 0.001}}
	sale, err := s.sales.ProcessSaleTransaction(s.ctx, first)
	s.must("sale", err)
	_, err = s.sales.ProcessSaleTransaction(s.ctx, first)
	s.must("the same sale again", err)
	s.stock("sold two boxes and a tea", 5, 4, 5, 0, 5)
	if cost := s.ledger("cost of sales", "5000"); cost != 5*2+2*3+3*1 {
		t.Fatalf("cost of sales = %v, want what the parts cost, 19", cost)
	}

	// The recipe changes; the boxes come back as they were sold.
	s.must("change the box", s.madeOf(box, part(s.tea, 1)))
	returner := s.sales.(interface {
		ProcessReturn(context.Context, salesservice.ProcessReturnRequest) (*salesservice.ProcessReturnResponse, error)
	})
	back := func(key string) error {
		_, err := returner.ProcessReturn(s.ctx, salesservice.ProcessReturnRequest{
			SaleID: sale.SaleID, IdempotencyKey: key, RegisterID: s.register, SessionID: s.shift,
			Items: []salesservice.ProcessReturnItem{{ProductID: box, Quantity: 1}},
		})
		return err
	}
	key := uuid.NewString()
	for range 2 {
		s.must("return a box", back(key))
	}
	s.stock("one box back, sent twice", 7, 5, 6.5, 1.5, 5)
	s.must("return the other", back(uuid.NewString()))
	s.stock("both back", 9, 6, 8, 3, 5)
	if cost := s.ledger("cost after the returns", "5000"); cost != 2 {
		t.Fatalf("cost of sales after the returns = %v, want the loose tea's 2", cost)
	}
	if err := back(uuid.NewString()); err == nil {
		t.Fatal("took back a third box of two")
	}

	// A void takes parts of two batches back to each.
	s.must("change it back", s.madeOf(box, part(s.tea, 2), part(s.mug, 1), part(s.honey, 1.5)))
	voided, err := s.sales.ProcessSaleTransaction(s.ctx, s.ring(box, 3))
	s.must("sell three", err)
	s.stock("sold three", 3, 3, 3.5, 0, 3.5)
	for range 2 {
		_, err = s.sales.VoidSale(s.ctx, salestypes.VoidSaleRequest{SaleID: voided.SaleID, Reason: "rung twice"})
		s.must("void", err)
	}
	s.stock("voided", 9, 6, 8, 3, 5)

	// Four boxes are left for two tills that want three each.
	_, err = s.sales.ProcessSaleTransaction(s.ctx, s.ring(box, 5))
	s.refused("more than the parts allow", err, "Tea")
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Go(func() { _, results[i] = s.sales.ProcessSaleTransaction(s.ctx, s.ring(box, 3)) })
	}
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("four boxes, two tills selling three each: %v / %v", results[0], results[1])
	}
	s.stock("one till sold three", 3, 3, 3.5, 0, 3.5)
}

// An order for gift boxes holds their parts, its invoice ships them, and a
// credit note brings back what was shipped.
func TestBundleOrderInvoiceAndCreditNoteIntegration(t *testing.T) {
	s := openPartsShop(t)
	box := s.bundle("Gift box", 20)
	s.must("make the box", s.madeOf(box, part(s.tea, 2), part(s.mug, 1), part(s.honey, 2)))
	customer := uuid.NewString()
	_, err := s.port.Create(s.ctx, "Customer", map[string]any{"id": customer, "tenant_id": s.tenantID, "company_id": s.companyID, "full_name": "Box Buyer"})
	s.must("customer", err)
	order, err := s.sales.SalesOrders().Create(s.ctx, map[string]any{
		"customer_id": customer, "items": []any{map[string]any{"product_id": box, "quantity": 2, "unit_price": 20}},
	})
	s.must("order", err)
	orderID := conv.AsString(order["id"])
	_, err = s.sales.SalesOrders().Update(s.ctx, orderID, map[string]any{"status": "confirmed"})
	s.must("confirm", err)
	var held float64
	s.must("held", s.db.QueryRow(s.ctx, `SELECT COALESCE(SUM(quantity_reserved), 0)::float8 FROM stock_levels WHERE product_id = $1`, s.tea).Scan(&held))
	if held != 4 {
		t.Fatalf("the order holds %v tea, want 4", held)
	}

	call := func(name string, req map[string]any) map[string]any {
		t.Helper()
		body, _ := json.Marshal(req)
		out, err := s.functions.Dispatch(s.ctx, name, body)
		s.must(name, err)
		encoded, _ := json.Marshal(out)
		var got map[string]any
		s.must("decode "+name, json.Unmarshal(encoded, &got))
		return got
	}
	invoiceID := conv.AsString(call("invoiceSalesOrder", map[string]any{"sales_order_id": orderID})["invoice_id"])
	s.stock("invoiced", 6, 4, 4, 0, 4)
	if cost := s.ledger("cost of sales", "5000"); cost != 4*2+2*3+4*1 {
		t.Fatalf("cost of sales = %v, want what the parts cost, 18", cost)
	}
	s.must("change the box", s.madeOf(box, part(s.mug, 3)))

	credit := func() string {
		return conv.AsString(call("issueCreditNote", map[string]any{
			"invoice_id": invoiceID, "reason": "came back", "lines": []map[string]any{{"line": 0, "quantity": 1, "restock": true}},
		})["credit_note_id"])
	}
	first := credit()
	s.stock("one box credited", 8, 5, 6, 2, 4)
	second := credit()
	s.stock("both credited", 10, 6, 8, 3, 5)
	for _, note := range []string{second, first} {
		_, err = s.finance.Invoices().Update(s.ctx, note, map[string]any{"status": "voided"})
		s.must("void a credit note", err)
	}
	s.stock("credit notes voided", 6, 4, 4, 0, 4)
	_, err = s.finance.Invoices().Update(s.ctx, invoiceID, map[string]any{"status": "voided"})
	s.must("void the invoice", err)
	s.stock("invoice voided", 10, 6, 8, 3, 5)
}

// What may go into a bundle, and what may no longer be done to it once it has.
func TestBundlePartsAreGuardedIntegration(t *testing.T) {
	s := openPartsShop(t)
	_, err := s.catalog.Create(s.ctx, map[string]any{"name": "Stocked bundle", "product_type": "bundle", "price": 20, "track_inventory": true})
	s.refused("stock on the bundle", err, "a bundle keeps no stock of its own")
	box := s.bundle("Gift box", 20)
	phone, err := s.catalog.Create(s.ctx, map[string]any{"name": "Phone", "product_type": "standard", "price": 100, "track_inventory": true, "track_serial_numbers": true})
	s.must("phone", err)
	wrapping, err := s.catalog.Create(s.ctx, map[string]any{"name": "Gift wrapping", "product_type": "service", "price": 3})
	s.must("service", err)
	cap := s.product("Cap", 4, false)
	s.must("a cap", s.madeOf(box, part(cap, 1)))
	size, err := s.catalog.Variants().Create(s.ctx, map[string]any{"product_id": cap, "name": "Cap large"})
	s.must("size", err)
	large := conv.AsString(size["id"])
	supply, err := s.inventory.GetProductSupply(s.ctx, inventorytypes.GetProductSupplyRequest{ProductIDs: []string{box}, WarehouseID: s.shelf})
	s.must("supply", err)
	if len(supply.Items) != 1 || !strings.Contains(supply.Items[0].Problem, "choose which one") {
		t.Fatalf("a part that now comes in sizes = %+v", supply.Items)
	}

	s.refused("itself", s.madeOf(box, part(box, 1)), "part of itself")
	s.refused("twice", s.madeOf(box, part(s.tea, 1), part(s.tea, 2)), "listed twice")
	s.refused("nothing of it", s.madeOf(box, part(s.tea, 0)), "how much of it")
	s.refused("a phone by serial number", s.madeOf(box, part(conv.AsString(phone["id"]), 1)), "tracked by serial number")
	s.refused("a service", s.madeOf(box, part(conv.AsString(wrapping["id"]), 1)), "not kept in stock")
	s.refused("a cap of no size", s.madeOf(box, part(cap, 1)), "sizes or colors")
	s.refused("a product nobody has", s.madeOf(box, part(uuid.NewString(), 1)), "not found")
	ribbon := s.product("Ribbon", 1, false)
	s.must("the parts", s.madeOf(box, part(ribbon, 1), catalogtypes.ProductComponentInput{ProductID: cap, VariantID: large, Quantity: 1}))

	got, err := s.catalog.GetProductComponents(s.ctx, catalogtypes.GetProductComponentsRequest{ProductID: box})
	s.must("read", err)
	if !got.Bundle || len(got.Lists) != 1 || len(got.Lists[0].Components) != 2 || got.Lists[0].Components[1].Name != "Cap large" {
		t.Fatalf("the box is made of %+v", got)
	}
	used, err := s.catalog.GetProductComponents(s.ctx, catalogtypes.GetProductComponentsRequest{ProductID: ribbon})
	s.must("read ribbon", err)
	if len(used.PartOf) != 1 || used.PartOf[0].ProductID != box {
		t.Fatalf("the ribbon goes into %+v", used.PartOf)
	}

	s.refused("deleting a part", s.catalog.Delete(s.ctx, ribbon), "Gift box")
	_, err = s.catalog.Update(s.ctx, ribbon, map[string]any{"track_inventory": false})
	s.refused("no longer counting a part", err, "Gift box")
	_, err = s.catalog.Update(s.ctx, ribbon, map[string]any{"track_serial_numbers": true})
	s.refused("tracking a part by serial number", err, "Gift box")
	s.must("empty the box", s.madeOf(box))
	s.must("delete the ribbon", s.catalog.Delete(s.ctx, ribbon))
}
