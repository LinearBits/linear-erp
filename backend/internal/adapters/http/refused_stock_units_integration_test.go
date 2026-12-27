//go:build integration

package http_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An invoice whose stock was deferred and then refused because nobody said
// which serials and batches it ships can be completed: a person names them on
// the retry, the invoice keeps them, and its credit note takes them back the
// same way.
func TestRefusedStockPostingMovesTheUnitsAPersonNames(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Refused Units Tenant", "Refused Units Company")
	entityRepo := repository.NewPostgresEntityRepository(db)
	port := crud.NewCRUDPort(entityRepo)
	txMgr := typedrepo.NewTxManager(db)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{
		Config: testutil.Config(), Audit: crud.NewRepoAuditWriter(entityRepo), EventBus: events.NewBus(), TxMgr: txMgr, DB: db,
	})
	finance := financeservice.NewService(deps, finrepo.NewRepository(db))
	registerIntegrationFinancePosting(deps.Registry, finance, port, db, txMgr)
	registerIntegrationCorePorts(deps)
	deps.Registry.Register(plugincaps.CapInvoiceUnits, finance)
	inventory := inventoryservice.NewService(deps).(*inventoryservice.DefaultService)
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-refused-units", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	create := func(entity string, row map[string]any) string {
		t.Helper()
		row["id"], row["tenant_id"], row["company_id"] = uuid.NewString(), tenantID, companyID
		_, err := port.Create(scope, entity, row)
		must("create "+entity, err)
		return conv.AsString(row["id"])
	}
	_, err := finance.SeedChartOfAccounts(scope, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	warehouse := create("Warehouse", map[string]any{"name": "Main", "code": "MAIN", "is_active": true})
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

	customer := create("Customer", map[string]any{"full_name": "Refused Units Customer"})

	// refuse books the document and leaves its stock movement in the dead letters.
	refuse := func(op string, document map[string]any) (postingID, documentID string) {
		t.Helper()
		document["balance_due"], document["subtotal"] = document["total"], document["total"]
		document["currency"], document["amount_paid"], document["customer_id"] = "USD", 0, customer
		id := create("Invoice", document)
		payload, err := json.Marshal(stockpost.InvoiceStockRequest{Op: op, Document: document})
		must("encode", err)
		posting := uuid.NewString()
		_, err = db.Exec(ctx, `INSERT INTO event_outbox_dead (id, source_id, event_type, tenant_id, company_id, entity_id, payload_json, failure_reason)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'units not named')`, posting, uuid.NewString(), string(stockpost.EventInvoiceStockRequested), tenantID, companyID, id, payload)
		must("park", err)
		return posting, id
	}
	linesOf := func(posting string) []inventoryservice.RefusedStockLine {
		t.Helper()
		listed, err := inventory.ListRefusedStockPostings(scope, inventorytypes.ListRefusedStockPostingsRequest{})
		must("list", err)
		for _, p := range listed {
			if p.ID == posting {
				return p.Lines
			}
		}
		t.Fatalf("posting %s is not listed", posting)
		return nil
	}
	retry := func(posting string, lines ...inventorytypes.RefusedStockLineUnits) error {
		_, err := inventory.RetryRefusedStockPosting(scope, inventorytypes.RefusedStockPostingRequest{ID: posting, Lines: lines})
		return err
	}
	refused := func(step string, err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s = %v, want a refusal saying %q", step, err, want)
		}
	}
	onHand := func(product string) float64 {
		t.Helper()
		return posMoneyScalar(ctx, t, db, `SELECT quantity_on_hand::float8 FROM stock_levels WHERE product_id = $1 AND warehouse_id = $2`, product, warehouse)
	}
	units := func(documentID string) string {
		t.Helper()
		row, err := port.Get(scope, "Invoice", documentID)
		must("read invoice", err)
		var out []string
		for _, raw := range conv.ExtractItems(row["items"]) {
			item := raw.(map[string]any)
			out = append(out, fmt.Sprint(item["serial_numbers"], item["batches"], item["unit_price"]))
		}
		return strings.Join(out, " | ")
	}
	batches := func(m1, m2 float64) []plugincaps.StockBatch {
		return []plugincaps.StockBatch{{BatchNumber: "M1", Quantity: m1}, {BatchNumber: "M2", Quantity: m2}}
	}

	posting, invoiceID := refuse(stockpost.OpIssueInvoice, map[string]any{
		"invoice_number": "INV-RU-1", "invoice_type": "sales", "status": "sent", "total": 210,
		"items": []any{
			map[string]any{"product_id": phone, "product_name": "Phone", "quantity": 2, "unit_price": 100},
			map[string]any{"description": "Delivery", "quantity": 1, "unit_price": 0},
			map[string]any{"product_id": milk, "quantity": 5, "unit_price": 2},
		},
	})
	lines := linesOf(posting)
	if want := []inventoryservice.RefusedStockLine{
		{Line: 0, ProductID: phone, ProductName: "Phone", Quantity: 2, TrackedBy: "serial", WarehouseID: warehouse},
		{Line: 2, ProductID: milk, ProductName: "Milk", Quantity: 5, TrackedBy: "batch", WarehouseID: warehouse},
	}; !reflect.DeepEqual(lines, want) {
		t.Fatalf("lines to name = %+v, want %+v", lines, want)
	}
	refused("a retry that names nothing", retry(posting), "choose 2 serial number(s)")
	refused("a serial that is not there", retry(posting,
		inventorytypes.RefusedStockLineUnits{Line: 0, SerialNumbers: []string{"P1", "P9"}}, inventorytypes.RefusedStockLineUnits{Line: 2, Batches: batches(4, 1)}), "P9 is not registered")
	refused("a line the invoice does not have", retry(posting, inventorytypes.RefusedStockLineUnits{Line: 7}), "no line 8")
	if got := units(invoiceID); strings.Contains(got, "P1") || onHand(phone) != 3 {
		t.Fatalf("a refused retry left units %q and %v phones", got, onHand(phone))
	}
	must("retry", retry(posting,
		inventorytypes.RefusedStockLineUnits{Line: 0, SerialNumbers: []string{"P1", "P2"}}, inventorytypes.RefusedStockLineUnits{Line: 2, Batches: batches(4, 1)}))
	if onHand(phone) != 1 || onHand(milk) != 4 {
		t.Fatalf("after the retry %v phones and %v milk, want 1 and 4", onHand(phone), onHand(milk))
	}
	if got, want := units(invoiceID), "[P1 P2] <nil> 100 | <nil> <nil> 0 | <nil> [map[batch_number:M1 quantity:4] map[batch_number:M2 quantity:1]] 2"; got != want {
		t.Fatalf("the invoice names %q, want %q", got, want)
	}

	// Its credit note was issued while stock could not move as well.
	posting, noteID := refuse(stockpost.OpRestockCreditNote, map[string]any{
		"invoice_number": "CN-RU-1", "invoice_type": "credit_note", "status": "sent", "credited_invoice_id": invoiceID, "total": 104,
		"items": []any{
			map[string]any{"product_id": phone, "quantity": 1, "unit_price": 100, "restock": true},
			map[string]any{"product_id": milk, "quantity": 2, "unit_price": 2, "restock": true},
			map[string]any{"product_id": milk, "quantity": 1, "unit_price": 0},
		},
	})
	lines = linesOf(posting)
	if len(lines) != 2 || lines[0].Shipped == nil || !reflect.DeepEqual(lines[0].Shipped.SerialNumbers, []string{"P1", "P2"}) ||
		lines[1].Shipped == nil || !reflect.DeepEqual(lines[1].Shipped.Batches, batches(4, 1)) {
		t.Fatalf("lines of the credit note = %+v", lines)
	}
	refused("more of a batch than was shipped", retry(posting,
		inventorytypes.RefusedStockLineUnits{Line: 0, SerialNumbers: []string{"P2"}}, inventorytypes.RefusedStockLineUnits{Line: 1, Batches: batches(0, 2)[1:]}), "of batch M2 would come back")
	must("retry the credit note", retry(posting,
		inventorytypes.RefusedStockLineUnits{Line: 0, SerialNumbers: []string{"P2"}}, inventorytypes.RefusedStockLineUnits{Line: 1, Batches: batches(1, 1)}))
	if onHand(phone) != 2 || onHand(milk) != 6 || !strings.HasPrefix(units(noteID), "[P2] <nil> 100") {
		t.Fatalf("after the credit note %v phones, %v milk, units %q", onHand(phone), onHand(milk), units(noteID))
	}

	voided, _ := refuse(stockpost.OpRestockVoidedInvoice, map[string]any{"invoice_number": "INV-RU-2", "invoice_type": "sales", "status": "voided", "total": 0,
		"items": []any{map[string]any{"product_id": phone, "quantity": 1, "unit_price": 100}}})
	if lines := linesOf(voided); len(lines) != 0 {
		t.Fatalf("a void asks for units: %+v", lines)
	}
	refused("units for a void", retry(voided, inventorytypes.RefusedStockLineUnits{Line: 0, SerialNumbers: []string{"P1"}}), "without choosing units")
	assertCompanyJournalsBalance(ctx, t, db, tenantID, companyID)
}

