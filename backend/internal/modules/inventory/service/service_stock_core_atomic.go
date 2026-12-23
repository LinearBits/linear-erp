package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) AtomicStockUpdate(
	ctx context.Context,
	req types.AtomicStockUpdateRequest,
) (*types.AtomicStockUpdateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.AtomicStockUpdate")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "AtomicStockUpdate")

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	if strings.TrimSpace(resolved.TenantID) == "" {
		return nil, apperr.Forbidden("stock updates require tenant scope")
	}
	if strings.TrimSpace(resolved.CompanyID) == "" {
		return nil, apperr.Forbidden("stock updates require company scope")
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)

	parsed, err := stockMutationCommands(req)
	if err != nil {
		return nil, err
	}
	if len(parsed) == 0 {
		return nil, apperr.Validation("items are required")
	}
	if parsed, err = s.trackedStockCommands(ctx, parsed); err != nil {
		return nil, err
	}
	if len(parsed) == 0 {
		return &types.AtomicStockUpdateResponse{Success: true, UpdatedItems: []types.AtomicStockUpdateItemResponse{}}, nil
	}

	now := time.Now()
	movedAt := req.MovedAt
	if movedAt.IsZero() {
		movedAt = now
	}
	var updatedItems []map[string]any
	var changedItems []map[string]any
	var stockEvents []map[string]any
	var valuationChanges map[string]float64
	var itemRows stockItemRows

	// Read committed: every step below locks first and then reads what the
	// lock's previous holder left.
	err = db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		updatedItems = nil
		changedItems = nil
		stockEvents = nil
		valuationChanges = nil
		warehouseNames := make(map[string]string)
		parsedItems, err := mergeStockMutationCommands(parsed)
		if err != nil {
			return err
		}
		productNames, err := s.stockProductNames(txCtx, parsedItems)
		if err != nil {
			return err
		}
		// Serials first, then stock: a sale or a shipped transfer has marked its
		// serials before it gets here.
		if !req.SerialsLocked {
			var serials []string
			for _, cmd := range parsedItems {
				serials = append(serials, cmd.SerialNumbers...)
			}
			if _, err := s.lockSerials(txCtx, resolved, serials); err != nil {
				return err
			}
		}
		// A replay of a referenced mutation waits here for the first attempt
		// to commit, then finds its movements below and applies nothing.
		if err := lockStockReferences(txCtx, resolved.TenantID, parsedItems); err != nil {
			return err
		}
		if err := requireVariantForStyles(txCtx, s.stockFacts, resolved.TenantID, parsedItems); err != nil {
			return err
		}

		lockedLevels, lockErr := s.batchLockStockLevels(txCtx, resolved.TenantID, resolved.CompanyID, parsedItems)
		if lockErr != nil {
			return lockErr
		}
		if err := lockStockProductValuations(txCtx, resolved.TenantID, parsedItems, req.MeasureValuation || req.RequireEmptyStockHistory); err != nil {
			return err
		}
		if err := lockStockCostBases(txCtx, resolved.TenantID, parsedItems); err != nil {
			return err
		}

		appliedMovements, dedupErr := s.batchStockMovementAlreadyApplied(txCtx, resolved.TenantID, resolved.CompanyID, parsedItems)
		if dedupErr != nil {
			return dedupErr
		}
		var valuationBefore map[string]float64
		if req.MeasureValuation {
			for _, cmd := range parsedItems {
				if _, replay := appliedMovements[stockMovementDedupKey(cmd)]; replay {
					return apperr.Conflict("stock valuation cannot be measured for an already applied movement")
				}
			}
			valuationBefore, err = s.stockValuationByProducts(txCtx, resolved.TenantID, resolved.CompanyID, parsedItems)
			if err != nil {
				return err
			}
		}

		// No line changes a cost unless one brings goods in at its own, so the
		// rows the lines' costs and low-stock levels come from are read once.
		itemRows = nil
		if !slices.ContainsFunc(parsedItems, inboundUsesProvidedCost) {
			items := make([]stockItem, len(parsedItems))
			for i, cmd := range parsedItems {
				items[i] = cmd.item()
			}
			if itemRows, err = s.stockItemRows(txCtx, items); err != nil {
				return err
			}
		}
		batchParts, err := s.moveStockBatches(txCtx, resolved, parsedItems, appliedMovements, now)
		if err != nil {
			return err
		}
		carried := make(map[string][]batchPart, len(batchParts))
		writes := &stockWrites{port: s.Repo()}
		for _, cmd := range parsedItems {
			if _, checked := warehouseNames[cmd.WarehouseID]; !checked {
				name, err := s.ownedWarehouseName(txCtx, resolved.TenantID, resolved.CompanyID, cmd.WarehouseID)
				if err != nil {
					return err
				}
				warehouseNames[cmd.WarehouseID] = name
			}

			if applied, ok := appliedMovements[stockMovementDedupKey(cmd)]; ok {
				// Stock movements persist quantity as numeric(19,4).
				if applied.movementType != cmd.MovementType || math.Round(applied.quantity*10000) != math.Round(cmd.Delta*10000) ||
					(inboundUsesProvidedCost(cmd) && math.Round(applied.unitCost*10000) != math.Round(cmd.UnitCost*10000)) {
					return apperr.Validation("stock movement replay differs from the recorded movement")
				}
				updatedItems = append(updatedItems, idempotentStockSkipItem(cmd, lockedLevels[cmd.key()], applied.unitCost))
				continue
			}
			if req.RequireEmptyStockHistory {
				if err := writes.send(txCtx); err != nil {
					return err
				}
				if err := s.checkOpeningStockHistory(txCtx, resolved, cmd.ProductID, cmd.VariantID, cmd.WarehouseID, req.OpeningBatchNumber); err != nil {
					return err
				}
			}

			release, err := s.consumeReservationHolds(txCtx, resolved, cmd, lockedLevels[cmd.key()], writes, now)
			if err != nil {
				return err
			}

			if inboundUsesProvidedCost(cmd) {
				if err := writes.send(txCtx); err != nil {
					return err
				}
				if err := s.applyInboundWeightedAverageCost(txCtx, cmd); err != nil {
					return err
				}
			}
			// Every other movement moves at the current average cost; the
			// movement records it (sales and returns post COGS from it).
			movement := newStockMovement(resolved.TenantID, resolved.CompanyID, cmd, movedAt)
			movement.ProductName = stockMovementItemName(productNames, cmd)
			movement.WarehouseName = warehouseNames[cmd.WarehouseID]
			if parts := batchParts[stockMovementDedupKey(cmd)]; len(parts) > 0 {
				carried[movement.ID] = parts
				if len(parts) == 1 {
					movement.BatchID = parts[0].batchID
				}
			}
			if movement.UnitCost == 0 && !inboundUsesProvidedCost(cmd) {
				rows := itemRows
				if rows == nil {
					if rows, err = s.stockItemRows(txCtx, []stockItem{cmd.item()}); err != nil {
						return err
					}
				}
				cost, err := rows.averageUnitCost(cmd.item())
				if err != nil {
					return err
				}
				movement.UnitCost = cost
				movement.TotalValue = cost * cmd.Delta
			}
			before := lockedLevels[cmd.key()]
			level, err := s.applyStockDelta(txCtx, resolved, cmd, release, before, writes)
			if err != nil {
				return err
			}
			lockedLevels[cmd.key()] = level
			writes.add(stockMovementWrite(movement), func(err error) error {
				return stockMovementWriteError(txCtx, movement, err)
			})
			item := atomicStockUpdatedItem(cmd, level, movement.UnitCost)
			updatedItems = append(updatedItems, item)
			// Stock moving between the company's own warehouses is still
			// stock: shipping a transfer is not a low-stock crossing.
			if !transferLegMovements[cmd.MovementType] {
				changedItems = append(changedItems, item)
			}
			stockEvents = append(stockEvents, stockUpdatedEvent(cmd, before, level, movement.ProductName))
		}
		if err := writes.send(txCtx); err != nil {
			return err
		}
		if err := recordMovementBatches(txCtx, resolved, carried); err != nil {
			return err
		}
		if req.MeasureValuation {
			after, err := s.stockValuationByProducts(txCtx, resolved.TenantID, resolved.CompanyID, parsedItems)
			if err != nil {
				return err
			}
			valuationChanges = make(map[string]float64, len(valuationBefore))
			for productID, before := range valuationBefore {
				valuationChanges[productID] = money.Round(after[productID]-before, money.MaxDecimals)
			}
		}
		if err := s.publishStockUpdated(txCtx, resolved, stockEvents); err != nil {
			return err
		}
		return s.publishStockLowCrossings(txCtx, resolved.TenantID, resolved.CompanyID, changedItems, itemRows)
	})
	if err != nil {
		if apperr.IsClientStatus(err) {
			return nil, err
		}
		return nil, s.LogInfraError(ctx, "atomic_update", err)
	}

	resItems := atomicStockResponseItems(updatedItems)

	if len(changedItems) > 0 {
		s.invalidateHubStatsCache(ctx, resolved.TenantID, resolved.CompanyID)
	}
	return &types.AtomicStockUpdateResponse{Success: true, UpdatedItems: resItems, ValuationChanges: valuationChanges}, nil
}

