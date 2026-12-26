package service

import (
	"context"
	"fmt"
	"log/slog"

	assetstypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DepreciationJob is the period-end depreciation run for every company with
// an active schedule: each month's depreciation posts once the month is
// over. Schedule it with jobs.RunDailyAt so one replica runs it; posting is
// idempotent per schedule and month, so a rerun posts only what is due.
type DepreciationJob struct {
	pool          db.Pool
	svc           *Service
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
}

// NewDepreciationJob builds the job. pluginEnabled, when set, skips tenants
// without the assets or finance plugin.
func NewDepreciationJob(pool db.Pool, svc *Service, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *DepreciationJob {
	return &DepreciationJob{pool: pool, svc: svc, pluginEnabled: pluginEnabled}
}

const depreciationCompaniesSQL = `
SELECT DISTINCT ds.tenant_id::text, ds.company_id
FROM depreciation_schedules ds
JOIN tenants t ON t.id = ds.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
JOIN companies c ON c.id = ds.company_id AND c.tenant_id = ds.tenant_id
  AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
WHERE ds.status = 'active' AND NOT COALESCE(ds.archived, false)`

// RunDaily depreciates every company through last month. One company's
// failure is logged and does not stop the others.
func (j *DepreciationJob) RunDaily(ctx context.Context) error {
	if j == nil || j.pool == nil || j.svc == nil {
		return fmt.Errorf("depreciation job is not configured")
	}
	// The scan spans tenants by design; posting runs in each company's scope.
	rows, err := j.pool.Query(tenant.BypassContext(ctx), depreciationCompaniesSQL)
	if err != nil {
		return fmt.Errorf("list companies to depreciate: %w", err)
	}
	type company struct{ tenantID, companyID string }
	var companies []company
	for rows.Next() {
		var c company
		if err := rows.Scan(&c.tenantID, &c.companyID); err != nil {
			rows.Close()
			return err
		}
		companies = append(companies, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var posted, failed int
	for _, c := range companies {
		if !pluginkit.CompanyHasApps(ctx, j.pluginEnabled, c.tenantID, c.companyID, assetstypes.PluginSpec().ID, "finance") {
			continue
		}
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: c.tenantID, CompanyID: c.companyID})
		out, err := j.svc.RunDepreciation(scoped, RunDepreciationRequest{})
		if err == nil {
			entries, _ := out["posted"].([]map[string]any)
			posted += len(entries)
			if problems, _ := out["failed"].([]map[string]any); len(problems) > 0 {
				err = fmt.Errorf("%d schedule(s) failed: %v", len(problems), problems)
			}
		}
		if err != nil {
			failed++
			logging.InfraEvent(ctx, slog.LevelError, "assets.depreciation_run.company_failed",
				logging.ErrorAttr(err), slog.String("tenant_id", c.tenantID), slog.String("company_id", c.companyID))
		}
	}
	logging.InfraEvent(ctx, slog.LevelInfo, "assets.depreciation_run.completed",
		slog.Int("entries_posted", posted), slog.Int("companies_failed", failed))
	if failed > 0 {
		return fmt.Errorf("depreciation failed for %d compan(ies)", failed)
	}
	return nil
}
