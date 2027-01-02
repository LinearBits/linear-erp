package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// stubCompanyAccess allows exactly the listed company ids.
type stubCompanyAccess map[string]bool

func (s stubCompanyAccess) CheckUserCompanyAccess(_ context.Context, _, companyID, _ string) (bool, error) {
	return s[companyID], nil
}

func newFixesTestService(repo *stubCatalogEntityRepo, companyAccess pluginkit.CompanyAccessChecker) Service {
	r := pluginkit.NewServiceRegistry()
	r.Register(plugincaps.CapAuthorization, allowAll{})
	// Stock levels are read through the inventory capability (a move or
	// delete of a stocked product is refused).
	r.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(repo))
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: r, EventBus: events.NewBus(), TxMgr: &stubTxManager{}, CompanyAccess: companyAccess,
	})).(*DefaultService)
	svc.scanCodes = stubScanCodes{}
	return svc
}

func fixesTestCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
}

func TestBulkUpdateProducts_StripsServerManagedFieldsAndNilData(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		updatedRowsByID: map[string]map[string]any{},
		get:             map[string]map[string]any{"Product:p1": {"id": "p1", "name": "Widget", "company_id": "c1"}},
	}
	svc := newFixesTestService(repo, nil)
	patch := map[string]any{"name": "Widget 2", "archived": true, "deleted_at": nil, "created_by": "someone", "tenant_id": "t2"}
	res, err := svc.BulkUpdateProducts(fixesTestCtx(), []types.BulkProductUpdateRow{
		{ID: "p1", Data: patch},
		{ID: "p2", Data: nil},
	})
	if err != nil {
		t.Fatalf("BulkUpdateProducts: %v", err)
	}
	got := repo.updatedRowsByID["p1"]
	for _, field := range []string{"deleted_at", "created_by", "tenant_id", "archived"} {
		if _, ok := got[field]; ok {
			t.Fatalf("%s must be stripped, got %#v", field, got)
		}
		if _, ok := patch[field]; !ok {
			t.Fatalf("bulk update mutated caller's %s", field)
		}
	}
	if _, ok := patch["updated_at"]; ok {
		t.Fatal("bulk update injected updated_at into caller's patch")
	}
	if res.Updated != 1 || len(res.Errors) != 1 || res.Success {
		t.Fatalf("expected one update and one reported error, got %#v", res)
	}
}

func TestBulkUpdateProducts_MovesEveryVariantPastRepositoryPageCap(t *testing.T) {
	const variantCount = 1001
	get := map[string]map[string]any{
		"Product:p1": {"id": "p1", "name": "Shirt", "company_id": "c1"},
	}
	variants := make([]map[string]any, variantCount)
	for i := range variants {
		id := fmt.Sprintf("v-%d", i)
		row := map[string]any{"id": id, "product_id": "p1", "name": "Size M", "company_id": "c1"}
		variants[i] = row
		get["ProductVariant:"+id] = row
	}
	repo := &stubCatalogEntityRepo{
		get: get, list: map[string][]map[string]any{"ProductVariant": variants},
		listPageCap: 1000, updatedRowsByID: map[string]map[string]any{},
	}
	svc := newFixesTestService(repo, stubCompanyAccess{"c2": true})
	result, err := svc.BulkUpdateProducts(fixesTestCtx(), []types.BulkProductUpdateRow{
		{ID: "p1", Data: map[string]any{"company_id": "c2"}},
	})
	if err != nil || result.Updated != 1 {
		t.Fatalf("bulk move = %+v, err = %v", result, err)
	}
	for _, row := range variants {
		id := row["id"].(string)
		if moved := repo.updatedRowsByID[id]; crud.Stringify(moved["company_id"]) != "c2" {
			t.Fatalf("variant %s not moved: %+v", id, moved)
		}
	}
}

