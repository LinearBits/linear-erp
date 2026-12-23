//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	catalogservice "github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	purchasingmodule "github.com/LinearBits/linear-erp/internal/modules/purchasing"
	purchasingrepo "github.com/LinearBits/linear-erp/internal/modules/purchasing/repository"
	purchasingservice "github.com/LinearBits/linear-erp/internal/modules/purchasing/service"
	receivingmodule "github.com/LinearBits/linear-erp/internal/modules/receiving"
	receivingservice "github.com/LinearBits/linear-erp/internal/modules/receiving/service"
	vendorsmodule "github.com/LinearBits/linear-erp/internal/modules/vendors"
	vendorsservice "github.com/LinearBits/linear-erp/internal/modules/vendors/service"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/callscope"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// buyingApp is the buying side of the ERP over a database of its own tenant:
// catalog, suppliers, purchase orders, receiving and stock, reached the way a
// browser reaches them and with the real permissions.
type buyingApp struct {
	t                         *testing.T
	db                        *pgxpool.Pool
	ctx                       context.Context
	deps                      pluginkit.ServiceDeps
	tenantID, companyID       string
	warehouseID, vendorID     string
	entities, functionsRouter http.Handler
	purchasing                *purchasingservice.DomainService
}

func newBuyingApp(t *testing.T) *buyingApp {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	t.Cleanup(cancel)
	a := &buyingApp{t: t, db: db, ctx: ctx, tenantID: uuid.NewString(), companyID: uuid.NewString()}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, a.tenantID, a.companyID, "Buying", "Buying")
	seedSaleJournalChart(ctx, t, db, a.tenantID, a.companyID, []saleJournalAccount{
		{"1200", "Inventory", "asset", "inventory"},
		{"2000", "Accounts Payable", "liability", "accounts_payable"},
		{"2010", "Goods Received Not Invoiced", "liability", "goods_received_not_invoiced"},
		{"5150", "Purchase Price Variance", "expense", "purchase_price_variance"},
		{"5200", "Inventory Adjustments", "expense", "inventory_adjustment"},
	})
	a.warehouseID, a.vendorID = a.warehouse("Main"), a.vendor("Mill")

	repo := repository.NewPostgresEntityRepository(db)
	port, tx, bus := crud.NewCRUDPort(repo), typedrepo.NewTxManager(db), events.NewBus()
	financeDeps := httpTestDepsWith(port, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: bus, TxMgr: tx})
	financeDeps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	finance := financeservice.NewService(financeDeps, finrepo.NewRepository(db))
	registry := newIntegrationRegistryAs(port, authztest.RealAuthorizationPort())
	registry.Register(plugincaps.CapFinanceLookup, plugincaps.NewCRUDFinanceLookup(port))
	deps := depstest.Complete(pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: bus, TxMgr: tx, DB: db, CRUD: port, Registry: registry})
	a.deps = deps
	inventory := inventoryservice.NewService(deps)
	vendors := vendorsservice.New(deps)
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(finance, port))
	deps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(inventory))
	deps.Registry.Register(plugincaps.CapPurchasingReceive, purchasingmodule.NewPurchasingReceivePort())
	deps.Registry.Register(plugincaps.CapInventoryTracking, inventorymodule.NewInventoryTrackingPort(db, integrationStockFacts(db)))
	deps.Registry.Register(plugincaps.CapVendorLookup, vendorsmodule.NewVendorLookupPort(vendors))
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	registerIntegrationReceivingPorts(t, deps.Registry, db, finance)

	reg := crud.NewServiceRegistry()
	item := crud.EntityConfigFor("VendorItem", "vendors")
	vendors.ConfigureItem(&item)
	reg.Register("VendorItem", crud.NewCompositeServiceFromDeps(item, deps))
	orders := purchasingservice.NewService(deps)
	rfq, quotations := purchasingservice.NewRFQServices(deps)
	purchasingmodule.RegisterCRUDServices(reg.Binder(), orders, rfq, quotations, purchasingservice.NewPurchaseRequestService(deps))
	reg.Register("ProductWarehouseSetting", inventory.WarehouseLevels())
	deps.Registry.Register(plugincaps.CapInventoryReorder, inventorymodule.NewReorderPort(db, integrationStockFacts(db)))
	a.purchasing = purchasingservice.NewDomain(deps, purchasingrepo.NewRepository(db), orders, nil)
	a.entities = adaptershttp.NewEntityHandler(port, tx, nil, outbox.NewPostgresOutbox(db), authztest.RealAuthorizationPort()).WithRegistry(reg).Routes()

	fns := functions.NewRegistry()
	fns.SetCallGuard(callscope.Guard(repo))
	catalogservice.RegisterFunctions(fns, catalogservice.NewService(deps))
	vendorsservice.RegisterFunctions(fns, vendors)
	purchasingservice.RegisterFunctions(fns, a.purchasing)
	receivingservice.RegisterFunctions(fns, receivingmodule.NewReceiver(deps))
	inventoryservice.RegisterFunctions(fns, inventory)
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: fns, Authz: authztest.RealAuthorizationPort()})
	if err != nil {
		t.Fatal(err)
	}
	a.functionsRouter = handler.Routes()
	return a
}

