package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A stock adjustment above the user's role limit (MaxStockAdjustment), or one
// the company's own inventory.adjustment_policy wants approved, does not move
// stock when it is created: it waits as pending_approval and its
// approval request is routed like any other (route.SubmitEntityApproval: the
// stock adjustment approval chain covering its value, else approval.route,
// else the supervisor and the company administrator). The decision that
// closes the request posts it (stock, tracking, journal) or cancels it with
// the approver's reason (applyStockAdjustmentOutcome).

const (
	stockAdjustmentPosted          = "posted"
	stockAdjustmentPendingApproval = "pending_approval"
	stockAdjustmentCancelled       = "cancelled"
)

// pendingStockAdjustment is what posting an adjustment needs: the request on
// create, or the stored row when its approval closes.
type pendingStockAdjustment struct {
	id, number                        string
	productID, variantID, warehouseID string
	adjustmentType                    string
	qty                               float64
	openingUnitCost                   *float64
	reason                            string
	serials                           []string
	batchNumber, expiryDate           string
}

func pendingStockAdjustmentFromRow(row map[string]any) pendingStockAdjustment {
	raw, _ := row["raw_payload"].(map[string]any)
	var openingCost *float64
	if cost, ok := conv.AsFloat64(raw["opening_unit_cost"]); ok && strings.EqualFold(conv.AsString(row["adjustment_type"]), openingStockAdjustmentType) {
		openingCost = &cost
	}
	return pendingStockAdjustment{
		openingUnitCost: openingCost,
		id:              conv.AsString(row["id"]),
		number:          conv.AsString(row["adjustment_number"]),
		productID:       conv.AsString(row["product_id"]),
		variantID:       conv.AsString(row["product_variant_id"]),
		warehouseID:     conv.AsString(row["warehouse_id"]),
		adjustmentType:  conv.AsString(row["adjustment_type"]),
		qty:             conv.ToFloat64(row["quantity"]),
		reason:          conv.AsString(row["reason"]),
		serials:         trackingSerialsField(raw["serial_numbers"]),
		batchNumber:     conv.AsString(raw["batch_number"]),
		expiryDate:      conv.AsString(raw["expiry_date"]),
	}
}

func (a pendingStockAdjustment) delta() float64 {
	sign, _ := adjustmentTypeSign(a.adjustmentType)
	return sign * a.qty
}

func (a pendingStockAdjustment) trackedMove() trackedMove {
	return trackedMove{
		productID: a.productID, variantID: a.variantID, warehouseID: a.warehouseID, delta: a.delta(),
		serials: a.serials, batchNumber: a.batchNumber, expiryDate: a.expiryDate,
	}
}

// Retain the tracking and opening valuation that the approver will post.
func (a pendingStockAdjustment) postingPayload(current any) map[string]any {
	raw, _ := current.(map[string]any)
	delete(raw, "opening_unit_cost")
	if len(a.serials) == 0 && strings.TrimSpace(a.batchNumber) == "" && a.openingUnitCost == nil {
		return raw
	}
	if raw == nil {
		raw = map[string]any{}
	}
	if a.openingUnitCost != nil {
		raw["opening_unit_cost"] = *a.openingUnitCost
	}
	if len(a.serials) > 0 {
		raw["serial_numbers"] = a.serials
	}
	if b := strings.TrimSpace(a.batchNumber); b != "" {
		raw["batch_number"] = b
		if e := strings.TrimSpace(a.expiryDate); e != "" {
			raw["expiry_date"] = e
		}
	}
	return raw
}

// postStockAdjustment moves the adjustment's stock with its batch, applies
// its serials, books its value and publishes stock.adjusted, in the
// caller's transaction.
func (s *DefaultService) postStockAdjustment(ctx context.Context, resolved tenant.ResolvedScope, adj pendingStockAdjustment) error {
	tracked := adj.trackedMove()
	tracking, err := s.checkTrackedSelection(ctx, &tracked)
	if err != nil {
		return err
	}
	reason := adj.reason
	if reason == "" {
		reason = adj.adjustmentType
	}
	lines := []types.StockUpdateItem{{
		ProductID:      adj.productID,
		VariantID:      adj.variantID,
		WarehouseID:    adj.warehouseID,
		QuantityChange: adj.delta(),
		SerialNumbers:  tracked.serials,
		Batches:        tracked.batches(),
	}}
	if adj.openingUnitCost != nil {
		lines[0].UnitCost, lines[0].UnitCostProvided = *adj.openingUnitCost, true
	}
	// The stock change goes through the one mutation path: warehouse
	// ownership, negative-stock policy, the movement record (valuation and
	// audit read it) all apply. The journal books the movement's actual cost.
	opening := strings.EqualFold(adj.adjustmentType, openingStockAdjustmentType)
	moved, err := s.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		TenantID:                 resolved.TenantID,
		CompanyID:                resolved.CompanyID,
		Items:                    lines,
		MovementType:             "adjustment",
		Reason:                   reason,
		ReferenceType:            "stock_adjustment",
		ReferenceID:              adj.id,
		ReferenceNumber:          adj.number,
		RequireEmptyStockHistory: opening,
		MeasureValuation:         opening && s.finance != nil,
		OpeningBatchNumber:       tracked.batchNumber,
	})
	if err != nil {
		return err
	}
	// The stock path skips products that do not track inventory: recording
	// the adjustment and booking its value would post stock that never moved.
	lines = movedStockLines(lines, moved.UpdatedItems)
	if len(lines) == 0 {
		return apperr.Validation("this product does not track inventory, so it has no stock to adjust")
	}
	if tracking.serial {
		if err := s.adjustSerials(ctx, resolved, tracked, "Stock adjustment "+adj.number, time.Now()); err != nil {
			return err
		}
	}
	if err := s.postStockAdjustmentJournal(ctx, resolved, "stock-adjustment:"+adj.id, "stock_adjustment", adj.id,
		adjustmentCounterAccount(adj.adjustmentType), "Stock adjustment "+adj.number, lines, moved.ValuationChanges); err != nil {
		return err
	}
	// The product's name and SKU let a workflow say which product moved.
	product, _ := s.catalogLookup.GetProductRecord(ctx, adj.productID)
	var variant map[string]any
	if adj.variantID != "" {
		variant, _ = s.Repo().Get(ctx, "ProductVariant", adj.variantID)
	}
	productName, sku := productLabel(product, variant)
	if err := s.adjustments.PublishEventTx(ctx, events.StockAdjusted, resolved.TenantID, resolved.CompanyID, adj.id, map[string]any{
		"id":              adj.id,
		"product_id":      adj.productID,
		"product_name":    productName,
		"name":            productName,
		"number":          adj.number,
		"sku":             sku,
		"warehouse_id":    adj.warehouseID,
		"adjustment_type": adj.adjustmentType,
		"quantity":        adj.qty,
		"reason":          adj.reason,
		"tenant_id":       resolved.TenantID,
		"company_id":      resolved.CompanyID,
	}); err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx, "inventory.adjust_stock.publish_event_failed", "inventory.service", "publish_event", err,
		)
	}
	return nil
}