func TestBulkUpdateProducts_UsesLockedCompanyForTransfer(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		get: map[string]map[string]any{
			"Product:p1":        {"id": "p1", "name": "Shirt", "company_id": "c2"},
			"ProductVariant:v1": {"id": "v1", "product_id": "p1", "company_id": "c1"},
		},
		list: map[string][]map[string]any{
			"Product":        {{"id": "p1", "company_id": "c2"}},
			"ProductVariant": {{"id": "v1", "product_id": "p1", "company_id": "c1"}},
		},
		lockedProducts:  map[string]map[string]any{"p1": {"id": "p1", "company_id": "c1"}},
		updatedRowsByID: map[string]map[string]any{},
	}
	svc := newFixesTestService(repo, stubCompanyAccess{"c2": true})
	result, err := svc.BulkUpdateProducts(fixesTestCtx(), []types.BulkProductUpdateRow{
		{ID: "p1", Data: map[string]any{"company_id": "c2"}},
	})
	if err != nil || result.Updated != 1 {
		t.Fatalf("bulk move = %+v, err = %v", result, err)
	}
	if moved := repo.updatedRowsByID["v1"]; crud.Stringify(moved["company_id"]) != "c2" {
		t.Fatalf("variant was not moved from locked company: %+v", moved)
	}
}

func TestDuplicateVariant_DoesNotCopyBarcode(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		createdRows: map[string][]map[string]any{},
		get: map[string]map[string]any{
			"Product:p1": {"id": "p1", "name": "Widget", "sku": "W", "barcode": "111"},
			"ProductVariant:v1": {
				"id": "v1", "product_id": "p1", "name": "M", "sku": "W-M", "barcode": "222",
				"created_at": "2020-01-01T00:00:00Z",
			},
		},
		list: map[string][]map[string]any{
			"ProductVariant": {{"id": "v1", "product_id": "p1", "name": "M", "sku": "W-M", "barcode": "222"}},
		},
	}
	svc := newFixesTestService(repo, nil)
	if _, err := svc.DuplicateVariant(fixesTestCtx(), "v1"); err != nil {
		t.Fatalf("DuplicateVariant: %v", err)
	}
	for entity, rows := range repo.createdRows {
		for _, row := range rows {
			if bc := crud.Stringify(row["barcode"]); bc != "" {
				t.Fatalf("%s copy carried barcode %q", entity, bc)
			}
		}
	}
	dup := repo.createdRows["ProductVariant"][len(repo.createdRows["ProductVariant"])-1]
	if _, ok := dup["created_at"]; ok && crud.Stringify(dup["created_at"]) == "2020-01-01T00:00:00Z" {
		t.Fatalf("duplicate must not inherit created_at: %#v", dup)
	}
}

func TestDuplicateVariant_GeneratesDistinctSKUs(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		get: map[string]map[string]any{
			"ProductVariant:v1": {"id": "v1", "product_id": "p1", "name": "Size M", "sku": "SHI-M"},
		},
		createdRows: map[string][]map[string]any{},
	}
	svc := newFixesTestService(repo, nil)
	for range 32 {
		if _, err := svc.DuplicateVariant(fixesTestCtx(), "v1"); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	for _, row := range repo.createdRows["ProductVariant"] {
		sku := crud.Stringify(row["sku"])
		if sku == "" || seen[sku] {
			t.Fatalf("duplicate variant SKU %q", sku)
		}
		seen[sku] = true
	}
}

func TestImportVariants_GeneratesDistinctSKUsForSameName(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		get:         map[string]map[string]any{"Product:p1": {"id": "p1", "name": "Shirt"}},
		createdRows: map[string][]map[string]any{},
	}
	svc := newFixesTestService(repo, nil)
	items := make([]types.VariantImportItem, 128)
	for i := range items {
		items[i] = types.VariantImportItem{ProductID: "p1", Name: "Size M"}
	}
	result, err := svc.ImportVariants(fixesTestCtx(), "", items)
	if err != nil || result.Created != len(items) {
		t.Fatalf("import result = %+v, err = %v", result, err)
	}
	seen := map[string]bool{}
	for _, row := range repo.createdRows["ProductVariant"] {
		sku := crud.Stringify(row["sku"])
		if sku == "" || seen[sku] {
			t.Fatalf("repeated import SKU %q", sku)
		}
		seen[sku] = true
	}
}

