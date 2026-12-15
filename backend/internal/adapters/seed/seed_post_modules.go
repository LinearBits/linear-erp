package seed

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// CoreModuleProvisioner enables core and plan-included modules for seeded tenants.
type CoreModuleProvisioner interface {
	ApplyPlanModules(ctx context.Context, tenantID, planCode, createdBy string) error
	SeedCoreTenantModules(ctx context.Context, tenantID, createdBy string) error
}

// SeedCoreTenantModulesForProfile inserts tenant_modules rows for every is_core
// module for each tenant in the merged profile tenants.json. Idempotent — safe
// after JSON seed upserts tenant_modules overrides.
func (s *Seeder) SeedCoreTenantModulesForProfile(ctx context.Context, prov CoreModuleProvisioner) error {
	if s.DryRun {
		return nil
	}
	if prov == nil {
		return fmt.Errorf("seed core tenant modules: provisioner is required")
	}

	var tenants []map[string]any
	loaded, err := s.loadMergedJSON("tenant/tenants.json", &tenants)
	if err != nil {
		return fmt.Errorf("seed core tenant modules: load tenants: %w", err)
	}
	if !loaded || len(tenants) == 0 {
		return nil
	}

	lctx := logging.WithOperation(ctx, "seed", "core_tenant_modules")

	for _, t := range tenants {
		tenantID, _ := t["id"].(string)
		if tenantID == "" {
			continue
		}
		createdBy := ""
		if v, ok := t["created_by_id"].(string); ok {
			createdBy = v
		}
		if err := prov.ApplyPlanModules(ctx, tenantID, "", createdBy); err != nil {
			return fmt.Errorf("apply plan modules for tenant %q: %w", tenantID, err)
		}
		if err := prov.SeedCoreTenantModules(ctx, tenantID, createdBy); err != nil {
			return fmt.Errorf("seed core tenant modules for tenant %q: %w", tenantID, err)
		}
		logging.InfraEvent(
			lctx, slog.LevelInfo, "seed.core_tenant_modules.ok",
			slog.String("tenant_id", tenantID),
		)
	}
	return nil
}