// submitStockAdjustment routes an adjustment above the requester's limit, or
// one the company's adjustment rule wants approved, for approval, its amount
// being the value it moves at average cost. It reports whether the adjustment
// waits for the decision (false: a rule approved it and it posts now).
func (s *DefaultService) submitStockAdjustment(
	ctx context.Context, resolved tenant.ResolvedScope, adj pendingStockAdjustment, requesterRole string, limit int, asked policyApproval,
) (bool, error) {
	lines := []types.StockUpdateItem{{ProductID: adj.productID, VariantID: adj.variantID, QuantityChange: adj.delta()}}
	if adj.openingUnitCost != nil {
		lines[0].UnitCost = *adj.openingUnitCost
	} else if err := s.costStockLines(ctx, lines); err != nil {
		return false, err
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, resolved.CompanyID)
	if err != nil {
		return false, err
	}
	value := money.Round(math.Abs(lines[0].QuantityChange)*lines[0].UnitCost, decimals)
	routed, err := route.SubmitEntityApproval(ctx, s.deps.CRUD, approvalchain.RecordStockAdjustment, adj.id,
		asked.about(adj.number), value, requesterRole)
	if err != nil {
		return false, err
	}
	pending := conv.AsString(routed["status"]) != approvalchain.StatusApproved
	logging.LogAuditTrail(ctx, "inventory.stock_adjustment.over_limit_submitted", "StockAdjustment", adj.id, "submit_over_limit",
		slog.String("product_id", adj.productID),
		slog.Float64("quantity", adj.qty),
		slog.Int("requester_limit", limit),
		slog.Bool("pending", pending),
	)
	return pending, nil
}

// registerStockAdjustmentApprovalOutcome sets how a closed approval request
// moves its stock adjustment.
func (s *DefaultService) registerStockAdjustmentApprovalOutcome() {
	approvalchain.RegisterOutcome(approvalchain.RecordStockAdjustment, s.applyStockAdjustmentOutcome)
}

// applyStockAdjustmentOutcome posts (approved) or cancels (rejected, with the
// approver's reason) the pending adjustment whose approval request just
// closed, in the transaction that records the decision. The request's
// approvers are the authority: the approver's own adjustment limit does not
// apply, and the approver is recorded.
func (s *DefaultService) applyStockAdjustmentOutcome(ctx context.Context, adjustmentID, decision, reason string) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	repo := s.deps.CRUD
	locked, _, err := repo.ListForUpdate(ctx, "StockAdjustment", scopedEntityFilter(resolved, adjustmentID), 1, 0)
	if err != nil {
		return err
	}
	if len(locked) == 0 {
		return apperr.NotFound("stock_adjustment", adjustmentID)
	}
	row := locked[0]
	if status := conv.AsString(row["status"]); status != stockAdjustmentPendingApproval {
		return apperr.Conflict(fmt.Sprintf("a %s stock adjustment can no longer be decided", status))
	}
	patch := map[string]any{"updated_at": time.Now()}
	switch decision {
	case approvalchain.StatusApproved:
		if err := s.postStockAdjustment(ctx, resolved, pendingStockAdjustmentFromRow(row)); err != nil {
			return err
		}
		patch["status"] = stockAdjustmentPosted
		patch["approved_by"] = strings.TrimSpace(tenant.FromContext(ctx).UserID)
	case approvalchain.StatusRejected:
		reason = strings.TrimSpace(reason)
		if reason == "" {
			reason = "rejected in the approval request"
		}
		notes := strings.TrimSpace(conv.AsString(row["notes"]))
		if notes != "" {
			notes += "\n"
		}
		patch["status"] = stockAdjustmentCancelled
		patch["notes"] = notes + "Rejected: " + reason
	default:
		return apperr.Validation("unknown approval decision " + decision)
	}
	updated, err := repo.Update(ctx, "StockAdjustment", adjustmentID, patch)
	if err != nil {
		return err
	}
	if decision == approvalchain.StatusApproved {
		s.invalidateHubStatsCache(ctx, resolved.TenantID, resolved.CompanyID)
	}
	return crud.PublishStatusChange(ctx, "StockAdjustment", adjustmentID, row, updated)
}
