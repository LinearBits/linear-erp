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

	"github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The PIN tier takes the person's account role into account, but only a role
// assignment that is in force now and in this company: a scheduled promotion,
// an expired, revoked or switched-off admin assignment, or an admin role in
// another company must not sign a cashier in at the till with admin powers.
func TestPINRoleTierCountsOnlyAccountRolesInForce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	databaseURL := testutil.RequireIntegrationDB(t)
	admin := testutil.OpenIntegrationPool(t, ctx)

	schemaName := fmt.Sprintf("pos_pin_role_tier_%d", time.Now().UnixNano())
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
		CREATE TABLE workspace_members (
			id text PRIMARY KEY, tenant_id text, full_name text, email text,
			status text DEFAULT 'active', is_active boolean DEFAULT true,
			updated_at timestamptz DEFAULT NOW(), deleted_at timestamptz
		);
		CREATE TABLE employees (
			id text PRIMARY KEY, user_id text, tenant_id text, company_id text, full_name text,
			pos_role text, pos_pin_hash text, badge_id text, employment_status text,
			allowed_warehouse_ids text[] NOT NULL DEFAULT '{}'::text[],
			allowed_register_ids text[] NOT NULL DEFAULT '{}'::text[], last_pos_login_at timestamptz, termination_date date, leaving_status text,
			archived boolean DEFAULT false,
			deleted_at timestamptz
		);
		CREATE TABLE user_roles (
			id text PRIMARY KEY, member_id text, tenant_id text, company_id text,
			role_type text, base_role_type text, is_active boolean DEFAULT true, status text,
			valid_from timestamptz, expires_at timestamptz, deleted_at timestamptz, role_id text, warehouse_ids text[] NOT NULL DEFAULT '{}',
			created_at timestamptz DEFAULT NOW()
		);
		CREATE TABLE roles (id text PRIMARY KEY, name text, deleted_at timestamptz);
		CREATE TABLE companies (
			id text PRIMARY KEY, tenant_id text, timezone text, is_active boolean DEFAULT true,
			archived boolean DEFAULT false, deleted_at timestamptz
		);
		INSERT INTO companies (id, tenant_id) VALUES ('c1', 't1');
		INSERT INTO workspace_members (id, tenant_id, full_name) VALUES
			('u-admin', 't1', 'Admin'), ('u-tenant-admin', 't1', 'Tenant admin'),
			('u-scheduled', 't1', 'Scheduled'), ('u-expired', 't1', 'Expired'),
			('u-revoked', 't1', 'Revoked'), ('u-off', 't1', 'Switched off'),
			('u-other-company', 't1', 'Other company'), ('u-cashier', 't1', 'Cashier'),
			('u-demoted', 't1', 'Demoted'), ('u-removed', 't1', 'Removed'), ('u-viewer', 't1', 'Viewer'),
			('u-legacy', 't1', 'Legacy manager'), ('u-supervisor', 't1', 'Supervisor'),
			('u-books-and-floor', 't1', 'Accountant and supervisor'), ('u-till-and-lead', 't1', 'Cashier and shift lead'),
			('u-lost-one', 't1', 'Lost the stronger role');
		INSERT INTO roles (id, name) VALUES ('shift-lead', 'Shift lead'), ('till-hand', 'Till hand');
		INSERT INTO employees (id, user_id, tenant_id, company_id, pos_role, pos_pin_hash, employment_status)
		SELECT 'e-' || id, id, 't1', 'c1', 'cashier', 'hash', 'active' FROM workspace_members;
		UPDATE employees SET pos_role = 'Manager' WHERE user_id IN ('u-demoted', 'u-removed', 'u-viewer', 'u-legacy');
		INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, base_role_type, is_active, status, valid_from, expires_at) VALUES
			('r-admin', 'u-admin', 't1', 'c1', 'company_admin', 'company_admin', true, 'active', NULL, NULL),
			('r-tenant-admin', 'u-tenant-admin', 't1', NULL, 'tenant_admin', 'tenant_admin', true, 'active', NOW() - interval '1 day', NULL),
			('r-scheduled', 'u-scheduled', 't1', NULL, 'company_admin', 'company_admin', true, 'active', NOW() + interval '30 days', NULL),
			('r-expired', 'u-expired', 't1', 'c1', 'company_admin', 'company_admin', true, 'active', NULL, NOW() - interval '1 day'),
			('r-revoked', 'u-revoked', 't1', 'c1', 'company_admin', 'company_admin', true, 'revoked', NULL, NULL),
			('r-off', 'u-off', 't1', 'c1', 'company_admin', 'company_admin', false, 'active', NULL, NULL),
			('r-other-company', 'u-other-company', 't1', 'c2', 'company_admin', 'company_admin', true, 'active', NULL, NULL),
			('r-demoted', 'u-demoted', 't1', 'c1', 'cashier', 'cashier', true, 'active', NULL, NULL),
			('r-removed', 'u-removed', 't1', 'c1', 'manager', 'manager', false, 'revoked', NULL, NULL),
			('r-viewer', 'u-viewer', 't1', 'c1', 'viewer', 'viewer', true, 'active', NULL, NULL),
			('r-supervisor', 'u-supervisor', 't1', 'c1', 'supervisor', 'supervisor', true, 'active', NULL, NULL),
			('r-cashier', 'u-cashier', 't1', 'c1', 'cashier', 'cashier', true, 'active', NULL, NULL),
			('a-books', 'u-books-and-floor', 't1', 'c1', 'accountant', 'accountant', true, 'active', NULL, NULL),
			('b-floor', 'u-books-and-floor', 't1', 'c1', 'supervisor', 'supervisor', true, 'active', NULL, NULL),
			('a-hand', 'u-till-and-lead', 't1', 'c1', 'cashier', 'cashier', true, 'active', NULL, NULL),
			('b-lead', 'u-till-and-lead', 't1', 'c1', 'supervisor', 'supervisor', true, 'active', NULL, NULL),
			('a-kept', 'u-lost-one', 't1', 'c1', 'cashier', 'cashier', true, 'active', NULL, NULL),
			('b-lost', 'u-lost-one', 't1', 'c1', 'manager', 'manager', false, 'revoked', NULL, NULL);
		UPDATE user_roles SET role_id = 'till-hand' WHERE id = 'a-hand';
		UPDATE user_roles SET role_id = 'shift-lead' WHERE id = 'b-lead';
	`); err != nil {
		t.Fatal(err)
	}

	store := NewStore(nil, pool, time.Hour)
	store.Staff = func(context.Context) (plugincaps.HRTillStaffPort, bool, error) { return identity.New(pool), true, nil }
	want := map[string]string{
		"u-admin": "pos_admin", "u-tenant-admin": "pos_admin",
		"u-scheduled": "cashier", "u-expired": "cashier", "u-revoked": "cashier", "u-off": "cashier",
		"u-other-company": "cashier", "u-cashier": "cashier", "u-supervisor": "supervisor",
		// Their HR record still says manager; the account's role decides.
		"u-demoted": "cashier", "u-removed": "cashier", "u-viewer": "cashier",
		// Never given a role on the account: the HR record is all there is.
		"u-legacy": "supervisor",
		// Several jobs: the strongest one that is in force decides.
		"u-books-and-floor": "supervisor", "u-till-and-lead": "supervisor", "u-lost-one": "cashier",
	}
	for userID, tier := range want {
		pin, err := store.LoadPin(ctx, "t1", "c1", userID, "")
		if err != nil {
			t.Fatalf("LoadPin(%s): %v", userID, err)
		}
		if pin == nil {
			t.Fatalf("LoadPin(%s) returned no PIN", userID)
		}
		if pin.RoleTier != tier {
			t.Errorf("LoadPin(%s) role tier = %q, want %q", userID, pin.RoleTier, tier)
		}
	}

	bundle, err := store.LoadCashierBundle(ctx, "t1", "c1")
	if err != nil {
		t.Fatal(err)
	}
	// The roster names the role itself: an account role in force here, else the
	// till role on the HR record.
	roles := map[string]string{
		"u-admin": "company_admin", "u-tenant-admin": "tenant_admin", "u-legacy": "manager", "u-supervisor": "supervisor",
		"u-books-and-floor": "supervisor", "u-till-and-lead": "supervisor",
	}
	for _, item := range bundle {
		if tier := want[item.UserID]; item.RoleTier != tier {
			t.Errorf("cashier roster %s role tier = %q, want %q", item.UserID, item.RoleTier, tier)
		}
		role := roles[item.UserID]
		if role == "" {
			role = "cashier"
		}
		if item.Role != role {
			t.Errorf("cashier roster %s role = %q, want %q", item.UserID, item.Role, role)
		}
		name := ""
		if item.UserID == "u-till-and-lead" {
			name = "Shift lead"
		}
		if item.RoleName != name {
			t.Errorf("cashier roster %s role name = %q, want %q", item.UserID, item.RoleName, name)
		}
	}

	// Roles limited to branches count at the tills of those only.
	if _, err := pool.Exec(ctx, `UPDATE user_roles SET warehouse_ids = '{north}' WHERE id IN ('b-lead', 'r-supervisor')`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ user, branch, tier string }{
		{"u-till-and-lead", "north", "supervisor"}, {"u-till-and-lead", "south", "cashier"}, {"u-till-and-lead", "", "cashier"},
		{"u-supervisor", "north", "supervisor"}, {"u-supervisor", "south", ""}, {"u-supervisor", "", ""},
		{"u-cashier", "south", "cashier"},
	} {
		pin, err := store.LoadPin(ctx, "t1", "c1", tc.user, tc.branch)
		if err != nil {
			t.Fatal(err)
		}
		tier := ""
		if pin != nil {
			tier = pin.RoleTier
		}
		if tier != tc.tier {
			t.Errorf("%s at a till in %q signs in as %q, want %q", tc.user, tc.branch, tier, tc.tier)
		}
	}
	for branch, listed := range map[string]bool{"north": true, "south": false} {
		bundle, err := store.LoadCashierBundleForRegister(ctx, "t1", "c1", branch, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.ContainsFunc(bundle, func(c types.CashierBundleItem) bool { return c.UserID == "u-supervisor" }); got != listed {
			t.Errorf("roster of a till in %s lists the supervisor of north = %t, want %t", branch, got, listed)
		}
	}
}
