//go:build integration

package workflow

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/dbsafety"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// newEmptyMigratedDB creates a database derived from INTEGRATION_DATABASE_URL
// that holds the schema and nothing else: no seed ran. It is dropped with the test.
func newEmptyMigratedDB(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	dsn := testutil.RequireIntegrationDB(t)
	name := fmt.Sprintf("lb_rules_boot_test_%d", time.Now().UnixNano())
	adminCfg, err := dbsafety.ConfigForDatabase(dsn, "postgres")
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("create empty database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()", name)
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize())
	})
	cfg, err := testutil.IntegrationPoolConfigForDatabase(dsn, name)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := testutil.MigrateDatabase(t, ctx, pool); err != nil {
		t.Fatalf("migrate the empty database: %v", err)
	}
	return pool
}

// A database migrated from nothing, with no seed, evaluates every catalog rule
// as soon as the module has started: the boot upsert is the only source of
// the platform rows production resolves, and running it again writes nothing.
func TestEnsurePlatformLogicTemplates_EmptyMigratedDatabaseEvaluatesEveryRule(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	pool := newEmptyMigratedDB(t, ctx)

	entityRepo := repository.NewPostgresEntityRepository(pool)
	repo := NewRepository(pool)
	svc := NewService(ServiceDeps{Repo: repo, CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo), TxMgr: testutil.NoOpTxManager{}})

	var before int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM platform_logic_templates").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if before != 0 {
		t.Fatalf("a freshly migrated database holds %d platform logic templates before boot", before)
	}
	if err := svc.EnsurePlatformLogicTemplates(ctx); err != nil {
		t.Fatalf("boot upsert: %v", err)
	}
	var rows, variants int
	if err := pool.QueryRow(ctx, "SELECT count(*), count(variant_key) FROM platform_logic_templates WHERE deleted_at IS NULL").Scan(&rows, &variants); err != nil {
		t.Fatal(err)
	}
	if rows != len(LogicCatalog())+len(logicTemplateVariants) || variants != len(logicTemplateVariants) {
		t.Fatalf("boot wrote %d rows (%d variants), want %d rules and %d variants", rows, variants, len(LogicCatalog()), len(logicTemplateVariants))
	}

	// A company that never published anything runs the platform rows.
	const tenantID, companyID = "3fe04af4-c111-55e1-950d-90b8d9fd3534", "d555dc6c-1fc7-5e80-ac79-b12a803b12dd"
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Boot tenant')`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Boot company', 'USD')`, companyID, tenantID); err != nil {
		t.Fatal(err)
	}
	scope := tenant.WithScope(ctx, tenant.Scope{
		TenantID: tenantID, CompanyID: companyID, UserID: "boot-test", Role: "company_admin",
	})
	for _, entry := range LogicCatalog() {
		fixtures, err := goldenFixturesFor(entry.Key)
		if err != nil || len(fixtures) == 0 {
			t.Fatalf("%s: no scenario to evaluate (%v)", entry.Key, err)
		}
		resp, err := svc.logic.ExecuteLogic(scope, entry.Key, logicsvc.ExecuteLogicRequest{Input: fixtures[0].Input, RequirePublished: true})
		if err != nil {
			t.Errorf("%s: %v", entry.Key, err)
			continue
		}
		if resp.Error != "" {
			// A graph step that needs an ERP service (pricing, loyalty,
			// promotions) has none in this test: the rule's own table from the
			// same platform row must still answer.
			resp, err = svc.logic.ExecuteLogic(scope, entry.Key, logicsvc.ExecuteLogicRequest{
				Input: fixtures[0].Input, RequirePublished: true, TableID: decisiontable.PlatformDefaultTableID,
			})
			if err != nil {
				t.Errorf("%s: %v", entry.Key, err)
				continue
			}
		} else if err := assertGoldenExpected(fixtures[0].Name, fixtures[0].Expected, resp.Output); err != nil {
			t.Errorf("%s: %v", entry.Key, err)
		}
		if resp.Error != "" || len(resp.Output) == 0 {
			t.Errorf("%s: evaluation answered %+v", entry.Key, resp)
			continue
		}
		if resp.Trace["source"] != "platform" {
			t.Errorf("%s: ran the %v tier, want the platform row", entry.Key, resp.Trace["source"])
		}
	}

	if err := svc.logic.FlushAudit(ctx); err != nil {
		t.Fatalf("flush logic audit: %v", err)
	}
	var audited int
	if err := pool.QueryRow(ctx, `SELECT count(DISTINCT logic_key) FROM logic_executions
		WHERE tenant_id = $1 AND company_id = $2 AND status = 'success'`, tenantID, companyID).Scan(&audited); err != nil {
		t.Fatal(err)
	}
	if audited != len(LogicCatalog()) {
		t.Fatalf("audited %d successful platform rules, want %d", audited, len(LogicCatalog()))
	}

	// The upsert is idempotent: the same content again changes no row.
	var stamp time.Time
	if err := pool.QueryRow(ctx, "SELECT max(updated_at) FROM platform_logic_templates").Scan(&stamp); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnsurePlatformLogicTemplates(ctx); err != nil {
		t.Fatal(err)
	}
	var again time.Time
	var versions int
	if err := pool.QueryRow(ctx, "SELECT max(updated_at), max(version) FROM platform_logic_templates").Scan(&again, &versions); err != nil {
		t.Fatal(err)
	}
	if !again.Equal(stamp) || versions != 1 {
		t.Fatalf("a second boot rewrote the rows (updated_at %v → %v, max version %d)", stamp, again, versions)
	}
}
