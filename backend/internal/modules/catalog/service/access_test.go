package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// allowAll grants every permission, restricts no field and scopes no row.
type allowAll struct{ plugincaps.AuthorizationPort }

func (allowAll) CheckPermission(context.Context, string, string) error { return nil }
func (allowAll) PassesDataScope(context.Context, string, map[string]any) bool {
	return true
}

func (allowAll) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}

func (allowAll) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}

func (allowAll) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

func (allowAll) BranchLimit(context.Context, string, string) ([]string, bool) {
	return nil, false
}

func (allowAll) RoleRecordFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

// fieldRole hides fields from a role (neither read nor written), keeps rows
// out of its data scope, and denies resource:action pairs.
type fieldRole struct {
	allowAll
	hidden     []string
	outOfScope []string
	deny       []string
}

func (r fieldRole) CheckPermission(_ context.Context, resource, action string) error {
	if slices.Contains(r.deny, resource+":"+action) {
		return errors.New("denied")
	}
	return nil
}

func (r fieldRole) PassesDataScope(_ context.Context, _ string, row map[string]any) bool {
	return !slices.Contains(r.outOfScope, crud.Stringify(row["id"]))
}

func (r fieldRole) strip(data map[string]any) map[string]any {
	out := maps.Clone(data)
	for _, f := range r.hidden {
		delete(out, f)
	}
	return out
}

func (r fieldRole) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return r.strip(data)
}

func (r fieldRole) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return r.strip(item)
}

func TestBulkUpdateProducts_AppliesFieldPermissionsAndDataScope(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		updatedRowsByID: map[string]map[string]any{},
		get: map[string]map[string]any{
			"Product:p1": {"id": "p1", "name": "A", "company_id": "c1"},
			"Product:p2": {"id": "p2", "name": "B", "company_id": "c1"},
		},
	}
	svc := newFixesTestService(repo, nil)
	svc.(*DefaultService).authz = fieldRole{hidden: []string{"cost_price"}, outOfScope: []string{"p2"}}
	res, err := svc.BulkUpdateProducts(fixesTestCtx(), []types.BulkProductUpdateRow{
		{ID: "p1", Data: map[string]any{"price": 5, "cost_price": 1}},
		{ID: "p2", Data: map[string]any{"price": 5}},
		{ID: "p1", Data: map[string]any{"price": 6}},
	})
	if err != nil {
		t.Fatalf("BulkUpdateProducts: %v", err)
	}
	if res.Updated != 1 || len(res.Errors) != 2 ||
		!strings.Contains(res.Errors[0], "may not change cost_price") || !strings.Contains(res.Errors[1], "p2: Product") {
		t.Fatalf("want the hidden field and the out-of-scope row refused, got %#v", res)
	}
	if _, wrote := repo.updatedRowsByID["p2"]; wrote {
		t.Fatal("a product outside the data scope was written")
	}
	if got := repo.updatedRowsByID["p1"]; got == nil || got["cost_price"] != nil {
		t.Fatalf("p1 write = %#v", got)
	}
}

func TestProductEditHistory_HidesFieldsAndRefusesRestrictedRollback(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		updatedRowsByID: map[string]map[string]any{},
		get: map[string]map[string]any{
			"Product:p1": {"id": "p1", "name": "Widget", "company_id": "c1", "price": 12, "cost_price": 5},
			"Product:p9": {"id": "p9", "name": "Other", "company_id": "c1"},
		},
		list: map[string][]map[string]any{
			"entity_revisions": {{
				"id": "r1", "entity_name": "Product", "entity_id": "p1", "created_at": "2026-01-02T00:00:00Z",
				"previous_data":  map[string]any{"id": "p1", "price": 10, "cost_price": 4},
				"new_data":       map[string]any{"id": "p1", "price": 12, "cost_price": 5},
				"changed_fields": []any{"price", "cost_price"},
				"metadata":       map[string]any{"product_id": "p1"},
			}},
		},
	}
	svc := newFixesTestService(repo, nil)
	svc.(*DefaultService).authz = fieldRole{hidden: []string{"cost_price"}, outOfScope: []string{"p9"}}
	res, err := svc.GetProductEditHistory(fixesTestCtx(), "p1", "", false)
	if err != nil || len(res.Items) != 1 {
		t.Fatalf("history = %+v, %v", res, err)
	}
	item := res.Items[0]
	if strings.Contains(string(item.PreviousData), "cost_price") || strings.Contains(string(item.NewData), "cost_price") ||
		!slices.Equal(item.ChangedFields, []string{"price"}) {
		t.Fatalf("history shows a hidden field: %s / %s / %v", item.PreviousData, item.NewData, item.ChangedFields)
	}
	if _, err := svc.GetProductEditHistory(fixesTestCtx(), "p9", "", false); !apperr.IsNotFound(err) {
		t.Fatalf("history of a product outside the scope = %v, want not found", err)
	}
	if _, err := svc.GetProductEditHistory(fixesTestCtx(), "p1", "v-of-another", false); !apperr.IsNotFound(err) {
		t.Fatalf("history of another product's variant = %v, want not found", err)
	}
	if _, err := svc.RollbackProductEditHistory(fixesTestCtx(), "r1"); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("rolling back a hidden cost = %v, want 403", err)
	}
	if len(repo.updatedRowsByID) != 0 {
		t.Fatalf("a refused rollback wrote %#v", repo.updatedRowsByID)
	}
}

func TestImportVariants_NeedsVariantCreateAndItsFields(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		created: make(map[string]map[string]any),
		get:     map[string]map[string]any{"Product:p1": {"id": "p1", "name": "Shirt", "product_type": "standard"}},
	}
	svc := newFixesTestService(repo, nil)
	items := []types.VariantImportItem{{ProductID: "p1", Name: "S", CostPrice: 3}}
	svc.(*DefaultService).authz = fieldRole{deny: []string{"productvariant:create"}}
	if _, err := svc.ImportVariants(fixesTestCtx(), "", items); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("import without productvariant:create = %v, want 403", err)
	}
	svc.(*DefaultService).authz = fieldRole{hidden: []string{"cost_price"}}
	if _, err := svc.ImportVariants(fixesTestCtx(), "", items); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("import of a hidden cost = %v, want 403", err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("a refused import created %#v", repo.created)
	}
}
