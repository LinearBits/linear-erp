//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	platformadminrepo "github.com/LinearBits/linear-erp/internal/modules/platformadmin/repository"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestFirstSalesInvoiceHTTPFlow(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "First Invoice Tenant", "First Invoice Company")
	entityRepo := repository.NewPostgresEntityRepository(db)
	port := crud.NewCRUDPort(entityRepo)
	txMgr := typedrepo.NewTxManager(db)
	auditWriter := crud.NewRepoAuditWriter(entityRepo)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{
		Config: testutil.Config(), Audit: auditWriter, TxMgr: txMgr, DB: db,
	})
	financeRepo := finrepo.NewRepository(db)
	finance := financeservice.NewService(deps, financeRepo)
	registerIntegrationFinancePosting(deps.Registry, finance, port, db, txMgr)
	registerIntegrationCorePorts(deps)
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	deps.Registry.Register(plugincaps.CapInvoiceStock, inventoryservice.NewService(deps))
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
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-first-invoice", "tenant_admin")(fh.Routes())
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-first-invoice", Role: "tenant_admin"})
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
	get := func(entity, id string) map[string]any {
		t.Helper()
		row, err := port.Get(scope, entity, id)
		must("get "+entity, err)
		return row
	}
	invoiceOrder := func(orderID, warehouseID string) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(salesservice.InvoiceSalesOrderRequest{SalesOrderID: orderID, WarehouseID: warehouseID})
		must("encode invoice request", err)
		req := httptest.NewRequest(http.MethodPost, "/invoiceSalesOrder", bytes.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	readInvoiceID := func(rec *httptest.ResponseRecorder) string {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("invoice request returned %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Data salesservice.InvoiceSalesOrderResult `json:"data"`
		}
		must("decode invoice response", json.Unmarshal(rec.Body.Bytes(), &resp))
		if resp.Data.InvoiceID == "" {
			t.Fatalf("response did not identify invoice: %s", rec.Body.String())
		}
		return resp.Data.InvoiceID
	}
	customerID := create("Customer", map[string]any{"full_name": "First Customer"})
	serviceID := create("Product", map[string]any{"name": "First Consulting Session", "sku": "CONSULTING", "product_type": "service", "track_inventory": true})
	lines := func(productID string) []any {
		return []any{map[string]any{"product_id": productID, "quantity": 2, "unit_price": 75}}
	}
	quote, err := sales.Quotations().Create(scope, map[string]any{"customer_id": customerID, "items": lines(serviceID)})
	must("draft quotation", err)
	quoteID := conv.AsString(quote["id"])
	for _, status := range []string{"sent", "accepted"} {
		_, err = sales.Quotations().Update(scope, quoteID, map[string]any{"status": status})
		must("mark quotation "+status, err)
	}
	converted, err := sales.ConvertQuotation(scope, salesservice.ConvertQuotationRequest{QuotationID: quoteID})
	must("convert quotation", err)
	_, err = sales.SalesOrders().Update(scope, converted.SalesOrderID, map[string]any{"status": "confirmed"})
	must("confirm service order", err)
	serviceInvoiceID := readInvoiceID(invoiceOrder(converted.SalesOrderID, ""))
	invoice := get("Invoice", serviceInvoiceID)
	if conv.AsString(invoice["status"]) != "sent" || conv.ToFloat64(invoice["balance_due"]) != 150 || conv.AsString(invoice["warehouse_id"]) != "" {
		t.Fatalf("first service invoice must be issued for 150 without a warehouse: %+v", invoice)
	}
	payment, err := finance.Payments().Create(scope, map[string]any{
		"payment_type": "receipt", "status": "completed", "amount": 150, "payment_method": "cash",
		"reference_type": "invoice", "reference_id": serviceInvoiceID,
	})
	must("record receipt against service invoice", err)
	invoice = get("Invoice", serviceInvoiceID)
	if conv.AsString(invoice["status"]) != "paid" || conv.ToFloat64(invoice["balance_due"]) != 0 {
		t.Fatalf("first service invoice must be settled: %+v", invoice)
	}
	simulatedImpersonation := tenant.FromContext(scope)
	simulatedImpersonation.ImpersonatorID = "it-first-platform-operator"
	simulatedImpersonation.ImpersonatorRole = "platform_admin"
	auditWriter.Write(tenant.WithScope(scope, simulatedImpersonation), "SalesOrder", converted.SalesOrderID, "confirm_override", nil)
	rows, err := platformadminrepo.NewRepository(db).AuditLogs(ctx, tenantID, []string{"create", "confirm_override"}, nil, nil, "", 50)
	must("read first trade audit trail", err)
	var invoiceAudited, paymentAudited, impersonationAudited bool
	for _, row := range rows {
		switch row["entity_id"] {
		case serviceInvoiceID:
			invoiceAudited = row["entity_type"] == "Invoice" && row["actor_id"] == "it-first-invoice" && row["company_id"] == companyID
		case payment["id"]:
			paymentAudited = row["entity_type"] == "Payment" && row["actor_id"] == "it-first-invoice" && row["company_id"] == companyID
		case converted.SalesOrderID:
			if row["action"] == "confirm_override" {
				impersonationAudited = row["actor_id"] == "it-first-invoice" && row["impersonator_id"] == "it-first-platform-operator" && row["impersonator_role"] == "platform_admin"
			}
		}
	}
	if !invoiceAudited || !paymentAudited || !impersonationAudited {
		t.Fatalf("audit trail missing first trade entries: invoice=%v payment=%v impersonation=%v, %d audit rows", invoiceAudited, paymentAudited, impersonationAudited, len(rows))
	}

	main := create("Warehouse", map[string]any{"name": "Main", "code": "MAIN", "is_active": true})
	docks := create("Warehouse", map[string]any{"name": "Docks", "code": "DOCKS", "is_active": true})
	goodsID := create("Product", map[string]any{"name": "First Stocked Item", "sku": "STOCKED", "product_type": "standard", "track_inventory": true})
	for _, warehouse := range []string{main, docks} {
		create("StockLevel", map[string]any{"product_id": goodsID, "warehouse_id": warehouse, "quantity_on_hand": 5, "quantity_available": 5})
	}
	order, err := sales.SalesOrders().Create(scope, map[string]any{"customer_id": customerID, "items": lines(goodsID)})
	must("draft stocked order", err)
	orderID := conv.AsString(order["id"])
	_, err = sales.SalesOrders().Update(scope, orderID, map[string]any{"status": "confirmed"})
	must("confirm stocked order", err)
	if rejected := invoiceOrder(orderID, ""); rejected.Code != http.StatusUnprocessableEntity || !strings.Contains(rejected.Body.String(), "warehouse") {
		t.Fatalf("ambiguous warehouse must be rejected: %d %s", rejected.Code, rejected.Body.String())
	}
	goodsInvoiceID := readInvoiceID(invoiceOrder(orderID, docks))
	if replay := readInvoiceID(invoiceOrder(orderID, docks)); replay != goodsInvoiceID {
		t.Fatalf("retry returned invoice %s, want %s", replay, goodsInvoiceID)
	}
	var movedWarehouse string
	var moved, movementCount float64
	must("read posted stock movement", db.QueryRow(ctx, `
		SELECT min(warehouse_id::text), sum(quantity), count(*)::float8
		FROM stock_movements WHERE tenant_id = $1 AND reference_type = 'invoice' AND reference_id = $2`,
		tenantID, goodsInvoiceID).Scan(&movedWarehouse, &moved, &movementCount))
	if movedWarehouse != docks || moved != -2 || movementCount != 1 {
		t.Fatalf("invoice must move two units from the selected warehouse once, got %s / %v / %v", movedWarehouse, moved, movementCount)
	}
}

