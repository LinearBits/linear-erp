package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// UndoMadeItems takes the made units back out of stock and puts their parts
// back at the cost they left at. All of the units must still be there.
func (s *DefaultService) UndoMadeItems(ctx context.Context, req types.UndoMadeItemsRequest) (*types.MadeItems, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.UndoMadeItems")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "UndoMadeItems")
	req.ID, req.WarehouseID, req.Reason = strings.TrimSpace(req.ID), strings.TrimSpace(req.WarehouseID), strings.TrimSpace(req.Reason)
	switch {
	case req.ID == "" || req.WarehouseID == "":
		return nil, apperr.Validation("id and warehouse_id are required")
	case req.Reason == "":
		return nil, apperr.Validation("say why this is undone")
	}
	resolved, err := s.assemblyScope(ctx)
	if err != nil {
		return nil, err
	}
	var out *types.MadeItems
	err = db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		tx := db.TxFromContext(txCtx)
		if tx == nil {
			return apperr.Internal("undoing made items needs a database transaction", nil)
		}
		if _, err := tx.Exec(txCtx, `SELECT 1 FROM stock_assemblies WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 FOR UPDATE`,
			resolved.TenantID, resolved.CompanyID, req.ID); err != nil {
			return fmt.Errorf("lock made items: %w", err)
		}
		if out, err = loadAssembly(txCtx, tx, resolved, req.ID); err != nil {
			return err
		}
		if out == nil || out.WarehouseID != req.WarehouseID {
			return apperr.NotFound("StockAssembly", req.ID)
		}
		if out.Status == types.MadeItemsUndone {
			return nil
		}
		if err := s.undoMadeItems(txCtx, tx, resolved, out, req.Reason); err != nil {
			return err
		}
		s.auditAssembly(txCtx, resolved, out, "undo_made_items")
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.invalidateHubStatsCache(ctx, resolved.TenantID, resolved.CompanyID)
	s.hideAssemblyCosts(ctx, out)
	return out, nil
}

func (s *DefaultService) undoMadeItems(ctx context.Context, tx pgx.Tx, resolved tenant.ResolvedScope, made *types.MadeItems, reason string) error {
	finished := types.StockUpdateItem{
		ProductID: made.ProductID, VariantID: made.VariantID, WarehouseID: made.WarehouseID, QuantityChange: -made.Quantity,
		MovementType: assemblyUnmake, SerialNumbers: made.SerialNumbers,
	}
	if made.BatchNumber != "" {
		finished.Batches = []plugincaps.StockBatch{{BatchNumber: made.BatchNumber, Quantity: made.Quantity}}
	}
	parts := make([]types.StockUpdateItem, len(made.Parts))
	for i, part := range made.Parts {
		parts[i] = types.StockUpdateItem{
			ProductID: part.ProductID, VariantID: part.VariantID, WarehouseID: made.WarehouseID, QuantityChange: part.Quantity,
			MovementType: assemblyReturn, UnitCost: *part.UnitCost, UnitCostProvided: true,
			SerialNumbers: part.SerialNumbers, Batches: part.Batches,
		}
	}
	locked, err := s.lockAssembly(ctx, resolved, assemblyUndoReference, made.ID, append(parts[:len(parts):len(parts)], finished))
	if err != nil {
		return err
	}
	if left := locked.levels[len(parts)]; left-made.Quantity < -trackingEpsilon {
		return apperr.InsufficientStock(fmt.Sprintf("Only %s of the %s %s made are still in %s: the others were sold, used or moved. Bring them back first, or correct the stock with an adjustment.",
			plainQuantity(math.Max(left, 0)), plainQuantity(made.Quantity), made.Name, locked.warehouse))
	}
	cost, value, err := s.costWithoutAssembly(ctx, tx, resolved, made)
	if err != nil {
		return err
	}
	finished.UnitCost = money.Round(value/made.Quantity, money.MaxDecimals)

	now := time.Now()
	move := types.AtomicStockUpdateRequest{
		TenantID: resolved.TenantID, CompanyID: resolved.CompanyID,
		ReferenceType: assemblyUndoReference, ReferenceID: made.ID, ReferenceNumber: made.Number,
	}
	move.Items, move.Reason = []types.StockUpdateItem{finished}, "Made items undone: "+reason
	if _, err := s.moveAssembly(ctx, move); err != nil {
		return err
	}
	if len(made.SerialNumbers) > 0 {
		if err := s.takeSerials(ctx, resolved, stockLineMove(finished), serialWrittenOff, now); err != nil {
			return err
		}
	}
	if err := s.setAverageCost(ctx, made.ProductID, made.VariantID, cost); err != nil {
		return err
	}
	move.Items, move.Reason = parts, fmt.Sprintf("Put back from %s %s: %s", plainQuantity(made.Quantity), made.Name, reason)
	total, err := s.moveAssembly(ctx, move)
	if err != nil {
		return err
	}
	for _, part := range parts {
		if len(part.SerialNumbers) == 0 {
			continue
		}
		if err := s.putSerials(ctx, resolved, stockLineMove(part), serialRetired, "", now); err != nil {
			return err
		}
	}
	if err := s.postAssemblyJournal(ctx, resolved, assemblyJournal{
		key: "stock-assembly-undo:" + made.ID, reference: assemblyUndoReference, id: made.ID, number: made.Number,
		description: fmt.Sprintf("Undid %s %s (%s)", plainQuantity(made.Quantity), made.Name, made.Number),
		warehouseID: made.WarehouseID,
		parts:       parts, partsValue: total, finished: made.ProductID, finishedValue: value,
	}); err != nil {
		return err
	}
	made.Status, made.UndoneAt, made.UndoReason = types.MadeItemsUndone, &now, reason
	if _, err := tx.Exec(ctx, `UPDATE stock_assemblies SET status = 'undone', undone_at = $4, undone_by_id = NULLIF($5, ''), undo_reason = $6, updated_at = NOW()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`,
		resolved.TenantID, resolved.CompanyID, made.ID, now, tenant.FromContext(ctx).UserID, reason); err != nil {
		return fmt.Errorf("mark made items undone: %w", err)
	}
	return nil
}

