package service

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A tracked item is counted by naming what is on the shelf: its serial
// numbers, or the quantity of each batch. Finishing the count compares them
// with what the books had there when the shelf was counted, and approving it
// writes off the units that were missing and brings in the ones found.

// countDifference is what approving a count moves of a tracked line's units.
type countDifference struct {
	SerialsMissing []string `json:"serials_missing,omitempty"`
	SerialsFound   []string `json:"serials_found,omitempty"`
	// Batches are the batches that differ, by how much.
	Batches []types.CountedBatch `json:"batches,omitempty"`
}

func (d countDifference) empty() bool {
	return len(d.SerialsMissing) == 0 && len(d.SerialsFound) == 0 && len(d.Batches) == 0
}

// countTracking is how an item is counted. One kept by serial number is never
// also counted by batch, as it is never sold by batch.
func (s *DefaultService) countTracking(ctx context.Context, resolved tenant.ResolvedScope, keys []types.StockKey) (map[types.StockKey]productTracking, error) {
	out := make(map[types.StockKey]productTracking, len(keys))
	catalog, ok, err := s.stockFacts(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		for _, key := range keys {
			t, err := s.trackingOf(ctx, key.ProductID, key.VariantID)
			if err != nil {
				return nil, err
			}
			t.batch = t.batch && !t.serial
			out[key] = t
		}
		return out, nil
	}
	asked := make([]plugincaps.TrackingKey, len(keys))
	for i, key := range keys {
		asked[i] = plugincaps.TrackingKey{ProductID: key.ProductID, VariantID: key.VariantID}
	}
	flags, err := catalog.ProductTracking(ctx, resolved.TenantID, resolved.CompanyID, asked)
	if err != nil {
		return nil, err
	}
	for i, key := range keys {
		f := flags[asked[i]]
		out[key] = productTracking{serial: f.Serial, batch: f.Batch && !f.Serial, name: cmp.Or(f.Name, key.ProductID)}
	}
	return out, nil
}

// readCountedUnits checks the units named on a line and returns them with the
// quantity they come to. The quantity is quantity itself for an item that is
// not tracked.
func readCountedUnits(tracking productTracking, serials []string, batches []types.CountedBatch, quantity *float64) ([]string, []types.CountedBatch, *float64, error) {
	serials, err := cleanSerials(serials)
	if err != nil {
		return nil, nil, nil, err
	}
	switch {
	case !tracking.serial && len(serials) > 0:
		return nil, nil, nil, apperr.Validation(tracking.name + " is not kept by serial number; count how many there are")
	case !tracking.batch && len(batches) > 0:
		return nil, nil, nil, apperr.Validation(tracking.name + " is not kept by batch; count how many there are")
	}
	var units float64
	switch {
	case tracking.serial:
		if len(serials) == 0 && quantity == nil {
			return nil, nil, nil, nil
		}
		slices.Sort(serials)
		units = float64(len(serials))
	case tracking.batch:
		if len(batches) == 0 && quantity == nil {
			return nil, nil, nil, nil
		}
		if batches, units, err = cleanCountedBatches(batches); err != nil {
			return nil, nil, nil, err
		}
	default:
		return nil, nil, quantity, nil
	}
	if quantity != nil && math.Abs(*quantity-units) > trackingEpsilon {
		named := "the serial numbers"
		if tracking.batch {
			named = "the batches"
		}
		return nil, nil, nil, apperr.Validation(fmt.Sprintf("%s: %s come to %s, not %s", tracking.name, named, plainQuantity(units), plainQuantity(*quantity)))
	}
	return serials, batches, &units, nil
}

