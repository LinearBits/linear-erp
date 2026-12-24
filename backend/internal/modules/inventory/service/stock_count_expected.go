package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The references of the movements an approved count makes. Units of a tracked
// item are named by the movement that finds or takes them, so those have
// references of their own beside the plain difference.
const (
	stockCountReference        = "stock_count"
	stockCountFoundReference   = "stock_count_found"
	stockCountMissingReference = "stock_count_missing"
)

var stockCountReferences = []string{stockCountReference, stockCountFoundReference, stockCountMissingReference}

// countedItem is an item and when its shelf was counted.
type countedItem struct {
	key types.StockKey
	at  time.Time
}

const movedWhenSQL = `COALESCE((m.raw_payload->>'happened_at')::timestamptz, m.moved_at, m.created_at)`

// movedSinceCountSQL says whether movement m moved goods after the shelf k was
// counted. Another count's variances are left out: they corrected the books to
// the shelf, they did not move goods, so a line counted after them expects
// what the books now say.
//
// What moved since is judged by when it moved (moved_at), not when it was
// entered: a receipt entered after the count but dated before it was already
// on the shelf. A movement dated by day only (moved_at at the company's
// midnight) on the count's own day cannot say whether it came before or after
// the count, so for it the time it was entered decides. A sale made without a
// connection moved when it was made (happened_at).
const movedSinceCountSQL = `(` + movedWhenSQL + ` > k.counted_at OR (m.moved_at = k.day_start AND m.created_at > k.counted_at))
	AND COALESCE(m.reference_type, '') NOT IN ('` + stockCountReference + `', '` + stockCountFoundReference + `', '` + stockCountMissingReference + `', '` + stockCountReconcileReference + `')`

const stockAtCountSQL = `SELECT (
		COALESCE((SELECT SUM(l.quantity_on_hand) FROM stock_levels l
			WHERE l.tenant_id = $1::uuid AND l.company_id = $2 AND l.warehouse_id = k.warehouse_id AND l.product_id = k.product_id
				AND COALESCE(l.product_variant_id, '') = k.variant_id AND l.deleted_at IS NULL), 0)
		- COALESCE((SELECT SUM(m.quantity) FROM stock_movements m
			WHERE m.tenant_id = $1::uuid AND m.company_id = $2 AND m.warehouse_id = k.warehouse_id AND m.product_id = k.product_id
				AND COALESCE(m.product_variant_id, '') = k.variant_id AND m.deleted_at IS NULL AND ` + movedSinceCountSQL + `), 0)
	)::float8
	FROM unnest($3::text[], $4::text[], $5::text[], $6::timestamptz[], $7::timestamptz[])
		WITH ORDINALITY AS k(product_id, variant_id, warehouse_id, counted_at, day_start, line)
	ORDER BY k.line`

// stockAtCount is what the books held of each item when its shelf was counted:
// the on-hand now less what moved since. Both come from one statement, so a
// sale committing while the count is saved is in both or in neither.
func (s *DefaultService) stockAtCount(ctx context.Context, resolved tenant.ResolvedScope, items []countedItem, loc *time.Location) ([]float64, error) {
	if tx := db.TxFromContext(ctx); tx != nil {
		return stockAtCount(ctx, tx, resolved, items, loc)
	}
	out := make([]float64, len(items))
	for i, item := range items {
		level, err := s.stockLevel(ctx, resolved, item.key)
		if err != nil {
			return nil, err
		}
		if level != nil {
			out[i] = level.QuantityOnHand
		}
	}
	return out, nil
}

