//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A till PIN belongs to an account. Once the account is suspended, locked or
// switched off, its employee row (which may still read "active", the status
// sync is best effort) must neither sign in nor appear in the cashier roster.
func TestPINLoginRefusesAccountsThatMayNotSignIn(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	databaseURL := testutil.RequireIntegrationDB(t)
	admin := testutil.OpenIntegrationPool(t, ctx)

	schemaName := fmt.Sprintf("pos_pin_user_state_%d", time.Now().UnixNano())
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
		INSERT INTO workspace_members (id, tenant_id, full_name, status, is_active) VALUES
			('u-ok', 't1', 'Working', 'active', true),
			('u-null', 't1', 'No status', NULL, NULL),
			('u-suspended', 't1', 'Suspended', 'suspended', true),
			('u-locked', 't1', 'Locked', 'Locked', true),
			('u-off', 't1', 'Switched off', 'active', false),
			('u-left', 't1', 'Last day was yesterday', 'active', true),
			('u-notice', 't1', 'Last day is ahead', 'active', true),
			('u-viewer', 't1', 'Viewer', 'active', true);
		INSERT INTO employees (id, user_id, tenant_id, company_id, pos_role, pos_pin_hash, employment_status)
		SELECT 'e-' || id, id, 't1', 'c1', CASE WHEN id = 'u-viewer' THEN 'viewer' ELSE 'cashier' END, 'hash', 'active' FROM workspace_members;
		UPDATE employees SET termination_date = (now() AT TIME ZONE 'UTC')::date + CASE user_id WHEN 'u-left' THEN -1 ELSE 2 END
		WHERE user_id IN ('u-left', 'u-notice');
	`); err != nil {
		t.Fatal(err)
	}

	store := NewStore(nil, pool, time.Hour)
	store.Staff = func(context.Context) (plugincaps.HRTillStaffPort, bool, error) { return identity.New(pool), true, nil }
	for userID, want := range map[string]bool{
		"u-ok": true, "u-null": true, "u-suspended": false, "u-locked": false, "u-off": false,
		"u-left": false, "u-notice": true,
		// A viewer with a PIN is no till staff.
		"u-viewer": false,
	} {
		pin, err := store.LoadPin(ctx, "t1", "c1", userID, "")
		if err != nil {
			t.Fatalf("LoadPin(%s): %v", userID, err)
		}
		if got := pin != nil; got != want {
			t.Errorf("LoadPin(%s) returned a PIN = %v, want %v", userID, got, want)
		}
	}

	if _, err := pool.Exec(ctx, `UPDATE companies SET archived = true WHERE id = 'c1'`); err != nil {
		t.Fatal(err)
	}
	if pin, err := store.LoadPin(ctx, "t1", "c1", "u-ok", ""); err != nil || pin != nil {
		t.Fatalf("LoadPin in an archived company = %v, %v; want no PIN", pin, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE companies SET archived = false WHERE id = 'c1'`); err != nil {
		t.Fatal(err)
	}

	bundle, err := store.LoadCashierBundle(ctx, "t1", "c1")
	if err != nil {
		t.Fatal(err)
	}
	roster := map[string]bool{}
	for _, item := range bundle {
		roster[item.UserID] = true
		if ends := item.AccessEndsAt != 0; ends != (item.UserID == "u-notice") {
			t.Errorf("%s: access ends at %d", item.UserID, item.AccessEndsAt)
		}
	}
	if len(roster) != 3 || !roster["u-ok"] || !roster["u-null"] || !roster["u-notice"] {
		t.Fatalf("cashier roster = %v, want only u-ok, u-null and u-notice", roster)
	}
}
