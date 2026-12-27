package workflow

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

// workflowRunPurgeBatch bounds one DELETE so a large backlog never holds a
// long lock on the run tables.
const workflowRunPurgeBatch = 1000

var finishedRunStatuses = []string{"completed", "error", "cancelled", "exhausted", "skipped"}

type workflowRunRetention struct {
	tenantID, companyID string
	days                int
}

func loadWorkflowRunRetentions(ctx context.Context, db dbpkg.Pool) ([]workflowRunRetention, error) {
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

// PurgeRunHistory deletes each company's finished workflow runs, and the kept
// decisions of its rules, that are older than its configured retention window.
// Runs still active or waiting are never deleted.
func PurgeRunHistory(ctx context.Context, db dbpkg.Pool, now time.Time) error {
	if db == nil {
		return nil
	}
	retentions, err := loadWorkflowRunRetentions(ctx, db)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "job.retention.workflow_runs_settings_failed",
			slog.String("job_key", "retention"), logging.ErrorAttr(err))
		return err
	}
	var failures []string
	for _, r := range retentions {
		cutoff := now.UTC().AddDate(0, 0, -r.days)
		deleted, err := purgeCompanyWorkflowRuns(ctx, db, r, cutoff)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "job.retention.workflow_runs_purge_failed",
				slog.String("job_key", "retention"), logging.ErrorAttr(err))
			failures = append(failures, r.companyID)
			continue
		}
		if deleted > 0 {
			logging.InfraEvent(ctx, slog.LevelInfo, "job.retention.workflow_runs_purged",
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

const (
	purgeWorkflowRuns = `
		DELETE FROM workflow_executions
		WHERE id IN (
			SELECT id FROM workflow_executions
			WHERE tenant_id = $1::uuid
			  AND company_id = $2
			  AND status = ANY($5)
			  AND coalesce(ended_at, updated_at, created_at) < $3
			LIMIT $4
		)`
	purgeRuleRuns = `
		DELETE FROM logic_executions
		WHERE id IN (
			SELECT id FROM logic_executions
			WHERE tenant_id = $1::uuid
			  AND company_id = $2
			  AND created_at < $3
			LIMIT $4
		)`
)

func purgeCompanyWorkflowRuns(ctx context.Context, db dbpkg.Pool, r workflowRunRetention, cutoff time.Time) (int64, error) {
	runs, err := purgeInBatches(ctx, db, purgeWorkflowRuns, r, cutoff, finishedRunStatuses)
	if err != nil {
		return runs, err
	}
	decisions, err := purgeInBatches(ctx, db, purgeRuleRuns, r, cutoff)
	return runs + decisions, err
}

func purgeInBatches(ctx context.Context, db dbpkg.Pool, query string, r workflowRunRetention, cutoff time.Time, more ...any) (int64, error) {
	var total int64
	for {
		tag, err := db.Exec(ctx, query, append([]any{r.tenantID, r.companyID, cutoff, workflowRunPurgeBatch}, more...)...)
		if err != nil {
			return total, fmt.Errorf("delete old runs of company %s: %w", r.companyID, err)
		}
		total += tag.RowsAffected()
		if tag.RowsAffected() < workflowRunPurgeBatch {
			return total, nil
		}
	}
}