func stockAtCount(ctx context.Context, q db.DBTX, resolved tenant.ResolvedScope, items []countedItem, loc *time.Location) ([]float64, error) {
	const chunk = 1000
	out := make([]float64, 0, len(items))
	for part := range slices.Chunk(items, chunk) {
		products, variants, warehouses := make([]string, len(part)), make([]string, len(part)), make([]string, len(part))
		counted, days := make([]time.Time, len(part)), make([]time.Time, len(part))
		for i, item := range part {
			products[i], variants[i], warehouses[i] = item.key.ProductID, item.key.VariantID, item.key.WarehouseID
			counted[i], days[i] = item.at, countDayStart(item.at, loc)
		}
		rows, err := q.Query(ctx, stockAtCountSQL, resolved.TenantID, resolved.CompanyID, products, variants, warehouses, counted, days)
		if err != nil {
			return nil, fmt.Errorf("stock when the shelf was counted: %w", err)
		}
		held, err := pgx.CollectRows(rows, pgx.RowTo[float64])
		if err != nil {
			return nil, fmt.Errorf("stock when the shelf was counted: %w", err)
		}
		for _, quantity := range held {
			out = append(out, money.Round(quantity, money.MaxDecimals))
		}
	}
	if len(out) != len(items) {
		return nil, fmt.Errorf("stock when the shelf was counted: %d of %d lines", len(out), len(items))
	}
	return out, nil
}

// refuseLateEntries refuses a count that would change the stock of an item of
// which something moved before its shelf was counted and was entered after the
// count was finished (a sale made without a connection, a receipt dated back):
// the difference was worked out without it.
func (s *DefaultService) refuseLateEntries(ctx context.Context, resolved tenant.ResolvedScope, warehouseID string, items []map[string]any, changes []types.StockUpdateItem) error {
	tx := db.TxFromContext(ctx)
	if tx == nil || len(changes) == 0 {
		return nil
	}
	var counted []countedItem
	var compared []float64
	for _, item := range items {
		key := types.StockKey{ProductID: conv.AsString(item["product_id"]), VariantID: conv.AsString(item["product_variant_id"]), WarehouseID: warehouseID}
		at := conv.ToTime(item["counted_at"])
		if !at.IsZero() && slices.ContainsFunc(changes, func(c types.StockUpdateItem) bool {
			return c.ProductID == key.ProductID && c.VariantID == key.VariantID
		}) {
			counted, compared = append(counted, countedItem{key, at}), append(compared, conv.ToFloat64(item["expected_quantity"]))
		}
	}
	held, err := stockAtCount(ctx, tx, resolved, counted, companyday.Location(ctx, s.deps.CRUD, resolved.CompanyID))
	if err != nil {
		return err
	}
	var late []string
	for i, item := range counted {
		if math.Abs(held[i]-compared[i]) > trackingEpsilon && !slices.Contains(late, item.key.ProductID) {
			late = append(late, item.key.ProductID)
		}
	}
	if len(late) == 0 {
		return nil
	}
	names, _, err := s.countedNames(ctx, late)
	if err != nil {
		return err
	}
	return apperr.Conflict("Goods that moved before they were counted were entered after this count was finished: " + names + ". Send the count back to counting and finish it again.")
}

// countDayStart is the company's midnight on the day of at: where a movement
// dated by day only (a backdated receipt or return) sits.
func countDayStart(at time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	local := at.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
}

// shelfUnits are the serial numbers and the batch units of a tracked item.
type shelfUnits struct {
	serials map[string]bool
	batches map[string]types.CountedBatch
}

const (
	serialsHeldSQL = `SELECT serial FROM serial_numbers
		WHERE tenant_id = $1::uuid AND company_id = $2 AND warehouse_id = $3 AND product_id = $4
			AND COALESCE(product_variant_id, '') = $5 AND status = 'available' AND deleted_at IS NULL`

	// The latest first: undoing them in that order leads back to the count.
	serialsMovedSQL = `SELECT m.serial_number, m.quantity > 0 FROM stock_movements m,
			(SELECT $6::timestamptz AS counted_at, $7::timestamptz AS day_start) k
		WHERE m.tenant_id = $1::uuid AND m.company_id = $2 AND m.warehouse_id = $3 AND m.product_id = $4
			AND COALESCE(m.product_variant_id, '') = $5 AND m.deleted_at IS NULL
			AND COALESCE(m.serial_number, '') <> '' AND ` + movedSinceCountSQL + `
		ORDER BY ` + movedWhenSQL + ` DESC, m.created_at DESC, m.id DESC`

	batchesOfProductSQL = `SELECT id, batch_number, COALESCE(to_char(expiry_date, 'YYYY-MM-DD'), '') FROM batches
		WHERE tenant_id = $1::uuid AND company_id = $2 AND product_id = $3 AND deleted_at IS NULL`

	batchesMovedSQL = `SELECT mb.batch_id, SUM(mb.quantity)::float8 FROM stock_movement_batches mb
		JOIN stock_movements m ON m.id = mb.stock_movement_id,
			(SELECT $6::timestamptz AS counted_at, $7::timestamptz AS day_start) k
		WHERE m.tenant_id = $1::uuid AND m.company_id = $2 AND m.warehouse_id = $3 AND m.product_id = $4
			AND COALESCE(m.product_variant_id, '') = $5 AND m.deleted_at IS NULL AND ` + movedSinceCountSQL + `
		GROUP BY mb.batch_id`
)

