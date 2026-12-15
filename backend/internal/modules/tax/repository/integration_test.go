//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/tax/repository"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Zones and rules are created through the generic entity API, which only
// writes the fields the form sent: the engine must read rows whose optional
// columns are NULL.
func TestRepository_ReadsSparseZonesAndRules(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Tax Integ Tenant", "Tax Integ Company")

	zoneID, archivedZoneID, ruleID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM tax_rules WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tax_zones WHERE tenant_id = $1`, tenantID)
	})
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	mustExec(`UPDATE tax_zones SET is_default = false WHERE id = $1`, "flow-tax-zone-"+companyID)
	mustExec(`INSERT INTO tax_zones (id, tenant_id, company_id, name, is_default, archived) VALUES ($1, $2, $3, 'Old', true, true)`,
		archivedZoneID, tenantID, companyID)
	mustExec(`INSERT INTO tax_zones (id, tenant_id, company_id, name, is_default) VALUES ($1, $2, $3, 'Main', true)`,
		zoneID, tenantID, companyID)
	mustExec(`INSERT INTO tax_rules (id, tenant_id, company_id, name, rate, tax_zone_id) VALUES ($1, $2, $3, 'VAT', 14, $4)`,
		ruleID, tenantID, companyID, zoneID)

	repo := repository.NewPostgresRepository(pool, nil)

	zone, err := repo.GetDefaultZone(ctx, tenantID, companyID)
	if err != nil {
		t.Fatalf("GetDefaultZone: %v", err)
	}
	if zone == nil || zone.ID != zoneID {
		t.Fatalf("default zone = %+v, want the company's non-archived zone %s", zone, zoneID)
	}
	if z, err := repo.GetZoneByID(ctx, tenantID, companyID, archivedZoneID); err != nil || z != nil {
		t.Fatalf("archived zone by id = %+v, %v; want nil", z, err)
	}
	rules, err := repo.GetRulesByZone(ctx, tenantID, companyID, zoneID)
	if err != nil {
		t.Fatalf("GetRulesByZone: %v", err)
	}
	if len(rules) != 1 || rules[0].ID != ruleID || rules[0].Rate != 14 || rules[0].Priority != 0 {
		t.Fatalf("rules = %+v", rules)
	}
	mustExec(`UPDATE tax_zones SET status = 'inactive' WHERE id = $1`, zoneID)
	repo.EvictTenantCache(ctx, tenantID)
	// A zone belongs to a company (tax_zones_owner_scope_chk): there is no
	// tenant-wide zone to fall back on.
	if zone, err := repo.GetDefaultZone(ctx, tenantID, companyID); err != nil || zone != nil {
		t.Fatalf("inactive company default = %+v, %v; want no default zone", zone, err)
	}
	if zone, err := repo.GetZoneByID(ctx, tenantID, companyID, zoneID); err != nil || zone == nil {
		t.Fatalf("inactive zone by id = %+v, %v; want editable zone", zone, err)
	}
	mustExec(`UPDATE tax_zones SET status = 'active', voided = true WHERE id = $1`, zoneID)
	repo.EvictTenantCache(ctx, tenantID)
	if zone, err := repo.GetDefaultZone(ctx, tenantID, companyID); err != nil || zone != nil {
		t.Fatalf("voided company default = %+v, %v; want no default zone", zone, err)
	}
	if zone, err := repo.GetZoneByID(ctx, tenantID, companyID, zoneID); err != nil || zone != nil {
		t.Fatalf("voided zone by id = %+v, %v; want nil", zone, err)
	}
}
