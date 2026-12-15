package erpschema_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/dbsafety"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// rlsTestRole is a pre-provisioned, non-superuser, non-BYPASSRLS Postgres
// login (see internal/testutil.IntegrationRLSDatabaseURL) used to exercise
// real RLS enforcement. Connecting as the admin/superuser role used
// elsewhere in this file would bypass FORCE ROW LEVEL SECURITY entirely and
// prove nothing.
const rlsTestRole = "linearbits_rls_test"

// rlsBypassTestRole is the platform-operator login: NOSUPERUSER but
// BYPASSRLS, like the role behind RLS_BYPASS_DATABASE_URL.
const rlsBypassTestRole = "linearbits_rls_bypass_test"

// TestPlatformSeededLookupRowsVisibleUnderRLS migrates a throwaway database
// and verifies repair 23: a tenant-scoped session can SELECT platform-seeded
// catalog rows (tenant_id IS NULL), but cannot UPDATE them, not even after
// setting app.bypass_rls -- only the BYPASSRLS platform-operator role can.
func TestPlatformSeededLookupRowsVisibleUnderRLS(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping RLS integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Admin (superuser) connection: applies migrations and seeds data. Both
	// test logins are non-superusers, like the real app and bypass pools.
	dbURL, dbName := throwawayDatabase(t, ctx, "lb_platform_seeded_rls_test")
	basePool := openDatabase(t, ctx, dbURL, "postgres")
	adminPool := openDatabase(t, ctx, dbURL, dbName)
	if err := testutil.MigrateDatabase(t, ctx, adminPool); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	// Roles are cluster-wide in Postgres, so a re-run reuses them.
	for role, bypass := range map[string]string{rlsTestRole: "NOBYPASSRLS", rlsBypassTestRole: "BYPASSRLS"} {
		if _, err := basePool.Exec(ctx, "DO $$ BEGIN "+
			"IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '"+role+"') THEN "+
			"CREATE ROLE "+role+" LOGIN PASSWORD '"+role+"' NOSUPERUSER "+bypass+"; "+
			"END IF; END $$;"); err != nil {
			t.Fatalf("provision %s: %v", role, err)
		}
		for _, schema := range []string{"public", "kernel", "finance", "commerce", "crm_ops"} {
			var exists bool
			if err := adminPool.QueryRow(ctx, `SELECT to_regnamespace($1) IS NOT NULL`, schema).Scan(&exists); err != nil {
				t.Fatalf("check schema %s: %v", schema, err)
			}
			if exists {
				if _, err := adminPool.Exec(ctx, "GRANT USAGE ON SCHEMA "+schema+" TO "+role); err != nil {
					t.Fatalf("grant usage on schema %s: %v", schema, err)
				}
			}
		}
		for _, table := range []string{"currencies", "roles", "cash_transaction_reasons", "unit_of_measures", "role_templates", "task_templates", "tenants"} {
			if _, err := adminPool.Exec(ctx, "GRANT SELECT, INSERT, UPDATE, DELETE ON "+table+" TO "+role); err != nil {
				t.Fatalf("grant to %s on %s: %v", role, table, err)
			}
		}
	}

	openAs := func(role string) *pgxpool.Pool {
		dsn, err := dbsafety.PostgresURLWithCredentials(dbURL, role, role)
		if err != nil {
			t.Fatalf("derive %s DSN: %v", role, err)
		}
		return openDatabase(t, ctx, dsn, dbName)
	}
	rlsPool := openAs(rlsTestRole)
	bypassPool := openAs(rlsBypassTestRole)

	tenantA := uuid.NewString()
	if _, err := adminPool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Tenant A')`, tenantA); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	cases := []struct {
		table   string
		columns string
		values  string
	}{
		{"currencies", "id, code, name", "$1, 'ZZZ', 'Test Currency'"},
		{"roles", "id, name, base_role_type", "$1, 'Platform Seeded Role', 'custom'"},
		{"cash_transaction_reasons", "id, name, reason_type", "$1, 'Platform Seeded Reason', 'in'"},
		// unit_of_measures_conversion_contract_chk: a unit says what it measures and how it converts.
		{"unit_of_measures", "id, code, name, is_system, abbreviation, uom_type, is_base_unit, conversion_factor",
			"$1, 'ZZZ', 'Test Unit', true, 'zz', 'other', true, 1"},
		{"role_templates", "id, name, is_system_template", "$1, 'Test Role Template', true"},
		{"task_templates", "id, name, is_system", "$1, 'Test Task Template', true"},
	}

	for _, tc := range cases {
		t.Run(tc.table, func(t *testing.T) {
			rowID := uuid.NewString()
			// Seed the platform row (tenant_id left NULL) via the admin
			// connection, mirroring how a migration/seed script populates
			// these rows.
			insertSQL := "INSERT INTO " + tc.table + " (" + tc.columns + ") VALUES (" + tc.values + ")"
			if _, err := adminPool.Exec(ctx, insertSQL, rowID); err != nil {
				t.Fatalf("seed platform row: %v", err)
			}

			conn, err := rlsPool.Acquire(ctx)
			if err != nil {
				t.Fatalf("acquire rls-role conn: %v", err)
			}
			defer conn.Release()

			// Tenant-scoped session (a normal tenant request).
			if _, err := conn.Exec(ctx, "SELECT set_config('app.tenant_id', $1, false)", tenantA); err != nil {
				t.Fatalf("set tenant GUC: %v", err)
			}

			var seen string
			err = conn.QueryRow(ctx, "SELECT id FROM "+tc.table+" WHERE id = $1", rowID).Scan(&seen)
			if err != nil {
				t.Fatalf("tenant-scoped session could not see platform-seeded row (repair 23 regressed): %v", err)
			}
			if seen != rowID {
				t.Fatalf("unexpected row id: %s", seen)
			}

			// The same tenant-scoped session must NOT be able to update it.
			tag, err := conn.Exec(ctx, "UPDATE "+tc.table+" SET name = 'tenant-write-attempt' WHERE id = $1", rowID)
			if err != nil {
				t.Fatalf("unexpected error on tenant-scoped update attempt: %v", err)
			}
			if tag.RowsAffected() != 0 {
				t.Fatalf("tenant-scoped (non-bypass) session updated a platform-seeded row: %d rows affected", tag.RowsAffected())
			}

			// The retired session setting opens nothing.
			if _, err := conn.Exec(ctx, "SELECT set_config('app.tenant_id', '', false), set_config('app.bypass_rls', 'true', false)"); err != nil {
				t.Fatalf("set the retired bypass setting: %v", err)
			}
			tag, err = conn.Exec(ctx, "UPDATE "+tc.table+" SET name = 'tenant-write-attempt' WHERE id = $1", rowID)
			if err != nil {
				t.Fatalf("unexpected error on update attempt: %v", err)
			}
			if tag.RowsAffected() != 0 {
				t.Fatalf("app.bypass_rls still opens the policy: %d rows affected", tag.RowsAffected())
			}

			// The BYPASSRLS platform-operator role CAN update it.
			tag, err = bypassPool.Exec(ctx, "UPDATE "+tc.table+" SET name = 'platform-write' WHERE id = $1", rowID)
			if err != nil {
				t.Fatalf("bypass session update failed: %v", err)
			}
			if tag.RowsAffected() != 1 {
				t.Fatalf("bypass session should update the platform-seeded row, affected %d rows", tag.RowsAffected())
			}
		})
	}
}
