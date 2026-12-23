package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	makeableItemLimit = 200
	madeItemsPage     = 25
	madeItemsMaxPage  = 100
)

// ListMakeableItems lists the products kept in stock that have a list of
// parts, with how many the warehouse has and how many it can make.
func (s *DefaultService) ListMakeableItems(ctx context.Context, req types.ListMakeableItemsRequest) (*types.ListMakeableItemsResponse, error) {
	warehouseID := strings.TrimSpace(req.WarehouseID)
	if warehouseID == "" {
		return nil, apperr.Validation("warehouse_id is required")
	}
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	items, err := s.madeAheadItems(ctx, resolved.TenantID, resolved.CompanyID, strings.TrimSpace(req.Search), makeableItemLimit+1)
	if err != nil {
		return nil, s.LogInfraError(ctx, "makeable_items.list", err)
	}
	out := &types.ListMakeableItemsResponse{Items: []types.MakeableItem{}, More: len(items) > makeableItemLimit}
	items = items[:min(len(items), makeableItemLimit)]
	if len(items) == 0 {
		return out, nil
	}
	products := make([]string, len(items))
	for i, item := range items {
		products[i] = item.ProductID
	}
	lists, err := s.productParts(ctx, resolved.TenantID, resolved.CompanyID, products)
	if err != nil {
		return nil, s.LogInfraError(ctx, "makeable_items.parts", err)
	}
	for _, list := range lists {
		for _, part := range list.Parts {
			products = append(products, part.ProductID)
		}
	}
	stock, err := warehouseOnHand(ctx, q, resolved, warehouseID, products)
	if err != nil {
		return nil, s.LogInfraError(ctx, "makeable_items.stock", err)
	}
	for _, item := range items {
		list, _ := lists.Of(item.ProductID, item.VariantID)
		supply := supplyOf(list, func(part plugincaps.ProductPart) float64 { return stock[stockItem{part.ProductID, part.VariantID}] })
		out.Items = append(out.Items, types.MakeableItem{
			ProductID: item.ProductID, VariantID: item.VariantID, Name: item.Name, UnitOfMeasure: item.Unit,
			OnHand: stock[stockItem{item.ProductID, item.VariantID}], CanMake: supply.Available, LimitedBy: supply.LimitedBy, Problem: supply.Problem,
		})
	}
	return out, nil
}

