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
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRoleAssignmentDirectoryPaginatesGroupsWithinScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	databaseURL := testutil.RequireIntegrationDB(t)
	admin := testutil.OpenIntegrationPool(t, ctx)
	schema := fmt.Sprintf("role_assignment_directory_%d", time.Now().UnixNano())
	schemaSQL := pgx.Identifier{schema}.Sanitize()
	_, err := admin.Exec(ctx, "CREATE SCHEMA "+schemaSQL)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.Exec(context.Background(), "DROP SCHEMA "+schemaSQL+" CASCADE")
		require.NoError(t, err)
	})

	config, err := pgxpool.ParseConfig(databaseURL)
	require.NoError(t, err)
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	defer pool.Close()

	_, err = pool.Exec(ctx, `
		CREATE TABLE workspace_members (
			id text PRIMARY KEY, tenant_id uuid, full_name text, email text, deleted_at timestamptz
		);
		CREATE TABLE roles (
			id text PRIMARY KEY, tenant_id uuid, company_id text, name text, deleted_at timestamptz
		);
		CREATE TABLE companies (
			id text PRIMARY KEY, tenant_id uuid, name text, deleted_at timestamptz, archived boolean DEFAULT false
		);
		CREATE TABLE user_roles (
			id text PRIMARY KEY, tenant_id uuid, company_id text, role_id text, role_type text,
			member_id text, status text, is_active boolean DEFAULT true, is_default boolean DEFAULT false,
			created_at timestamptz DEFAULT NOW(), deleted_at timestamptz, approval_note text,
			valid_from timestamptz, expires_at timestamptz, warehouse_ids text[] NOT NULL DEFAULT '{}'
		);
		INSERT INTO workspace_members VALUES
			('early-user', '11111111-1111-1111-1111-111111111111', 'Dina Jones', 'hidden%dina@example.invalid', NULL),
			('another-tenant-user', '22222222-2222-2222-2222-222222222222', 'Other Tenant', NULL, NULL);
		INSERT INTO roles VALUES
			('custom', '11111111-1111-1111-1111-111111111111', 'company-1', 'Shift Lead', NULL);
		INSERT INTO companies (id, tenant_id, name) VALUES
			('company-1', '11111111-1111-1111-1111-111111111111', 'Noor Shop'),
			('company-2', '11111111-1111-1111-1111-111111111111', 'Branch Two');
		INSERT INTO user_roles (id, tenant_id, company_id, member_id, role_type, status, created_at)
		SELECT 'recent-' || n::text, '11111111-1111-1111-1111-111111111111', 'company-1',
			'recent-user-' || n::text, 'manager', 'active', NOW() - n * interval '1 second'
		FROM generate_series(1, 1005) n;
		INSERT INTO user_roles (
			id, tenant_id, company_id, member_id, role_type, role_id, status,
			is_active, is_default, created_at, expires_at
		) VALUES
			('early-a', '11111111-1111-1111-1111-111111111111', 'company-1', 'early-user', 'inventory_manager', 'custom', '', true, false, NOW() - interval '5 days', NULL),
			('early-b', '11111111-1111-1111-1111-111111111111', 'company-1', 'early-user', 'inventory_manager', 'custom', 'active', true, true, NOW() - interval '6 days', NULL),
			('early-expired', '11111111-1111-1111-1111-111111111111', 'company-1', 'early-user', 'viewer', NULL, 'active', true, false, NOW() - interval '7 days', NOW() - interval '1 day'),
			('early-pending', '11111111-1111-1111-1111-111111111111', 'company-1', 'early-user', 'viewer', NULL, 'pending', false, false, NOW() - interval '8 days', NULL),
			('branch-pending', '11111111-1111-1111-1111-111111111111', 'company-2', 'early-user', 'viewer', NULL, 'pending', false, false, NOW(), NULL),
			('tenant-wide', '11111111-1111-1111-1111-111111111111', NULL, 'early-user', 'tenant_admin', NULL, 'active', true, false, NOW(), NULL),
			('other-tenant', '22222222-2222-2222-2222-222222222222', 'company-1', 'another-tenant-user', 'viewer', NULL, 'active', true, false, NOW(), NULL);
	`)
	require.NoError(t, err)

	repo := NewRoleAssignmentDirectory(pool)
	filter := RoleAssignmentDirectoryFilter{
		TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "company-1",
		Status: "all", Pagination: pagination.Resolve(1, 25),
		AssignmentFields: []string{"id", "member_id", "tenant_id", "company_id", "role_type", "role_id", "status", "is_active", "valid_from", "expires_at"},
		UserFields:       []string{"full_name", "email"},
		RoleFields:       []string{"name"},
		CompanyFields:    []string{"name"},
	}
	list := func(filter RoleAssignmentDirectoryFilter) types.RoleAssignmentDirectoryResponse {
		t.Helper()
		result, err := repo.List(ctx, filter)
		require.NoError(t, err)
		return result
	}

	first := list(filter)
	require.EqualValues(t, 1008, first.Total)
	require.EqualValues(t, 1009, first.SourceRecords)
	require.EqualValues(t, 1006, first.Active)
	require.EqualValues(t, 1, first.Pending)
	require.EqualValues(t, 1008, first.Matched)
	require.Len(t, first.Items, 25)
	require.Equal(t, "recent-1", first.Items[0].Assignment.ID)

	filter.Pagination = pagination.Resolve(999, 25)
	last := list(filter)
	require.EqualValues(t, 41, last.Page)
	require.Len(t, last.Items, 8)
	require.Equal(t, "early-b", last.Items[5].Assignment.ID)
	require.Equal(t, []string{"early-a", "early-b"}, last.Items[5].AssignmentIDs)

	filter.Search = "shift lead"
	filter.Status = "active"
	match := list(filter)
	require.EqualValues(t, 1, match.Page)
	require.EqualValues(t, 1, match.Matched)
	require.Len(t, match.Items, 1)
	require.Equal(t, "Dina Jones", match.Items[0].DisplayName)
	require.Equal(t, "Noor Shop", match.Items[0].CompanyName)
	require.Equal(t, []string{"early-a", "early-b"}, match.Items[0].AssignmentIDs)

	filter.Search = "dina"
	filter.Status = "inactive"
	history := list(filter)
	require.Len(t, history.Items, 1)
	require.False(t, history.Items[0].Effective)
	require.Equal(t, "early-expired", history.Items[0].Assignment.ID)

	filter.Search = "%dina"
	filter.Status = "all"
	require.Len(t, list(filter).Items, 3)
	filter.UserFields = []string{"full_name"}
	hidden := list(filter)
	require.Empty(t, hidden.Items)
	require.EqualValues(t, 1008, hidden.Total)

	filter.Search = "branch two"
	require.Empty(t, list(filter).Items)
	filter.CompanyID = ""
	require.EqualValues(t, 1, list(filter).Matched)
	filter.Search = "other tenant"
	require.Empty(t, list(filter).Items)

	filter.Search = "Dina Jones"
	filter.AssignmentFields = []string{"member_id", "role_type"}
	mask := list(filter)
	require.NotEmpty(t, mask.Items)
	for _, item := range mask.Items {
		require.Empty(t, item.Assignment.ID)
		require.Empty(t, item.AssignmentIDs)
		require.Nil(t, item.Assignment.CompanyID)
		require.Empty(t, item.CompanyName)
	}
}
