package service

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Batches move only here, with the stock line that names them. batches.quantity
// is a batch's total; batch_stock says how much of it is in each warehouse, per
// variant. A transfer moves units between warehouses, so it leaves the total
// alone: the difference between the two is what is in transit.

const (
	batchActive   = "active"
	batchDepleted = "depleted"
	batchOnHold   = "on_hold"
)

// batchRef names a batch the way documents do.
type batchRef struct{ productID, number string }

// batchPart is the signed units of one batch that a line moved.
type batchPart struct {
	batchID  string
	quantity float64
}

// batchPlace is where units of a batch are. Without a warehouse (or variant)
// it holds units whose place was never recorded.
type batchPlace struct{ batchID, variantID, warehouseID string }

// batchState is a locked batch as the lines before the current one leave it.
type batchState struct {
	id, status, expiry string
	quantity           float64
	registered         bool
	changed            bool
}

// checkedBatches merges a line's batches by number and checks they add up to
// its quantity.
func checkedBatches(batches []plugincaps.StockBatch, quantity float64) ([]plugincaps.StockBatch, error) {
	out := make([]plugincaps.StockBatch, 0, len(batches))
	index := make(map[string]int, len(batches))
	sum := 0.0
	for _, b := range batches {
		b.BatchNumber, b.ExpiryDate = strings.TrimSpace(b.BatchNumber), strings.TrimSpace(b.ExpiryDate)
		if b.BatchNumber == "" {
			return nil, apperr.Validation("every batch needs its batch number")
		}
		if !(b.Quantity > 0) || !plugincaps.StockQuantityFitsScale(b.Quantity) {
			return nil, apperr.Validation("batch " + b.BatchNumber + " needs a quantity above zero with at most four decimal places")
		}
		if b.ExpiryDate != "" {
			if _, err := time.Parse(time.DateOnly, b.ExpiryDate); err != nil {
				return nil, apperr.Validation("expiry_date must be YYYY-MM-DD")
			}
		}
		sum += b.Quantity
		i, seen := index[b.BatchNumber]
		if !seen {
			index[b.BatchNumber] = len(out)
			out = append(out, b)
			continue
		}
		if b.ExpiryDate != "" && out[i].ExpiryDate != "" && b.ExpiryDate != out[i].ExpiryDate {
			return nil, apperr.Validation("batch " + b.BatchNumber + " is given two expiry dates")
		}
		out[i].Quantity = money.Round(out[i].Quantity+b.Quantity, money.MaxDecimals)
		out[i].ExpiryDate = cmp.Or(out[i].ExpiryDate, b.ExpiryDate)
	}
	if math.Abs(sum-math.Abs(quantity)) > trackingEpsilon {
		return nil, apperr.Validation(fmt.Sprintf("batch quantities must add up to %v (got %v)", math.Abs(quantity), money.Round(sum, money.MaxDecimals)))
	}
	return out, nil
}

// moveStockBatches moves the batches the lines name, on rows locked in the
// stock transaction, and returns what each line's movement carried. A line
// already applied by an earlier attempt moves nothing. Batches are locked
// after the stock rows, in one order, by every path.
func (s *DefaultService) moveStockBatches(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	cmds []stockMutationCommand,
	applied map[stockMovementKey]appliedStockMovement,
	now time.Time,
) (map[stockMovementKey][]batchPart, error) {
	var moving []stockMutationCommand
	inbound := map[batchRef]bool{}
	for _, cmd := range cmds {
		if _, replay := applied[stockMovementDedupKey(cmd)]; replay || len(cmd.Batches) == 0 {
			continue
		}
		batches, err := checkedBatches(cmd.Batches, cmd.Delta)
		if err != nil {
			return nil, err
		}
		cmd.Batches = batches
		moving = append(moving, cmd)
		for _, b := range batches {
			ref := batchRef{cmd.ProductID, b.BatchNumber}
			inbound[ref] = inbound[ref] || cmd.Delta > 0
		}
	}
	if len(moving) == 0 {
		return nil, nil
	}
	states, err := s.lockBatchStates(ctx, resolved, inbound)
	if err != nil {
		return nil, err
	}
	places, err := loadBatchPlaces(ctx, states)
	if err != nil {
		return nil, err
	}
	today := ""
	if slices.ContainsFunc(moving, func(cmd stockMutationCommand) bool { return cmd.MovementType == "sale" }) {
		today = companyday.TodayString(ctx, s.deps.CRUD, resolved.CompanyID, now)
	}
	changed := map[batchPlace]bool{}
	parts := make(map[stockMovementKey][]batchPart, len(moving))
	for _, cmd := range moving {
		key := stockMovementDedupKey(cmd)
		for _, b := range cmd.Batches {
			state := states[batchRef{cmd.ProductID, b.BatchNumber}]
			delta := math.Copysign(b.Quantity, cmd.Delta)
			if delta < 0 {
				if err := checkBatchTake(cmd, b, state, today); err != nil {
					return nil, err
				}
			} else if err := state.setExpiry(b); err != nil {
				return nil, err
			}
			if places != nil {
				if err := movePlace(places, changed, cmd, b, state.id, delta); err != nil {
					return nil, err
				}
			}
			if !transferLegMovements[cmd.MovementType] {
				state.add(delta)
			}
			parts[key] = append(parts[key], batchPart{batchID: state.id, quantity: delta})
		}
	}
	for _, ref := range sortedBatchRefs(states) {
		if err := s.saveBatchState(ctx, resolved, ref, states[ref], now); err != nil {
			return nil, err
		}
	}
	return parts, saveBatchPlaces(ctx, resolved, places, changed)
}

