package service

import (
	"context"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) ApproveStockCount(ctx context.Context, req types.ApproveStockCountRequest) (*types.ApproveStockCountResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ApproveStockCount")
	defer span.End()
	if req.StockCountID == "" {
		return nil, apperr.Validation("stock_count_id is required")
	}

	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	approvedBy := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if approvedBy == "" {
		return nil, apperr.Unauthorized("authenticated user is required to approve a stock count")
	}
	// Approving is the supervisor's step (stockcount:approve, the grant that
	// also shows the expected quantities of a blind count). It posts the
	// variances as stock adjustments, so it is held to the same role limits
	// as adjustStock.
	if err := s.auth.CheckPermission(ctx, "stockcount", plugincaps.ActionApprove); err != nil {
		return nil, err
	}
	limits, limErr := s.auth.CheckPermissionWithLimits(ctx, "stocklevel", plugincaps.ActionEdit)
	if limErr != nil {
		return nil, limErr
	}
	if !limits.CanAdjustStock {
		return nil, apperr.Forbidden("no permission to adjust stock; a manager must approve this count")
	}
	if limits, limErr = s.withCompanyAdjustmentLimit(ctx, resolved, limits); limErr != nil {
		return nil, limErr
	}

	asked, err := s.postStockCount(ctx, resolved, req.StockCountID, approvedBy, &limits)
	if err != nil {
		if apperr.IsBadRequest(err) || apperr.IsForbidden(err) || apperr.IsNotFound(err) || apperr.IsConflict(err) {
			return nil, err
		}
		return nil, s.LogInfraError(ctx, "stock_count.approve", err)
	}
	if asked.needed {
		return &types.ApproveStockCountResponse{
			StockCountID: req.StockCountID,
			Status:       stockAdjustmentPendingApproval,
			ApprovalNote: asked.note(),
		}, nil
	}
	return &types.ApproveStockCountResponse{
		StockCountID: req.StockCountID,
		Status:       "approved",
		ApprovedBy:   approvedBy,
	}, nil
}

// postStockCount applies a completed count: its variances move stock at the
// products' average cost, their value is booked against the inventory
// adjustment account, and the count becomes approved by approvedBy. limits
// are the direct approver's role limits; nil when an approval request decided
// the count, or the approval rule asks nobody about it. A direct approval a rule
// of the company's own wants more approval for leaves the count as it is and
// returns what it now waits for. It joins the caller's transaction.
func (s *DefaultService) postStockCount(ctx context.Context, resolved tenant.ResolvedScope, countID, approvedBy string, limits *plugincaps.RoleLimits) (policyApproval, error) {
	repo := s.deps.CRUD
	var asked policyApproval
	err := db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		// The count is read under a row lock: two approvals racing must not
		// both post the variances.
		locked, _, lockErr := repo.ListForUpdate(txCtx, "StockCount", scopedEntityFilter(resolved, countID), 1, 0)
		if lockErr != nil {
			return lockErr
		}
		if len(locked) == 0 || !stockCountInScope(locked[0], resolved) {
			return apperr.NotFound("stock_count", countID)
		}
		count := locked[0]
		status := strings.ToLower(strings.TrimSpace(conv.AsString(count["status"])))
		if !stockCountApprovableStatus(status) {
			return apperr.Validation("stock count is not approvable in status " + status)
		}
		if limits != nil {
			if err := s.refuseChainedStockCountDecision(txCtx, countID); err != nil {
				return err
			}
		}
		warehouseID := conv.AsString(count["warehouse_id"])
		if warehouseID == "" {
			return apperr.Validation("stock count is missing warehouse_id")
		}
		number := conv.AsString(count["count_number"])
		items, err := loadStockCountItems(txCtx, repo, countID, resolved)
		if err != nil {
			return err
		}
		posting, err := s.stockCountPosting(txCtx, resolved, items, warehouseID)
		if err != nil {
			return err
		}
		lines := posting.variances
		if err := refuseSupersededStockCount(txCtx, resolved, countID, warehouseID, posting.lines); err != nil {
			return err
		}
		if err := s.refuseCountedLater(txCtx, resolved, countID, posting.lines, false); err != nil {
			return err
		}
		if err := s.refuseLateEntries(txCtx, resolved, warehouseID, items, posting.lines); err != nil {
			return err
		}
		asked, err = s.checkStockCountAdjustmentPolicy(txCtx, posting.judged, tenant.FromContext(txCtx).Role, limits)
		if err != nil {
			return err
		}
		if limits == nil {
			asked = policyApproval{}
		} else if asked, err = s.awaitPolicyApproval(txCtx, resolved, count, items, posting, asked); err != nil || asked.needed {
			return err
		}
		now := time.Now()
		if len(posting.lines) > 0 {
			if err := s.moveCountedSerials(txCtx, resolved, posting, "Stock count "+number, now); err != nil {
				return err
			}
			// One batch shares a single idempotency check for this count; each
			// line moves (and is booked) at the average cost read under the
			// product's cost lock.
			moved, err := s.AtomicStockUpdate(txCtx, types.AtomicStockUpdateRequest{
				Items:           posting.lines,
				MovementType:    "adjustment",
				Reason:          "Stock count",
				ReferenceType:   stockCountReference,
				ReferenceID:     countID,
				ReferenceNumber: number,
				SerialsLocked:   true,
			})
			if err != nil {
				return err
			}
			if err := s.postStockAdjustmentJournal(txCtx, resolved, "stock-count:"+countID, "stock_count", countID,
				inventoryAdjustmentAccount, "Stock count "+number+" variances", movedStockLines(lines, moved.UpdatedItems), nil); err != nil {
				return err
			}
		}
		approved, err := repo.Update(txCtx, "StockCount", countID, map[string]any{
			"status":      stockCountApproved,
			"approved_by": approvedBy,
			"approved_at": now,
			"updated_at":  now,
		})
		if err != nil {
			return err
		}
		payload := events.MarkRecordChange(maps.Clone(approved), events.RecordUpdated, status, stockCountApproved)
		payload["variance_lines"] = len(lines)
		return s.stockCounts.PublishEventTx(rulehooks.WithBefore(txCtx, count), events.StockCountApproved,
			resolved.TenantID, resolved.CompanyID, countID, payload)
	})
	return asked, err
}

