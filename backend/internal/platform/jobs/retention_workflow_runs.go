package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

// Workflow run history retention (Settings > Workflow, "Keep run history"):
// a company that chose a window has its finished runs older than it deleted,
// with their step data, waits and feedback (ON DELETE CASCADE). A company
// that chose nothing keeps every run. A run still going or waiting is never
// deleted, whatever its age. The purge is per company: each company's own
// value governs only its own runs.

// workflowRunPurgeBatch bounds one DELETE so a large backlog never holds a
// long lock on workflow_executions.
const workflowRunPurgeBatch = 1000

// finishedRunStatuses are the run statuses that end a run.
var finishedRunStatuses = []string{"completed", "error", "cancelled", "exhausted", "skipped"}

type workflowRunRetention struct {
	tenantID, companyID string
	days                int
}

// workflowRunRetentions lists the companies that keep run history for a
// limited time, with their window. An unreadable value keeps every run.
func workflowRunRetentions(ctx context.Context, db dbpkg.Pool) ([]workflowRunRetention, error) {
	rows, err := db.Query(ctx, `
		SELECT tenant_id::text, company_id, setting_value
		FROM system_settings
		WHERE deleted_at IS NULL
		  AND category = $1
		  AND setting_key = $2
		  AND tenant_id IS NOT NULL
		  AND coalesce(company_id, '') <> ''`,
		workflowsettings.Category, workflowsettings.KeyRunHistoryRetentionDays)
	if err != nil {
		return nil, fmt.Errorf("list workflow run retention settings: %w", err)
	}
	defer rows.Close()
	var out []workflowRunRetention
	for rows.Next() {
		var r workflowRunRetention
		var raw []byte
		if err := rows.Scan(&r.tenantID, &r.companyID, &raw); err != nil {
			return nil, fmt.Errorf("read workflow run retention setting: %w", err)
		}
		s := workflowsettings.Defaults()
		s.Apply(workflowsettings.KeyRunHistoryRetentionDays, workflowsettings.DecodeValue(json.RawMessage(raw)))
		if s.RunHistoryRetentionDays > 0 {
			r.days = s.RunHistoryRetentionDays
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

// purgeWorkflowRunHistory deletes each company's finished runs older than its
// chosen window. One company's failure does not stop the others.
func purgeWorkflowRunHistory(ctx context.Context, db dbpkg.Pool, now time.Time) error {
	retentions, err := workflowRunRetentions(ctx, db)
	if err != nil {
		logRetentionWarn(ctx, "job.retention.workflow_runs_settings_failed", err)
		return err
	}
	var failures []string
	for _, r := range retentions {
		cutoff := now.UTC().AddDate(0, 0, -r.days)
		deleted, err := purgeCompanyWorkflowRuns(ctx, db, r, cutoff)
		if err != nil {
			logRetentionWarn(ctx, "job.retention.workflow_runs_purge_failed", err)
			failures = append(failures, r.companyID)
			continue
		}
		if deleted > 0 {
			logging.InfraEvent(
				ctx, slog.LevelInfo, "job.retention.workflow_runs_purged",
				slog.String("job_key", "retention"),
				slog.String("tenant_id", r.tenantID),
				slog.String("company_id", r.companyID),
				slog.Int64("deleted", deleted),
				slog.String("cutoff", cutoff.Format(time.DateOnly)),
			)
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("purge workflow runs of companies %s", strings.Join(failures, ", "))
	}
	return nil
}

func purgeCompanyWorkflowRuns(ctx context.Context, db dbpkg.Pool, r workflowRunRetention, cutoff time.Time) (int64, error) {
	var total int64
	for {
		tag, err := db.Exec(ctx, `
			DELETE FROM workflow_executions
			WHERE id IN (
				SELECT id FROM workflow_executions
				WHERE tenant_id = $1::uuid
				  AND company_id = $2
				  AND status = ANY($3)
				  AND coalesce(ended_at, updated_at, created_at) < $4
				LIMIT $5
			)`, r.tenantID, r.companyID, finishedRunStatuses, cutoff, workflowRunPurgeBatch)
		if err != nil {
			return total, fmt.Errorf("delete old runs of company %s: %w", r.companyID, err)
		}
		total += tag.RowsAffected()
		if tag.RowsAffected() < workflowRunPurgeBatch {
			return total, nil
		}
	}
}
