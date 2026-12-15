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
	"github.com/LinearBits/linear-erp/internal/modules/catalog"
	catalogservice "github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestCatalogProductEditorHTTPFlow saves products the way the product editor
// does (entity API through the catalog service) against Postgres.
func TestCatalogProductEditorHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	catalogSvc := catalogservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: typedrepo.NewTxManager(db)}))
	reg := crud.NewServiceRegistry()
	catalog.RegisterCRUDServices(reg.Binder(), catalogSvc)
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-catalog-user", "tenant_admin")(
		adaptershttp.NewEntityHandler(crudPort, testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).WithRegistry(reg).Routes(),
	)
	send := func(method, path string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	suffix := uuid.NewString()[:8]
	productID, otherID := uuid.NewString(), uuid.NewString()
	barcode := "IT-BC-" + suffix
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM stock_movements WHERE product_id = ANY($1)`, []string{productID, otherID})
		_, _ = db.Exec(ctx, `DELETE FROM entity_revisions WHERE entity_id = ANY($1)`, []string{productID, otherID})
		_, _ = db.Exec(ctx, `DELETE FROM price_histories WHERE product_id = ANY($1)`, []string{productID, otherID})
		_, _ = db.Exec(ctx, `DELETE FROM products WHERE id = ANY($1)`, []string{productID, otherID})
	})

	// The editor's create payload: only product columns.
	create := send(http.MethodPost, "/Product/", map[string]any{
		"id": productID, "name": "IT Mug " + suffix, "sku": "IT-MUG-" + suffix, "barcode": barcode,
		"barcodes": []string{}, "price": 12.5, "cost_price": 4, "product_type": "standard",
		"unit_of_measure": "unit", "track_inventory": true, "track_serial_numbers": false, "track_batches": false,
		"allow_negative_stock": false, "allow_zero_stock": true, "is_active": true, "tags": []string{},
		"category_ids": []string{}, "dimensions": map[string]any{}, "packaging": map[string]any{},
	})
	if create.Code != http.StatusCreated && create.Code != http.StatusOK {
		t.Fatalf("create: %d %s", create.Code, create.Body.String())
	}
	var stored struct {
		InventoryAccount string `json:"inventory_account"`
	}
	if err := db.QueryRow(ctx, `SELECT inventory_account FROM products WHERE id = $1`, productID).Scan(&stored.InventoryAccount); err != nil {
		t.Fatalf("read product: %v", err)
	}
	if stored.InventoryAccount != "inventory" {
		t.Fatalf("inventory_account = %q, want inventory", stored.InventoryAccount)
	}

	if rec := send(http.MethodPost, "/Product/", map[string]any{"id": otherID, "name": "IT Cup " + suffix, "barcode": barcode}); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate barcode: want 409, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := send(http.MethodPost, "/Product/", map[string]any{"id": otherID, "name": " "}); rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("blank name: want a client error, got %d %s", rec.Code, rec.Body.String())
	}
	// Stock is held in stock levels only: a product has no stock field.
	if rec := send(http.MethodPost, "/Product/", map[string]any{"id": otherID, "name": "IT Cup " + suffix, "stock_quantity": 5}); rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("stock on a product: want a client error, got %d %s", rec.Code, rec.Body.String())
	}

	// Before any stock movement the cost and account are still editable.
	if rec := send(http.MethodPut, "/Product/"+productID, map[string]any{"cost_price": 5, "inventory_account": "finished_goods_inventory"}); rec.Code != http.StatusOK {
		t.Fatalf("edit cost before stock: %d %s", rec.Code, rec.Body.String())
	}

	if _, err := db.Exec(ctx, `INSERT INTO stock_movements (id, tenant_id, company_id, product_id, movement_type, quantity, moved_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'adjustment', 3, now(), now(), now())`, uuid.NewString(), tenantID, companyID, productID); err != nil {
		t.Fatalf("seed stock movement: %v", err)
	}

	for name, patch := range map[string]map[string]any{
		"cost":            {"cost_price": 6},
		"account":         {"inventory_account": "inventory"},
		"serial tracking": {"track_serial_numbers": true},
	} {
		if rec := send(http.MethodPut, "/Product/"+productID, patch); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s after a stock movement: want 422, got %d %s", name, rec.Code, rec.Body.String())
		}
	}
	// An editor save that echoes the fixed fields unchanged still works.
	if rec := send(http.MethodPut, "/Product/"+productID, map[string]any{
		"name": "IT Mug renamed " + suffix, "cost_price": 5, "inventory_account": "finished_goods_inventory", "track_batches": false,
	}); rec.Code != http.StatusOK {
		t.Fatalf("rename after a stock movement: %d %s", rec.Code, rec.Body.String())
	}

	// Price history: one row per saved price or cost change, written by the
	// server; the unchanged echo above adds none.
	if rec := send(http.MethodPut, "/Product/"+productID, map[string]any{"price": 14}); rec.Code != http.StatusOK {
		t.Fatalf("reprice: %d %s", rec.Code, rec.Body.String())
	}
	rows, err := db.Query(ctx, `SELECT old_price, new_price, old_cost_price, new_cost_price, new_margin, changed_by
		FROM price_histories WHERE product_id = $1 ORDER BY created_at`, productID)
	if err != nil {
		t.Fatalf("read price history: %v", err)
	}
	type change struct{ oldPrice, newPrice, oldCost, newCost, newMargin float64 }
	var got []change
	for rows.Next() {
		var c change
		var by string
		if err := rows.Scan(&c.oldPrice, &c.newPrice, &c.oldCost, &c.newCost, &c.newMargin, &by); err != nil {
			t.Fatalf("scan price history: %v", err)
		}
		if by != "it-catalog-user" {
			t.Fatalf("changed_by = %q", by)
		}
		got = append(got, c)
	}
	rows.Close()
	want := []change{{12.5, 12.5, 4, 5, 60}, {12.5, 14, 5, 5, 64.29}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("price history = %+v, want %+v", got, want)
	}
	if rec := send(http.MethodPost, "/PriceHistory/", map[string]any{"product_id": productID, "new_price": 1}); rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("client price history write: want a client error, got %d %s", rec.Code, rec.Body.String())
	}
}
