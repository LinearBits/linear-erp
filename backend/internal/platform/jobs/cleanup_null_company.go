package jobs

import (
	"context"
	"log/slog"
	"strings"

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

// NullCompanyCleanupHook runs a suite-owned cleanup/warning pass under
// tenant.BypassContext for rows where company_id is NULL. It returns true when
// any query failed.
type NullCompanyCleanupHook func(ctx context.Context, db dbpkg.Pool) bool

// runSessionCleanupNullCompany cleans expired user_sessions where company_id is
// NULL and delegates suite-owned null-company tables (such as POS cashier
// sessions) to hooks injected by the composition root.
func runSessionCleanupNullCompany(ctx context.Context, db dbpkg.Pool, log *slog.Logger, hooks ...NullCompanyCleanupHook) bool {
	if db == nil {
		return false
	}
	// user_sessions is under FORCE ROW LEVEL SECURITY and the job context names
	// no tenant, so without the bypass every statement below matches no row.
	// Each per-tenant statement still names its tenant.
	ctx = tenant.BypassContext(ctx)

	rows, err := db.Query(ctx, `
SELECT DISTINCT tenant_id
  FROM user_sessions
 WHERE company_id IS NULL
   AND deleted_at IS NULL
   AND tenant_id IS NOT NULL
`)
	if err != nil {
		logNullCompanyWarn(ctx, "job.session_cleanup.null_company.list_tenants_failed", err)
		return true
	}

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
	for _, hook := range hooks {
		if hook != nil {
			hadFailures = hook(ctx, db) || hadFailures
		}
	}
	return hadFailures
}

func cleanupNullCompanyForTenant(ctx context.Context, db dbpkg.Pool, _ *slog.Logger, tenantID string) bool {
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
		return true
	}
	if tag.RowsAffected() > 0 {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.session_cleanup.null_company.expired_user_sessions_removed",
			slog.String("job_key", "session-cleanup"),
			slog.String("tenant_id", tenantID),
			slog.Int64("deleted", tag.RowsAffected()),
		)
	}
	return false
}
