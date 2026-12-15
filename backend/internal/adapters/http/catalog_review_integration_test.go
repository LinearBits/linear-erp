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
	catalogtypes "github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestCatalogStockAndCodeGuards covers what the catalog keeps consistent with
// stock and scanning: SKUs shared by no other product or variant (archived
// ones included), variants deleted with an archived product, no variant over
// stock held without one, stock tracking and unit fixed once stock moved, and
// imported and duplicated variants that cost and scan as they should.
func TestCatalogStockAndCodeGuards(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedReceivingFixtures(ctx, t, db, tenantID, companyID)

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	svc := catalogservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: typedrepo.NewTxManager(db)}))
	reg := crud.NewServiceRegistry()
	catalog.RegisterCRUDServices(reg.Binder(), svc)
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-catalog-user", "tenant_admin")(
		adaptershttp.NewEntityHandler(crudPort, testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).WithRegistry(reg).Routes(),
	)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-catalog-user", Role: "tenant_admin"})
	send := func(method, path string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	s := uuid.NewString()[:8]
	var products []string
	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE FROM stock_levels WHERE product_id = ANY($1)`,
			`DELETE FROM stock_movements WHERE product_id = ANY($1)`,
			`DELETE FROM product_barcodes WHERE product_id = ANY($1)`,
			`DELETE FROM price_histories WHERE product_id = ANY($1)`,
			`DELETE FROM product_variants WHERE product_id = ANY($1)`,
			`DELETE FROM products WHERE id = ANY($1)`,
		} {
			_, _ = db.Exec(ctx, q, products)
		}
	})
	product := func(name, sku string, extra map[string]any) string {
		t.Helper()
		id := uuid.NewString()
		products = append(products, id)
		body := map[string]any{"id": id, "name": name + " " + s, "sku": sku, "price": 10, "cost_price": 4, "product_type": "standard"}
		for k, v := range extra {
			body[k] = v
		}
		if rec := send(http.MethodPost, "/Product/", body); rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("create product %s: %d %s", name, rec.Code, rec.Body.String())
		}
		return id
	}
	variant := func(productID, sku string, extra map[string]any) *httptest.ResponseRecorder {
		body := map[string]any{"id": uuid.NewString(), "product_id": productID, "name": sku, "sku": sku}
		for k, v := range extra {
			body[k] = v
		}
		return send(http.MethodPost, "/ProductVariant/", body)
	}
	variantsOf := func(productID string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM product_variants WHERE product_id = $1 AND deleted_at IS NULL`, productID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("a SKU belongs to one product or variant, archived or not", func(t *testing.T) {
		shirt := product("IT Shirt", "IT-SHIRT-"+s, nil)
		if rec := variant(shirt, "IT-SHIRT-"+s, nil); rec.Code != http.StatusConflict {
			t.Fatalf("variant with a product's SKU: want 409, got %d %s", rec.Code, rec.Body.String())
		}
		if rec := variant(shirt, "IT-SHIRT-S-"+s, nil); rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("variant: %d %s", rec.Code, rec.Body.String())
		}
		if rec := send(http.MethodPost, "/Product/", map[string]any{"id": uuid.NewString(), "name": "IT Clash " + s, "sku": "it-shirt-s-" + s}); rec.Code != http.StatusConflict {
			t.Fatalf("product with a variant's SKU: want 409, got %d %s", rec.Code, rec.Body.String())
		}
		if _, err := db.Exec(ctx, `UPDATE products SET archived = true WHERE id = $1`, shirt); err != nil {
			t.Fatal(err)
		}
		if rec := send(http.MethodPost, "/Product/", map[string]any{"id": uuid.NewString(), "name": "IT Again " + s, "sku": "IT-SHIRT-" + s}); rec.Code != http.StatusConflict {
			t.Fatalf("product with an archived product's SKU: want 409, got %d %s", rec.Code, rec.Body.String())
		}

		// Deleting the archived product takes its variants with it.
		if rec := send(http.MethodDelete, "/Product/"+shirt, nil); rec.Code >= 300 {
			t.Fatalf("delete archived product: %d %s", rec.Code, rec.Body.String())
		}
		if n := variantsOf(shirt); n != 0 {
			t.Fatalf("%d variants outlived their deleted product", n)
		}
	})

	t.Run("no variant over stock held without one", func(t *testing.T) {
		mug := product("IT Mug", "IT-MUG-"+s, nil)
		if _, err := db.Exec(ctx, `INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available, quantity_reserved)
			VALUES ($1, $2, $3, $4, $5, 5, 5, 0)`, uuid.NewString(), tenantID, companyID, mug, testutil.ReceivingWarehouseID); err != nil {
			t.Fatal(err)
		}
		if rec := variant(mug, "IT-MUG-RED-"+s, nil); rec.Code != http.StatusConflict {
			t.Fatalf("variant over product stock: want 409, got %d %s", rec.Code, rec.Body.String())
		}
		if _, err := db.Exec(ctx, `UPDATE stock_levels SET quantity_on_hand = 0, quantity_available = 0 WHERE product_id = $1`, mug); err != nil {
			t.Fatal(err)
		}
		if rec := variant(mug, "IT-MUG-RED-"+s, nil); rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("variant once the stock is zero: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("stock tracking and unit are fixed once stock moved", func(t *testing.T) {
		tea := product("IT Tea", "IT-TEA-"+s, map[string]any{"unit_of_measure": "kg"})
		if _, err := db.Exec(ctx, `INSERT INTO stock_movements (id, tenant_id, company_id, product_id, movement_type, quantity, moved_at, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 'adjustment', 3, now(), now(), now())`, uuid.NewString(), tenantID, companyID, tea); err != nil {
			t.Fatal(err)
		}
		for name, patch := range map[string]map[string]any{
			"to a service": {"product_type": "service"},
			"unit":         {"unit_of_measure": "g"},
		} {
			if rec := send(http.MethodPut, "/Product/"+tea, patch); rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("%s after a stock movement: want 422, got %d %s", name, rec.Code, rec.Body.String())
			}
		}
		if rec := send(http.MethodPut, "/Product/"+tea, map[string]any{"product_type": "variant", "unit_of_measure": "kg"}); rec.Code != http.StatusOK {
			t.Fatalf("a stocked type with the same unit: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("imported variants cost as their product and mark it as having variants", func(t *testing.T) {
		cap := product("IT Cap", "IT-CAP-"+s, nil)
		res, err := svc.ImportVariants(scoped, "", []catalogtypes.VariantImportItem{
			{ProductID: cap, Name: "Blue", SKU: "IT-CAP-BLUE-" + s},
			{ProductID: cap, Name: "Gold", SKU: "IT-CAP-GOLD-" + s, Price: 15, CostPrice: 6},
		})
		if err != nil || res.Created != 2 {
			t.Fatalf("import = %+v, %v", res, err)
		}
		costs := map[string]float64{}
		rows, err := db.Query(ctx, `SELECT name, cost_price::float8 FROM product_variants WHERE product_id = $1`, cap)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var name string
			var cost float64
			if err := rows.Scan(&name, &cost); err != nil {
				t.Fatal(err)
			}
			costs[name] = cost
		}
		rows.Close()
		if costs["Blue"] != 4 || costs["Gold"] != 6 {
			t.Fatalf("variant costs = %v; want the product's 4 without a cost in the sheet, 6 with one", costs)
		}
		var kind string
		if err := db.QueryRow(ctx, `SELECT product_type FROM products WHERE id = $1`, cap).Scan(&kind); err != nil || kind != "variant" {
			t.Fatalf("product type after the import = %q (%v), want variant", kind, err)
		}
	})

	t.Run("a variant's own price changes are in its product's price history", func(t *testing.T) {
		pen := product("IT Pen", "IT-PEN-"+s, nil)
		rec := variant(pen, "IT-PEN-BLUE-"+s, map[string]any{"pricing_mode": "fixed", "price": 3})
		var created struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &created)
		if created.Data.ID == "" {
			t.Fatalf("variant: %d %s", rec.Code, rec.Body.String())
		}
		if rec := send(http.MethodPut, "/ProductVariant/"+created.Data.ID, map[string]any{"price": 3.5}); rec.Code != http.StatusOK {
			t.Fatalf("reprice the variant: %d %s", rec.Code, rec.Body.String())
		}
		var oldPrice, newPrice float64
		if err := db.QueryRow(ctx, `SELECT old_price::float8, new_price::float8 FROM price_histories WHERE product_id = $1 AND variant_id = $2`,
			pen, created.Data.ID).Scan(&oldPrice, &newPrice); err != nil || oldPrice != 3 || newPrice != 3.5 {
			t.Fatalf("variant price history = %v -> %v (%v), want 3 -> 3.5", oldPrice, newPrice, err)
		}
	})

	t.Run("an attribute has one name, and is not deleted while variants use it", func(t *testing.T) {
		name := "IT Fit " + s
		attr := func(id, attrName, code string) *httptest.ResponseRecorder {
			return send(http.MethodPost, "/ProductAttribute/", map[string]any{
				"id": id, "attribute_name": attrName, "attribute_code": code, "attribute_type": "select", "values": []map[string]any{{"value": "Slim"}, {"value": "Regular"}},
			})
		}
		attrID := uuid.NewString()
		t.Cleanup(func() { _, _ = db.Exec(ctx, `DELETE FROM product_attributes WHERE id = $1`, attrID) })
		if rec := attr(attrID, name, "it_fit_"+s); rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("attribute: %d %s", rec.Code, rec.Body.String())
		}
		if rec := attr(uuid.NewString(), "it fit "+s, "it_fit2_"+s); rec.Code != http.StatusConflict {
			t.Fatalf("second attribute of the same name: want 409, got %d %s", rec.Code, rec.Body.String())
		}
		jeans := product("IT Jeans", "IT-JEANS-"+s, nil)
		if rec := variant(jeans, "IT-JEANS-SLIM-"+s, map[string]any{"attributes": map[string]any{name: "Slim"}}); rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("variant with the attribute: %d %s", rec.Code, rec.Body.String())
		}
		if rec := send(http.MethodDelete, "/ProductAttribute/"+attrID, nil); rec.Code != http.StatusConflict {
			t.Fatalf("delete an attribute in use: want 409, got %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("a duplicated variant leaves its scan codes behind", func(t *testing.T) {
		jar := product("IT Jar", "IT-JAR-"+s, nil)
		rec := variant(jar, "IT-JAR-L-"+s, map[string]any{
			"scale_number": 4711, "additional_packages": []map[string]any{{"barcode": "IT-PACK-" + s, "units": 6}},
		})
		if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("variant with codes: %d %s", rec.Code, rec.Body.String())
		}
		var source struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &source)
		if source.Data.ID == "" {
			t.Fatalf("no variant id in %s", rec.Body.String())
		}
		copied, err := svc.DuplicateVariant(scoped, source.Data.ID)
		if err != nil {
			t.Fatalf("duplicate: %v", err)
		}
		var scale *float64
		var packages []byte
		if err := db.QueryRow(ctx, `SELECT scale_number::float8, COALESCE(additional_packages::text, 'null') FROM product_variants WHERE id = $1`,
			copied.Variant.ID).Scan(&scale, &packages); err != nil {
			t.Fatal(err)
		}
		if scale != nil || (string(packages) != "null" && string(packages) != "[]") {
			t.Fatalf("copy kept scale number %v and packages %s", scale, packages)
		}
	})
}
