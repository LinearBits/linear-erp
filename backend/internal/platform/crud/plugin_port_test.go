package crud

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// unscopedSearchRepo is a repository whose search takes no filters. It counts
// the searches it ran.
type unscopedSearchRepo struct {
	testutil.StubEntityRepository
	unscoped int
}

func (r *unscopedSearchRepo) Search(context.Context, string, string, []string, int32) ([]map[string]any, error) {
	r.unscoped++
	return nil, nil
}

func (r *unscopedSearchRepo) SearchPage(context.Context, string, string, []string, int32, int32) ([]map[string]any, int64, error) {
	r.unscoped++
	return nil, 0, nil
}

// scopedSearchRepo also searches inside filters, as the Postgres repository
// does, and records the filters it was handed.
type scopedSearchRepo struct {
	unscopedSearchRepo
	search, page map[string]any
}

func (r *scopedSearchRepo) SearchFiltered(_ context.Context, _, _ string, _ []string, filters map[string]any, _ int32) ([]map[string]any, error) {
	r.search = filters
	return nil, nil
}

func (r *scopedSearchRepo) SearchPageFiltered(_ context.Context, _, _ string, _ []string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	r.page = filters
	return nil, 0, nil
}

// searchAsOwnScopeRole runs both searches of a service over the CRUD port of
// repo, as a role that sees its own records only.
func searchAsOwnScopeRole(t *testing.T, repo entitystore.EntityRepository) {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "sales_rep"})
	svc := NewCRUDService(EntityConfig{EntityName: "SalesOrder", Module: "test"}, NewCRUDPort(repo), nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	if _, err := svc.Search(ctx, "so", 10); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SearchPage(ctx, "so", 10, 0); err != nil {
		t.Fatal(err)
	}
}

// The service holds the CRUD port, not the repository, so a repository method
// the port does not forward is one the service never finds. The scoped search
// was such a method: a role that sees its own records only searched everyone's
// rows, and the handler dropped the others from a page already cut.
func TestCRUDPort_SearchReachesTheRepositoryInsideTheCallersDataScope(t *testing.T) {
	repo := &scopedSearchRepo{}
	searchAsOwnScopeRole(t, repo)
	own := map[string]any{"created_by": "u1"}
	if !reflect.DeepEqual(repo.search, own) || !reflect.DeepEqual(repo.page, own) || repo.unscoped != 0 {
		t.Fatalf("an own-scope search reached the repository with filters %v (Search) and %v (SearchPage) and ran %d unscoped search(es), want %v both times and none unscoped",
			repo.search, repo.page, repo.unscoped, own)
	}
}

// A repository that cannot search inside filters is searched as before.
func TestCRUDPort_SearchFallsBackOnARepositoryWithoutScopedSearch(t *testing.T) {
	repo := &unscopedSearchRepo{}
	searchAsOwnScopeRole(t, repo)
	if repo.unscoped != 2 {
		t.Fatalf("the repository ran %d search(es), want the 2 asked for", repo.unscoped)
	}
}
