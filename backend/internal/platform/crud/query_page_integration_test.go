//go:build integration

package crud_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A page of the entity API never carries a stored secret: not in its rows,
// not in the rows of a grouped page, not as a group key, and not through what
// a search or a rule on the secret column matches.
func TestQueryPageKeepsSecretsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	originalRegistry := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalRegistry) })
	registry.Register(entityregistry.EntityDefinition{Name: "Employee", TableName: "employees"})
	entitypolicy.Register("Employee", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	first, second := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Query page audit", "Query page audit")
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "admin"})
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM employees WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tax_zones WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	for id, hash := range map[string]string{first: "hash-of-first", second: "hash-of-second"} {
		_, err := pool.Exec(ctx,
			`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, pos_pin_hash) VALUES ($1, $2, $3, 'Pat', 'active', $4)`,
			id, tenantID, companyID, hash)
		require.NoError(t, err)
	}
	svc := crud.NewCRUDService(crud.EntityConfig{EntityName: "Employee"},
		crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), nil, nil, outbox.NewPostgresOutbox(pool), postgres.NewTxManager(pool))
	fields := func() map[string]any {
		return map[string]any{"__fields": []string{"id", "employment_status", "pos_pin_hash"}}
	}

	grouped, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{
		Filters: fields(), GroupBy: "employment_status", IncludeGroupItems: true, Limit: 50,
	})
	require.NoError(t, err)
	require.Len(t, grouped.Groups["active"], 2)
	for _, row := range append(append([]map[string]any{}, grouped.Items...), grouped.Groups["active"]...) {
		require.NotContains(t, row, "pos_pin_hash")
		require.Equal(t, "active", row["employment_status"])
	}

	_, err = svc.QueryPage(ctx, plugincaps.QueryPageParams{Filters: fields(), GroupBy: "pos_pin_hash", Limit: 50})
	require.True(t, apperr.IsBadRequest(err), "a secret column is not a group key, got %v", err)

	// A search on the secret column is left out: both employees come back
	// whatever the needle. A rule on it is refused (a skipped rule returned the
	// whole list as if it were the filtered one).
	searched, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{
		Filters: fields(), Query: "hash-of-first", SearchFields: []string{"pos_pin_hash"}, Limit: 50, IncludeTotal: true,
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, *searched.Total)
	_, err = svc.QueryPage(ctx, plugincaps.QueryPageParams{
		Filters: fields(), Limit: 50, IncludeTotal: true,
		AdvancedQuery: map[string]any{"custom_rules": []any{
			map[string]any{"field": "pos_pin_hash", "operator": "starts_with", "value": "hash-of-first"},
		}},
	})
	require.True(t, apperr.IsBadRequest(err), "a rule on a secret column is refused, got %v", err)

	// A rule on an ordinary column still filters.
	named, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{
		Filters: fields(), Limit: 50, IncludeTotal: true,
		AdvancedQuery: map[string]any{"custom_rules": []any{
			map[string]any{"field": "id", "operator": "equals", "value": first},
		}},
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, *named.Total)

	// A malformed JSON path filter is the client's mistake, not a server error.
	_, _, err = svc.List(ctx, map[string]any{"skills->>'x": "y"}, 10, 0)
	require.True(t, apperr.IsBadRequest(err), "got %v", err)
}

