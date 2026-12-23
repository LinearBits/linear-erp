//go:build integration

package repository

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestUserRoleAccessReadsRejectNonEffectiveAssignments(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	databaseURL := testutil.RequireIntegrationDB(t)
	admin := testutil.OpenIntegrationPool(t, ctx)

	schemaName := fmt.Sprintf("auth_effective_roles_%d", time.Now().UnixNano())
	schemaSQL := pgx.Identifier{schemaName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schemaSQL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schemaSQL+" CASCADE")
	})

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schemaName
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, `
		CREATE TABLE roles (id text PRIMARY KEY, base_role_type text, name text);
		CREATE TABLE companies (
			id text PRIMARY KEY,
			name text NOT NULL,
			tenant_id uuid NOT NULL,
			is_active boolean NOT NULL DEFAULT true,
			archived boolean NOT NULL DEFAULT false,
			deleted_at timestamptz
		);
		CREATE TABLE user_roles (
			id text PRIMARY KEY,
			auth_user_id text NOT NULL,
			tenant_id uuid,
			company_id text,
			role_id text,
			role_type text,
			base_role_type text,
			is_active boolean NOT NULL DEFAULT true,
			is_default boolean NOT NULL DEFAULT false,
			status text,
			valid_from timestamptz,
			expires_at timestamptz,
			created_at timestamptz NOT NULL DEFAULT NOW(),
			deleted_at timestamptz,
			warehouse_ids text[] NOT NULL DEFAULT '{}'
		);
		INSERT INTO companies (id, name, tenant_id)
		VALUES
			('company-1', 'Noor Shop', '11111111-1111-1111-1111-111111111111'),
			('company-2', 'Noor Warehouse', '11111111-1111-1111-1111-111111111111');
		INSERT INTO companies (id, name, tenant_id, archived)
		VALUES ('company-3', 'Noor Closed Branch', '11111111-1111-1111-1111-111111111111', true);
		INSERT INTO companies (id, name, tenant_id)
		VALUES ('company-4', 'Noor New Branch', '11111111-1111-1111-1111-111111111111');
		INSERT INTO user_roles (
			id, auth_user_id, tenant_id, company_id, role_type, is_active, status, valid_from, expires_at
		) VALUES
			('pending', 'pending-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'manager', true, 'pending', NULL, NULL),
			('rejected', 'rejected-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'manager', true, 'rejected', NULL, NULL),
			('inactive', 'inactive-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'manager', true, 'inactive', NULL, NULL),
			('revoked', 'revoked-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'manager', true, 'revoked', NULL, NULL),
			('future', 'future-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'manager', true, 'active', NOW() + INTERVAL '1 day', NULL),
			('expired', 'expired-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'manager', true, 'active', NULL, NOW() - INTERVAL '1 second'),
			('valid', 'valid-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'manager', true, 'active', NOW() - INTERVAL '1 day', NOW() + INTERVAL '1 day'),

			('mixed-c1', 'mixed-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'cashier', true, 'active', NULL, NULL),
			('mixed-c1-pending-admin', 'mixed-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'company_admin', true, 'pending', NULL, NULL),
			('mixed-c1-future-admin', 'mixed-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'company_admin', true, 'active', NOW() + INTERVAL '1 day', NULL),
			('mixed-c1-expired-admin', 'mixed-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'company_admin', true, 'active', NULL, NOW() - INTERVAL '1 second'),
			('mixed-c2-admin', 'mixed-user', '11111111-1111-1111-1111-111111111111', 'company-2', 'company_admin', true, 'active', NULL, NULL),
			('tenantwide-c1', 'tenantwide-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'cashier', true, 'active', NULL, NULL),
			('tenantwide-c2', 'tenantwide-user', '11111111-1111-1111-1111-111111111111', 'company-2', 'company_admin', true, 'active', NULL, NULL),
			('tenantwide-admin', 'tenantwide-user', '11111111-1111-1111-1111-111111111111', NULL, 'tenant_admin', true, 'active', NULL, NULL),
			('blank-c2', 'blank-user', '11111111-1111-1111-1111-111111111111', 'company-2', 'viewer', true, 'active', NULL, NULL),
			('blank-c1', 'blank-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'viewer', true, 'active', NULL, NULL),
			('closed-c3', 'closed-user', '11111111-1111-1111-1111-111111111111', 'company-3', 'manager', true, 'active', NULL, NULL),
			('moved-c3', 'moved-user', '11111111-1111-1111-1111-111111111111', 'company-3', 'company_admin', true, 'active', NULL, NULL),
			('moved-c1', 'moved-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'cashier', true, 'active', NULL, NULL);
		INSERT INTO roles (id, base_role_type, name) VALUES ('shift-lead', 'supervisor', 'Shift lead');
		INSERT INTO user_roles (id, auth_user_id, tenant_id, company_id, role_type, role_id, status, warehouse_ids, expires_at) VALUES
			('jobs-books', 'jobs-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'accountant', NULL, 'active', '{}', NULL),
			('jobs-lead', 'jobs-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'supervisor', 'shift-lead', 'active', '{w1}', NULL),
			('jobs-lapsed', 'jobs-user', '11111111-1111-1111-1111-111111111111', 'company-1', 'company_admin', NULL, 'active', '{}', NOW() - INTERVAL '1 second'),
			('jobs-c2', 'jobs-user', '11111111-1111-1111-1111-111111111111', 'company-2', 'manager', NULL, 'active', '{}', NULL),
			('jobs-other-tenant', 'jobs-user', '22222222-2222-2222-2222-222222222222', 'company-1', 'company_admin', NULL, 'active', '{}', NULL);
		UPDATE user_roles SET is_default = true WHERE id IN ('mixed-c1', 'tenantwide-admin');
	`); err != nil {
		t.Fatal(err)
	}

	repo := &postgresUserRepository{db: pool}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: "11111111-1111-1111-1111-111111111111"})
	// closed-user's only role is in an archived company: it grants nothing.
	for _, userID := range []string{"pending-user", "rejected-user", "inactive-user", "revoked-user", "future-user", "expired-user", "closed-user"} {
		t.Run(userID, func(t *testing.T) {
			assertNoEffectiveUserRoleAccess(t, scoped, repo, userID)
		})
	}

	for _, fixture := range []struct {
		userID string
		role   string
	}{
		{userID: "valid-user", role: "manager"},
	} {
		role, err := repo.GetEffectiveRoleForUser(scoped, fixture.userID)
		if err != nil {
			t.Fatal(err)
		}
		if role != fixture.role {
			t.Fatalf("user %s role=%q, want %q", fixture.userID, role, fixture.role)
		}
	}

	companyOneCtx := tenant.WithScope(ctx, tenant.Scope{
		TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "company-1",
	})
	role, err := repo.GetEffectiveRoleForUser(companyOneCtx, "mixed-user")
	if err != nil || role != "cashier" {
		t.Fatalf("mixed user company-1 role=%q error=%v, want cashier", role, err)
	}
	identity, err := repo.GetResolvedRoleIdentity(companyOneCtx, "mixed-user")
	if err != nil || identity == nil || identity.RoleType != "cashier" || identity.CompanyID != "company-1" {
		t.Fatalf("mixed user company-1 identity=%+v error=%v", identity, err)
	}
	companyTwoCtx := tenant.WithScope(ctx, tenant.Scope{
		TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "company-2",
	})
	role, err = repo.GetEffectiveRoleForUser(companyTwoCtx, "mixed-user")
	if err != nil || role != "company_admin" {
		t.Fatalf("mixed user company-2 role=%q error=%v, want company_admin", role, err)
	}
	role, err = repo.GetEffectiveRoleForUser(companyOneCtx, "tenantwide-user")
	if err != nil || role != "tenant_admin" {
		t.Fatalf("tenant-wide role=%q error=%v, want tenant_admin", role, err)
	}

	// Several roles in one company add up; the lapsed one, the one of another
	// company and the one of another workspace do not.
	jobs, err := repo.GetEffectiveRolesForUser(companyOneCtx, "jobs-user")
	if err != nil || !slices.Equal(jobs, []string{"supervisor", "accountant"}) {
		t.Fatalf("roles=%v error=%v, want supervisor and accountant", jobs, err)
	}
	identity, err = repo.GetResolvedRoleIdentity(companyOneCtx, "jobs-user")
	if err != nil || identity == nil || identity.RoleID != "shift-lead" || !slices.Equal(identity.WarehouseIDs, []string{"w1"}) ||
		len(identity.Others) != 1 || identity.Others[0].Role != "accountant" || len(identity.Others[0].WarehouseIDs) != 0 {
		t.Fatalf("identity=%+v error=%v, want the shift lead of w1 who also keeps the books", identity, err)
	}
	held, err := repo.GetRolesForCompany(companyOneCtx, "jobs-user", "company-1")
	if err != nil || len(held) != 2 || held[0].RoleName != "Shift lead" || !slices.Equal(held[0].WarehouseIDs, []string{"w1"}) || held[1].RoleType != "accountant" {
		t.Fatalf("roles for the company=%+v error=%v", held, err)
	}
	if held, err := repo.GetRolesForCompany(ctx, "jobs-user", "company-1"); err != nil || held != nil {
		t.Fatalf("roles without a workspace=%+v error=%v, want none", held, err)
	}
	jobCompanies, err := repo.GetUserCompaniesForJWT(scoped, "jobs-user")
	if err != nil || len(jobCompanies) != 2 {
		t.Fatalf("JWT companies=%+v error=%v, want each company once", jobCompanies, err)
	}
	for _, c := range jobCompanies {
		if want := map[string]string{"company-1": "supervisor", "company-2": "manager"}[c.ID]; c.Role != want {
			t.Fatalf("JWT company %s role=%q, want the strongest, %q", c.ID, c.Role, want)
		}
	}

	role, err = repo.GetEffectiveRoleForUser(scoped, "mixed-user")
	if err != nil || role != "company_admin" {
		t.Fatalf("unscoped landing role=%q error=%v, want company-2 company_admin", role, err)
	}
	identity, err = repo.GetResolvedRoleIdentity(scoped, "mixed-user")
	if err != nil || identity == nil || identity.RoleType != "company_admin" || identity.CompanyID != "company-2" {
		t.Fatalf("unscoped landing identity=%+v error=%v", identity, err)
	}
	identity, err = repo.GetResolvedRoleIdentity(scoped, "blank-user")
	if err != nil || identity == nil || identity.RoleType != "viewer" || identity.CompanyID != "company-1" {
		t.Fatalf("deterministic blank-default identity=%+v error=%v", identity, err)
	}
	identity, err = repo.GetResolvedRoleIdentity(scoped, "tenantwide-user")
	if err != nil || identity == nil || identity.RoleType != "tenant_admin" || identity.CompanyID != "company-2" {
		t.Fatalf("unscoped tenant-wide identity=%+v error=%v", identity, err)
	}

	// A company_admin of an archived branch who is a cashier elsewhere lands
	// where the role still counts, and the closed branch is not listed.
	identity, err = repo.GetResolvedRoleIdentity(scoped, "moved-user")
	if err != nil || identity == nil || identity.RoleType != "cashier" || identity.CompanyID != "company-1" {
		t.Fatalf("archived-company landing identity=%+v error=%v, want company-1 cashier", identity, err)
	}
	if ok, err := repo.UserHasActiveRoleForCompany(scoped, "moved-user", "company-3"); err != nil || ok {
		t.Fatalf("role in archived company counts=%t error=%v", ok, err)
	}
	if owner, err := repo.GetCompanyTenantID(scoped, "company-3"); err != nil || owner != "" {
		t.Fatalf("archived company resolves to tenant %q error=%v, want none", owner, err)
	}
	moved, err := repo.GetUserCompaniesForJWT(scoped, "moved-user")
	if err != nil || len(moved) != 1 || moved[0].ID != "company-1" {
		t.Fatalf("moved user JWT companies=%+v error=%v, want company-1 only", moved, err)
	}

	// A tenant-wide administrator lists every open company of the tenant,
	// with the company role where one is held, the tenant role elsewhere.
	listed, err := repo.GetUserCompaniesForJWT(scoped, "tenantwide-user")
	if err != nil || len(listed) != 3 {
		t.Fatalf("tenant-wide JWT companies=%+v error=%v, want company-1, company-2 and company-4", listed, err)
	}
	for _, c := range listed {
		if want := map[string]string{"company-1": "cashier", "company-2": "company_admin", "company-4": "tenant_admin"}[c.ID]; c.Role != want {
			t.Fatalf("tenant-wide JWT company %s role=%q, want %q", c.ID, c.Role, want)
		}
	}
}

