//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/stockfacts"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// tradeFixture is a company that sells goods on orders: sales, finance and
// inventory wired together over one database, with a chart of accounts, a
// warehouse and a customer.
type tradeFixture struct {
	t                   *testing.T
	db                  db.Pool
	ctx, scope          context.Context
	tenantID, companyID string
	port                plugincaps.CRUDPort
	deps                pluginkit.ServiceDeps
	finance             financeservice.Service
	inventory           inventoryservice.Service
	sales               salesservice.Service
	handler, entities   http.Handler
	warehouse, customer string
}

// newTradeFixture seeds one; setup changes what its modules are built with.
func newTradeFixture(t *testing.T, name string, setup ...func(*pluginkit.ServiceDeps)) *tradeFixture {
	t.Helper()
	pool, ctx, cancel := openFlowIntegrationDB(t)
	t.Cleanup(cancel)
	f := &tradeFixture{t: t, db: pool, ctx: ctx, tenantID: uuid.NewString(), companyID: uuid.NewString()}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, f.tenantID, f.companyID, name+" Tenant", name+" Company")
	entityRepo := repository.NewPostgresEntityRepository(pool)
	f.port = crud.NewCRUDPort(entityRepo)
	txMgr := typedrepo.NewTxManager(pool)
	base := pluginkit.ServiceDeps{Config: testutil.Config(), Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: txMgr, DB: pool}
	for _, change := range setup {
		change(&base)
	}
	f.deps = httpTestDepsWith(f.port, base)
	f.finance = financeservice.NewService(f.deps, finrepo.NewRepository(pool))
	registerIntegrationFinancePosting(f.deps.Registry, f.finance, f.port, pool, txMgr)
	registerIntegrationCorePorts(f.deps)
	f.deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(pool))
	f.deps.Registry.Register(plugincaps.CapCatalogStockFacts, stockfacts.New(pool))
	f.inventory = inventoryservice.NewService(f.deps)
	f.deps.Registry.Register(plugincaps.CapInvoiceStock, f.inventory)
	f.deps.Registry.Register(plugincaps.CapSalesOrderStock, f.inventory)
	crudRegistry := crud.NewServiceRegistry()
	crudRegistry.Register("Invoice", f.finance.Invoices())
	oldRegistry := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crudRegistry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(oldRegistry) })
	f.sales = salesservice.NewService(f.deps)
	crudRegistry.Register("SalesOrder", f.sales.SalesOrders())
	crudRegistry.Register("Quotation", f.sales.Quotations())
	crudRegistry.Register("SalesDelivery", f.sales.SalesDeliveries())
	registry := functions.NewRegistry()
	salesservice.RegisterFunctions(registry, f.sales)
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: entityRepo, Registry: registry, Authz: permissiveIntegrationAuthPort{},
	})
	f.must("function handler", err)
	f.handler = testutil.NewIntegrationScopeMiddleware(f.tenantID, f.companyID, "it-trade", "tenant_admin")(fh.Routes())
	f.entities = testutil.NewIntegrationScopeMiddleware(f.tenantID, f.companyID, "it-trade", "tenant_admin")(
		adaptershttp.NewEntityHandler(f.port, txMgr, nil, testutil.BusOutbox{}, permissiveIntegrationAuthPort{}).WithRegistry(crudRegistry).Routes())
	f.scope = tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-trade", Role: "tenant_admin"})
	_, err = f.finance.SeedChartOfAccounts(f.scope, financetypes.SeedChartOfAccountsRequest{})
	f.must("seed chart", err)
	f.warehouse = f.create("Warehouse", map[string]any{"name": "Main", "code": "MAIN", "is_active": true})
	f.customer = f.create("Customer", map[string]any{"full_name": name + " Customer"})
	return f
}

func (f *tradeFixture) must(step string, err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("%s: %v", step, err)
	}
}

func (f *tradeFixture) create(entity string, row map[string]any) string {
	f.t.Helper()
	row["id"], row["tenant_id"], row["company_id"] = uuid.NewString(), f.tenantID, f.companyID
	_, err := f.port.Create(f.scope, entity, row)
	f.must("create "+entity, err)
	return conv.AsString(row["id"])
}

// product adds a stocked product at a cost, with quantity of it received into
// the fixture's warehouse.
func (f *tradeFixture) product(name string, cost, quantity float64, extra map[string]any) string {
	f.t.Helper()
	row := map[string]any{"name": name, "sku": strings.ToUpper(name), "product_type": "standard", "track_inventory": true, "cost_price": cost}
	for k, v := range extra {
		row[k] = v
	}
	id := f.create("Product", row)
	if quantity > 0 {
		f.receive(id, f.warehouse, quantity, cost)
	}
	return id
}

func (f *tradeFixture) receive(product, warehouse string, quantity, cost float64) {
	f.t.Helper()
	_, err := f.inventory.AtomicStockUpdate(f.scope, inventorytypes.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: uuid.NewString(),
		Items: []inventorytypes.StockUpdateItem{{ProductID: product, WarehouseID: warehouse, QuantityChange: quantity, UnitCost: cost}},
	})
	f.must("receive", err)
}