// Part of an invoice went with a delivery before its own stock was refused: a
// person names the units of the rest only, the ones the delivery sent stay
// named on the invoice, and a credit note offers both.
func TestRefusedStockPostingAsksOnlyForUnitsNotDelivered(t *testing.T) {
	told := &heldOutbox{}
	f := newTradeFixture(t, "RefusedDelivered", func(d *pluginkit.ServiceDeps) { d.Outbox = told })
	f.deps.Registry.Register(plugincaps.CapInvoiceUnits, f.finance)
	inventory := f.inventory.(*inventoryservice.DefaultService)
	phone := f.product("phone", 5, 3, m{"track_serial_numbers": true})
	milk := f.product("milk", 1, 0, m{"track_batches": true})
	f.receiveBatches(milk, 1, map[string]float64{"M1": 4, "M2": 5})
	for _, sn := range []string{"P1", "P2", "P3"} {
		f.create("SerialNumber", m{"product_id": phone, "warehouse_id": f.warehouse, "serial": sn, "status": "available"})
	}
	order := f.order(true, nil, orderLine(phone, 2, 100), orderLine(milk, 5, 2), orderLine(phone, 1, 100))
	d := f.run("send some", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true, "lines": []any{
		m{"line": 0, "quantity": 1, "serial_numbers": []string{"P1"}}, m{"line": 1, "quantity": 3, "batches": []any{m{"batch_number": "M1", "quantity": 3}}},
		m{"line": 2, "quantity": 1, "serial_numbers": []string{"P3"}},
	}})["delivery_id"]
	park := func(op string, document m) string {
		t.Helper()
		document["subtotal"], document["balance_due"], document["amount_paid"], document["customer_id"], document["currency"] = document["total"], document["total"], 0, f.customer, "USD"
		id := f.create("Invoice", document)
		payload, err := json.Marshal(stockpost.InvoiceStockRequest{Op: op, Document: document})
		f.must("encode", err)
		posting := uuid.NewString()
		_, err = f.db.Exec(f.ctx, `INSERT INTO event_outbox_dead (id, source_id, event_type, tenant_id, company_id, entity_id, payload_json, failure_reason)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'units not named')`, posting, uuid.NewString(), string(stockpost.EventInvoiceStockRequested), f.tenantID, f.companyID, id, payload)
		f.must("park", err)
		return posting
	}
	linesOf := func(posting string) []inventoryservice.RefusedStockLine {
		t.Helper()
		listed, err := inventory.ListRefusedStockPostings(f.scope, inventorytypes.ListRefusedStockPostingsRequest{})
		f.must("list", err)
		for _, p := range listed {
			if p.ID == posting {
				return p.Lines
			}
		}
		t.Fatal("the posting is not listed")
		return nil
	}
	invoice := m{
		"invoice_number": "INV-RD-1", "invoice_type": "sales", "status": "sent", "total": 310, "sales_order_id": order, "warehouse_id": f.warehouse,
		"items": []any{
			m{"product_id": phone, "quantity": 2, "unit_price": 100, "sales_order_line": 0, "delivered_quantity": 1, "serial_numbers": []string{"P1"},
				"deliveries": []any{m{"delivery_id": d, "line": 0, "quantity": 1, "serial_numbers": []string{"P1"}}}},
			m{"product_id": milk, "quantity": 5, "unit_price": 2, "sales_order_line": 1, "delivered_quantity": 3, "batches": []any{m{"batch_number": "M1", "quantity": 3}},
				"deliveries": []any{m{"delivery_id": d, "line": 1, "quantity": 3, "batches": []any{m{"batch_number": "M1", "quantity": 3}}}}},
			m{"product_id": phone, "quantity": 1, "unit_price": 100, "sales_order_line": 2, "delivered_quantity": 1, "serial_numbers": []string{"P3"},
				"deliveries": []any{m{"delivery_id": d, "line": 2, "quantity": 1, "serial_numbers": []string{"P3"}}}},
		},
	}
	posting := park(stockpost.OpIssueInvoice, invoice)
	var asked []string
	for _, l := range linesOf(posting) {
		asked = append(asked, fmt.Sprint(l.Line, " ", l.ProductName, " ", l.Quantity, " ", l.SerialNumbers, l.Batches))
	}
	if got, want := strings.Join(asked, ", "), "0 phone 1 [] [], 1 milk 2 [] []"; got != want {
		t.Fatalf("units to name = %s, want %s", got, want)
	}
	_, err := inventory.RetryRefusedStockPosting(f.scope, inventorytypes.RefusedStockPostingRequest{ID: posting, Lines: []inventorytypes.RefusedStockLineUnits{
		{Line: 0, SerialNumbers: []string{"P2"}}, {Line: 1, Batches: []plugincaps.StockBatch{{BatchNumber: "M1", Quantity: 1}, {BatchNumber: "M2", Quantity: 1}}},
	}})
	f.must("name the rest", err)
	if hand, _ := f.stock(phone); hand != 0 {
		t.Fatalf("%v phones left, want none", hand)
	}
	if hand, _ := f.stock(milk); hand != 4 {
		t.Fatalf("%v milk left, want 4", hand)
	}
	f.books("moved", -20, 0, 20)
	items := conv.ExtractItems(f.row("Invoice", conv.AsString(invoice["id"]))["items"])
	if got, want := fmt.Sprint(items[0].(m)["serial_numbers"], items[1].(m)["batches"]), "[P1 P2] [map[batch_number:M1 quantity:4] map[batch_number:M2 quantity:1]]"; got != want {
		t.Fatalf("the invoice names %s, want %s", got, want)
	}
	var heard []any
	for _, event := range told.take() {
		if event.EntityID == invoice["id"] && event.Payload[events.PayloadRecordChange] == events.RecordUpdated {
			heard = append(heard, event.Payload["items"])
		}
	}
	if len(heard) != 1 || fmt.Sprint(heard[0]) != fmt.Sprint(items) {
		t.Fatalf("the workflows heard %v of the invoice, want once %v", heard, items)
	}

	posting = park(stockpost.OpRestockCreditNote, m{
		"invoice_number": "CN-RD-1", "invoice_type": "credit_note", "status": "sent", "credited_invoice_id": invoice["id"], "total": 8, "warehouse_id": f.warehouse,
		"items": []any{m{"product_id": milk, "quantity": 4, "unit_price": 2, "restock": true}},
	})
	lines := linesOf(posting)
	if len(lines) != 1 || lines[0].Shipped == nil || !reflect.DeepEqual(lines[0].Shipped.Batches, []plugincaps.StockBatch{{BatchNumber: "M1", Quantity: 4}, {BatchNumber: "M2", Quantity: 1}}) {
		t.Fatalf("what may come back = %+v", lines)
	}
}
