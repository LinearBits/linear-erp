package http

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// fieldHidingAuthPort is a role that may not read some fields of every entity.
type fieldHidingAuthPort struct {
	testPlatformAuthPort
	hidden []string
}

func (p fieldHidingAuthPort) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	out := maps.Clone(item)
	for _, field := range p.hidden {
		delete(out, field)
	}
	return out
}

func entityHandlerHidingFields(repo repository.EntityRepository, hidden ...string) http.Handler {
	h := NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, fieldHidingAuthPort{hidden: hidden}).Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{TenantID: "test-tenant", CompanyID: "test-company", UserID: "test-user", Role: "admin"}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(ctx, &platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role})
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

// A field the role may not read comes back stripped from the rows, but a
// search on it still said which rows hold the searched value, and a group by
// it returned its values as the group keys.
func TestEntityHandler_Filter_DoesNotSearchOrGroupByUnreadableFields(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "p-1", "name": "Milk", "cost_price": "777", "status": "active"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "p-2", "name": "Bread", "cost_price": "12", "status": "draft"})
	search := map[string]any{
		"filters": map[string]any{}, "q": "777", "search_fields": []string{"name", "cost_price"},
		"response_mode": "paginated", "count_mode": "exact", "page": 1, "size": 10,
	}
	total := func(h http.Handler) int {
		t.Helper()
		resp := doEntityPost(t, h, "/Product/filter", search)
		if resp.Code != http.StatusOK {
			t.Fatalf("search: %d %s", resp.Code, resp.Body.String())
		}
		var decoded struct {
			Data struct {
				Total int `json:"total"`
			} `json:"data"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded.Data.Total
	}
	if got := total(entityHandlerWithAdminScope(repo)); got != 1 {
		t.Fatalf("a role that reads cost_price finds the product by it, got %d", got)
	}
	if got := total(entityHandlerHidingFields(repo, "cost_price")); got != 0 {
		t.Fatalf("a role that may not read cost_price must not find rows by it, got %d", got)
	}

	grouped := map[string]any{
		"filters": map[string]any{}, "group_by": "status", "group_buckets": true,
		"response_mode": "paginated", "page": 1, "size": 10,
	}
	if resp := doEntityPost(t, entityHandlerHidingFields(repo, "status"), "/Product/filter", grouped); resp.Code != http.StatusForbidden {
		t.Fatalf("group by an unreadable field: status %d, want 403: %s", resp.Code, resp.Body.String())
	}
	if resp := doEntityPost(t, entityHandlerHidingFields(repo, "cost_price"), "/Product/filter", grouped); resp.Code != http.StatusOK {
		t.Fatalf("group by a readable field: status %d: %s", resp.Code, resp.Body.String())
	}
}

// searchedFieldsRepo records the fields the search endpoint searched.
type searchedFieldsRepo struct {
	*mockRepo
	searched []string
}

func (r *searchedFieldsRepo) SearchPage(ctx context.Context, entity, query string, fields []string, limit, offset int32) ([]map[string]any, int64, error) {
	r.searched = fields
	return r.mockRepo.SearchPage(ctx, entity, query, fields, limit, offset)
}

// A search that names only fields the role may not read is left with no
// field. It then fell back to the default search fields: wider than asked,
// and on the search endpoint a list that can hold the field just dropped.
func TestEntityHandler_SearchOnOnlyUnreadableFieldsMatchesOnIDAlone(t *testing.T) {
	repo := &searchedFieldsRepo{mockRepo: newMockRepo()}
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "p-1", "name": "Milk", "cost_price": "777", "status": "active"})
	h := entityHandlerHidingFields(repo, "cost_price")
	searched := func(body map[string]any) []string {
		t.Helper()
		repo.searched = nil
		if resp := doEntityPost(t, h, "/Product/search", body); resp.Code != http.StatusOK {
			t.Fatalf("search: %d %s", resp.Code, resp.Body.String())
		}
		return repo.searched
	}
	if got := searched(map[string]any{"q": "777", "search_fields": []string{"cost_price"}}); !slices.Equal(got, []string{"id"}) {
		t.Fatalf("a search on unreadable fields only searched %v, want id alone", got)
	}
	if got := searched(map[string]any{"q": "milk", "search_fields": []string{"name", "cost_price"}}); !slices.Equal(got, []string{"name"}) {
		t.Fatalf("a search on a readable and an unreadable field searched %v, want name", got)
	}
	if got := searched(map[string]any{"q": "milk"}); !slices.Equal(got, repository.DefaultSearchFields) {
		t.Fatalf("a search naming no field searched %v, want the defaults %v", got, repository.DefaultSearchFields)
	}

	// The list endpoint: "milk" is the product's name, which was not asked for.
	resp := doEntityPost(t, h, "/Product/filter", map[string]any{
		"filters": map[string]any{}, "q": "milk", "search_fields": []string{"cost_price"},
		"response_mode": "paginated", "count_mode": "exact", "page": 1, "size": 10,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("filter: %d %s", resp.Code, resp.Body.String())
	}
	var decoded struct {
		Data struct {
			Total int `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Data.Total != 0 {
		t.Fatalf("a list search on unreadable fields only matched %d row(s) on the default fields, want none", decoded.Data.Total)
	}
}

// A filter says which rows hold a value. On a field the role may not read it
// was answered; it is refused, as a group by it is, and never skipped: that
// lists every row.
func TestEntityHandler_Filter_RefusesAFilterOnAnUnreadableField(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "p-1", "name": "Milk", "status": "active"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "p-2", "name": "Bread", "status": "draft"})
	for name, tc := range map[string]struct {
		hidden  string
		filters map[string]any
	}{
		"equality":  {"status", map[string]any{"status": "active"}},
		"$in":       {"status", map[string]any{"status": map[string]any{"$in": []string{"active"}}}},
		"range":     {"status", map[string]any{"status": map[string]any{"$gte": "a", "$lt": "b"}}},
		"JSON path": {"metadata", map[string]any{"metadata->>'tier'": "gold"}},
	} {
		t.Run(name, func(t *testing.T) {
			body := map[string]any{"filters": tc.filters, "response_mode": "paginated", "count_mode": "exact", "page": 1, "size": 10}
			resp := doEntityPost(t, entityHandlerHidingFields(repo, tc.hidden), "/Product/filter", body)
			if want := tc.hidden + `\" is not available to your role`; resp.Code != http.StatusForbidden || !strings.Contains(resp.Body.String(), want) {
				t.Fatalf("a role that may not read %s: status %d, want 403 naming the field: %s", tc.hidden, resp.Code, resp.Body.String())
			}
			// The same request is served to a role that reads the field, and to
			// one that may not read some other field.
			for _, h := range []http.Handler{entityHandlerWithAdminScope(repo), entityHandlerHidingFields(repo, "cost_price")} {
				if resp := doEntityPost(t, h, "/Product/filter", body); resp.Code != http.StatusOK {
					t.Fatalf("a role that reads %s: status %d: %s", tc.hidden, resp.Code, resp.Body.String())
				}
			}
		})
	}
}

