package crud

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// searchFieldsRepo records the search fields each query reaches the
// repository with.
type searchFieldsRepo struct {
	*stubCRUDRepo
	search, page []string
	query, count plugincaps.QueryPageParams
}

func (r *searchFieldsRepo) Search(_ context.Context, _, _ string, fields []string, _ int32) ([]map[string]any, error) {
	r.search = fields
	return nil, nil
}

func (r *searchFieldsRepo) SearchPage(_ context.Context, _, _ string, fields []string, _, _ int32) ([]map[string]any, int64, error) {
	r.page = fields
	return nil, 0, nil
}

func (r *searchFieldsRepo) QueryEntityPage(_ context.Context, _ string, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	r.query = params
	return plugincaps.QueryPageResult{}, nil
}

func (r *searchFieldsRepo) CountEntity(_ context.Context, _ string, params plugincaps.QueryPageParams) (int64, error) {
	r.count = params
	return 0, nil
}

// rolePolicyDB answers the role policy query with one role row holding these
// field permissions.
type rolePolicyDB struct{ fieldPermissions string }

func (d rolePolicyDB) QueryContext(context.Context, string, ...any) (platformauth.Rows, error) {
	return &rolePolicyRows{fieldPermissions: d.fieldPermissions}, nil
}

type rolePolicyRows struct {
	fieldPermissions string
	read             bool
}

func (r *rolePolicyRows) Next() bool {
	first := !r.read
	r.read = true
	return first
}

func (r *rolePolicyRows) Scan(dest ...any) error {
	*dest[1].(*[]byte) = []byte(r.fieldPermissions)
	return nil
}

func (r *rolePolicyRows) Close() error { return nil }
func (r *rolePolicyRows) Err() error   { return nil }

// withRoleFieldPermissions gives every role of the test these field permissions.
func withRoleFieldPermissions(t *testing.T, fieldPermissions string) {
	t.Helper()
	previous := platformauth.GetRolePolicyLoaderForInvalidation()
	platformauth.SetRolePolicyLoader(platformauth.NewRolePolicyLoader(rolePolicyDB{fieldPermissions: fieldPermissions}))
	t.Cleanup(func() { platformauth.SetRolePolicyLoader(previous) })
}

func searchFieldsService(searchFields ...string) (*CRUDService, *searchFieldsRepo) {
	repo := &searchFieldsRepo{stubCRUDRepo: &stubCRUDRepo{}}
	svc := NewCRUDService(EntityConfig{EntityName: "Customer", Module: "test", SearchFields: searchFields},
		repo, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	return svc, repo
}

func roleContext(role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: role})
}

// A role the tenant denied no field searches exactly the fields a search
// always used: the entity's own, the platform defaults, or the ones named.
func TestSearchFields_UnrestrictedRoleSearchesWhatItAlwaysDid(t *testing.T) {
	configured := []string{"full_name", "email", "phone", "id"}
	for name, setup := range map[string]func(t *testing.T) context.Context{
		"no role policy loaded": func(*testing.T) context.Context { return roleContext("cashier") },
		"role without field permissions": func(t *testing.T) context.Context {
			withRoleFieldPermissions(t, `{}`)
			return roleContext("cashier")
		},
		"denials on another entity": func(t *testing.T) context.Context {
			withRoleFieldPermissions(t, `{"employee":{"email":false,"status":false}}`)
			return roleContext("cashier")
		},
		"tenant admin under a denying policy": func(t *testing.T) context.Context {
			withRoleFieldPermissions(t, `{"customer":{"email":false,"status":false}}`)
			return roleContext("tenant_admin")
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := setup(t)

			svc, repo := searchFieldsService(configured...)
			if _, err := svc.Search(ctx, "noor", 10); err != nil {
				t.Fatal(err)
			}
			if _, _, err := svc.SearchPage(ctx, "noor", 10, 0); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(repo.search, configured) || !slices.Equal(repo.page, configured) {
				t.Fatalf("configured fields: Search searched %v, SearchPage %v, want %v", repo.search, repo.page, configured)
			}
			if _, _, err := svc.SearchPage(WithSearchFields(ctx, []string{"email"}), "noor", 10, 0); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(repo.page, []string{"email"}) {
				t.Fatalf("named fields: SearchPage searched %v, want the one named", repo.page)
			}

			svc, repo = searchFieldsService()
			if _, err := svc.Search(ctx, "noor", 10); err != nil {
				t.Fatal(err)
			}
			if _, _, err := svc.SearchPage(ctx, "noor", 10, 0); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(repo.search, entitystore.DefaultSearchFields) || !slices.Equal(repo.page, entitystore.DefaultSearchFields) {
				t.Fatalf("default fields: Search searched %v, SearchPage %v, want %v", repo.search, repo.page, entitystore.DefaultSearchFields)
			}

			// A page that names no search field searches the platform defaults.
			if _, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{Query: "noor"}); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.CountAdvanced(ctx, plugincaps.QueryPageParams{Query: "noor"}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(repo.query.SearchFields, entitystore.DefaultSearchFields) || !slices.Equal(repo.count.SearchFields, entitystore.DefaultSearchFields) {
				t.Fatalf("a page naming no field reached the repository with %v / %v, want the defaults", repo.query.SearchFields, repo.count.SearchFields)
			}
			// ...and the entity's own fields when it has them (a product by SKU).
			configuredSvc, configuredRepo := searchFieldsService(configured...)
			if _, err := configuredSvc.QueryPage(ctx, plugincaps.QueryPageParams{Query: "noor"}); err != nil {
				t.Fatal(err)
			}
			if _, err := configuredSvc.CountAdvanced(ctx, plugincaps.QueryPageParams{Query: "noor"}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(configuredRepo.query.SearchFields, configured) || !slices.Equal(configuredRepo.count.SearchFields, configured) {
				t.Fatalf("a page naming no field searched %v / %v, want the entity's %v", configuredRepo.query.SearchFields, configuredRepo.count.SearchFields, configured)
			}
			if _, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{Query: "noor", SearchFields: []string{"email", "status"}}); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(repo.query.SearchFields, []string{"email", "status"}) {
				t.Fatalf("a page naming its fields reached the repository with %v", repo.query.SearchFields)
			}
		})
	}
}