// stockUpdatedEvent is the stock.updated payload of one product's (or
// variant's) move in one warehouse: what moved, by how much, and the
// quantities before and after. The record a workflow starts on is the
// product, named so `{{entity.name}}` reads.
func stockUpdatedEvent(cmd stockMutationCommand, before, after *types.StockLevel, name string) map[string]any {
	payload := map[string]any{
		"product_id":      cmd.ProductID,
		"warehouse_id":    cmd.WarehouseID,
		"name":            name,
		"movement_type":   cmd.MovementType,
		"quantity_change": cmd.Delta,
		"quantity_before": 0.0,
		"quantity_after":  0.0,
		"available_after": 0.0,
	}
	if cmd.VariantID != "" {
		payload["variant_id"] = cmd.VariantID
	}
	if cmd.ReferenceType != "" {
		payload["reference_type"] = cmd.ReferenceType
	}
	if cmd.ReferenceID != "" {
		payload["reference_id"] = cmd.ReferenceID
	}
	if before != nil {
		payload["quantity_before"] = before.QuantityOnHand
	}
	if after != nil {
		payload["quantity_after"], payload["available_after"] = after.QuantityOnHand, after.QuantityAvailable
	}
	return payload
}

// publishStockUpdated publishes stock.updated about each product that moved,
// in the write's transaction: entity_id is the product id and entity_type
// Product, so a trigger narrowed to products, `{{entity.id}}` and the run's
// record all resolve to it.
func (s *DefaultService) publishStockUpdated(ctx context.Context, scope tenant.ResolvedScope, payloads []map[string]any) error {
	about := make([]events.EntityPayload, len(payloads))
	for i, payload := range payloads {
		about[i] = events.EntityPayload{EntityID: crud.Stringify(payload["product_id"]), Payload: payload}
	}
	return events.PublishDomainEvents(ctx, s.deps.EventBus, s.deps.Outbox, events.StockUpdated,
		scope.TenantID, scope.CompanyID, "Product", about)
}

