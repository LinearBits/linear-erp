package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestCatalogFunctions_ValidateBarcodesUnique_AcceptsCodesKeyAndDetectsVariant(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		list: map[string][]map[string]any{
			"Product": {
				{"id": "p-simple", "name": "بقسماط صغير", "sku": "S1", "barcode": "6223000433003", "company_id": "c1"},
			},
			"ProductVariant": {
				{
					"id":         "v1",
					"name":       "كيس صغير",
					"sku":        "V1",
					"barcode":    "6223000433003",
					"company_id": "c1",
					"product_id": "p-parent",
				},
			},
		},
		get: map[string]map[string]any{
			"Product": {"id": "p-parent", "name": "بقسماط مطحون", "company_id": "c1"},
		},
	}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	payload := json.RawMessage(`{"codes":["6223000433003"],"company_id":"c1"}`)
	result, err := registry.Dispatch(ctx, "validateBarcodesUnique", payload)
	if err != nil {
		t.Fatalf("validateBarcodesUnique: %v", err)
	}
	res := result.(*types.BarcodeValidationResponse)
	if res.Valid == true {
		t.Fatal("expected valid=false when product and variant share barcode")
	}
	if len(res.Duplicates) != 1 {
		t.Fatalf("expected 1 duplicate object, got %#v", res.Duplicates)
	}
	if res.Duplicates[0].EntityType != "Product" {
		t.Fatalf("expected Product conflict first, got %#v", res.Duplicates[0])
	}
}

func TestCatalogFunctions_ValidateBarcodesUnique_ExcludesCurrentProduct(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		list: map[string][]map[string]any{
			"Product": {
				{"id": "p-self", "name": "Me", "barcode": "111", "company_id": "c1"},
			},
		},
	}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	payload := json.RawMessage(`{"codes":["111"],"currentProductId":"p-self","company_id":"c1"}`)
	result, err := registry.Dispatch(ctx, "validateBarcodesUnique", payload)
	if err != nil {
		t.Fatalf("validateBarcodesUnique: %v", err)
	}
	res := result.(*types.BarcodeValidationResponse)
	if res.Valid != true {
		t.Fatalf("expected valid when excluding self product: %#v", res)
	}
}

func TestCatalogFunctions_ValidateBarcodesUnique_ExcludesCurrentVariant(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		list: map[string][]map[string]any{
			"Product": nil,
			"ProductVariant": {
				{"id": "v-self", "name": "Row", "barcode": "222", "company_id": "c1", "product_id": "p1"},
			},
		},
	}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	payload := json.RawMessage(`{"codes":["222"],"currentVariantId":"v-self","company_id":"c1"}`)
	result, err := registry.Dispatch(ctx, "validateBarcodesUnique", payload)
	if err != nil {
		t.Fatalf("validateBarcodesUnique: %v", err)
	}
	res := result.(*types.BarcodeValidationResponse)
	if res.Valid != true {
		t.Fatalf("expected valid when excluding self variant: %#v", res)
	}
}

func TestCatalogFunctions_ValidateBarcodesUnique_DetectsBarcodesArrayOnlyProduct(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		list: map[string][]map[string]any{
			"Product": {
				{
					"id":         "p-alt",
					"name":       "Alt Barcode Product",
					"sku":        "ALT-1",
					"barcode":    "",
					"barcodes":   []string{"6223000433003"},
					"company_id": "c1",
				},
			},
		},
	}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	payload := json.RawMessage(`{"codes":["6223000433003"],"company_id":"c1"}`)
	result, err := registry.Dispatch(ctx, "validateBarcodesUnique", payload)
	if err != nil {
		t.Fatalf("validateBarcodesUnique: %v", err)
	}
	res := result.(*types.BarcodeValidationResponse)
	if res.Valid {
		t.Fatal("expected valid=false when barcode exists only in barcodes[]")
	}
	if len(res.Duplicates) != 1 {
		t.Fatalf("expected 1 duplicate, got %#v", res.Duplicates)
	}
	if res.Duplicates[0].ProductName != "Alt Barcode Product" {
		t.Fatalf("unexpected duplicate: %#v", res.Duplicates[0])
	}
}

func TestCatalogFunctions_GetProductQuickStats(t *testing.T) {
	repo := &stubCatalogEntityRepo{get: map[string]map[string]any{"Product:p1": {"id": "p1", "name": "Widget", "company_id": "c1"}}}
	bus := events.NewBus()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, EventBus: bus})
	svc := NewService(deps)
	deps.Registry.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(repo))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	payload := json.RawMessage(`{"product_id":"p1"}`)
	result, err := registry.Dispatch(ctx, "getProductQuickStats", payload)
	if err != nil {
		t.Fatalf("getProductQuickStats: %v", err)
	}
	stats, ok := result.(*types.ProductQuickStats)
	if !ok {
		t.Fatalf("expected *types.ProductQuickStats; got %T", result)
	}
	if stats.TotalStock != 0 {
		t.Errorf("expected 0 stock; got %v", stats.TotalStock)
	}
}

