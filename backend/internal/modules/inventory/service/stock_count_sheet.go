package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A count that is worked on over time is a sheet kept on the server:
// StartStockCount lists what the books have in the warehouse, anybody who may
// count saves lines to it (SaveStockCountLines), and CompleteStockCount works
// out the differences and sends the count for approval as CreateStockCount
// does. Every line has its own counted_at, and expects what the books held
// then, so a count may take days and sales in between stay sold.
//
// All of it locks the count's row first and reads after that (read committed),
// so nobody's line is lost between two people saving, or as it is finished.

const (
	stockCountCounting  = "in_progress"
	stockCountCompleted = "completed"
	stockCountApproved  = "approved"

	maxCountLinesPerSave = 200
	maxCountNoteLength   = 500
)

var stockCountTypes = map[string]bool{"full_count": true, "cycle_count": true, "spot_check": true}

// withCountTx runs fn in a read committed transaction, so what it reads after
// it has locked the count is what the previous holder of the lock wrote.
func (s *DefaultService) withCountTx(ctx context.Context, fn func(ctx context.Context, tx db.DBTX) error) error {
	return db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		tx := db.TxFromContext(txCtx)
		if tx == nil {
			return apperr.Internal("stock count: no transaction", nil)
		}
		return fn(txCtx, tx)
	})
}

func (s *DefaultService) lockStockCount(ctx context.Context, resolved tenant.ResolvedScope, countID string) (map[string]any, string, error) {
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, "StockCount", scopedEntityFilter(resolved, countID), 1, 0)
	if err != nil {
		return nil, "", err
	}
	if len(rows) == 0 || !stockCountInScope(rows[0], resolved) {
		return nil, "", apperr.NotFound("stock_count", countID)
	}
	return rows[0], strings.ToLower(strings.TrimSpace(conv.AsString(rows[0]["status"]))), nil
}

// refuseUnlessCounting refuses a change to a count that is not being counted
// any more.
func refuseUnlessCounting(status string) error {
	switch status {
	case stockCountCounting:
		return nil
	case stockCountCompleted:
		return apperr.Conflict("This count is finished and waits for approval. Send it back to counting to change it.")
	case "approved":
		return apperr.Conflict("This count was approved. Start a new one to count again.")
	default:
		return apperr.Conflict("This count was cancelled. Start a new one to count again.")
	}
}

func (s *DefaultService) SaveStockCountLines(ctx context.Context, req types.SaveStockCountLinesRequest) (*types.SaveStockCountLinesResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.SaveStockCountLines")
	defer span.End()
	if strings.TrimSpace(req.StockCountID) == "" {
		return nil, apperr.Validation("stock_count_id is required")
	}
	if len(req.Lines) == 0 || len(req.Lines) > maxCountLinesPerSave {
		return nil, apperr.Validation(fmt.Sprintf("save between 1 and %d lines at a time", maxCountLinesPerSave))
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out *types.SaveStockCountLinesResponse
	err = s.withCountTx(ctx, func(txCtx context.Context, tx db.DBTX) error {
		count, status, err := s.lockStockCount(txCtx, resolved, req.StockCountID)
		if err != nil {
			return err
		}
		if err := refuseUnlessCounting(status); err != nil {
			return err
		}
		save, err := s.newCountSave(txCtx, tx, resolved, count, req.Lines)
		if err != nil {
			return err
		}
		out = &types.SaveStockCountLinesResponse{Lines: make([]types.SavedStockCountLine, len(req.Lines))}
		var people []string
		for i, entry := range req.Lines {
			result, err := save.line(txCtx, entry)
			if err != nil {
				return err
			}
			if out.Lines[i] = result; result.Line != nil {
				people = append(people, result.Line.CountedBy)
			}
		}
		out.People, err = countPeople(txCtx, tx, resolved, people)
		return err
	})
	if err != nil {
		return nil, s.countError(ctx, "stock_count.save_lines", err)
	}
	return out, nil
}

// countSave saves lines to a count whose row is locked.
type countSave struct {
	s         *DefaultService
	q         db.DBTX
	resolved  tenant.ResolvedScope
	countID   string
	warehouse string
	started   time.Time
	now       time.Time
	userID    string
	loc       *time.Location
	blind     bool
	stored    map[types.StockKey]map[string]any
	tracking  map[types.StockKey]productTracking
}

func (s *DefaultService) newCountSave(ctx context.Context, q db.DBTX, resolved tenant.ResolvedScope, count map[string]any, entries []types.StockCountEntry) (*countSave, error) {
	save := &countSave{
		s: s, q: q, resolved: resolved, countID: conv.AsString(count["id"]), warehouse: conv.AsString(count["warehouse_id"]),
		started: conv.ToTime(count["created_at"]),
		// Postgres keeps microseconds: what is stored equals what is answered.
		now:    time.Now().Truncate(time.Microsecond),
		userID: tenant.FromContext(ctx).UserID, loc: companyday.Location(ctx, s.deps.CRUD, resolved.CompanyID),
		blind: s.countIsBlind(ctx), stored: map[types.StockKey]map[string]any{},
	}
	keys, products := make([]types.StockKey, 0, len(entries)), make([]string, 0, len(entries))
	for _, entry := range entries {
		keys, products = append(keys, save.key(entry)), append(products, entry.ProductID)
	}
	for chunk := range slices.Chunk(products, maxCountLinesPerSave) {
		filters := scopedParentFilter(resolved, "stock_count_id", save.countID)
		filters["product_id"] = map[string]any{"$in": chunk}
		for offset := int32(0); ; offset += maxCountLinesPerSave {
			rows, err := s.deps.CRUD.ListData(ctx, "StockCountItem", filters, maxCountLinesPerSave, offset)
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				save.stored[types.StockKey{
					ProductID: conv.AsString(row["product_id"]), VariantID: conv.AsString(row["product_variant_id"]), WarehouseID: save.warehouse,
				}] = row
			}
			if len(rows) < maxCountLinesPerSave {
				break
			}
		}
	}
	var err error
	save.tracking, err = s.countTracking(ctx, resolved, keys)
	return save, err
}

