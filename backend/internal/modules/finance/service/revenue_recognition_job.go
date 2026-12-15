package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// revenueRecognizer recognises one company's due revenue schedule lines.
type revenueRecognizer interface {
	RecognizeDueRevenue(ctx context.Context, tenantID, companyID string, now time.Time) (int, error)
}

// RevenueRecognitionJob recognises, across tenants, the deferred revenue
// months due by each company's local today. Schedule it with
// jobs.RunDailyAt so one replica runs it; each line is recognised in its own
// transaction under its lock with a dedupe key, so a rerun or a concurrent
// run recognises nothing twice, and a month not yet due waits.
type RevenueRecognitionJob struct {
	pool          db.Pool
	svc           revenueRecognizer
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
}

// NewRevenueRecognitionJob builds the job. pool must reach every tenant
// (the job pool); pluginEnabled, when set, skips tenants without finance.
func NewRevenueRecognitionJob(pool db.Pool, svc revenueRecognizer, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *RevenueRecognitionJob {
	return &RevenueRecognitionJob{pool: pool, svc: svc, pluginEnabled: pluginEnabled, now: time.Now}
}

// RunDaily recognises every company's due lines. One company's failure is
// logged and does not stop the others.
func (j *RevenueRecognitionJob) RunDaily(ctx context.Context) error {
	if j == nil {
		return errors.New("revenue recognition requires a database and the finance service")
	}
	return j.RunAt(ctx, j.now())
}

// RunAt is RunDaily as of now.
func (j *RevenueRecognitionJob) RunAt(ctx context.Context, now time.Time) error {
	if j == nil || j.pool == nil || j.svc == nil {
		return errors.New("revenue recognition requires a database and the finance service")
	}
	// Tomorrow (UTC) covers every timezone's today; each company recognises
	// only what is due by its own.
	horizon := revenueDay(now.UTC()).AddDate(0, 0, 1)
	companies, err := financerepo.RevenueScheduleDue(ctx, j.pool, horizon)
	if err != nil {
		return fmt.Errorf("list companies with revenue due: %w", err)
	}
	enabled := map[string]bool{}
	var recognised, failed int
	for _, c := range companies {
		on, seen := enabled[c.TenantID]
		if !seen {
			on = j.pluginEnabled == nil || j.pluginEnabled(ctx, c.TenantID, "finance")
			enabled[c.TenantID] = on
		}
		if !on {
			continue
		}
		n, err := j.svc.RecognizeDueRevenue(ctx, c.TenantID, c.CompanyID, now)
		recognised += n
		if err != nil {
			failed++
			logging.InfraEvent(ctx, slog.LevelError, "finance.revenue_recognition.company_failed",
				logging.ErrorAttr(err),
				slog.String("tenant_id", c.TenantID),
				slog.String("company_id", c.CompanyID),
			)
		}
	}
	logging.InfraEvent(ctx, slog.LevelInfo, "finance.revenue_recognition.run_completed",
		slog.Int("lines_recognised", recognised),
		slog.Int("companies_failed", failed),
	)
	if failed > 0 {
		return fmt.Errorf("revenue recognition failed for %d compan(ies)", failed)
	}
	return nil
}
