//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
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

// A confirmed order holds its stock, is invoiced in parts within what each
// line has open (each part shipping its goods from the hold and carrying its
// share of the order discount), becomes invoiced when the last part is
// issued, and goes back to processing with its stock held again when a part
// is voided.
func TestSalesOrderInvoicedInPartsHTTPFlow(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Part Invoice Tenant", "Part Invoice Company")
	entityRepo := repository.NewPostgresEntityRepository(db)
	port := crud.NewCRUDPort(entityRepo)
	txMgr := typedrepo.NewTxManager(db)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{
		Config: testutil.Config(), Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: txMgr, DB: db,
	})
	finance := financeservice.NewService(deps, finrepo.NewRepository(db))
	registerIntegrationFinancePosting(deps.Registry, finance, port, db, txMgr)
	registerIntegrationCorePorts(deps)
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	inventory := inventoryservice.NewService(deps)
	deps.Registry.Register(plugincaps.CapInvoiceStock, inventory)
	deps.Registry.Register(plugincaps.CapSalesOrderStock, inventory)
	crudRegistry := crud.NewServiceRegistry()
	crudRegistry.Register("Invoice", finance.Invoices())
	oldRegistry := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crudRegistry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(oldRegistry) })
	sales := salesservice.NewService(deps)
	registry := functions.NewRegistry()
	salesservice.RegisterFunctions(registry, sales)
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: entityRepo, Registry: registry, Authz: permissiveIntegrationAuthPort{},
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-part-invoice", "tenant_admin")(fh.Routes())
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-part-invoice", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	_, err = finance.SeedChartOfAccounts(scope, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	create := func(entity string, row map[string]any) string {
		t.Helper()
		row["id"], row["tenant_id"], row["company_id"] = uuid.NewString(), tenantID, companyID
		_, err := port.Create(scope, entity, row)
		must("create "+entity, err)
		return conv.AsString(row["id"])
	}
	invoiceOrder := func(req salesservice.InvoiceSalesOrderRequest) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(req)
		must("encode invoice request", err)
		httpReq := httptest.NewRequest(http.MethodPost, "/invoiceSalesOrder", bytes.NewReader(body)).WithContext(ctx)
		httpReq.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httpReq)
		return rec
	}
	invoiceID := func(rec *httptest.ResponseRecorder) string {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("invoice request returned %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Data salesservice.InvoiceSalesOrderResult `json:"data"`
		}
		must("decode invoice response", json.Unmarshal(rec.Body.Bytes(), &resp))
		return resp.Data.InvoiceID
	}
	stock := func(productID string) (onHand, reserved float64) {
		t.Helper()
		must("read stock", db.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8, COALESCE(SUM(quantity_reserved), 0)::float8
			FROM stock_levels WHERE tenant_id = $1 AND product_id = $2`, tenantID, productID).Scan(&onHand, &reserved))
		return onHand, reserved
	}
	orderState := func(orderID string) (string, float64) {
		t.Helper()
		order, err := port.Get(scope, "SalesOrder", orderID)
		must("read order", err)
		items := conv.ExtractItems(order["items"])
		return conv.AsString(order["status"]), conv.ToFloat64(items[0].(map[string]any)["invoiced_quantity"])
	}

	create("Warehouse", map[string]any{"name": "Main", "code": "MAIN", "is_active": true})
	customerID := create("Customer", map[string]any{"full_name": "Part Customer"})
	goodsID := create("Product", map[string]any{"name": "Crate", "sku": "CRATE", "product_type": "standard", "track_inventory": true, "allow_negative_stock": false})
	order, err := sales.SalesOrders().Create(scope, map[string]any{
		"customer_id": customerID, "discount_amount": 6,
		"items": []any{map[string]any{"product_id": goodsID, "quantity": 6, "unit_price": 10}},
	})
	must("draft order", err)
	orderID := conv.AsString(order["id"])
	var warehouseID string
	must("read warehouse", db.QueryRow(ctx, `SELECT id::text FROM warehouses WHERE tenant_id = $1`, tenantID).Scan(&warehouseID))
	create("StockLevel", map[string]any{"product_id": goodsID, "warehouse_id": warehouseID, "quantity_on_hand": 10, "quantity_available": 10})

	_, err = sales.SalesOrders().Update(scope, orderID, map[string]any{"status": "confirmed"})
	must("confirm order", err)
	if onHand, reserved := stock(goodsID); onHand != 10 || reserved != 6 {
		t.Fatalf("confirmed: on hand %v reserved %v, want 10 and 6", onHand, reserved)
	}

	first := invoiceID(invoiceOrder(salesservice.InvoiceSalesOrderRequest{SalesOrderID: orderID, Lines: []salesservice.InvoiceSalesOrderLine{{Line: 0, Quantity: 2}}}))
	invoice, err := port.Get(scope, "Invoice", first)
	must("read first invoice", err)
	if conv.AsString(invoice["status"]) != "sent" || conv.ToFloat64(invoice["discount"]) != 2 || conv.ToFloat64(invoice["total"]) != 18 {
		t.Fatalf("first part = status %v discount %v total %v, want sent, 2 and 18", invoice["status"], invoice["discount"], invoice["total"])
	}
	if status, invoiced := orderState(orderID); status != "processing" || invoiced != 2 {
		t.Fatalf("after the first part: %s with %v invoiced, want processing and 2", status, invoiced)
	}
	if onHand, reserved := stock(goodsID); onHand != 8 || reserved != 4 {
		t.Fatalf("after the first part: on hand %v reserved %v, want 8 and 4", onHand, reserved)
	}
	if over := invoiceOrder(salesservice.InvoiceSalesOrderRequest{SalesOrderID: orderID, Lines: []salesservice.InvoiceSalesOrderLine{{Line: 0, Quantity: 5}}}); over.Code != http.StatusUnprocessableEntity {
		t.Fatalf("5 of the 4 open: %d %s, want refused", over.Code, over.Body.String())
	}

	rest := invoiceID(invoiceOrder(salesservice.InvoiceSalesOrderRequest{SalesOrderID: orderID}))
	invoice, err = port.Get(scope, "Invoice", rest)
	must("read closing invoice", err)
	if conv.ToFloat64(invoice["discount"]) != 4 || conv.ToFloat64(invoice["total"]) != 36 {
		t.Fatalf("closing part = discount %v total %v, want the rest of the discount (4) and 36", invoice["discount"], invoice["total"])
	}
	if status, invoiced := orderState(orderID); status != "invoiced" || invoiced != 6 {
		t.Fatalf("after the last part: %s with %v invoiced, want invoiced and 6", status, invoiced)
	}
	if onHand, reserved := stock(goodsID); onHand != 4 || reserved != 0 {
		t.Fatalf("after the last part: on hand %v reserved %v, want 4 and 0", onHand, reserved)
	}

	_, err = finance.Invoices().Update(scope, rest, map[string]any{"status": "voided"})
	must("void the closing part", err)
	if status, invoiced := orderState(orderID); status != "processing" || invoiced != 2 {
		t.Fatalf("after voiding the last part: %s with %v invoiced, want processing and 2", status, invoiced)
	}
	if onHand, reserved := stock(goodsID); onHand != 8 || reserved != 4 {
		t.Fatalf("after voiding the last part: on hand %v reserved %v, want 8 and 4 held again", onHand, reserved)
	}
	again := invoiceID(invoiceOrder(salesservice.InvoiceSalesOrderRequest{SalesOrderID: orderID}))
	if again == rest || again == "" {
		t.Fatalf("re-invoicing the voided part returned %q", again)
	}
	if status, _ := orderState(orderID); status != "invoiced" {
		t.Fatalf("after re-invoicing: %s, want invoiced", status)
	}
}