// applyStockDelta moves the command's stock row (the variant's for a variant
// line) by its delta, freeing release reserved stock: it enforces the
// negative-stock policy, whose refusal rolls the transaction back, then queues
// the write and returns the row as that write leaves it.
func (s *DefaultService) applyStockDelta(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	cmd stockMutationCommand,
	release float64,
	locked *types.StockLevel,
	writes *stockWrites,
) (*types.StockLevel, error) {
	// The row is locked, so the projected stock is what the increment will
	// leave: refuse before writing.
	var onHand, available float64
	if locked != nil {
		onHand, available = locked.QuantityOnHand, locked.QuantityAvailable+release
	}
	// Stock is stored to four decimals: 0.7 + 0.1 - 0.8 projects to zero, not
	// to the negative float remainder that would refuse the last units.
	onHand = money.Round(onHand+cmd.Delta, money.MaxDecimals)
	available = money.Round(available+cmd.Delta, money.MaxDecimals)
	if err := s.enforceNegativeStockPolicy(ctx, resolved, cmd, onHand, available); err != nil {
		return nil, err
	}
	level, write := stockLevelWrite(resolved.TenantID, resolved.CompanyID, cmd.key(), cmd.Delta, release, locked)
	writes.add(write, func(err error) error {
		return fmt.Errorf("move stock for %s: %w", cmd.ProductID, stockLevelWriteError(cmd.key(), write, err))
	})
	return level, nil
}

type appliedStockMovement struct {
	quantity     float64
	unitCost     float64
	movementType string
}

