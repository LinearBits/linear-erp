//go:build integration

package features

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestService_FlagsRoundTripInPostgres runs the flag service against the real
// company_settings table: a save upserts one "feature_flags" row per company
// and the company reader sees it on the next request.
func TestService_FlagsRoundTripInPostgres(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	originalRegistry := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalRegistry) })
	registry.Register(entityregistry.EntityDefinition{Name: "Company", TableName: "companies"})
	registry.Register(entityregistry.EntityDefinition{Name: "CompanySettings", TableName: "company_settings"})
	entitypolicy.Register("Company", entitypolicy.Behavior{TenantScoped: true})
	entitypolicy.Register("CompanySettings", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Flags", "Flags")
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM company_settings WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	repo := repository.NewPostgresEntityRepository(pool)
	RegisterCompanyFlags(NewCompanyFlags(repo))
	t.Cleanup(func() { RegisterCompanyFlags(nil) })
	operator := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: "u1", Role: "admin"})
	member := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u2", Role: "admin"})

	svc := NewService(repo)
	if err := svc.SetFlags(operator, map[string]bool{"advanced_promotions": false}); err != nil {
		t.Fatalf("SetFlags(advanced_promotions=false): %v", err)
	}
	if LogicKeyEnabled(member, "promotions.apply") {
		t.Fatal("a flag saved off reads as on")
	}
	if err := svc.SetFlags(operator, map[string]bool{"advanced_promotions": true, "pos_returns": false}); err != nil {
		t.Fatalf("SetFlags(advanced_promotions=true): %v", err)
	}
	if !LogicKeyEnabled(member, "promotions.apply") {
		t.Fatal("a flag saved back on still reads as off")
	}
	var rows int
	var value string
	if err := pool.QueryRow(ctx,
		`SELECT count(*), max(value::text) FROM company_settings WHERE tenant_id = $1 AND company_id = $2 AND key = 'feature_flags' AND deleted_at IS NULL`,
		tenantID, companyID,
	).Scan(&rows, &value); err != nil || rows != 1 {
		t.Fatalf("feature_flags rows = %d (err %v), want 1", rows, err)
	}
	if want := `"pos_returns": false`; !strings.Contains(value, want) {
		t.Fatalf("stored flags %s, want %s", value, want)
	}
}
