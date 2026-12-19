package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/google/uuid"
)

const sessionCleanupPageSize int32 = 500

// runSessionCleanupForAllScopes lists every tenant and company (including archived),
// then runs session/settings cleanup under tenant.WithScope for each pair so
// EntityRepository scope validation matches HTTP callers.
func runSessionCleanupForAllScopes(ctx context.Context, repo entitystore.EntityRepository, log *slog.Logger, eventPub *DomainEventPublisher) bool {
	hadFailures := false
	listFilters := pagination.IncludeTotal(map[string]any{"include_archived": true})

	var tenantOffset int32
	for {
		tenants, tenantTotal, err := repo.List(ctx, "Tenant", listFilters, sessionCleanupPageSize, tenantOffset)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.session_cleanup.list_tenants_failed",
				slog.String("job_key", "session-cleanup"),
				logging.ErrorAttr(err),
			)
			return true
		}
		for _, row := range tenants {
			tid := conv.AsString(row["id"])
			if tid == "" {
				continue
			}
			tctx := tenant.WithScope(ctx, tenant.Scope{TenantID: tid})
			var companyOffset int32
			for {
				companies, companyTotal, err := repo.List(
					tctx,
					"Company",
					listFilters,
					sessionCleanupPageSize,
					companyOffset,
				)
				if err != nil {
					logging.InfraEvent(
						ctx, slog.LevelWarn, "job.session_cleanup.list_companies_failed",
						slog.String("job_key", "session-cleanup"),
						slog.String("tenant_id", tid),
						logging.ErrorAttr(err),
					)
					hadFailures = true
					break
				}
				for _, crow := range companies {
					cid := conv.AsString(crow["id"])
					if cid == "" {
						continue
					}
					scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tid, CompanyID: cid})
					hadFailures = cleanExpiredSessions(scoped, repo, log, eventPub) || hadFailures
					hadFailures = cleanLongRunningSessions(scoped, repo, log) || hadFailures
				}
				companyOffset += sessionCleanupPageSize
				if int64(companyOffset) >= companyTotal || len(companies) == 0 {
					break
				}
			}
		}
		tenantOffset += sessionCleanupPageSize
		if int64(tenantOffset) >= tenantTotal || len(tenants) == 0 {
			break
		}
	}
	return hadFailures
}

// StartSessionCleanup runs a periodic background job that removes expired user
// sessions and reports long-running cashier sessions. If health is non-nil, it
// records the outcome of each tick.
// db may be nil (e.g. in tests); when set, rows with NULL company_id are cleaned via SQL.
func StartSessionCleanup(
	ctx context.Context,
	repo entitystore.EntityRepository,
	db dbpkg.Pool,
	interval time.Duration,
	health *JobHealthStore,
	eventPub *DomainEventPublisher,
	nullCompanyHooks ...NullCompanyCleanupHook,
) {
	// Per-run timeout prevents a slow DB from hanging the cleanup job indefinitely.
	runTimeout := interval * 4
	if runTimeout <= 0 || runTimeout > 2*time.Hour {
		runTimeout = 30 * time.Minute
	}

	runOnce := func() {
		runSessionCleanupTick(ctx, db, health, runTimeout, withJobLock, func(
			runCtx context.Context,
			log *slog.Logger,
		) bool {
			hadFailures := runSessionCleanupForAllScopes(runCtx, repo, log, eventPub)
			return runSessionCleanupNullCompany(runCtx, db, log, nullCompanyHooks...) || hadFailures
		})
	}

	RunPeriodic(ctx, "session-cleanup", interval, "job.session_cleanup.loop_started", "job.session_cleanup.stopped", runOnce)
}

func runSessionCleanupTick(
	ctx context.Context,
	db dbpkg.Pool,
	health *JobHealthStore,
	runTimeout time.Duration,
	lock jobLockRunner,
	cleanup func(context.Context, *slog.Logger) bool,
) {
	var (
		runID       string
		started     time.Time
		hadFailures bool
	)
	ran, lockErr := lock(ctx, db, "session-cleanup", advisoryLockKeyCleanup, func(lockCtx context.Context) {
		runID = uuid.New().String()
		log := logging.L(lockCtx).With("run_id", runID, "job", "session-cleanup")
		started = time.Now()
		logging.InfraEvent(
			lockCtx, slog.LevelInfo, "job.session_cleanup.started",
			slog.String("job_key", "session-cleanup"),
			slog.String("run_id", runID),
		)
		runCtx, cancel := context.WithTimeout(lockCtx, runTimeout)
		defer cancel()
		hadFailures = cleanup(runCtx, log)
	})
	if lockErr != nil {
		recordJobLockFailure(ctx, "session-cleanup", lockErr, health)
		return
	}
	if !ran {
		return
	}
	if health != nil {
		if hadFailures {
			health.RecordFailure("session-cleanup")
		} else {
			health.RecordSuccess("session-cleanup")
		}
	}
	elapsed := time.Since(started)
	logging.InfraEvent(
		ctx, slog.LevelInfo, "job.session_cleanup.completed",
		slog.String("job_key", "session-cleanup"),
		slog.String("run_id", runID),
		slog.Duration("duration", elapsed),
		slog.Int64("latency_ms", elapsed.Milliseconds()),
		slog.Bool("had_failures", hadFailures),
	)
}