func sortedBatchRefs[V any](refs map[batchRef]V) []batchRef {
	return slices.SortedFunc(maps.Keys(refs), func(a, b batchRef) int {
		return cmp.Or(cmp.Compare(a.productID, b.productID), cmp.Compare(a.number, b.number))
	})
}

// lockBatchStates locks the named batches one after the other. A batch that
// does not exist yet is registered by the first receipt that names it, under
// an advisory lock; a line that takes from it is refused later.
func (s *DefaultService) lockBatchStates(ctx context.Context, resolved tenant.ResolvedScope, inbound map[batchRef]bool) (map[batchRef]*batchState, error) {
	states := make(map[batchRef]*batchState, len(inbound))
	for _, ref := range sortedBatchRefs(inbound) {
		row, err := s.lockBatch(ctx, resolved, ref.productID, ref.number)
		if err != nil {
			return nil, err
		}
		if tx := db.TxFromContext(ctx); row == nil && inbound[ref] && tx != nil {
			identity := fmt.Sprintf("%q:%q:%q:%q", resolved.TenantID, resolved.CompanyID, ref.productID, ref.number)
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('stock-batch:' || $1::text, 0))", identity); err != nil {
				return nil, fmt.Errorf("lock new batch %s: %w", ref.number, err)
			}
			if row, err = s.lockBatch(ctx, resolved, ref.productID, ref.number); err != nil {
				return nil, err
			}
		}
		if row == nil {
			states[ref] = &batchState{id: uuid.New().String(), status: batchActive}
			continue
		}
		states[ref] = &batchState{
			id: conv.AsString(row["id"]), status: cmp.Or(strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))), batchActive),
			expiry: batchExpiryDay(row["expiry_date"]), quantity: conv.ToFloat64(row["quantity"]), registered: true,
		}
	}
	return states, nil
}

// batchExpiryDay is a batch's expiry_date as YYYY-MM-DD, empty when it has none.
func batchExpiryDay(value any) string {
	if day := conv.ToTime(value); !day.IsZero() {
		return day.UTC().Format(time.DateOnly)
	}
	return ""
}

// checkBatchTake refuses units a batch cannot give. A sale also needs the
// batch active and not expired: from its expiry day on, on the company's
// calendar. An adjustment, a transfer and a return to the supplier may take
// expired or held units, which is how they leave stock.
func checkBatchTake(cmd stockMutationCommand, b plugincaps.StockBatch, state *batchState, today string) error {
	if !state.registered {
		return apperr.Validation("batch " + b.BatchNumber + " is not registered")
	}
	if cmd.MovementType == "sale" {
		switch {
		case state.status == batchOnHold:
			return apperr.Validation("batch " + b.BatchNumber + " is on hold and cannot be sold")
		case state.status != batchActive:
			return apperr.Validation(fmt.Sprintf("batch %s is not active (status %s)", b.BatchNumber, state.status))
		case state.expiry != "" && state.expiry <= today:
			return apperr.Validation(fmt.Sprintf("batch %s expired on %s", b.BatchNumber, state.expiry))
		}
	}
	if state.quantity+trackingEpsilon < b.Quantity {
		return batchShort(cmd, b, state.quantity, "left")
	}
	return nil
}

