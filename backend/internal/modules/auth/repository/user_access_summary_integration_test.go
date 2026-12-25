//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestUserAccessSummaryEffectiveAssignmentsAndScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	dsn := testutil.RequireIntegrationDB(t)
	admin := testutil.OpenIntegrationPool(t, ctx)
	schema := fmt.Sprintf("user_access_summary_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	_, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE")
		require.NoError(t, err)
	})

	config, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	defer pool.Close()

	_, err = pool.Exec(ctx, `
		CREATE TABLE workspace_members (id text PRIMARY KEY, tenant_id uuid, deleted_at timestamptz);
		CREATE TABLE roles (
			id text PRIMARY KEY, tenant_id uuid, company_id text, name text,
			deleted_at timestamptz, archived boolean DEFAULT false, is_system_role boolean DEFAULT false
		);
		CREATE TABLE user_roles (
			member_id text, tenant_id uuid, company_id text, role_id text,
			role_type text, role_name text, status text, is_active boolean,
			valid_from timestamptz, expires_at timestamptz, deleted_at timestamptz,
			warehouse_ids text[] NOT NULL DEFAULT '{}'
		);
		INSERT INTO workspace_members (id, tenant_id) VALUES
			('target', '11111111-1111-1111-1111-111111111111'),
			('branch-only', '11111111-1111-1111-1111-111111111111'),
			('another-tenant', '22222222-2222-2222-2222-222222222222');
		INSERT INTO workspace_members (id, tenant_id)
		SELECT 'bystander-' || n, '11111111-1111-1111-1111-111111111111' FROM generate_series(1, 1005) n;
		INSERT INTO user_roles (member_id, tenant_id, company_id, role_type, status, is_active)
		SELECT 'bystander-' || n, '11111111-1111-1111-1111-111111111111', 'c1', 'viewer', 'active', true
		FROM generate_series(1, 1005) n;
		INSERT INTO roles (id, tenant_id, company_id, name) VALUES
			('lead', '11111111-1111-1111-1111-111111111111', 'c1', 'Shift lead'),
			('wrong-company', '11111111-1111-1111-1111-111111111111', 'c2', 'Hidden role name'),
			('other-tenant-role', '22222222-2222-2222-2222-222222222222', 'c1', 'Other tenant role');
		INSERT INTO user_roles (
			member_id, tenant_id, company_id, role_id, role_type, role_name, status, is_active,
			valid_from, expires_at, deleted_at
		) VALUES
			('target', '11111111-1111-1111-1111-111111111111', 'c1', 'lead', 'manager', NULL, 'active', true, NULL, NULL, NULL),
			('target', '11111111-1111-1111-1111-111111111111', 'c1', 'wrong-company', 'cashier', NULL, 'active', true, NULL, NULL, NULL),
			('target', '11111111-1111-1111-1111-111111111111', 'c1', 'other-tenant-role', 'salesperson', NULL, 'active', true, NULL, NULL, NULL),
			('target', '11111111-1111-1111-1111-111111111111', NULL, NULL, 'employee', NULL, NULL, true, NULL, NULL, NULL),
			('target', '11111111-1111-1111-1111-111111111111', 'c2', NULL, 'supervisor', NULL, 'active', true, NULL, NULL, NULL),
			('target', '11111111-1111-1111-1111-111111111111', 'c1', NULL, 'expired', NULL, 'active', true, NULL, NOW() - interval '1 second', NULL),
			('target', '11111111-1111-1111-1111-111111111111', 'c1', NULL, 'scheduled', NULL, 'active', true, NOW() + interval '1 day', NULL, NULL),
			('target', '11111111-1111-1111-1111-111111111111', 'c1', NULL, 'revoked', NULL, 'revoked', false, NULL, NULL, NULL),
			('target', '11111111-1111-1111-1111-111111111111', 'c1', NULL, 'deleted', NULL, 'active', true, NULL, NULL, NOW()),
			('branch-only', '11111111-1111-1111-1111-111111111111', 'c2', NULL, 'viewer', NULL, 'active', true, NULL, NULL, NULL),
			('another-tenant', '22222222-2222-2222-2222-222222222222', 'c1', NULL, 'tenant_admin', NULL, 'active', true, NULL, NULL, NULL);
	`)
	require.NoError(t, err)

	repo := NewUserAccessSummary(pool)
	filter := UserAccessSummaryFilter{
		TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "c1",
		UserIDs:          []string{"target", "branch-only", "another-tenant"},
		AssignmentFields: []string{"company_id", "role_type", "role_id", "role_name"},
		RoleFields:       []string{"name"},
	}
	list := func(filter UserAccessSummaryFilter) []types.UserAccessSummary {
		t.Helper()
		items, err := repo.List(ctx, filter)
		require.NoError(t, err)
		return items
	}
	wantRoles := []types.UserAccessRole{{Type: "manager", Name: "Shift lead"}, {Type: "employee"}, {Type: "cashier"}, {Type: "salesperson"}}
	items := list(filter)
	require.Len(t, items, 1)
	require.Equal(t, "target", items[0].UserID)
	require.ElementsMatch(t, wantRoles, items[0].Roles)
	require.NotNil(t, items[0].CompanyCount)
	require.Equal(t, 1, *items[0].CompanyCount)
	require.NotNil(t, items[0].TenantWide)
	require.True(t, *items[0].TenantWide)

	filter.AllCompanies = true
	items = list(filter)
	require.Len(t, items, 2)
	require.Equal(t, "branch-only", items[0].UserID)
	require.Empty(t, items[0].Roles)
	require.ElementsMatch(t, wantRoles, items[1].Roles)
	require.Equal(t, 2, *items[1].CompanyCount)

	filter.AssignmentFields = []string{"role_type"}
	items = list(filter)
	require.Nil(t, items[1].CompanyCount)
	require.Nil(t, items[1].TenantWide)
	require.Contains(t, items[1].Roles, types.UserAccessRole{Type: "manager"})
	require.NotContains(t, items[1].Roles, types.UserAccessRole{Type: "manager", Name: "Shift lead"})
}
