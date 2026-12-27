package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	assetstypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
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
		entries, err := j.depreciate(scoped)
		posted += entries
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

// depreciate runs one company and returns the entries posted. What a rule of
// the company holds back is no failure, and neither is an asset whose bill was
// cancelled or credited: another run changes nothing about them.
func (j *DepreciationJob) depreciate(ctx context.Context) (int, error) {
	err := j.svc.askAction(ctx, "runDepreciation", rulehooks.Subject{Request: map[string]any{}})
	if rulehooks.IsRefusal(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	run, err := j.svc.depreciateCompany(ctx, RunDepreciationRequest{})
	if err != nil {
		return 0, err
	}
	var problems []string
	for _, f := range run.failed {
		if !rulehooks.IsRefusal(f.err) && !errors.Is(f.err, errAssetNotInService) {
			problems = append(problems, f.scheduleID+": "+runFailureMessage(ctx, f.err))
		}
	}
	if len(problems) > 0 {
		return len(run.posted), fmt.Errorf("%d schedule(s) failed: %s", len(problems), strings.Join(problems, "; "))
	}
	return len(run.posted), nil
}