func TestParseBulkProductUpdateRows_IdsAndUpdatesMap(t *testing.T) {
	req := types.BulkUpdateProductsRequest{
		IDs:     []string{"a", "b"},
		Updates: map[string]any{"company_id": "c2"},
	}
	rows, err := req.ParseRows()
	if err != nil {
		t.Fatalf("ParseRows: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows; got %d", len(rows))
	}
	if rows[0].ID != "a" || rows[1].ID != "b" {
		t.Fatalf("unexpected ids: %#v", rows)
	}
	if crud.Stringify(rows[0].Data["company_id"]) != "c2" {
		t.Fatalf("expected company_id on patch; got %#v", rows[0].Data)
	}
}

func TestCatalogFunctions_BulkUpdateProducts_EmptyItems(t *testing.T) {
	repo := &stubCatalogEntityRepo{}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	payload := json.RawMessage(`{"ids":[],"updates":{}}`)
	if _, err := registry.Dispatch(ctx, "bulkUpdateProducts", payload); !apperr.IsBadRequest(err) {
		t.Fatalf("bulkUpdateProducts with no ids: want validation error, got %v", err)
	}
}

func TestCatalogFunctions_BulkUpdateProducts_ClearsCategoryOnCompanyTransfer(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		get: map[string]map[string]any{
			"Product": {
				"id":          "p1",
				"name":        "Widget",
				"company_id":  "c1",
				"category_id": "cat-1",
			},
		},
		updatedRowsByID: make(map[string]map[string]any),
	}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		r.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(repo))
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}, CompanyAccess: stubCompanyAccess{"c2": true}}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	payload := json.RawMessage(`{"ids":["p1"],"updates":{"company_id":"c2"}}`)
	if _, err := registry.Dispatch(ctx, "bulkUpdateProducts", payload); err != nil {
		t.Fatalf("bulkUpdateProducts transfer: %v", err)
	}

	updated := repo.updatedRowsByID["p1"]
	if updated == nil {
		t.Fatal("expected product update payload to be captured")
	}
	if got := crud.Stringify(updated["company_id"]); got != "c2" {
		t.Fatalf("expected company_id=c2, got %q", got)
	}
	if value, exists := updated["category_id"]; !exists || value != nil {
		t.Fatalf("expected category_id to be cleared (nil) on transfer, got %#v", updated["category_id"])
	}
	if v, ok := updated["category_ids"].([]byte); !ok || string(v) != "[]" {
		t.Fatalf("expected category_ids cleared to [] on transfer, got %#v", updated["category_ids"])
	}
}

func TestCatalogFunctions_BulkUpdateProducts_KeepsCategoryWhenCompanyUnchanged(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		get: map[string]map[string]any{
			"Product": {
				"id":          "p1",
				"name":        "Widget",
				"company_id":  "c1",
				"category_id": "cat-1",
			},
		},
		updatedRowsByID: make(map[string]map[string]any),
	}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	payload := json.RawMessage(`{"ids":["p1"],"updates":{"company_id":"c1"}}`)
	if _, err := registry.Dispatch(ctx, "bulkUpdateProducts", payload); err != nil {
		t.Fatalf("bulkUpdateProducts same company: %v", err)
	}

	updated := repo.updatedRowsByID["p1"]
	if updated == nil {
		t.Fatal("expected product update payload to be captured")
	}
	if _, exists := updated["category_id"]; exists {
		t.Fatalf("expected category_id to remain unchanged when company is same, got payload=%#v", updated)
	}
}

func newImportTestRegistry(repo *stubCatalogEntityRepo) *functions.Registry {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		r.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(repo))
		return r
	}(), EventBus: events.NewBus(), TxMgr: &stubTxManager{}}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)
	return registry
}

