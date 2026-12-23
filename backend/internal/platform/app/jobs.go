package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// outboundEmailRetention is how long a sent, failed or cancelled mail stays in
// the queue table, so a "did they get it?" question can be answered.
const outboundEmailRetention = 90 * 24 * time.Hour

var allowedScheduledReportFormats = map[string]bool{
	"html": true, "json": true, "csv": true,
}

func validateScheduledReportFormat(format string) error {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" || allowedScheduledReportFormats[f] {
		return nil
	}
	return apperr.BadRequest("unsupported scheduled report format: " + format)
}

// startBackgroundJobs starts session cleanup, backup, retention,
// archival, scheduled reports, event outbox poller, and module-owned jobs.
// Plugin-scoped jobs are registered only when the owning plugin is compiled
// and registered; per-tenant enablement is checked inside the job where applicable.
func startBackgroundJobs(
	ctx context.Context,
	cfg platformcfg.Config,
	db dbpkg.Pool,
	entityRepo repository.EntityRepository,
	eventOutbox *outbox.PostgresOutbox,
	eventBus *events.Bus,
	emailSvc *platformemail.Service,
	jobHealth *jobs.JobHealthStore,
	services *ModuleServices,
	moduleRegistry *ModuleRegistry,
) (*jobs.Runner, error) {
	runner := jobs.NewRunner()

	var (
		nullCompanyHooks []jobs.NullCompanyCleanupHook
		retentionHooks   []jobs.RetentionHook
	)
	if moduleRegistry != nil {
		retentionDeps := pluginkit.RetentionDeps{
			Pool:              db,
			FileRetentionDays: cfg.FileRetentionDays,
		}
		for _, m := range moduleRegistry.Modules() {
			if ncr, ok := m.(pluginkit.NullCompanyCleanupRegistrar); ok {
				ncr.RegisterNullCompanyCleanups(func(hook pluginkit.NullCompanyCleanupHook) {
					if hook != nil {
						nullCompanyHooks = append(nullCompanyHooks, jobs.NullCompanyCleanupHook(hook))
					}
				})
			}
			if rr, ok := m.(pluginkit.RetentionRegistrar); ok {
				rr.RegisterRetentionHooks(retentionDeps, func(hook pluginkit.RetentionHook) {
					if hook.Run != nil {
						retentionHooks = append(retentionHooks, jobs.RetentionHook{
							Name: hook.Name,
							Run:  hook.Run,
						})
					}
				})
			}
		}
	}

	retentionHooks = append(retentionHooks, jobs.RetentionHook{
		Name: "outbound-emails",
		Run: func(ctx context.Context, pool dbpkg.Pool) error {
			return mailqueue.PurgeSettled(ctx, pool, time.Now(), outboundEmailRetention)
		},
	})

	erpMonitorsPub := &jobs.DomainEventPublisher{Bus: eventBus, Outbox: eventOutbox}
	runner.Register("session-cleanup", func(ctx context.Context) {
		jobs.StartSessionCleanup(
			ctx, entityRepo, db, 30*time.Minute, jobHealth, erpMonitorsPub,
			nullCompanyHooks...,
		)
	})

	runner.Register("erp-domain-monitors", func(ctx context.Context) {
		jobs.StartERPMonitorsJob(ctx, db, entityRepo, services.Deps.TxMgr, erpMonitorsPub, time.Hour, jobHealth, jobs.ERPMonitorPluginEnabledFn(services.Deps.IsPluginEnabled))
	})

	registerDatabaseBackup(runner, cfg, db, jobHealth)

	runner.Register("retention", func(ctx context.Context) {
		jobs.StartRetentionJobs(ctx, db, jobs.RetentionConfig{
			AuditRetentionDays:      cfg.AuditRetentionDays,
			FileRetentionDays:       cfg.FileRetentionDays,
			SoftDeleteRetentionDays: cfg.SoftDeleteRetentionDays,
			Interval:                24 * time.Hour,
			ExtraSubjobs:            retentionHooks,
		}, jobHealth)
	})

	runner.Register("archival", func(ctx context.Context) {
		jobs.StartArchivalJob(ctx, db, jobs.ArchivalConfig{
			Enabled:       cfg.ArchivalEnabled,
			Interval:      cfg.ArchivalInterval,
			RetentionDays: cfg.ArchivalRetentionDays,
			Tables:        platformcfg.ParseCSV(cfg.ArchivalTables),
		}, jobHealth)
	})

	if services.Deps.Registry != nil && services.Deps.Registry.Has(plugincaps.CapReportsGeneration) {
		scheduledReportsCfg := jobs.ScheduledReportsConfig{
			Enabled:    cfg.ScheduledReportsEnabled,
			Interval:   cfg.ScheduledReportsInterval,
			ReportType: cfg.ScheduledReportsReportType,
			Format:     "html",
			Recipients: platformcfg.ParseCSV(cfg.ScheduledReportsRecipients),
			TenantID:   cfg.ScheduledReportsTenantID,
			CompanyID:  cfg.ScheduledReportsCompanyID,
		}
		scheduledReportsRunner := &scheduledReportRunner{
			reports:       pluginkit.ReportsGenerationFromRegistry(services.Deps.Registry),
			emailSvc:      emailSvc,
			pluginEnabled: services.Deps.IsPluginEnabled,
			companies:     services.Deps.CRUD,
		}
		runner.Register("scheduled-reports", func(ctx context.Context) {
			jobs.StartScheduledReportsJob(ctx, db, scheduledReportsCfg, scheduledReportsRunner, jobHealth)
		})
	}

	if moduleRegistry != nil {
		jobDeps := pluginkit.BackgroundJobDeps{Pool: db}
		for _, m := range moduleRegistry.Modules() {
			jr, ok := m.(pluginkit.JobRegistrar)
			if !ok {
				continue
			}
			jr.RegisterJobs(jobDeps, func(spec pluginkit.BackgroundJobSpec) {
				if spec.Critical {
					runner.RegisterCritical(spec.Name, spec.Run)
					return
				}
				runner.Register(spec.Name, spec.Run)
			})
		}
	}

	runner.RegisterCritical("mail-queue", services.Deps.Mail.Run)

	// The outbox poller is part of the event-delivery backbone: if it stops,
	// events silently stop flowing. Register as critical so panics self-heal.
	outboxInterval := time.Duration(cfg.OutboxPollIntervalMs) * time.Millisecond
	if outboxInterval <= 0 {
		outboxInterval = 5 * time.Second
	}
	outboxBatch := cfg.OutboxBatchSize
	if outboxBatch <= 0 {
		outboxBatch = 100
	}
	runner.RegisterCritical("outbox-poller", func(ctx context.Context) {
		eventOutbox.RunPoller(ctx, eventBus, outboxInterval, outboxBatch)
	})

	// Start all jobs under the app lifecycle context so a shutdown cancels them.
	runner.Start(ctx)
	return runner, nil
}

