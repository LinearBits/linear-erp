//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An order for 30 cases of 7 at 10.00 leaves 210 pieces and is 300.00 however
// it is billed: in whole cases, in pieces, or credited back.
func TestSellingInPacks(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Packs", "Packs")
	entityRepo := repository.NewPostgresEntityRepository(db)
	port, txMgr := crud.NewCRUDPort(entityRepo), typedrepo.NewTxManager(db)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{Config: testutil.Config(), Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: txMgr, DB: db})
	finance := financeservice.NewService(deps, finrepo.NewRepository(db))
	registerIntegrationFinancePosting(deps.Registry, finance, port, db, txMgr)
	registerIntegrationCorePorts(deps)
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	inventory := inventoryservice.NewService(deps)
	deps.Registry.Register(plugincaps.CapInvoiceStock, inventory)
	deps.Registry.Register(plugincaps.CapSalesOrderStock, inventory)
	entities := crud.NewServiceRegistry()
	entities.Register("Invoice", finance.Invoices())
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	sales := salesservice.NewService(deps)
	handler := residualFunctionHandler(t, tenantID, companyID, "packs", entityRepo, func(reg *functions.Registry) {
		salesservice.RegisterFunctions(reg, sales)
	})
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-packs", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	_, err := finance.SeedChartOfAccounts(scope, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	create := func(entity string, row map[string]any) string {
		t.Helper()
		row["id"], row["tenant_id"], row["company_id"] = uuid.NewString(), tenantID, companyID
		_, err := port.Create(scope, entity, row)
		must("create "+entity, err)
		return conv.AsString(row["id"])
	}
	warehouse := create("Warehouse", map[string]any{"name": "Main", "code": "MAIN", "is_active": true})
	customer := create("Customer", map[string]any{"full_name": "Cafe"})
	product := create("Product", map[string]any{
		"name": "Cola", "sku": "COLA", "price": 2, "product_type": "standard", "track_inventory": true, "allow_negative_stock": false,
		"packaging": map[string]any{"additional_packages": []any{map[string]any{"package_name": "Case", "units_per_package": 7, "package_price": 10}}},
	})
	create("StockLevel", map[string]any{"product_id": product, "warehouse_id": warehouse, "quantity_on_hand": 300, "quantity_available": 300})

	order, err := sales.SalesOrders().Create(scope, map[string]any{
		"customer_id": customer, "items": []any{map[string]any{"product_id": product, "unit_of_measure": "case", "pack_quantity": 30}},
	})
	must("order", err)
	line := conv.ExtractItems(order["items"])[0].(map[string]any)
	if conv.ToFloat64(line["quantity"]) != 210 || conv.ToFloat64(line["pack_price"]) != 10 || conv.ToFloat64(order["total"]) != 300 {
		t.Fatalf("30 cases = %v, total %v", line, order["total"])
	}
	orderID := conv.AsString(order["id"])
	_, err = sales.SalesOrders().Update(scope, orderID, map[string]any{"status": "confirmed"})
	must("confirm", err)
	bill := func(quantity float64) map[string]any {
		t.Helper()
		body := map[string]any{"sales_order_id": orderID}
		if quantity > 0 {
			body["lines"] = []any{map[string]any{"line": 0, "quantity": quantity}}
		}
		out := decodeFunctionData(t, doFunctionPostIT(t, handler, "/invoiceSalesOrder", body), "invoiceSalesOrder")
		invoice, err := port.Get(scope, "Invoice", conv.AsString(out["invoice_id"]))
		must("read invoice", err)
		return invoice
	}
	itemOf := func(doc map[string]any) map[string]any { return conv.ExtractItems(doc["items"])[0].(map[string]any) }

	cases := bill(70)
	if item := itemOf(cases); conv.ToFloat64(item["pack_quantity"]) != 10 || conv.ToFloat64(cases["total"]) != 100 {
		t.Fatalf("10 cases billed = %v, total %v", item, cases["total"])
	}
	pieces := bill(3)
	if item := itemOf(pieces); item["pack_quantity"] != nil || conv.ToFloat64(pieces["total"]) != 4.29 {
		t.Fatalf("3 pieces billed = %v, total %v", item, pieces["total"])
	}
	rest := bill(0)
	if conv.ToFloat64(rest["total"]) != 195.71 {
		t.Fatalf("the rest = %v, want 195.71", rest["total"])
	}
	var onHand float64
	must("stock", db.QueryRow(ctx, `SELECT SUM(quantity_on_hand)::float8 FROM stock_levels WHERE tenant_id=$1`, tenantID).Scan(&onHand))
	if onHand != 90 {
		t.Fatalf("stock = %v, want 300 less 210", onHand)
	}

	out := decodeFunctionData(t, doFunctionPostIT(t, handler, "/issueCreditNote", map[string]any{
		"invoice_id": cases["id"], "reason": "Damaged", "lines": []any{map[string]any{"line": 0, "quantity": 21}},
	}), "issueCreditNote")
	credit, err := port.Get(scope, "Invoice", conv.AsString(out["credit_note_id"]))
	must("read credit note", err)
	if item := itemOf(credit); conv.ToFloat64(item["pack_quantity"]) != 3 || conv.ToFloat64(credit["total"]) != 30 {
		t.Fatalf("3 cases credited = %v, total %v", item, credit["total"])
	}
}