// PreviewMakeItems says what making a quantity takes, what is missing for it
// and what one finished unit would cost, at the parts' costs as they are now.
func (s *DefaultService) PreviewMakeItems(ctx context.Context, req types.PreviewMakeItemsRequest) (*types.PreviewMakeItemsResponse, error) {
	move := &trackedMove{
		productID: strings.TrimSpace(req.ProductID), variantID: strings.TrimSpace(req.VariantID),
		warehouseID: strings.TrimSpace(req.WarehouseID), delta: req.Quantity,
	}
	if err := checkAssembly(move); err != nil {
		return nil, err
	}
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.assemblyParts(ctx, resolved, move.productID, move.variantID)
	if err != nil {
		return nil, err
	}
	tracking, err := s.trackingOf(ctx, move.productID, move.variantID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "make_items_preview.tracking", err)
	}
	products, items := make([]string, len(list.Parts)), make([]stockItem, len(list.Parts))
	for i, part := range list.Parts {
		products[i], items[i] = part.ProductID, stockItem{part.ProductID, part.VariantID}
	}
	stock, err := warehouseOnHand(ctx, q, resolved, move.warehouseID, products)
	if err != nil {
		return nil, s.LogInfraError(ctx, "make_items_preview.stock", err)
	}
	showCost := s.showsCost(ctx)
	var rows stockItemRows
	if showCost {
		if rows, err = s.stockItemRows(ctx, items); err != nil {
			return nil, s.LogInfraError(ctx, "make_items_preview.costs", err)
		}
	}
	supply := supplyOf(list, func(part plugincaps.ProductPart) float64 { return stock[stockItem{part.ProductID, part.VariantID}] })
	if supply.Problem != "" {
		return nil, apperr.Validation(list.Name + " cannot be made: its part " + supply.Problem)
	}
	out := &types.PreviewMakeItemsResponse{
		Name: list.Name, UnitOfMeasure: list.Unit, TracksSerials: tracking.serial, TracksBatches: tracking.batch,
		CanMake: supply.Available, Parts: make([]types.MakeItemsPartNeed, len(list.Parts)),
	}
	var total float64
	for i, part := range list.Parts {
		needed, onHand := money.Round(part.Quantity*move.delta, money.MaxDecimals), stock[items[i]]
		out.Parts[i] = types.MakeItemsPartNeed{
			ProductID: part.ProductID, VariantID: part.VariantID, Name: part.Name, PerUnit: part.Quantity, Quantity: needed, OnHand: onHand,
			Short:         money.Round(math.Max(needed-math.Max(onHand, 0), 0), money.MaxDecimals),
			TracksSerials: part.Tracking.Serial, TracksBatches: part.Tracking.Batch,
		}
		if showCost {
			cost, err := rows.averageUnitCost(items[i])
			if err != nil {
				return nil, err
			}
			out.Parts[i].UnitCost = &cost
			total += needed * cost
		}
	}
	if showCost {
		total = money.Round(total, money.MaxDecimals)
		unit := money.Round(total/move.delta, money.MaxDecimals)
		out.TotalCost, out.UnitCost = &total, &unit
	}
	return out, nil
}

