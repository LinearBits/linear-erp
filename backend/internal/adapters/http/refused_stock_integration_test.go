//go:build integration

package http_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An invoice's deferred stock movement that inventory refused until the
// outbox dead-lettered it is listed for its company; a retry once stock is
// there moves it and closes it, a dismissal closes it without moving stock.
func TestRefusedStockPostingsRetryAndDismiss(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	inv := inventoryservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
		Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db), DB: db,
		Audit: crud.NewRepoAuditWriter(entityRepo),
	})).(*inventoryservice.DefaultService)
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-refused-stock", Role: "tenant_admin"})

	productID := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, cost_price, sku, allow_negative_stock)
		VALUES ($1, $2, $3, 'Refused stock', 10, 4, $4, false)`, productID, tenantID, companyID, "RS-"+productID[:8]); err != nil {
		t.Fatal(err)
	}
	park := func(company string) (string, string) {
		invoiceID, deadID := uuid.NewString(), uuid.NewString()
		payload, _ := json.Marshal(stockpost.InvoiceStockRequest{Op: stockpost.OpIssueInvoice, Document: map[string]any{
			"id": invoiceID, "tenant_id": tenantID, "company_id": company, "invoice_number": "INV-RS-" + invoiceID[:4],
			"warehouse_id": testutil.SaleFixtureWarehouseID,
			"items":        []map[string]any{{"product_id": productID, "quantity": 2, "unit_price": 10}},
		}})
		if _, err := db.Exec(ctx, `INSERT INTO event_outbox_dead (id, source_id, event_type, tenant_id, company_id, entity_id, payload_json, failure_reason)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'insufficient stock')`,
			deadID, uuid.NewString(), string(stockpost.EventInvoiceStockRequested), tenantID, company, invoiceID, payload); err != nil {
			t.Fatal(err)
		}
		return deadID, invoiceID
	}
	retryID, invoiceID := park(companyID)
	dismissID, dismissed := park(companyID)
	park(uuid.NewString())

	ours := func() []inventoryservice.RefusedStockPosting {
		listed, err := inv.ListRefusedStockPostings(scope, inventorytypes.ListRefusedStockPostingsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		var out []inventoryservice.RefusedStockPosting
		for _, p := range listed {
			if p.ID == retryID || p.ID == dismissID {
				out = append(out, p)
			}
		}
		return out
	}
	listed := ours()
	if len(listed) != 2 || !strings.HasPrefix(listed[0].InvoiceNumber, "INV-RS-") || listed[0].Reason != "insufficient stock" {
		t.Fatalf("listed %+v", listed)
	}
	if _, err := inv.RetryRefusedStockPosting(scope, inventorytypes.RefusedStockPostingRequest{ID: retryID}); err == nil {
		t.Fatal("a retry with no stock moved it")
	}
	if _, err := db.Exec(ctx, `INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available)
		VALUES ($1, $2, $3, $4, $5, 5, 5)`, uuid.NewString(), tenantID, companyID, productID, testutil.SaleFixtureWarehouseID); err != nil {
		t.Fatal(err)
	}
	if _, err := inv.RetryRefusedStockPosting(scope, inventorytypes.RefusedStockPostingRequest{ID: retryID}); err != nil {
		t.Fatalf("retry: %v", err)
	}
	var onHand float64
	if err := db.QueryRow(ctx, `SELECT quantity_on_hand FROM stock_levels WHERE product_id = $1 AND warehouse_id = $2`,
		productID, testutil.SaleFixtureWarehouseID).Scan(&onHand); err != nil {
		t.Fatal(err)
	}
	var moved int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM stock_movements WHERE reference_id = $1`, invoiceID).Scan(&moved); err != nil {
		t.Fatal(err)
	}
	if onHand != 3 || moved == 0 {
		t.Fatalf("after retry on hand %v, movements %d", onHand, moved)
	}
	if _, err := inv.DismissRefusedStockPosting(scope, inventorytypes.RefusedStockPostingRequest{ID: dismissID}); err != nil {
		t.Fatalf("dismiss: %v", err)
	}
	var kept int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE tenant_id = $1 AND entity_type = 'Invoice' AND entity_id = $2 AND action = 'dismiss_refused_stock'`,
		tenantID, dismissed).Scan(&kept); err != nil || kept != 1 {
		t.Fatalf("the invoice's audit log tells of %d dismissals: %v", kept, err)
	}
	if _, err := inv.RetryRefusedStockPosting(scope, inventorytypes.RefusedStockPostingRequest{ID: retryID}); err == nil {
		t.Fatal("a closed posting was retried again")
	}
	if left := ours(); len(left) != 0 {
		t.Fatalf("left %+v", left)
	}
	if err := db.QueryRow(ctx, `SELECT quantity_on_hand FROM stock_levels WHERE product_id = $1 AND warehouse_id = $2`,
		productID, testutil.SaleFixtureWarehouseID).Scan(&onHand); err != nil || onHand != 3 {
		t.Fatalf("a dismissal moved stock: %v %v", onHand, err)
	}
}
