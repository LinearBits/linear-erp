package service

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// lockStockLevel reads the stock row of key (a variant's row for a variant
// key, the product's row without a variant otherwise) with
// SELECT ... FOR UPDATE, so concurrent movements and reservations of that
// stock serialize on it. It must run inside the caller's transaction; nil
// means the row does not exist yet.
func (s *DefaultService) lockStockLevel(ctx context.Context, tenantID, companyID string, key types.StockKey) (*types.StockLevel, error) {
	rows, _, err := s.Repo().ListForUpdate(ctx, "StockLevel", stockLevelFilters(tenantID, companyID, key), 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock stock level: %w", err)
	}
	return lockedStockLevel(key, rows)
}

// lockedStockLevel is the level of key from the rows its lock returned.
func lockedStockLevel(key types.StockKey, rows []map[string]any) (*types.StockLevel, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	level, err := conv.ToStructResult[types.StockLevel](rows[0])
	if err != nil {
		return nil, fmt.Errorf("lock stock level: map row: %w", err)
	}
	if level.Key() != key {
		return nil, fmt.Errorf("lock stock level: wrong product, variant, or warehouse")
	}
	return &level, nil
}

func stockLevelFilters(tenantID, companyID string, key types.StockKey) map[string]any {
	filters := map[string]any{
		"tenant_id":          tenantID,
		"company_id":         companyID,
		"product_id":         key.ProductID,
		"warehouse_id":       key.WarehouseID,
		"product_variant_id": nil,
	}
	if key.VariantID != "" {
		filters["product_variant_id"] = key.VariantID
	}
	return filters
}

// applyStockLevelDelta moves the stock row of key by delta (on hand and
// available) and returns release reserved stock to available, then returns
// the row as it now stands. locked is the row as lockStockLevel read it in
// this transaction, nil when it does not exist yet: the row is then created
// at delta. Holding the row lock makes the read-modify-write safe; two
// transactions creating the same row collide on the stock_levels unique
// index instead of overwriting each other.
func (s *DefaultService) applyStockLevelDelta(
	ctx context.Context,
	tenantID, companyID string,
	key types.StockKey,
	delta, release float64,
	locked *types.StockLevel,
) (*types.StockLevel, error) {
	level, write := stockLevelWrite(tenantID, companyID, key, delta, release, locked)
	if _, err := plugincaps.WriteOneByOne(ctx, s.Repo(), []plugincaps.EntityWrite{write}); err != nil {
		return nil, stockLevelWriteError(key, write, err)
	}
	return level, nil
}

func stockLevelWriteError(key types.StockKey, write plugincaps.EntityWrite, err error) error {
	if write.ID != "" {
		return fmt.Errorf("update stock level for %s: %w", key.ProductID, err)
	}
	return fmt.Errorf("create stock level for %s: %w", key.ProductID, err)
}

// stockLevelWrite is the write applyStockLevelDelta makes, and the row as it
// leaves it.
func stockLevelWrite(
	tenantID, companyID string,
	key types.StockKey,
	delta, release float64,
	locked *types.StockLevel,
) (*types.StockLevel, plugincaps.EntityWrite) {
	now := time.Now()
	if locked != nil {
		level := *locked
		level.QuantityOnHand += delta
		level.QuantityReserved -= release
		level.QuantityAvailable += delta + release
		level.UpdatedAt = now
		return &level, plugincaps.EntityWrite{Entity: "StockLevel", ID: level.ID, Payload: map[string]any{
			"quantity_on_hand":   level.QuantityOnHand,
			"quantity_available": level.QuantityAvailable,
			"quantity_reserved":  level.QuantityReserved,
			"updated_at":         now,
		}}
	}
	level := &types.StockLevel{
		BaseModel:         types.NewBaseModel(tenantID, companyID),
		ProductID:         key.ProductID,
		VariantID:         key.VariantID,
		WarehouseID:       key.WarehouseID,
		QuantityOnHand:    delta,
		QuantityAvailable: delta,
	}
	row := map[string]any{
		"id":                 level.ID,
		"tenant_id":          tenantID,
		"company_id":         companyID,
		"product_id":         key.ProductID,
		"warehouse_id":       key.WarehouseID,
		"quantity_on_hand":   delta,
		"quantity_available": delta,
		"quantity_reserved":  0,
		"created_at":         level.CreatedAt,
		"updated_at":         level.UpdatedAt,
	}
	if key.VariantID != "" {
		row["product_variant_id"] = key.VariantID
	}
	return level, plugincaps.EntityWrite{Entity: "StockLevel", Payload: row}
}