// TestSalesDocumentsIntegration: on Postgres, a quotation is numbered and
// priced by the server, freezes its lines once sent, and converts once into a
// numbered pending sales order at the quoted lines and totals. The flow
// company has no tax zone, so its documents are untaxed.
func TestSalesDocumentsIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
		Config: testutil.Config(), Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: typedrepo.NewTxManager(db), DB: db,
	})
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	svc := salesservice.NewService(deps)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-docs-user", Role: "tenant_admin"})

	quotation, err := svc.Quotations().Create(scoped, map[string]any{
		"customer_id": testutil.SaleFixtureCustomerID,
		"status":      "accepted", // ignored: a quotation starts as a draft
		"total":       1,          // ignored: the server prices the document
		"items": []any{
			map[string]any{"product_id": testutil.SaleFixtureProductID, "quantity": 3, "unit_price": 10, "discount": 10, "discount_type": "percent"},
			map[string]any{"product_id": testutil.SaleFixtureProductID, "quantity": 1, "unit_price": 5, "subtotal": 999},
		},
		"discount_amount": 2,
		"tax_amount":      4, // ignored: the tax engine taxes the lines
	})
	if err != nil {
		t.Fatalf("create quotation: %v", err)
	}
	qid := conv.AsString(quotation["id"])
	if got := conv.AsString(quotation["status"]); got != "draft" {
		t.Fatalf("new quotation status = %q, want draft", got)
	}
	if got := conv.AsString(quotation["quotation_number"]); !strings.HasPrefix(got, "QT-") {
		t.Fatalf("quotation_number = %q, want QT-…", got)
	}
	// Lines 27 + 5 = 32, less 2 discount = 30, untaxed.
	if sub, tax, total := conv.ToFloat64(quotation["subtotal"]), conv.ToFloat64(quotation["tax_amount"]), conv.ToFloat64(quotation["total"]); sub != 30 || tax != 0 || total != 30 {
		t.Fatalf("quotation subtotal/tax/total = %v/%v/%v, want 30/0/30", sub, tax, total)
	}

	if _, err := svc.ConvertQuotation(scoped, salesservice.ConvertQuotationRequest{QuotationID: qid}); err == nil {
		t.Fatal("converting a draft quotation succeeded")
	}
	for _, status := range []string{"sent", "accepted"} {
		if _, err := svc.Quotations().Update(scoped, qid, map[string]any{"status": status}); err != nil {
			t.Fatalf("mark quotation %s: %v", status, err)
		}
	}
	if _, err := svc.Quotations().Update(scoped, qid, map[string]any{"status": "converted"}); err == nil {
		t.Fatal("marking a quotation converted without converting it succeeded")
	}
	if _, err := svc.Quotations().Update(scoped, qid, map[string]any{"discount_amount": 0}); err == nil {
		t.Fatal("repricing an accepted quotation succeeded")
	}

	converted, err := svc.ConvertQuotation(scoped, salesservice.ConvertQuotationRequest{QuotationID: qid})
	if err != nil {
		t.Fatalf("convert quotation: %v", err)
	}
	if !strings.HasPrefix(converted.OrderNumber, "SO-") {
		t.Fatalf("order_number = %q, want SO-…", converted.OrderNumber)
	}
	order, err := svc.SalesOrders().Get(scoped, converted.SalesOrderID)
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	if conv.AsString(order["status"]) != "pending" || conv.AsString(order["quotation_id"]) != qid ||
		conv.ToFloat64(order["total"]) != 30 || len(conv.ExtractItems(order["items"])) != 2 {
		t.Fatalf("order = %+v, want a pending order for the quotation totalling 30 with 2 lines", order)
	}
	stored, err := svc.Quotations().Get(scoped, qid)
	if err != nil {
		t.Fatalf("get quotation: %v", err)
	}
	if conv.AsString(stored["status"]) != "converted" || conv.AsString(stored["sales_order_id"]) != converted.SalesOrderID {
		t.Fatalf("quotation = %+v, want converted to %s", stored, converted.SalesOrderID)
	}

	again, err := svc.ConvertQuotation(scoped, salesservice.ConvertQuotationRequest{QuotationID: qid})
	if err != nil || again.SalesOrderID != converted.SalesOrderID {
		t.Fatalf("second convert = %+v, %v; want the same order", again, err)
	}
	if err := svc.Quotations().Delete(scoped, qid); err == nil {
		t.Fatal("deleting a converted quotation succeeded")
	}
}

