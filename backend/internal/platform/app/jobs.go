package app

import (
	"context"
	"errors"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/mailallowance"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
)

// outboundEmailRetention is how long a sent, failed or cancelled mail stays in
// the queue table, so a "did they get it?" question can be answered.
const outboundEmailRetention = 90 * 24 * time.Hour

// monitorEvents is where the monitors announce what they change by themselves,
// such as a membership that ended. It puts a change to the company's rules
// first, as every module's outbox does.
func monitorEvents(bus *events.Bus, services *ModuleServices) *jobs.DomainEventPublisher {
	return &jobs.DomainEventPublisher{Bus: bus, Outbox: services.Deps.Outbox}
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
	if err := jobs.Hold(cfg.JobsOnHold); err != nil {
		return nil, err
	}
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
			return errors.Join(
				mailqueue.PurgeSettled(ctx, pool, time.Now(), outboundEmailRetention),
				mailallowance.Purge(ctx, pool, time.Now(), outboundEmailRetention),
				textqueue.PurgeSettled(ctx, pool, time.Now(), outboundEmailRetention),
				companytext.PurgeDays(ctx, pool, time.Now(), outboundEmailRetention),
				onlinepay.PurgeEvents(tenant.BypassContext(ctx), pool, time.Now(), outboundEmailRetention),
			)
		},
	})

	erpMonitorsPub := monitorEvents(eventBus, services)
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
	runner.RegisterCritical("text-queue", services.Deps.Texts.Run)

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
