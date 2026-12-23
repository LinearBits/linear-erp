package repository

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// StockValueJob records the closing stock value of every company whose day has
// ended. Schedule it with jobs.RunPeriodicLocked.
type StockValueJob struct {
	pool          db.Pool
	recorder      stockValueRecorder
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
}

type stockValueRecorder interface {
	RecordStockValueDay(ctx context.Context, now time.Time) (bool, error)
}

// NewStockValueJob builds the job. pluginEnabled skips tenants without the
// inventory plugin.
func NewStockValueJob(pool db.Pool, recorder stockValueRecorder, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *StockValueJob {
	return &StockValueJob{pool: pool, recorder: recorder, pluginEnabled: pluginEnabled, now: time.Now}
}

const stockValueCompaniesSQL = `
	SELECT c.tenant_id::text, c.id, COALESCE(c.timezone, ''), (
		SELECT MAX(d.snapshot_date) FROM stock_value_days d WHERE d.tenant_id = c.tenant_id AND d.company_id = c.id
	)
	FROM companies c
	JOIN tenants t ON t.id = c.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true)
	WHERE c.deleted_at IS NULL AND COALESCE(c.is_active, true)
		AND EXISTS (SELECT 1 FROM stock_levels l WHERE l.tenant_id = c.tenant_id AND l.company_id = c.id AND l.deleted_at IS NULL)
	ORDER BY 1, 2`

// RunOnce records every company's last day that is not recorded yet and
// returns how many it recorded. One company's failure does not stop the rest.
func (j *StockValueJob) RunOnce(ctx context.Context) (int, error) {
	now := j.now()
	// The scan spans tenants by design; each day is recorded in its company's scope.
	rows, err := j.pool.Query(tenant.BypassContext(ctx), stockValueCompaniesSQL)
	if err != nil {
		return 0, fmt.Errorf("list companies to value: %w", err)
	}
	var due []tenant.Scope
	for rows.Next() {
		var scope tenant.Scope
		var timezone string
		var last *time.Time
		if err := rows.Scan(&scope.TenantID, &scope.CompanyID, &timezone, &last); err != nil {
			rows.Close()
			return 0, err
		}
		yesterday := companyday.Date(now, companyday.LocationNamed(timezone)).AddDate(0, 0, -1)
		if last == nil || last.Before(yesterday) {
			due = append(due, scope)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var recorded, failed int
	for _, scope := range due {
		if !pluginkit.CompanyHasApps(ctx, j.pluginEnabled, scope.TenantID, scope.CompanyID, inventoryPluginID) {
			continue
		}
		done, err := j.recorder.RecordStockValueDay(tenant.WithScope(ctx, scope), now)
		if err != nil {
			failed++
			logging.InfraEvent(ctx, slog.LevelError, "inventory.stock_value.company_failed", logging.ErrorAttr(err),
				slog.String("tenant_id", scope.TenantID), slog.String("company_id", scope.CompanyID))
			continue
		}
		if done {
			recorded++
		}
	}
	if failed > 0 {
		return recorded, fmt.Errorf("%d companies' stock value could not be recorded", failed)
	}
	return recorded, nil
}
