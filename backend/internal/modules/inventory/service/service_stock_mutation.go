package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/validation"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"

	"go.opentelemetry.io/otel/codes"
)

// AdjustStock posts a stock adjustment: it records the StockAdjustment, whose
// create hook moves the stock and books its value (see
// stockAdjustmentBeforeCreateHook), in one transaction.
func (s *DefaultService) AdjustStock(ctx context.Context, req types.AdjustStockRequest) (_ *types.AdjustStockResponse, err error) {
	ctx, span := observability.StartSpan(ctx, "inventory.AdjustStock")
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()
	ctx = s.ContextWithOp(ctx, "AdjustStock")

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	var ve validation.Errors
	ve.Add(validation.Required("product_id", req.ProductID))
	ve.Add(validation.Required("warehouse_id", req.WarehouseID))
	ve.Add(validation.Required("adjustment_type", req.AdjustmentType))
	if err := ve.ToError(); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = uuid.New().String()
	} else if recorded, err := s.recordedAdjustment(ctx, resolved, id); err != nil || recorded != nil {
		// The client keeps its id until an attempt succeeds: a retry of a
		// save whose response was lost answers with what was recorded.
		return recorded, err
	}
	// An empty number takes the company's next ADJ number on create.
	adjustmentNumber := strings.TrimSpace(req.AdjustmentNumber)
	var row map[string]any
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var createErr error
		data := map[string]any{
			"id":                 id,
			"tenant_id":          resolved.TenantID,
			"company_id":         resolved.CompanyID,
			"adjustment_number":  adjustmentNumber,
			"product_id":         req.ProductID,
			"product_variant_id": req.VariantID,
			"warehouse_id":       req.WarehouseID,
			"adjustment_type":    req.AdjustmentType,
			"quantity":           req.Quantity,
			"reason":             req.Reason,
			"serial_numbers":     req.SerialNumbers,
			"batch_number":       req.BatchNumber,
			"expiry_date":        req.ExpiryDate,
		}
		if req.UnitCost != nil {
			data["unit_cost"] = *req.UnitCost
		}
		if req.SourceID != "" {
			data["source_type"], data["source_id"] = req.SourceType, req.SourceID
		}
		row, createErr = s.adjustments.Create(txCtx, data)
		return createErr
	})
	if err != nil {
		return nil, err
	}
	s.invalidateHubStatsCache(ctx, resolved.TenantID, resolved.CompanyID)
	return &types.AdjustStockResponse{
		ID: id, Number: conv.AsString(row["adjustment_number"]), Success: true, Status: conv.AsString(row["status"]), ApprovedBy: conv.AsString(row["approved_by"]),
		ApprovalNote: policyApprovalNote(row),
	}, nil
}

// recordedAdjustment is the company's adjustment recorded under id, nil when
// there is none.
func (s *DefaultService) recordedAdjustment(ctx context.Context, resolved tenant.ResolvedScope, id string) (*types.AdjustStockResponse, error) {
	rows, _, err := s.deps.CRUD.List(ctx, "StockAdjustment", scopedEntityFilter(resolved, id), 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &types.AdjustStockResponse{
		ID: id, Number: conv.AsString(rows[0]["adjustment_number"]), Success: true, Status: conv.AsString(rows[0]["status"]), ApprovedBy: conv.AsString(rows[0]["approved_by"]),
		ApprovalNote: policyApprovalNote(rows[0]),
	}, nil
}

// Adjustment types say why stock changed, and so which way. The database
// allows exactly these (migration 000013).
var adjustmentTypeSigns = map[string]float64{
	"add": 1, "opening": 1, "receive": 1, "return": 1, "found": 1,
	"remove": -1, "damaged": -1, "lost": -1, "stolen": -1, "expired": -1, "write_off": -1, "internal_use": -1,
	supplierReturnAdjustmentType: -1,
}

// adjustmentTypeSign is the direction of an adjustment type; unknown types
// are refused rather than guessed.
func adjustmentTypeSign(adjustmentType string) (float64, bool) {
	sign, ok := adjustmentTypeSigns[adjustmentType]
	return sign, ok
}

// checkStockAdjustmentLimit enforces the role's MaxStockAdjustment (0 = no
// limit) on each line's magnitude; 10.5 exceeds a limit of 10.
func checkStockAdjustmentLimit(limits plugincaps.RoleLimits, lines []types.StockUpdateItem) error {
	if limits.MaxStockAdjustment <= 0 {
		return nil
	}
	for _, line := range lines {
		if qty := math.Abs(line.QuantityChange); qty > float64(limits.MaxStockAdjustment) {
			return apperr.Forbidden(fmt.Sprintf(
				"stock adjustment quantity %v exceeds maximum allowed %d", qty, limits.MaxStockAdjustment,
			))
		}
	}
	return nil
}