// cleanCountedBatches merges a line's batches by number. A batch counted as
// zero says that none of it was found.
func cleanCountedBatches(batches []types.CountedBatch) ([]types.CountedBatch, float64, error) {
	merged := map[string]types.CountedBatch{}
	total := 0.0
	for _, b := range batches {
		b.BatchNumber, b.ExpiryDate = strings.TrimSpace(b.BatchNumber), strings.TrimSpace(b.ExpiryDate)
		if b.BatchNumber == "" {
			return nil, 0, apperr.Validation("every batch needs its batch number")
		}
		if b.Quantity < 0 || !plugincaps.StockQuantityFitsScale(b.Quantity) {
			return nil, 0, apperr.Validation("batch " + b.BatchNumber + ": count zero or more, with at most 4 decimals")
		}
		if b.ExpiryDate != "" {
			if _, err := time.Parse(time.DateOnly, b.ExpiryDate); err != nil {
				return nil, 0, apperr.Validation("batch " + b.BatchNumber + ": its expiry date must be YYYY-MM-DD")
			}
		}
		if have, seen := merged[b.BatchNumber]; seen {
			if b.ExpiryDate != "" && have.ExpiryDate != "" && b.ExpiryDate != have.ExpiryDate {
				return nil, 0, apperr.Validation("batch " + b.BatchNumber + " is given two expiry dates")
			}
			b.Quantity, b.ExpiryDate = money.Round(b.Quantity+have.Quantity, money.MaxDecimals), cmp.Or(have.ExpiryDate, b.ExpiryDate)
		}
		merged[b.BatchNumber] = b
	}
	out := slices.SortedFunc(maps.Values(merged), func(a, b types.CountedBatch) int { return cmp.Compare(a.BatchNumber, b.BatchNumber) })
	for _, b := range out {
		total = money.Round(total+b.Quantity, money.MaxDecimals)
	}
	return out, total, nil
}

// unitDifference compares the units counted with what the books had.
func unitDifference(serials []string, batches []types.CountedBatch, books shelfUnits) countDifference {
	var d countDifference
	found := map[string]bool{}
	for _, serial := range serials {
		found[serial] = true
		if !books.serials[serial] {
			d.SerialsFound = append(d.SerialsFound, serial)
		}
	}
	for _, serial := range slices.Sorted(maps.Keys(books.serials)) {
		if !found[serial] {
			d.SerialsMissing = append(d.SerialsMissing, serial)
		}
	}
	counted := map[string]types.CountedBatch{}
	for _, b := range batches {
		counted[b.BatchNumber] = b
	}
	numbers := map[string]bool{}
	for number := range counted {
		numbers[number] = true
	}
	for number := range books.batches {
		numbers[number] = true
	}
	for _, number := range slices.Sorted(maps.Keys(numbers)) {
		b, had := counted[number], books.batches[number]
		diff := money.Round(b.Quantity-had.Quantity, money.MaxDecimals)
		if diff == 0 {
			continue
		}
		// A known batch keeps its own expiry date; it is not the count's to change.
		expiry := had.ExpiryDate
		if _, known := books.batches[number]; !known {
			expiry = b.ExpiryDate
		}
		d.Batches = append(d.Batches, types.CountedBatch{BatchNumber: number, ExpiryDate: expiry, Quantity: diff})
	}
	return d
}

