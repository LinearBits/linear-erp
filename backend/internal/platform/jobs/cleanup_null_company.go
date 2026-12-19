package jobs

import (
	"context"
	"log/slog"
	"strings"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func logNullCompanyWarn(ctx context.Context, event string, err error) {
	logging.InfraEvent(
		ctx, slog.LevelWarn, event,
		slog.String("job_key", "session-cleanup"),
		logging.ErrorAttr(err),
	)
}

func logNullCompanyTenantWarn(ctx context.Context, event, tenantID string, err error) {
	logging.InfraEvent(
		ctx, slog.LevelWarn, event,
		slog.String("job_key", "session-cleanup"),
		slog.String("tenant_id", tenantID),
		logging.ErrorAttr(err),
	)
}

// runSessionCleanupNullCompany cleans tenant-scoped rows where company_id is NULL
// (e.g. auth TrackSession without company). EntityRepository requires company scope,
// so this path uses SQL matching the same rules as the scoped cleaners.
func runSessionCleanupNullCompany(ctx context.Context, db dbpkg.Pool, log *slog.Logger) bool {
	if db == nil {
		return false
	}
	// user_sessions and cashier_sessions are under FORCE ROW LEVEL SECURITY and
	// the job context names no tenant, so without the bypass every statement
	// below matches no row. Each per-tenant statement still names its tenant.
	ctx = tenant.BypassContext(ctx)

	rows, err := db.Query(ctx, `
SELECT DISTINCT tenant_id
FROM (
	SELECT tenant_id FROM user_sessions
	 WHERE company_id IS NULL AND deleted_at IS NULL AND tenant_id IS NOT NULL
	UNION
	SELECT tenant_id FROM cashier_sessions
	 WHERE company_id IS NULL AND deleted_at IS NULL AND tenant_id IS NOT NULL
) t
`)
	if err != nil {
		logNullCompanyWarn(ctx, "job.session_cleanup.null_company.list_tenants_failed", err)
		return true
	}
	defer rows.Close()

	var tenantIDs []string
	hadFailures := false
	for rows.Next() {
		var tid string
		if err := rows.Scan(&tid); err != nil {
			logNullCompanyWarn(ctx, "job.session_cleanup.null_company.scan_tenant_failed", err)
			hadFailures = true
			continue
		}
		if tid = strings.TrimSpace(tid); tid != "" {
			tenantIDs = append(tenantIDs, tid)
		}
	}
	if err := rows.Err(); err != nil {
		logNullCompanyWarn(ctx, "job.session_cleanup.null_company.tenant_rows_err", err)
		hadFailures = true
	}
	// Close the listing cursor before running per-tenant statements so we never
	// hold two pool connections (or deadlock on a single-connection pool).
	rows.Close()

	for _, tid := range tenantIDs {
		hadFailures = cleanupNullCompanyForTenant(ctx, db, log, tid) || hadFailures
	}
	return hadFailures
}

func cleanupNullCompanyForTenant(ctx context.Context, db dbpkg.Pool, log *slog.Logger, tenantID string) bool {
	hadFailures := false
	now := time.Now().UTC()

	tag, err := db.Exec(ctx, `
UPDATE user_sessions
   SET deleted_at = NOW(), updated_at = NOW()
 WHERE tenant_id = $1
   AND company_id IS NULL
   AND deleted_at IS NULL
   AND status = 'expired'
`, tenantID)
	if err != nil {
		logNullCompanyTenantWarn(ctx, "job.session_cleanup.null_company.expired_user_sessions_failed", tenantID, err)
		hadFailures = true
	} else if tag.RowsAffected() > 0 {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.session_cleanup.null_company.expired_user_sessions_removed",
			slog.String("job_key", "session-cleanup"),
			slog.String("tenant_id", tenantID),
			slog.Int64("deleted", tag.RowsAffected()),
		)
	}

	var warnCount int64
	err = db.QueryRow(ctx, `
SELECT COUNT(*) FROM cashier_sessions
 WHERE tenant_id = $1
   AND company_id IS NULL
   AND deleted_at IS NULL
   AND status = 'open'
   AND COALESCE(opened_at, created_at) <= $2
`, tenantID, now.Add(-longRunningSessionWarn)).Scan(&warnCount)
	if err != nil {
		logNullCompanyTenantWarn(ctx, "job.session_cleanup.null_company.warn_count_failed", tenantID, err)
		hadFailures = true
	} else if warnCount > 0 {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.session_cleanup.null_company.long_running_cashier",
			slog.String("job_key", "session-cleanup"),
			slog.String("tenant_id", tenantID),
			slog.Int64("count", warnCount),
		)
	}

	return hadFailures
}
