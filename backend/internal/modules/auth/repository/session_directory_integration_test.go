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
	"github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSessionDirectorySearchPaginationAndPolicy(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	databaseURL := testutil.RequireIntegrationDB(t)
	admin := testutil.OpenIntegrationPool(t, ctx)
	schema := fmt.Sprintf("session_directory_%d", time.Now().UnixNano())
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
		CREATE TABLE user_sessions (
			id text PRIMARY KEY, tenant_id uuid, company_id text, user_id text, raw_payload jsonb,
			started_at timestamptz, last_activity timestamptz, is_active boolean DEFAULT true,
			status text DEFAULT 'active', deleted_at timestamptz, ip_address text, device_type text,
			browser text, os text, user_agent text, session_token text DEFAULT 'secret'
		);
		CREATE TABLE employees (
			id text PRIMARY KEY, tenant_id uuid, company_id text, user_id text, full_name text,
			email text, archived boolean DEFAULT false, deleted_at timestamptz, created_by_id text
		);
		CREATE TABLE workspace_members (
			id text PRIMARY KEY, tenant_id uuid, full_name text, email text, deleted_at timestamptz
		);
		CREATE TABLE user_roles (
			member_id text, tenant_id uuid, company_id text, is_active boolean DEFAULT true,
			status text DEFAULT 'active', deleted_at timestamptz, valid_from timestamptz, expires_at timestamptz
		);
		INSERT INTO employees (id, tenant_id, company_id, full_name, email, created_by_id) VALUES
			('staff', '11111111-1111-1111-1111-111111111111', 'acme', 'Alex Anwar', 'alex%test@example.net', 'creator');
		INSERT INTO workspace_members (id, tenant_id, full_name, email) VALUES
			('member', '11111111-1111-1111-1111-111111111111', 'Mina Karim', 'mina@example.net'),
			('outside', '11111111-1111-1111-1111-111111111111', 'Hidden account', 'outside@example.net');
		INSERT INTO user_roles (member_id, tenant_id, company_id, status) VALUES
			('member', '11111111-1111-1111-1111-111111111111', NULL, 'active'),
			('outside', '11111111-1111-1111-1111-111111111111', 'other-company', 'active'),
			('outside', '11111111-1111-1111-1111-111111111111', 'acme', 'pending');
		INSERT INTO user_sessions (id, tenant_id, company_id, last_activity)
		SELECT 'recent-' || n, '11111111-1111-1111-1111-111111111111', 'acme',
			'2026-01-20T12:00:00Z'::timestamptz - n * interval '1 minute'
		FROM generate_series(1, 120) n;
		INSERT INTO user_sessions (id, tenant_id, company_id, user_id, raw_payload, started_at, user_agent, deleted_at) VALUES
			('historical', '11111111-1111-1111-1111-111111111111', 'acme', 'staff', NULL, '2026-01-01T12:00:00Z', 'Mac OS X Edg/127.0', NULL),
			('account', '11111111-1111-1111-1111-111111111111', 'acme', NULL, '{"auth_user_id":"member"}', '2026-01-20T12:00:00Z', NULL, NULL),
			('former-member', '11111111-1111-1111-1111-111111111111', 'acme', NULL, '{"auth_user_id":"outside"}', '2026-01-20T13:00:00Z', NULL, NULL),
			('at-cutoff', '11111111-1111-1111-1111-111111111111', 'acme', NULL, NULL, '2026-01-13T12:00:00Z', NULL, NULL),
			('another-company', '11111111-1111-1111-1111-111111111111', 'other-company', NULL, NULL, '2026-01-20T12:00:00Z', NULL, NULL),
			('another-tenant', '22222222-2222-2222-2222-222222222222', 'acme', NULL, NULL, '2026-01-20T12:00:00Z', NULL, NULL),
			('deleted', '11111111-1111-1111-1111-111111111111', 'acme', NULL, NULL, '2026-01-20T12:00:00Z', NULL, NOW());
	`)
	require.NoError(t, err)

	repo := NewSessionDirectory(pool, func(context.Context) (plugincaps.HRAccountsPort, error) {
		return identity.New(pool), nil
	})
	filter := SessionDirectoryFilter{
		TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "acme",
		ActiveSince: time.Date(2026, 1, 13, 12, 0, 0, 0, time.UTC),
		Status:      types.SessionDirectoryAll, Pagination: pagination.Resolve(1, 20),
		SessionFields:  []string{"id", "raw_payload", "auth_user_id", "user_id", "started_at", "last_activity", "is_active", "status", "user_agent"},
		EmployeeFields: []string{"full_name", "email"},
		UserFields:     []string{"full_name", "email"},
	}
	list := func(filter SessionDirectoryFilter) types.SessionDirectoryResponse {
		t.Helper()
		result, err := repo.List(ctx, filter)
		require.NoError(t, err)
		return result
	}

	first := list(filter)
	require.EqualValues(t, 124, first.Total)
	require.EqualValues(t, 122, first.Active)
	require.EqualValues(t, 124, first.Matched)
	require.Len(t, first.Items, 20)
	require.Equal(t, "former-member", first.Items[0].ID)
	require.Empty(t, first.Items[0].OwnerName)
	require.Empty(t, first.Items[0].OwnerEmail)
	require.Equal(t, "Mina Karim", first.Items[1].OwnerName)

	filter.Pagination = pagination.Resolve(999, 20)
	last := list(filter)
	require.EqualValues(t, 7, last.Page)
	require.Len(t, last.Items, 4)
	require.Equal(t, "at-cutoff", last.Items[2].ID)
	require.Equal(t, "historical", last.Items[3].ID)
	require.False(t, last.Items[2].Active)

	filter.Status = types.SessionDirectoryExpired
	for _, search := range []string{"AnWAr", "%test", "Edge"} {
		filter.Search = search
		match := list(filter)
		require.EqualValues(t, 1, match.Page)
		require.EqualValues(t, 1, match.Matched)
		require.Len(t, match.Items, 1)
		require.Equal(t, "historical", match.Items[0].ID)
		require.Equal(t, "Alex Anwar", match.Items[0].OwnerName)
	}

	filter.Search = "%test"
	filter.EmployeeFields = []string{"full_name"}
	require.Empty(t, list(filter).Items)
	filter.Search = "Alex"
	filter.EmployeeCreator = "other-creator"
	require.Empty(t, list(filter).Items)
	filter.EmployeeCreator = "creator"
	require.Len(t, list(filter).Items, 1)
	filter.EmployeeFields = nil
	require.Empty(t, list(filter).Items)

	// Without HR, sessions are named by their account only: the employee's
	// session is listed, unnamed, and an account's keeps its name.
	withoutHR := NewSessionDirectory(pool, func(context.Context) (plugincaps.HRAccountsPort, error) {
		return nil, fmt.Errorf("hr.accounts: %w", plugincaps.ErrCapabilityUnavailable)
	})
	filter.Search, filter.EmployeeCreator = "", ""
	filter.EmployeeFields = []string{"full_name", "email"}
	filter.Status = types.SessionDirectoryAll
	filter.Pagination = pagination.Resolve(999, 20)
	result, err := withoutHR.List(ctx, filter)
	require.NoError(t, err)
	require.EqualValues(t, 124, result.Total)
	require.Equal(t, "historical", result.Items[3].ID)
	require.Empty(t, result.Items[3].OwnerName)
	filter.Pagination = pagination.Resolve(1, 20)
	result, err = withoutHR.List(ctx, filter)
	require.NoError(t, err)
	require.Equal(t, "Mina Karim", result.Items[1].OwnerName)
}
