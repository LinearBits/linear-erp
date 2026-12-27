package service

import (
	"context"
	"math"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// applyInboundWeightedAverageCost updates the product's cost_price, or the
// variant's cost, using WAC inside the stock tx after its cost basis is locked.
// A receipt that fills oversold (negative) stock also books the difference
// between its cost and the cost those units left at (negativeStockCostVariance).
func (s *DefaultService) applyInboundWeightedAverageCost(
	ctx context.Context,
	cmd stockMutationCommand,
) error {
	if cmd.Delta <= 0 || cmd.ProductID == "" {
		return nil
	}

	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	variance, err := s.weighInboundCost(ctx, scope, cmd)
	if err != nil {
		return err
	}
	return s.postNegativeStockCostVariance(ctx, scope, cmd, variance)
}

// weighInboundCost blends the receipt into the moving average and reports the
// cost variance on the oversold units it fills.
func (s *DefaultService) weighInboundCost(ctx context.Context, scope tenant.ResolvedScope, cmd stockMutationCommand) (float64, error) {
	var err error

	// The moving average lives in cost_price, the variant's own for a
	// variant line.
	entityName := "Product"
	entityID := cmd.ProductID
	costColumn := "cost_price"
	if cmd.VariantID != "" {
		entityName = "ProductVariant"
		entityID = cmd.VariantID
	}

	// Stock coming back in (a void, a return, a transfer rollback, a receipt
	// reversal) is accepted for an archived item too: it was sold or shipped
	// before it was archived, and its cost basis still has to be kept. Only
	// inbound movements reach here; selling an archived item stays refused
	// where the sale is priced.
	lockFilter := withArchived(scopedEntityFilter(scope, entityID))
	if cmd.VariantID != "" {
		lockFilter = withArchivedVariant(lockFilter)
	}
	lockedRows, _, err := s.Repo().ListForUpdate(ctx, entityName, lockFilter, 1, 0)
	if err != nil {
		return 0, logging.LogInfraErrorAndReturn(
			ctx, "inventory.wac.lock_failed", "inventory.service", "lock_entity", err,
		)
	}
	if len(lockedRows) == 0 {
		return 0, apperr.NotFound(entityName, entityID)
	}
	// A variant without a cost of its own is valued and sold at its product's
	// (averageUnitCost), so that is the cost its stock blends in at.
	storedCost := lockedRows[0][costColumn]
	if cmd.VariantID != "" && storedCost == nil {
		rows, err := s.stockItemRows(ctx, []stockItem{{productID: cmd.ProductID}})
		if err != nil {
			return 0, err
		}
		storedCost = rows.product(cmd.ProductID)[costColumn]
	}

	// The average blends the stock already on hand (the variant's for a
	// variant line) at the current cost with the receipt at its cost.
	existingStock, err := s.totalOnHand(ctx, cmd.ProductID, cmd.VariantID)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(existingStock) || math.IsInf(existingStock, 0) {
		return 0, apperr.Conflict("stock cost basis quantity is invalid")
	}
	// Negative on-hand (oversold under allow_negative_stock) carries no real cost
	// basis; folding it into the weighted average corrupts cost_price (it can even
	// drive it negative). Clamp to zero so the receipt's unit_cost sets the basis.
	// The oversold units already left at the stored cost; filling them at the
	// receipt's cost is a cost difference on units already sold. A stored cost
	// that cannot be read is reset by the receipt, as on empty stock, with no
	// difference to book.
	variance := 0.0
	if existingStock < 0 {
		if relieved, _, err := storedAverageCost(storedCost); err == nil {
			variance = math.Min(-existingStock, cmd.Delta) * (cmd.UnitCost - relieved)
		}
		existingStock = 0
	}
	// Stock that came in without a cost (an add, found or opening adjustment
	// with none) has no stored cost: it is valued at zero, as the valuation
	// and the adjustment journals value it, and blends in at zero. Refusing
	// it would leave the item unreceivable and its transfers stuck in transit,
	// since its cost cannot be set by hand once it has moved.
	oldCost := 0.0
	if existingStock > 0 && storedCost != nil {
		var ok bool
		oldCost, ok = conv.AsFloat64(storedCost)
		if !ok || oldCost < 0 || !validate.NumericFitsScale(oldCost, 10, 4) {
			return 0, apperr.Conflict("stock cost basis is invalid")
		}
	}
	receivedQty := cmd.Delta
	totalValue := existingStock*oldCost + receivedQty*cmd.UnitCost
	totalQty := existingStock + receivedQty
	newCost := cmd.UnitCost
	if totalQty > 0 {
		// cost_price columns are NUMERIC(14,4); rounding to cents collapses
		// low-value items to zero and drifts on every receipt.
		newCost = math.Round((totalValue/totalQty)*10000) / 10000
	}
	if newCost < 0 || !validate.NumericFitsScale(newCost, 10, 4) {
		return 0, apperr.Conflict("weighted average cost exceeds the supported range")
	}

	_, err = s.Repo().Update(ctx, entityName, entityID, map[string]any{
		costColumn: newCost,
	})
	if err != nil {
		return 0, logging.LogInfraErrorAndReturn(
			ctx, "inventory.wac.update_failed", "inventory.service", "update_cost", err,
		)
	}
	return variance, nil
}

// withArchived widens a Product filter to archived rows: the item still
// exists, it is only off the lists.
func withArchived(filters map[string]any) map[string]any {
	filters["include_archived"] = true
	return filters
}

// withArchivedVariant widens a ProductVariant filter to archived variants and
// to the variants of an archived product.
func withArchivedVariant(filters map[string]any) map[string]any {
	filters["include_archived"] = true
	filters["include_archived_products"] = true
	return filters
}
