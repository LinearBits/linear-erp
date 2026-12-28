//go:build integration

package http_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	purchasingmodule "github.com/LinearBits/linear-erp/internal/modules/purchasing"
	purchasingservice "github.com/LinearBits/linear-erp/internal/modules/purchasing/service"
	vendorsmodule "github.com/LinearBits/linear-erp/internal/modules/vendors"
	vendorsservice "github.com/LinearBits/linear-erp/internal/modules/vendors/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestFirstPurchaseDraftHTTP(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedReceivingFixtures(ctx, t, db, tenantID, companyID)
	vendor := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO vendors (id, tenant_id, company_id, name, status, currency)
		VALUES ($1,$2,$3,$1,'active','KWD')`, vendor, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewPostgresEntityRepository(db)
	port := crud.NewCRUDPort(repo)
	tx := typedrepo.NewTxManager(db)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: tx, DB: db})
	deps.Registry.Register(plugincaps.CapVendorLookup, vendorsmodule.NewVendorLookupPort(vendorsservice.New(deps)))
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	reg := crud.NewServiceRegistry()
	rfq, quotations := purchasingservice.NewRFQServices(deps)
	purchasingmodule.RegisterCRUDServices(reg.Binder(), purchasingservice.NewService(deps), rfq, quotations, purchasingservice.NewPurchaseRequestService(deps))
	h := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-po", "tenant_admin")(adaptershttp.NewEntityHandler(port, tx, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).WithRegistry(reg).Routes())
	id := uuid.NewString()
	lines := []map[string]any{
		{"product_id": testutil.ReceivingProductID, "quantity": 2, "unit_price": 1.234},
		{"product_id": testutil.ReceivingProductID, "quantity": 0, "unit_price": 0.001},
	}
	body := map[string]any{"id": id, "supplier_id": vendor, "items": lines}
	rec := doEntityRequestIT(t, h, http.MethodPost, "/PurchaseOrder/", body)
	if rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("bad second line: %d %s", rec.Code, rec.Body.String())
	}
	var headers, items int
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM purchase_orders WHERE id=$1),
		(SELECT count(*) FROM purchase_order_items WHERE purchase_order_id=$1)`, id).Scan(&headers, &items); err != nil || headers != 0 || items != 0 {
		t.Fatalf("failed draft left %d headers, %d lines: %v", headers, items, err)
	}
	lines[1]["quantity"] = 1
	rec = doEntityRequestIT(t, h, http.MethodPost, "/PurchaseOrder/", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("retry with corrected quantity: %d %s", rec.Code, rec.Body.String())
	}
	row := decodeFlowData(t, rec)
	if row["total"] != 2.469 || row["currency"] != "KWD" || row["status"] != "draft" || row["issued_at"] == nil || row["order_number"] == "" || row["id"] != id {
		t.Fatalf("created draft: %#v", row)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM purchase_order_items WHERE purchase_order_id=$1 AND received_quantity=0`, id).Scan(&items); err != nil || items != 2 {
		t.Fatalf("draft has %d unreceived lines: %v", items, err)
	}
}
