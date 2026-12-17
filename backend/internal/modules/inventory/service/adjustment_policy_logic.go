package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const inventoryAdjustmentPolicyLogicKey = "inventory.adjustment_policy"

type stockAdjustmentPolicyResult struct {
	requiresApproval bool
	maxQty           int
	usedLogic        bool
}

// evaluateStockAdjustmentPolicy runs inventory.adjustment_policy for a pending
// stock adjustment. When the rule refuses the adjustment it returns a
// validation error; when it requires approval or lowers max_qty the caller
// routes the adjustment through approval.
func evaluateStockAdjustmentPolicy(
	ctx context.Context,
	qtyDelta, valueAtCost float64,
	reason, requesterRole string,
	roleLimit int,
) (stockAdjustmentPolicyResult, error) {
	out := stockAdjustmentPolicyResult{maxQty: roleLimit}
	r, ok := logicinvoke.ResolveOptional(ctx, inventoryAdjustmentPolicyLogicKey, map[string]any{
		"quantity_delta": qtyDelta,
		"value_at_cost":  valueAtCost,
		"reason":         strings.TrimSpace(reason),
		"requester_role": strings.TrimSpace(requesterRole),
		"role_limit":     float64(roleLimit),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return out, nil
	}
	out.usedLogic = true
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		reasonCode, _ := logicinvoke.StringOutput(r.Output, "reason")
		if reasonCode == "" {
			return out, apperr.Validation("stock adjustment is not allowed by company policy")
		}
		return out, apperr.Validation(fmt.Sprintf("stock adjustment is not allowed by company policy (%s)", strings.ReplaceAll(reasonCode, "_", " ")))
	}
	if reqApproval, found := logicinvoke.BoolOutput(r.Output, "requires_approval"); found {
		out.requiresApproval = reqApproval
	}
	if maxQty, found := logicinvoke.FloatOutput(r.Output, "max_qty"); found && maxQty > 0 {
		out.maxQty = int(maxQty)
	}
	return out, nil
}

// checkStockCountAdjustmentPolicy evaluates inventory.adjustment_policy across
// every non-zero variance line of a stock count. When roleLimits is non-nil
// (direct supervisor approval without a chain), it also enforces policy max_qty
// overrides and bounded-role requires_approval checks alongside roleLimits.
func (s *DefaultService) checkStockCountAdjustmentPolicy(
	ctx context.Context,
	lines []types.StockUpdateItem,
	role string,
	roleLimits *plugincaps.RoleLimits,
) error {
	roleLimit := 0
	if roleLimits != nil {
		roleLimit = roleLimits.MaxStockAdjustment
	}
	for _, line := range lines {
		qty := math.Abs(line.QuantityChange)
		if qty == 0 {
			continue
		}
		unitCost := line.UnitCost
		if unitCost == 0 && s.deps.CRUD != nil {
			cost, err := s.averageUnitCost(ctx, line.ProductID, line.VariantID)
			if err != nil {
				return err
			}
			unitCost = cost
		}
		outcome, err := evaluateStockAdjustmentPolicy(ctx, qty, unitCost*qty, "stock_count", role, roleLimit)
		if err != nil {
			return err
		}
		if roleLimits == nil {
			continue
		}
		effectiveMax := roleLimits.MaxStockAdjustment
		if outcome.usedLogic && outcome.maxQty > 0 {
			effectiveMax = outcome.maxQty
		}
		if err := checkStockAdjustmentLimit(plugincaps.RoleLimits{MaxStockAdjustment: effectiveMax}, []types.StockUpdateItem{line}); err != nil {
			return err
		}
		if outcome.usedLogic && outcome.requiresApproval && roleLimits.MaxStockAdjustment > 0 {
			return apperr.Forbidden("stock count variance requires approval by a higher role or approval workflow under company policy")
		}
	}
	return nil
}