// costWithoutAssembly is the finished item's average cost once the made units
// are gone, and the value they leave stock at. They leave at what they were
// made for, so the average goes back to that of the other units. When it
// cannot (no other unit is left, or the others would be worth less than
// nothing because units have left at the blended average since), they leave at
// the average as it is.
func (s *DefaultService) costWithoutAssembly(ctx context.Context, tx pgx.Tx, resolved tenant.ResolvedScope, made *types.MadeItems) (cost, value float64, err error) {
	average, err := s.averageUnitCost(ctx, made.ProductID, made.VariantID)
	if err != nil {
		return 0, 0, err
	}
	onHand, err := s.totalOnHand(ctx, made.ProductID, made.VariantID)
	if err != nil {
		return 0, 0, err
	}
	var previous float64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(previous_unit_cost, 0)::float8 FROM stock_assemblies WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`,
		resolved.TenantID, resolved.CompanyID, made.ID).Scan(&previous); err != nil {
		return 0, 0, fmt.Errorf("read the cost before items were made: %w", err)
	}
	atAverage := money.Round(made.Quantity*average, money.MaxDecimals)
	others := onHand - made.Quantity
	if others <= trackingEpsilon {
		if average == *made.UnitCost {
			return previous, *made.TotalCost, nil
		}
		return average, atAverage, nil
	}
	without := (onHand*average - *made.TotalCost) / others
	switch {
	case without < 0:
		return average, atAverage, nil
	case math.Abs(without-previous) <= (onHand/others+1)*0.00005:
		// The average is kept to four decimals: what is left of rounding it is
		// not a different cost.
		without = previous
	}
	return money.Round(without, money.MaxDecimals), *made.TotalCost, nil
}

func (s *DefaultService) setAverageCost(ctx context.Context, productID, variantID string, cost float64) error {
	entity, id := "Product", productID
	if variantID != "" {
		entity, id = "ProductVariant", variantID
	}
	if _, err := s.Repo().Update(ctx, entity, id, map[string]any{"cost_price": cost}); err != nil {
		return fmt.Errorf("restore the average cost: %w", err)
	}
	return nil
}