func TestCatalogFunctions_ImportVariants_Validation(t *testing.T) {
	registry := newImportTestRegistry(&stubCatalogEntityRepo{created: make(map[string]map[string]any)})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for name, payload := range map[string]string{
		"no rows":         `{"variants":[]}`,
		"no product":      `{"variants":[{"name":"S"}]}`,
		"no name":         `{"variants":[{"product_id":"p1"}]}`,
		"negative price":  `{"variants":[{"product_id":"p1","name":"S","price":-1}]}`,
		"negative cost":   `{"variants":[{"product_id":"p1","name":"S","cost_price":-1}]}`,
		"fraction scale":  `{"variants":[{"product_id":"p1","name":"S","scale_number":1.5}]}`,
		"unknown field":   `{"variants":[{"product_id":"p1","name":"S","stock_quantity":4}]}`,
		"old row payload": `{"rows":[{"original_product_name":"Shirt"}]}`,
	} {
		if _, err := registry.Dispatch(ctx, "importVariantsFromCsv", json.RawMessage(payload)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestCatalogFunctions_ImportVariants_CreatesVariants(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		created: make(map[string]map[string]any),
		get:     map[string]map[string]any{"Product:p1": {"id": "p1", "name": "Shirt"}},
	}
	registry := newImportTestRegistry(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	payload := json.RawMessage(`{"variants":[{"product_id":"p1","name":"Size S","price":10,"cost_price":4},{"product_id":"p1","name":"Size M"}]}`)
	result, err := registry.Dispatch(ctx, "importVariantsFromCsv", payload)
	if err != nil {
		t.Fatalf("importVariantsFromCsv: %v", err)
	}
	res := result.(*types.VariantImportResult)
	if res.Created != 2 || res.Total != 2 || res.Skipped != 0 {
		t.Errorf("unexpected result %#v", res)
	}
}

func TestCatalogFunctions_GetProductQuickStats_MissingProductID(t *testing.T) {
	repo := &stubCatalogEntityRepo{}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	_, err := registry.Dispatch(ctx, "getProductQuickStats", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected error when product_id is missing")
	}
	if !strings.Contains(err.Error(), "product_id") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCatalogFunctions_BulkUpdateProducts_InvalidJSON(t *testing.T) {
	repo := &stubCatalogEntityRepo{}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	_, err := registry.Dispatch(ctx, "bulkUpdateProducts", json.RawMessage(`{`))
	if err == nil {
		t.Fatal("expected JSON parse error")
	}
}

func TestCatalogFunctions_DuplicateVariant_requiresVariantID(t *testing.T) {
	repo := &stubCatalogEntityRepo{}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	_, err := registry.Dispatch(ctx, "duplicateVariant", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected validation error for missing variant_id")
	}
}

func TestCatalogFunctions_DuplicateVariant_createsCopy(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		createdRows: make(map[string][]map[string]any),
		get: map[string]map[string]any{
			"ProductVariant:v1": {
				"id": "v1", "product_id": "p1", "name": "Size M", "sku": "SKU-M",
				"tenant_id": "t1", "company_id": "c1",
			},
		},
	}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		r.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(repo))
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}}))
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	result, err := registry.Dispatch(ctx, "duplicateVariant", json.RawMessage(`{"variant_id":"v1"}`))
	if err != nil {
		t.Fatalf("duplicateVariant: %v", err)
	}
	res, ok := result.(*types.DuplicateVariantResponse)
	if !ok {
		t.Fatalf("expected *types.DuplicateVariantResponse; got %T", result)
	}
	if res.DuplicatedFrom != "v1" {
		t.Fatalf("duplicated_from got %v", res.DuplicatedFrom)
	}
	if res.Variant == nil || res.Variant.ID == "" || res.Variant.ID == "v1" {
		t.Fatalf("expected new variant id distinct from v1, got %#v", res.Variant)
	}
}

func TestCatalogFunctions_LookupBarcode_findsVariant(t *testing.T) {
	repo := &stubCatalogEntityRepo{}
	// The scan lookup resolves the code in one query; the service turns its
	// variant row into the match.
	scan := stubScanCodes{
		"6223000433003": {Variant: map[string]any{
			"id":         "v1",
			"name":       "Size M",
			"sku":        "6223000433003",
			"barcode":    "6223000433003",
			"company_id": "c1",
			"product_id": "p1",
		}},
	}
	bus := events.NewBus()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, allowAll{})
		return r
	}(), EventBus: bus, TxMgr: &stubTxManager{}})).(*DefaultService)
	svc.scanCodes = scan
	registry := functions.NewRegistry()
	RegisterFunctions(registry, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	result, err := registry.Dispatch(ctx, "lookupBarcode", json.RawMessage(`{"barcode":"6223000433003","company_id":"c1"}`))
	if err != nil {
		t.Fatalf("lookupBarcode: %v", err)
	}
	res, ok := result.(*types.LookupBarcodeResponse)
	if !ok {
		t.Fatalf("expected *types.LookupBarcodeResponse, got %T", result)
	}
	if len(res.Matches) != 1 || res.Matches[0].EntityType != "variant" {
		t.Fatalf("expected one variant match, got %#v", res.Matches)
	}
}
