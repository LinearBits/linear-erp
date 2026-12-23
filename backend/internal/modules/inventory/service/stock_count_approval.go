package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Stock count approval and approval chains: a count submitted for approval
// (status completed) publishes stock_count.submitted, and an active chain for
// stock counts whose amount range covers the value of the count's variances
// routes it through the chain's stages in the Approvals inbox. The chain's
// last decision approves the count (posting its variances) or cancels it. A
// count no chain covers is approved directly by a user who may adjust stock
// (ApproveStockCount).

// registerStockCountApprovalOutcome sets how a closed chain request moves its
// stock count.
func (s *DefaultService) registerStockCountApprovalOutcome() {
	approvalchain.RegisterOutcome(approvalchain.RecordStockCount, s.applyStockCountChainOutcome)
}

// submitStockCount runs when a count reaches completed, in the transaction
// that records it: it publishes stock_count.submitted and routes the count
// through the approval chain covering its variance value, if one does.
func (s *DefaultService) submitStockCount(ctx context.Context, resolved tenant.ResolvedScope, count map[string]any) error {
	id := conv.AsString(count["id"])
	number := conv.AsString(count["count_number"])
	warehouseID := conv.AsString(count["warehouse_id"])
	items, err := loadStockCountItems(ctx, s.deps.CRUD, id, resolved)
	if err != nil {
		return err
	}
	posting, err := s.stockCountPosting(ctx, resolved, items, warehouseID)
	if err != nil {
		return err
	}
	lines := posting.judged
	if err := s.costStockLines(ctx, lines); err != nil {
		return err
	}
	policyCtx, decisions := logicinvoke.WithDecisions(ctx)
	if err := s.checkStockCountAdjustmentPolicy(policyCtx, lines, tenant.FromContext(policyCtx).Role, nil); err != nil {
		return err
	}
	if list := decisions.List(); len(list) > 0 {
		if raw, ok := logicinvoke.PayloadWithDecisions(count["raw_payload"], list); ok {
			count["raw_payload"] = raw
			if _, err := s.deps.CRUD.Update(ctx, "StockCount", id, map[string]any{"raw_payload": raw}); err != nil {
				return err
			}
		}
	}
	var value float64
	for _, l := range lines {
		value += math.Abs(l.QuantityChange) * l.UnitCost
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, resolved.CompanyID)
	if err != nil {
		return err
	}
	value = money.Round(value, decimals)
	if err := s.PublishEventTx(ctx, events.StockCountSubmitted, resolved.TenantID, resolved.CompanyID, id, map[string]any{
		"id":             id,
		"count_number":   number,
		"warehouse_id":   warehouseID,
		"count_type":     conv.AsString(count["count_type"]),
		"lines":          len(countedLines(items)),
		"variance_lines": len(posting.variances),
		"variance_value": value,
		"entity_type":    "stock_count",
	}); err != nil {
		return err
	}
	// Nobody who counted decides what became of it.
	requesters := []string{tenant.FromContext(ctx).UserID, conv.AsString(count["counted_by"])}
	for _, item := range items {
		if by := conv.AsString(item["counted_by"]); by != "" && !slices.Contains(requesters, by) {
			requesters = append(requesters, by)
		}
	}
	_, err = approvalchain.Route(ctx, s.deps.CRUD, approvalchain.RecordStockCount, id,
		"Stock count "+number, value, requesters, time.Now())
	return err
}

// refuseChainedStockCountDecision refuses a direct approval of a count that
// waits for its approval chain: the chain's approvers decide it in the
// Approvals inbox. The pending request stays locked until the caller's
// transaction ends, so a decision there cannot cross this one.
func (s *DefaultService) refuseChainedStockCountDecision(ctx context.Context, countID string) error {
	pending, err := route.LockedPendingApprovalWorkflow(ctx, s.deps.CRUD, approvalchain.RecordStockCount, countID)
	if err != nil {
		return err
	}
	if pending != nil {
		return apperr.Conflict("This stock count is waiting for its approval chain. Its approvers decide it in the Approvals inbox.")
	}
	return nil
}

// applyStockCountChainOutcome approves (posting the variances) or cancels the
// count whose chain request just closed, in the transaction that records the
// decision. The chain's approvers are the authority: the adjuster's role
// limits of a direct approval do not apply, and the approver is recorded.
func (s *DefaultService) applyStockCountChainOutcome(ctx context.Context, countID, decision, reason string) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	approver := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	switch decision {
	case approvalchain.StatusApproved:
		return s.postStockCount(ctx, resolved, countID, approver, nil)
	case approvalchain.StatusRejected:
		return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
			return s.cancelLockedStockCount(txCtx, resolved, countID, reason)
		})
	default:
		return apperr.Validation("unknown approval decision " + decision)
	}
}

// refuseSupersededStockCount refuses to post a count whose variance lines
// another count of the same warehouse already corrected after this one was
// finished: its expected quantities predate that correction, so posting it
// would apply the same shortage (or surplus) twice. The stale count is
// cancelled and the shelf counted again.
func refuseSupersededStockCount(ctx context.Context, resolved tenant.ResolvedScope, countID, warehouseID string, lines []types.StockUpdateItem) error {
	tx := db.TxFromContext(ctx)
	if tx == nil || len(lines) == 0 {
		return nil
	}
	// Independent count headers can cover the same stock. Serialize this
	// stale-count check with posting and committing the warehouse's variance.
	lockKey := "stock-count:" + resolved.TenantID + ":" + resolved.CompanyID + ":" + warehouseID
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", lockKey); err != nil {
		return fmt.Errorf("lock stock count warehouse: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT m.product_id, COALESCE(m.product_variant_id, '')
		FROM stock_movements m
		WHERE m.tenant_id = $1::uuid AND m.company_id = $2 AND m.warehouse_id = $3
			AND m.reference_type = ANY($5) AND m.reference_id <> $4 AND m.deleted_at IS NULL
			AND m.created_at > (SELECT COALESCE(c.completed_at, c.created_at) FROM stock_counts c WHERE c.id = $4 AND c.tenant_id = $1::uuid)`,
		resolved.TenantID, resolved.CompanyID, warehouseID, countID, stockCountReferences)
	if err != nil {
		return fmt.Errorf("later stock counts of the warehouse: %w", err)
	}
	defer rows.Close()
	corrected := map[types.StockKey]bool{}
	for rows.Next() {
		key := types.StockKey{WarehouseID: warehouseID}
		if err := rows.Scan(&key.ProductID, &key.VariantID); err != nil {
			return fmt.Errorf("later stock counts of the warehouse: %w", err)
		}
		corrected[key] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("later stock counts of the warehouse: %w", err)
	}
	for _, l := range lines {
		if corrected[types.StockKey{ProductID: l.ProductID, VariantID: l.VariantID, WarehouseID: l.WarehouseID}] {
			return apperr.Conflict("Another stock count has corrected these items since this count was recorded. Cancel this count and count again.")
		}
	}
	return nil
}