// A price in the sheet is what the variant sells at: without a fixed pricing
// mode the till charges the product's price instead.
func TestImportVariants_PriceInTheSheetIsTheVariantsOwn(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		get:         map[string]map[string]any{"Product:p1": {"id": "p1", "name": "Shirt", "price": 100.0}},
		createdRows: map[string][]map[string]any{},
	}
	svc := newFixesTestService(repo, nil)
	_, err := svc.ImportVariants(fixesTestCtx(), "", []types.VariantImportItem{
		{ProductID: "p1", Name: "Size L", Price: 120, CostPrice: 60},
		{ProductID: "p1", Name: "Size M"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := repo.createdRows["ProductVariant"]
	if len(rows) != 2 {
		t.Fatalf("created %d variants, want 2", len(rows))
	}
	if rows[0]["pricing_mode"] != "fixed" || rows[0]["cost_pricing_mode"] != "fixed" {
		t.Fatalf("priced row must be fixed: %#v", rows[0])
	}
	if _, ok := rows[1]["pricing_mode"]; ok {
		t.Fatalf("an unpriced row sells at the product price: %#v", rows[1])
	}
}

func TestImportVariants_RequiresVisibleProduct(t *testing.T) {
	repo := &stubCatalogEntityRepo{createdRows: map[string][]map[string]any{}}
	svc := newFixesTestService(repo, nil)
	if _, err := svc.ImportVariants(fixesTestCtx(), "", []types.VariantImportItem{{Name: "A"}}); err == nil {
		t.Fatal("expected a row without a product to fail")
	}
	res, err := svc.ImportVariants(fixesTestCtx(), "", []types.VariantImportItem{{ProductID: "foreign", Name: "A"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 0 || res.Skipped != 1 || len(res.Errors) != 1 {
		t.Fatalf("an out-of-scope product must be reported, got %#v", res)
	}
	if len(repo.createdRows["ProductVariant"]) != 0 {
		t.Fatalf("no variant may be created, got %#v", repo.createdRows)
	}
}

func TestImportVariantsRejectsAmbiguousProductNameAndCompany(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		list: map[string][]map[string]any{
			"Product": {
				{"id": "p1", "name": "Shirt", "company_id": "c1"},
				{"id": "p2", "name": "Shirt", "company_id": "c1"},
			},
		},
		createdRows: map[string][]map[string]any{},
	}
	svc := newFixesTestService(repo, nil)
	items := []types.VariantImportItem{{ProductName: "Shirt", Name: "Size S"}}
	if _, err := svc.ImportVariants(fixesTestCtx(), "c2", items); err == nil {
		t.Fatal("expected a company scope error")
	}
	if repo.lastListFilters != nil {
		t.Fatalf("import queried another company: %#v", repo.lastListFilters)
	}
	if _, err := svc.ImportVariants(fixesTestCtx(), "c1", items); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("duplicate product name: got %v, want ambiguity error", err)
	}
	if len(repo.createdRows["ProductVariant"]) != 0 {
		t.Fatalf("ambiguous import created variants: %#v", repo.createdRows)
	}
}

func TestNormalizeVariantImportRejectsInfiniteScaleNumber(t *testing.T) {
	scale := math.Inf(1)
	item := types.VariantImportItem{ProductID: "p1", Name: "Size S", ScaleNumber: &scale}
	if err := normalizeVariantImportItem(1, &item); err == nil {
		t.Fatal("expected infinite scale_number to be rejected")
	}
}

// An imported variant without a SKU gets one from its product, readable
// and valid text even for an Arabic name (VAR-XXXX when nothing is Latin);
// a duplicate is COPY, then COPY-2.
func TestImportedAndDuplicatedVariantSKUs(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		get: map[string]map[string]any{
			"Product:p1":        {"id": "p1", "name": "قهوة عربية"},
			"ProductVariant:v1": {"id": "v1", "product_id": "p1", "name": "Size M", "sku": "SHI-M"},
		},
		createdRows: map[string][]map[string]any{},
	}
	svc := newFixesTestService(repo, nil)
	res, err := svc.ImportVariants(fixesTestCtx(), "", []types.VariantImportItem{{ProductID: "p1", Name: "كبير"}})
	if err != nil || res.Created != 1 {
		t.Fatalf("import: %+v %v", res, err)
	}
	sku := crud.Stringify(repo.createdRows["ProductVariant"][0]["sku"])
	if !strings.HasPrefix(sku, "VAR-") || !json.Valid([]byte(`"`+sku+`"`)) {
		t.Fatalf("unexpected sku %q", sku)
	}
	for _, want := range []string{"SHI-M-COPY", "SHI-M-COPY-2"} {
		if _, err := svc.DuplicateVariant(fixesTestCtx(), "v1"); err != nil {
			t.Fatal(err)
		}
		last := repo.createdRows["ProductVariant"][len(repo.createdRows["ProductVariant"])-1]
		if got := crud.Stringify(last["sku"]); got != want {
			t.Fatalf("duplicate sku = %q, want %q", got, want)
		}
	}
}

func TestProductEditHistory_VariantHistoryAndRollbackAuthz(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		updatedRowsByID: map[string]map[string]any{},
		get: map[string]map[string]any{
			"Product:p1":        {"id": "p1", "name": "Widget", "company_id": "c1"},
			"ProductVariant:v1": {"id": "v1", "product_id": "p1", "company_id": "c1"},
		},
		list: map[string][]map[string]any{
			"entity_revisions": {
				{"id": "r1", "entity_name": "ProductVariant", "entity_id": "v1", "created_at": "2026-01-02T00:00:00Z"},
				{"id": "r2", "entity_name": "Product", "entity_id": "p1", "created_at": "2026-01-01T00:00:00Z"},
			},
		},
	}
	svc := newFixesTestService(repo, nil)
	res, err := svc.GetProductEditHistory(fixesTestCtx(), "p1", "v1", true)
	if err != nil {
		t.Fatalf("GetProductEditHistory: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].VariantID != "v1" {
		t.Fatalf("expected the variant's revision, got %#v", res.Items)
	}

	// A role that may only view: a rollback must fail closed even though the
	// function itself only requires product:view.
	svc.(*DefaultService).authz = viewOnly{}
	if _, err := svc.RollbackProductEditHistory(fixesTestCtx(), "r2"); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("expected 403 without product:edit, got %v", err)
	}
	if len(repo.updatedRowsByID) != 0 {
		t.Fatalf("rollback must not write, got %#v", repo.updatedRowsByID)
	}
}

func TestLookupBarcode_MatchesSecondaryCodeFields(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		list: map[string][]map[string]any{
			"Coupon":   {{"id": "cp1", "code": "SAVE10", "company_id": "c1"}},
			"GiftCard": {{"id": "gc1", "card_number": "GC-5555", "company_id": "c1"}},
			"Employee": {
				{"id": "e1", "employee_number": "EMP-7", "full_name": "Sara", "company_id": "c1"},
				{"id": "e2", "barcode": "EMP-BC-9", "full_name": "Omar", "company_id": "c1"},
			},
			"Customer": {{"id": "cu1", "barcode": "CUST-BC-1", "full_name": "Mona", "company_id": "c1"}},
		},
	}
	svc := newFixesTestService(repo, nil)
	svc.(*DefaultService).authz = viewOnly{}
	for code, want := range map[string]string{
		"SAVE10": "coupon", "GC-5555": "giftcard", "EMP-7": "employee",
		// Coupon codes are stored upper-case and scanned or typed in any case.
		"save10": "coupon",
		// A card barcode is not one of a customer's or an employee's list columns.
		"CUST-BC-1": "customer", "EMP-BC-9": "employee",
	} {
		res, err := svc.LookupBarcode(fixesTestCtx(), types.LookupBarcodeRequest{Barcode: code})
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		if len(res.Matches) != 1 || res.Matches[0].EntityType != want {
			t.Fatalf("%s: expected one %s match, got %#v", code, want, res.Matches)
		}
	}
}

