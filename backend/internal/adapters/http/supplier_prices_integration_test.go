//go:build integration

package http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	purchasingmodule "github.com/LinearBits/linear-erp/internal/modules/purchasing"
	purchasingservice "github.com/LinearBits/linear-erp/internal/modules/purchasing/service"
	vendorsmodule "github.com/LinearBits/linear-erp/internal/modules/vendors"
	vendorsservice "github.com/LinearBits/linear-erp/internal/modules/vendors/service"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// A buyer keeps a supplier's prices, and an order line without a price takes
// the one for its quantity and day. A cashier and another company see none of
// them, and two prices cannot start together.
func TestSupplierPriceList(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID, otherCompanyID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Price list", "Price list")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, otherCompanyID, "Price list", "Price list other")
	vendorID, productID, otherProductID, variantID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO vendors (id, tenant_id, company_id, name, status, currency) VALUES ($1,$2,$3,'Mill','active','EUR')`, vendorID, tenantID, companyID)
	for _, id := range []string{productID, otherProductID} {
		exec(`INSERT INTO products (id, tenant_id, company_id, name, price, sku) VALUES ($1,$2,$3,'Flour',9,$1)`, id, tenantID, companyID)
	}
	exec(`INSERT INTO product_variants (id, tenant_id, company_id, product_id, name) VALUES ($1,$2,$3,$4,'Big')`, variantID, tenantID, companyID, otherProductID)

	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	tx := typedrepo.NewTxManager(db)
	deps := httpTestDepsWith(port, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: tx, DB: db})
	deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	vendors := vendorsservice.New(deps)
	deps.Registry.Register(plugincaps.CapVendorLookup, vendorsmodule.NewVendorLookupPort(vendors))
	reg := crud.NewServiceRegistry()
	cfg := crud.EntityConfigFor("VendorItem", "vendors")
	vendors.ConfigureItem(&cfg)
	reg.Register("VendorItem", crud.NewCompositeServiceFromDeps(cfg, deps))
	rfq, quotations := purchasingservice.NewRFQServices(deps)
	purchasingmodule.RegisterCRUDServices(reg.Binder(), purchasingservice.NewService(deps), rfq, quotations, purchasingservice.NewPurchaseRequestService(deps))
	entities := adaptershttp.NewEntityHandler(port, tx, nil, outbox.NewPostgresOutbox(db), authztest.RealAuthorizationPort()).WithRegistry(reg).Routes()
	fns := functions.NewRegistry()
	vendorsservice.RegisterFunctions(fns, vendors)

	call := func(role, company, method, path string, body map[string]any) (*httptest.ResponseRecorder, map[string]any) {
		t.Helper()
		scope := tenant.Scope{TenantID: tenantID, CompanyID: company, UserID: "it-" + role, Role: role}
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			entities.ServeHTTP(w, r.WithContext(platformhttp.WithClaimsForTest(tenant.WithScope(r.Context(), scope),
				&platformauth.Claims{UserID: scope.UserID, TenantID: tenantID, Role: role})))
		})
		rec := doEntityRequestIT(t, h, method, path, body)
		var decoded struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
		return rec, decoded.Data
	}
	add := func(want int, fields map[string]any) string {
		t.Helper()
		body := map[string]any{"vendor_id": vendorID, "product_id": productID}
		for k, v := range fields {
			body[k] = v
		}
		rec, row := call("manager", companyID, http.MethodPost, "/VendorItem/", body)
		if rec.Code != want {
			t.Fatalf("price %v: %d %s, want %d", fields, rec.Code, rec.Body.String(), want)
		}
		id, _ := row["id"].(string)
		return id
	}

	base := add(http.StatusCreated, map[string]any{"unit_price": 4.125, "supplier_sku": "F-1", "lead_time_days": 5})
	add(http.StatusCreated, map[string]any{"unit_price": 3.5, "min_quantity": 100})
	add(http.StatusCreated, map[string]any{"unit_price": 5, "valid_from": "2027-01-01"})
	add(http.StatusConflict, map[string]any{"unit_price": 4.5})
	add(http.StatusUnprocessableEntity, map[string]any{"unit_price": -1, "min_quantity": 7})
	add(http.StatusUnprocessableEntity, map[string]any{"unit_price": 1, "min_quantity": 7, "valid_from": "2027-02-01", "valid_to": "2027-01-01"})
	add(http.StatusUnprocessableEntity, map[string]any{"unit_price": 1, "min_quantity": 7, "product_variant_id": variantID})
	add(http.StatusUnprocessableEntity, map[string]any{"unit_price": 1, "min_quantity": 7, "vendor_id": uuid.NewString()})
	var currency string
	if err := db.QueryRow(ctx, `SELECT currency FROM vendor_items WHERE id = $1`, base).Scan(&currency); err != nil || currency != "EUR" {
		t.Fatalf("a price without a currency is in the supplier's: %q %v", currency, err)
	}

	order := func(day string, lines ...map[string]any) map[string]any {
		t.Helper()
		id := uuid.NewString()
		rec, _ := call("manager", companyID, http.MethodPost, "/PurchaseOrder/", map[string]any{
			"id": id, "supplier_id": vendorID, "issued_at": day, "items": lines,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("order: %d %s", rec.Code, rec.Body.String())
		}
		row := map[string]any{}
		var price, quantity float64
		var code *string
		rows, err := db.Query(ctx, `SELECT quantity, unit_price, supplier_sku FROM purchase_order_items WHERE purchase_order_id = $1`, id)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			if err := rows.Scan(&quantity, &price, &code); err != nil {
				t.Fatal(err)
			}
			row[strings.TrimSpace(jsonNumber(quantity))] = price
			if code != nil {
				row["code"] = *code
			}
		}
		return row
	}
	got := order("2026-12-01",
		map[string]any{"product_id": productID, "quantity": 2},
		map[string]any{"product_id": productID, "quantity": 100},
		map[string]any{"product_id": productID, "quantity": 3, "unit_price": 0},
		map[string]any{"product_id": otherProductID, "product_variant_id": variantID, "quantity": 4})
	if got["2"] != 4.125 || got["100"] != 3.5 || got["3"] != 0.0 || got["4"] != 0.0 || got["code"] != "F-1" {
		t.Fatalf("order lines = %v", got)
	}
	if got := order("2027-01-05", map[string]any{"product_id": productID, "quantity": 2}); got["2"] != 5.0 {
		t.Fatalf("an order in the new year = %v", got)
	}

	ask := func(role, company string) (map[string]any, error) {
		scope := tenant.Scope{TenantID: tenantID, CompanyID: company, UserID: "it-" + role, Role: role}
		c := platformhttp.WithClaimsForTest(tenant.WithScope(ctx, scope), &platformauth.Claims{UserID: scope.UserID, TenantID: tenantID, Role: role})
		raw, _ := json.Marshal(map[string]any{"currency": "EUR", "date": "2026-12-01", "items": []map[string]any{
			{"supplier_id": vendorID, "product_id": productID, "quantity": 2},
			{"supplier_id": vendorID, "product_id": otherProductID, "quantity": 2},
		}})
		out, err := fns.Dispatch(c, "getSupplierPrices", raw)
		if err != nil {
			return nil, err
		}
		encoded, _ := json.Marshal(out)
		var decoded map[string]any
		return decoded, json.Unmarshal(encoded, &decoded)
	}
	answer, err := ask("manager", companyID)
	if err != nil {
		t.Fatal(err)
	}
	prices, _ := answer["prices"].([]any)
	if len(prices) != 2 || prices[1] != nil {
		t.Fatalf("prices = %v", answer)
	}
	if first, _ := prices[0].(map[string]any); first["unit_price"] != 4.125 || first["supplier_sku"] != "F-1" || first["lead_time_days"] != 5.0 {
		t.Fatalf("price = %v", prices[0])
	}
	if answer, err := ask("manager", otherCompanyID); err != nil || answer["prices"].([]any)[0] != nil {
		t.Fatalf("another company read the price: %v %v", answer, err)
	}

	if rec, _ := call("manager", otherCompanyID, http.MethodGet, "/VendorItem/"+base, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("another company opened the price: %d", rec.Code)
	}
	if rec, _ := call("cashier", companyID, http.MethodGet, "/VendorItem/"+base, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("a cashier read what a supplier charges: %d", rec.Code)
	}
	if rec, _ := call("manager", companyID, http.MethodPut, "/VendorItem/"+base, map[string]any{"valid_to": "2026-12-31", "unit_price": 4.2}); rec.Code != http.StatusOK {
		t.Fatalf("end a price: %d %s", rec.Code, rec.Body.String())
	}
	if rec, _ := call("manager", companyID, http.MethodPut, "/VendorItem/"+base, map[string]any{"min_quantity": 100}); rec.Code != http.StatusConflict {
		t.Fatalf("moving a price onto another one: %d %s", rec.Code, rec.Body.String())
	}

	// Two people adding the same price at once leave one.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec, _ := call("manager", companyID, http.MethodPost, "/VendorItem/", map[string]any{
				"vendor_id": vendorID, "product_id": productID, "unit_price": 3, "min_quantity": 1000,
			})
			codes[i] = rec.Code
		}()
	}
	wg.Wait()
	var kept int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM vendor_items WHERE company_id = $1 AND min_quantity = 1000`, companyID).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != 1 || codes[0]+codes[1] != http.StatusCreated+http.StatusConflict {
		t.Fatalf("%d prices kept, answers %v", kept, codes)
	}
}

func jsonNumber(v float64) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