func (c *countSave) key(entry types.StockCountEntry) types.StockKey {
	return types.StockKey{ProductID: strings.TrimSpace(entry.ProductID), VariantID: strings.TrimSpace(entry.VariantID), WarehouseID: c.warehouse}
}

// line saves one line, or says why not. What the counter got wrong on one line
// keeps no other line from being saved.
func (c *countSave) line(ctx context.Context, entry types.StockCountEntry) (types.SavedStockCountLine, error) {
	key := c.key(entry)
	out := types.SavedStockCountLine{ProductID: key.ProductID, VariantID: key.VariantID, Status: types.CountLineSaved}
	stored := c.stored[key]
	patch, err := c.patch(ctx, key, entry, stored)
	switch {
	case err != nil && !apperr.IsClientStatus(err):
		return out, err
	case err != nil:
		out.Status, out.Message = types.CountLineRefused, apperr.ClientMessage(err)
	case stored != nil && !c.seen(entry, stored):
		if !sameCount(patch, stored, c.userID) {
			out.Status = types.CountLineChanged
		}
	case patch == nil && stored == nil:
		return out, nil
	default:
		if stored, err = c.write(ctx, key, patch, stored); err != nil {
			return out, err
		}
		c.stored[key] = stored
	}
	if stored == nil {
		return out, nil
	}
	lines, err := c.s.sheetLines(ctx, c.q, c.resolved, c.warehouse, []map[string]any{stored}, c.tracking, c.loc, c.blind)
	if err != nil {
		return out, err
	}
	out.Line = &lines[0]
	return out, nil
}

// seen reports whether the caller counted the line knowing what is stored.
func (c *countSave) seen(entry types.StockCountEntry, stored map[string]any) bool {
	at := conv.ToTime(stored["counted_at"])
	if entry.SeenCountedAt == nil {
		return at.IsZero() || !c.countedAt(entry).Before(at)
	}
	raw := strings.TrimSpace(*entry.SeenCountedAt)
	if raw == "" {
		return at.IsZero()
	}
	saw, err := time.Parse(time.RFC3339Nano, raw)
	return err == nil && saw.Equal(at)
}

func (c *countSave) countedAt(entry types.StockCountEntry) time.Time {
	if strings.TrimSpace(entry.CountedAt) == "" {
		return c.now
	}
	return lineCountedAt(map[string]any{"counted_at": entry.CountedAt}, c.started, c.now).Truncate(time.Microsecond)
}

