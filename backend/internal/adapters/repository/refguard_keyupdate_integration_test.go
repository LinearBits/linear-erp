//go:build integration

package repository_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A decoupled key's ON UPDATE NO ACTION: an update may not change a column
// that rows of another suite still point at (a parent's code here; a
// product's company in the catalog), and may once nothing does.
func TestUpdatesKeepDecoupledReferencesWhole(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	bypass := tenant.BypassContext(ctx)
	tenantID, companyID := uuid.NewString(), "co-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Key update tenant", "Key update company")
	cleanup := func() {
		bg := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(bg, `DELETE FROM public.suite_fk_archive WHERE table_name = 'zz_ku_child';
			DROP TABLE IF EXISTS zz_ku_child; DROP TABLE IF EXISTS zz_ku_parent`)
	}
	cleanup()
	t.Cleanup(cleanup)
	if _, err := pool.Exec(bypass, `
		CREATE TABLE zz_ku_parent (id text PRIMARY KEY, tenant_id uuid NOT NULL, company_id text NOT NULL, code text NOT NULL UNIQUE, name text);
		CREATE TABLE zz_ku_child (id text PRIMARY KEY, parent_code text NOT NULL);
		INSERT INTO public.suite_fk_archive (table_name, constraint_name, ref_table, definition) VALUES
			('zz_ku_child', 'zz_ku_child_parent_code_fkey', 'zz_ku_parent', 'FOREIGN KEY (parent_code) REFERENCES zz_ku_parent(code)')`); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	if _, err := pool.Exec(bypass, `INSERT INTO zz_ku_parent VALUES ('p1', $1, $2, 'A', 'Parent')`, tenantID, companyID); err != nil {
		t.Fatalf("parent: %v", err)
	}
	if _, err := pool.Exec(bypass, `INSERT INTO zz_ku_child VALUES ('c1', 'A')`); err != nil {
		t.Fatalf("child: %v", err)
	}

	entities := entityregistry.NewRegistry()
	original := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(original) })
	entities.Register(entityregistry.EntityDefinition{Name: "ZzKuParent", TableName: "zz_ku_parent"})
	refguard.Default().Bind(pool)
	t.Cleanup(func() { refguard.Default().Bind(nil) })

	repo := entityrepo.NewPostgresEntityRepository(pool)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u1"})
	code := func() string {
		t.Helper()
		var c string
		if err := pool.QueryRow(bypass, `SELECT code FROM zz_ku_parent WHERE id = 'p1'`).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}

	if _, err := repo.Update(scoped, "ZzKuParent", "p1", map[string]any{"code": "B"}); err == nil || code() != "A" {
		t.Fatalf("a referenced code changed under its child (err %v, code %s)", err, code())
	}
	if _, err := repo.Update(scoped, "ZzKuParent", "p1", map[string]any{"name": "Renamed"}); err != nil {
		t.Fatalf("an update leaving the referenced code alone: %v", err)
	}
	if _, err := pool.Exec(bypass, `DELETE FROM zz_ku_child`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(scoped, "ZzKuParent", "p1", map[string]any{"code": "B"}); err != nil || code() != "B" {
		t.Fatalf("an unreferenced code change: %v (code %s)", err, code())
	}
}