// CancelStockCount abandons a count that has not been approved. An approved
// count has already posted its variances and stays approved.
func (s *DefaultService) CancelStockCount(ctx context.Context, req types.CancelStockCountRequest) (*types.CancelStockCountResponse, error) {
	if strings.TrimSpace(req.StockCountID) == "" {
		return nil, apperr.Validation("stock_count_id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.cancelLockedStockCount(txCtx, resolved, req.StockCountID, ""); err != nil {
			return err
		}
		// Nobody decides a cancelled count: its pending chain request closes.
		return route.CancelPendingApprovalWorkflow(txCtx, s.deps.CRUD, approvalchain.RecordStockCount, req.StockCountID)
	})
	if txErr != nil {
		if apperr.IsClientStatus(txErr) {
			return nil, txErr
		}
		return nil, s.LogInfraError(ctx, "stock_count.cancel", txErr)
	}
	return &types.CancelStockCountResponse{StockCountID: req.StockCountID, Status: "cancelled"}, nil
}

// cancelLockedStockCount cancels a count that is not approved, in the
// caller's transaction; a rejection's reason is added to its notes.
func (s *DefaultService) cancelLockedStockCount(ctx context.Context, resolved tenant.ResolvedScope, countID, reason string) error {
	repo := s.deps.CRUD
	locked, _, err := repo.ListForUpdate(ctx, "StockCount", scopedEntityFilter(resolved, countID), 1, 0)
	if err != nil {
		return err
	}
	if len(locked) == 0 || !stockCountInScope(locked[0], resolved) {
		return apperr.NotFound("stock_count", countID)
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(locked[0]["status"])))
	switch status {
	case "draft", "in_progress", "completed":
	case "cancelled":
		return apperr.Validation("stock count is already cancelled")
	default:
		return apperr.Validation("a " + status + " stock count cannot be cancelled")
	}
	patch := map[string]any{"status": "cancelled", "updated_at": time.Now()}
	if reason = strings.TrimSpace(reason); reason != "" {
		notes := strings.TrimSpace(conv.AsString(locked[0]["notes"]))
		if notes != "" {
			notes += "\n"
		}
		patch["notes"] = notes + "Rejected: " + reason
	}
	cancelled, err := repo.Update(ctx, "StockCount", countID, patch)
	if err != nil {
		return err
	}
	return crud.PublishStatusChange(ctx, "StockCount", countID, locked[0], cancelled)
}

// Counts are recorded with createStockCount (which freezes each line's
// expected quantity) and applied with approveStockCount; an approved count is
// part of the stock ledger and is never deleted.
func stockCountBeforeCreateHook(context.Context, map[string]any) error {
	return apperr.Validation("record a stock count with createStockCount, or start one with startStockCount")
}

// stockCountBeforeUpdateHook keeps a generic write to the header (notes) off
// the count's warehouse and status: a recorded count is approved or
// cancelled with its actions, never moved by hand.
func (s *DefaultService) stockCountBeforeUpdateHook(ctx context.Context, id string, data map[string]any) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, "StockCount", scopedEntityFilter(resolved, id), 1, 0)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return apperr.NotFound("stock_count", id)
	}
	stored := rows[0]
	if w, ok := data["warehouse_id"]; ok && conv.AsString(w) != conv.AsString(stored["warehouse_id"]) {
		return apperr.Validation("a stock count warehouse cannot change after its expected quantities are recorded")
	}
	current := strings.ToLower(strings.TrimSpace(conv.AsString(stored["status"])))
	if raw, ok := data["status"]; ok {
		next := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		if next != "" && next != current {
			return apperr.Validation("approve or cancel a stock count with its actions")
		}
		data["status"] = current
	}
	// Who counted, when, and the number and approval its variances were
	// posted under stay as recorded: a generic edit changes the notes.
	for _, f := range stockCountFixedFields {
		delete(data, f)
	}
	return nil
}

var stockCountFixedFields = []string{
	"count_number", "counted_at", "counted_by", "count_type", "approved_by", "approved_at", "completed_at", "part", "raw_payload", "created_by_id",
}

func stockCountBeforeDeleteHook(repo plugincaps.CRUDPort) func(context.Context, string) error {
	return func(ctx context.Context, id string) error {
		row, err := repo.Get(ctx, "StockCount", id)
		if err != nil || row == nil {
			return err
		}
		if strings.EqualFold(strings.TrimSpace(conv.AsString(row["status"])), "approved") {
			return apperr.Validation("an approved stock count cannot be deleted")
		}
		// A deleted count can be neither approved nor rejected: its pending
		// chain request closes with it, as a cancel closes it.
		return route.CancelPendingApprovalWorkflow(ctx, repo, approvalchain.RecordStockCount, id)
	}
}
