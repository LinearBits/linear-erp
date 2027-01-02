package service

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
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

// batchLockStockLevels locks the stock rows the commands move.
func (s *DefaultService) batchLockStockLevels(
	ctx context.Context,
	tenantID, companyID string,
	cmds []stockMutationCommand,
) (map[types.StockKey]*types.StockLevel, error) {
	keys := make([]types.StockKey, len(cmds))
	for i := range cmds {
		keys[i] = cmds[i].key()
	}
	return s.lockStockLevels(ctx, tenantID, companyID, keys)
}

// lockStockLevels locks stock rows (FOR UPDATE) before anything reads them, so
// reservation holds are consumed against the row as it stands. Missing rows
// take advisory locks before creation. Rows that exist are locked in one round
// trip up to the next missing one, which takes its advisory lock at its own
// place in the order.
//
// Every writer takes them here in one order: product, warehouse, variant. One
// that changes stock more than once in a transaction locks all of it first
// (lockGoods), since a second round would be out of that order.
func (s *DefaultService) lockStockLevels(
	ctx context.Context,
	tenantID, companyID string,
	keys []types.StockKey,
) (map[types.StockKey]*types.StockLevel, error) {
	locked := make(map[types.StockKey]*types.StockLevel)
	keys = slices.Clone(keys)
	slices.SortFunc(keys, func(a, b types.StockKey) int {
		return cmp.Or(strings.Compare(a.ProductID, b.ProductID), strings.Compare(a.WarehouseID, b.WarehouseID), strings.Compare(a.VariantID, b.VariantID))
	})
	keys = slices.Compact(keys)
	existing, err := s.existingStockLevels(ctx, tenantID, companyID, keys)
	if err != nil {
		return nil, fmt.Errorf("batch lock stock levels: %w", err)
	}
	for i := 0; i < len(keys); i++ {
		run := i
		for run < len(keys) && existing[keys[run]] {
			run++
		}
		if run-i > 1 {
			if err := s.lockExistingStockLevels(ctx, tenantID, companyID, keys[i:run], locked); err != nil {
				return nil, fmt.Errorf("batch lock stock levels: %w", err)
			}
			i = run - 1
			continue
		}
		key := keys[i]
		level, err := s.lockStockLevel(ctx, tenantID, companyID, key)
		if err != nil {
			return nil, fmt.Errorf("batch lock stock levels: %w", err)
		}
		if level == nil {
			if tx := db.TxFromContext(ctx); tx != nil {
				identity := fmt.Sprintf("%q:%q:%q:%q:%q", tenantID, companyID, key.ProductID, key.WarehouseID, key.VariantID)
				if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('stock-level:' || $1::text, 0))", identity); err != nil {
					return nil, fmt.Errorf("lock missing stock level: %w", err)
				}
				level, err = s.lockStockLevel(ctx, tenantID, companyID, key)
				if err != nil {
					return nil, fmt.Errorf("recheck stock level after lock: %w", err)
				}
			}
		}
		if level != nil {
			locked[key] = level
		}
	}
	return locked, nil
}

// existingStockLevels says which of keys have a stock row, without locking
// them; a row it misses is only locked by itself. Outside a transaction the
// rows are not locked together, so it reads nothing.
func (s *DefaultService) existingStockLevels(ctx context.Context, tenantID, companyID string, keys []types.StockKey) (map[types.StockKey]bool, error) {
	if len(keys) < 2 || db.TxFromContext(ctx) == nil {
		return nil, nil
	}
	products, variants, warehouses := map[string]struct{}{}, map[string]struct{}{}, map[string]struct{}{}
	for _, key := range keys {
		warehouses[key.WarehouseID] = struct{}{}
		if key.VariantID != "" {
			variants[key.VariantID] = struct{}{}
		} else {
			products[key.ProductID] = struct{}{}
		}
	}
	whs := slices.Sorted(maps.Keys(warehouses))
	var reads []plugincaps.EntityRead
	read := func(column string, ids map[string]struct{}, baseFilters map[string]any) {
		if len(ids) == 0 {
			return
		}
		for whChunk := range slices.Chunk(whs, valuationIDChunk) {
			for idChunk := range slices.Chunk(slices.Sorted(maps.Keys(ids)), valuationIDChunk) {
				filters := maps.Clone(baseFilters)
				filters["tenant_id"], filters["company_id"] = tenantID, companyID
				filters["warehouse_id"] = map[string]any{"$in": whChunk}
				filters[column] = map[string]any{"$in": idChunk}
				filters["__fields"] = []string{"id", "product_id", "product_variant_id", "warehouse_id"}
				reads = append(reads, plugincaps.EntityRead{Entity: "StockLevel", Filters: filters, Limit: int32(len(idChunk) * len(whChunk))})
			}
		}
	}
	read("product_id", products, map[string]any{"product_variant_id": nil})
	read("product_variant_id", variants, map[string]any{})
	found, err := plugincaps.ReadEach(ctx, s.Repo(), reads)
	if err != nil {
		return nil, err
	}
	existing := make(map[types.StockKey]bool, len(keys))
	for _, result := range found {
		for _, row := range result.Rows {
			existing[types.StockKey{
				ProductID:   conv.AsString(row["product_id"]),
				VariantID:   conv.AsString(row["product_variant_id"]),
				WarehouseID: conv.AsString(row["warehouse_id"]),
			}] = true
		}
	}
	return existing, nil
}

// lockExistingStockLevels locks the rows of keys in order into locked, in one
// round trip.
func (s *DefaultService) lockExistingStockLevels(ctx context.Context, tenantID, companyID string, keys []types.StockKey, locked map[types.StockKey]*types.StockLevel) error {
	reads := make([]plugincaps.EntityRead, len(keys))
	for i, key := range keys {
		reads[i] = plugincaps.EntityRead{Entity: "StockLevel", Filters: stockLevelFilters(tenantID, companyID, key), Limit: 1, Lock: true}
	}
	found, err := plugincaps.ReadEach(ctx, s.Repo(), reads)
	if err != nil {
		return err
	}
	for i, key := range keys {
		level, err := lockedStockLevel(key, found[i].Rows)
		if err != nil {
			return err
		}
		if level == nil {
			// Its row was there a moment ago: read everything again.
			return db.ErrStaleSnapshot
		}
		locked[key] = level
	}
	return nil
}

// lockGoods locks what a document changes in several steps: its serial numbers,
// and then the stock rows of its goods and of also.
func (s *DefaultService) lockGoods(ctx context.Context, scope tenant.ResolvedScope, goods []types.StockUpdateItem, also []types.StockKey) error {
	var serials []string
	keys := slices.Clone(also)
	for _, item := range goods {
		serials = append(serials, item.SerialNumbers...)
		keys = append(keys, types.StockKey{ProductID: item.ProductID, VariantID: item.VariantID, WarehouseID: item.WarehouseID})
	}
	if len(serials) > 0 {
		if _, err := s.lockSerials(ctx, scope, serials); err != nil {
			return err
		}
	}
	_, err := s.lockStockLevels(ctx, scope.TenantID, scope.CompanyID, keys)
	return err
}