// A facet or an "in" rule filters a column of any type: the values arrive as
// text and the column they are compared with types them. A value the column
// cannot hold is the client's mistake.
func TestQueryPageFacetsOnTypedColumnsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	originalRegistry := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalRegistry) })
	registry.Register(entityregistry.EntityDefinition{Name: "Employee", TableName: "employees"})
	entitypolicy.Register("Employee", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Facet audit", "Facet audit")
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "admin"})
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM employees WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tax_zones WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	hourly, salaried := uuid.NewString(), uuid.NewString()
	_, err := pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, hourly_rate, hire_date, archived)
		VALUES ($1, $3, $4, 'Pat', 'active', 10.00, '2026-01-05', false), ($2, $3, $4, 'Sam', 'on_leave', 25.50, '2026-02-01', true)`,
		hourly, salaried, tenantID, companyID)
	require.NoError(t, err)
	svc := crud.NewCRUDService(crud.EntityConfig{EntityName: "Employee"},
		crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), nil, nil, outbox.NewPostgresOutbox(pool), postgres.NewTxManager(pool))
	page := func(query map[string]any) ([]string, error) {
		res, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{
			Filters: map[string]any{"include_archived": true, "__fields": []string{"id"}}, Limit: 50, AdvancedQuery: query,
		})
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(res.Items))
		for _, row := range res.Items {
			ids = append(ids, row["id"].(string))
		}
		return ids, nil
	}
	for name, c := range map[string]struct {
		query map[string]any
		want  []string
	}{
		"numeric":  {map[string]any{"facets": map[string]any{"hourly_rate": []any{"10"}}}, []string{hourly}},
		"date":     {map[string]any{"facets": map[string]any{"hire_date": []any{"2026-02-01"}}}, []string{salaried}},
		"boolean":  {map[string]any{"facets": map[string]any{"archived": []any{true}}}, []string{salaried}},
		"flag 0":   {map[string]any{"facets": map[string]any{"archived": []any{"0"}}}, []string{hourly}},
		"text":     {map[string]any{"facets": map[string]any{"employment_status": []any{"active", "on_leave"}}}, []string{hourly, salaried}},
		"rule in":  {map[string]any{"custom_rules": []any{map[string]any{"field": "hourly_rate", "operator": "in", "value": []any{25.5}}}}, []string{salaried}},
		"rule out": {map[string]any{"custom_rules": []any{map[string]any{"field": "hourly_rate", "operator": "not_in", "value": []any{"25.50"}}}}, []string{hourly}},
	} {
		got, err := page(c.query)
		require.NoError(t, err, name)
		require.ElementsMatch(t, c.want, got, name)
	}
	// The response layer maps the database's refusal (invalid input) to a 400.
	_, err = page(map[string]any{"facets": map[string]any{"hourly_rate": []any{"ten"}}})
	refused := apperr.NormalizeDBError(err)
	require.NotNil(t, refused, "got %v", err)
	require.Equal(t, http.StatusBadRequest, refused.Status, "a value the column cannot hold is a bad request, got %v", err)
}

// Archive runs AfterLifecycle in the transaction of the write: a hook that
// refuses leaves the row as it was.
func TestAfterLifecycleRefusalRollsBackIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	originalRegistry := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalRegistry) })
	registry.Register(entityregistry.EntityDefinition{Name: "Product", TableName: "products"})
	entitypolicy.Register("Product", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})

	tenantID, companyID, productID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Lifecycle hook audit", "Lifecycle hook audit")
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "admin"})
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM event_outbox WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM products WHERE id = $1`, productID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tax_zones WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	_, err := pool.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Kept')`, productID, tenantID, companyID)
	require.NoError(t, err)

	refuse := true
	var sawArchived bool
	svc := crud.NewCRUDService(crud.EntityConfig{
		EntityName: "Product",
		AfterLifecycle: func(_ context.Context, id, action string, row map[string]any) error {
			sawArchived = id == productID && action == crud.LifecycleArchive && row["archived"] == true
			if refuse {
				return apperr.Conflict("still in use")
			}
			return nil
		},
	}, crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), nil, nil, outbox.NewPostgresOutbox(pool), postgres.NewTxManager(pool))

	_, err = svc.Archive(ctx, productID)
	require.True(t, apperr.IsConflict(err), "got %v", err)
	require.True(t, sawArchived, "the hook sees the row as written")
	var archived bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT archived FROM products WHERE id = $1`, productID).Scan(&archived))
	require.False(t, archived, "a refused archive is rolled back")

	refuse = false
	_, err = svc.Archive(ctx, productID)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx, `SELECT archived FROM products WHERE id = $1`, productID).Scan(&archived))
	require.True(t, archived)
}

// A revision carries its snapshots and changed fields, and rolling one back
// restores the row: both read the full revision row, which the lean list of
// the revisions table leaves out.
func TestRevisionsCarrySnapshotsAndRollBackIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	originalRegistry := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalRegistry) })
	registry.Register(entityregistry.EntityDefinition{Name: "Product", TableName: "products"})
	registry.Register(entityregistry.EntityDefinition{Name: "entityrevisions", TableName: "entity_revisions"})
	entitypolicy.Register("Product", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})
	entitypolicy.Register("entityrevisions", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})

	tenantID, companyID, productID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Revision audit", "Revision audit")
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "admin"})
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM entity_revisions WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM event_outbox WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM products WHERE id = $1`, productID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tax_zones WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	_, err := pool.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Original')`, productID, tenantID, companyID)
	require.NoError(t, err)
	svc := crud.NewCRUDService(crud.EntityConfig{EntityName: "Product", EnableRevision: true},
		crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), nil, nil, outbox.NewPostgresOutbox(pool), postgres.NewTxManager(pool))

	_, err = svc.Update(ctx, productID, map[string]any{"name": "Renamed"})
	require.NoError(t, err)
	revisions, total, err := svc.ListRevisions(ctx, map[string]any{"entity_id": productID}, 10, 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, revisions, 1)
	require.Contains(t, revisions[0].ChangedFields, "name")
	require.Contains(t, string(revisions[0].PreviousData), "Original")
	require.Contains(t, string(revisions[0].NewData), "Renamed")

	restored, err := svc.Rollback(ctx, revisions[0].ID)
	require.NoError(t, err)
	require.Equal(t, "Original", restored["name"])
}

