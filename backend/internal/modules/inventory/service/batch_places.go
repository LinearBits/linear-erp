package service

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// batchPlaces is where the units of some batches are. A batch's places always
// add up to its total less what is in transit: units that were counted into or
// out of a batch without saying where (by a release that did not keep places)
// are found from that difference, and from where the stock levels have more or
// fewer goods than the batches there.
type batchPlaces struct {
	resolved tenant.ResolvedScope
	q        db.DBTX
	units    map[batchPlace]float64
	byBatch  map[string][]batchPlace
	changed  map[batchPlace]bool
	names    map[string]string // of the warehouses
	products map[string]string // by batch
	transit  map[string]float64
	// over is, by product and warehouse, the units its batches have on record
	// there less the goods on hand. It is read when it is first needed.
	over map[string]map[string]float64
}

const batchPlacesSQL = `SELECT b.id, b.product_id, COALESCE(b.quantity, 0)::float8,
		COALESCE((
			SELECT SUM(i.quantity) FROM stock_transfer_items i
			JOIN stock_transfers t ON t.id = i.stock_transfer_id
			WHERE i.product_id = b.product_id AND i.batch_id = b.id AND i.deleted_at IS NULL AND t.deleted_at IS NULL
				AND LOWER(COALESCE(t.status, '')) = 'in_transit'
		), 0)::float8,
		COALESCE(p.product_variant_id, ''), COALESCE(p.warehouse_id, ''), COALESCE(w.name, ''), COALESCE(p.quantity, 0)::float8
	FROM batches b
	LEFT JOIN batch_stock p ON p.batch_id = b.id
	LEFT JOIN warehouses w ON w.id = p.warehouse_id
	WHERE b.tenant_id = $1::uuid AND b.company_id = $2 AND b.id = ANY($3)`

func loadBatchPlaces(ctx context.Context, resolved tenant.ResolvedScope, q db.DBTX, batchIDs []string) (*batchPlaces, error) {
	places := &batchPlaces{
		resolved: resolved, q: q, units: map[batchPlace]float64{}, changed: map[batchPlace]bool{},
		names: map[string]string{}, products: map[string]string{}, transit: map[string]float64{},
		over: map[string]map[string]float64{},
	}
	rows, err := q.Query(ctx, batchPlacesSQL, resolved.TenantID, resolved.CompanyID, batchIDs)
	if err != nil {
		return nil, fmt.Errorf("load batch stock: %w", err)
	}
	missing := map[string]float64{}
	var place batchPlace
	var product, warehouse string
	var total, transit, quantity float64
	_, err = pgx.ForEachRow(rows, []any{&place.batchID, &product, &total, &transit, &place.variantID, &place.warehouseID, &warehouse, &quantity}, func() error {
		if _, seen := missing[place.batchID]; !seen {
			missing[place.batchID] = max(0, total-transit)
			places.products[place.batchID], places.transit[place.batchID] = product, transit
		}
		missing[place.batchID] -= quantity
		places.units[place], places.names[place.warehouseID] = quantity, warehouse
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read batch stock: %w", err)
	}
	for _, batchID := range slices.Sorted(maps.Keys(missing)) {
		if err := places.settle(ctx, batchID, money.Round(missing[batchID], money.MaxDecimals)); err != nil {
			return nil, err
		}
	}
	return places, nil
}

// lockedBatchPlaces reads where the batches' units are; their batch rows are
// locked, which is what every writer of batch_stock holds. It is nil without a
// transaction to read in.
func (s *DefaultService) lockedBatchPlaces(ctx context.Context, resolved tenant.ResolvedScope, states map[batchRef]*batchState) (*batchPlaces, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil, nil
	}
	ids := make([]string, 0, len(states))
	for _, state := range states {
		ids = append(ids, state.id)
	}
	return loadBatchPlaces(ctx, resolved, tx, ids)
}

func (p *batchPlaces) add(place batchPlace, delta float64) {
	if _, known := p.units[place]; !known && p.byBatch != nil {
		p.byBatch[place.batchID] = append(p.byBatch[place.batchID], place)
	}
	p.units[place] = money.Round(p.units[place]+delta, money.MaxDecimals)
	p.changed[place] = true
}

// of is the batch's places with a warehouse, the fullest first, and those
// without one.
func (p *batchPlaces) of(batchID string) (placed, unplaced []batchPlace) {
	// Index membership only. A move can change which place is fullest.
	if p.byBatch == nil {
		p.byBatch = make(map[string][]batchPlace, len(p.products))
		for place := range p.units {
			p.byBatch[place.batchID] = append(p.byBatch[place.batchID], place)
		}
	}
	places := p.byBatch[batchID]
	slices.SortFunc(places, func(a, b batchPlace) int {
		return cmp.Or(cmp.Compare(p.units[b], p.units[a]), cmp.Compare(a.warehouseID, b.warehouseID), cmp.Compare(a.variantID, b.variantID))
	})
	for _, place := range places {
		if place.warehouseID == "" {
			unplaced = append(unplaced, place)
		} else {
			placed = append(placed, place)
		}
	}
	return placed, unplaced
}

// settle makes the batch's places add up. Units that came without a place have
// none. Units that went without one are taken from where the goods on hand say
// they are gone, then from those without a place, then from the fullest.
func (p *batchPlaces) settle(ctx context.Context, batchID string, missing float64) error {
	if missing > 0 {
		p.add(batchPlace{batchID: batchID}, missing)
	}
	if missing >= 0 {
		return nil
	}
	over, err := p.overstated(ctx, p.products[batchID])
	if err != nil {
		return err
	}
	gone := -missing
	take := func(place batchPlace, most float64) {
		units := min(gone, p.units[place], most)
		if units <= 0 {
			return
		}
		p.add(place, -units)
		gone = money.Round(gone-units, money.MaxDecimals)
		if place.warehouseID != "" {
			over[place.warehouseID] -= units
		}
	}
	placed, unplaced := p.of(batchID)
	for _, place := range placed {
		take(place, over[place.warehouseID])
	}
	for _, place := range slices.Concat(unplaced, placed) {
		take(place, gone)
	}
	return nil
}

