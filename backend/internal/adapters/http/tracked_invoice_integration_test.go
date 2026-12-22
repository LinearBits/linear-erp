//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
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
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An order for a serial-tracked and a batch-tracked product is invoiced with
// the units it ships, and its credit note takes back only units of those.
func TestTrackedOrderInvoiceAndCreditNoteHTTPFlow(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Tracked Tenant", "Tracked Company")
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
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-tracked", "tenant_admin")(fh.Routes())
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-tracked", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	call := func(name string, req any) (int, map[string]any) {
		t.Helper()
		body, err := json.Marshal(req)
		must("encode", err)
		httpReq := httptest.NewRequest(http.MethodPost, "/"+name, bytes.NewReader(body)).WithContext(ctx)
		httpReq.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httpReq)
		var resp map[string]any
		must("decode "+rec.Body.String(), json.Unmarshal(rec.Body.Bytes(), &resp))
		if data, ok := resp["data"].(map[string]any); ok && rec.Code == http.StatusOK {
			return rec.Code, data
		}
		return rec.Code, map[string]any{"error": rec.Body.String()}
	}
	refused := func(step, name string, req any, want string) {
		t.Helper()
		if code, out := call(name, req); code == http.StatusOK || !strings.Contains(conv.AsString(out["error"]), want) {
			t.Fatalf("%s = %d %v, want a refusal saying %q", step, code, out, want)
		}
	}
	create := func(entity string, row map[string]any) string {
		t.Helper()
		row["id"], row["tenant_id"], row["company_id"] = uuid.NewString(), tenantID, companyID
		_, err := port.Create(scope, entity, row)
		must("create "+entity, err)
		return conv.AsString(row["id"])
	}
	_, err = finance.SeedChartOfAccounts(scope, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	warehouse := create("Warehouse", map[string]any{"name": "Main", "code": "MAIN", "is_active": true})
	customer := create("Customer", map[string]any{"full_name": "Tracked Customer"})
	phone := create("Product", map[string]any{"name": "Phone", "product_type": "standard", "track_inventory": true, "track_serial_numbers": true, "cost_price": 5})
	milk := create("Product", map[string]any{"name": "Milk", "product_type": "standard", "track_inventory": true, "track_batches": true, "cost_price": 1})
	_, err = inventory.AtomicStockUpdate(scope, inventorytypes.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: uuid.NewString(),
		Items: []inventorytypes.StockUpdateItem{
			{ProductID: phone, WarehouseID: warehouse, QuantityChange: 3},
			{ProductID: milk, WarehouseID: warehouse, QuantityChange: 9, Batches: []plugincaps.StockBatch{{BatchNumber: "M1", Quantity: 4}, {BatchNumber: "M2", Quantity: 5}}},
		},
	})
	must("receive", err)
	for _, sn := range []string{"P1", "P2", "P3"} {
		create("SerialNumber", map[string]any{"product_id": phone, "warehouse_id": warehouse, "serial": sn, "status": "available"})
	}
	order, err := sales.SalesOrders().Create(scope, map[string]any{
		"customer_id": customer,
		"items": []any{
			map[string]any{"product_id": phone, "quantity": 2, "unit_price": 100},
			map[string]any{"product_id": milk, "quantity": 5, "unit_price": 2},
		},
	})
	must("order", err)
	orderID := conv.AsString(order["id"])
	_, err = sales.SalesOrders().Update(scope, orderID, map[string]any{"status": "confirmed"})
	must("confirm order", err)
	batches := func(m1, m2 float64) []map[string]any {
		return []map[string]any{{"batch_number": "M1", "quantity": m1}, {"batch_number": "M2", "quantity": m2}}
	}

	refused("invoicing without saying which units", "invoiceSalesOrder", map[string]any{"sales_order_id": orderID}, "choose 2 serial number(s)")
	lines := []map[string]any{{"line": 0, "quantity": 2, "serial_numbers": []string{"P1", "P2"}}, {"line": 1, "quantity": 5, "batches": batches(4, 1)}}
	code, invoiced := call("invoiceSalesOrder", map[string]any{"sales_order_id": orderID, "lines": lines})
	if code != http.StatusOK {
		t.Fatalf("invoice: %d %v", code, invoiced)
	}
	invoiceID := invoiced["invoice_id"]
	state := func(step string, sold int, m1, m2 float64) {
		t.Helper()
		var gotSold int
		var got1, got2 float64
		must(step, db.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM serial_numbers WHERE product_id = $1 AND status = 'sold' AND invoice_id = $3),
			(SELECT quantity::float8 FROM batches WHERE product_id = $2 AND batch_number = 'M1'),
			(SELECT quantity::float8 FROM batches WHERE product_id = $2 AND batch_number = 'M2')`, phone, milk, invoiceID).Scan(&gotSold, &got1, &got2))
		if gotSold != sold || got1 != m1 || got2 != m2 {
			t.Fatalf("%s: %d serials sold, M1 %v, M2 %v; want %d, %v, %v", step, gotSold, got1, got2, sold, m1, m2)
		}
	}
	state("invoiced", 2, 0, 4)

	credit := func(lines ...map[string]any) map[string]any {
		return map[string]any{"invoice_id": invoiceID, "reason": "came back", "lines": lines}
	}
	refused("one of two phones without saying which", "issueCreditNote", credit(map[string]any{"line": 0, "quantity": 1, "restock": true}), "choose the 1 serial number(s) of")
	refused("a phone of another sale", "issueCreditNote", credit(map[string]any{"line": 0, "quantity": 1, "restock": true, "serial_numbers": []string{"P3"}}), "was not sold on this invoice")
	refused("more of a batch than was sold", "issueCreditNote",
		credit(map[string]any{"line": 1, "quantity": 2, "restock": true, "batches": []map[string]any{{"batch_number": "M2", "quantity": 2}}}), "only 1 of batch M2")
	code, note := call("issueCreditNote", credit(
		map[string]any{"line": 0, "quantity": 1, "restock": true, "serial_numbers": []string{"P2"}},
		map[string]any{"line": 1, "quantity": 2, "restock": true, "batches": batches(1, 1)},
	))
	if code != http.StatusOK {
		t.Fatalf("credit note: %d %v", code, note)
	}
	state("part credited", 1, 1, 5)
	code, preview := call("previewCreditNote", map[string]any{"invoice_id": invoiceID})
	left, _ := json.Marshal(preview["lines"])
	if code != http.StatusOK || !strings.Contains(string(left), `"serialNumbers":["P1"]`) || !strings.Contains(string(left), `"batches":[{"batch_number":"M1","quantity":3}]`) {
		t.Fatalf("what is left to return = %d %s", code, left)
	}
	// Finance holds a credit note posted without the sales function to the
	// same batches.
	_, err = finance.Invoices().Create(scope, map[string]any{
		"invoice_type": "credit_note", "status": "sent", "credited_invoice_id": invoiceID, "customer_id": customer,
		"items": []any{map[string]any{"product_id": milk, "product_name": "Milk", "quantity": 1, "unit_price": 2, "restock": true,
			"batches": []any{map[string]any{"batch_number": "M2", "quantity": 1}}}},
	})
	if err == nil || !strings.Contains(err.Error(), "of batch M2 would come back") {
		t.Fatalf("a direct credit note past the batch = %v", err)
	}
	// All that is left comes back without naming it.
	code, rest := call("issueCreditNote", credit(map[string]any{"line": 0, "quantity": 1, "restock": true}, map[string]any{"line": 1, "quantity": 3, "restock": true}))
	if code != http.StatusOK {
		t.Fatalf("credit the rest: %d %v", code, rest)
	}
	state("fully credited", 0, 4, 5)
	_, err = finance.Invoices().Update(scope, conv.AsString(rest["credit_note_id"]), map[string]any{"status": "voided"})
	must("void the second credit note", err)
	state("second credit note voided", 1, 1, 5)
	_, err = finance.Invoices().Update(scope, conv.AsString(note["credit_note_id"]), map[string]any{"status": "voided"})
	must("void the first credit note", err)
	_, err = finance.Invoices().Update(scope, conv.AsString(invoiceID), map[string]any{"status": "voided"})
	must("void the invoice", err)
	state("everything voided", 0, 4, 5)
}