// ListMadeItems lists what was made from parts, latest first.
func (s *DefaultService) ListMadeItems(ctx context.Context, req types.ListMadeItemsRequest) (*types.ListMadeItemsResponse, error) {
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	limit := req.Limit
	if limit <= 0 {
		limit = madeItemsPage
	}
	out := &types.ListMadeItemsResponse{}
	warehouseID := strings.TrimSpace(req.WarehouseID)
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM stock_assemblies WHERE tenant_id = $1::uuid AND company_id = $2 AND ($3 = '' OR warehouse_id = $3)`,
		resolved.TenantID, resolved.CompanyID, warehouseID).Scan(&out.Total); err != nil {
		return nil, s.LogInfraError(ctx, "made_items.count", err)
	}
	if out.Items, err = readAssemblies(ctx, q, `a.tenant_id = $1::uuid AND a.company_id = $2 AND ($3 = '' OR a.warehouse_id = $3)
		ORDER BY a.made_at DESC, a.id LIMIT $4 OFFSET $5`,
		resolved.TenantID, resolved.CompanyID, warehouseID, min(limit, madeItemsMaxPage), max(req.Offset, 0)); err != nil {
		return nil, s.LogInfraError(ctx, "made_items.list", err)
	}
	if !s.showsCost(ctx) {
		for i := range out.Items {
			dropAssemblyCosts(&out.Items[i])
		}
	}
	return out, nil
}

// warehouseOnHand is what the warehouse holds of the products and their
// variants.
func warehouseOnHand(ctx context.Context, q db.DBTX, resolved tenant.ResolvedScope, warehouseID string, products []string) (map[stockItem]float64, error) {
	rows, err := q.Query(ctx, `SELECT product_id, COALESCE(product_variant_id, ''), SUM(quantity_on_hand)::float8 FROM stock_levels
		WHERE tenant_id = $1::uuid AND company_id = $2 AND warehouse_id = $3 AND product_id = ANY($4) AND deleted_at IS NULL
		GROUP BY 1, 2`, resolved.TenantID, resolved.CompanyID, warehouseID, products)
	if err != nil {
		return nil, err
	}
	stock := map[stockItem]float64{}
	var item stockItem
	var onHand float64
	_, err = pgx.ForEachRow(rows, []any{&item.productID, &item.variantID, &onHand}, func() error {
		stock[item] = onHand
		return nil
	})
	return stock, err
}

// loadAssembly is the company's assembly recorded under id, nil when there is
// none.
func loadAssembly(ctx context.Context, q db.DBTX, resolved tenant.ResolvedScope, id string) (*types.MadeItems, error) {
	made, err := readAssemblies(ctx, q, `a.tenant_id = $1::uuid AND a.company_id = $2 AND a.id = $3`, resolved.TenantID, resolved.CompanyID, id)
	if err != nil {
		return nil, fmt.Errorf("load made items: %w", err)
	}
	if len(made) == 0 {
		return nil, nil
	}
	return &made[0], nil
}

func readAssemblies(ctx context.Context, q db.DBTX, where string, args ...any) ([]types.MadeItems, error) {
	rows, err := q.Query(ctx, `SELECT a.id, a.assembly_number, a.product_id, COALESCE(a.product_variant_id, ''), a.product_name, a.warehouse_id, COALESCE(w.name, ''),
			a.quantity::float8, a.status, a.unit_cost::float8, a.total_cost::float8, a.serial_numbers, COALESCE(a.batch_number, ''),
			COALESCE(to_char(a.expiry_date, 'YYYY-MM-DD'), ''), COALESCE(a.notes, ''), a.made_at, a.undone_at, COALESCE(a.undo_reason, '')
		FROM stock_assemblies a LEFT JOIN warehouses w ON w.id = a.warehouse_id WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	index := map[string]int{}
	made, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.MadeItems, error) {
		var m types.MadeItems
		var unit, total float64
		var serials []byte
		if err := row.Scan(&m.ID, &m.Number, &m.ProductID, &m.VariantID, &m.Name, &m.WarehouseID, &m.WarehouseName, &m.Quantity, &m.Status,
			&unit, &total, &serials, &m.BatchNumber, &m.ExpiryDate, &m.Notes, &m.MadeAt, &m.UndoneAt, &m.UndoReason); err != nil {
			return m, err
		}
		m.UnitCost, m.TotalCost, m.Parts = &unit, &total, []types.MadeItemsPart{}
		index[m.ID] = len(index)
		return m, json.Unmarshal(serials, &m.SerialNumbers)
	})
	if err != nil || len(made) == 0 {
		return emptyIfNil(made), err
	}
	ids := make([]string, len(made))
	for id, i := range index {
		ids[i] = id
	}
	rows, err = q.Query(ctx, `SELECT assembly_id, product_id, COALESCE(product_variant_id, ''), product_name, quantity::float8, unit_cost::float8, serial_numbers, batches
		FROM stock_assembly_lines WHERE tenant_id = $1::uuid AND company_id = $2 AND assembly_id = ANY($3) ORDER BY assembly_id, sort_order, id`, args[0], args[1], ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var assemblyID string
		var p types.MadeItemsPart
		var cost float64
		var serials, batches []byte
		if err := rows.Scan(&assemblyID, &p.ProductID, &p.VariantID, &p.Name, &p.Quantity, &cost, &serials, &batches); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(serials, &p.SerialNumbers); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(batches, &p.Batches); err != nil {
			return nil, err
		}
		p.UnitCost = &cost
		m := &made[index[assemblyID]]
		m.Parts = append(m.Parts, p)
	}
	return made, rows.Err()
}

func (s *DefaultService) showsCost(ctx context.Context) bool {
	return s.auth == nil || plugincaps.SeesProductCost(ctx, s.auth)
}

func (s *DefaultService) hideAssemblyCosts(ctx context.Context, made *types.MadeItems) {
	if !s.showsCost(ctx) {
		dropAssemblyCosts(made)
	}
}

func dropAssemblyCosts(made *types.MadeItems) {
	made.UnitCost, made.TotalCost = nil, nil
	for i := range made.Parts {
		made.Parts[i].UnitCost = nil
	}
}
