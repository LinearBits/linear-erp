package jobs

import (
	"context"
	"log/slog"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"

	"github.com/google/uuid"
)

// ScheduledReportsConfig configures the scheduled report generation and email job.
// When Enabled is false or Recipients is empty, the job no-ops and records health.
type ScheduledReportsConfig struct {
	Enabled    bool
	Interval   time.Duration
	ReportType string   // e.g. "profit_loss", "balance_sheet", "trial_balance"
	Format     string   // output format: html, json, csv
	Recipients []string // email addresses to receive the report
	TenantID   string   // tenant scope for the report (required when enabled)
	CompanyID  string   // optional company scope
}

// ScheduledReportRunner is implemented by the app to generate a report and email it.
// The job calls Run on each tick when config is enabled and has recipients.
type ScheduledReportRunner interface {
	Run(ctx context.Context, cfg ScheduledReportsConfig) error
}

// StartScheduledReportsJob runs a periodic job that invokes the runner to generate
// and email reports. When disabled or recipients empty, the runner is not called
// but health is still recorded so readiness can report the job.
func StartScheduledReportsJob(
	ctx context.Context,
	db dbpkg.Pool,
	cfg ScheduledReportsConfig,
	runner ScheduledReportRunner,
	health *JobHealthStore,
) {
	if cfg.Interval <= 0 {
		cfg.Interval = 24 * time.Hour
	}

	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.scheduled_reports.loop_started",
		slog.String("job_key", "scheduled_reports"),
		slog.Bool("enabled", cfg.Enabled),
		slog.String("interval", cfg.Interval.String()),
		slog.String("report_type", cfg.ReportType),
		slog.Int("recipients_count", len(cfg.Recipients)),
	)

	runOnce := func() {
		runID := uuid.New().String()
		log := logging.L(ctx).With("run_id", runID, "job", "scheduled_reports")
		started := time.Now()
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.scheduled_reports.started",
			slog.String("job_key", "scheduled_reports"),
			slog.String("run_id", runID),
		)
		if err := runScheduledReportsPass(ctx, cfg, runner, log); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.scheduled_reports.failed",
				slog.String("job_key", "scheduled_reports"),
				slog.String("run_id", runID),
				logging.ErrorAttr(err),
				slog.Duration("duration", time.Since(started)),
			)
			observability.RecordBackgroundJobFailure("scheduled_reports")
			if health != nil {
				health.RecordFailure("scheduled-reports")
			}
			return
		}
		if health != nil {
			health.RecordSuccess("scheduled-reports")
		}
		elapsed := time.Since(started)
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.scheduled_reports.completed",
			slog.String("job_key", "scheduled_reports"),
			slog.String("run_id", runID),
			slog.Duration("duration", elapsed),
			slog.Int64("latency_ms", elapsed.Milliseconds()),
		)
	}
	// One replica per tick, or every replica would email the same report:
	// they all fire on the same grid and the runner holds the lock past it.
	onAlignedTicks(ctx, cfg.Interval, func(fireAt time.Time) {
		recoverTick(ctx, "job.scheduled_reports.tick", func() {
			if _, err := withJobLock(ctx, db, "scheduled-reports", AdvisoryLockKeyScheduledReports, func(lockCtx context.Context) {
				runOnce()
				holdTickLock(lockCtx, db, fireAt, cfg.Interval)
			}); err != nil {
				recordJobLockFailure(ctx, "scheduled-reports", err, health)
			}
		})
	})
	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.scheduled_reports.stopped",
		slog.String("job_key", "scheduled_reports"),
	)
}

func skipScheduledReport(ctx context.Context, event string) error {
	logging.InfraEvent(
		ctx, slog.LevelDebug, event,
		slog.String("job_key", "scheduled_reports"),
	)
	return nil
}

func runScheduledReportsPass(
	ctx context.Context,
	cfg ScheduledReportsConfig,
	runner ScheduledReportRunner,
	log *slog.Logger,
) error {
	if !cfg.Enabled {
		return skipScheduledReport(ctx, "job.scheduled_reports.skipped_disabled")
	}
	if len(cfg.Recipients) == 0 {
		return skipScheduledReport(ctx, "job.scheduled_reports.skipped_no_recipients")
	}
	if cfg.TenantID == "" {
		return skipScheduledReport(ctx, "job.scheduled_reports.skipped_no_tenant")
	}
	if runner == nil {
		return skipScheduledReport(ctx, "job.scheduled_reports.skipped_no_runner")
	}
	return runner.Run(ctx, cfg)
}