// patch is what the entry makes of the line, nil when it empties it.
func (c *countSave) patch(ctx context.Context, key types.StockKey, entry types.StockCountEntry, stored map[string]any) (map[string]any, error) {
	if key.ProductID == "" {
		return nil, apperr.Validation("a count line needs an item")
	}
	if len([]rune(entry.Notes)) > maxCountNoteLength {
		return nil, apperr.Validation(fmt.Sprintf("a note has at most %d characters", maxCountNoteLength))
	}
	if stored == nil {
		if err := c.s.checkCountable(ctx, key); err != nil {
			return nil, err
		}
	}
	tracking := c.tracking[key]
	quantity, packed, err := c.quantity(ctx, key, entry)
	if err != nil {
		return nil, err
	}
	serials, batches, quantity, err := readCountedUnits(tracking, entry.SerialNumbers, entry.Batches, quantity)
	if err != nil || quantity == nil {
		return nil, err
	}
	at := c.countedAt(entry)
	if len(serials) > 0 {
		books, err := unitsAtCount(ctx, c.q, c.resolved, countedItem{key, at}, tracking, c.loc)
		if err != nil {
			return nil, err
		}
		if err := c.s.checkFoundSerials(ctx, c.resolved, key, tracking.name, unitDifference(serials, nil, books).SerialsFound); err != nil {
			return nil, err
		}
	}
	patch := map[string]any{
		"counted_quantity": *quantity, "counted_at": at, "counted_by": c.userID, "notes": strings.TrimSpace(entry.Notes),
		"expected_quantity": nil, "variance": nil, "differences": nil, "serial_numbers": nil, "batches": nil,
		packs.FieldUnit: nil, packs.FieldSize: nil, packs.FieldQuantity: nil, "updated_at": c.now,
	}
	if tracking.serial {
		patch["serial_numbers"] = append([]string{}, serials...)
	}
	if tracking.batch {
		patch["batches"] = append([]types.CountedBatch{}, batches...)
	}
	if packed.Used() {
		patch[packs.FieldUnit], patch[packs.FieldSize], patch[packs.FieldQuantity] = packed.Unit, packed.Size, packed.Quantity
	}
	return patch, nil
}

// quantity is the whole count of the entry, packs and loose pieces together;
// nil when it gives none.
func (c *countSave) quantity(ctx context.Context, key types.StockKey, entry types.StockCountEntry) (*float64, packs.Packs, error) {
	item := map[string]any{"product_id": key.ProductID, "product_variant_id": key.VariantID}
	if entry.CountedQuantity != nil {
		item["counted_quantity"] = *entry.CountedQuantity
	}
	if entry.PackQuantity != nil {
		item[packs.FieldUnit], item[packs.FieldQuantity] = entry.UnitOfMeasure, *entry.PackQuantity
	}
	if entry.LooseQuantity != nil {
		item["loose_quantity"] = *entry.LooseQuantity
	}
	packed, err := c.s.countedPacks(ctx, item)
	if err != nil {
		return nil, packed, err
	}
	if item["counted_quantity"] == nil {
		return nil, packed, nil
	}
	counted, valid := conv.AsFloat64(item["counted_quantity"])
	if !valid || !countableQuantity(counted) {
		return nil, packed, apperr.Validation("counted quantities must be zero or greater, with at most 4 decimals")
	}
	counted = money.Round(counted, money.MaxDecimals)
	return &counted, packed, nil
}

// checkCountable refuses an item that cannot be added to a count: one that
// holds no stock, or a style counted without its variant.
func (s *DefaultService) checkCountable(ctx context.Context, key types.StockKey) error {
	cmd := stockMutationCommand{ProductID: key.ProductID, VariantID: key.VariantID, WarehouseID: key.WarehouseID, MovementType: "adjustment"}
	product, err := s.productSnapshot(ctx, key.ProductID)
	if err != nil {
		return err
	}
	if !product.TrackInventory {
		return apperr.Validation(snapshotName(product.Name, key.ProductID) + " is not kept in stock, so it is not counted.")
	}
	_, err = s.trackedStockCommands(ctx, []stockMutationCommand{cmd})
	return err
}

// write stores the line and returns it as stored; a nil patch empties it,
// which takes an item a counter added off the sheet again.
func (c *countSave) write(ctx context.Context, key types.StockKey, patch, stored map[string]any) (map[string]any, error) {
	repo := c.s.deps.CRUD
	switch {
	case stored == nil:
		row := maps.Clone(patch)
		row["id"], row["tenant_id"], row["company_id"], row["stock_count_id"] = uuid.New().String(), c.resolved.TenantID, c.resolved.CompanyID, c.countID
		row["product_id"], row["added"], row["created_at"] = key.ProductID, true, c.now
		if key.VariantID != "" {
			row["product_variant_id"] = key.VariantID
		}
		return repo.Create(ctx, "StockCountItem", row)
	case patch == nil && conv.ToBool(stored["added"]):
		if _, err := c.q.Exec(ctx, `DELETE FROM stock_count_items WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3`,
			conv.AsString(stored["id"]), c.resolved.TenantID, c.resolved.CompanyID); err != nil {
			return nil, fmt.Errorf("take an item off the count: %w", err)
		}
		return nil, nil
	case patch == nil:
		patch = map[string]any{
			"counted_quantity": nil, "counted_at": nil, "counted_by": nil, "notes": nil, "serial_numbers": nil, "batches": nil,
			packs.FieldUnit: nil, packs.FieldSize: nil, packs.FieldQuantity: nil, "updated_at": c.now,
		}
	}
	return repo.Update(ctx, "StockCountItem", conv.AsString(stored["id"]), patch)
}