// viewOnly grants view on every resource except those listed.
type viewOnly struct {
	plugincaps.AuthorizationPort
	deny []string
}

func (v viewOnly) CheckPermission(_ context.Context, resource, action string) error {
	if action != plugincaps.ActionView || slices.Contains(v.deny, resource) {
		return errors.New("denied")
	}
	return nil
}

func TestLookupBarcode_NamesOnlyRecordsTheCallerMayView(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		list: map[string][]map[string]any{
			"Employee": {{"id": "e1", "employee_number": "EMP-7", "full_name": "Sara", "company_id": "c1"}},
			"GiftCard": {{"id": "gc1", "card_number": "GC-5555", "company_id": "c1"}},
		},
	}
	svc := newFixesTestService(repo, nil)
	svc.(*DefaultService).authz = viewOnly{deny: []string{"Employee", "employee", "GiftCard", "giftcard"}}
	for _, code := range []string{"EMP-7", "GC-5555"} {
		res, err := svc.LookupBarcode(fixesTestCtx(), types.LookupBarcodeRequest{Barcode: code})
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		if len(res.Matches) != 0 {
			t.Fatalf("%s: a caller without view rights must not see the record, got %#v", code, res.Matches)
		}
	}
}

// A till sells the product a code names whatever else has the code, so its
// lookup stops there; every other caller still sees all that matches.
func TestLookupBarcode_FirstMatchStopsAtTheProduct(t *testing.T) {
	for _, tc := range []struct {
		code      string
		first     bool
		want      []string
		listCalls int
	}{
		{"SHARED", false, []string{"product", "customer", "coupon"}, 9},
		{"SHARED", true, []string{"product"}, 0},
		{"CARD", false, []string{"customer"}, 9},
		{"CARD", true, []string{"customer"}, 2},
		{"SN-7", true, []string{"serial"}, 1},
		{"SL-1001", true, []string{"sale"}, 8},
		{"INV-2027-01", true, []string{"invoice"}, 10},
		{"NOTHING", true, nil, 10},
	} {
		repo := &countingCatalogRepo{stubCatalogEntityRepo: &stubCatalogEntityRepo{list: map[string][]map[string]any{
			"Customer": {
				{"id": "cu1", "barcode": "SHARED", "full_name": "Mona", "company_id": "c1"},
				{"id": "cu2", "barcode": "CARD", "full_name": "Omar", "company_id": "c1"},
			},
			"Coupon":       {{"id": "co1", "code": "SHARED", "company_id": "c1"}},
			"SerialNumber": {{"id": "s1", "serial": "SN-7", "status": "available", "product_id": "p1", "product_variant_id": "v1", "company_id": "c1"}},
			"Sale":         {{"id": "sale-1", "sale_number": "SL-1001", "customer_name": "Mona", "company_id": "c1"}},
			"Invoice":      {{"id": "inv-1", "invoice_number": "INV-2027-01", "customer_name": "Omar", "company_id": "c1"}},
		}}}
		svc := newFixesTestService(repo.stubCatalogEntityRepo, nil).(*DefaultService)
		svc.repo, svc.authz = repo, viewOnly{}
		svc.scanCodes = stubScanCodes{"SHARED": {Product: map[string]any{"id": "p1", "name": "Tea"}}}
		res, err := svc.LookupBarcode(fixesTestCtx(), types.LookupBarcodeRequest{Barcode: tc.code, FirstMatch: tc.first})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, match := range res.Matches {
			got = append(got, match.EntityType)
			if match.EntityType == "serial" && (match.Label != "SN-7" || match.Sublabel != "available" || match.ProductID != "p1" || match.VariantID != "v1") {
				t.Errorf("serial match = %+v", match)
			}
		}
		if !slices.Equal(got, tc.want) || repo.calls != tc.listCalls {
			t.Errorf("%s first=%v: %v after %d queries; want %v after %d", tc.code, tc.first, got, repo.calls, tc.want, tc.listCalls)
		}
	}
}