const batchesOverStockSQL = `SELECT warehouse_id, SUM(quantity)::float8 FROM (
		SELECT p.warehouse_id, p.quantity FROM batches b JOIN batch_stock p ON p.batch_id = b.id
		WHERE b.tenant_id = $1::uuid AND b.company_id = $2 AND b.product_id = $3 AND b.deleted_at IS NULL
		UNION ALL
		SELECT warehouse_id, -COALESCE(quantity_on_hand, 0) FROM stock_levels
		WHERE tenant_id = $1::uuid AND company_id = $2 AND product_id = $3 AND deleted_at IS NULL
	) counted
	WHERE warehouse_id IS NOT NULL
	GROUP BY warehouse_id`

func (p *batchPlaces) overstated(ctx context.Context, productID string) (map[string]float64, error) {
	if over, read := p.over[productID]; read {
		return over, nil
	}
	rows, err := p.q.Query(ctx, batchesOverStockSQL, p.resolved.TenantID, p.resolved.CompanyID, productID)
	if err != nil {
		return nil, fmt.Errorf("compare batches with stock levels: %w", err)
	}
	over := map[string]float64{}
	var warehouse string
	var units float64
	if _, err := pgx.ForEachRow(rows, []any{&warehouse, &units}, func() error {
		over[warehouse] = units
		return nil
	}); err != nil {
		return nil, fmt.Errorf("compare batches with stock levels: %w", err)
	}
	p.over[productID] = over
	return over, nil
}

// drawPlaces are the places a line of one warehouse and variant takes a
// batch's units from, in order: its own, then units whose variant or warehouse
// was never recorded.
func drawPlaces(at batchPlace) []batchPlace {
	places := []batchPlace{at, {at.batchID, "", at.warehouseID}, {at.batchID, at.variantID, ""}, {at.batchID, "", ""}}
	return slices.Compact(places) // without a variant they come in equal pairs
}

// claim takes up to need units from those of the batch whose variant or
// warehouse was never recorded: a count found them on this shelf, so they are
// the units the batch already has, not more of it.
func (p *batchPlaces) claim(at batchPlace, need float64) float64 {
	claimed := 0.0
	for _, place := range drawPlaces(at)[1:] {
		units := min(money.Round(need-claimed, money.MaxDecimals), p.units[place])
		if units > 0 {
			p.add(place, -units)
			claimed = money.Round(claimed+units, money.MaxDecimals)
		}
	}
	return claimed
}

// draw is what each place gives a line that takes up to need units: its own
// places, then other warehouses that have more of the product's batches on
// record than goods on hand, as far as this one has goods no batch accounts
// for. Those units were moved here without saying so.
func (p *batchPlaces) draw(ctx context.Context, at batchPlace, productID string, need float64) (map[batchPlace]float64, float64, error) {
	out, have := map[batchPlace]float64{}, 0.0
	take := func(place batchPlace, most float64) float64 {
		available := min(p.units[place], most)
		if available <= 0 || have >= need {
			return 0
		}
		units := min(money.Round(need-have, money.MaxDecimals), available)
		if units <= 0 {
			return 0
		}
		out[place] += units
		have = money.Round(have+units, money.MaxDecimals)
		return units
	}
	for _, place := range drawPlaces(at) {
		take(place, need)
	}
	if have >= need {
		return out, have, nil
	}
	over, err := p.overstated(ctx, productID)
	if err != nil {
		return nil, 0, err
	}
	unexplained := -over[at.warehouseID]
	if unexplained <= 0 {
		return out, have, nil
	}
	// A warehouse's excess covers its generic and variant-specific places together.
	drawn := make(map[string]float64)
	placed, _ := p.of(at.batchID)
	for _, place := range placed {
		warehouse := place.warehouseID
		if warehouse == at.warehouseID || (place.variantID != "" && place.variantID != at.variantID) {
			continue
		}
		units := take(place, min(unexplained, over[warehouse]-drawn[warehouse]))
		drawn[warehouse] += units
		unexplained -= units
		if unexplained <= 0 || have >= need {
			break
		}
	}
	return out, have, nil
}

// move puts delta units in a place, or takes them from the places a line there
// draws on. It returns the units there were to take, and takes none when they
// are too few.
func (p *batchPlaces) move(ctx context.Context, at batchPlace, productID string, delta float64) (float64, error) {
	if delta > 0 {
		p.add(at, delta)
		return 0, nil
	}
	taken, have, err := p.draw(ctx, at, productID, -delta)
	if err != nil || have+delta < 0 {
		return have, err
	}
	for place, units := range taken {
		p.add(place, -units)
		if place.warehouseID != "" && place.warehouseID != at.warehouseID {
			p.over[productID][place.warehouseID] -= units
			p.over[productID][at.warehouseID] += units
		}
	}
	return have, nil
}

// batchUnitsAt is how many units of the batch a line of the warehouse and
// variant could take (see draw), or total when there is no transaction to read
// in. It locks nothing: the line that moves them checks again.
func batchUnitsAt(ctx context.Context, resolved tenant.ResolvedScope, productID string, at batchPlace, total float64) (float64, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return total, nil
	}
	places, err := loadBatchPlaces(ctx, resolved, tx, []string{at.batchID})
	if err != nil {
		return 0, err
	}
	_, have, err := places.draw(ctx, at, productID, total)
	return have, err
}
