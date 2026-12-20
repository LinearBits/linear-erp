package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

// scanApprovalEscalations escalates the pending approval chain requests of
// the scoped company whose current stage is past its time limit: the stage's
// escalation target joins its approvers (approvalchain.Escalate). A request
// is escalated once per stage, on the first scan after it went overdue.
func scanApprovalEscalations(ctx context.Context, repo entitystore.EntityRepository, txs dbpkg.TxManager, now time.Time) bool {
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
				err = updateAndPublish(ctx, repo, txs, row, patch, approvalchain.PublishEscalated)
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

// approvalUpdater is the write a scan needs of the entity repository.
type approvalUpdater interface {
	Update(ctx context.Context, entity string, id string, payload map[string]any) (map[string]any, error)
}

// updateAndPublish applies a scan's patch to the request it read and publishes
// the result, in one transaction: a request marked as notified whose event was
// lost would never be notified again. A request decided or moved on since the
// scan read it is left for the next scan.
func updateAndPublish(ctx context.Context, repo approvalUpdater, txs dbpkg.TxManager, row, patch map[string]any, publish func(context.Context, map[string]any) error) error {
	pinned := pinToReadVersion(row, patch)
	write := func(ctx context.Context, _ dbpkg.Tx) error {
		updated, err := repo.Update(ctx, approvalchain.RequestEntity, conv.AsString(row["id"]), pinned)
		if err != nil {
			return err
		}
		if updated == nil {
			updated = row
		}
		return publish(ctx, updated)
	}
	var err error
	if txs == nil {
		err = write(ctx, nil)
	} else {
		err = txs.WithTx(ctx, write)
	}
	if apperr.IsConflict(err) {
		return nil
	}
	return err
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