// scheduledReportRunner implements jobs.ScheduledReportRunner via CapReportsGeneration.
type scheduledReportRunner struct {
	reports       plugincaps.ReportsGenerationPort
	emailSvc      *platformemail.Service
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	// companies reads the company's time zone: the report covers the
	// company's last 30 calendar days, not UTC's.
	companies companyday.CompanyReader
}

func (r *scheduledReportRunner) Run(ctx context.Context, cfg jobs.ScheduledReportsConfig) error {
	if cfg.TenantID != "" && !r.pluginEnabled(ctx, cfg.TenantID, "reports") {
		return nil
	}
	format := cfg.Format
	if format == "" {
		format = "html"
	}
	if err := validateScheduledReportFormat(format); err != nil {
		return err
	}
	scope := tenant.Scope{
		TenantID:  cfg.TenantID,
		CompanyID: cfg.CompanyID,
		UserID:    "scheduled-report",
		Role:      "tenant_admin",
	}
	ctx = tenant.WithScope(ctx, scope)
	dateTo := companyday.Today(ctx, r.companies, cfg.CompanyID, time.Now())
	dateFrom := dateTo.AddDate(0, 0, -30)
	dateToStr := dateTo.Format("2006-01-02")
	dateFromStr := dateFrom.Format("2006-01-02")

	var data any
	var err error
	reportType := cfg.ReportType
	switch reportType {
	case "trial_balance", "balance_sheet", "profit_loss", "cash_flow":
		var resp *plugincaps.FinancialStatementResponse
		resp, err = r.reports.GenerateStatement(ctx, plugincaps.FinancialStatementRequest{
			CompanyID:   cfg.CompanyID,
			PeriodStart: dateFrom,
			PeriodEnd:   dateTo,
			ReportType:  reportType,
		})
		if resp != nil {
			data = resp.Data
		}
	case "ar_aging", "ap_aging":
		var resp *plugincaps.AgingReportResponse
		resp, err = r.reports.GenerateAgingReport(ctx, plugincaps.AgingReportRequest{
			CompanyID:  cfg.CompanyID,
			AsOfDate:   dateTo,
			ReportType: reportType,
		})
		if resp != nil {
			data = resp.Data
		}
	case "inventory_valuation":
		var resp *plugincaps.InventoryValuationResponse
		resp, err = r.reports.GenerateInventoryValuation(ctx, plugincaps.InventoryValuationRequest{
			CompanyID: cfg.CompanyID,
			AsOfDate:  dateTo,
		})
		if resp != nil {
			data = resp.Data
		}
	case "transaction_report":
		var resp *plugincaps.TransactionReportResponse
		resp, err = r.reports.GenerateTransactionReport(ctx, plugincaps.TransactionReportRequest{
			CompanyID:   cfg.CompanyID,
			PeriodStart: dateFrom,
			PeriodEnd:   dateTo,
		})
		if resp != nil {
			data = map[string]any{"transactions": resp.Transactions, "row_count": resp.RowCount}
		}
	default:
		err = fmt.Errorf("unknown scheduled report type %q", reportType)
	}
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "jobs.scheduled_report.generate_failed",
			logging.ErrorAttr(err),
			slog.String("report_type", cfg.ReportType),
			slog.String(logging.FieldFailureLocation, "app.scheduledReportRunner.Run"),
			slog.String(logging.FieldFailureStep, "generate_report"),
		)
		return fmt.Errorf("generate report %s: %w", cfg.ReportType, err)
	}
	htmlBody := formatReportHTML(cfg.ReportType, dateFromStr, dateToStr, data)
	subject := fmt.Sprintf("Scheduled report: %s (%s to %s)", cfg.ReportType, dateFromStr, dateToStr)
	if len(cfg.Recipients) > 0 && (r.emailSvc == nil || !r.emailSvc.Available()) {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"jobs.scheduled_report.email_not_configured",
			"jobs.reports",
			"send_email",
			errors.New("outbound email is not configured for scheduled reports"),
		)
	}
	// One address that cannot be reached must not cost the others their copy.
	var sendErrs []error
	for _, to := range cfg.Recipients {
		to = strings.TrimSpace(to)
		if to == "" {
			continue
		}
		if err := r.emailSvc.SendRaw(ctx, to, subject, htmlBody); err != nil {
			sendErrs = append(sendErrs, logging.LogInfraErrorAndReturn(
				ctx,
				"jobs.scheduled_report.send_failed",
				"jobs.reports",
				"send_email",
				err,
			))
		}
	}
	return errors.Join(sendErrs...)
}

