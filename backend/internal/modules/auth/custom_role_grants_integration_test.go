//go:build integration

package auth

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// TestCustomRoleGrantsAgainstPostgres runs the custom-role functions over the
// real entity repository, as the RLS-bound database role the server uses:
// grants are stored, read back, replaced and removed with the role. The mock
// repository of the unit tests accepts any entity name and any column.
func TestCustomRoleGrantsAgainstPostgres(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	fx := seedRoleGrantFixtures(ctx, t, admin)

	entitywire.ManifestEntities([]pluginkit.Manifest{authManifest})
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	entityRepo := repository.NewPostgresEntityRepository(pool)
	userRepo := authrepo.NewUserRepository(pool)
	deps := testDeps(crud.NewCRUDPort(entityRepo), userRepo, nil)
	deps.DB, deps.ReadPool, deps.TxMgr = pool, pool, postgres.NewTxManager(pool)
	roles := NewServices(deps, userRepo).RBAC

	adminA := tenant.WithScope(ctx, tenant.Scope{
		TenantID: fx.tenantA, CompanyID: fx.companyA, UserID: "role-grants-admin-a", Role: "tenant_admin",
	})
	adminB := tenant.WithScope(ctx, tenant.Scope{
		TenantID: fx.tenantB, CompanyID: fx.companyB, UserID: "role-grants-admin-b", Role: "tenant_admin",
	})

	created, err := roles.CreateCustomRole(adminA, types.CreateCustomRoleRequest{
		Name: "Shift lead", BaseRoleType: "cashier",
		Permissions: []types.CustomRolePermissionEntry{
			{Resource: "product", Action: "view", Granted: true},
			{Resource: "sale", Action: "void", Granted: false},
		},
	})
	if err != nil {
		t.Fatalf("create custom role with grants: %v", err)
	}
	roleID := created.RoleID
	wantGrants(t, adminA, roles.GetCustomRolePermissions, roleID, "product:view:true", "sale:void:false")
	if got := storedGrantTenants(ctx, t, admin, roleID); len(got) != 1 || got[0] != fx.tenantA {
		t.Fatalf("stored grants belong to tenants %v, want only %s", got, fx.tenantA)
	}

	if _, err := roles.UpdateCustomRolePermissions(adminA, types.UpdateCustomRolePermissionsRequest{
		RoleID: roleID,
		Permissions: []types.CustomRolePermissionEntry{
			{Resource: "customer", Action: "view", Granted: true},
			{Resource: "product", Action: "view", Granted: false},
		},
	}); err != nil {
		t.Fatalf("replace grants: %v", err)
	}
	wantGrants(t, adminA, roles.GetCustomRolePermissions, roleID, "customer:view:true", "product:view:false")

	if _, err := roles.GetCustomRolePermissions(adminB, roleID); !apperr.IsNotFound(err) {
		t.Fatalf("tenant B read of tenant A's custom role = %v, want not found", err)
	}

	// Declaring the entity also serves it on the generic entity API, read-only.
	// A tenant reads its own grants there, whatever tenant the filter names,
	// and no platform (tenant-less) grant: by the repository's own predicate
	// ("bypass", a connection row-level security does not bind) as well as
	// under row-level security.
	authz := authztest.RealAuthorizationPort()
	if err := entityaccess.Authorize(adminA, authz, "RolePermission", plugincaps.ActionView); err != nil {
		t.Fatalf("tenant admin view of role grants: %v", err)
	}
	if err := entityaccess.Authorize(adminA, authz, "RolePermission", plugincaps.ActionCreate); apperr.ToCode(err) != apperr.CodeMethodNotAllowed {
		t.Fatalf("generic write of a role grant = %v, want method not allowed", err)
	}
	tenantless := tenant.WithScope(ctx, tenant.Scope{UserID: "role-grants-setup", Role: "setup_admin"})
	for name, repo := range map[string]*repository.PostgresEntityRepository{
		"rls": entityRepo, "bypass": repository.NewPostgresEntityRepository(admin),
	} {
		port := crud.NewCRUDPort(repo)
		access := entityaccess.New(port, deps.TxMgr, authz,
			entityaccess.NewResolver(crud.NewServiceRegistry(), port, nil, nil, deps.Outbox, deps.TxMgr))
		own, total, err := access.List(adminA, "RolePermission", nil, 100, 0)
		if err != nil || len(own) != 2 || total != 2 {
			t.Fatalf("%s: tenant A lists %d grants (total %d, err %v), want its own 2: %v", name, len(own), total, err, own)
		}
		for _, filters := range []map[string]any{nil, {"tenant_id": fx.tenantA}, {"id": fx.platformGrantID}} {
			rows, total, err := access.List(adminB, "RolePermission", filters, 100, 0)
			if err != nil || len(rows) != 0 || total != 0 {
				t.Fatalf("%s: tenant B list %v = %v (total %d, err %v), want nothing", name, filters, rows, total, err)
			}
		}
		ownGrantID, _ := own[0]["id"].(string)
		for _, id := range []string{ownGrantID, fx.platformGrantID} {
			if row, err := access.Get(adminB, "RolePermission", id); !apperr.IsNotFound(err) {
				t.Fatalf("%s: tenant B get grant %s = %v, %v; want not found", name, id, row, err)
			}
		}
		if row, err := access.Get(adminA, "RolePermission", fx.platformGrantID); !apperr.IsNotFound(err) {
			t.Fatalf("%s: tenant A get of a platform grant = %v, %v; want not found", name, row, err)
		}
		if rows, _, err := access.List(tenantless, "RolePermission", nil, 100, 0); err == nil {
			t.Fatalf("%s: a caller without a tenant listed %d role grants", name, len(rows))
		}
	}

	if err := roles.DeleteCustomRole(adminA, roleID); err != nil {
		t.Fatalf("delete custom role: %v", err)
	}
	if got := storedGrantTenants(ctx, t, admin, roleID); len(got) != 0 {
		t.Fatalf("grants left after delete: %v", got)
	}
	var archived bool
	if err := admin.QueryRow(ctx, `SELECT archived FROM roles WHERE id = $1`, roleID).Scan(&archived); err != nil || !archived {
		t.Fatalf("deleted role archived = %v (err %v), want archived", archived, err)
	}
	if _, err := roles.GetCustomRolePermissions(adminA, roleID); !apperr.IsNotFound(err) {
		t.Fatalf("read of a deleted custom role = %v, want not found", err)
	}
}