func (s *DefaultService) batchStockMovementAlreadyApplied(
	ctx context.Context,
	tenantID, companyID string,
	cmds []stockMutationCommand,
) (map[stockMovementKey]appliedStockMovement, error) {
	applied := make(map[stockMovementKey]appliedStockMovement)
	refIDSet := make(map[string]struct{})
	refTypeSet := make(map[string]struct{})
	for _, cmd := range cmds {
		if cmd.ReferenceID != "" {
			refIDSet[cmd.ReferenceID] = struct{}{}
			refTypeSet[cmd.ReferenceType] = struct{}{}
		}
	}
	if len(refIDSet) == 0 {
		return applied, nil
	}
	refIDs := make([]string, 0, len(refIDSet))
	for refID := range refIDSet {
		refIDs = append(refIDs, refID)
	}
	refTypes := make([]string, 0, len(refTypeSet))
	for refType := range refTypeSet {
		refTypes = append(refTypes, refType)
	}
	sort.Strings(refIDs)
	sort.Strings(refTypes)

	filters := map[string]any{
		"tenant_id":      tenantID,
		"company_id":     companyID,
		"reference_type": map[string]any{"$in": refTypes},
		"reference_id":   map[string]any{"$in": refIDs},
		"__fields": []string{
			"id", "product_id", "warehouse_id", "reference_type", "reference_id",
			"product_variant_id", "quantity", "unit_cost", "movement_type",
		},
	}
	pageSize := int32(pagination.InternalScanBatch)
	filters["__skip_total"] = true
	var lastID string
	for {
		pageFilters := make(map[string]any, len(filters)+1)
		for k, v := range filters {
			pageFilters[k] = v
		}
		if lastID != "" {
			pageFilters["id"] = map[string]any{"$gt": lastID}
		}
		rows, _, err := s.Repo().List(ctx, "StockMovement", pageFilters, pageSize, 0)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			key := stockMovementDedupKey(stockMutationCommand{
				ProductID:     conv.AsString(row["product_id"]),
				WarehouseID:   conv.AsString(row["warehouse_id"]),
				ReferenceType: conv.AsString(row["reference_type"]),
				ReferenceID:   conv.AsString(row["reference_id"]),
				VariantID:     conv.AsString(row["product_variant_id"]),
			})
			applied[key] = appliedStockMovement{
				quantity:     conv.ToFloat64(row["quantity"]),
				unitCost:     conv.ToFloat64(row["unit_cost"]),
				movementType: conv.AsString(row["movement_type"]),
			}
		}
		if int32(len(rows)) < pageSize {
			break
		}
		lastID = conv.AsString(rows[len(rows)-1]["id"])
		if lastID == "" {
			return nil, fmt.Errorf("stock movement replay scan: empty id")
		}
	}
	return applied, nil
}

// batchLockStockLevels locks the stock rows the commands move (FOR UPDATE)
// before anything reads them, so reservation holds are consumed against the
// row as it stands. Missing rows take advisory locks before creation. Rows
// that exist are locked in one round trip up to the next missing one, which
// takes its advisory lock at its own place in the order.
func (s *DefaultService) batchLockStockLevels(
	ctx context.Context,
	tenantID, companyID string,
	cmds []stockMutationCommand,
) (map[types.StockKey]*types.StockLevel, error) {
	locked := make(map[types.StockKey]*types.StockLevel)
	seen := make(map[types.StockKey]struct{}, len(cmds))
	keys := make([]types.StockKey, 0, len(cmds))
	for _, cmd := range cmds {
		key := cmd.key()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	// Every batch takes row locks in the same order to avoid lock cycles.
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.ProductID != b.ProductID {
			return a.ProductID < b.ProductID
		}
		if a.WarehouseID != b.WarehouseID {
			return a.WarehouseID < b.WarehouseID
		}
		return a.VariantID < b.VariantID
	})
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
	var reads []plugincaps.EntityRead
	read := func(column string, ids map[string]struct{}, filters map[string]any) {
		if len(ids) == 0 {
			return
		}
		filters["tenant_id"], filters["company_id"] = tenantID, companyID
		filters["warehouse_id"] = map[string]any{"$in": slices.Sorted(maps.Keys(warehouses))}
		filters[column] = map[string]any{"$in": slices.Sorted(maps.Keys(ids))}
		filters["__fields"] = []string{"id", "product_id", "product_variant_id", "warehouse_id"}
		reads = append(reads, plugincaps.EntityRead{Entity: "StockLevel", Filters: filters, Limit: int32(len(ids) * len(warehouses))})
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