// The tenants table has no tenant_id and no row-level security: the repository
// holds a tenant's caller to its own row on every by-id write.
func TestTenantRowWritesStayInTheCallersTenantIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	originalRegistry := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalRegistry) })
	registry.Register(entityregistry.EntityDefinition{Name: "tenant", TableName: "tenants"})

	own, other := uuid.NewString(), uuid.NewString()
	ownCompany, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, own, ownCompany, "Own tenant", "Own company")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, other, otherCompany, "Other tenant", "Other company")
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tax_zones WHERE company_id = ANY($1)`, []string{ownCompany, otherCompany})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id = ANY($1)`, []string{ownCompany, otherCompany})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = ANY($1::uuid[])`, []string{own, other})
	})
	repo := repository.NewPostgresEntityRepository(pool)
	admin := tenant.WithScope(ctx, tenant.Scope{TenantID: own, CompanyID: ownCompany, UserID: "u1", Role: "tenant_admin"})

	_, err := repo.Update(admin, "Tenant", other, map[string]any{"name": "Taken over"})
	require.True(t, apperr.IsNotFound(err), "update of another tenant's row, got %v", err)
	_, err = repo.Archive(admin, "Tenant", other, "")
	require.True(t, apperr.IsNotFound(err), "archive of another tenant's row, got %v", err)
	var name string
	var archived bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT name, archived FROM tenants WHERE id = $1::uuid`, other).Scan(&name, &archived))
	require.Equal(t, "Other tenant", name)
	require.False(t, archived)

	updated, err := repo.Update(admin, "Tenant", own, map[string]any{"name": "Renamed"})
	require.NoError(t, err)
	require.Equal(t, "Renamed", updated["name"])

	operator := tenant.WithScope(ctx, tenant.Scope{TenantID: own, UserID: "op", Role: "platform_admin"})
	_, err = repo.Update(operator, "Tenant", other, map[string]any{"name": "Renamed by the operator"})
	require.NoError(t, err)
}

// A global entity's platform-seeded rows (tenant_id IS NULL) are read by every
// tenant and written by none, whatever the database role enforces: here a
// caller with a tenant and no company in scope (an onboarding setup_admin),
// whom neither the company predicate nor the company-scope check stops.
func TestPlatformSeededRowsAreNotWritableByATenantIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	originalRegistry := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalRegistry) })
	registry.Register(entityregistry.EntityDefinition{Name: "Currency", TableName: "currencies"})
	entitypolicy.Register("Currency", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Global: true})

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	seeded, own := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Global rows audit", "Global rows audit")
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM currencies WHERE id = ANY($1)`, []string{seeded, own})
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tax_zones WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	_, err := pool.Exec(ctx, `INSERT INTO currencies (id, code, name) VALUES ($1, $2, 'Platform currency')`, seeded, "P"+seeded[:6])
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO currencies (id, tenant_id, company_id, code, name) VALUES ($1, $2, $3, 'OWN', 'Own currency')`, own, tenantID, companyID)
	require.NoError(t, err)
	repo := repository.NewPostgresEntityRepository(pool)

	for _, scope := range []tenant.Scope{
		{TenantID: tenantID, UserID: "u1", Role: "setup_admin"},
		{TenantID: tenantID, CompanyID: companyID, UserID: "u1", Role: "tenant_admin"},
	} {
		caller := tenant.WithScope(ctx, scope)
		row, err := repo.Get(caller, "Currency", seeded)
		require.NoError(t, err, "the seeded row is readable")
		require.Equal(t, "Platform currency", row["name"])

		_, err = repo.Update(caller, "Currency", seeded, map[string]any{"name": "Changed by a tenant"})
		require.True(t, apperr.IsNotFound(err), "update as %s, got %v", scope.Role, err)
		deleted, err := repo.Delete(caller, "Currency", seeded)
		require.NoError(t, err)
		require.False(t, deleted, "delete as %s", scope.Role)
	}
	var name string
	require.NoError(t, pool.QueryRow(ctx, `SELECT name FROM currencies WHERE id = $1`, seeded).Scan(&name))
	require.Equal(t, "Platform currency", name)

	admin := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u1", Role: "tenant_admin"})
	updated, err := repo.Update(admin, "Currency", own, map[string]any{"name": "Renamed"})
	require.NoError(t, err)
	require.Equal(t, "Renamed", updated["name"])
}