type countingCatalogRepo struct {
	*stubCatalogEntityRepo
	calls int
}

func (r *countingCatalogRepo) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	r.calls++
	return r.stubCatalogEntityRepo.List(ctx, entity, filters, limit, offset)
}

func TestValidateBarcodesRejectsMismatchedCompany(t *testing.T) {
	repo := &stubCatalogEntityRepo{}
	svc := newFixesTestService(repo, nil)
	_, err := svc.ValidateBarcodes(fixesTestCtx(), types.BarcodeValidationRequest{
		Codes: []string{"CODE-1"}, CompanyID: "c2",
	})
	if err == nil {
		t.Fatal("expected a company scope error")
	}
	if repo.lastListFilters != nil {
		t.Fatalf("barcode lookup ran with mismatched company: %#v", repo.lastListFilters)
	}
}

func TestBulkUpdateProducts_OneFailedRowDoesNotAbortTheOthers(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		updatedRowsByID: map[string]map[string]any{},
		updateErrByID:   map[string]error{"p1": errors.New("check constraint violated")},
		get: map[string]map[string]any{
			"Product:p1": {"id": "p1", "name": "A", "company_id": "c1"},
			"Product:p2": {"id": "p2", "name": "B", "company_id": "c1"},
		},
	}
	svc := newFixesTestService(repo, nil)
	res, err := svc.BulkUpdateProducts(fixesTestCtx(), []types.BulkProductUpdateRow{
		{ID: "p1", Data: map[string]any{"price": -1}},
		{ID: "p2", Data: map[string]any{"price": 5}},
	})
	if err != nil {
		t.Fatalf("BulkUpdateProducts: %v", err)
	}
	if res.Updated != 1 || res.Success || len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "p1") {
		t.Fatalf("expected p2 updated and p1 reported, got %#v", res)
	}
	if _, ok := repo.updatedRowsByID["p2"]; !ok {
		t.Fatal("p2 must be written")
	}
}

