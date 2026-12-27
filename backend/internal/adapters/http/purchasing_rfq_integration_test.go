//go:build integration

package http_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	purchasingrepo "github.com/LinearBits/linear-erp/internal/modules/purchasing/repository"
	purchasingservice "github.com/LinearBits/linear-erp/internal/modules/purchasing/service"
	vendorsmodule "github.com/LinearBits/linear-erp/internal/modules/vendors"
	vendorsservice "github.com/LinearBits/linear-erp/internal/modules/vendors/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestRFQAwardFlow runs sourcing against Postgres: an RFQ numbered by the
// server, quotations that must price every line from invited suppliers, and
// an award that raises a numbered draft purchase order with the RFQ
// quantities at the quoted prices, in one transaction.
func TestRFQAwardFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedReceivingFixtures(ctx, t, db, tenantID, companyID)
	// Vendor names are unique per company and the fixture company is shared
	// across runs.
	vendor := func(name string) string {
		id := uuid.NewString()
		if _, err := db.Exec(ctx, `INSERT INTO vendors (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, $4, 'active')`,
			id, tenantID, companyID, name+" "+id[:8]); err != nil {
			t.Fatalf("seed vendor: %v", err)
		}
		return id
	}
	cheap, dear, uninvited := vendor("IT Cheap Supplier"), vendor("IT Dear Supplier"), vendor("IT Uninvited Supplier")

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
		Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db), DB: db,
	})
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	orders := purchasingservice.NewService(deps)
	rfqs, quotations := purchasingservice.NewRFQServices(deps)
	domain := purchasingservice.NewDomain(deps, purchasingrepo.NewRepository(db), orders, rfqs)
	// Capabilities are registered after every module is built, as at boot.
	deps.Registry.Register(plugincaps.CapVendorLookup, vendorsmodule.NewVendorLookupPort(vendorsservice.New(deps)))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-rfq-user", Role: "tenant_admin"})

	rfq, err := rfqs.Create(scoped, map[string]any{
		"title": "IT sourcing", "currency": "USD", "rfq_number": "typed-by-client",
		"items":        []any{map[string]any{"product_id": testutil.ReceivingProductID, "quantity": 10}},
		"supplier_ids": []any{cheap, dear},
	})
	if err != nil {
		t.Fatalf("create RFQ: %v", err)
	}
	rfqID := rfq["id"].(string)
	if n, _ := rfq["rfq_number"].(string); !strings.HasPrefix(n, "RFQ-") {
		t.Fatalf("rfq_number = %v, want a server number", rfq["rfq_number"])
	}

	quote := func(supplier string, price float64) (map[string]any, error) {
		return quotations.Create(scoped, map[string]any{
			"rfq_id": rfqID, "supplier_id": supplier, "lead_time_days": 5, "total_amount": 1,
			"items": []any{map[string]any{"product_id": testutil.ReceivingProductID, "unit_price": price}},
		})
	}
	if _, err := quote(uninvited, 1); !apperr.IsBadRequest(err) {
		t.Fatalf("quotation from an uninvited supplier: %v", err)
	}
	if _, err := quotations.Create(scoped, map[string]any{"rfq_id": rfqID, "supplier_id": cheap, "items": []any{}}); !apperr.IsBadRequest(err) {
		t.Fatalf("quotation that prices no line: %v", err)
	}
	win, err := quote(cheap, 4.5)
	if err != nil {
		t.Fatalf("cheap quotation: %v", err)
	}
	if total := win["total_amount"]; total != 45.0 {
		t.Fatalf("total_amount = %v, want 10 x 4.50 from the server", total)
	}
	lose, err := quote(dear, 6)
	if err != nil {
		t.Fatalf("dear quotation: %v", err)
	}
	if _, err := quote(cheap, 4); !apperr.IsConflict(err) {
		t.Fatalf("second quotation from the same supplier: %v", err)
	}
	if _, err := rfqs.Update(scoped, rfqID, map[string]any{"status": "awarded"}); !apperr.IsBadRequest(err) {
		t.Fatalf("awarding through a generic update: %v", err)
	}

	res, err := domain.AwardRFQ(scoped, purchasingservice.AwardRFQRequest{RFQID: rfqID, QuotationID: win["id"].(string)})
	if err != nil {
		t.Fatalf("award: %v", err)
	}
	if !strings.HasPrefix(res.OrderNumber, "PO-") {
		t.Fatalf("order number = %q", res.OrderNumber)
	}
	var poSupplier, poStatus string
	var poTotal, lineQty, linePrice float64
	if err := db.QueryRow(ctx, `
		SELECT po.supplier_id, po.status, po.total::float8, i.quantity::float8, i.unit_price::float8
		  FROM purchase_orders po JOIN purchase_order_items i ON i.purchase_order_id = po.id
		 WHERE po.id = $1`, res.PurchaseOrderID).Scan(&poSupplier, &poStatus, &poTotal, &lineQty, &linePrice); err != nil {
		t.Fatalf("read PO: %v", err)
	}
	if poSupplier != cheap || poStatus != "draft" || poTotal != 45 || lineQty != 10 || linePrice != 4.5 {
		t.Fatalf("PO supplier=%s status=%s total=%v line=%vx%v", poSupplier, poStatus, poTotal, lineQty, linePrice)
	}
	statuses := map[string]string{}
	rows, err := db.Query(ctx, `SELECT id, status FROM vendor_quotations WHERE rfq_id = $1`, rfqID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			t.Fatal(err)
		}
		statuses[id] = status
	}
	rows.Close()
	if statuses[win["id"].(string)] != "awarded" || statuses[lose["id"].(string)] != "rejected" {
		t.Fatalf("quotation statuses = %v", statuses)
	}
	var rfqStatus, awardedSupplier string
	if err := db.QueryRow(ctx, `SELECT status, awarded_supplier_id FROM rfqs WHERE id = $1`, rfqID).Scan(&rfqStatus, &awardedSupplier); err != nil {
		t.Fatal(err)
	}
	if rfqStatus != "awarded" || awardedSupplier != cheap {
		t.Fatalf("rfq status=%s awarded=%s", rfqStatus, awardedSupplier)
	}
	if _, err := domain.AwardRFQ(scoped, purchasingservice.AwardRFQRequest{RFQID: rfqID, QuotationID: lose["id"].(string)}); !apperr.IsConflict(err) {
		t.Fatalf("second award: %v", err)
	}
	if _, err := rfqs.Update(scoped, rfqID, map[string]any{"title": "renamed"}); !apperr.IsBadRequest(err) {
		t.Fatalf("editing an awarded RFQ: %v", err)
	}

	// Deleting the draft order the award raised reopens the RFQ: the other
	// quote can then be awarded, and cancelling that order reopens it again.
	quoteStatuses := func() map[string]string {
		out := map[string]string{}
		rows, err := db.Query(ctx, `SELECT id, status FROM vendor_quotations WHERE rfq_id = $1`, rfqID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, status string
			if err := rows.Scan(&id, &status); err != nil {
				t.Fatal(err)
			}
			out[id] = status
		}
		return out
	}
	reopened := func(step string) {
		t.Helper()
		var status string
		var awardedSupplier *string
		if err := db.QueryRow(ctx, `SELECT status, awarded_supplier_id FROM rfqs WHERE id = $1`, rfqID).Scan(&status, &awardedSupplier); err != nil {
			t.Fatal(err)
		}
		if status != "sent" || awardedSupplier != nil {
			t.Fatalf("after %s: rfq status=%s awarded=%v, want sent and no award", step, status, awardedSupplier)
		}
		for id, status := range quoteStatuses() {
			if status != "received" {
				t.Fatalf("after %s: quotation %s is %s, want received", step, id, status)
			}
		}
	}
	if err := orders.Delete(scoped, res.PurchaseOrderID); err != nil {
		t.Fatalf("delete the awarded draft order: %v", err)
	}
	reopened("deleting its order")
	again, err := domain.AwardRFQ(scoped, purchasingservice.AwardRFQRequest{RFQID: rfqID, QuotationID: lose["id"].(string)})
	if err != nil {
		t.Fatalf("award again after the order was deleted: %v", err)
	}
	if got := quoteStatuses(); got[lose["id"].(string)] != "awarded" || got[win["id"].(string)] != "rejected" {
		t.Fatalf("quotation statuses after the second award = %v", got)
	}
	if _, err := domain.ApplyPurchaseOrderAction(scoped, again.PurchaseOrderID, "cancel", ""); err != nil {
		t.Fatalf("cancel the second order: %v", err)
	}
	reopened("cancelling its order")
}