// listRecordingRepo records the sort an advanced list reaches the repository
// with and the filters of a plain one.
type listRecordingRepo struct {
	*mockRepo
	sorts  []string
	listed []map[string]any
}

func (r *listRecordingRepo) QueryEntityPage(ctx context.Context, entity string, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	r.sorts = append(r.sorts, params.Sort)
	return r.mockRepo.QueryEntityPage(ctx, entity, params)
}

func (r *listRecordingRepo) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	r.listed = append(r.listed, maps.Clone(filters))
	return r.mockRepo.List(ctx, entity, filters, limit, offset)
}

// A sort ranks the rows by its field, so on a field the role may not read it
// is not applied. It is dropped rather than refused: the same rows come back
// in another order, and a page whose default sort is such a field (the
// customers list sorts by name) still loads.
func TestEntityHandler_Filter_DropsASortOnAnUnreadableField(t *testing.T) {
	repo := &listRecordingRepo{mockRepo: newMockRepo()}
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "p-1", "name": "Milk", "status": "active"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "p-2", "name": "Bread", "status": "draft"})
	// sorted lists the products with sort and returns the sort the repository got.
	sorted := func(h http.Handler, sort string) []string {
		t.Helper()
		repo.sorts, repo.listed = nil, nil
		resp := doEntityPost(t, h, "/Product/filter", map[string]any{
			"filters": map[string]any{}, "sort": sort, "response_mode": "paginated", "count_mode": "exact", "page": 1, "size": 10,
		})
		var decoded struct {
			Data struct {
				Total int `json:"total"`
			} `json:"data"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil || resp.Code != http.StatusOK || decoded.Data.Total != 2 {
			t.Fatalf("sort %q: status %d, total %d, want both products: %s", sort, resp.Code, decoded.Data.Total, resp.Body.String())
		}
		return repo.sorts
	}
	noName := entityHandlerHidingFields(repo, "name")
	if got := sorted(noName, "-name"); !slices.Equal(got, []string{"-created_at"}) {
		t.Fatalf("a sort on an unreadable field alone reached the repository as %q, want newest first", got)
	}
	if got := sorted(noName, "updated_at, +name"); !slices.Equal(got, []string{"updated_at"}) {
		t.Fatalf("a sort on a readable and an unreadable field reached the repository as %q, want the readable key", got)
	}
	// With created_at unreadable too there is nothing to sort by: the list is
	// a plain one, in its own order.
	if got := sorted(entityHandlerHidingFields(repo, "name", "created_at"), "-name"); len(got) != 0 || len(repo.listed) != 1 {
		t.Fatalf("with created_at unreadable as well the list was sorted by %q (plain lists: %d), want one plain list", got, len(repo.listed))
	}
	for _, h := range []http.Handler{entityHandlerWithAdminScope(repo), entityHandlerHidingFields(repo, "cost_price")} {
		if got := sorted(h, "-name"); !slices.Equal(got, []string{"-name"}) {
			t.Fatalf("a role that reads the field had its sort changed to %q", got)
		}
	}
}

func TestReadableSort(t *testing.T) {
	for _, tc := range []struct {
		sort   string
		hidden []string
		want   string
	}{
		{"-name", nil, "-name"},
		{"-name", []string{"cost_price"}, "-name"},
		{"-name", []string{"name"}, "-created_at"},
		{" +name ", []string{"name"}, "-created_at"},
		{"name,-status", []string{"name"}, "-status"},
		{"status, -name,id", []string{"name"}, "status,id"},
		{"-name,created_at", []string{"name", "created_at"}, ""},
		{"-created_at", []string{"created_at"}, ""},
	} {
		hidden := map[string]bool{}
		for _, field := range tc.hidden {
			hidden[field] = true
		}
		if got := readableSort(tc.sort, hidden); got != tc.want {
			t.Errorf("readableSort(%q) without %v = %q, want %q", tc.sort, tc.hidden, got, tc.want)
		}
	}
}

// The tenant and company a client puts in its filters are the session's own:
// the repository replaces them with the session's, so they test nothing and
// are not refused. In a session without a company, company_id is a filter.
func TestRestrictQueryToReadableFields_SessionScopeKeysAreNotClientFilters(t *testing.T) {
	h := NewEntityHandler(crud.NewCRUDPort(newMockRepo()), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, fieldHidingAuthPort{hidden: []string{"tenant_id", "company_id"}})
	request := func() *entityPageRequest {
		return &entityPageRequest{Filters: flexibleFilters{"tenant_id": "t-1", "company_id": "c-1", "name": "Milk"}}
	}
	inCompany := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1", UserID: "u-1", Role: "cashier"})
	if err := h.restrictQueryToReadableFields(inCompany, "Product", request()); err != nil {
		t.Fatalf("the session's own tenant and company in the filters: %v", err)
	}
	tenantWide := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t-1", UserID: "u-1", Role: "cashier"})
	err := h.restrictQueryToReadableFields(tenantWide, "Product", request())
	if !apperr.IsForbidden(err) || !strings.Contains(err.Error(), `"company_id"`) {
		t.Fatalf("a company filter in a session without a company: err = %v, want company_id refused", err)
	}
}

func TestRestrictQueryToReadableFields_DropsRulesFacetsAndAutocompleteOnUnreadableFields(t *testing.T) {
	h := NewEntityHandler(crud.NewCRUDPort(newMockRepo()), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, fieldHidingAuthPort{hidden: []string{"salary"}})
	req := entityPageRequest{
		GroupBy:      "status",
		SearchFields: []string{"full_name", " salary "},
		Query: map[string]any{
			"include_archived": true,
			"custom_rules": []any{
				map[string]any{"field": "salary", "operator": "greater_than", "value": 5000},
				map[string]any{"field": "department", "operator": "equals", "value": "ops"},
			},
			"facets":               map[string]any{"salary": []any{"5000"}, "status": []any{"active"}},
			"autocomplete_filters": []any{map[string]any{"field": "salary", "value": "5"}},
		},
	}
	if err := h.restrictQueryToReadableFields(t.Context(), "Employee", &req); err != nil {
		t.Fatal(err)
	}
	want := entityPageRequest{
		GroupBy:      "status",
		SearchFields: []string{"full_name"},
		Query: map[string]any{
			"include_archived":     true,
			"custom_rules":         []any{map[string]any{"field": "department", "operator": "equals", "value": "ops"}},
			"facets":               map[string]any{"status": []any{"active"}},
			"autocomplete_filters": []any{},
		},
	}
	if !reflect.DeepEqual(req, want) {
		t.Fatalf("request = %#v\nwant the salary search field, rule, facet and autocomplete filter gone: %#v", req, want)
	}

	untouched := entityPageRequest{SearchFields: []string{"full_name"}, Query: map[string]any{"facets": map[string]any{"status": []any{"active"}}}}
	before := entityPageRequest{SearchFields: []string{"full_name"}, Query: map[string]any{"facets": map[string]any{"status": []any{"active"}}}}
	if err := h.restrictQueryToReadableFields(t.Context(), "Employee", &untouched); err != nil || !reflect.DeepEqual(untouched, before) {
		t.Fatalf("a request on readable fields must pass unchanged: %#v err=%v", untouched, err)
	}
}