// order drafts a sales order; confirmed when confirm is set.
func (f *tradeFixture) order(confirm bool, extra map[string]any, items ...any) string {
	f.t.Helper()
	row := map[string]any{"customer_id": f.customer, "items": items}
	for k, v := range extra {
		row[k] = v
	}
	order, err := f.sales.SalesOrders().Create(f.scope, row)
	f.must("draft order", err)
	id := conv.AsString(order["id"])
	if confirm {
		_, err = f.sales.SalesOrders().Update(f.scope, id, map[string]any{"status": "confirmed"})
		f.must("confirm order", err)
	}
	return id
}

func orderLine(product string, quantity, price float64) map[string]any {
	return map[string]any{"product_id": product, "quantity": quantity, "unit_price": price}
}

// post runs a sales function over HTTP as the fixture's user.
func (f *tradeFixture) post(name string, req any) (int, map[string]any) {
	f.t.Helper()
	body, err := json.Marshal(req)
	f.must("encode", err)
	httpReq := httptest.NewRequest(http.MethodPost, "/"+name, bytes.NewReader(body)).WithContext(f.ctx)
	httpReq.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httpReq)
	var resp map[string]any
	f.must("decode "+rec.Body.String(), json.Unmarshal(rec.Body.Bytes(), &resp))
	if data, ok := resp["data"].(map[string]any); ok && rec.Code == http.StatusOK {
		return rec.Code, data
	}
	return rec.Code, map[string]any{"error": rec.Body.String()}
}

func (f *tradeFixture) run(step, name string, req any) map[string]any {
	f.t.Helper()
	code, out := f.post(name, req)
	if code != http.StatusOK {
		f.t.Fatalf("%s = %d %v", step, code, out)
	}
	return out
}

func (f *tradeFixture) refused(step, name string, req any, want string) {
	f.t.Helper()
	if code, out := f.post(name, req); code == http.StatusOK || !strings.Contains(conv.AsString(out["error"]), want) {
		f.t.Fatalf("%s = %d %v, want a refusal saying %q", step, code, out, want)
	}
}

// save writes a record over HTTP the way the screens do, naming the copy it
// was edited from.
func (f *tradeFixture) save(entity, id string, seen any, patch map[string]any) (int, map[string]any) {
	f.t.Helper()
	body := map[string]any{"__if_updated_at": seen}
	for k, v := range patch {
		body[k] = v
	}
	raw, err := json.Marshal(body)
	f.must("encode", err)
	httpReq := httptest.NewRequest(http.MethodPut, "/"+entity+"/"+id, bytes.NewReader(raw)).WithContext(f.ctx)
	httpReq.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.entities.ServeHTTP(rec, httpReq)
	var resp map[string]any
	f.must("decode "+rec.Body.String(), json.Unmarshal(rec.Body.Bytes(), &resp))
	if data, ok := resp["data"].(map[string]any); ok && rec.Code == http.StatusOK {
		return rec.Code, data
	}
	return rec.Code, map[string]any{"error": rec.Body.String()}
}

// stock is what the company holds of a product and what of it is set aside.
func (f *tradeFixture) stock(product string) (onHand, reserved float64) {
	f.t.Helper()
	f.must("read stock", f.db.QueryRow(f.ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8, COALESCE(SUM(quantity_reserved), 0)::float8
		FROM stock_levels WHERE tenant_id = $1 AND product_id = $2`, f.tenantID, product).Scan(&onHand, &reserved))
	return onHand, reserved
}

func (f *tradeFixture) wantStock(step, product string, onHand, reserved float64) {
	f.t.Helper()
	if gotHand, gotHeld := f.stock(product); gotHand != onHand || gotHeld != reserved {
		f.t.Fatalf("%s: %v on hand and %v held, want %v and %v", step, gotHand, gotHeld, onHand, reserved)
	}
}

func (f *tradeFixture) row(entity, id string) map[string]any {
	f.t.Helper()
	row, err := f.port.Get(f.scope, entity, id)
	f.must("read "+entity, err)
	return row
}

// receiveBatches brings batches of a batch-tracked product into the fixture's
// warehouse.
func (f *tradeFixture) receiveBatches(product string, cost float64, batches map[string]float64) {
	f.t.Helper()
	item := inventorytypes.StockUpdateItem{ProductID: product, WarehouseID: f.warehouse, UnitCost: cost}
	for number, quantity := range batches {
		item.QuantityChange += quantity
		item.Batches = append(item.Batches, plugincaps.StockBatch{BatchNumber: number, Quantity: quantity})
	}
	_, err := f.inventory.AtomicStockUpdate(f.scope, inventorytypes.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: uuid.NewString(), Items: []inventorytypes.StockUpdateItem{item},
	})
	f.must("receive batches", err)
}
