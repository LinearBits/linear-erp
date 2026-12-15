package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

// scanApprovalEscalations escalates the pending approval chain requests of
// the scoped company whose current stage is past its time limit: the stage's
// escalation target joins its approvers (approvalchain.Escalate). A request
// is escalated once per stage, on the first scan after it went overdue.
func scanApprovalEscalations(ctx context.Context, repo entitystore.EntityRepository, now time.Time) bool {
	filters := pagination.IncludeTotal(map[string]any{"status": approvalchain.StatusPending})
	failed := false
	var offset int32
	for {
		rows, total, err := repo.List(ctx, approvalchain.RequestEntity, filters, erpMonitorsPageSize, offset)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.erp_monitors.list_approval_escalations_failed",
				slog.String("job_key", "erp-domain-monitors"),
				logging.ErrorAttr(err),
			)
			return true
		}
		for _, row := range rows {
			patch, ok, err := approvalchain.Escalate(row, now)
			if err == nil && ok {
				var escalated map[string]any
				escalated, err = repo.Update(ctx, approvalchain.RequestEntity, conv.AsString(row["id"]), pinToReadVersion(row, patch))
				switch {
				case apperr.IsConflict(err):
					// Decided or moved on since the scan read it: the next
					// scan looks at it afresh.
					err = nil
				case err == nil:
					if escalated == nil {
						escalated = row
					}
					err = approvalchain.PublishEscalated(ctx, escalated)
				}
			}
			if err != nil {
				failed = true
				logging.InfraEvent(ctx, slog.LevelWarn, "job.erp_monitors.approval_escalation_failed",
					slog.String("approval_id", conv.AsString(row["id"])), logging.ErrorAttr(err))
			}
		}
		offset += erpMonitorsPageSize
		if int64(offset) >= total || len(rows) == 0 {
			break
		}
	}
	return failed
}

// pinToReadVersion makes a scan's write apply only to the row as the scan
// read it. A decision since then moves the version, so a stale escalation or
// reminder cannot overwrite the request's next stage or a decided request.
func pinToReadVersion(row, patch map[string]any) map[string]any {
	if v, ok := row["version"]; ok && v != nil {
		patch["version"] = v
	}
	return patch
}
