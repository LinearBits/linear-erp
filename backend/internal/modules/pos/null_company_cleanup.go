package pos

import (
	"context"
	"log/slog"
	"strings"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const longRunningCashierSessionWarn = 8 * time.Hour

// ReportNullCompanyLongRunningCashierSessions logs long-running open cashier
// sessions whose company_id is NULL (called under tenant.BypassContext by the
// platform session-cleanup job).
func ReportNullCompanyLongRunningCashierSessions(ctx context.Context, db dbpkg.Pool) bool {
	if db == nil {
		return false
	}
	rows, err := db.Query(ctx, `
SELECT DISTINCT tenant_id
  FROM cashier_sessions
 WHERE company_id IS NULL
   AND deleted_at IS NULL
   AND tenant_id IS NOT NULL`)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "job.session_cleanup.null_company.list_cashier_tenants_failed",
			slog.String("job_key", "session-cleanup"), logging.ErrorAttr(err))
		return true
	}
	var tenantIDs []string
	hadFailures := false
	for rows.Next() {
		var tid string
		if err := rows.Scan(&tid); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "job.session_cleanup.null_company.scan_cashier_tenant_failed",
				slog.String("job_key", "session-cleanup"), logging.ErrorAttr(err))
			hadFailures = true
			continue
		}
		if tid = strings.TrimSpace(tid); tid != "" {
			tenantIDs = append(tenantIDs, tid)
		}
	}
	if err := rows.Err(); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "job.session_cleanup.null_company.cashier_tenant_rows_err",
			slog.String("job_key", "session-cleanup"), logging.ErrorAttr(err))
		hadFailures = true
	}
	rows.Close()

	cutoff := time.Now().UTC().Add(-longRunningCashierSessionWarn)
	for _, tid := range tenantIDs {
		var warnCount int64
		err := db.QueryRow(ctx, `
SELECT COUNT(*) FROM cashier_sessions
 WHERE tenant_id = $1
   AND company_id IS NULL
   AND deleted_at IS NULL
   AND status = 'open'
   AND COALESCE(opened_at, created_at) <= $2`, tid, cutoff).Scan(&warnCount)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "job.session_cleanup.null_company.warn_count_failed",
				slog.String("job_key", "session-cleanup"),
				slog.String("tenant_id", tid),
				logging.ErrorAttr(err))
			hadFailures = true
		} else if warnCount > 0 {
			logging.InfraEvent(ctx, slog.LevelInfo, "job.session_cleanup.null_company.long_running_cashier",
				slog.String("job_key", "session-cleanup"),
				slog.String("tenant_id", tid),
				slog.Int64("count", warnCount))
		}
	}
	return hadFailures
}
