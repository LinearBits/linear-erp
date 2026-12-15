//go:build integration

package features

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Two owners switching different till features at the same moment must both
// keep their switch: the later save used to write back the flags it read
// before the other one saved.
func TestSetCompanyFlags_ConcurrentSavesKeepBothFlagsInPostgres(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Run("read committed", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		runConcurrentFlagSaves(t, ctx, testutil.OpenIntegrationPool(t, ctx), 4)
	})
	// Production pools run at repeatable read: a save that waited for the
	// row lock fails with a serialization error and the transaction retries.
	t.Run("repeatable read", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cfg, err := pgxpool.ParseConfig(testutil.RequireIntegrationDB(t))
		if err != nil {
			t.Fatal(err)
		}
		db.ApplyDefaultRuntimeParams(cfg.ConnConfig.RuntimeParams, 0)
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		runConcurrentFlagSaves(t, ctx, pool, 3)
	})
}

func runConcurrentFlagSaves(t *testing.T, ctx context.Context, pool *pgxpool.Pool, writers int) {
	originalRegistry := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalRegistry) })
	registry.Register(entityregistry.EntityDefinition{Name: "Company", TableName: "companies"})
	registry.Register(entityregistry.EntityDefinition{Name: "CompanySettings", TableName: "company_settings"})
	entitypolicy.Register("Company", entitypolicy.Behavior{TenantScoped: true})
	entitypolicy.Register("CompanySettings", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Flags race", "Flags race")
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM company_settings WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	UseTxManager(postgres.NewTxManager(pool))
	t.Cleanup(func() { UseTxManager(nil) })

	repo := repository.NewPostgresEntityRepository(pool)
	svc := NewService(repo)
	owner := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u1", Role: "admin"})
	switches := []string{"pos_returns", "pos_gift_cards", "pos_discounts", "pos_customer_display"}[:writers]

	for round := range 15 {
		if _, err := pool.Exec(ctx, `DELETE FROM company_settings WHERE tenant_id = $1`, tenantID); err != nil {
			t.Fatal(err)
		}
		if round%2 == 1 {
			if err := svc.SetCompanyFlags(owner, map[string]bool{"pos_hospitality_mode": false}); err != nil {
				t.Fatalf("round %d seed: %v", round, err)
			}
		}
		start := make(chan struct{})
		errs := make([]error, len(switches))
		var wg sync.WaitGroup
		for i, name := range switches {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs[i] = svc.SetCompanyFlags(owner, map[string]bool{name: true})
			}()
		}
		close(start)
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("round %d: save of %s: %v", round, switches[i], err)
			}
		}
		rows, _, err := repo.List(owner, "CompanySettings", map[string]any{"key": companyFlagsSettingKey}, 10, 0)
		if err != nil || len(rows) != 1 {
			t.Fatalf("round %d: feature_flags rows = %d (err %v), want 1", round, len(rows), err)
		}
		saved := parseCompanyFlagMap(rows[0]["value"])
		for _, name := range switches {
			if !saved[name] {
				t.Fatalf("round %d: %s was lost by a concurrent save; stored %v", round, name, saved)
			}
		}
	}
}