// unitsAtCount are the serial numbers and batches the books had of a tracked
// item on its shelf when it was counted, by the rule of stockAtCount: what is
// there now with the movements since undone. The caller holds the item's stock
// row when the answer has to agree with stockAtCount.
func unitsAtCount(ctx context.Context, q db.DBTX, resolved tenant.ResolvedScope, item countedItem, tracking productTracking, loc *time.Location) (shelfUnits, error) {
	units := shelfUnits{serials: map[string]bool{}, batches: map[string]types.CountedBatch{}}
	key := item.key
	place := []any{resolved.TenantID, resolved.CompanyID, key.WarehouseID, key.ProductID, key.VariantID}
	since := append(slices.Clone(place), item.at, countDayStart(item.at, loc))
	if tracking.serial {
		if err := readSerialsAtCount(ctx, q, units.serials, place, since); err != nil {
			return units, err
		}
	}
	if !tracking.batch {
		return units, nil
	}
	rows, err := q.Query(ctx, batchesOfProductSQL, resolved.TenantID, resolved.CompanyID, key.ProductID)
	if err != nil {
		return units, fmt.Errorf("batches when the shelf was counted: %w", err)
	}
	named := map[string]types.CountedBatch{}
	var id string
	var batch types.CountedBatch
	if _, err := pgx.ForEachRow(rows, []any{&id, &batch.BatchNumber, &batch.ExpiryDate}, func() error {
		named[id] = batch
		return nil
	}); err != nil {
		return units, fmt.Errorf("batches when the shelf was counted: %w", err)
	}
	ids := make([]string, 0, len(named))
	for id := range named {
		ids = append(ids, id)
	}
	places, err := loadBatchPlaces(ctx, resolved, q, ids)
	if err != nil {
		return units, err
	}
	if rows, err = q.Query(ctx, batchesMovedSQL, since...); err != nil {
		return units, fmt.Errorf("batches when the shelf was counted: %w", err)
	}
	moved := map[string]float64{}
	var quantity float64
	if _, err := pgx.ForEachRow(rows, []any{&id, &quantity}, func() error {
		moved[id] = quantity
		return nil
	}); err != nil {
		return units, fmt.Errorf("batches when the shelf was counted: %w", err)
	}
	for id, batch := range named {
		held := places.units[batchPlace{batchID: id, variantID: key.VariantID, warehouseID: key.WarehouseID}]
		batch.Quantity = money.Round(held-moved[id], money.MaxDecimals)
		units.batches[batch.BatchNumber] = batch
	}
	return units, nil
}

func readSerialsAtCount(ctx context.Context, q db.DBTX, serials map[string]bool, place, since []any) error {
	rows, err := q.Query(ctx, serialsHeldSQL, place...)
	if err != nil {
		return fmt.Errorf("serial numbers when the shelf was counted: %w", err)
	}
	var listed string
	if _, err := pgx.ForEachRow(rows, []any{&listed}, func() error {
		serials[listed] = true
		return nil
	}); err != nil {
		return fmt.Errorf("serial numbers when the shelf was counted: %w", err)
	}
	if rows, err = q.Query(ctx, serialsMovedSQL, since...); err != nil {
		return fmt.Errorf("serial numbers when the shelf was counted: %w", err)
	}
	var arrived bool
	if _, err := pgx.ForEachRow(rows, []any{&listed, &arrived}, func() error {
		for _, serial := range splitMovementSerials(strings.TrimSpace(listed)) {
			if arrived {
				delete(serials, serial)
			} else {
				serials[serial] = true
			}
		}
		return nil
	}); err != nil {
		return fmt.Errorf("serial numbers when the shelf was counted: %w", err)
	}
	return nil
}