// sameCount reports whether the line already holds what the entry says, saved
// by the same person: the answer to that save was lost.
func sameCount(patch, stored map[string]any, userID string) bool {
	if patch == nil || conv.AsString(stored["counted_by"]) != userID || lineNotCounted(stored) {
		return patch == nil && lineNotCounted(stored)
	}
	if conv.ToFloat64(patch["counted_quantity"]) != conv.ToFloat64(stored["counted_quantity"]) {
		return false
	}
	return slices.Equal(storedSerials(patch), storedSerials(stored)) && slices.Equal(storedBatches(patch), storedBatches(stored))
}

// lineNotCounted reports a line of a sheet nobody counted (yet). Counts
// recorded in one go have no such lines.
func lineNotCounted(row map[string]any) bool {
	return row["added"] != nil && conv.ToTime(row["counted_at"]).IsZero()
}

// A line that does not say when it was counted (an older count) cannot be
// compared with the books again: those are counted, and nothing is changed.
const reopenCountLinesSQL = `WITH lines AS (
		SELECT id, counted_at FROM stock_count_items
		WHERE tenant_id = $1::uuid AND company_id = $2 AND stock_count_id = $3 AND deleted_at IS NULL
	), untimed AS (
		SELECT COUNT(*) AS n FROM stock_count_items
		WHERE id IN (SELECT id FROM lines) AND counted_at IS NULL AND added IS NULL
	), reopened AS (
		UPDATE stock_count_items SET added = COALESCE(added, FALSE), expected_quantity = NULL, variance = NULL, differences = NULL, updated_at = NOW()
		WHERE id IN (SELECT id FROM lines WHERE counted_at IS NOT NULL) AND (SELECT n FROM untimed) = 0
	)
	SELECT n FROM untimed`

// ReopenStockCount sends a finished count back to counting: its entries stay,
// and its differences are worked out again when it is finished.
func (s *DefaultService) ReopenStockCount(ctx context.Context, req types.ReopenStockCountRequest) (*types.ReopenStockCountResponse, error) {
	if strings.TrimSpace(req.StockCountID) == "" {
		return nil, apperr.Validation("stock_count_id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	err = s.withCountTx(ctx, func(txCtx context.Context, tx db.DBTX) error {
		count, status, err := s.lockStockCount(txCtx, resolved, req.StockCountID)
		if err != nil {
			return err
		}
		switch status {
		case stockCountCompleted:
		case stockCountCounting:
			return nil
		default:
			return apperr.Validation("a " + status + " stock count cannot be counted on")
		}
		var untimed int
		if err := tx.QueryRow(txCtx, reopenCountLinesSQL, resolved.TenantID, resolved.CompanyID, req.StockCountID).Scan(&untimed); err != nil {
			return fmt.Errorf("send a stock count back to counting: %w", err)
		}
		if untimed > 0 {
			return apperr.Conflict("This count was recorded before counts could be sent back to counting. Cancel it and count again.")
		}
		reopened, err := s.deps.CRUD.Update(txCtx, "StockCount", req.StockCountID, map[string]any{
			"status": stockCountCounting, "completed_at": nil, "updated_at": time.Now(),
		})
		if err != nil {
			return err
		}
		if err := crud.PublishStatusChange(txCtx, "StockCount", req.StockCountID, count, reopened); err != nil {
			return err
		}
		// Nobody decides a count that is being counted again.
		return route.CancelPendingApprovalWorkflow(txCtx, s.deps.CRUD, approvalchain.RecordStockCount, req.StockCountID)
	})
	if err != nil {
		return nil, s.countError(ctx, "stock_count.reopen", err)
	}
	return &types.ReopenStockCountResponse{StockCountID: req.StockCountID, Status: stockCountCounting}, nil
}