func (a *buyingApp) exec(sql string, args ...any) {
	a.t.Helper()
	if _, err := a.db.Exec(a.ctx, sql, args...); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
}

func (a *buyingApp) number(sql string, args ...any) float64 {
	a.t.Helper()
	var out float64
	if err := a.db.QueryRow(a.ctx, sql, args...).Scan(&out); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
	return out
}

func (a *buyingApp) warehouse(name string) string {
	id := uuid.NewString()
	a.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1,$2,$3,$4)`, id, a.tenantID, a.companyID, name)
	return id
}

func (a *buyingApp) vendor(name string) string {
	id := uuid.NewString()
	a.exec(`INSERT INTO vendors (id, tenant_id, company_id, name, status, currency) VALUES ($1,$2,$3,$4,'active','USD')`, id, a.tenantID, a.companyID, name)
	return id
}

// product adds a product that comes in the given packs.
func (a *buyingApp) product(name string, packs ...map[string]any) string {
	id := uuid.NewString()
	packaging, _ := json.Marshal(map[string]any{"additional_packages": packs})
	a.exec(`INSERT INTO products (id, tenant_id, company_id, name, price, sku, packaging) VALUES ($1,$2,$3,$4,9,$1,$5)`, id, a.tenantID, a.companyID, name, packaging)
	return id
}

func (a *buyingApp) onHand(productID, warehouseID string) float64 {
	a.t.Helper()
	return a.number(`SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels WHERE tenant_id=$1 AND company_id=$2 AND product_id=$3 AND warehouse_id=$4`,
		a.tenantID, a.companyID, productID, warehouseID)
}

func (a *buyingApp) stock(productID, warehouseID string, quantity float64) {
	a.exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available) VALUES (gen_random_uuid(),$1,$2,$3,$4,$5,$5)`,
		a.tenantID, a.companyID, productID, warehouseID, quantity)
}

// caller is who sends a request; branches holds their role to some warehouses.
type caller struct {
	user, role, company string
	branches            []string
}

func (a *buyingApp) send(router http.Handler, by caller, method, path string, body map[string]any) (*httptest.ResponseRecorder, map[string]any) {
	a.t.Helper()
	if by.role == "" {
		by.role = "manager"
	}
	if by.user == "" {
		by.user = "it-" + by.role
	}
	if by.company == "" {
		by.company = a.companyID
	}
	scope := tenant.Scope{TenantID: a.tenantID, CompanyID: by.company, UserID: by.user, Role: by.role, Held: tenant.Held(by.branches, nil)}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(platformhttp.WithClaimsForTest(tenant.WithScope(r.Context(), scope),
			&platformauth.Claims{UserID: scope.UserID, TenantID: a.tenantID, Role: by.role})))
	})
	rec := doEntityRequestIT(a.t, h, method, path, body)
	var decoded struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	return rec, decoded.Data
}

func (a *buyingApp) entity(want int, by caller, method, path string, body map[string]any) map[string]any {
	a.t.Helper()
	rec, data := a.send(a.entities, by, method, path, body)
	if rec.Code != want {
		a.t.Fatalf("%s %s %v = %d %s, want %d", method, path, body, rec.Code, rec.Body.String(), want)
	}
	return data
}

func (a *buyingApp) call(want int, by caller, function string, body map[string]any) map[string]any {
	a.t.Helper()
	rec, data := a.send(a.functionsRouter, by, http.MethodPost, "/"+function, body)
	if rec.Code != want {
		a.t.Fatalf("%s %v = %d %s, want %d", function, body, rec.Code, rec.Body.String(), want)
	}
	return data
}