type roleGrantFixtures struct {
	tenantA, companyA, tenantB, companyB string
	platformGrantID                      string
}

// seedRoleGrantFixtures inserts two tenants with a company each and one
// platform role carrying a tenant-less grant, and removes them with the test.
func seedRoleGrantFixtures(ctx context.Context, t *testing.T, admin *pgxpool.Pool) roleGrantFixtures {
	t.Helper()
	fx := roleGrantFixtures{
		tenantA: uuid.NewString(), companyA: uuid.NewString(),
		tenantB: uuid.NewString(), companyB: uuid.NewString(),
		platformGrantID: uuid.NewString(),
	}
	platformRoleID := uuid.NewString()
	t.Cleanup(func() {
		bg := context.Background()
		tenants := []string{fx.tenantA, fx.tenantB}
		_, _ = admin.Exec(bg, `DELETE FROM role_permissions WHERE tenant_id::text = ANY($1) OR role_id = $2`, tenants, platformRoleID)
		_, _ = admin.Exec(bg, `DELETE FROM roles WHERE tenant_id::text = ANY($1) OR id = $2`, tenants, platformRoleID)
		_, _ = admin.Exec(bg, `DELETE FROM companies WHERE tenant_id::text = ANY($1)`, tenants)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id::text = ANY($1)`, tenants)
	})
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO tenants (id, name) VALUES ($1, 'role grants A'), ($2, 'role grants B')`, []any{fx.tenantA, fx.tenantB}},
		{`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'role grants A', 'USD'), ($3, $4, 'role grants B', 'USD')`,
			[]any{fx.companyA, fx.tenantA, fx.companyB, fx.tenantB}},
		{`INSERT INTO roles (id, name, base_role_type, is_system_role) VALUES ($1, 'role grants platform role', 'cashier', true)`,
			[]any{platformRoleID}},
		{`INSERT INTO role_permissions (id, role_id, resource, action) VALUES ($1, $2, 'product', 'view')`,
			[]any{fx.platformGrantID, platformRoleID}},
	} {
		if _, err := admin.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("seed role grant fixtures: %v", err)
		}
	}
	return fx
}

func wantGrants(
	t *testing.T,
	ctx context.Context,
	read func(context.Context, string) (*types.CustomRoleResponse, error),
	roleID string,
	want ...string,
) {
	t.Helper()
	res, err := read(ctx, roleID)
	if err != nil {
		t.Fatalf("read grants: %v", err)
	}
	got := make([]string, 0, len(res.Permissions))
	for _, p := range res.Permissions {
		granted := "false"
		if p.Granted {
			granted = "true"
		}
		got = append(got, p.Resource+":"+p.Action+":"+granted)
	}
	sort.Strings(got)
	if len(got) != len(want) {
		t.Fatalf("grants = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("grants = %v, want %v", got, want)
		}
	}
}

// storedGrantTenants returns the distinct tenants of a role's stored grants.
func storedGrantTenants(ctx context.Context, t *testing.T, admin *pgxpool.Pool, roleID string) []string {
	t.Helper()
	rows, err := admin.Query(ctx, `SELECT DISTINCT COALESCE(tenant_id::text, '') FROM role_permissions WHERE role_id = $1`, roleID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var tenantID string
		if err := rows.Scan(&tenantID); err != nil {
			t.Fatal(err)
		}
		out = append(out, tenantID)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
