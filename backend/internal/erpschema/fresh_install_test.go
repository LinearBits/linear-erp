// Package erpschema_test checks the ERP schema the linear-pad migration tree
// (backend/db/migrations) creates, on databases the shared engine migrates.
package erpschema_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-bits/shared/migrate"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func throwawayDatabase(t *testing.T, ctx context.Context, prefix string) (dsn, name string) {
	t.Helper()
	dsn = testutil.RequireIntegrationDB(t)
	admin := openDatabase(t, ctx, dsn, "postgres")
	name = fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
	})
	return dsn, name
}

func openDatabase(t *testing.T, ctx context.Context, dsn, database string) *pgxpool.Pool {
	t.Helper()
	cfg, err := testutil.IntegrationPoolConfigForDatabase(dsn, database)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect %s: %v", database, err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// An empty database migrated twice: the first run creates the unified enterprise
// schema in one ledger, the second applies nothing.
func TestFreshInstallMigratesOnceIntoOneLedger(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping fresh install test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	dsn, name := throwawayDatabase(t, ctx, "lb_fresh_install_test")
	pool := openDatabase(t, ctx, dsn, name)

	if err := testutil.MigrateDatabase(t, ctx, pool); err != nil {
		t.Fatalf("fresh install failed: %v", err)
	}
	var applied int
	var baseline string
	if err := pool.QueryRow(ctx, `SELECT count(*), coalesce(max(checksum) FILTER (WHERE version = $1), '') FROM public.schema_migrations`,
		migrate.ERPBaselineVersion).Scan(&applied, &baseline); err != nil {
		t.Fatalf("read the ledger: %v", err)
	}
	if applied < 9 || len(baseline) != 64 {
		t.Fatalf("ledger holds %d migrations, ERP baseline checksum %q", applied, baseline)
	}
	var erpLedger bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.erp_schema_migrations') IS NOT NULL`).Scan(&erpLedger); err != nil || erpLedger {
		t.Fatalf("a fresh install has a second ledger: %v %v", erpLedger, err)
	}

	if err := testutil.MigrateDatabase(t, ctx, pool); err != nil {
		t.Fatalf("second run: %v", err)
	}
	var again int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.schema_migrations`).Scan(&again); err != nil {
		t.Fatal(err)
	}
	if again != applied {
		t.Fatalf("second run recorded %d more migrations", again-applied)
	}

	for _, table := range []string{
		"kernel.tenants", "kernel.companies", "kernel.audit_logs", "kernel.notifications",
		"commerce.products", "commerce.sales",
		"people.employees", "people.employee_certifications",
		"crm_ops.appointments", "crm_ops.tickets", "crm_ops.documents", "crm_ops.collab_boards",
		"automation.workflows", "billing.stripe_webhook_events", "public.profiles",
	} {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&exists); err != nil || !exists {
			t.Errorf("table %q missing after fresh install", table)
		}
	}
	assertStandardTenantPolicies(ctx, t, pool)
}

// assertStandardTenantPolicies fails when a tenant_isolation policy is not the
// standard one: the session tenant only, with an empty setting (a reset pooled
// connection) matching nothing. Cross-tenant work runs on a BYPASSRLS role.
func assertStandardTenantPolicies(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	rows, err := pool.Query(ctx, `
		SELECT schemaname || '.' || tablename, qual, COALESCE(with_check, qual) FROM pg_policies
		WHERE policyname = 'tenant_isolation'`)
	if err != nil {
		t.Fatalf("list policies: %v", err)
	}
	defer rows.Close()
	const uuidTenant = "(tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)"
	const textTenant = "(tenant_id = NULLIF(current_setting('app.tenant_id'::text, true), ''::text))"
	n := 0
	for rows.Next() {
		var table, qual, check string
		if err := rows.Scan(&table, &qual, &check); err != nil {
			t.Fatal(err)
		}
		n++
		want := uuidTenant
		if table == "ml.predictions" {
			want = textTenant
		}
		if qual != want || check != want {
			t.Errorf("table %s has a non-standard tenant_isolation policy: USING %s WITH CHECK %s", table, qual, check)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n < 200 {
		t.Errorf("found %d tenant_isolation policies, want one per tenant table", n)
	}
}
