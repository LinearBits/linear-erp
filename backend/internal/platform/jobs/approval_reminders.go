package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

// approvalReminderStore is what the reminder scan reads and writes: the
// company's approval requests and its workflow settings (the entity
// repository satisfies it).
type approvalReminderStore interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	Update(ctx context.Context, entity string, id string, payload map[string]any) (map[string]any, error)
}

// scanApprovalReminders applies the scoped company's approval time limits
// (Settings > Workflow): a request pending longer than its expiry is
// rejected (approvalchain.ExpireRequest, so its record moves as on any
// rejection), and the approvers of one pending longer than the reminder
// interval since its stage started, or since the last reminder, are reminded
// (approval.reminded). Both are off by default. A till request a cashier
// sent to a supervisor's device (POSApproval) is left alone: the till drops
// it after its own few minutes, so nobody is reminded of a stale one.
func scanApprovalReminders(ctx context.Context, repo approvalReminderStore, now time.Time) bool {
	settings, err := workflowsettings.Load(ctx, repo, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "job.erp_monitors.approval_reminder_settings_failed", logging.ErrorAttr(err))
		return true
	}
	remindEvery := time.Duration(settings.ApprovalReminderHours) * time.Hour
	expireAfter := time.Duration(settings.ApprovalExpiryDays) * 24 * time.Hour
	if remindEvery <= 0 && expireAfter <= 0 {
		return false
	}
	failed := false
	filters := pagination.IncludeTotal(map[string]any{"status": approvalchain.StatusPending})
	var offset int32
	for {
		rows, total, err := repo.List(ctx, approvalchain.RequestEntity, filters, erpMonitorsPageSize, offset)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.erp_monitors.list_approval_reminders_failed",
				slog.String("job_key", "erp-domain-monitors"),
				logging.ErrorAttr(err),
			)
			return true
		}
		expired := 0
		for _, row := range rows {
			if conv.AsString(row["entity_type"]) == approvalchain.POSApprovalEntity {
				continue
			}
			id := conv.AsString(row["id"])
			switch {
			case expireAfter > 0 && !approvalchain.SubmittedAt(row).IsZero() && !now.Before(approvalchain.SubmittedAt(row).Add(expireAfter)):
				reason := fmt.Sprintf("No decision within %d days, so the request was rejected automatically.", settings.ApprovalExpiryDays)
				err = approvalchain.ExpireRequest(ctx, id, reason)
				if err == nil {
					expired++
				}
			case approvalchain.ReminderDue(row, remindEvery, now):
				var reminded map[string]any
				reminded, err = repo.Update(ctx, approvalchain.RequestEntity, id, pinToReadVersion(row, approvalchain.RemindedPatch(row, now)))
				switch {
				case apperr.IsConflict(err):
					err = nil
				case err == nil:
					if reminded == nil {
						reminded = row
					}
					err = approvalchain.PublishReminded(ctx, reminded)
				}
			default:
				err = nil
			}
			if err != nil {
				failed = true
				logging.InfraEvent(ctx, slog.LevelWarn, "job.erp_monitors.approval_reminder_failed",
					slog.String("approval_id", id), logging.ErrorAttr(err))
			}
		}
		// A rejected request leaves the pending list: the next page starts
		// that many rows earlier.
		offset += erpMonitorsPageSize - int32(expired)
		if int64(offset) >= total || len(rows) == 0 {
			break
		}
	}
	return failed
}