func batchShort(cmd stockMutationCommand, b plugincaps.StockBatch, have float64, where string) error {
	message := fmt.Sprintf("batch %s has only %v unit(s) %s, %v requested", b.BatchNumber, have, where, b.Quantity)
	// The goods of a supplier return were there when the receipt was posted:
	// they were sold or moved since.
	if cmd.MovementType == "supplier_return" {
		return apperr.Conflict(message)
	}
	return apperr.Validation(message)
}

func (b *batchState) setExpiry(in plugincaps.StockBatch) error {
	if in.ExpiryDate == "" || in.ExpiryDate == b.expiry {
		return nil
	}
	if b.expiry != "" {
		return apperr.Conflict(fmt.Sprintf("batch %s already expires on %s, not %s", in.BatchNumber, b.expiry, in.ExpiryDate))
	}
	b.expiry, b.changed = in.ExpiryDate, true
	return nil
}

// add moves the batch's total. A batch on hold stays on hold: units that come
// back to it are held too.
func (b *batchState) add(delta float64) {
	b.quantity = max(0, money.Round(b.quantity+delta, money.MaxDecimals))
	b.changed = true
	switch {
	case b.status == batchOnHold:
	case b.quantity == 0:
		b.status = batchDepleted
	case b.status == batchDepleted:
		b.status = batchActive
	}
}

func (s *DefaultService) saveBatchState(ctx context.Context, resolved tenant.ResolvedScope, ref batchRef, state *batchState, now time.Time) error {
	row := map[string]any{"quantity": state.quantity, "status": state.status, "updated_at": now}
	if state.expiry != "" {
		row["expiry_date"] = state.expiry
	}
	if state.registered {
		if !state.changed {
			return nil
		}
		if _, err := s.Repo().Update(ctx, "Batch", state.id, row); err != nil {
			return fmt.Errorf("update batch %s: %w", ref.number, err)
		}
		return nil
	}
	row["id"], row["tenant_id"], row["company_id"] = state.id, resolved.TenantID, resolved.CompanyID
	row["product_id"], row["batch_number"], row["created_at"] = ref.productID, ref.number, now
	if _, err := s.Repo().Create(ctx, "Batch", row); err != nil {
		return fmt.Errorf("register batch %s: %w", ref.number, err)
	}
	return nil
}

const batchPlacesSQL = `SELECT batch_id, COALESCE(product_variant_id, ''), COALESCE(warehouse_id, ''), quantity::float8
	FROM batch_stock WHERE batch_id = ANY($1)`

// loadBatchPlaces reads where the batches' units are; their batch rows are
// locked, which is what every writer of batch_stock holds. It is nil without a
// transaction to read in.
func loadBatchPlaces(ctx context.Context, states map[batchRef]*batchState) (map[batchPlace]float64, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil, nil
	}
	ids := make([]string, 0, len(states))
	for _, state := range states {
		ids = append(ids, state.id)
	}
	rows, err := tx.Query(ctx, batchPlacesSQL, ids)
	if err != nil {
		return nil, fmt.Errorf("load batch stock: %w", err)
	}
	defer rows.Close()
	places := map[batchPlace]float64{}
	for rows.Next() {
		var place batchPlace
		var quantity float64
		if err := rows.Scan(&place.batchID, &place.variantID, &place.warehouseID, &quantity); err != nil {
			return nil, fmt.Errorf("read batch stock: %w", err)
		}
		places[place] = quantity
	}
	return places, rows.Err()
}

// drawPlaces are the places a line of one warehouse and variant takes a
// batch's units from, in order: its own, then units whose variant or warehouse
// was never recorded.
func drawPlaces(batchID, variantID, warehouseID string) []batchPlace {
	places := []batchPlace{
		{batchID, variantID, warehouseID}, {batchID, "", warehouseID}, {batchID, variantID, ""}, {batchID, "", ""},
	}
	return slices.Compact(places) // without a variant they come in equal pairs
}