func assertNoEffectiveUserRoleAccess(t *testing.T, ctx context.Context, repo *postgresUserRepository, userID string) {
	t.Helper()
	role, err := repo.GetEffectiveRoleForUser(ctx, userID)
	if err != nil || role != "" {
		t.Fatalf("effective role=%q error=%v", role, err)
	}
	identity, err := repo.GetResolvedRoleIdentity(ctx, userID)
	if err != nil || identity != nil {
		t.Fatalf("resolved identity=%+v error=%v", identity, err)
	}
	companyRole, err := repo.GetRoleForCompany(ctx, userID, "company-1")
	if err != nil || companyRole != nil {
		t.Fatalf("company role=%+v error=%v", companyRole, err)
	}
	hasCompany, err := repo.UserHasActiveRoleForCompany(ctx, userID, "company-1")
	if err != nil || hasCompany {
		t.Fatalf("has company=%t error=%v", hasCompany, err)
	}
	tenantID, err := repo.ResolveTenantForUser(ctx, userID)
	if err != nil || tenantID != "" {
		t.Fatalf("resolved tenant=%q error=%v", tenantID, err)
	}
	access, err := repo.GetCompanyAccess(ctx, userID)
	if err != nil || len(access) != 0 {
		t.Fatalf("company access=%+v error=%v", access, err)
	}
	companies, err := repo.GetUserCompaniesForJWT(ctx, userID)
	if err != nil || len(companies) != 0 {
		t.Fatalf("JWT companies=%+v error=%v", companies, err)
	}
}