func formatReportHTML(reportType, dateFrom, dateTo string, data any) string {
	// The JSON is HTML-escaped below, so the encoder need not \u-escape & < >.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(data)
	b := bytes.TrimSpace(buf.Bytes())
	if err != nil {
		ctx := logging.RootContext("reports", "scheduled_html")
		logging.InfraEvent(
			ctx, slog.LevelError, "report.marshal.failed",
			slog.String("report_type", reportType),
			logging.ErrorAttr(err),
		)
		b = []byte("(report data unavailable)")
	}
	// Every interpolated value is admin- or tenant-controlled text.
	inner := fmt.Sprintf(`
    <h1 style="margin:0 0 8px;color:`+platformemail.ColorText+`;font-size:20px;font-weight:600;line-height:1.3">Scheduled report: %s</h1>
    <p style="margin:0 0 16px;color:`+platformemail.ColorMuted+`;font-size:14px;line-height:1.5">Period: %s to %s</p>
    <table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0">
      <tr>
        <td style="background-color:`+platformemail.ColorSurfaceAlt+`;border:1px solid `+platformemail.ColorBorder+`;border-radius:8px;padding:12px">
          <pre style="margin:0;white-space:pre-wrap;word-break:break-word;color:`+platformemail.ColorText+`;font-size:12px;line-height:1.55;font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace">%s</pre>
        </td>
      </tr>
    </table>`, html.EscapeString(reportType), html.EscapeString(dateFrom), html.EscapeString(dateTo), html.EscapeString(string(b)))
	return platformemail.WrapHTML(inner)
}

func registerDatabaseBackup(runner *jobs.Runner, cfg platformcfg.Config, db dbpkg.Pool, jobHealth *jobs.JobHealthStore) {
	if cfg.AppEnv.IsProductionLike() && !cfg.EmbeddedMode {
		runner.Register("backup", func(ctx context.Context) {
			jobs.StartBackupJob(ctx, jobs.BackupConfig{
				DatabaseURL:       cfg.OwnerDSN(),
				BackupDir:         cfg.BackupDir,
				RetentionDays:     cfg.BackupRetentionDays,
				FullInterval:      24 * time.Hour,
				S3Bucket:          cfg.BackupS3Bucket,
				S3Region:          cfg.BackupS3Region,
				S3Prefix:          cfg.BackupS3Prefix,
				S3Endpoint:        cfg.BackupS3Endpoint,
				S3URLStyle:        cfg.BackupS3URLStyle,
				S3AccessKeyID:     cfg.BackupS3AccessKeyID,
				S3SecretAccessKey: cfg.BackupS3SecretAccessKey,
			}, db, jobHealth)
		})
	}

}