func movePlace(places map[batchPlace]float64, changed map[batchPlace]bool, cmd stockMutationCommand, b plugincaps.StockBatch, batchID string, delta float64) error {
	draw := drawPlaces(batchID, cmd.VariantID, cmd.WarehouseID)
	if delta > 0 {
		places[draw[0]] = money.Round(places[draw[0]]+delta, money.MaxDecimals)
		changed[draw[0]] = true
		return nil
	}
	need, have := -delta, 0.0
	for _, place := range draw {
		have += places[place]
		take := min(need, places[place])
		if take <= 0 {
			continue
		}
		places[place] = money.Round(places[place]-take, money.MaxDecimals)
		changed[place] = true
		need = money.Round(need-take, money.MaxDecimals)
	}
	if need > 0 {
		return batchShort(cmd, b, money.Round(have, money.MaxDecimals), "in this warehouse")
	}
	return nil
}

const batchUnitsAtSQL = `SELECT COALESCE(SUM(quantity), 0)::float8 FROM batch_stock
	WHERE batch_id = $1 AND (warehouse_id = $2 OR warehouse_id IS NULL)
		AND (product_variant_id IS NULL OR product_variant_id = NULLIF($3, ''))`

// batchUnitsAt is how many units of the batch a line of the warehouse and
// variant could take (see drawPlaces), or total when there is no transaction to
// read in. It locks nothing: the line that moves them checks again.
func batchUnitsAt(ctx context.Context, batchID string, total float64, variantID, warehouseID string) (float64, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return total, nil
	}
	var units float64
	if err := tx.QueryRow(ctx, batchUnitsAtSQL, batchID, warehouseID, variantID).Scan(&units); err != nil {
		return 0, fmt.Errorf("read batch stock: %w", err)
	}
	return units, nil
}

const saveBatchPlaceSQL = `INSERT INTO batch_stock (tenant_id, company_id, batch_id, product_variant_id, warehouse_id, quantity)
	VALUES ($1::uuid, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6::numeric)
	ON CONFLICT ON CONSTRAINT batch_stock_place_key DO UPDATE SET quantity = EXCLUDED.quantity, updated_at = NOW()`

func saveBatchPlaces(ctx context.Context, resolved tenant.ResolvedScope, places map[batchPlace]float64, changed map[batchPlace]bool) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	for place := range changed {
		if _, err := tx.Exec(ctx, saveBatchPlaceSQL, resolved.TenantID, resolved.CompanyID,
			place.batchID, place.variantID, place.warehouseID, places[place]); err != nil {
			return fmt.Errorf("save batch stock: %w", err)
		}
	}
	return nil
}

const recordMovementBatchesSQL = `INSERT INTO stock_movement_batches (tenant_id, company_id, stock_movement_id, batch_id, quantity)
	SELECT $1::uuid, $2, moved.movement_id, moved.batch_id, moved.quantity
	FROM unnest($3::text[], $4::text[], $5::float8[]) AS moved(movement_id, batch_id, quantity)`

// recordMovementBatches stores what each movement carried of every batch, once
// the movements are written.
func recordMovementBatches(ctx context.Context, resolved tenant.ResolvedScope, carried map[string][]batchPart) error {
	tx := db.TxFromContext(ctx)
	if tx == nil || len(carried) == 0 {
		return nil
	}
	var movements, batches []string
	var quantities []float64
	for movementID, parts := range carried {
		for _, part := range parts {
			movements, batches = append(movements, movementID), append(batches, part.batchID)
			quantities = append(quantities, part.quantity)
		}
	}
	if _, err := tx.Exec(ctx, recordMovementBatchesSQL, resolved.TenantID, resolved.CompanyID, movements, batches, quantities); err != nil {
		return fmt.Errorf("record movement batches: %w", err)
	}
	return nil
}

// loseBatchUnits takes units that were lost in transit out of the batch's
// total: they are already in no warehouse.
func (s *DefaultService) loseBatchUnits(ctx context.Context, resolved tenant.ResolvedScope, ref batchRef, quantity float64, now time.Time) error {
	states, err := s.lockBatchStates(ctx, resolved, map[batchRef]bool{ref: false})
	if err != nil {
		return err
	}
	state := states[ref]
	if !state.registered {
		return apperr.Validation("batch " + ref.number + " is not registered")
	}
	if state.quantity+trackingEpsilon < quantity {
		return apperr.Validation(fmt.Sprintf("batch %s has only %v unit(s) left, %v were lost", ref.number, state.quantity, quantity))
	}
	state.add(-quantity)
	return s.saveBatchState(ctx, resolved, ref, state, now)
}