// A field the role may not read comes back stripped from the rows, but a
// search on it still said which rows hold the searched value. The fields a
// client names were checked; the ones a search falls back to were not.
func TestSearchFields_SkipFieldsTheRoleMayNotRead(t *testing.T) {
	withRoleFieldPermissions(t, `{"customer":{"email":false,"phone":false,"status":false}}`)
	ctx := roleContext("cashier")

	svc, repo := searchFieldsService("full_name", "email", "phone", "id")
	if _, err := svc.Search(ctx, "noor@example.test", 10); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SearchPage(ctx, "noor@example.test", 10, 0); err != nil {
		t.Fatal(err)
	}
	if want := []string{"full_name", "id"}; !slices.Equal(repo.search, want) || !slices.Equal(repo.page, want) {
		t.Fatalf("configured fields: Search searched %v, SearchPage %v, want %v", repo.search, repo.page, want)
	}

	svc, repo = searchFieldsService()
	if _, _, err := svc.SearchPage(ctx, "inactive", 10, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{Query: "inactive"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CountAdvanced(ctx, plugincaps.QueryPageParams{Query: "inactive"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"name", "title", "code", "id"}
	if !slices.Equal(repo.page, want) || !slices.Equal(repo.query.SearchFields, want) || !slices.Equal(repo.count.SearchFields, want) {
		t.Fatalf("default fields: SearchPage searched %v, QueryPage %v, CountAdvanced %v, want %v",
			repo.page, repo.query.SearchFields, repo.count.SearchFields, want)
	}
	if !slices.Equal(entitystore.DefaultSearchFields, []string{"name", "title", "code", "status", "id"}) {
		t.Fatalf("the shared default fields were changed in place: %v", entitystore.DefaultSearchFields)
	}

	if _, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{Query: "noor", SearchFields: []string{"full_name", "email"}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(repo.query.SearchFields, []string{"full_name"}) {
		t.Fatalf("named fields: QueryPage searched %v, want full_name", repo.query.SearchFields)
	}
	// Without a search text the fields are not used and stay as sent.
	if _, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{SearchFields: []string{"email"}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(repo.query.SearchFields, []string{"email"}) {
		t.Fatalf("a page without a search text had its fields changed to %v", repo.query.SearchFields)
	}
}

// With every field hidden the list must not reach the repository empty: it
// would search its own default fields instead.
func TestSearchFields_NothingReadableSearchesIDAlone(t *testing.T) {
	withRoleFieldPermissions(t, `{"customer":{"email":false,"phone":false,"name":false,"title":false,"code":false,"status":false,"id":false}}`)
	ctx := roleContext("cashier")
	idOnly := []string{"id"}

	svc, repo := searchFieldsService("email", "phone")
	if _, err := svc.Search(ctx, "noor@example.test", 10); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SearchPage(ctx, "noor@example.test", 10, 0); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(repo.search, idOnly) || !slices.Equal(repo.page, idOnly) {
		t.Fatalf("configured fields all hidden: Search searched %v, SearchPage %v, want id alone", repo.search, repo.page)
	}
	if _, _, err := svc.SearchPage(WithSearchFields(ctx, []string{"email"}), "noor@example.test", 10, 0); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(repo.page, idOnly) {
		t.Fatalf("named fields all hidden: SearchPage searched %v, want id alone", repo.page)
	}

	svc, repo = searchFieldsService()
	if _, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{Query: "inactive"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CountAdvanced(ctx, plugincaps.QueryPageParams{Query: "inactive", SearchFields: []string{"phone"}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(repo.query.SearchFields, idOnly) || !slices.Equal(repo.count.SearchFields, idOnly) {
		t.Fatalf("default fields all hidden: QueryPage searched %v, CountAdvanced %v, want id alone", repo.query.SearchFields, repo.count.SearchFields)
	}
}