// TestSalesDocumentTaxIntegration: on Postgres, a company's default tax zone
// taxes its documents' lines: the zone's general rules on every line, a
// category's rules on its products, a compound rule on the tax before it, a
// product's own rate alone and the exempt category not at all.
func TestSalesDocumentTaxIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	// A company of this test only: a default zone changes every sale's tax.
	tenantID, _ := ensureFlowIntegrationFixtures(ctx, t, db)
	// Company ids are entity ids (UUIDs): pricing reads the company row.
	const companyID = "3f7b2c90-1d4e-4a6b-9c21-5e8d0a7f4001"
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Tax Integration Company")
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	clean := func() {
		for _, table := range []string{"quotations", "tax_rules", "tax_zones", "products", "customers"} {
			// Background: cleanup runs after the test's context is cancelled.
			if _, err := db.Exec(context.Background(), `DELETE FROM `+table+` WHERE company_id = $1`, companyID); err != nil {
				t.Errorf("clean %s: %v", table, err)
			}
		}
	}
	clean()
	t.Cleanup(clean)
	zoneID := uuid.NewString()
	exec(`INSERT INTO tax_zones (id, tenant_id, company_id, name, is_default) VALUES ($1, $2, $3, 'Home', true)`, zoneID, tenantID, companyID)
	for _, r := range []struct {
		id, category string
		rate         float64
		priority     int
		compound     bool
	}{
		{"it-vat", "", 10, 1, false},
		{"it-lux", "luxury", 5, 2, false},
		{"it-levy", "", 2, 3, true},
	} {
		exec(`INSERT INTO tax_rules (id, tenant_id, company_id, tax_zone_id, name, rate, priority, is_compound, product_category)
			VALUES ($1, $2, $3, $4, $1, $5, $6, $7, NULLIF($8, ''))`,
			r.id, tenantID, companyID, zoneID, r.rate, r.priority, r.compound, r.category)
	}
	customerID := uuid.NewString()
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Tax Customer')`, customerID, tenantID, companyID)
	products := map[string]string{"plain": "", "luxury": "luxury", "exempt": "exempt", "own": ""}
	ids := map[string]string{}
	for name, category := range products {
		ids[name] = uuid.NewString()
		exec(`INSERT INTO products (id, tenant_id, company_id, name, price, sku, tax_category, tax_rate)
			VALUES ($1, $2, $3, $4, 100, $5, NULLIF($6, ''), $7)`,
			ids[name], tenantID, companyID, name, "TX-"+ids[name][:8], category, map[bool]any{true: 7.0, false: nil}[name == "own"])
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
		Config: testutil.Config(), Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: typedrepo.NewTxManager(db), DB: db,
	})
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	svc := salesservice.NewService(deps)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-tax-user", Role: "tenant_admin"})

	line := func(name string) map[string]any {
		return map[string]any{"product_id": ids[name], "quantity": 1, "unit_price": 100}
	}
	quotation, err := svc.Quotations().Create(scoped, map[string]any{
		"customer_id": customerID,
		"items":       []any{line("plain"), line("luxury"), line("exempt"), line("own")},
	})
	if err != nil {
		t.Fatalf("create quotation: %v", err)
	}
	// plain: 10 + 2% of 110 = 12.20; luxury: 10 + 5 + 2% of 115 = 17.30;
	// exempt: 0; the product's own rate takes precedence over the zone: 7.
	want := []float64{12.2, 17.3, 0, 7}
	items := conv.ExtractItems(quotation["items"])
	for i, w := range want {
		if got := conv.ToFloat64(items[i].(map[string]any)["tax_amount"]); math.Abs(got-w) > 1e-9 {
			t.Fatalf("line %d tax = %v, want %v (lines %+v)", i, got, w, items)
		}
	}
	if tax, total := conv.ToFloat64(quotation["tax_amount"]), conv.ToFloat64(quotation["total"]); math.Abs(tax-36.5) > 1e-9 || math.Abs(total-436.5) > 1e-9 {
		t.Fatalf("quotation tax/total = %v/%v, want 36.5/436.5", tax, total)
	}

	rates, err := svc.(*salesservice.DefaultService).GetSaleTaxRates(scoped, struct{}{})
	if err != nil {
		t.Fatalf("sale tax rates: %v", err)
	}
	categories, _ := rates["category_rates"].(map[string]float64)
	if math.Abs(conv.ToFloat64(rates["default_rate"])-12.2) > 1e-9 || math.Abs(categories["luxury"]-17.3) > 1e-9 {
		t.Fatalf("sale tax rates = %+v, want default 12.2 and luxury 17.3", rates)
	}
}