// checkFoundSerials refuses serial numbers a count cannot bring into the
// warehouse, saying what to do about each: only a new one, one written off
// before, or one whose warehouse was never recorded can be found.
func (s *DefaultService) checkFoundSerials(ctx context.Context, resolved tenant.ResolvedScope, key types.StockKey, name string, found []string) error {
	if len(found) == 0 {
		return nil
	}
	if err := CheckNewSerials(found); err != nil {
		return err
	}
	for chunk := range slices.Chunk(found, valuationIDChunk) {
		rows, err := s.Repo().ListData(ctx, "SerialNumber", map[string]any{
			"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "serial": map[string]any{"$in": chunk},
		}, int32(len(chunk)+1), 0)
		if err != nil {
			return fmt.Errorf("find counted serial numbers: %w", err)
		}
		for _, row := range rows {
			if err := s.foundSerialProblem(ctx, resolved, key, name, row); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *DefaultService) foundSerialProblem(ctx context.Context, resolved tenant.ResolvedScope, key types.StockKey, name string, row map[string]any) error {
	serial := conv.AsString(row["serial"])
	if conv.AsString(row["product_id"]) != key.ProductID {
		return apperr.Validation("Serial number " + serial + " belongs to another item, not to " + name + ".")
	}
	if variant := conv.AsString(row["product_variant_id"]); variant != "" && variant != key.VariantID {
		return apperr.Validation("Serial number " + serial + " belongs to another variant of " + name + ".")
	}
	switch at := conv.AsString(row["warehouse_id"]); serialState(row) {
	case serialWrittenOff:
		return nil
	case serialAvailable:
		if at == "" || at == key.WarehouseID {
			return nil
		}
		return apperr.Validation("Serial number " + serial + " is in the books of another warehouse. Transfer it here, or leave it out of the count.")
	case serialInTransit:
		return apperr.Validation("Serial number " + serial + " is on its way on a stock transfer. Receive the transfer, or leave it out of the count.")
	case "sold":
		return apperr.Validation("Serial number " + serial + " is recorded as sold. Take it back as a return, or leave it out of the count.")
	default:
		return apperr.Validation(fmt.Sprintf("Serial number %s is recorded as %s. Leave it out of the count.", serial, strings.ReplaceAll(serialState(row), "_", " ")))
	}
}

// countPosting is what approving a count moves: the stock lines, and the
// serial numbers that change with them.
type countPosting struct {
	lines []types.StockUpdateItem
	// variances are the lines' net differences, as they are valued.
	variances []types.StockUpdateItem
	// judged are the differences an approver answers for: units found do not
	// make up for others of the same item that are missing.
	judged         []types.StockUpdateItem
	missing, found []trackedMove
}

// stockCountPosting turns the counted lines into stock moves. A tracked line
// moves the units it found and the ones it misses separately, each naming
// them; what is left of its difference are units the books never named.
func (s *DefaultService) stockCountPosting(ctx context.Context, resolved tenant.ResolvedScope, items []map[string]any, warehouseID string) (*countPosting, error) {
	variances, err := stockCountVarianceLines(items, warehouseID)
	if err != nil {
		return nil, err
	}
	out := &countPosting{variances: variances}
	left := make(map[types.StockKey]float64, len(variances))
	for _, line := range variances {
		left[types.StockKey{ProductID: line.ProductID, VariantID: line.VariantID, WarehouseID: warehouseID}] = line.QuantityChange
	}
	named := map[types.StockKey]bool{}
	for _, item := range items {
		difference, counted, err := storedDifference(item)
		if err != nil {
			return nil, err
		}
		key := types.StockKey{ProductID: conv.AsString(item["product_id"]), VariantID: conv.AsString(item["product_variant_id"]), WarehouseID: warehouseID}
		named[key] = counted
		if !difference.empty() {
			left[key] = money.Round(left[key]-out.addUnits(key, difference), money.MaxDecimals)
		}
	}
	var unnamed []types.StockUpdateItem
	for _, line := range variances {
		key := types.StockKey{ProductID: line.ProductID, VariantID: line.VariantID, WarehouseID: warehouseID}
		if !named[key] {
			unnamed = append(unnamed, line)
		}
	}
	if err := s.refuseTrackedLines(ctx, "a stock count difference", unnamed); err != nil {
		return nil, err
	}
	units := map[types.StockKey]bool{}
	for _, line := range out.lines {
		units[types.StockKey{ProductID: line.ProductID, VariantID: line.VariantID, WarehouseID: warehouseID}] = true
	}
	out.judged = slices.Clone(out.lines)
	for _, key := range slices.SortedFunc(maps.Keys(left), compareStockKeys) {
		if left[key] == 0 {
			continue
		}
		line := countMove(key, left[key], stockCountReference)
		out.lines = append(out.lines, line)
		if !units[key] {
			out.judged = append(out.judged, line)
		}
	}
	return out, nil
}

func compareStockKeys(a, b types.StockKey) int {
	return cmp.Or(cmp.Compare(a.ProductID, b.ProductID), cmp.Compare(a.WarehouseID, b.WarehouseID), cmp.Compare(a.VariantID, b.VariantID))
}

func countMove(key types.StockKey, quantity float64, reference string) types.StockUpdateItem {
	return types.StockUpdateItem{
		ProductID: key.ProductID, VariantID: key.VariantID, WarehouseID: key.WarehouseID,
		QuantityChange: quantity, ReferenceType: reference,
	}
}

// addUnits adds the moves of a tracked line's units, the found ones first so
// that a swap never takes the stock below zero on the way, and returns what
// they come to.
func (p *countPosting) addUnits(key types.StockKey, d countDifference) float64 {
	move := trackedMove{productID: key.ProductID, variantID: key.VariantID, warehouseID: key.WarehouseID}
	found := countMove(key, float64(len(d.SerialsFound)), stockCountFoundReference)
	missing := countMove(key, -float64(len(d.SerialsMissing)), stockCountMissingReference)
	found.SerialNumbers, missing.SerialNumbers = d.SerialsFound, d.SerialsMissing
	for _, b := range d.Batches {
		into, units := &found, plugincaps.StockBatch{BatchNumber: b.BatchNumber, ExpiryDate: b.ExpiryDate, Quantity: b.Quantity}
		if b.Quantity < 0 {
			into, units.Quantity, units.ExpiryDate = &missing, -b.Quantity, ""
		}
		into.Batches = append(into.Batches, units)
		into.QuantityChange = money.Round(into.QuantityChange+b.Quantity, money.MaxDecimals)
	}
	if found.QuantityChange != 0 {
		p.lines = append(p.lines, found)
	}
	if missing.QuantityChange != 0 {
		p.lines = append(p.lines, missing)
	}
	if len(d.SerialsFound) > 0 {
		move.serials = d.SerialsFound
		p.found = append(p.found, move)
	}
	if len(d.SerialsMissing) > 0 {
		move.serials = d.SerialsMissing
		p.missing = append(p.missing, move)
	}
	return found.QuantityChange + missing.QuantityChange
}

// storedDifference is a counted line's difference in units, and whether the
// line named its units at all.
func storedDifference(item map[string]any) (countDifference, bool, error) {
	var d countDifference
	raw := item["differences"]
	if raw == nil {
		return d, false, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return d, false, fmt.Errorf("read a stock count's differences: %w", err)
	}
	if err := json.Unmarshal(encoded, &d); err != nil {
		return d, false, fmt.Errorf("read a stock count's differences: %w", err)
	}
	return d, true, nil
}

// moveCountedSerials writes off the serial numbers that were missing and makes
// the found ones available. One that moved since the count was finished is not
// what the count says it is, so the count goes back to be counted again.
func (s *DefaultService) moveCountedSerials(ctx context.Context, resolved tenant.ResolvedScope, posting *countPosting, source string, now time.Time) error {
	var serials []string
	for _, move := range slices.Concat(posting.missing, posting.found) {
		serials = append(serials, move.serials...)
	}
	rows, err := s.lockSerials(ctx, resolved, serials)
	if err != nil {
		return err
	}
	for _, move := range posting.missing {
		for _, serial := range move.serials {
			if row := rows[serial]; row == nil || serialState(row) != serialAvailable || conv.AsString(row["warehouse_id"]) != move.warehouseID {
				return apperr.Conflict("Serial number " + serial + " was counted as missing and has moved since. Send this count back to counting and count its item again.")
			}
		}
		if err := s.takeSerials(ctx, resolved, move, serialWrittenOff, now); err != nil {
			return err
		}
	}
	for _, move := range posting.found {
		var register []string
		for _, serial := range move.serials {
			row := rows[serial]
			if row == nil || serialState(row) == serialWrittenOff {
				register = append(register, serial)
				continue
			}
			if serialState(row) != serialAvailable || conv.AsString(row["warehouse_id"]) != "" || conv.AsString(row["product_id"]) != move.productID {
				return apperr.Conflict("Serial number " + serial + " was found by this count and has moved since. Send this count back to counting and count its item again.")
			}
			patch := map[string]any{"warehouse_id": move.warehouseID, "updated_at": now}
			if move.variantID != "" {
				patch["product_variant_id"] = move.variantID
			}
			if _, err := s.Repo().Update(ctx, "SerialNumber", conv.AsString(row["id"]), patch); err != nil {
				return fmt.Errorf("place serial number %s: %w", serial, err)
			}
		}
		move.serials = register
		if err := s.putSerials(ctx, resolved, move, "", source, now); err != nil {
			return err
		}
	}
	return nil
}
