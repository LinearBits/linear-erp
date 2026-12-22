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
	catalogservice "github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An import sets who a product is bought from (by name or code), how it is
// reordered and how it is tracked; a supplier of another company is not found.
func TestImportSetsSupplierReorderingAndTrackingIntegration(t *testing.T) {
	pool, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID, otherCompany := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Import Tenant", "Import Company")
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Other', 'USD')`, otherCompany, tenantID)
	vendor := func(company, name, code string) string {
		id := uuid.NewString()
		exec(`INSERT INTO vendors (id, tenant_id, company_id, name, vendor_code) VALUES ($1, $2::uuid, $3, $4, NULLIF($5, ''))`, id, tenantID, company, name, code)
		return id
	}
	dairy := vendor(companyID, "Dairy Co", "DC-1")
	twin := vendor(companyID, "Twin", "TW-2")
	vendor(otherCompany, "Elsewhere", "EL-1")

	entityRepo := repository.NewPostgresEntityRepository(pool)
	registry := functions.NewRegistry()
	catalogservice.RegisterFunctions(registry, catalogservice.NewService(httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{
		Config: testutil.Config(), Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: typedrepo.NewTxManager(pool), DB: pool,
	})))
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: entityRepo, Registry: registry, Authz: permissiveIntegrationAuthPort{}})
	if err != nil {
		t.Fatal(err)
	}
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-import", "tenant_admin")(fh.Routes())

	yes, lead, reorder, most, half := true, 9.0, 24.0, 100.0, 1.5
	rows := []types.ProductImportItem{
		{Name: "Milk", SKU: "MILK", SupplierName: "dairy co", LeadTimeDays: &lead, ReorderQuantity: &reorder, MaxStockLevel: &most, TrackBatches: &yes},
		{Name: "Phone", SKU: "PHONE", SupplierName: "TW-2", TrackSerialNumbers: &yes},
		{Name: "Abroad", SKU: "ABROAD", SupplierName: "Elsewhere"},
		{Name: "Both", SKU: "BOTH", TrackSerialNumbers: &yes, TrackBatches: &yes},
		{Name: "Stocked", SKU: "STOCKED", TrackBatches: &yes, StockByLocation: map[string]float64{"Main": 4}},
		{Name: "Slow", SKU: "SLOW", LeadTimeDays: &half},
	}
	for _, dry := range []bool{true, false, false} {
		body, err := json.Marshal(types.ImportProductsRequest{DryRun: dry, Products: rows})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/importProducts", bytes.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var resp struct {
			Data types.ProductImportResult `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("import = %d %s", rec.Code, rec.Body)
		}
		got := resp.Data
		for i, want := range []string{"", "", "was not found", "not both", "no opening stock", "whole number of days"} {
			if row := got.Rows[i]; (want == "") != (row.Error == "") || !strings.Contains(row.Error, want) {
				t.Fatalf("dry run %v, %s: %q, want %q", dry, rows[i].Name, row.Error, want)
			}
		}
	}
	for _, want := range []struct {
		sku, supplier   string
		lead            int
		reorder, most   float64
		serial, batches bool
	}{{"MILK", dairy, 9, 24, 100, false, true}, {"PHONE", twin, 0, 0, 0, true, false}} {
		got := want
		if err := pool.QueryRow(ctx, `SELECT supplier_id, COALESCE(lead_time_days, 0), COALESCE(reorder_quantity, 0)::float8, COALESCE(max_stock_level, 0)::float8,
				track_serial_numbers, track_batches FROM products WHERE company_id = $1 AND sku = $2`, companyID, want.sku).
			Scan(&got.supplier, &got.lead, &got.reorder, &got.most, &got.serial, &got.batches); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}