// A product has one stock level per warehouse and variant; the quick stats
// total every one of them, not the first hundred.
func TestGetProductQuickStats_TotalsEveryStockLevel(t *testing.T) {
	levels := make([]map[string]any, 0, 620)
	for i := range 620 {
		levels = append(levels, map[string]any{
			"id": fmt.Sprintf("sl-%03d", i), "product_id": "p1", "tenant_id": "t1", "company_id": "c1",
			"quantity_on_hand": 2.0, "quantity_reserved": 0.5,
		})
	}
	repo := &stubCatalogEntityRepo{
		get:  map[string]map[string]any{"Product:p1": {"id": "p1", "name": "Shirt", "company_id": "c1", "unit_of_measure": "pcs"}},
		list: map[string][]map[string]any{"StockLevel": levels}, listPageCap: 500,
	}
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, EventBus: events.NewBus(), TxMgr: &stubTxManager{}})
	deps.Registry.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(repo))
	deps.Registry.Register(plugincaps.CapAuthorization, allowAll{})
	stats, err := NewService(deps).GetProductQuickStats(fixesTestCtx(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalStock != 1240 || stats.TotalReserved != 310 || stats.ForecastedQty != 930 {
		t.Fatalf("stock = %v on hand, %v reserved, %v forecast; want 1240, 310, 930", stats.TotalStock, stats.TotalReserved, stats.ForecastedQty)
	}
}

func TestVariantImportErrorLabel_NamesTheFailedRowWhenOnlyAnIDIsKnown(t *testing.T) {
	byID := types.VariantImportItem{ProductID: "787fd868-3a2d-4f16-a4db-63deb06a8087", Name: "Hoodie S"}
	if got := variantImportErrorLabel(byID, "Hoodie M"); got != "Hoodie M" {
		t.Fatalf("label = %q, want the failed variant row", got)
	}
	if got := variantImportErrorLabel(types.VariantImportItem{ProductName: "Hoodie"}, "Hoodie M"); got != "Hoodie" {
		t.Fatalf("label = %q, want the product name", got)
	}
	if got := variantImportErrorLabel(byID, ""); got != byID.ProductID {
		t.Fatalf("label = %q, want the product id as the last resort", got)
	}
}

func TestValidateProductMoveUniqueness_RefusesTargetDuplicateName(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		get: map[string]map[string]any{
			"Product:p1": {"id": "p1", "name": "Mug", "sku": "MUG-1", "company_id": "c1"},
		},
		list: map[string][]map[string]any{
			"Product": {
				{"id": "p1", "name": "Mug", "sku": "MUG-1", "company_id": "c1"},
				{"id": "p2", "name": "Mug", "sku": "OTHER", "company_id": "c2"},
			},
		},
		updatedRowsByID: map[string]map[string]any{},
	}
	svc := newFixesTestService(repo, stubCompanyAccess{"c2": true})
	res, err := svc.BulkUpdateProducts(fixesTestCtx(), []types.BulkProductUpdateRow{
		{ID: "p1", Data: map[string]any{"company_id": "c2"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 0 || len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "already exists") {
		t.Fatalf("expected target duplicate name refusal, got %+v", res)
	}
}

func TestListProductsByNames_ChunksOver500Names(t *testing.T) {
	names := make([]string, 550)
	products := make([]map[string]any, 550)
	for i := range names {
		names[i] = fmt.Sprintf("Product %d", i)
		products[i] = map[string]any{"id": fmt.Sprintf("id-%d", i), "name": names[i], "company_id": "c1"}
	}
	repo := &stubCatalogEntityRepo{
		list:        map[string][]map[string]any{"Product": products},
		listPageCap: 500,
	}
	svc := newFixesTestService(repo, nil).(*DefaultService)
	found, err := svc.listProductsByNames(fixesTestCtx(), names, "c1")
	if err != nil || len(found) != 550 {
		t.Fatalf("listProductsByNames = len %d, err %v", len(found), err)
	}
}
